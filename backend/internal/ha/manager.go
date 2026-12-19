package ha

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/parquet"
	"github.com/twsnmp/twsnmpneo/backend/internal/i18n"
	"github.com/twsnmp/twsnmpneo/backend/internal/notify"
	"github.com/twsnmp/twsnmpneo/backend/internal/ping"
)

// WitnessCheckFunc probes whether a witness target (IP or host:port) is reachable.
type WitnessCheckFunc func(ctx context.Context, target string) bool

// Options configures the HA Manager.
type Options struct {
	DataDir              string
	Version              string
	Store                datastore.DataStore
	LogStore             *parquet.Store
	Overrides            CLIOverrides
	SetSubsystemsStandby func(standby bool, receiverMode string)
	WitnessChecker       WitnessCheckFunc
}

// HeartbeatPayload is exchanged between Active and Standby nodes.
type HeartbeatPayload struct {
	NodeID       string `json:"node_id"`
	Role         string `json:"role"`
	Priority     string `json:"priority"`
	Epoch        uint64 `json:"epoch"`
	LastSyncUnix int64  `json:"last_sync_unix"`
	Version      string `json:"version"`
}

// SwitchoverRequest is sent between peers during an admin-triggered planned switchover.
type SwitchoverRequest struct {
	Action string `json:"action"` // "promote_now" or "prepare_yield"
	Epoch  uint64 `json:"epoch"`
}

// SwitchoverResponse reports the outcome of a peer switchover action.
type SwitchoverResponse struct {
	Status string `json:"status"`
	Role   string `json:"role"`
	Epoch  uint64 `json:"epoch"`
}

// Status represents the live High Availability runtime status for UI and monitoring.
type Status struct {
	Enable          bool   `json:"enable"`
	Role            string `json:"role"` // "standalone", "active", "standby"
	NodeID          string `json:"node_id"`
	Priority        string `json:"priority"`
	Epoch           uint64 `json:"epoch"`
	PeerURL         string `json:"peer_url"`
	PeerReachable   bool   `json:"peer_reachable"`
	PeerRole        string `json:"peer_role"`
	PeerNodeID      string `json:"peer_node_id"`
	PeerVersion     string `json:"peer_version"`
	PeerLastSeen    string `json:"peer_last_seen"`
	LastSyncTime    string `json:"last_sync_time"`
	SyncLagSec      int64  `json:"sync_lag_sec"`
	LastSyncError   string `json:"last_sync_error,omitempty"`
	LastPeerError   string `json:"last_peer_error,omitempty"`
	FailCount       int    `json:"fail_count"`
	FailThreshold   int    `json:"fail_threshold"`
	StandbyReceiver string `json:"standby_receiver"`
	SyncParquet     bool   `json:"sync_parquet"`
}

// Manager coordinates HA role transitions, peer heartbeats, Witness checks, and replication.
type Manager struct {
	dataDir              string
	version              string
	store                datastore.DataStore
	logStore             *parquet.Store
	setSubsystemsStandby func(standby bool, receiverMode string)
	witnessCheck         WitnessCheckFunc
	auth                 *Authenticator

	mu                sync.RWMutex
	cfg               Config
	role              string
	peerReachable     bool
	peerRole          string
	peerNodeID        string
	peerVersion       string
	peerLastSeen      time.Time
	peerLastSyncUnix  int64
	lastSyncTime      time.Time
	lastSyncError     string
	lastPeerError     string
	failCount         int
	standbyBothCount  int
	peerEverSeen      bool
	startedAt         time.Time
	peerAlertActive   bool
	switchingOver     atomic.Bool

	syncMu            sync.Mutex
	reconfigCh        chan struct{}
	transportSecure   *http.Transport
	transportInsecure *http.Transport
}

// NewManager loads HA configuration from <datadir>/ha.json, applies CLI/env overrides,
// and prepares initial subsystem Standby/Active state before servers bind ports.
func NewManager(opts Options) (*Manager, error) {
	cfg, err := LoadConfig(opts.DataDir)
	if err != nil {
		slog.Warn("Failed to load ha.json, using defaults", "error", err)
	}
	cfg.ApplyOverrides(opts.Overrides)
	if opts.DataDir != "" && cfg.Enable {
		_ = SaveConfig(opts.DataDir, cfg)
	}

	wc := opts.WitnessChecker
	if wc == nil {
		wc = defaultWitnessCheck
	}

	initialRole := RoleStandalone
	if cfg.Enable {
		// Start conservatively in Standby until Start() probes the peer (enforces nopreempt)
		initialRole = RoleStandby
	}

	m := &Manager{
		dataDir:              opts.DataDir,
		version:              opts.Version,
		store:                opts.Store,
		logStore:             opts.LogStore,
		setSubsystemsStandby: opts.SetSubsystemsStandby,
		witnessCheck:         wc,
		auth:                 NewAuthenticator(),
		cfg:                  cfg,
		role:                 initialRole,
		startedAt:            time.Now(),
		reconfigCh:           make(chan struct{}, 1),
		transportSecure:      newPeerTransport(false),
		transportInsecure:    newPeerTransport(true),
	}

	if m.setSubsystemsStandby != nil {
		m.setSubsystemsStandby(initialRole == RoleStandby, cfg.StandbyReceiver)
	}

	return m, nil
}

func unixNanoToTime(ns int64) time.Time {
	return time.Unix(0, ns)
}

func defaultWitnessCheck(ctx context.Context, target string) bool {
	target = strings.TrimSpace(target)
	if target == "" {
		return false
	}
	// If host:port is given, use TCP dial
	if strings.Contains(target, ":") && !strings.HasPrefix(target, "[") {
		if _, _, err := net.SplitHostPort(target); err == nil {
			d := net.Dialer{Timeout: 1500 * time.Millisecond}
			conn, err := d.DialContext(ctx, "tcp", target)
			if err == nil {
				_ = conn.Close()
				return true
			}
			return false
		}
	}
	if strings.HasPrefix(target, "[") {
		if _, _, err := net.SplitHostPort(target); err == nil {
			d := net.Dialer{Timeout: 1500 * time.Millisecond}
			conn, err := d.DialContext(ctx, "tcp", target)
			if err == nil {
				_ = conn.Close()
				return true
			}
			return false
		}
	}
	res := ping.DoPing(target, 1, 0, 64, 64)
	if res.Stat == ping.PingOK {
		return true
	}
	// Fallback TCP probe on common ports (80/443) in unprivileged container environments without ICMP
	for _, port := range []string{"80", "443"} {
		d := net.Dialer{Timeout: 1000 * time.Millisecond}
		if conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(target, port)); err == nil {
			_ = conn.Close()
			return true
		}
	}
	return false
}

func newPeerTransport(insecureSkipVerify bool) *http.Transport {
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: insecureSkipVerify, // #nosec G402 - explicit HA self-signed peer option
		},
	}
}

func drainAndClose(body io.ReadCloser) {
	if body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 64*1024))
	_ = body.Close()
}

func (m *Manager) closeIdlePeerConns() {
	if m.transportSecure != nil {
		m.transportSecure.CloseIdleConnections()
	}
	if m.transportInsecure != nil {
		m.transportInsecure.CloseIdleConnections()
	}
}

func (m *Manager) httpClient(insecureSkipVerify bool, longTransfer bool) *http.Client {
	timeout := 4 * time.Second
	if longTransfer {
		timeout = 2 * time.Minute
	}
	var tr *http.Transport
	if insecureSkipVerify {
		tr = m.transportInsecure
	} else {
		tr = m.transportSecure
	}
	if tr == nil {
		tr = newPeerTransport(insecureSkipVerify)
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Auth returns the HMAC peer authenticator.
func (m *Manager) Auth() *Authenticator {
	return m.auth
}

// GetConfig returns a copy of the current HA configuration (including secret for internal signing).
func (m *Manager) GetConfig() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

// GetPublicConfig returns a sanitized HA configuration for the Web UI.
func (m *Manager) GetPublicConfig() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg.Public()
}

// GetRole returns "standalone", "active", or "standby".
func (m *Manager) GetRole() string {
	if m == nil {
		return RoleStandalone
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.cfg.Enable {
		return RoleStandalone
	}
	return m.role
}

// IsActiveForHealth reports whether /api/health?ha=active should return 200 OK.
func (m *Manager) IsActiveForHealth() bool {
	role := m.GetRole()
	return role == RoleStandalone || role == RoleActive
}

// IsStandbyReadOnly reports whether mutating user API calls should be blocked (409 Conflict).
func (m *Manager) IsStandbyReadOnly() bool {
	if m == nil {
		return false
	}
	if m.switchingOver.Load() {
		return true
	}
	return m.GetRole() == RoleStandby
}

// GetEpoch returns the current monotonic HA epoch.
func (m *Manager) GetEpoch() uint64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg.Epoch
}

// GetStatus returns live HA state and synchronization metrics.
func (m *Manager) GetStatus() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()

	role := m.role
	if !m.cfg.Enable {
		role = RoleStandalone
	}

	var peerSeenStr, lastSyncStr string
	var syncLag int64
	if !m.peerLastSeen.IsZero() {
		peerSeenStr = m.peerLastSeen.Format(time.RFC3339)
	}
	if role == RoleStandby {
		if !m.lastSyncTime.IsZero() {
			lastSyncStr = m.lastSyncTime.Format(time.RFC3339)
			syncLag = int64(time.Since(m.lastSyncTime).Seconds())
		}
	} else if role == RoleActive && m.peerLastSyncUnix > 0 {
		t := time.Unix(m.peerLastSyncUnix, 0)
		lastSyncStr = t.Format(time.RFC3339)
		syncLag = int64(time.Since(t).Seconds())
	}

	return Status{
		Enable:          m.cfg.Enable,
		Role:            role,
		NodeID:          m.cfg.NodeID,
		Priority:        m.cfg.Priority,
		Epoch:           m.cfg.Epoch,
		PeerURL:         m.cfg.PeerURL,
		PeerReachable:   m.peerReachable,
		PeerRole:        m.peerRole,
		PeerNodeID:      m.peerNodeID,
		PeerVersion:     m.peerVersion,
		PeerLastSeen:    peerSeenStr,
		LastSyncTime:    lastSyncStr,
		SyncLagSec:      syncLag,
		LastSyncError:   m.lastSyncError,
		LastPeerError:   m.lastPeerError,
		FailCount:       m.failCount,
		FailThreshold:   m.cfg.FailThreshold,
		StandbyReceiver: m.cfg.StandbyReceiver,
		SyncParquet:     m.cfg.SyncParquet,
	}
}

// UpdateConfig saves and applies updated HA settings at runtime.
func (m *Manager) UpdateConfig(ctx context.Context, incoming Config) error {
	m.mu.Lock()
	prev := m.cfg
	if strings.TrimSpace(incoming.Secret) == "" {
		incoming.Secret = prev.Secret
	}
	if incoming.NodeID == "" {
		incoming.NodeID = prev.NodeID
	}
	if incoming.Epoch < prev.Epoch {
		incoming.Epoch = prev.Epoch
	}
	incoming.Normalize()
	normalizedPeerURL, err := ValidatePeerURL(incoming.PeerURL)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	incoming.PeerURL = normalizedPeerURL

	if incoming.Enable && incoming.Secret == "" {
		sec, err := GenerateSecret()
		if err != nil {
			m.mu.Unlock()
			return err
		}
		incoming.Secret = sec
	}

	if m.dataDir != "" {
		if err := SaveConfig(m.dataDir, incoming); err != nil {
			m.mu.Unlock()
			return err
		}
	}

	m.cfg = incoming
	m.failCount = 0
	m.standbyBothCount = 0
	m.lastPeerError = ""

	var newRole string
	if !incoming.Enable {
		m.role = RoleStandalone
		m.peerReachable = false
		m.peerRole = ""
		m.peerAlertActive = false
		newRole = RoleStandalone
	} else if !prev.Enable {
		// Newly enabled HA: probe peer in background; start primary as active only after probe, so begin standby safely
		m.role = RoleStandby
		m.startedAt = time.Now()
		newRole = RoleStandby
	} else {
		newRole = m.role
	}
	recvMode := incoming.StandbyReceiver
	closeConns := !incoming.Enable || incoming.PeerURL != prev.PeerURL || incoming.InsecureSkipVerify != prev.InsecureSkipVerify
	m.mu.Unlock()

	if closeConns {
		m.closeIdlePeerConns()
	}

	if m.setSubsystemsStandby != nil {
		m.setSubsystemsStandby(newRole == RoleStandby, recvMode)
	}

	if incoming.Enable && !prev.Enable {
		go m.bootstrapRole(ctx)
	}

	select {
	case m.reconfigCh <- struct{}{}:
	default:
	}
	return nil
}

// Start launches the HA coordination, heartbeat, Witness evaluation, and sync loops.
func (m *Manager) Start(ctx context.Context) {
	if m.GetConfig().Enable {
		m.bootstrapRole(ctx)
	}
	go m.runLoop(ctx)
}

// bootstrapRole performs the initial non-preemptive (nopreempt) peer check at startup.
func (m *Manager) bootstrapRole(ctx context.Context) {
	cfg := m.GetConfig()
	if !cfg.Enable {
		return
	}

	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	peerHB, err := m.sendHeartbeat(probeCtx, cfg)
	cancel()

	if err == nil && peerHB != nil {
		// Peer is alive!
		if peerHB.Role == RoleActive {
			// Non-preemptive (nopreempt): even if we are Primary, stay Standby and sync from Active!
			slog.Info("HA startup: Active peer detected, joining as STANDBY (nopreempt)", "peer", cfg.PeerURL, "peerEpoch", peerHB.Epoch)
			m.demoteToStandby(peerHB.Epoch, "", false)
			go func() {
				syncCtx, sCancel := context.WithTimeout(ctx, 2*time.Minute)
				defer sCancel()
				_ = m.SyncOnce(syncCtx, false)
			}()
			return
		}
		if peerHB.Role == RoleStandby {
			if winsTieBreak(cfg.Epoch, cfg.Priority, cfg.NodeID, peerHB.Epoch, peerHB.Priority, peerHB.NodeID) {
				m.promoteToActive(ctx, cfg.Epoch+1, "HA initial election: promoted to ACTIVE")
				return
			}
			slog.Info("HA startup: peer is STANDBY with higher priority, staying STANDBY")
			return
		}
	}

	// Peer did not respond at startup
	if cfg.Priority == PriorityPrimary {
		if m.checkWitnesses(ctx, cfg) {
			m.promoteToActive(ctx, cfg.Epoch, "HA startup: Primary node started as ACTIVE")
			return
		}
		slog.Warn("HA startup: Primary could not reach peer or witness, staying STANDBY")
	} else {
		slog.Info("HA startup: Secondary node starting in STANDBY mode")
	}
}

func (m *Manager) runLoop(ctx context.Context) {
	hbTimer := time.NewTimer(1 * time.Second)
	syncTimer := time.NewTimer(5 * time.Second)
	defer hbTimer.Stop()
	defer syncTimer.Stop()
	defer m.closeIdlePeerConns()

	resetTimers := func() {
		cfg := m.GetConfig()
		hbDur := time.Duration(cfg.HeartbeatSec) * time.Second
		if hbDur < time.Second {
			hbDur = 5 * time.Second
		}
		syncDur := time.Duration(cfg.SyncIntervalSec) * time.Second
		if syncDur < 5*time.Second {
			syncDur = 60 * time.Second
		}
		if !hbTimer.Stop() {
			select {
			case <-hbTimer.C:
			default:
			}
		}
		if !syncTimer.Stop() {
			select {
			case <-syncTimer.C:
			default:
			}
		}
		hbTimer.Reset(hbDur)
		syncTimer.Reset(syncDur)
	}
	resetTimers()

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.reconfigCh:
			resetTimers()
		case <-hbTimer.C:
			cfg := m.GetConfig()
			if cfg.Enable {
				m.tickHeartbeat(ctx, cfg)
			}
			hbDur := time.Duration(cfg.HeartbeatSec) * time.Second
			if hbDur < time.Second {
				hbDur = 5 * time.Second
			}
			hbTimer.Reset(hbDur)
		case <-syncTimer.C:
			cfg := m.GetConfig()
			if cfg.Enable && m.GetRole() == RoleStandby && !m.switchingOver.Load() {
				syncCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
				_ = m.SyncOnce(syncCtx, false)
				cancel()
			}
			syncDur := time.Duration(cfg.SyncIntervalSec) * time.Second
			if syncDur < 5*time.Second {
				syncDur = 60 * time.Second
			}
			syncTimer.Reset(syncDur)
		}
	}
}

func (m *Manager) tickHeartbeat(ctx context.Context, cfg Config) {
	if m.switchingOver.Load() {
		return
	}

	if cfg.PeerURL != "" && cfg.Secret != "" {
		hbCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.HeartbeatSec)*time.Second+2*time.Second)
		peerHB, err := m.sendHeartbeat(hbCtx, cfg)
		cancel()

		if err == nil && peerHB != nil {
			m.handlePeerObservations(ctx, cfg, *peerHB)
		} else {
			m.handleHeartbeatFailure(ctx, cfg, err)
		}
	}

	// Active node mutual health check on Standby freshness
	if m.GetRole() == RoleActive {
		m.evaluateStandbyHealth(ctx, cfg)
	}
}

func (m *Manager) localHeartbeatPayload() HeartbeatPayload {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var lastSync int64
	if !m.lastSyncTime.IsZero() {
		lastSync = m.lastSyncTime.Unix()
	}
	role := m.role
	if !m.cfg.Enable {
		role = RoleStandalone
	}
	return HeartbeatPayload{
		NodeID:       m.cfg.NodeID,
		Role:         role,
		Priority:     m.cfg.Priority,
		Epoch:        m.cfg.Epoch,
		LastSyncUnix: lastSync,
		Version:      m.version,
	}
}

func (m *Manager) sendHeartbeat(ctx context.Context, cfg Config) (*HeartbeatPayload, error) {
	if cfg.PeerURL == "" || cfg.Secret == "" {
		return nil, fmt.Errorf("peer not configured")
	}
	payload := m.localHeartbeatPayload()
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	hbURL, err := buildPeerURL(cfg.PeerURL, "/api/ha/peer/heartbeat", nil)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hbURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if err := SignRequest(req, body, cfg.Secret); err != nil {
		return nil, err
	}

	resp, err := m.httpClient(cfg.InsecureSkipVerify, false).Do(req)
	if err != nil {
		return nil, err
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, formatPeerHTTPError(resp.StatusCode, msg)
	}

	var peerResp HeartbeatPayload
	if err := json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&peerResp); err != nil {
		return nil, err
	}
	return &peerResp, nil
}

func formatPeerHTTPError(statusCode int, body []byte) error {
	raw := strings.TrimSpace(string(body))
	var errResp struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &errResp) == nil && strings.TrimSpace(errResp.Error) != "" {
		return fmt.Errorf("peer heartbeat HTTP %d: %s", statusCode, strings.TrimSpace(errResp.Error))
	}
	if raw == "" {
		return fmt.Errorf("peer heartbeat HTTP %d", statusCode)
	}
	return fmt.Errorf("peer heartbeat HTTP %d: %s", statusCode, raw)
}

// RecordPeerAuthError records an incoming peer authentication failure when no outbound error is already recorded.
func (m *Manager) RecordPeerAuthError(err error) {
	if m == nil || err == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.peerReachable && m.lastPeerError == "" {
		m.lastPeerError = err.Error()
	}
}

// HandlePeerHeartbeat processes an incoming authenticated heartbeat from the peer and returns local state.
func (m *Manager) HandlePeerHeartbeat(ctx context.Context, incoming HeartbeatPayload) HeartbeatPayload {
	cfg := m.GetConfig()
	if cfg.Enable {
		m.handlePeerObservations(ctx, cfg, incoming)
	}
	return m.localHeartbeatPayload()
}

func (m *Manager) handlePeerObservations(ctx context.Context, cfg Config, peer HeartbeatPayload) {
	now := time.Now()

	m.mu.Lock()
	myRole := m.role
	myEpoch := m.cfg.Epoch
	myPriority := m.cfg.Priority
	myNodeID := m.cfg.NodeID

	m.peerReachable = true
	m.peerRole = peer.Role
	m.peerNodeID = peer.NodeID
	m.peerVersion = peer.Version
	m.peerLastSeen = now
	m.peerEverSeen = true
	if peer.LastSyncUnix > m.peerLastSyncUnix {
		m.peerLastSyncUnix = peer.LastSyncUnix
	}
	m.failCount = 0
	m.lastPeerError = ""

	var triggerInitialSync bool
	if myRole == RoleStandby && peer.Role == RoleActive && m.lastSyncTime.IsZero() {
		triggerInitialSync = true
	}

	var bothStandbyPromote bool
	if myRole == RoleStandby && peer.Role == RoleStandby {
		m.standbyBothCount++
		if m.standbyBothCount >= 2 && winsTieBreak(myEpoch, myPriority, myNodeID, peer.Epoch, peer.Priority, peer.NodeID) {
			bothStandbyPromote = true
			m.standbyBothCount = 0
		}
	} else {
		m.standbyBothCount = 0
	}
	m.mu.Unlock()

	if peer.Epoch > myEpoch {
		m.adoptEpochIfHigher(peer.Epoch)
		myEpoch = peer.Epoch
	}

	// Dual-Active (Split-Brain) deterministic resolution
	if myRole == RoleActive && peer.Role == RoleActive && !m.switchingOver.Load() {
		if !winsTieBreak(myEpoch, myPriority, myNodeID, peer.Epoch, peer.Priority, peer.NodeID) {
			slog.Warn("HA dual-active detected: peer wins tie-break, demoting self to STANDBY",
				"myEpoch", myEpoch, "peerEpoch", peer.Epoch, "peerNode", peer.NodeID)
			m.demoteToStandby(peer.Epoch, "HA split-brain resolved: demoted to STANDBY", true)
			go func() {
				syncCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				_ = m.SyncOnce(syncCtx, false)
			}()
			return
		}
	}

	if bothStandbyPromote && !m.switchingOver.Load() {
		m.promoteToActive(ctx, myEpoch+1, "HA election: both nodes were STANDBY, promoted to ACTIVE")
		return
	}

	if triggerInitialSync && !m.switchingOver.Load() {
		go func() {
			syncCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			_ = m.SyncOnce(syncCtx, false)
		}()
	}
}

func (m *Manager) handleHeartbeatFailure(ctx context.Context, cfg Config, hbErr error) {
	errStr := ""
	if hbErr != nil {
		errStr = hbErr.Error()
	}

	m.mu.Lock()
	m.peerReachable = false
	m.failCount++
	fc := m.failCount
	role := m.role
	epoch := m.cfg.Epoch
	prevErr := m.lastPeerError
	m.lastPeerError = errStr
	m.mu.Unlock()

	if errStr != "" && errStr != prevErr {
		slog.Warn("HA peer heartbeat failed", "failCount", fc, "threshold", cfg.FailThreshold, "error", errStr)
	} else {
		slog.Debug("HA peer heartbeat failed", "failCount", fc, "threshold", cfg.FailThreshold, "error", hbErr)
	}

	if role == RoleStandby && fc >= cfg.FailThreshold && !m.switchingOver.Load() {
		if m.checkWitnesses(ctx, cfg) {
			m.promoteToActive(ctx, epoch+1, "HA automatic failover: promoted to ACTIVE (peer unreachable)")
		} else {
			slog.Warn("HA peer unreachable, but Witness check failed; staying STANDBY to prevent split-brain")
		}
	}
}

func (m *Manager) evaluateStandbyHealth(ctx context.Context, cfg Config) {
	m.mu.Lock()
	if m.role != RoleActive || !m.cfg.Enable {
		m.mu.Unlock()
		return
	}
	now := time.Now()
	hbTimeout := time.Duration(cfg.HeartbeatSec*cfg.FailThreshold+5) * time.Second
	if hbTimeout < 15*time.Second {
		hbTimeout = 15 * time.Second
	}
	syncTimeout := time.Duration(cfg.SyncIntervalSec*3+30) * time.Second
	if syncTimeout < 180*time.Second {
		syncTimeout = 180 * time.Second
	}

	// Wait a startup grace window if Standby has not yet connected once
	grace := time.Duration(cfg.HeartbeatSec*cfg.FailThreshold+10) * time.Second
	if !m.peerEverSeen && (cfg.PeerURL == "" || now.Sub(m.startedAt) < grace) {
		m.mu.Unlock()
		return
	}

	hbDown := m.peerLastSeen.IsZero() || now.Sub(m.peerLastSeen) > hbTimeout
	syncDelayed := m.peerEverSeen && m.peerLastSyncUnix > 0 && now.Sub(time.Unix(m.peerLastSyncUnix, 0)) > syncTimeout
	unhealthy := hbDown || syncDelayed

	var emitWarn, emitRepair bool
	var reason string
	if unhealthy && !m.peerAlertActive {
		m.peerAlertActive = true
		emitWarn = true
		if hbDown {
			reason = i18n.Trans("HA Standby node is unreachable (redundancy degraded)")
		} else {
			reason = i18n.Trans("HA Standby synchronization is delayed")
		}
	} else if !unhealthy && m.peerAlertActive {
		m.peerAlertActive = false
		emitRepair = true
	}
	m.mu.Unlock()

	if emitWarn && m.store != nil {
		_ = m.store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:     now.UnixNano(),
			Type:     "ha",
			Level:    "warn",
			NodeName: "HA Standby",
			Event:    reason,
		})
		notify.TriggerCheck()
	} else if emitRepair && m.store != nil {
		_ = m.store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:      now.UnixNano(),
			Type:      "ha",
			Level:     "repair",
			LastLevel: "warn",
			NodeName:  "HA Standby",
			Event:     i18n.Trans("HA Standby node recovered and synchronized"),
		})
		notify.TriggerCheck()
	}
}

func winsTieBreak(myEpoch uint64, myPriority, myNodeID string, peerEpoch uint64, peerPriority, peerNodeID string) bool {
	if myEpoch != peerEpoch {
		return myEpoch > peerEpoch
	}
	if myPriority != peerPriority {
		return myPriority == PriorityPrimary
	}
	return myNodeID >= peerNodeID
}

func (m *Manager) checkWitnesses(ctx context.Context, cfg Config) bool {
	var targets []string
	if strings.TrimSpace(cfg.WitnessIPs) != "" {
		for _, part := range strings.Split(cfg.WitnessIPs, ",") {
			t := strings.TrimSpace(part)
			if t != "" {
				targets = append(targets, t)
			}
		}
	} else if m.store != nil {
		// Fallback to up to 3 registered monitored nodes with IP addresses
		if nodes, err := m.store.ListNodes(ctx); err == nil {
			for _, n := range nodes {
				ip := strings.TrimSpace(n.IP)
				if ip != "" && ip != "127.0.0.1" && ip != "::1" && ip != "localhost" {
					targets = append(targets, ip)
					if len(targets) >= 3 {
						break
					}
				}
			}
		}
	}

	// If no explicit witnesses and no non-local monitored nodes exist yet (fresh installation), allow promotion
	if len(targets) == 0 {
		return true
	}

	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resCh := make(chan bool, len(targets))
	for _, tgt := range targets {
		go func(t string) {
			resCh <- m.witnessCheck(probeCtx, t)
		}(tgt)
	}

	for i := 0; i < len(targets); i++ {
		if <-resCh {
			return true
		}
	}
	return false
}

func (m *Manager) adoptEpochIfHigher(epoch uint64) {
	m.mu.Lock()
	if epoch > m.cfg.Epoch {
		m.cfg.Epoch = epoch
		if m.dataDir != "" {
			_ = SaveConfig(m.dataDir, m.cfg)
		}
	}
	m.mu.Unlock()
}

func (m *Manager) promoteToActive(ctx context.Context, newEpoch uint64, reason string) {
	m.mu.Lock()
	if !m.cfg.Enable {
		m.mu.Unlock()
		return
	}
	alreadyActive := m.role == RoleActive
	m.role = RoleActive
	m.failCount = 0
	m.standbyBothCount = 0
	if newEpoch > m.cfg.Epoch {
		m.cfg.Epoch = newEpoch
	}
	cfgCopy := m.cfg
	if m.dataDir != "" {
		_ = SaveConfig(m.dataDir, cfgCopy)
	}
	m.mu.Unlock()

	if m.setSubsystemsStandby != nil {
		m.setSubsystemsStandby(false, cfgCopy.StandbyReceiver)
	}

	if !alreadyActive {
		slog.Info("HA node promoted to ACTIVE", "nodeID", cfgCopy.NodeID, "epoch", cfgCopy.Epoch, "reason", reason)
		if reason != "" && m.store != nil {
			_ = m.store.AddEventLog(ctx, &datastore.EventLogEnt{
				Time:     time.Now().UnixNano(),
				Type:     "ha",
				Level:    "warn",
				NodeName: cfgCopy.NodeID,
				Event:    i18n.Trans(reason),
			})
			notify.TriggerCheck()
		}
	}
}

func (m *Manager) demoteToStandby(newEpoch uint64, reason string, logEvent bool) {
	m.mu.Lock()
	if !m.cfg.Enable {
		m.mu.Unlock()
		return
	}
	wasActive := m.role == RoleActive
	m.role = RoleStandby
	m.failCount = 0
	m.standbyBothCount = 0
	m.peerAlertActive = false
	if newEpoch > m.cfg.Epoch {
		m.cfg.Epoch = newEpoch
	}
	cfgCopy := m.cfg
	if m.dataDir != "" {
		_ = SaveConfig(m.dataDir, cfgCopy)
	}
	m.mu.Unlock()

	if wasActive && logEvent && reason != "" && m.store != nil {
		_ = m.store.AddEventLog(context.Background(), &datastore.EventLogEnt{
			Time:     time.Now().UnixNano(),
			Type:     "ha",
			Level:    "info",
			NodeName: cfgCopy.NodeID,
			Event:    i18n.Trans(reason),
		})
		m.store.FlushAll()
	}
	if wasActive && m.logStore != nil {
		_ = m.logStore.Flush()
	}

	if m.setSubsystemsStandby != nil {
		m.setSubsystemsStandby(true, cfgCopy.StandbyReceiver)
	}
	if wasActive {
		slog.Info("HA node demoted to STANDBY", "nodeID", cfgCopy.NodeID, "epoch", cfgCopy.Epoch, "reason", reason)
	}
}

func (m *Manager) recordSyncSuccess() {
	now := time.Now()
	m.mu.Lock()
	m.lastSyncTime = now
	m.lastSyncError = ""
	m.mu.Unlock()
}

func (m *Manager) recordSyncError(err error) {
	if err == nil {
		return
	}
	m.mu.Lock()
	m.lastSyncError = err.Error()
	m.mu.Unlock()
	slog.Warn("HA standby sync failed", "error", err)
}

// RecordPeerSnapshotPull updates peerLastSyncUnix on Active whenever Standby pulls a snapshot.
func (m *Manager) RecordPeerSnapshotPull() {
	m.mu.Lock()
	m.peerLastSyncUnix = time.Now().Unix()
	m.peerLastSeen = time.Now()
	m.peerEverSeen = true
	m.peerReachable = true
	m.mu.Unlock()
}

// Switchover performs an admin-triggered planned role swap from either the Active or Standby UI.
func (m *Manager) Switchover(ctx context.Context) (*SwitchoverResponse, error) {
	cfg := m.GetConfig()
	if !cfg.Enable {
		return nil, ErrHADisabled
	}
	if !m.switchingOver.CompareAndSwap(false, true) {
		return nil, fmt.Errorf("switchover already in progress")
	}
	defer m.switchingOver.Store(false)

	role := m.GetRole()
	if role == RoleActive {
		if cfg.PeerURL == "" || cfg.Secret == "" {
			return nil, fmt.Errorf("peer URL and secret are required for switchover")
		}
		// Flush Active buffers first so Standby gets 100% up-to-date data
		if m.store != nil {
			m.store.FlushAll()
		}
		if m.logStore != nil {
			_ = m.logStore.Flush()
		}

		nextEpoch := m.GetEpoch() + 1
		reqPayload := SwitchoverRequest{
			Action: "promote_now",
			Epoch:  nextEpoch,
		}
		body, _ := json.Marshal(reqPayload)
		swURL, err := buildPeerURL(cfg.PeerURL, "/api/ha/peer/switchover", nil)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, swURL, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		if err := SignRequest(req, body, cfg.Secret); err != nil {
			return nil, err
		}

		resp, err := m.httpClient(cfg.InsecureSkipVerify, true).Do(req)
		if err != nil {
			return nil, fmt.Errorf("contact standby for switchover: %w", err)
		}
		defer drainAndClose(resp.Body)
		if resp.StatusCode != http.StatusOK {
			msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			return nil, fmt.Errorf("standby rejected switchover (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
		}
		var swResp SwitchoverResponse
		_ = json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&swResp)
		if swResp.Epoch > nextEpoch {
			nextEpoch = swResp.Epoch
		}

		m.demoteToStandby(nextEpoch, "HA planned switchover: yielded ACTIVE role to peer", false)
		return &SwitchoverResponse{
			Status: "demoted",
			Role:   RoleStandby,
			Epoch:  nextEpoch,
		}, nil
	}

	// Called on Standby UI:
	// Try asking Active to flush & yield cleanly; if Active is dead/unreachable, force-promote Standby.
	nextEpoch := m.GetEpoch() + 1
	if cfg.PeerURL != "" && cfg.Secret != "" {
		reqPayload := SwitchoverRequest{
			Action: "prepare_yield",
			Epoch:  nextEpoch,
		}
		body, _ := json.Marshal(reqPayload)
		if swURL, err := buildPeerURL(cfg.PeerURL, "/api/ha/peer/switchover", nil); err == nil {
			prepCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			req, err := http.NewRequestWithContext(prepCtx, http.MethodPost, swURL, bytes.NewReader(body))
			if err == nil {
				req.Header.Set("Content-Type", "application/json")
				if sErr := SignRequest(req, body, cfg.Secret); sErr == nil {
					if resp, dErr := m.httpClient(cfg.InsecureSkipVerify, false).Do(req); dErr == nil {
						var peerResp SwitchoverResponse
						_ = json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&peerResp)
						drainAndClose(resp.Body)
						if peerResp.Epoch >= nextEpoch {
							nextEpoch = peerResp.Epoch + 1
						}
						// Pull final flushed state from peer before promoting
						syncCtx, sCancel := context.WithTimeout(ctx, 2*time.Minute)
						_ = m.SyncOnce(syncCtx, true)
						sCancel()
					}
				}
			}
			cancel()
		}
	}

	m.promoteToActive(ctx, nextEpoch, "HA planned switchover: promoted to ACTIVE by administrator")
	// Notify peer of our new Active role & epoch asynchronously
	go func() {
		hbCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		_, _ = m.sendHeartbeat(hbCtx, m.GetConfig())
	}()

	return &SwitchoverResponse{
		Status: "promoted",
		Role:   RoleActive,
		Epoch:  nextEpoch,
	}, nil
}

// HandlePeerSwitchover handles an incoming authenticated switchover request from the peer.
func (m *Manager) HandlePeerSwitchover(ctx context.Context, req SwitchoverRequest) (*SwitchoverResponse, error) {
	switch req.Action {
	case "promote_now":
		// Active flushed and asked us (Standby) to pull final state and take over
		syncCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		err := m.SyncOnce(syncCtx, true)
		cancel()
		if err != nil {
			return nil, fmt.Errorf("final sync before switchover failed: %w", err)
		}
		targetEpoch := req.Epoch
		if cur := m.GetEpoch(); cur >= targetEpoch {
			targetEpoch = cur + 1
		}
		m.promoteToActive(ctx, targetEpoch, "HA planned switchover: promoted to ACTIVE")
		return &SwitchoverResponse{
			Status: "promoted",
			Role:   RoleActive,
			Epoch:  targetEpoch,
		}, nil

	case "prepare_yield":
		// Standby asked us (Active) to flush buffers and demote so Standby can pull final state & promote
		if m.store != nil {
			m.store.FlushAll()
		}
		if m.logStore != nil {
			_ = m.logStore.Flush()
		}
		curEpoch := m.GetEpoch()
		if req.Epoch > curEpoch {
			curEpoch = req.Epoch
		}
		m.demoteToStandby(curEpoch, "HA planned switchover: yielded ACTIVE role to peer", false)
		return &SwitchoverResponse{
			Status: "yielded",
			Role:   RoleStandby,
			Epoch:  curEpoch,
		}, nil

	default:
		return nil, fmt.Errorf("unknown switchover action: %q", req.Action)
	}
}
