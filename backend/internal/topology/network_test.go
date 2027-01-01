package topology

import (
	"context"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

func TestGetSNMPAgentForNetwork(t *testing.T) {
	nw := &datastore.NetworkEnt{
		ID:        "net1",
		Name:      "Switch-1",
		IP:        "192.168.1.1",
		SnmpMode:  "v2c",
		Community: "public",
		SnmpPort:  161,
	}

	agent := GetSNMPAgentForNetwork(nw, 2, 0)
	if agent == nil {
		t.Fatalf("expected agent to be non-nil")
	}
	if agent.Target != "192.168.1.1" {
		t.Errorf("expected target 192.168.1.1, got %s", agent.Target)
	}
	if agent.Community != "public" {
		t.Errorf("expected community public, got %s", agent.Community)
	}
	if agent.Port != 161 {
		t.Errorf("expected port 161, got %d", agent.Port)
	}

	// v3 agent
	nw3 := &datastore.NetworkEnt{
		ID:       "net2",
		Name:     "Switch-2",
		IP:       "192.168.1.2",
		SnmpMode: "v3authpriv",
		User:     "admin",
		Password: "password123",
	}
	agent3 := GetSNMPAgentForNetwork(nw3, 2, 0)
	if agent3 == nil {
		t.Fatalf("expected v3 agent to be non-nil")
	}
	if agent3.SecurityParameters == nil {
		t.Errorf("expected SecurityParameters for v3")
	}

	// Missing IP or missing v3 user should return nil
	if GetSNMPAgentForNetwork(&datastore.NetworkEnt{}, 2, 0) != nil {
		t.Errorf("expected nil for empty IP")
	}
	if GetSNMPAgentForNetwork(&datastore.NetworkEnt{IP: "1.1.1.1", SnmpMode: "v3auth"}, 2, 0) != nil {
		t.Errorf("expected nil for v3 without user")
	}
}

func TestFetchNetworkPorts_Invalid(t *testing.T) {
	ctx := context.Background()
	_, err := FetchNetworkPorts(ctx, nil, 1, 0)
	if err == nil {
		t.Errorf("expected error for nil network")
	}

	nw := &datastore.NetworkEnt{
		IP: "192.0.2.1", // Test-Net (unreachable)
	}
	// Connect will fail
	_, err = FetchNetworkPorts(ctx, nw, 1, 0)
	if err == nil {
		t.Errorf("expected error for unreachable network")
	}
	if nw.Error == "" {
		t.Errorf("expected nw.Error to be set on failure")
	}
}

func TestCheckNetworkPortState(t *testing.T) {
	ctx := context.Background()

	// 1. nil network
	if err := CheckNetworkPortState(ctx, nil, 1, 0); err == nil {
		t.Errorf("expected error for nil network")
	}

	// 2. empty IP or empty Ports returns nil
	emptyNet := &datastore.NetworkEnt{IP: "", Ports: []datastore.PortEnt{}}
	if err := CheckNetworkPortState(ctx, emptyNet, 1, 0); err != nil {
		t.Errorf("expected nil for empty network, got %v", err)
	}

	// 3. Unmanaged network without IP
	unmNet := &datastore.NetworkEnt{
		Unmanaged: true,
		Ports: []datastore.PortEnt{
			{ID: "p1", State: "unknown"},
		},
	}
	if err := CheckNetworkPortState(ctx, unmNet, 1, 0); err != nil {
		t.Errorf("unexpected error for unmanaged net: %v", err)
	}

	// 4. Managed network with unreachable IP
	managedNet := &datastore.NetworkEnt{
		IP:        "192.0.2.1",
		Community: "public",
		Ports: []datastore.PortEnt{
			{ID: "1", Index: "1", Polling: "ifOperStatus.1", State: "unknown"},
		},
	}
	err := CheckNetworkPortState(ctx, managedNet, 1, 0)
	if err == nil {
		t.Errorf("expected error for unreachable managed network")
	}
	if managedNet.Error == "" {
		t.Errorf("expected managedNet.Error to be populated")
	}
}

func TestGetFDBTable(t *testing.T) {
	ctx := context.Background()

	if _, err := GetFDBTable(ctx, nil, nil); err == nil {
		t.Errorf("expected error for nil network")
	}

	if _, err := GetFDBTable(ctx, nil, &datastore.NetworkEnt{Unmanaged: true}); err == nil {
		t.Errorf("expected error for unmanaged network")
	}

	if _, err := GetFDBTable(ctx, nil, &datastore.NetworkEnt{IP: ""}); err == nil {
		t.Errorf("expected error for network without IP")
	}
}

func TestCheckUnmanagedNetworkPortState(t *testing.T) {
	ctx := context.Background()
	store, err := bbolt.New(t.TempDir() + "/unmanaged.db")
	if err != nil {
		t.Fatalf("bbolt.New: %v", err)
	}
	defer store.Close()

	// Seed nodes & pollings
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "node-ok", Name: "PC-1", IP: "192.168.1.10", State: "normal"})
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "node-down", Name: "NAS-1", IP: "192.168.1.20", State: "high"})
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "node-fallback", Name: "Printer-1", IP: "192.168.1.30", State: "normal"})
	_ = store.SavePolling(ctx, &datastore.PollingEnt{ID: "poll-ok", NodeID: "node-ok", Name: "PING", Type: "ping", State: "normal"})
	_ = store.SavePolling(ctx, &datastore.PollingEnt{ID: "poll-down", NodeID: "node-down", Name: "PING", Type: "ping", State: "high"})

	// Seed two unmanaged hubs without IP
	hub1 := &datastore.NetworkEnt{
		ID:        "hub1",
		Name:      "Unmanaged Hub 1",
		Unmanaged: true,
		Error:     "stale error",
		Ports: []datastore.PortEnt{
			{ID: "p1", Name: "#1", State: "down"},
			{ID: "p2", Name: "#2", State: "down"},
			{ID: "p3", Name: "#3", State: "down"},
			{ID: "p4", Name: "#4", State: "down"},
			{ID: "p5", Name: "#5", State: "down"},
		},
	}
	hub2 := &datastore.NetworkEnt{
		ID:        "hub2",
		Name:      "Unmanaged Hub 2",
		Unmanaged: true,
		Ports: []datastore.PortEnt{
			{ID: "p1", Name: "#1", State: "unknown"},
		},
	}
	_ = store.SaveNetwork(ctx, hub1)
	_ = store.SaveNetwork(ctx, hub2)

	// Connect lines:
	// p1 -> node-ok (poll-ok: normal)
	// p2 -> node-down (poll-down: high)
	// p3 -> node-fallback (no polling specified, falls back to node.State: normal)
	// p4 -> hub2:p1 (unmanaged hub to unmanaged hub -> up)
	// p5 -> unconnected (-> unknown)
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l1", NodeID1: "NET:hub1", PollingID1: "p1", NodeID2: "node-ok", PollingID2: "poll-ok"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l2", NodeID1: "node-down", PollingID1: "poll-down", NodeID2: "NET:hub1", PollingID2: "p2"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l3", NodeID1: "NET:hub1", PollingID1: "p3", NodeID2: "node-fallback", PollingID2: ""})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l4", NodeID1: "NET:hub1", PollingID1: "p4", NodeID2: "NET:hub2", PollingID2: "p1"})
	// Rejected line on p5 must be ignored
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l5", NodeID1: "NET:hub1", PollingID1: "p5", NodeID2: "node-ok", PollingID2: "poll-ok", Status: "rejected"})

	if err := CheckUnmanagedNetworkPortState(ctx, store, hub1, 1, 0); err != nil {
		t.Fatalf("CheckUnmanagedNetworkPortState failed: %v", err)
	}
	if hub1.Error != "" {
		t.Errorf("expected hub1.Error to be cleared, got %q", hub1.Error)
	}

	want := map[string]string{
		"p1": "normal",
		"p2": "high",
		"p3": "normal",
		"p4": "up",
		"p5": "unknown",
	}
	for _, pt := range hub1.Ports {
		if pt.State != want[pt.ID] {
			t.Errorf("port %s state = %q, want %q", pt.ID, pt.State, want[pt.ID])
		}
	}

	// Verify RefreshUnmanagedNetworksForLine persists updated states and populateLineState reflects them
	RefreshUnmanagedNetworksForLine(ctx, store, &datastore.LineEnt{NodeID1: "NET:hub1", NodeID2: "NET:hub2"})
	line1, err := store.GetLine(ctx, "l1")
	if err != nil {
		t.Fatalf("GetLine l1: %v", err)
	}
	if line1.State1 != "normal" || line1.State2 != "normal" {
		t.Errorf("l1 states = (%q, %q), want (normal, normal)", line1.State1, line1.State2)
	}
	line4, err := store.GetLine(ctx, "l4")
	if err != nil {
		t.Fatalf("GetLine l4: %v", err)
	}
	if line4.State1 != "up" || line4.State2 != "up" {
		t.Errorf("l4 states = (%q, %q), want (up, up)", line4.State1, line4.State2)
	}
}
