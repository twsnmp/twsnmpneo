package topology

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
	"github.com/twsnmp/twsnmpneo/backend/internal/logreport"
)

func TestCollectPassiveTopology_FlowTwAgentOTelWiFi(t *testing.T) {
	ctx := context.Background()
	store, err := bbolt.New(t.TempDir() + "/passive.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	now := time.Now().UnixNano()
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "web-01", Name: "web-01", IP: "10.0.1.10", MAC: "02:00:00:00:01:10"})
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "db-01", Name: "db-01", IP: "10.0.1.20", MAC: "02:00:00:00:01:20"})
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "ap-01", Name: "ap-01", IP: "10.0.1.30", MAC: "02:00:00:00:01:30"})

	// 1. NetFlow / sFlow FlowEnt: web-01 -> db-01
	flowBytes, _ := json.Marshal(&logreport.FlowEnt{
		ID:           "10.0.1.10:10.0.1.20",
		Client:       "10.0.1.10",
		ClientNodeID: "web-01",
		Server:       "10.0.1.20",
		ServerNodeID: "db-01",
		Services:     map[string]int64{"postgres": 42},
		Bytes:        102400,
		Packets:      200,
		Count:        42,
		LastTime:     now,
	})
	_ = store.SaveLogReportData(ctx, logreport.KindFlow, map[string][]byte{"f1": flowBytes})

	// 2. twagentneo NIC info + TCP process connection: web-01 -> db-01 (reinforces Flow via Noisy-OR!)
	agentInfoBytes, _ := json.Marshal(&logreport.TwAgentInfoEnt{
		ID:       "agent-web-01",
		AgentID:  "agent-web-01",
		NodeID:   "web-01",
		Hostname: "web-01",
		IP:       "10.0.1.10",
		OS:       "linux",
		Interfaces: []logreport.TwAgentIfaceEnt{
			{Name: "eth0", MAC: "02:00:00:00:01:10", Addrs: []string{"10.0.1.10/24", "10.0.99.10/24"}},
		},
	})
	_ = store.SaveLogReportData(ctx, logreport.KindTwAgentInfo, map[string][]byte{"a1": agentInfoBytes})

	agentTCPBytes, _ := json.Marshal(&logreport.TwAgentTCPEnt{
		ID:       "tcp1",
		NodeID:   "web-01",
		Host:     "web-01",
		IP:       "10.0.1.10",
		Process:  "nginx",
		RemoteIP: "10.0.1.20",
		Services: []string{"5432/tcp"},
		Count:    15,
		LastTime: now,
	})
	_ = store.SaveLogReportData(ctx, logreport.KindTwAgentTCP, map[string][]byte{"t1": agentTCPBytes})

	// 3. twWifiScan WifiAPEnt: web-01 sensor observes ap-01 BSSID
	wifiBytes, _ := json.Marshal(&logreport.WifiAPEnt{
		ID:       "w1",
		Host:     "web-01",
		BSSID:    "02:00:00:00:01:30",
		SSID:     "CorpWiFi",
		Channel:  "36",
		LastTime: now,
	})
	_ = store.SaveLogReportData(ctx, logreport.KindWifiAP, map[string][]byte{"w1": wifiBytes})

	// 4. OpenTelemetry Trace DAG: web-01 -> db-01
	_ = store.SaveOTelTraces(ctx, []*datastore.OTelTraceEnt{
		{
			Bucket:  "2026-12-29",
			TraceID: "tr-1",
			Start:   now - 1000,
			End:     now,
			Last:    now,
			Spans: []datastore.OTelTraceSpanEnt{
				{SpanID: "s1", ParentSpanID: "", Host: "web-01", Service: "web-01", Name: "GET /api"},
				{SpanID: "s2", ParentSpanID: "s1", Host: "db-01", Service: "db-01", Name: "SELECT"},
			},
		},
	})

	lines, err := FindPassiveTopology(ctx, store)
	if err != nil {
		t.Fatalf("FindPassiveTopology error: %v", err)
	}

	byLayer := make(map[string]NeighborLineEnt)
	for _, l := range lines {
		byLayer[l.Layer] = l
	}

	// Flow + twagentneo must fuse to 1 - (1-0.60)*(1-0.85) = 0.94 (strict!)
	fl, ok := byLayer[string(LayerFlow)]
	if !ok {
		t.Fatalf("expected fused LayerFlow link, got layers=%v", byLayer)
	}
	if fl.Confidence != "strict" || math.Abs(fl.ConfidenceScore-0.94) > 0.01 {
		t.Errorf("expected Flow+twagentneo Noisy-OR fused score ~0.94 (strict), got %s (%.3f)", fl.Confidence, fl.ConfidenceScore)
	}

	if _, ok := byLayer[string(LayerOTel)]; !ok {
		t.Errorf("expected LayerOTel link from OTel trace DAG")
	}
	if _, ok := byLayer[string(LayerWireless)]; !ok {
		t.Errorf("expected LayerWireless link from twWifiScan")
	}
}

type mockHopProber struct {
	hops map[int]HopProbeResult
}

func (m *mockHopProber) Probe(_ context.Context, _ string, ttl int, _ int) HopProbeResult {
	return m.hops[ttl]
}

func TestTracerouteAndExternalNetJSONAdapter(t *testing.T) {
	prober := &mockHopProber{
		hops: map[int]HopProbeResult{
			1: {TTL: 1, HopIP: "10.0.0.254", Reached: false},
			2: {TTL: 2, HopIP: "172.16.0.1", Reached: false},
			3: {TTL: 3, HopIP: "172.16.1.10", Reached: true},
		},
	}

	res := CollectTracerouteTopology(context.Background(), "10.0.0.1", []string{"172.16.1.10"}, 5, 1, prober, time.Now().UnixNano())
	if len(res.Evidences) != 3 {
		t.Fatalf("expected 3 traceroute hop evidences, got %d", len(res.Evidences))
	}
	if res.Evidences[0].SrcDevice != "10.0.0.1" || res.Evidences[0].DstDevice != "10.0.0.254" || res.Evidences[2].DstDevice != "172.16.1.10" {
		t.Errorf("unexpected traceroute hop chain: %+v", res.Evidences)
	}

	// External NetJSON provider conversion
	extGraph := &NetJSONGraph{
		Type:     "NetworkGraph",
		Protocol: "vsphere",
		Nodes: []NetJSONNode{
			{ID: "esxi-1", Label: "esxi-01", LocalAddresses: []string{"10.0.2.1"}, Properties: map[string]any{"serial": "ESX-001"}},
			{ID: "vm-1", Label: "app-vm-01", LocalAddresses: []string{"10.0.2.10"}},
		},
		Links: []NetJSONLink{
			{Source: "esxi-1", Target: "vm-1", Properties: map[string]any{"layer": "l2_physical", "confidence": 0.92}},
		},
	}
	extRes := ConvertNetJSONToCollectResult("vsphere", extGraph, time.Now().UnixNano())
	if len(extRes.Identities) != 2 || len(extRes.Evidences) != 1 || extRes.Evidences[0].Source != SourceExternalAPI {
		t.Fatalf("unexpected external NetJSON conversion result: %+v", extRes)
	}
}

func TestDriftMonitor_BaselineDriftEventAndExplain(t *testing.T) {
	ctx := context.Background()
	store, err := bbolt.New(t.TempDir() + "/drift.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "n1", Name: "Core", IP: "10.0.0.1"})
	mon := NewDriftMonitor()

	// 1. Initial baseline -> drifted=false, 1 snapshot saved
	_, snap1, drifted1, err := mon.EvaluateAndRecordDrift(ctx, store, "initial")
	if err != nil || drifted1 || snap1 == nil {
		t.Fatalf("expected baseline snapshot with drifted=false, got drifted=%v snap=%v err=%v", drifted1, snap1, err)
	}

	// 2. No structural change -> drifted=false, no new snapshot
	_, snap2, drifted2, err := mon.EvaluateAndRecordDrift(ctx, store, "check-no-change")
	if err != nil || drifted2 || snap2 != nil {
		t.Fatalf("expected no drift when unchanged, got drifted=%v snap=%v err=%v", drifted2, snap2, err)
	}

	// 3. Structural change (new node + new link) -> drifted=true, new snapshot + topology_drift event log
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "n2", Name: "NewEdge", IP: "10.0.0.2"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l1", NodeID1: "n1", NodeID2: "n2", Layer: string(LayerL2Physical)})

	diff, snap3, drifted3, err := mon.EvaluateAndRecordDrift(ctx, store, "after-change")
	if err != nil || !drifted3 || snap3 == nil {
		t.Fatalf("expected structural drift detected, got drifted=%v snap=%v err=%v", drifted3, snap3, err)
	}
	if diff.Summary.AddedNodes != 1 || diff.Summary.AddedLinks != 1 {
		t.Errorf("expected +1 node and +1 link in drift diff, got %+v", diff.Summary)
	}

	events, _ := store.ListEventLogs(ctx, 20)
	foundDriftEvent := false
	for _, ev := range events {
		if ev.Type == "topology_drift" && ev.Level == "warn" {
			foundDriftEvent = true
			break
		}
	}
	if !foundDriftEvent {
		t.Errorf("expected warn EventLog with Type='topology_drift' to be recorded")
	}

	// 4. Rule-based bilingual link explanation
	cand := NeighborLineEnt{
		LineEnt:    datastore.LineEnt{NodeID1: "n1", NodeID2: "n2", Layer: string(LayerL2Physical), ConfidenceScore: 0.98},
		Confidence: "strict",
		Reason:     "LLDP (Bidir)",
		Evidences:  []EvidenceSummary{{Source: SourceLLDPBidir, Score: 0.98}},
	}
	jaExp := ExplainLinkRuleBased(cand, "ja")
	enExp := ExplainLinkRuleBased(cand, "en")
	if !strings.Contains(jaExp, "98%") || !strings.Contains(enExp, "98%") {
		t.Errorf("expected 98%% in bilingual explanations:\nJA: %s\nEN: %s", jaExp, enExp)
	}
}
