package topology

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

const (
	maxAutoSnapshots        = 100
	defaultARPDebounce      = 60 * time.Second
)

// DriftMonitor tracks continuous topology drift against NetJSON snapshots and
// emits topology_drift EventLogs when structural changes are detected.
type DriftMonitor struct {
	mu           sync.Mutex
	lastARPCheck map[string]time.Time
	debounce     time.Duration
}

// NewDriftMonitor creates a DriftMonitor with default ARP event debouncing.
func NewDriftMonitor() *DriftMonitor {
	return &DriftMonitor{
		lastARPCheck: make(map[string]time.Time),
		debounce:     defaultARPDebounce,
	}
}

// EvaluateAndRecordDrift compares the current topology NetJSON against the latest saved snapshot.
// If no snapshot exists, it saves an initial baseline snapshot and returns drifted=false.
// If structural changes (added/removed nodes or links) exist, it records a new snapshot
// (pruning snapshots beyond maxAutoSnapshots), emits a warn EventLog, and returns drifted=true.
func (m *DriftMonitor) EvaluateAndRecordDrift(
	ctx context.Context,
	store datastore.DataStore,
	label string,
) (*TopologyDiff, *datastore.TopologySnapshotEnt, bool, error) {
	if store == nil {
		return nil, nil, false, fmt.Errorf("store is nil")
	}

	nodes, err := store.ListNodes(ctx)
	if err != nil {
		return nil, nil, false, err
	}
	networks, err := store.ListNetworks(ctx)
	if err != nil {
		return nil, nil, false, err
	}
	lines, err := store.ListLines(ctx)
	if err != nil {
		return nil, nil, false, err
	}
	mapName := "TWSNMP NEO"
	if conf, err := store.GetMapConf(ctx); err == nil && conf != nil && conf.MapName != "" {
		mapName = conf.MapName
	}

	currentGraph := BuildNetJSON(nodes, networks, lines, nil, mapName, false)
	snaps, err := store.ListTopologySnapshots(ctx)
	if err != nil {
		return nil, nil, false, err
	}

	saveSnapshot := func(snapLabel string) (*datastore.TopologySnapshotEnt, error) {
		raw, err := json.Marshal(currentGraph)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(snapLabel) == "" {
			snapLabel = "auto-drift " + time.Now().Format("2006-01-02 15:04:05")
		}
		snap := &datastore.TopologySnapshotEnt{
			Time:      time.Now().UnixNano(),
			Label:     snapLabel,
			NodeCount: len(currentGraph.Nodes),
			LinkCount: len(currentGraph.Links),
			GraphJSON: string(raw),
		}
		if err := store.SaveTopologySnapshot(ctx, snap); err != nil {
			return nil, err
		}
		// Enforce snapshot retention ceiling
		if allSnaps, err := store.ListTopologySnapshots(ctx); err == nil && len(allSnaps) > maxAutoSnapshots {
			for _, old := range allSnaps[maxAutoSnapshots:] {
				_ = store.DeleteTopologySnapshot(ctx, old.ID)
			}
		}
		snap.GraphJSON = ""
		return snap, nil
	}

	// No baseline snapshot yet -> create baseline without emitting drift alarm
	if len(snaps) == 0 {
		snap, err := saveSnapshot(firstNonEmpty(label, "baseline"))
		return &TopologyDiff{}, snap, false, err
	}

	latestMeta := snaps[0]
	latestSnap, err := store.GetTopologySnapshot(ctx, latestMeta.ID)
	if err != nil {
		return nil, nil, false, err
	}
	var prevGraph NetJSONGraph
	if latestSnap.GraphJSON != "" {
		_ = json.Unmarshal([]byte(latestSnap.GraphJSON), &prevGraph)
	}

	diff := ComputeDiff(&prevGraph, currentGraph)
	hasStructuralDrift := diff.Summary.AddedNodes > 0 ||
		diff.Summary.RemovedNodes > 0 ||
		diff.Summary.AddedLinks > 0 ||
		diff.Summary.RemovedLinks > 0

	if !hasStructuralDrift {
		return diff, nil, false, nil
	}

	snap, err := saveSnapshot(label)
	if err != nil {
		return diff, nil, true, err
	}

	_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
		Time:  time.Now().UnixNano(),
		Type:  "topology_drift",
		Level: "warn",
		Event: fmt.Sprintf("Topology drift detected: +%d/-%d nodes, +%d/-%d links (snapshot=%s)",
			diff.Summary.AddedNodes, diff.Summary.RemovedNodes,
			diff.Summary.AddedLinks, diff.Summary.RemovedLinks,
			snap.ID),
	})

	return diff, snap, true, nil
}

// HandleARPEvent provides a debounced trigger invoked on ARP Watch new-device or MAC-change events.
func (m *DriftMonitor) HandleARPEvent(ctx context.Context, store datastore.DataStore, ip, mac, state string) bool {
	if store == nil || ip == "" {
		return false
	}
	m.mu.Lock()
	if last, ok := m.lastARPCheck[ip]; ok && time.Since(last) < m.debounce {
		m.mu.Unlock()
		return false
	}
	m.lastARPCheck[ip] = time.Now()
	m.mu.Unlock()

	_, _, drifted, _ := m.EvaluateAndRecordDrift(ctx, store, fmt.Sprintf("arp-trigger %s (%s)", ip, state))
	return drifted
}

// ExplainLinkRuleBased builds a clear, deterministic Japanese or English explanation of a candidate
// link's confidence score, evidence sources, and approval recommendation (used directly when offline
// or as structured context for tensai/LLM explanations).
func ExplainLinkRuleBased(link NeighborLineEnt, lang string) string {
	isJa := strings.HasPrefix(strings.ToLower(lang), "ja")
	pct := int(link.ConfidenceScore * 100)
	layer := normalizeLayerStr(link.Layer)

	var evLines []string
	for _, ev := range link.Evidences {
		line := fmt.Sprintf("- `%s` (%d%%)", ev.Source, int(ev.Score*100))
		if ev.Detail != "" {
			line += " — " + ev.Detail
		}
		evLines = append(evLines, line)
	}
	if len(evLines) == 0 {
		evLines = append(evLines, fmt.Sprintf("- `%s`", firstNonEmpty(link.Reason, link.Info, "heuristic")))
	}

	if isJa {
		rec := "手動確認後に承認することを推奨します（中〜低信頼度）。"
		if link.ConfidenceScore >= StrictConfidenceThreshold || link.Confidence == "strict" {
			rec = "高信頼度のため自動接続・承認して問題ありません。"
		}
		return fmt.Sprintf(
			"### トポロジーリンク根拠サマリー\n\n"+
				"- **接続**: `%s` ⇄ `%s`\n"+
				"- **レイヤー**: `%s`\n"+
				"- **判定理由**: %s\n"+
				"- **統合信頼度スコア**: **%d%%** (`%s`)\n"+
				"- **推奨アクション**: %s\n\n"+
				"#### 観測された証拠 (Evidences)\n%s",
			link.NodeID1, link.NodeID2, layer, firstNonEmpty(link.Reason, link.Info), pct, link.Confidence, rec,
			strings.Join(evLines, "\n"),
		)
	}

	rec := "Review manually before approving (medium/low confidence)."
	if link.ConfidenceScore >= StrictConfidenceThreshold || link.Confidence == "strict" {
		rec = "High confidence; safe to approve and connect."
	}
	return fmt.Sprintf(
		"### Topology Link Evidence Summary\n\n"+
			"- **Endpoints**: `%s` ⇄ `%s`\n"+
			"- **Layer**: `%s`\n"+
			"- **Primary Reason**: %s\n"+
			"- **Fused Confidence**: **%d%%** (`%s`)\n"+
			"- **Recommendation**: %s\n\n"+
			"#### Observed Evidences\n%s",
		link.NodeID1, link.NodeID2, layer, firstNonEmpty(link.Reason, link.Info), pct, link.Confidence, rec,
		strings.Join(evLines, "\n"),
	)
}
