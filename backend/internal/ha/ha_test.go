package ha_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/parquet"
	"github.com/twsnmp/twsnmpneo/backend/internal/ha"
)

func newPeerTestHandler(mgr *ha.Manager) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/ha/peer/", func(w http.ResponseWriter, r *http.Request) {
		body, err := mgr.Auth().VerifyRequest(r, r.RemoteAddr, mgr.GetConfig())
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/ha/peer/heartbeat":
			var req ha.HeartbeatPayload
			if err := json.Unmarshal(body, &req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			resp := mgr.HandlePeerHeartbeat(r.Context(), req)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)

		case "/api/ha/peer/snapshot":
			mgr.RecordPeerSnapshotPull()
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Encoding", "gzip")
			_ = mgr.WriteSnapshotStream(r.Context(), w)

		case "/api/ha/peer/manifest":
			incPQ := r.URL.Query().Get("parquet") == "1"
			flush := r.URL.Query().Get("flush") == "1"
			mf, err := mgr.BuildManifest(incPQ, flush)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(mf)

		case "/api/ha/peer/file":
			cat := r.URL.Query().Get("category")
			p := r.URL.Query().Get("path")
			f, st, err := mgr.OpenSyncFile(cat, p)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			defer f.Close()
			http.ServeContent(w, r, st.Name(), st.ModTime(), f)

		case "/api/ha/peer/switchover":
			var req ha.SwitchoverRequest
			if err := json.Unmarshal(body, &req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			resp, err := mgr.HandlePeerSwitchover(r.Context(), req)
			if err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)

		default:
			http.NotFound(w, r)
		}
	})
	return mux
}

func TestConfigLoadSaveAndOverrides(t *testing.T) {
	dir := t.TempDir()
	sec, err := ha.GenerateSecret()
	if err != nil || len(sec) != 64 {
		t.Fatalf("GenerateSecret failed: sec=%q err=%v", sec, err)
	}

	cfg := ha.DefaultConfig()
	cfg.Enable = true
	cfg.NodeID = "node-a"
	cfg.Priority = "secondary"
	cfg.PeerURL = "https://192.168.1.102:8080/"
	cfg.Secret = sec
	cfg.StandbyReceiver = "close"

	if err := ha.SaveConfig(dir, cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	st, err := os.Stat(filepath.Join(dir, "ha.json"))
	if err != nil {
		t.Fatalf("stat ha.json: %v", err)
	}
	if st.Mode().Perm() != 0600 {
		t.Errorf("expected 0600 permissions on ha.json, got %o", st.Mode().Perm())
	}

	loaded, err := ha.LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !loaded.Enable || loaded.PeerURL != "https://192.168.1.102:8080" || loaded.Priority != ha.PrioritySecondary || loaded.StandbyReceiver != ha.StandbyReceiverClose {
		t.Errorf("unexpected loaded config: %+v", loaded)
	}

	pub := loaded.Public()
	if pub.Secret != "" || !pub.HasSecret {
		t.Errorf("Public() did not mask secret properly: %+v", pub)
	}

	loaded.ApplyOverrides(ha.CLIOverrides{
		HasEnable:          true,
		Enable:             false,
		Priority:           "primary",
		HeartbeatSec:       10,
		FailThreshold:      4,
		SyncIntervalSec:    120,
		HasSyncParquet:     true,
		SyncParquet:        false,
		StandbyReceiver:    "silent_drop",
		HasInsecureSkipTLS: true,
		InsecureSkipTLS:    true,
	})
	if loaded.Enable || loaded.Priority != ha.PriorityPrimary || loaded.HeartbeatSec != 10 || loaded.SyncParquet || !loaded.InsecureSkipVerify {
		t.Errorf("ApplyOverrides mismatch: %+v", loaded)
	}
}

func TestHMACAuthenticatorAndReplayProtection(t *testing.T) {
	sec, _ := ha.GenerateSecret()
	cfg := ha.DefaultConfig()
	cfg.Enable = true
	cfg.Secret = sec
	cfg.PeerURL = "http://127.0.0.1:8080"

	auth := ha.NewAuthenticator()

	payload := []byte(`{"role":"active"}`)
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/ha/peer/heartbeat?foo=bar", bytes.NewReader(payload))
	if err := ha.SignRequest(req, payload, sec); err != nil {
		t.Fatalf("SignRequest: %v", err)
	}

	// 1. Valid request from allowed IP succeeds
	gotBody, err := auth.VerifyRequest(req, "127.0.0.1:54321", cfg)
	if err != nil {
		t.Fatalf("VerifyRequest valid failed: %v", err)
	}
	if string(gotBody) != string(payload) {
		t.Errorf("body mismatch: got %q", string(gotBody))
	}

	// 2. Replaying the exact same signed request is blocked by Nonce cache
	reqReplay := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/ha/peer/heartbeat?foo=bar", bytes.NewReader(payload))
	reqReplay.Header = req.Header.Clone()
	if _, err := auth.VerifyRequest(reqReplay, "127.0.0.1:54321", cfg); err != ha.ErrReplayDetected {
		t.Errorf("expected ErrReplayDetected, got %v", err)
	}

	// 3. Disallowed remote IP is rejected
	reqBadIP := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/ha/peer/heartbeat", bytes.NewReader(payload))
	_ = ha.SignRequest(reqBadIP, payload, sec)
	if _, err := auth.VerifyRequest(reqBadIP, "198.51.100.77:40000", cfg); err != ha.ErrPeerIPForbidden {
		t.Errorf("expected ErrPeerIPForbidden, got %v", err)
	}

	// 4. AllowedPeerIPs CIDR permits matching subnet
	cfgCIDR := cfg
	cfgCIDR.AllowedPeerIPs = "198.51.100.0/24"
	reqCIDR := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/ha/peer/heartbeat", bytes.NewReader(payload))
	_ = ha.SignRequest(reqCIDR, payload, sec)
	if _, err := auth.VerifyRequest(reqCIDR, "198.51.100.77:40000", cfgCIDR); err != nil {
		t.Errorf("expected CIDR peer to succeed, got %v", err)
	}

	// 5. Wrong secret is rejected
	reqBadSig := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/ha/peer/heartbeat", bytes.NewReader(payload))
	_ = ha.SignRequest(reqBadSig, payload, "wrong-secret")
	if _, err := auth.VerifyRequest(reqBadSig, "127.0.0.1:54321", cfg); err != ha.ErrInvalidSig {
		t.Errorf("expected ErrInvalidSig, got %v", err)
	}

	// 6. Expired timestamp is rejected
	reqOld := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/ha/peer/heartbeat", bytes.NewReader(payload))
	_ = ha.SignRequest(reqOld, payload, sec)
	reqOld.Header.Set(ha.HeaderTimestamp, "1000000")
	if _, err := auth.VerifyRequest(reqOld, "127.0.0.1:54321", cfg); err != ha.ErrTimestampSkew {
		t.Errorf("expected ErrTimestampSkew, got %v", err)
	}
}

func TestReplicationFailoverSwitchoverAndSplitBrain(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dir1 := t.TempDir()
	dir2 := t.TempDir()
	sec, _ := ha.GenerateSecret()

	store1, err := bbolt.New(filepath.Join(dir1, "twsnmpneo.db"))
	if err != nil {
		t.Fatalf("store1: %v", err)
	}
	defer store1.Close()

	pq1, err := parquet.New(parquet.Config{Dir: filepath.Join(dir1, "logs"), BufferInterval: time.Hour})
	if err != nil {
		t.Fatalf("pq1: %v", err)
	}
	defer pq1.Close()

	store2, err := bbolt.New(filepath.Join(dir2, "twsnmpneo.db"))
	if err != nil {
		t.Fatalf("store2: %v", err)
	}
	defer store2.Close()

	pq2, err := parquet.New(parquet.Config{Dir: filepath.Join(dir2, "logs"), BufferInterval: time.Hour})
	if err != nil {
		t.Fatalf("pq2: %v", err)
	}
	defer pq2.Close()

	// Seed node, asset, and Parquet log on Node 1 (Active)
	if err := store1.SaveNode(ctx, &datastore.NodeEnt{
		ID:   "node-core-sw",
		Name: "CoreSwitch-1",
		IP:   "10.0.0.1",
	}); err != nil {
		t.Fatalf("SaveNode: %v", err)
	}
	_ = os.MkdirAll(filepath.Join(dir1, "images"), 0755)
	_ = os.WriteFile(filepath.Join(dir1, "images", "router.png"), []byte("pngdata"), 0644)
	_ = pq1.WriteLog(&parquet.ParquetLogRecord{
		Time: time.Now().UnixNano(),
		Type: "syslog",
		Src:  "10.0.0.1",
		Log:  `{"message":"link up"}`,
	})
	if err := pq1.Flush(); err != nil {
		t.Fatalf("pq1.Flush: %v", err)
	}

	// Create stale parquet file on Node 2 to verify rotation pruning during sync
	_ = os.MkdirAll(filepath.Join(dir2, "logs", "syslog"), 0755)
	staleParquet := filepath.Join(dir2, "logs", "syslog", "syslog_20200101000000_deadbeef.parquet")
	_ = os.WriteFile(staleParquet, []byte("old"), 0644)

	var standby1, standby2 atomic.Bool
	var witnessOK atomic.Bool
	witnessOK.Store(true)

	mgr1, err := ha.NewManager(ha.Options{
		DataDir:  dir1,
		Version:  "v0.11.0-test",
		Store:    store1,
		LogStore: pq1,
		SetSubsystemsStandby: func(standby bool, _ string) {
			standby1.Store(standby)
		},
		WitnessChecker: func(_ context.Context, _ string) bool {
			return witnessOK.Load()
		},
	})
	if err != nil {
		t.Fatalf("NewManager 1: %v", err)
	}

	mgr2, err := ha.NewManager(ha.Options{
		DataDir:  dir2,
		Version:  "v0.11.0-test",
		Store:    store2,
		LogStore: pq2,
		SetSubsystemsStandby: func(standby bool, _ string) {
			standby2.Store(standby)
		},
		WitnessChecker: func(_ context.Context, _ string) bool {
			return witnessOK.Load()
		},
	})
	if err != nil {
		t.Fatalf("NewManager 2: %v", err)
	}

	srv1 := httptest.NewServer(newPeerTestHandler(mgr1))
	defer srv1.Close()
	srv2 := httptest.NewServer(newPeerTestHandler(mgr2))
	defer srv2.Close()

	// Configure Node 1 as Primary and Node 2 as Secondary
	if err := mgr1.UpdateConfig(ctx, ha.Config{
		Enable:          true,
		NodeID:          "node-1",
		Priority:        ha.PriorityPrimary,
		PeerURL:         srv2.URL,
		Secret:          sec,
		WitnessIPs:      "10.0.0.254",
		HeartbeatSec:    1,
		FailThreshold:   2,
		SyncIntervalSec: 60,
		SyncParquet:     true,
		StandbyReceiver: ha.StandbyReceiverSilentDrop,
	}); err != nil {
		t.Fatalf("UpdateConfig 1: %v", err)
	}

	if err := mgr2.UpdateConfig(ctx, ha.Config{
		Enable:          true,
		NodeID:          "node-2",
		Priority:        ha.PrioritySecondary,
		PeerURL:         srv1.URL,
		Secret:          sec,
		WitnessIPs:      "10.0.0.254",
		HeartbeatSec:    1,
		FailThreshold:   2,
		SyncIntervalSec: 60,
		SyncParquet:     true,
		StandbyReceiver: ha.StandbyReceiverSilentDrop,
	}); err != nil {
		t.Fatalf("UpdateConfig 2: %v", err)
	}

	// Wait until Node 1 elects itself Active and Node 2 stays Standby
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if mgr1.GetRole() == ha.RoleActive && mgr2.GetRole() == ha.RoleStandby {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if mgr1.GetRole() != ha.RoleActive || mgr2.GetRole() != ha.RoleStandby {
		t.Fatalf("expected node1=active, node2=standby; got node1=%s, node2=%s", mgr1.GetRole(), mgr2.GetRole())
	}
	if standby1.Load() || !standby2.Load() {
		t.Errorf("subsystem standby flags mismatch: s1=%v s2=%v", standby1.Load(), standby2.Load())
	}

	// Verify Path Traversal rejection on OpenSyncFile
	if _, _, err := mgr1.OpenSyncFile("images", "../ha.json"); err == nil {
		t.Fatalf("expected path traversal to be rejected")
	}

	// Trigger explicit SyncOnce on Standby (Node 2) and verify DB + Image + Parquet + stale pruning
	if err := mgr2.SyncOnce(ctx, false); err != nil {
		t.Fatalf("mgr2.SyncOnce failed: %v", err)
	}
	replicatedNode, err := store2.GetNode(ctx, "node-core-sw")
	if err != nil || replicatedNode == nil || replicatedNode.Name != "CoreSwitch-1" {
		t.Fatalf("expected CoreSwitch-1 replicated to store2, got %+v (err=%v)", replicatedNode, err)
	}
	imgBytes, err := os.ReadFile(filepath.Join(dir2, "images", "router.png"))
	if err != nil || string(imgBytes) != "pngdata" {
		t.Fatalf("expected router.png synced to dir2, err=%v", err)
	}
	if _, err := os.Stat(staleParquet); !os.IsNotExist(err) {
		t.Errorf("expected stale parquet file on Standby to be pruned")
	}
	pqLogs, err := pq2.Query(ctx, parquet.LogFilter{Type: "syslog", Limit: 10})
	if err != nil || len(pqLogs) != 1 {
		t.Fatalf("expected 1 synced syslog record in pq2, got %d (err=%v)", len(pqLogs), err)
	}

	// Planned Switchover initiated from Active (Node 1 -> Node 2 becomes Active!)
	swResp, err := mgr1.Switchover(ctx)
	if err != nil {
		t.Fatalf("Switchover failed: %v", err)
	}
	if swResp.Role != ha.RoleStandby || mgr1.GetRole() != ha.RoleStandby || mgr2.GetRole() != ha.RoleActive {
		t.Fatalf("post-switchover roles unexpected: n1=%s n2=%s", mgr1.GetRole(), mgr2.GetRole())
	}

	// Non-preemptive (nopreempt) check: even if a fresh Primary starts while Secondary is Active, Primary stays Standby!
	dir1Restart := dir1
	mgr1Restart, err := ha.NewManager(ha.Options{
		DataDir:  dir1Restart,
		Version:  "v0.11.0-test",
		Store:    store1,
		LogStore: pq1,
		WitnessChecker: func(_ context.Context, _ string) bool {
			return true
		},
	})
	if err != nil {
		t.Fatalf("mgr1Restart: %v", err)
	}
	mgr1Restart.Start(ctx)
	time.Sleep(300 * time.Millisecond)
	if mgr1Restart.GetRole() != ha.RoleStandby {
		t.Fatalf("nopreempt violated: restarted Primary became %s while peer was ACTIVE", mgr1Restart.GetRole())
	}

	// Split-Brain Witness Guard: shut down srv2 (current Active), set witnessOK=false -> mgr1 must NOT promote!
	witnessOK.Store(false)
	srv2.Close()
	mgr1.Start(ctx)
	time.Sleep(2500 * time.Millisecond)
	if mgr1.GetRole() != ha.RoleStandby {
		t.Fatalf("split-brain guard failed: promoted to %s despite Witness failure", mgr1.GetRole())
	}

	// Restore Witness reachability -> mgr1 automatically promotes to Active!
	witnessOK.Store(true)
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if mgr1.GetRole() == ha.RoleActive {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if mgr1.GetRole() != ha.RoleActive {
		t.Fatalf("expected automatic failover to ACTIVE once Witness succeeded, got %s", mgr1.GetRole())
	}
	if !mgr1.IsActiveForHealth() || mgr1.IsStandbyReadOnly() {
		t.Errorf("expected IsActiveForHealth=true and IsStandbyReadOnly=false on Active")
	}

	st1 := mgr1.GetStatus()
	if st1.Role != ha.RoleActive || st1.NodeID != "node-1" {
		t.Errorf("unexpected GetStatus: %+v", st1)
	}
}

func TestDualActiveResolutionAndStandbyInitiatedSwitchover(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dir1 := t.TempDir()
	dir2 := t.TempDir()
	sec, _ := ha.GenerateSecret()

	store1, _ := bbolt.New(filepath.Join(dir1, "twsnmpneo.db"))
	defer store1.Close()
	store2, _ := bbolt.New(filepath.Join(dir2, "twsnmpneo.db"))
	defer store2.Close()

	mgr1, _ := ha.NewManager(ha.Options{
		DataDir: dir1,
		Version: "v0.11.0-test",
		Store:   store1,
		WitnessChecker: func(_ context.Context, _ string) bool {
			return true
		},
	})
	mgr2, _ := ha.NewManager(ha.Options{
		DataDir: dir2,
		Version: "v0.11.0-test",
		Store:   store2,
		WitnessChecker: func(_ context.Context, _ string) bool {
			return true
		},
	})

	srv1 := httptest.NewServer(newPeerTestHandler(mgr1))
	defer srv1.Close()
	srv2 := httptest.NewServer(newPeerTestHandler(mgr2))
	defer srv2.Close()

	// Start both isolated first so both promote to Active (simulating network partition split-brain),
	// with mgr1 at Epoch 5 and mgr2 at Epoch 2
	_ = mgr1.UpdateConfig(ctx, ha.Config{
		Enable:        true,
		NodeID:        "node-1",
		Priority:      ha.PriorityPrimary,
		PeerURL:       "http://127.0.0.1:1", // unreachable initially
		Secret:        sec,
		HeartbeatSec:  1,
		FailThreshold: 1,
		Epoch:         5,
	})
	_ = mgr2.UpdateConfig(ctx, ha.Config{
		Enable:        true,
		NodeID:        "node-2",
		Priority:      ha.PrioritySecondary,
		PeerURL:       "http://127.0.0.1:1", // unreachable initially
		Secret:        sec,
		HeartbeatSec:  1,
		FailThreshold: 1,
		Epoch:         2,
	})
	mgr1.Start(ctx)
	mgr2.Start(ctx)

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if mgr1.GetRole() == ha.RoleActive && mgr2.GetRole() == ha.RoleActive {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if mgr1.GetRole() != ha.RoleActive || mgr2.GetRole() != ha.RoleActive {
		t.Fatalf("expected simulated dual-active before partition heal, got n1=%s n2=%s", mgr1.GetRole(), mgr2.GetRole())
	}

	// Heal partition: point both to each other -> mgr2 (lower epoch) must auto-demote to Standby!
	c1 := mgr1.GetConfig()
	c1.PeerURL = srv2.URL
	_ = mgr1.UpdateConfig(ctx, c1)

	c2 := mgr2.GetConfig()
	c2.PeerURL = srv1.URL
	_ = mgr2.UpdateConfig(ctx, c2)

	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if mgr1.GetRole() == ha.RoleActive && mgr2.GetRole() == ha.RoleStandby {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if mgr1.GetRole() != ha.RoleActive || mgr2.GetRole() != ha.RoleStandby {
		t.Fatalf("expected dual-active tie-break n1=active n2=standby, got n1=%s n2=%s", mgr1.GetRole(), mgr2.GetRole())
	}

	// Now trigger Switchover from Standby side (mgr2)!
	swResp, err := mgr2.Switchover(ctx)
	if err != nil {
		t.Fatalf("Standby-initiated Switchover failed: %v", err)
	}
	if swResp.Role != ha.RoleActive || mgr2.GetRole() != ha.RoleActive || mgr1.GetRole() != ha.RoleStandby {
		t.Fatalf("expected Standby-initiated Switchover to make n2=active n1=standby, got n1=%s n2=%s", mgr1.GetRole(), mgr2.GetRole())
	}

	// Test Witness fallback to monitored nodes when WitnessIPs is empty + defaultWitnessCheck TCP host:port
	tcpLn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer tcpLn.Close()
	tcpHostPort := tcpLn.Listener.Addr().String()

	dir3 := t.TempDir()
	store3, _ := bbolt.New(filepath.Join(dir3, "twsnmpneo.db"))
	defer store3.Close()
	_ = store3.SaveNode(ctx, &datastore.NodeEnt{ID: "n1", Name: "N1", IP: "192.0.2.10"})

	mgr3, _ := ha.NewManager(ha.Options{
		DataDir: dir3,
		Version: "v0.11.0-test",
		Store:   store3,
	})
	_ = mgr3.UpdateConfig(ctx, ha.Config{
		Enable:        true,
		NodeID:        "node-3",
		Priority:      ha.PriorityPrimary,
		Secret:        sec,
		WitnessIPs:    tcpHostPort,
		HeartbeatSec:  1,
		FailThreshold: 1,
	})
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if mgr3.GetRole() == ha.RoleActive {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if mgr3.GetRole() != ha.RoleActive {
		t.Errorf("expected mgr3 with reachable TCP host:port Witness to become ACTIVE, got %s", mgr3.GetRole())
	}

	// Disable HA via UpdateConfig -> returns to standalone
	if err := mgr3.UpdateConfig(ctx, ha.Config{Enable: false}); err != nil {
		t.Fatalf("UpdateConfig disable HA: %v", err)
	}
	if mgr3.GetRole() != ha.RoleStandalone || !mgr3.IsActiveForHealth() {
		t.Errorf("expected standalone after disabling HA, got %s", mgr3.GetRole())
	}
}

func TestPeerSecretMismatchErrorStatus(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dir1 := t.TempDir()
	store1, err := bbolt.New(filepath.Join(dir1, "twsnmpneo.db"))
	if err != nil {
		t.Fatalf("bbolt 1: %v", err)
	}
	defer store1.Close()

	dir2 := t.TempDir()
	store2, err := bbolt.New(filepath.Join(dir2, "twsnmpneo.db"))
	if err != nil {
		t.Fatalf("bbolt 2: %v", err)
	}
	defer store2.Close()

	mgr1, _ := ha.NewManager(ha.Options{DataDir: dir1, Store: store1})
	mgr2, _ := ha.NewManager(ha.Options{DataDir: dir2, Store: store2})

	jsonPeerHandler := func(m *ha.Manager) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := m.Auth().VerifyRequest(r, r.RemoteAddr, m.GetConfig())
			if err != nil {
				if err == ha.ErrInvalidSig || err == ha.ErrTimestampSkew {
					m.RecordPeerAuthError(err)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			var req ha.HeartbeatPayload
			_ = json.Unmarshal(body, &req)
			resp := m.HandlePeerHeartbeat(r.Context(), req)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		})
	}

	srv1 := httptest.NewServer(jsonPeerHandler(mgr1))
	defer srv1.Close()
	srv2 := httptest.NewServer(jsonPeerHandler(mgr2))
	defer srv2.Close()

	sec1, _ := ha.GenerateSecret()
	sec2, _ := ha.GenerateSecret()

	_ = mgr1.UpdateConfig(ctx, ha.Config{
		Enable:        true,
		NodeID:        "node-1",
		Priority:      ha.PriorityPrimary,
		PeerURL:       srv2.URL,
		Secret:        sec1,
		HeartbeatSec:  1,
		FailThreshold: 3,
	})
	_ = mgr2.UpdateConfig(ctx, ha.Config{
		Enable:        true,
		NodeID:        "node-2",
		Priority:      ha.PrioritySecondary,
		PeerURL:       srv1.URL,
		Secret:        sec2,
		HeartbeatSec:  1,
		FailThreshold: 3,
	})
	mgr1.Start(ctx)
	mgr2.Start(ctx)

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		st1 := mgr1.GetStatus()
		st2 := mgr2.GetStatus()
		if strings.Contains(st1.LastPeerError, ha.ErrInvalidSig.Error()) &&
			strings.Contains(st2.LastPeerError, ha.ErrInvalidSig.Error()) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(mgr1.GetStatus().LastPeerError, ha.ErrInvalidSig.Error()) {
		t.Fatalf("expected mgr1 LastPeerError to contain %q, got %q", ha.ErrInvalidSig.Error(), mgr1.GetStatus().LastPeerError)
	}
	if !strings.Contains(mgr2.GetStatus().LastPeerError, ha.ErrInvalidSig.Error()) {
		t.Fatalf("expected mgr2 LastPeerError to contain %q, got %q", ha.ErrInvalidSig.Error(), mgr2.GetStatus().LastPeerError)
	}

	// Align secrets and confirm LastPeerError clears once communication succeeds
	c2 := mgr2.GetConfig()
	c2.Secret = sec1
	_ = mgr2.UpdateConfig(ctx, c2)

	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		st1 := mgr1.GetStatus()
		st2 := mgr2.GetStatus()
		if st1.PeerReachable && st2.PeerReachable && st1.LastPeerError == "" && st2.LastPeerError == "" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if st1 := mgr1.GetStatus(); !st1.PeerReachable || st1.LastPeerError != "" {
		t.Fatalf("expected mgr1 to recover and clear LastPeerError, got reachable=%v err=%q", st1.PeerReachable, st1.LastPeerError)
	}
	if st2 := mgr2.GetStatus(); !st2.PeerReachable || st2.LastPeerError != "" {
		t.Fatalf("expected mgr2 to recover and clear LastPeerError, got reachable=%v err=%q", st2.PeerReachable, st2.LastPeerError)
	}
}

func TestValidatePeerURL(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"  ", ""},
		{"https://192.168.1.102:8080/", "https://192.168.1.102:8080"},
		{"HTTP://peer.local:8080", "http://peer.local:8080"},
	}
	for _, tc := range valid {
		got, err := ha.ValidatePeerURL(tc.in)
		if err != nil {
			t.Fatalf("ValidatePeerURL(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ValidatePeerURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"ftp://192.168.1.10:21",
		"https://user:pass@192.168.1.10:8080",
		"https://192.168.1.10:8080/extra",
		"https://192.168.1.10:8080?foo=bar",
		"https://192.168.1.10:8080#frag",
		"http://169.254.169.254",
		"https://",
	}
	for _, in := range invalid {
		if _, err := ha.ValidatePeerURL(in); err == nil {
			t.Fatalf("ValidatePeerURL(%q) expected error, got nil", in)
		}
	}
}

func TestHAPeerConnectionReuse(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dirActive := t.TempDir()
	storeActive, err := bbolt.New(filepath.Join(dirActive, "twsnmpneo.db"))
	if err != nil {
		t.Fatalf("bbolt active: %v", err)
	}
	defer storeActive.Close()

	dirStandby := t.TempDir()
	storeStandby, err := bbolt.New(filepath.Join(dirStandby, "twsnmpneo.db"))
	if err != nil {
		t.Fatalf("bbolt standby: %v", err)
	}
	defer storeStandby.Close()

	sec, err := ha.GenerateSecret()
	if err != nil {
		t.Fatalf("GenerateSecret: %v", err)
	}

	mgrActive, err := ha.NewManager(ha.Options{DataDir: dirActive, Store: storeActive})
	if err != nil {
		t.Fatalf("NewManager active: %v", err)
	}
	mgrStandby, err := ha.NewManager(ha.Options{DataDir: dirStandby, Store: storeStandby})
	if err != nil {
		t.Fatalf("NewManager standby: %v", err)
	}

	var newConns atomic.Int32
	var reqCount atomic.Int32
	baseHandler := newPeerTestHandler(mgrActive)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCount.Add(1)
		baseHandler.ServeHTTP(w, r)
	}))
	srv.Config.ConnState = func(_ net.Conn, st http.ConnState) {
		if st == http.StateNew {
			newConns.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()

	if err := mgrActive.UpdateConfig(ctx, ha.Config{
		Enable:        true,
		NodeID:        "active-1",
		Priority:      ha.PriorityPrimary,
		Secret:        sec,
		HeartbeatSec:  60,
		FailThreshold: 3,
	}); err != nil {
		t.Fatalf("UpdateConfig active: %v", err)
	}
	if err := mgrStandby.UpdateConfig(ctx, ha.Config{
		Enable:        true,
		NodeID:        "standby-1",
		Priority:      ha.PrioritySecondary,
		PeerURL:       srv.URL,
		Secret:        sec,
		HeartbeatSec:  60,
		FailThreshold: 3,
	}); err != nil {
		t.Fatalf("UpdateConfig standby: %v", err)
	}

	// Execute 6 sequential SyncOnce pulls (12 HTTP requests: 6 snapshots + 6 manifests)
	for i := 0; i < 6; i++ {
		if err := mgrStandby.SyncOnce(ctx, false); err != nil {
			t.Fatalf("SyncOnce #%d failed: %v", i+1, err)
		}
	}

	if gotReqs := reqCount.Load(); gotReqs < 12 {
		t.Fatalf("expected at least 12 peer HTTP requests, got %d", gotReqs)
	}
	if gotConns := newConns.Load(); gotConns > 2 {
		t.Fatalf("expected persistent HTTP keep-alive connection reuse (<=2 TCP connections across %d requests), got %d new TCP connections", reqCount.Load(), gotConns)
	}
}


