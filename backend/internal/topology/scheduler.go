package topology

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

// TopologyJobKind identifies the four decoupled Netdisco-style background collection jobs.
type TopologyJobKind string

const (
	JobDiscover  TopologyJobKind = "discover"  // Device identity, ports, LLDP/CDP/STP (daily/manual)
	JobMacsuck   TopologyJobKind = "macsuck"   // FDB / VLAN MAC table collection (15-30m)
	JobArpnip    TopologyJobKind = "arpnip"    // ARP & IPv6 NDP collection (15-30m)
	JobRouteWalk TopologyJobKind = "routewalk" // OSPF / BGP / IS-IS / Route table collection (60m)
)

// SchedulerConfig controls intervals, concurrency, and backoff for background topology jobs.
type SchedulerConfig struct {
	MaxConcurrency    int
	DiscoverInterval  time.Duration
	MacsuckInterval   time.Duration
	ArpnipInterval    time.Duration
	RouteWalkInterval time.Duration
	BaseBackoff       time.Duration
	MaxBackoff        time.Duration
	MaxJitter         time.Duration
}

// DefaultSchedulerConfig returns safe production defaults for large networks.
func DefaultSchedulerConfig() SchedulerConfig {
	return SchedulerConfig{
		MaxConcurrency:    16,
		DiscoverInterval:  24 * time.Hour,
		MacsuckInterval:   20 * time.Minute,
		ArpnipInterval:    20 * time.Minute,
		RouteWalkInterval: 60 * time.Minute,
		BaseBackoff:       30 * time.Second,
		MaxBackoff:        30 * time.Minute,
		MaxJitter:         500 * time.Millisecond,
	}
}

// JobRunStat tracks runtime telemetry for a single job kind.
type JobRunStat struct {
	Kind         TopologyJobKind `json:"kind"`
	Running      bool            `json:"running"`
	LastRunStart int64           `json:"last_run_start"`
	LastRunEnd   int64           `json:"last_run_end"`
	LastSuccess  int             `json:"last_success"`
	LastFailed   int             `json:"last_failed"`
	LastSkipped  int             `json:"last_skipped"`
	LastError    string          `json:"last_error,omitempty"`
}

// SchedulerStatus exposes the health and progress of all 4 topology jobs.
type SchedulerStatus struct {
	Paused bool                        `json:"paused"`
	Jobs   map[TopologyJobKind]JobRunStat `json:"jobs"`
}

type hostBackoffState struct {
	failures    int
	nextAllowed time.Time
}

// DeviceJobFunc executes a single job kind against one target network device.
type DeviceJobFunc func(ctx context.Context, kind TopologyJobKind, nw *datastore.NetworkEnt) error

// TopologyScheduler decouples Discover, Macsuck, Arpnip, and RouteWalk into independent
// rate-limited worker pools with per-host mutual exclusion and exponential backoff.
type TopologyScheduler struct {
	store datastore.DataStore
	cfg   SchedulerConfig
	exec  DeviceJobFunc
	nowFn func() time.Time

	sem       chan struct{}
	hostLocks sync.Map // deviceKey -> *sync.Mutex

	mu          sync.Mutex
	stats       map[TopologyJobKind]*JobRunStat
	hostBackoff map[string]*hostBackoffState
}

// NewTopologyScheduler creates a scheduler with defaults and optional custom executor.
func NewTopologyScheduler(store datastore.DataStore, cfg SchedulerConfig, exec DeviceJobFunc) *TopologyScheduler {
	def := DefaultSchedulerConfig()
	if cfg.MaxConcurrency <= 0 {
		cfg.MaxConcurrency = def.MaxConcurrency
	}
	if cfg.DiscoverInterval <= 0 {
		cfg.DiscoverInterval = def.DiscoverInterval
	}
	if cfg.MacsuckInterval <= 0 {
		cfg.MacsuckInterval = def.MacsuckInterval
	}
	if cfg.ArpnipInterval <= 0 {
		cfg.ArpnipInterval = def.ArpnipInterval
	}
	if cfg.RouteWalkInterval <= 0 {
		cfg.RouteWalkInterval = def.RouteWalkInterval
	}
	if cfg.BaseBackoff <= 0 {
		cfg.BaseBackoff = def.BaseBackoff
	}
	if cfg.MaxBackoff <= 0 {
		cfg.MaxBackoff = def.MaxBackoff
	}

	s := &TopologyScheduler{
		store: store,
		cfg:   cfg,
		nowFn: time.Now,
		sem:   make(chan struct{}, cfg.MaxConcurrency),
		stats: map[TopologyJobKind]*JobRunStat{
			JobDiscover:  {Kind: JobDiscover},
			JobMacsuck:   {Kind: JobMacsuck},
			JobArpnip:    {Kind: JobArpnip},
			JobRouteWalk: {Kind: JobRouteWalk},
		},
		hostBackoff: make(map[string]*hostBackoffState),
	}
	if exec != nil {
		s.exec = exec
	} else {
		s.exec = s.defaultDeviceJob
	}
	return s
}

// Start launches the four independent periodic job loops until ctx is canceled.
func (s *TopologyScheduler) Start(ctx context.Context) {
	launch := func(kind TopologyJobKind, interval time.Duration) {
		go func() {
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if networkPaused.Load() {
						continue
					}
					_, _ = s.RunJob(ctx, kind)
				}
			}
		}()
	}

	launch(JobDiscover, s.cfg.DiscoverInterval)
	launch(JobMacsuck, s.cfg.MacsuckInterval)
	launch(JobArpnip, s.cfg.ArpnipInterval)
	launch(JobRouteWalk, s.cfg.RouteWalkInterval)
}

// GetStatus returns a thread-safe snapshot of scheduler job states.
func (s *TopologyScheduler) GetStatus() SchedulerStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := SchedulerStatus{
		Paused: networkPaused.Load(),
		Jobs:   make(map[TopologyJobKind]JobRunStat, len(s.stats)),
	}
	for k, v := range s.stats {
		out.Jobs[k] = *v
	}
	return out
}

// RunJob executes a single job kind across all managed networks respecting concurrency,
// per-host locking, HA pause state, and exponential backoff.
func (s *TopologyScheduler) RunJob(ctx context.Context, kind TopologyJobKind) (JobRunStat, error) {
	if networkPaused.Load() {
		return s.getJobStat(kind), nil
	}

	s.mu.Lock()
	st, ok := s.stats[kind]
	if !ok {
		st = &JobRunStat{Kind: kind}
		s.stats[kind] = st
	}
	if st.Running {
		snap := *st
		s.mu.Unlock()
		return snap, fmt.Errorf("topology job %s is already running", kind)
	}
	st.Running = true
	st.LastRunStart = s.nowFn().UnixNano()
	st.LastError = ""
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		st.Running = false
		st.LastRunEnd = s.nowFn().UnixNano()
		s.mu.Unlock()
	}()

	nets, err := s.store.ListNetworks(ctx)
	if err != nil {
		s.mu.Lock()
		st.LastError = err.Error()
		s.mu.Unlock()
		return s.getJobStat(kind), err
	}

	var (
		wg      sync.WaitGroup
		resMu   sync.Mutex
		success int
		failed  int
		skipped int
	)

	for _, nw := range nets {
		if nw == nil || nw.Unmanaged || nw.IP == "" {
			continue
		}
		if ctx.Err() != nil || networkPaused.Load() {
			break
		}

		hostKey := nw.ID
		if hostKey == "" {
			hostKey = nw.IP
		}
		if s.isInBackoff(hostKey) {
			resMu.Lock()
			skipped++
			resMu.Unlock()
			continue
		}

		select {
		case <-ctx.Done():
			break
		case s.sem <- struct{}{}:
		}

		wg.Add(1)
		targetNet := nw
		go func() {
			defer wg.Done()
			defer func() { <-s.sem }()

			if s.cfg.MaxJitter > 0 {
				jitter := time.Duration(rand.Int63n(int64(s.cfg.MaxJitter)))
				select {
				case <-ctx.Done():
					return
				case <-time.After(jitter):
				}
			}

			// Enforce 1 active SNMP/gNMI/SSH session per host at any time
			hLock := s.getHostLock(hostKey)
			hLock.Lock()
			defer hLock.Unlock()

			if ctx.Err() != nil || networkPaused.Load() {
				return
			}

			if err := s.exec(ctx, kind, targetNet); err != nil {
				s.recordHostFailure(hostKey)
				resMu.Lock()
				failed++
				resMu.Unlock()
				slog.Debug("Topology job device failed", "job", kind, "net", targetNet.Name, "ip", targetNet.IP, "err", err)
			} else {
				s.recordHostSuccess(hostKey)
				resMu.Lock()
				success++
				resMu.Unlock()
			}
		}()
	}

	wg.Wait()

	s.mu.Lock()
	st.LastSuccess = success
	st.LastFailed = failed
	st.LastSkipped = skipped
	s.mu.Unlock()

	return s.getJobStat(kind), nil
}

func (s *TopologyScheduler) getJobStat(kind TopologyJobKind) JobRunStat {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.stats[kind]; ok {
		return *st
	}
	return JobRunStat{Kind: kind}
}

func (s *TopologyScheduler) getHostLock(hostKey string) *sync.Mutex {
	val, _ := s.hostLocks.LoadOrStore(hostKey, &sync.Mutex{})
	return val.(*sync.Mutex)
}

func (s *TopologyScheduler) isInBackoff(hostKey string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.hostBackoff[hostKey]
	if !ok || b.failures == 0 {
		return false
	}
	return s.nowFn().Before(b.nextAllowed)
}

func (s *TopologyScheduler) recordHostFailure(hostKey string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.hostBackoff[hostKey]
	if !ok {
		b = &hostBackoffState{}
		s.hostBackoff[hostKey] = b
	}
	b.failures++
	shift := b.failures - 1
	if shift > 10 {
		shift = 10
	}
	delay := s.cfg.BaseBackoff * time.Duration(1<<shift)
	if delay > s.cfg.MaxBackoff {
		delay = s.cfg.MaxBackoff
	}
	b.nextAllowed = s.nowFn().Add(delay)
}

func (s *TopologyScheduler) recordHostSuccess(hostKey string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.hostBackoff, hostKey)
}

func (s *TopologyScheduler) defaultDeviceJob(ctx context.Context, kind TopologyJobKind, nw *datastore.NetworkEnt) error {
	agent := GetSNMPAgentForNetwork(nw, 3, 1)
	if agent == nil {
		return fmt.Errorf("invalid SNMP config for %s", nw.Name)
	}
	if err := agent.Connect(); err != nil {
		return err
	}
	defer func() {
		if agent.Conn != nil {
			_ = agent.Conn.Close()
		}
	}()
	adapter := &goSNMPAdapter{agent: agent, nw: nw}

	switch kind {
	case JobDiscover:
		ports, err := FetchNetworkPorts(ctx, nw, 3, 1)
		if err == nil && len(ports) > 0 && !nw.ManualLocked {
			nw.Ports = ports
			nw.Error = ""
			_ = s.store.SaveNetwork(ctx, nw)
		}
		return err
	case JobMacsuck:
		baseMap := make(map[int]int)
		_ = adapter.Walk(oidDot1dBasePortIfIndex, func(v gosnmp.SnmpPDU) error {
			if bp, ok := lastOIDInt(v.Name); ok {
				baseMap[bp] = int(gosnmp.ToBigInt(v.Value).Int64())
			}
			return nil
		})
		_ = CollectEnhancedFDBWithVLANs(adapter, baseMap)
		return nil
	case JobArpnip:
		_ = CollectNeighborsIPv4AndIPv6(adapter)
		return nil
	case JobRouteWalk:
		id, _, _ := CollectDeviceIdentitySNMP(adapter, "NET:"+nw.ID, nw.NodeID, nw.ID, nw.IP, nw.Name)
		localIPs := make(map[string]bool, len(id.IPs))
		for _, ip := range id.IPs {
			localIPs[ip] = true
		}
		_ = CollectL3RoutingSNMP(adapter, "NET:"+nw.ID, localIPs, s.nowFn().UnixNano())
		return nil
	default:
		return fmt.Errorf("unknown topology job kind: %s", kind)
	}
}
