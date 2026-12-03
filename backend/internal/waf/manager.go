package waf

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync/atomic"

	corazaconf "github.com/corazawaf/coraza-coreruleset/coraza/v3"
	crs "github.com/corazawaf/coraza-coreruleset/crs/v4"
	"github.com/corazawaf/coraza/v3"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/parquet"
)

type compiledState struct {
	waf         coraza.WAF
	conf        datastore.WAFConfEnt
	trustedNets []*net.IPNet
	allowedNets []*net.IPNet
}

// Manager manages the lifecycle and hot-reloading of the Coraza WAF instance.
type Manager struct {
	store    datastore.DataStore
	logStore *parquet.Store
	active   atomic.Pointer[compiledState]
	stats    wafStats
}

// NewManager initializes a WAF Manager from the datastore configuration.
// If WAF mode is "off", no Coraza engine is compiled (zero memory/startup overhead).
func NewManager(ctx context.Context, store datastore.DataStore, logStore *parquet.Store) (*Manager, error) {
	m := &Manager{store: store, logStore: logStore}
	conf := datastore.DefaultWAFConf()
	if store != nil {
		if loaded, err := store.GetWAFConf(ctx); err == nil && loaded != nil {
			conf = *loaded
		}
	}
	if err := m.ApplyConfig(conf); err != nil {
		return nil, err
	}
	return m, nil
}

// ApplyConfig validates, dry-run compiles (when enabled), and atomically swaps the active WAF state.
func (m *Manager) ApplyConfig(conf datastore.WAFConfEnt) error {
	if err := datastore.NormalizeWAFConf(&conf); err != nil {
		return err
	}
	trustedNets, err := parseCIDRList(conf.TrustedProxies)
	if err != nil {
		return err
	}
	allowedNets, err := parseCIDRList(conf.AllowedIPs)
	if err != nil {
		return err
	}

	nextState := &compiledState{
		conf:        conf,
		trustedNets: trustedNets,
		allowedNets: allowedNets,
	}

	if conf.Mode != "off" {
		w, err := buildCorazaWAF(conf)
		if err != nil {
			return fmt.Errorf("compile coraza WAF: %w", err)
		}
		nextState.waf = w
	}

	m.active.Store(nextState)
	return nil
}

// ReloadFromStore reloads WAFConfEnt from datastore and applies it (used e.g. on HA failover).
func (m *Manager) ReloadFromStore(ctx context.Context) error {
	if m.store == nil {
		return nil
	}
	conf, err := m.store.GetWAFConf(ctx)
	if err != nil || conf == nil {
		return err
	}
	return m.ApplyConfig(*conf)
}

// GetConfig returns a copy of the currently active WAF configuration.
func (m *Manager) GetConfig() datastore.WAFConfEnt {
	state := m.active.Load()
	if state == nil {
		return datastore.DefaultWAFConf()
	}
	c := state.conf
	c.TrustedProxies = append([]string{}, c.TrustedProxies...)
	c.AllowedIPs = append([]string{}, c.AllowedIPs...)
	c.ExcludedPaths = append([]string{}, c.ExcludedPaths...)
	c.DisabledRuleIDs = append([]int{}, c.DisabledRuleIDs...)
	return c
}

// GetSummary returns runtime WAF status and counters.
func (m *Manager) GetSummary() WAFStatus {
	state := m.active.Load()
	mode := "off"
	active := false
	if state != nil {
		mode = state.conf.Mode
		active = state.waf != nil && mode != "off"
	}
	m.stats.eventsMu.Lock()
	evCount := len(m.stats.events)
	m.stats.eventsMu.Unlock()

	return WAFStatus{
		Mode:             mode,
		Active:           active,
		Checked:          m.stats.checked.Load(),
		Detected:         m.stats.detected.Load(),
		Blocked:          m.stats.blocked.Load(),
		RateLimitedDrops: m.stats.rateLimitedDrops.Load(),
		RecentEventCount: evCount,
	}
}

// GetEvents returns recent summarized WAF events (newest first).
func (m *Manager) GetEvents() []WAFEventEnt {
	return m.stats.getEvents()
}

// ResetStats clears runtime counters and the recent event buffer.
func (m *Manager) ResetStats() {
	m.stats.reset()
}

func buildCorazaWAF(conf datastore.WAFConfEnt) (coraza.WAF, error) {
	bodyLimitBytes := conf.MaxRequestBodyKB * 1024
	inMemoryLimitBytes := bodyLimitBytes
	if inMemoryLimitBytes > 131072 {
		inMemoryLimitBytes = 131072
	}
	engineDirective := "SecRuleEngine DetectionOnly"
	if conf.Mode == "on" {
		engineDirective = "SecRuleEngine On"
	}

	var sb strings.Builder
	sb.WriteString("Include @coraza.conf-recommended\n")
	sb.WriteString("SecResponseBodyAccess Off\n")
	sb.WriteString("SecRequestBodyAccess On\n")
	sb.WriteString(fmt.Sprintf("SecRequestBodyInMemoryLimit %d\n", inMemoryLimitBytes))
	sb.WriteString(fmt.Sprintf("SecRequestBodyLimit %d\n", bodyLimitBytes))
	sb.WriteString(fmt.Sprintf("SecRequestBodyNoFilesLimit %d\n", bodyLimitBytes))
	sb.WriteString("SecRequestBodyLimitAction ProcessPartial\n")
	sb.WriteString(engineDirective + "\n")
	sb.WriteString("Include @crs-setup.conf.example\n")
	sb.WriteString(fmt.Sprintf(
		"SecAction \"id:1900990,phase:1,nolog,pass,t:none,setvar:tx.blocking_paranoia_level=%d,setvar:tx.inbound_anomaly_score_threshold=%d\"\n",
		conf.ParanoiaLevel,
		conf.InboundAnomalyThreshold,
	))
	sb.WriteString("Include @owasp_crs/*.conf\n")

	if conf.ApplyTWSNMPPreset {
		// Allow direct numeric IP Host headers (920350) and REST methods PUT/DELETE/PATCH (911100).
		sb.WriteString("SecRuleRemoveById 920350 911100\n")
	}

	if len(conf.DisabledRuleIDs) > 0 {
		ids := make([]string, len(conf.DisabledRuleIDs))
		for i, id := range conf.DisabledRuleIDs {
			ids[i] = fmt.Sprintf("%d", id)
		}
		sb.WriteString("SecRuleRemoveById " + strings.Join(ids, " ") + "\n")
	}

	cfg := coraza.NewWAFConfig().
		WithRootFS(newCombinedFS(corazaconf.FS, crs.FS)).
		WithDirectives(sb.String())

	return coraza.NewWAF(cfg)
}

func parseCIDRList(items []string) ([]*net.IPNet, error) {
	nets := make([]*net.IPNet, 0, len(items))
	for _, s := range items {
		if strings.Contains(s, "/") {
			_, ipNet, err := net.ParseCIDR(s)
			if err != nil {
				return nil, fmt.Errorf("invalid CIDR %q: %w", s, err)
			}
			nets = append(nets, ipNet)
		} else {
			ip := net.ParseIP(s)
			if ip == nil {
				return nil, fmt.Errorf("invalid IP %q", s)
			}
			maskBits := 32
			if ip.To4() == nil {
				maskBits = 128
			}
			nets = append(nets, &net.IPNet{
				IP:   ip,
				Mask: net.CIDRMask(maskBits, maskBits),
			})
		}
	}
	return nets, nil
}
