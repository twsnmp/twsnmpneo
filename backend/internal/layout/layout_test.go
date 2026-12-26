package layout

import (
	"context"
	"math"
	"os"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

func setupTestStore(t *testing.T) (datastore.DataStore, func()) {
	td, err := os.MkdirTemp("", "layout_test_*")
	if err != nil {
		t.Fatal(err)
	}
	store, err := bbolt.New(td + "/test.db")
	if err != nil {
		os.RemoveAll(td)
		t.Fatal(err)
	}
	cleanup := func() {
		_ = store.Close()
		os.RemoveAll(td)
	}
	return store, cleanup
}

func TestLayoutHierarchicalAndUndo(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	gw := &datastore.NodeEnt{
		ID:   "gw1",
		Name: "Gateway",
		IP:   "192.168.1.1",
		Icon: "router",
		X:    10,
		Y:    10,
	}
	_ = store.SaveNode(ctx, gw)

	sw := &datastore.NetworkEnt{
		ID:   "sw1",
		Name: "CoreSwitch",
		IP:   "192.168.1.2",
		X:    20,
		Y:    20,
		W:    420,
		H:    90,
		Ports: []datastore.PortEnt{
			{ID: "p1", Name: "port1", X: 0, Y: 0},
			{ID: "p2", Name: "port2", X: 1, Y: 0},
		},
	}
	_ = store.SaveNetwork(ctx, sw)

	n1 := &datastore.NodeEnt{
		ID:   "n1",
		Name: "Server1",
		IP:   "192.168.1.10",
		Icon: "server",
		X:    30,
		Y:    30,
	}
	_ = store.SaveNode(ctx, n1)

	n2 := &datastore.NodeEnt{
		ID:   "n2",
		Name: "PC1",
		IP:   "192.168.1.50",
		Icon: "desktop",
		X:    40,
		Y:    40,
	}
	_ = store.SaveNode(ctx, n2)

	_ = store.SaveLine(ctx, &datastore.LineEnt{
		ID:         "l1",
		NodeID1:    "NET:" + sw.ID,
		PollingID1: "p1",
		NodeID2:    n1.ID,
	})
	_ = store.SaveLine(ctx, &datastore.LineEnt{
		ID:         "l2",
		NodeID1:    "NET:" + sw.ID,
		PollingID1: "p2",
		NodeID2:    n2.ID,
	})

	count, err := OptimizeLayout(ctx, store, AutoLayoutHierarchical)
	if err != nil {
		t.Fatalf("OptimizeLayout error: %v", err)
	}
	if count < 4 {
		t.Fatalf("expected at least 4 items laid out, got %d", count)
	}

	savedGW, _ := store.GetNode(ctx, gw.ID)
	if savedGW.Y != 100 {
		t.Errorf("expected gateway Y=100, got %d", savedGW.Y)
	}

	savedSW, _ := store.GetNetwork(ctx, sw.ID)
	if savedSW.Y != 280 {
		t.Errorf("expected switch Y=280, got %d", savedSW.Y)
	}

	if !HasUndoLayout() {
		t.Error("expected HasUndoLayout() to be true")
	}

	undoCount, err := UndoLayout(ctx, store)
	if err != nil {
		t.Fatalf("UndoLayout error: %v", err)
	}
	if undoCount < 4 {
		t.Fatalf("expected at least 4 items restored, got %d", undoCount)
	}

	restoredGW, _ := store.GetNode(ctx, gw.ID)
	if restoredGW.X != 10 || restoredGW.Y != 10 {
		t.Errorf("expected gateway restored to (10, 10), got (%d, %d)", restoredGW.X, restoredGW.Y)
	}
}

func TestLayoutClusterAndCategorized(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	n1 := &datastore.NodeEnt{ID: "n1", Name: "Router1", IP: "192.168.1.1", Icon: "router"}
	n2 := &datastore.NodeEnt{ID: "n2", Name: "Server1", IP: "192.168.1.10", Icon: "server"}
	n3 := &datastore.NodeEnt{ID: "n3", Name: "PC1", IP: "192.168.1.50", Icon: "desktop"}
	_ = store.SaveNode(ctx, n1)
	_ = store.SaveNode(ctx, n2)
	_ = store.SaveNode(ctx, n3)

	countCluster, err := OptimizeLayout(ctx, store, AutoLayoutCluster)
	if err != nil {
		t.Fatalf("Cluster layout error: %v", err)
	}
	if countCluster < 3 {
		t.Errorf("expected at least 3 items in cluster, got %d", countCluster)
	}

	countCat, err := OptimizeLayout(ctx, store, AutoLayoutCategorized)
	if err != nil {
		t.Fatalf("Categorized layout error: %v", err)
	}
	if countCat < 3 {
		t.Errorf("expected at least 3 items in categorized, got %d", countCat)
	}
}

// buildScreenshotTopology creates a topology mirroring the user's reported map:
// - Gateways: ntt.setup, TestEnv
// - Switches: test <-> test1 (LLDP), NETGEARSNMP (8 ports), vyos (4 ports)
// - Servers: DiskStationYMI (connected to NETGEARSNMP P4), YMIRYZ, google.com, www.twise.co.jp (connected to ntt.setup)
// - Clients: 192.168.1.15, 192.168.1.23 (unconnected), YMIM2ProMacMini.local (P1 & P5),
//            eve-ng-dell (P6), eve-ng-ymi (P7), miniPC2 (P3)
func buildScreenshotTopology(t *testing.T, store datastore.DataStore) {
	t.Helper()
	ctx := context.Background()

	nodes := []*datastore.NodeEnt{
		{ID: "gw-testenv", Name: "TestEnv", IP: "10.0.0.1", Icon: "router"},
		{ID: "gw-ntt", Name: "ntt.setup", IP: "192.168.1.1", Icon: "router"},
		{ID: "srv-diskstation", Name: "DiskStationYMI", IP: "192.168.1.20", Icon: "nas"},
		{ID: "srv-ymiryz", Name: "YMIRYZ", IP: "192.168.1.21", Icon: "server"},
		{ID: "srv-google", Name: "google.com", IP: "8.8.8.8", Icon: "cloud"},
		{ID: "srv-twise", Name: "www.twise.co.jp", IP: "203.0.113.10", Icon: "cloud"},
		{ID: "cli-15", Name: "192.168.1.15", IP: "192.168.1.15", Icon: "desktop"},
		{ID: "cli-23", Name: "192.168.1.23", IP: "192.168.1.23", Icon: "desktop"},
		{ID: "cli-macmini", Name: "YMIM2ProMacMini.local", IP: "192.168.1.60", Icon: "mac"},
		{ID: "cli-eveng-dell", Name: "eve-ng-dell", IP: "192.168.1.61", Icon: "linux"},
		{ID: "cli-eveng-ymi", Name: "eve-ng-ymi", IP: "192.168.1.62", Icon: "linux"},
		{ID: "cli-minipc2", Name: "miniPC2", IP: "192.168.1.63", Icon: "linux"},
	}
	for _, n := range nodes {
		if err := store.SaveNode(ctx, n); err != nil {
			t.Fatal(err)
		}
	}

	netTest := &datastore.NetworkEnt{
		ID: "net-test", Name: "test", W: 155, H: 90,
		Ports: []datastore.PortEnt{
			{ID: "p1", Name: "enp1s0", X: 0, Y: 0},
			{ID: "p2", Name: "enp2s0", X: 1, Y: 0},
			{ID: "p3", Name: "wlp5s0", X: 2, Y: 0},
		},
	}
	netTest1 := &datastore.NetworkEnt{
		ID: "net-test1", Name: "test1", W: 155, H: 90,
		Ports: []datastore.PortEnt{
			{ID: "p1", Name: "enp1s0", X: 0, Y: 0},
			{ID: "p2", Name: "enp2s0", X: 1, Y: 0},
			{ID: "p3", Name: "wlp5s0", X: 2, Y: 0},
		},
	}
	netNetgear := &datastore.NetworkEnt{
		ID: "net-netgear", Name: "NETGEARSNMP", W: 380, H: 90,
		Ports: []datastore.PortEnt{
			{ID: "ge1", Name: "GigabitEthernet1", X: 0, Y: 0},
			{ID: "ge2", Name: "GigabitEthernet2", X: 1, Y: 0},
			{ID: "ge3", Name: "GigabitEthernet3", X: 2, Y: 0},
			{ID: "ge4", Name: "GigabitEthernet4", X: 3, Y: 0},
			{ID: "ge5", Name: "GigabitEthernet5", X: 4, Y: 0},
			{ID: "ge6", Name: "GigabitEthernet6", X: 5, Y: 0},
			{ID: "ge7", Name: "GigabitEthernet7", X: 6, Y: 0},
			{ID: "ge8", Name: "GigabitEthernet8", X: 7, Y: 0},
		},
	}
	netVyos := &datastore.NetworkEnt{
		ID: "net-vyos", Name: "vyos", W: 200, H: 90,
		Ports: []datastore.PortEnt{
			{ID: "p1", Name: "OUTSIDE", X: 0, Y: 0},
			{ID: "p2", Name: "LAN", X: 1, Y: 0},
			{ID: "p3", Name: "eth2", X: 2, Y: 0},
			{ID: "p4", Name: "eth3", X: 3, Y: 0},
		},
	}
	for _, net := range []*datastore.NetworkEnt{netTest, netTest1, netNetgear, netVyos} {
		if err := store.SaveNetwork(ctx, net); err != nil {
			t.Fatal(err)
		}
	}

	lines := []*datastore.LineEnt{
		// LLDP between test and test1
		{ID: "l-lldp", NodeID1: "NET:net-test", PollingID1: "p2", NodeID2: "NET:net-test1", PollingID2: "p1"},
		// Gateway to server
		{ID: "l-ntt-twise", NodeID1: "gw-ntt", NodeID2: "srv-twise"},
		// NETGEARSNMP ports
		{ID: "l-ge1-mac", NodeID1: "NET:net-netgear", PollingID1: "ge1", NodeID2: "cli-macmini"},
		{ID: "l-ge3-mini", NodeID1: "NET:net-netgear", PollingID1: "ge3", NodeID2: "cli-minipc2"},
		{ID: "l-ge4-nas", NodeID1: "NET:net-netgear", PollingID1: "ge4", NodeID2: "srv-diskstation"},
		{ID: "l-ge5-mac", NodeID1: "NET:net-netgear", PollingID1: "ge5", NodeID2: "cli-macmini"},
		{ID: "l-ge6-dell", NodeID1: "NET:net-netgear", PollingID1: "ge6", NodeID2: "cli-eveng-dell"},
		{ID: "l-ge7-ymi", NodeID1: "NET:net-netgear", PollingID1: "ge7", NodeID2: "cli-eveng-ymi"},
	}
	for _, l := range lines {
		if err := store.SaveLine(ctx, l); err != nil {
			t.Fatal(err)
		}
	}
}

func loadMaps(t *testing.T, store datastore.DataStore) (map[string]*datastore.NodeEnt, map[string]*datastore.NetworkEnt, []*datastore.LineEnt) {
	t.Helper()
	ctx := context.Background()
	nodes, _ := store.ListNodes(ctx)
	nets, _ := store.ListNetworks(ctx)
	lines, _ := store.ListLines(ctx)
	nm := make(map[string]*datastore.NodeEnt, len(nodes))
	for _, n := range nodes {
		nm[n.ID] = n
	}
	netm := make(map[string]*datastore.NetworkEnt, len(nets))
	for _, net := range nets {
		netm[net.ID] = net
	}
	return nm, netm, lines
}

func assertNoSameRowOverlap(t *testing.T, nodes map[string]*datastore.NodeEnt, minDist int) {
	t.Helper()
	list := make([]*datastore.NodeEnt, 0, len(nodes))
	for _, n := range nodes {
		list = append(list, n)
	}
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			if math.Abs(float64(list[i].Y-list[j].Y)) < 40 {
				dx := math.Abs(float64(list[i].X - list[j].X))
				if dx < float64(minDist) {
					t.Errorf("nodes %s (%d,%d) and %s (%d,%d) overlap horizontally (dx=%.0f < %d)",
						list[i].Name, list[i].X, list[i].Y, list[j].Name, list[j].X, list[j].Y, dx, minDist)
				}
			}
		}
	}
}

func TestCategorizedMinimizesCrossings(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	buildScreenshotTopology(t, store)

	ctx := context.Background()
	if _, err := OptimizeLayout(ctx, store, AutoLayoutCategorized); err != nil {
		t.Fatalf("OptimizeLayout(Categorized) error: %v", err)
	}

	nm, netm, lines := loadMaps(t, store)

	// 1. miniPC2 (P3) must be strictly to the left of eve-ng-dell (P6) and eve-ng-ymi (P7)
	miniPC2 := nm["cli-minipc2"]
	dell := nm["cli-eveng-dell"]
	ymi := nm["cli-eveng-ymi"]
	if !(miniPC2.X < dell.X && dell.X < ymi.X) {
		t.Errorf("expected miniPC2.X (%d) < eve-ng-dell.X (%d) < eve-ng-ymi.X (%d)", miniPC2.X, dell.X, ymi.X)
	}

	// 2. DiskStationYMI (P4) must be near NETGEARSNMP Port 4 X, not stuck at far left
	netgear := netm["net-netgear"]
	p4DX, _ := portOffset(netgear, "ge4")
	p4AbsX := float64(netgear.X) + p4DX
	diskStation := nm["srv-diskstation"]
	if math.Abs(float64(diskStation.X)-p4AbsX) > 150 {
		t.Errorf("expected DiskStationYMI.X (%d) near NETGEARSNMP Port 4 X (%.0f)", diskStation.X, p4AbsX)
	}

	// 3. ntt.setup and www.twise.co.jp should be aligned horizontally
	ntt := nm["gw-ntt"]
	twise := nm["srv-twise"]
	if math.Abs(float64(ntt.X-twise.X)) > 20 {
		t.Errorf("expected ntt.setup.X (%d) aligned with www.twise.co.jp.X (%d)", ntt.X, twise.X)
	}

	// 4. Total crossings should be minimal (at most 1 unavoidable crossing from dual-port MacMini spanning P1 & P5 over P3)
	crossings := countLineCrossings(lines, nm, netm)
	if crossings > 1 {
		t.Errorf("expected <= 1 crossing in Categorized layout, got %d", crossings)
	}

	assertNoSameRowOverlap(t, nm, 100)
}

func TestHierarchicalMinimizesCrossings(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	buildScreenshotTopology(t, store)

	ctx := context.Background()
	if _, err := OptimizeLayout(ctx, store, AutoLayoutHierarchical); err != nil {
		t.Fatalf("OptimizeLayout(Hierarchical) error: %v", err)
	}

	nm, netm, lines := loadMaps(t, store)

	miniPC2 := nm["cli-minipc2"]
	diskStation := nm["srv-diskstation"]
	dell := nm["cli-eveng-dell"]
	ymi := nm["cli-eveng-ymi"]
	if !(miniPC2.X < diskStation.X && diskStation.X < dell.X && dell.X < ymi.X) {
		t.Errorf("expected port order miniPC2(%d) < DiskStation(%d) < dell(%d) < ymi(%d)",
			miniPC2.X, diskStation.X, dell.X, ymi.X)
	}

	crossings := countLineCrossings(lines, nm, netm)
	if crossings > 2 {
		t.Errorf("expected <= 2 crossings in Hierarchical layout, got %d", crossings)
	}

	assertNoSameRowOverlap(t, nm, 100)
}

func TestClusterMinimizesCrossings(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	buildScreenshotTopology(t, store)

	ctx := context.Background()
	if _, err := OptimizeLayout(ctx, store, AutoLayoutCluster); err != nil {
		t.Fatalf("OptimizeLayout(Cluster) error: %v", err)
	}

	nm, netm, lines := loadMaps(t, store)

	// In cluster layout, port-ordered arc should keep crossings minimal
	crossings := countLineCrossings(lines, nm, netm)
	if crossings > 2 {
		t.Errorf("expected <= 2 crossings in Cluster layout, got %d", crossings)
	}
}

func TestSinglePortZeroCrossings(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	sw := &datastore.NetworkEnt{
		ID: "sw1", Name: "SW1", W: 200, H: 90,
		Ports: []datastore.PortEnt{
			{ID: "p1", Name: "p1", X: 0, Y: 0},
			{ID: "p2", Name: "p2", X: 1, Y: 0},
			{ID: "p3", Name: "p3", X: 2, Y: 0},
			{ID: "p4", Name: "p4", X: 3, Y: 0},
		},
	}
	_ = store.SaveNetwork(ctx, sw)

	// Intentionally save nodes in reverse ID order vs port order
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "n1", Name: "A", Icon: "desktop"})
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "n2", Name: "B", Icon: "desktop"})
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "n3", Name: "C", Icon: "desktop"})
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "n4", Name: "D", Icon: "desktop"})

	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l1", NodeID1: "NET:sw1", PollingID1: "p4", NodeID2: "n1"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l2", NodeID1: "NET:sw1", PollingID1: "p3", NodeID2: "n2"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l3", NodeID1: "NET:sw1", PollingID1: "p2", NodeID2: "n3"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l4", NodeID1: "NET:sw1", PollingID1: "p1", NodeID2: "n4"})

	for _, mode := range []int{AutoLayoutHierarchical, AutoLayoutCluster, AutoLayoutCategorized} {
		if _, err := OptimizeLayout(ctx, store, mode); err != nil {
			t.Fatalf("mode %d error: %v", mode, err)
		}
		nm, netm, lines := loadMaps(t, store)
		if c := countLineCrossings(lines, nm, netm); c != 0 {
			t.Errorf("mode %d: expected 0 crossings, got %d", mode, c)
		}
	}
}
