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

func TestLayoutLayerIsolationAndManualLockAnchor(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	// Pinned switch at custom coordinates
	sw := &datastore.NetworkEnt{
		ID: "sw1", Name: "CoreSW", W: 200, H: 90, X: 900, Y: 400, ManualLocked: true,
		Ports: []datastore.PortEnt{
			{ID: "p1", Name: "p1", X: 0, Y: 0},
			{ID: "p2", Name: "p2", X: 1, Y: 0},
			{ID: "p3", Name: "p3", X: 2, Y: 0},
			{ID: "p4", Name: "p4", X: 3, Y: 0},
		},
	}
	_ = store.SaveNetwork(ctx, sw)

	// Pinned node + 3 unlocked nodes
	pinned := &datastore.NodeEnt{ID: "n-lock", Name: "Pinned", Icon: "server", X: 1500, Y: 600, ManualLocked: true}
	n1 := &datastore.NodeEnt{ID: "n1", Name: "A", Icon: "desktop", X: 10, Y: 10}
	n2 := &datastore.NodeEnt{ID: "n2", Name: "B", Icon: "desktop", X: 20, Y: 20}
	n3 := &datastore.NodeEnt{ID: "n3", Name: "C", Icon: "desktop", X: 30, Y: 30}
	for _, n := range []*datastore.NodeEnt{pinned, n1, n2, n3} {
		_ = store.SaveNode(ctx, n)
	}

	// Clean L2 physical lines in port order
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l1", NodeID1: "NET:sw1", PollingID1: "p1", NodeID2: "n1", Layer: "l2_physical"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l2", NodeID1: "NET:sw1", PollingID1: "p2", NodeID2: "n2", Layer: "l2_physical"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l3", NodeID1: "NET:sw1", PollingID1: "p3", NodeID2: "n3", Layer: "l2_physical"})
	// Noisy full-mesh flow links (different layer: MUST NOT perturb L2 physical layout)
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "f1", NodeID1: "n1", NodeID2: "n-lock", Layer: "flow"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "f2", NodeID1: "n3", NodeID2: "n1", Layer: "flow"})

	// 1. DryRun must not mutate datastore
	dryRes, err := ComputeLayoutWithOptions(ctx, store, LayoutOptions{
		Mode:              AutoLayoutHierarchical,
		Layer:             "l2_physical",
		RespectManualLock: true,
		DryRun:            true,
	})
	if err != nil {
		t.Fatalf("DryRun error: %v", err)
	}
	if len(dryRes.NodePos) != 4 {
		t.Fatalf("expected 4 node positions in DryRun result, got %d", len(dryRes.NodePos))
	}
	storedN1, _ := store.GetNode(ctx, "n1")
	if storedN1.X != 10 || storedN1.Y != 10 {
		t.Errorf("DryRun must not persist coordinates, got (%d,%d)", storedN1.X, storedN1.Y)
	}

	// 2. Real run: locked items stay pinned, unlocked nodes align in port order with 0 L2 crossings
	for _, mode := range []int{AutoLayoutHierarchical, AutoLayoutCluster, AutoLayoutCategorized} {
		if _, err := OptimizeLayout(ctx, store, mode); err != nil {
			t.Fatalf("mode %d error: %v", mode, err)
		}
		nm, netm, allLines := loadMaps(t, store)
		if netm["sw1"].X != 900 || netm["sw1"].Y != 400 {
			t.Errorf("mode %d: locked switch sw1 moved to (%d,%d)", mode, netm["sw1"].X, netm["sw1"].Y)
		}
		if nm["n-lock"].X != 1500 || nm["n-lock"].Y != 600 {
			t.Errorf("mode %d: locked node n-lock moved to (%d,%d)", mode, nm["n-lock"].X, nm["n-lock"].Y)
		}
		var l2Lines []*datastore.LineEnt
		for _, l := range allLines {
			if l.Layer == "" || l.Layer == "l2_physical" {
				l2Lines = append(l2Lines, l)
			}
		}
		if c := countLineCrossings(l2Lines, nm, netm); c != 0 {
			t.Errorf("mode %d: expected 0 L2 crossings despite flow lines, got %d", mode, c)
		}
	}
}

func TestLayoutHintsOverrideHeuristics(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	// Node with desktop icon & non-.1 IP, promoted to gateway_router via LayoutHints
	rtr := &datastore.NodeEnt{ID: "r1", Name: "my-box", IP: "10.0.0.55", Icon: "desktop"}
	srv := &datastore.NodeEnt{ID: "s1", Name: "app-01", IP: "10.0.0.1", Icon: "router"} // .1 IP overridden to server
	_ = store.SaveNode(ctx, rtr)
	_ = store.SaveNode(ctx, srv)

	_, err := OptimizeLayoutWithOptions(ctx, store, LayoutOptions{
		Mode:              AutoLayoutHierarchical,
		Layer:             "l2_physical",
		RespectManualLock: true,
		Hints: &LayoutHints{
			DeviceRoles: map[string]string{
				"r1": "gateway_router",
				"s1": "server",
			},
		},
	})
	if err != nil {
		t.Fatalf("OptimizeLayoutWithOptions error: %v", err)
	}
	nm, _, _ := loadMaps(t, store)
	if nm["r1"].Y != 100 {
		t.Errorf("expected hinted gateway r1 at Layer 0 (Y=100), got Y=%d", nm["r1"].Y)
	}
	if nm["s1"].Y == 100 {
		t.Errorf("expected server-hinted s1 NOT to be placed at Gateway Layer 0 (Y=100)")
	}
}

func BenchmarkLayout200Nodes(b *testing.B) {
	td := b.TempDir()
	store, err := bbolt.New(td + "/bench.db")
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()

	// 4 switches x 48 ports = 192 nodes + 8 routers
	for s := 0; s < 4; s++ {
		ports := make([]datastore.PortEnt, 48)
		for p := 0; p < 48; p++ {
			ports[p] = datastore.PortEnt{ID: "p" + string(rune('a'+p%26)) + string(rune('0'+p/26)), Name: "Gi", X: p % 24, Y: p / 24}
		}
		swID := "sw" + string(rune('1'+s))
		_ = store.SaveNetwork(ctx, &datastore.NetworkEnt{ID: swID, Name: swID, Ports: ports})
		for p := 0; p < 48; p++ {
			nid := swID + "-n" + string(rune('a'+p%26)) + string(rune('0'+p/26))
			_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: nid, Name: nid, Icon: "desktop"})
			_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l-" + nid, NodeID1: "NET:" + swID, PollingID1: ports[p].ID, NodeID2: nid})
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := ComputeLayoutWithOptions(ctx, store, LayoutOptions{
			Mode:              AutoLayoutHierarchical,
			Layer:             "l2_physical",
			RespectManualLock: true,
			DryRun:            true,
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func TestLayoutMultiTierSwitchesAndThreeSwitchChain(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	// Core -> Dist1, Dist2 -> Unmanaged Hub -> Hosts
	core := &datastore.NetworkEnt{
		ID: "core", Name: "CoreSW", W: 200, H: 90,
		Ports: []datastore.PortEnt{
			{ID: "p1", Name: "p1", X: 0, Y: 0},
			{ID: "p2", Name: "p2", X: 3, Y: 0},
		},
	}
	dist1 := &datastore.NetworkEnt{
		ID: "dist1", Name: "DistSW1", W: 200, H: 90,
		Ports: []datastore.PortEnt{
			{ID: "u1", Name: "u1", X: 0, Y: 0},
			{ID: "p1", Name: "p1", X: 1, Y: 0},
		},
	}
	dist2 := &datastore.NetworkEnt{
		ID: "dist2", Name: "DistSW2", W: 200, H: 90,
		Ports: []datastore.PortEnt{
			{ID: "u1", Name: "u1", X: 0, Y: 0},
			{ID: "p1", Name: "p1", X: 1, Y: 0},
		},
	}
	unm := &datastore.NetworkEnt{
		ID: "unm1", Name: "Unmanaged SW", Unmanaged: true, W: 200, H: 90,
		Ports: []datastore.PortEnt{
			{ID: "uplink", Name: "Uplink", X: 0, Y: 0},
			{ID: "p1", Name: "#1", X: 1, Y: 0},
			{ID: "p2", Name: "#2", X: 2, Y: 0},
		},
	}
	for _, nw := range []*datastore.NetworkEnt{core, dist1, dist2, unm} {
		_ = store.SaveNetwork(ctx, nw)
	}

	h1 := &datastore.NodeEnt{ID: "h1", Name: "Host1", Icon: "desktop"}
	h2 := &datastore.NodeEnt{ID: "h2", Name: "Host2", Icon: "desktop"}
	_ = store.SaveNode(ctx, h1)
	_ = store.SaveNode(ctx, h2)

	// Connect Core p1 -> Dist1, Core p2 -> Dist2, Dist1 p1 -> Unmanaged, Unmanaged -> h1, h2
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l1", NodeID1: "NET:core", PollingID1: "p1", NodeID2: "NET:dist1", PollingID2: "u1"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l2", NodeID1: "NET:core", PollingID1: "p2", NodeID2: "NET:dist2", PollingID2: "u1"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l3", NodeID1: "NET:dist1", PollingID1: "p1", NodeID2: "NET:unm1", PollingID2: "uplink"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l4", NodeID1: "NET:unm1", PollingID1: "p1", NodeID2: "h1"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l5", NodeID1: "NET:unm1", PollingID1: "p2", NodeID2: "h2"})

	_, err := OptimizeLayoutWithOptions(ctx, store, LayoutOptions{
		Mode:              AutoLayoutHierarchical,
		Layer:             "l2_physical",
		RespectManualLock: true,
		Hints:             &LayoutHints{STPRootNetID: "core"},
	})
	if err != nil {
		t.Fatalf("multi-tier hierarchical error: %v", err)
	}

	nm, netm, lines := loadMaps(t, store)
	if !(netm["core"].Y < netm["dist1"].Y && netm["dist1"].Y < netm["unm1"].Y && netm["unm1"].Y < nm["h1"].Y) {
		t.Errorf("expected strict vertical tier ordering Core(%d) < Dist(%d) < Unmanaged(%d) < Host(%d)",
			netm["core"].Y, netm["dist1"].Y, netm["unm1"].Y, nm["h1"].Y)
	}
	if netm["dist1"].X >= netm["dist2"].X {
		t.Errorf("expected Dist1(connected to Core p1) left of Dist2(Core p2), got dist1.X=%d, dist2.X=%d",
			netm["dist1"].X, netm["dist2"].X)
	}
	if c := countLineCrossings(lines, nm, netm); c != 0 {
		t.Errorf("expected 0 crossings in multi-tier tree, got %d", c)
	}
}

func TestLayoutVLANCluster(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	sw := &datastore.NetworkEnt{
		ID: "sw1", Name: "AccessSW", W: 240, H: 90,
		Ports: []datastore.PortEnt{
			{ID: "p1", Name: "p1", X: 0, Y: 0},
			{ID: "p2", Name: "p2", X: 1, Y: 0},
			{ID: "p3", Name: "p3", X: 2, Y: 0},
			{ID: "p4", Name: "p4", X: 3, Y: 0},
		},
	}
	_ = store.SaveNetwork(ctx, sw)

	for _, n := range []*datastore.NodeEnt{
		{ID: "v10-a", Name: "V10-A", IP: "10.10.0.11", Icon: "server"},
		{ID: "v10-b", Name: "V10-B", IP: "10.10.0.12", Icon: "server"},
		{ID: "v20-a", Name: "V20-A", IP: "10.20.0.11", Icon: "desktop"},
		{ID: "v20-b", Name: "V20-B", IP: "10.20.0.12", Icon: "desktop"},
	} {
		_ = store.SaveNode(ctx, n)
	}
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l1", NodeID1: "NET:sw1", PollingID1: "p1", NodeID2: "v10-a", VLANs: []int{10}})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l2", NodeID1: "NET:sw1", PollingID1: "p2", NodeID2: "v10-b", VLANs: []int{10}})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l3", NodeID1: "NET:sw1", PollingID1: "p3", NodeID2: "v20-a", VLANs: []int{20}})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l4", NodeID1: "NET:sw1", PollingID1: "p4", NodeID2: "v20-b", VLANs: []int{20}})

	_, err := OptimizeLayoutWithOptions(ctx, store, LayoutOptions{
		Mode:              AutoLayoutVLANCluster,
		Layer:             "l2_physical",
		RespectManualLock: true,
	})
	if err != nil {
		t.Fatalf("AutoLayoutVLANCluster error: %v", err)
	}

	nm, _, _ := loadMaps(t, store)
	if nm["v10-a"].Y != nm["v10-b"].Y {
		t.Errorf("expected VLAN 10 nodes on same row, got Y=%d and Y=%d", nm["v10-a"].Y, nm["v10-b"].Y)
	}
	if nm["v20-a"].Y != nm["v20-b"].Y {
		t.Errorf("expected VLAN 20 nodes on same row, got Y=%d and Y=%d", nm["v20-a"].Y, nm["v20-b"].Y)
	}
	if nm["v10-a"].Y == nm["v20-a"].Y {
		t.Errorf("expected VLAN 10 and VLAN 20 separated into distinct cluster rows, both got Y=%d", nm["v10-a"].Y)
	}
	assertNoSameRowOverlap(t, nm, 100)
}
