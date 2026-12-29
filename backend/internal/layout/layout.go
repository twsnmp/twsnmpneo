package layout

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

const (
	AutoLayoutNone         = 0
	AutoLayoutHierarchical = 1
	AutoLayoutCluster      = 2
	AutoLayoutCategorized  = 3
	AutoLayoutVLANCluster  = 4
)

// LayoutHints supplies topology-derived metadata (roles, STP root, VLANs) to improve
// tier assignment over icon/IP heuristics alone.
type LayoutHints struct {
	DeviceRoles  map[string]string // nodeID or "NET:<id>" -> "gateway_router"|"core_switch"|"server"|"client"|...
	STPRootNetID string            // STP Root Bridge NetworkEnt.ID (placed first among switches)
	NodeVLANs    map[string][]int
}

// LayoutOptions configures layer-aware, manual-lock-preserving auto-layout execution.
type LayoutOptions struct {
	Mode              int
	Layer             string       // "" or "l2_physical" (default) | "l3_logical" | "flow" | "otel" | "all"
	RespectManualLock bool         // When true, ManualLocked nodes and networks remain pinned as fixed anchors
	DryRun            bool         // When true, computes coordinates without persisting to datastore
	Hints             *LayoutHints // Optional topology role hints
}

// LayoutResult contains the computed positions and count of laid-out items.
type LayoutResult struct {
	Count    int
	NodePos  map[string][2]int
	NetPos   map[string][2]int
}

type layoutSnapshot struct {
	nodes    map[string][2]int
	networks map[string][2]int
}

var (
	lastLayoutSnap *layoutSnapshot
	layoutMutex    sync.Mutex
)

// HasUndoLayout checks if an undo snapshot is available
func HasUndoLayout() bool {
	layoutMutex.Lock()
	defer layoutMutex.Unlock()
	return lastLayoutSnap != nil
}

// UndoLayout restores the positions of nodes and networks to the state before the last auto layout
func UndoLayout(ctx context.Context, store datastore.DataStore) (int, error) {
	layoutMutex.Lock()
	defer layoutMutex.Unlock()

	if lastLayoutSnap == nil {
		return 0, fmt.Errorf("no undo history available")
	}

	snap := lastLayoutSnap
	lastLayoutSnap = nil

	count := 0
	nodes, err := store.ListNodes(ctx)
	if err == nil {
		var updatedNodes []*datastore.NodeEnt
		for _, n := range nodes {
			if n.ManualLocked {
				continue
			}
			if pos, ok := snap.nodes[n.ID]; ok {
				if n.X != pos[0] || n.Y != pos[1] {
					n.X = pos[0]
					n.Y = pos[1]
					updatedNodes = append(updatedNodes, n)
					count++
				}
			}
		}
		if len(updatedNodes) > 0 {
			_ = store.SaveNodes(ctx, updatedNodes)
		}
	}

	networks, err := store.ListNetworks(ctx)
	if err == nil {
		for _, net := range networks {
			if net.ManualLocked {
				continue
			}
			if pos, ok := snap.networks[net.ID]; ok {
				if net.X != pos[0] || net.Y != pos[1] {
					net.X = pos[0]
					net.Y = pos[1]
					_ = store.SaveNetwork(ctx, net)
					count++
				}
			}
		}
	}

	_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
		Time:  time.Now().UnixNano(),
		Type:  "system",
		Level: "info",
		Event: fmt.Sprintf("Undo auto layout: restored %d items", count),
	})

	return count, nil
}

// saveSnapshot saves current positions of all nodes and networks for undo
func saveSnapshot(ctx context.Context, store datastore.DataStore) {
	snap := &layoutSnapshot{
		nodes:    make(map[string][2]int),
		networks: make(map[string][2]int),
	}
	nodes, _ := store.ListNodes(ctx)
	for _, n := range nodes {
		snap.nodes[n.ID] = [2]int{n.X, n.Y}
	}
	networks, _ := store.ListNetworks(ctx)
	for _, net := range networks {
		snap.networks[net.ID] = [2]int{net.X, net.Y}
	}
	lastLayoutSnap = snap
}

// OptimizeLayout optimizes the positions of nodes and networks based on the specified mode.
// By default it operates on the l2_physical layer and preserves ManualLocked items as fixed anchors.
func OptimizeLayout(ctx context.Context, store datastore.DataStore, mode int) (int, error) {
	return OptimizeLayoutWithOptions(ctx, store, LayoutOptions{
		Mode:              mode,
		Layer:             "l2_physical",
		RespectManualLock: true,
	})
}

// OptimizeLayoutWithOptions runs auto-layout with explicit layer filtering, manual-lock anchoring,
// and optional topology role hints.
func OptimizeLayoutWithOptions(ctx context.Context, store datastore.DataStore, opts LayoutOptions) (int, error) {
	res, err := ComputeLayoutWithOptions(ctx, store, opts)
	if err != nil {
		return 0, err
	}
	return res.Count, nil
}

// ComputeLayoutWithOptions executes auto-layout and returns computed positions.
// When opts.DryRun is true, coordinates are computed without mutating datastore or undo state.
func ComputeLayoutWithOptions(ctx context.Context, store datastore.DataStore, opts LayoutOptions) (*LayoutResult, error) {
	layoutMutex.Lock()
	defer layoutMutex.Unlock()

	if opts.Mode <= AutoLayoutNone {
		return &LayoutResult{NodePos: map[string][2]int{}, NetPos: map[string][2]int{}}, nil
	}

	if !opts.DryRun {
		saveSnapshot(ctx, store)
	}

	switch opts.Mode {
	case AutoLayoutHierarchical:
		return layoutHierarchical(ctx, store, opts)
	case AutoLayoutCluster:
		return layoutCluster(ctx, store, opts)
	case AutoLayoutCategorized:
		return layoutCategorized(ctx, store, opts)
	case AutoLayoutVLANCluster:
		return layoutVLANCluster(ctx, store, opts)
	default:
		return nil, fmt.Errorf("unknown layout mode: %d", opts.Mode)
	}
}

type nodeLineConn struct {
	targetID     string
	portID       string // port/polling ID on the source side
	targetPortID string // port/polling ID on the target side
}

func normalizeLayoutLayer(layer string) string {
	l := strings.ToLower(strings.TrimSpace(layer))
	if l == "" {
		return "l2_physical"
	}
	return l
}

// Helper: build line connection graph filtered to the target topology layer.
func getTopologyGraph(ctx context.Context, store datastore.DataStore, layer string) (map[string][]nodeLineConn, []*datastore.LineEnt) {
	conns := make(map[string][]nodeLineConn)
	rawLines, _ := store.ListLines(ctx)
	targetLayer := strings.ToLower(strings.TrimSpace(layer))
	filterAll := targetLayer == "all"
	if targetLayer == "" {
		targetLayer = "l2_physical"
	}

	lines := make([]*datastore.LineEnt, 0, len(rawLines))
	for _, l := range rawLines {
		if l == nil || strings.EqualFold(l.Status, "rejected") {
			continue
		}
		if !filterAll && normalizeLayoutLayer(l.Layer) != targetLayer {
			continue
		}
		lines = append(lines, l)
		conns[l.NodeID1] = append(conns[l.NodeID1], nodeLineConn{
			targetID:     l.NodeID2,
			portID:       l.PollingID1,
			targetPortID: l.PollingID2,
		})
		conns[l.NodeID2] = append(conns[l.NodeID2], nodeLineConn{
			targetID:     l.NodeID1,
			portID:       l.PollingID2,
			targetPortID: l.PollingID1,
		})
	}
	return conns, lines
}

func classifyGatewayOrRouter(n *datastore.NodeEnt, hints *LayoutHints) bool {
	if hints != nil && hints.DeviceRoles != nil {
		if role, ok := hints.DeviceRoles[n.ID]; ok && role != "" {
			r := strings.ToLower(role)
			return r == "gateway_router" || r == "router" || r == "firewall"
		}
	}
	return isGatewayOrRouter(n)
}

func classifyServer(n *datastore.NodeEnt, hints *LayoutHints) bool {
	if hints != nil && hints.DeviceRoles != nil {
		if role, ok := hints.DeviceRoles[n.ID]; ok && role != "" {
			r := strings.ToLower(role)
			return r == "server"
		}
	}
	return isServer(n)
}

func classifyClient(n *datastore.NodeEnt, hints *LayoutHints) bool {
	if hints != nil && hints.DeviceRoles != nil {
		if role, ok := hints.DeviceRoles[n.ID]; ok && role != "" {
			r := strings.ToLower(role)
			return r == "client"
		}
	}
	return isClient(n)
}

func prioritizeSTPRoot(nets []*datastore.NetworkEnt, hints *LayoutHints) []*datastore.NetworkEnt {
	if hints == nil || hints.STPRootNetID == "" || len(nets) <= 1 {
		return nets
	}
	idx := -1
	for i, net := range nets {
		if net != nil && net.ID == hints.STPRootNetID {
			idx = i
			break
		}
	}
	if idx <= 0 {
		return nets
	}
	out := make([]*datastore.NetworkEnt, 0, len(nets))
	out = append(out, nets[idx])
	out = append(out, nets[:idx]...)
	out = append(out, nets[idx+1:]...)
	return out
}

func cloneNodeMap(nodes []*datastore.NodeEnt) []*datastore.NodeEnt {
	out := make([]*datastore.NodeEnt, 0, len(nodes))
	for _, n := range nodes {
		if n != nil {
			cp := *n
			out = append(out, &cp)
		}
	}
	return out
}

func cloneNetList(nets []*datastore.NetworkEnt) []*datastore.NetworkEnt {
	out := make([]*datastore.NetworkEnt, 0, len(nets))
	for _, nw := range nets {
		if nw != nil {
			cp := *nw
			out = append(out, &cp)
		}
	}
	return out
}

func buildLayoutResult(nodes []*datastore.NodeEnt, nets []*datastore.NetworkEnt, movedCount int) *LayoutResult {
	res := &LayoutResult{
		Count:   movedCount,
		NodePos: make(map[string][2]int, len(nodes)),
		NetPos:  make(map[string][2]int, len(nets)),
	}
	for _, n := range nodes {
		res.NodePos[n.ID] = [2]int{n.X, n.Y}
	}
	for _, nw := range nets {
		res.NetPos[nw.ID] = [2]int{nw.X, nw.Y}
	}
	return res
}

func isGatewayOrRouter(n *datastore.NodeEnt) bool {
	icon := strings.ToLower(n.Icon)
	name := strings.ToLower(n.Name)
	if strings.Contains(icon, "router") || strings.Contains(name, "router") ||
		strings.Contains(name, "gateway") || strings.Contains(name, "vyos") ||
		strings.Contains(name, "rtx") || strings.Contains(name, "gw") {
		return true
	}
	parts := strings.Split(n.IP, ".")
	if len(parts) == 4 && (parts[3] == "1" || parts[3] == "254") {
		return true
	}
	return false
}

func isServer(n *datastore.NodeEnt) bool {
	icon := strings.ToLower(n.Icon)
	name := strings.ToLower(n.Name)
	descr := strings.ToLower(n.Descr)
	if strings.Contains(icon, "server") || strings.Contains(icon, "hdd") ||
		strings.Contains(icon, "database") || strings.Contains(icon, "nas") ||
		strings.Contains(icon, "cloud") {
		return true
	}
	if strings.Contains(name, "server") || strings.Contains(name, "nas") ||
		strings.Contains(descr, "protocol:http") || strings.Contains(descr, "protocol:dns") ||
		strings.Contains(descr, "protocol:ldap") || strings.Contains(descr, "protocol:imap") ||
		strings.Contains(descr, "protocol:smtp") || strings.Contains(descr, "protocol:ssh") {
		return true
	}
	return false
}

func isClient(n *datastore.NodeEnt) bool {
	icon := strings.ToLower(n.Icon)
	return strings.Contains(icon, "windows") || strings.Contains(icon, "mac") ||
		strings.Contains(icon, "linux") || strings.Contains(icon, "desktop") ||
		strings.Contains(icon, "laptop") || strings.Contains(icon, "pc")
}

// --------------------------------------------------------------------------------
// 1. 階層型レイアウト (Hierarchical / Tree)
// --------------------------------------------------------------------------------
func layoutHierarchical(ctx context.Context, store datastore.DataStore, opts LayoutOptions) (*LayoutResult, error) {
	rawNodes, _ := store.ListNodes(ctx)
	rawNets, _ := store.ListNetworks(ctx)
	nodeList := cloneNodeMap(rawNodes)
	netList := cloneNetList(rawNets)
	conns, lines := getTopologyGraph(ctx, store, opts.Layer)

	nodeMap := make(map[string]*datastore.NodeEnt, len(nodeList))
	for _, n := range nodeList {
		nodeMap[n.ID] = n
	}
	netMap := make(map[string]*datastore.NetworkEnt, len(netList))
	for _, net := range netList {
		netMap[net.ID] = net
	}

	placedNodes := make(map[string]bool)
	placedNets := make(map[string]bool)
	lockedNodes := make(map[string]bool)
	lockedNets := make(map[string]bool)
	updatedNodes := make(map[string]*datastore.NodeEnt)

	if opts.RespectManualLock {
		for _, n := range nodeList {
			if n.ManualLocked {
				placedNodes[n.ID] = true
				lockedNodes[n.ID] = true
			}
		}
		for _, net := range netList {
			if net.ManualLocked {
				placedNets[net.ID] = true
				lockedNets[net.ID] = true
			}
		}
	}

	// Identify Gateways / Routers for Layer 0 (placed Bottom-Up after lower layers)
	var gateways []*datastore.NodeEnt
	isGW := make(map[string]bool)
	for _, n := range nodeList {
		if classifyGatewayOrRouter(n, opts.Hints) {
			isGW[n.ID] = true
			if !lockedNodes[n.ID] {
				gateways = append(gateways, n)
			}
		}
	}

	// Step 1: Order and position Networks (Switches) in multi-tier hierarchy
	// (Core -> Dist -> Access -> Unmanaged when multi-tier links exist; single Layer 1 row otherwise)
	tiers := assignNetworkTiers(netList, conns, isGW, opts.Hints)
	var orderedNets []*datastore.NetworkEnt
	for _, t := range tiers {
		orderedNets = append(orderedNets, t...)
	}
	const switchBaseY = 280
	const switchGapX = 80
	const switchMaxX = 2500
	const tierGapY = 180

	maxNetBottomY := switchBaseY + defaultNetworkHeight
	movedNets := 0

	if len(tiers) <= 1 {
		netX := int(defaultMinX)
		netY := switchBaseY
		rowMaxH := 0

		for _, net := range orderedNets {
			w, h := networkDimensions(net)
			if lockedNets[net.ID] {
				if net.Y+h > maxNetBottomY {
					maxNetBottomY = net.Y + h
				}
				continue
			}

			// Count unique non-gateway child nodes directly connected to this network
			childSet := make(map[string]bool)
			for _, c := range conns["NET:"+net.ID] {
				if !strings.HasPrefix(c.targetID, "NET:") && !isGW[c.targetID] && nodeMap[c.targetID] != nil {
					childSet[c.targetID] = true
				}
			}
			// Reserve enough horizontal span so child nodes can fan out under their ports
			spanW := w
			if len(childSet) > 0 {
				needed := len(childSet) * int(defaultNodeSpacing)
				if needed > spanW {
					spanW = needed
				}
			}

			if netX > int(defaultMinX) && netX+spanW > switchMaxX {
				netX = int(defaultMinX)
				netY += rowMaxH + 220
				rowMaxH = 0
			}

			// Center the switch box within its reserved span
			net.X = netX + (spanW-w)/2
			net.Y = netY
			if !opts.DryRun {
				_ = store.SaveNetwork(ctx, net)
			}
			placedNets[net.ID] = true
			movedNets++

			if h > rowMaxH {
				rowMaxH = h
			}
			if net.Y+h > maxNetBottomY {
				maxNetBottomY = net.Y + h
			}
			netX += spanW + switchGapX
		}
	} else {
		tierY := switchBaseY
		for _, tierNets := range tiers {
			bottomY, moved := placeNetworkTierRow(tierNets, tierY, switchGapX, conns, isGW, nodeMap, netMap, placedNets, lockedNets)
			for _, nw := range moved {
				if !opts.DryRun {
					_ = store.SaveNetwork(ctx, nw)
				}
				movedNets++
			}
			if bottomY > maxNetBottomY {
				maxNetBottomY = bottomY
			}
			tierY = bottomY + tierGapY
		}
	}

	// Step 2: Position nodes directly connected to switches (Layer 2)
	// Includes multi-port nodes and lines with empty portID (handled by portOffset fallback)
	var directSwitchNodes []*datastore.NodeEnt
	directSet := make(map[string]bool)
	for _, net := range orderedNets {
		for _, c := range conns["NET:"+net.ID] {
			if strings.HasPrefix(c.targetID, "NET:") || isGW[c.targetID] || directSet[c.targetID] || lockedNodes[c.targetID] {
				continue
			}
			if n := nodeMap[c.targetID]; n != nil {
				directSet[n.ID] = true
				directSwitchNodes = append(directSwitchNodes, n)
			}
		}
	}

	layerY := maxNetBottomY + 100
	if len(directSwitchNodes) > 0 {
		layerY = placeRowWithCrossingMinimization(
			directSwitchNodes,
			layerY,
			defaultNodeSpacing,
			conns,
			lines,
			placedNodes,
			placedNets,
			nodeMap,
			netMap,
			updatedNodes,
		)
		layerY += 130
	}

	// Step 3: Place gateways in Layer 0 (Y = 100).
	if len(gateways) > 0 {
		var anchoredGWs []*datastore.NodeEnt
		var subtreeGWs []*datastore.NodeEnt
		var isolatedGWs []*datastore.NodeEnt

		for _, gw := range gateways {
			if _, ok := nodeIdealX(gw.ID, conns, placedNodes, placedNets, nodeMap, netMap); ok {
				anchoredGWs = append(anchoredGWs, gw)
			} else if len(conns[gw.ID]) > 0 {
				subtreeGWs = append(subtreeGWs, gw)
			} else {
				isolatedGWs = append(isolatedGWs, gw)
			}
		}

		if len(anchoredGWs) > 0 {
			placeRowWithCrossingMinimization(
				anchoredGWs,
				100,
				160.0,
				conns,
				lines,
				placedNodes,
				placedNets,
				nodeMap,
				netMap,
				updatedNodes,
			)
		}

		// Compute clear X to the right of all placed switches and Layer 2 nodes
		clearX := int(defaultMinX)
		for _, net := range orderedNets {
			w, _ := networkDimensions(net)
			if net.X+w+100 > clearX {
				clearX = net.X + w + 100
			}
		}
		for _, n := range directSwitchNodes {
			if n.X+int(defaultNodeSpacing) > clearX {
				clearX = n.X + int(defaultNodeSpacing)
			}
		}
		for _, gw := range anchoredGWs {
			if gw.X+160 > clearX {
				clearX = gw.X + 160
			}
		}

		sort.SliceStable(subtreeGWs, func(i, j int) bool {
			if subtreeGWs[i].Name != subtreeGWs[j].Name {
				return subtreeGWs[i].Name < subtreeGWs[j].Name
			}
			return subtreeGWs[i].ID < subtreeGWs[j].ID
		})
		for _, gw := range subtreeGWs {
			gw.X = clearX
			gw.Y = 100
			placedNodes[gw.ID] = true
			updatedNodes[gw.ID] = gw
			clearX += 160
		}

		sort.SliceStable(isolatedGWs, func(i, j int) bool {
			if isolatedGWs[i].Name != isolatedGWs[j].Name {
				return isolatedGWs[i].Name < isolatedGWs[j].Name
			}
			return isolatedGWs[i].ID < isolatedGWs[j].ID
		})
		isoX := int(defaultMinX)
		if len(anchoredGWs) > 0 || len(subtreeGWs) > 0 {
			isoX = clearX
		}
		for _, gw := range isolatedGWs {
			gw.X = isoX
			gw.Y = 100
			placedNodes[gw.ID] = true
			updatedNodes[gw.ID] = gw
			isoX += 160
		}
	}

	// BFS multi-hop connected nodes (Layer 3+)
	for {
		var nextLayer []*datastore.NodeEnt
		for _, n := range nodeList {
			if placedNodes[n.ID] {
				continue
			}
			for _, c := range conns[n.ID] {
				if !strings.HasPrefix(c.targetID, "NET:") && placedNodes[c.targetID] {
					nextLayer = append(nextLayer, n)
					break
				}
			}
		}
		if len(nextLayer) == 0 {
			break
		}
		layerY = placeRowWithCrossingMinimization(
			nextLayer,
			layerY,
			defaultNodeSpacing,
			conns,
			lines,
			placedNodes,
			placedNets,
			nodeMap,
			netMap,
			updatedNodes,
		)
		layerY += 120
	}

	// Any remaining connected nodes (disconnected connected-components not touching switches/gateways)
	var remainingConnected []*datastore.NodeEnt
	var unconnected []*datastore.NodeEnt
	for _, n := range nodeList {
		if placedNodes[n.ID] {
			continue
		}
		if len(conns[n.ID]) > 0 {
			remainingConnected = append(remainingConnected, n)
		} else {
			unconnected = append(unconnected, n)
		}
	}

	if len(remainingConnected) > 0 {
		layerY = placeRowWithCrossingMinimization(
			remainingConnected,
			layerY,
			defaultNodeSpacing,
			conns,
			lines,
			placedNodes,
			placedNets,
			nodeMap,
			netMap,
			updatedNodes,
		)
		layerY += 120
	}

	// Bottom-Up refinement for unlocked Gateways (Layer 0) now that all children are placed
	if len(gateways) > 0 {
		for _, gw := range gateways {
			delete(placedNodes, gw.ID)
		}
		placeRowWithCrossingMinimization(
			gateways,
			100,
			160.0,
			conns,
			lines,
			placedNodes,
			placedNets,
			nodeMap,
			netMap,
			updatedNodes,
		)
	}

	// Step 4: Position unconnected (isolated) nodes neatly in an inventory grid at the bottom
	if len(unconnected) > 0 {
		sort.SliceStable(unconnected, func(i, j int) bool {
			if unconnected[i].Name != unconnected[j].Name {
				return unconnected[i].Name < unconnected[j].Name
			}
			return unconnected[i].ID < unconnected[j].ID
		})
		uncX := int(defaultMinX)
		uncY := layerY + 40
		for _, n := range unconnected {
			n.X = uncX
			n.Y = uncY
			placedNodes[n.ID] = true
			updatedNodes[n.ID] = n
			uncX += 120
			if uncX > int(defaultMaxRowX) {
				uncX = int(defaultMinX)
				uncY += 100
			}
		}
	}

	var saveList []*datastore.NodeEnt
	for _, n := range updatedNodes {
		saveList = append(saveList, n)
	}
	if !opts.DryRun {
		if len(saveList) > 0 {
			_ = store.SaveNodes(ctx, saveList)
		}
		_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:  time.Now().UnixNano(),
			Type:  "system",
			Level: "info",
			Event: fmt.Sprintf("Optimized map layout: Hierarchical (%d nodes, %d networks)", len(saveList), movedNets),
		})
	}

	return buildLayoutResult(nodeList, netList, len(saveList)+movedNets), nil
}

// --------------------------------------------------------------------------------
// 2. クラスタ型レイアウト (Cluster / Hub & Spoke)
// --------------------------------------------------------------------------------
func layoutCluster(ctx context.Context, store datastore.DataStore, opts LayoutOptions) (*LayoutResult, error) {
	rawNodes, _ := store.ListNodes(ctx)
	rawNets, _ := store.ListNetworks(ctx)
	nodeList := cloneNodeMap(rawNodes)
	netList := cloneNetList(rawNets)
	conns, _ := getTopologyGraph(ctx, store, opts.Layer)

	nodeMap := make(map[string]*datastore.NodeEnt, len(nodeList))
	for _, n := range nodeList {
		nodeMap[n.ID] = n
	}

	placedNodes := make(map[string]bool)
	lockedNets := make(map[string]bool)
	updatedNodes := make(map[string]*datastore.NodeEnt)

	if opts.RespectManualLock {
		for _, n := range nodeList {
			if n.ManualLocked {
				placedNodes[n.ID] = true
			}
		}
		for _, net := range netList {
			if net.ManualLocked {
				lockedNets[net.ID] = true
			}
		}
	}

	// Step 1: Arrange Networks (Switches) as cluster centers, ordered by inter-network links
	orderedNets := prioritizeSTPRoot(orderNetworks(netList, conns), opts.Hints)

	clusterX := 200.0
	clusterCenterY := 450.0
	rowMaxRadius := 250.0
	maxBottomY := clusterCenterY + 250.0
	movedNets := 0

	for _, net := range orderedNets {
		w, h := networkDimensions(net)

		// Collect unique unlocked nodes connected to this network with their average port offset
		type clusterChild struct {
			node  *datastore.NodeEnt
			avgDX float64
			avgDY float64
			count int
		}
		childMap := make(map[string]*clusterChild)
		netIDKey := "NET:" + net.ID
		for _, conn := range conns[netIDKey] {
			if strings.HasPrefix(conn.targetID, "NET:") {
				continue
			}
			n := nodeMap[conn.targetID]
			if n == nil || placedNodes[n.ID] {
				continue
			}
			dx, dy := portOffset(net, conn.portID)
			ch, exists := childMap[n.ID]
			if !exists {
				ch = &clusterChild{node: n}
				childMap[n.ID] = ch
			}
			ch.avgDX += dx
			ch.avgDY += dy
			ch.count++
		}

		children := make([]*clusterChild, 0, len(childMap))
		for _, ch := range childMap {
			ch.avgDX /= float64(ch.count)
			ch.avgDY /= float64(ch.count)
			placedNodes[ch.node.ID] = true
			children = append(children, ch)
		}

		nodeCount := len(children)
		radius := math.Max(float64(w)/2.0+150.0, float64(nodeCount)*34.0)
		if radius < 200.0 {
			radius = 200.0
		}

		var centerX, centerY float64
		if lockedNets[net.ID] {
			centerX = float64(net.X) + float64(w)/2.0
			centerY = float64(net.Y) + float64(h)/2.0
		} else {
			if clusterX > 200.0 && clusterX+radius*2 > 2600.0 {
				clusterX = 200.0
				clusterCenterY += rowMaxRadius*2 + 220.0
				rowMaxRadius = 250.0
			}
			centerX = clusterX + radius
			centerY = clusterCenterY
			net.X = int(math.Round(centerX - float64(w)/2.0))
			net.Y = int(math.Round(centerY - float64(h)/2.0))
			if !opts.DryRun {
				_ = store.SaveNetwork(ctx, net)
			}
			movedNets++
			if radius > rowMaxRadius {
				rowMaxRadius = radius
			}
			clusterX += radius*2 + 180.0
		}

		if nodeCount > 0 {
			minPortY, maxPortY := math.MaxFloat64, -math.MaxFloat64
			for _, ch := range children {
				if ch.avgDY < minPortY {
					minPortY = ch.avgDY
				}
				if ch.avgDY > maxPortY {
					maxPortY = ch.avgDY
				}
			}
			multiRow := (maxPortY - minPortY) > 20.0
			midPortY := (minPortY + maxPortY) / 2.0

			sortByPortX := func(list []*clusterChild) {
				sort.SliceStable(list, func(i, j int) bool {
					if math.Abs(list[i].avgDX-list[j].avgDX) > 1e-6 {
						return list[i].avgDX < list[j].avgDX
					}
					return list[i].node.ID < list[j].node.ID
				})
			}

			placeArc := func(list []*clusterChild, startAngle, endAngle float64) {
				if len(list) == 0 {
					return
				}
				if len(list) == 1 {
					angle := (startAngle + endAngle) / 2.0
					list[0].node.X = int(math.Round(centerX + radius*math.Cos(angle)))
					list[0].node.Y = int(math.Round(centerY + radius*math.Sin(angle)))
					updatedNodes[list[0].node.ID] = list[0].node
					return
				}
				step := (endAngle - startAngle) / float64(len(list)-1)
				for i, ch := range list {
					angle := startAngle + float64(i)*step
					ch.node.X = int(math.Round(centerX + radius*math.Cos(angle)))
					ch.node.Y = int(math.Round(centerY + radius*math.Sin(angle)))
					updatedNodes[ch.node.ID] = ch.node
				}
			}

			if !multiRow && nodeCount <= 8 {
				sortByPortX(children)
				placeArc(children, math.Pi*0.85, math.Pi*0.15)
			} else if multiRow {
				var upper, lower []*clusterChild
				for _, ch := range children {
					if ch.avgDY <= midPortY {
						upper = append(upper, ch)
					} else {
						lower = append(lower, ch)
					}
				}
				sortByPortX(upper)
				sortByPortX(lower)
				placeArc(upper, -math.Pi*0.85, -math.Pi*0.15)
				placeArc(lower, math.Pi*0.85, math.Pi*0.15)
			} else {
				sortByPortX(children)
				var upper, lower []*clusterChild
				for i, ch := range children {
					if i%2 == 0 {
						lower = append(lower, ch)
					} else {
						upper = append(upper, ch)
					}
				}
				placeArc(upper, -math.Pi*0.85, -math.Pi*0.15)
				placeArc(lower, math.Pi*0.85, math.Pi*0.15)
			}
		}

		if centerY+radius > maxBottomY {
			maxBottomY = centerY + radius
		}
	}

	// Step 2: Handle remaining unlocked nodes
	var remaining []*datastore.NodeEnt
	for _, n := range nodeList {
		if !placedNodes[n.ID] {
			remaining = append(remaining, n)
		}
	}
	sort.SliceStable(remaining, func(i, j int) bool {
		if remaining[i].Name != remaining[j].Name {
			return remaining[i].Name < remaining[j].Name
		}
		return remaining[i].ID < remaining[j].ID
	})

	remX := int(defaultMinX)
	remY := int(math.Round(maxBottomY)) + 150
	for _, n := range remaining {
		n.X = remX
		n.Y = remY
		updatedNodes[n.ID] = n
		remX += 130
		if remX > int(defaultMaxRowX) {
			remX = int(defaultMinX)
			remY += 100
		}
	}

	var saveList []*datastore.NodeEnt
	for _, n := range updatedNodes {
		saveList = append(saveList, n)
	}
	if !opts.DryRun {
		if len(saveList) > 0 {
			_ = store.SaveNodes(ctx, saveList)
		}
		_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:  time.Now().UnixNano(),
			Type:  "system",
			Level: "info",
			Event: fmt.Sprintf("Optimized map layout: Cluster (%d nodes, %d networks)", len(saveList), movedNets),
		})
	}

	return buildLayoutResult(nodeList, netList, len(saveList)+movedNets), nil
}

// --------------------------------------------------------------------------------
// 3. デバイス種別型レイアウト (Categorized / Device Type)
// --------------------------------------------------------------------------------
func layoutCategorized(ctx context.Context, store datastore.DataStore, opts LayoutOptions) (*LayoutResult, error) {
	rawNodes, _ := store.ListNodes(ctx)
	rawNets, _ := store.ListNetworks(ctx)
	nodeList := cloneNodeMap(rawNodes)
	netList := cloneNetList(rawNets)
	conns, lines := getTopologyGraph(ctx, store, opts.Layer)

	nodeMap := make(map[string]*datastore.NodeEnt, len(nodeList))
	for _, n := range nodeList {
		nodeMap[n.ID] = n
	}
	netMap := make(map[string]*datastore.NetworkEnt, len(netList))
	for _, net := range netList {
		netMap[net.ID] = net
	}

	placedNodes := make(map[string]bool)
	placedNets := make(map[string]bool)
	lockedNodes := make(map[string]bool)
	lockedNets := make(map[string]bool)
	updatedNodes := make(map[string]*datastore.NodeEnt)

	if opts.RespectManualLock {
		for _, n := range nodeList {
			if n.ManualLocked {
				placedNodes[n.ID] = true
				lockedNodes[n.ID] = true
			}
		}
		for _, net := range netList {
			if net.ManualLocked {
				placedNets[net.ID] = true
				lockedNets[net.ID] = true
			}
		}
	}

	// Category buckets (excluding manually locked nodes which remain fixed anchors)
	var gateways []*datastore.NodeEnt
	var servers []*datastore.NodeEnt
	var clients []*datastore.NodeEnt
	var others []*datastore.NodeEnt

	nodeCategory := make(map[string]int, len(nodeList))
	for _, n := range nodeList {
		cat := 3
		if classifyGatewayOrRouter(n, opts.Hints) {
			cat = 0
		} else if classifyServer(n, opts.Hints) {
			cat = 1
		} else if classifyClient(n, opts.Hints) {
			cat = 2
		}
		nodeCategory[n.ID] = cat
		if lockedNodes[n.ID] {
			continue
		}
		switch cat {
		case 0:
			gateways = append(gateways, n)
		case 1:
			servers = append(servers, n)
		case 2:
			clients = append(clients, n)
		default:
			others = append(others, n)
		}
	}

	// Reserve Y space for Section 1 (Gateways) which will be aligned Bottom-Up
	curY := 100
	gwY := curY
	if len(gateways) > 0 {
		gwPerRow := int(math.Floor((defaultMaxRowX-defaultMinX)/150.0)) + 1
		gwRows := (len(gateways)-1)/gwPerRow + 1
		curY += (gwRows-1)*defaultSubRowStepY + 130
	}

	// Section 2: Switches (NetworkEnt), ordered to keep connected switches adjacent
	orderedNets := prioritizeSTPRoot(orderNetworks(netList, conns), opts.Hints)
	movedNets := 0
	if len(orderedNets) > 0 {
		nx := int(defaultMinX)
		maxH := 0
		for _, net := range orderedNets {
			w, h := networkDimensions(net)
			if lockedNets[net.ID] {
				if net.Y+h > curY+maxH {
					maxH = (net.Y + h) - curY
				}
				continue
			}
			// Estimate max connected nodes in any single lower category under this switch
			catCounts := make(map[int]map[string]bool)
			for _, c := range conns["NET:"+net.ID] {
				if strings.HasPrefix(c.targetID, "NET:") {
					continue
				}
				cat, ok := nodeCategory[c.targetID]
				if !ok || cat == 0 {
					continue
				}
				if catCounts[cat] == nil {
					catCounts[cat] = make(map[string]bool)
				}
				catCounts[cat][c.targetID] = true
			}
			maxCatChildren := 0
			for _, s := range catCounts {
				if len(s) > maxCatChildren {
					maxCatChildren = len(s)
				}
			}
			spanW := w
			if maxCatChildren > 0 {
				needed := maxCatChildren * int(defaultNodeSpacing)
				if needed > spanW {
					spanW = needed
				}
			}

			if nx > int(defaultMinX) && nx+spanW > int(defaultMaxRowX) {
				nx = int(defaultMinX)
				curY += maxH + 60
				maxH = 0
			}
			net.X = nx + (spanW-w)/2
			net.Y = curY
			if h > maxH {
				maxH = h
			}
			if !opts.DryRun {
				_ = store.SaveNetwork(ctx, net)
			}
			placedNets[net.ID] = true
			movedNets++
			nx += spanW + 60
		}
		curY += maxH + 110
	}

	// Section 3: Servers & Infrastructure (Top-Down port-aware crossing minimization)
	serversY := curY
	if len(servers) > 0 {
		curY = placeRowWithCrossingMinimization(
			servers,
			serversY,
			140.0,
			conns,
			lines,
			placedNodes,
			placedNets,
			nodeMap,
			netMap,
			updatedNodes,
		)
		curY += 130
	}

	// Section 4: Clients & PCs
	clientsY := curY
	if len(clients) > 0 {
		curY = placeRowWithCrossingMinimization(
			clients,
			clientsY,
			defaultNodeSpacing,
			conns,
			lines,
			placedNodes,
			placedNets,
			nodeMap,
			netMap,
			updatedNodes,
		)
		curY += 130
	}

	// Section 5: Others & IoT
	othersY := curY
	if len(others) > 0 {
		placeRowWithCrossingMinimization(
			others,
			othersY,
			120.0,
			conns,
			lines,
			placedNodes,
			placedNets,
			nodeMap,
			netMap,
			updatedNodes,
		)
	}

	// Section 1: Gateways & Routers (Bottom-Up alignment to Switches/Servers/Clients/Others)
	if len(gateways) > 0 {
		placeRowWithCrossingMinimization(
			gateways,
			gwY,
			150.0,
			conns,
			lines,
			placedNodes,
			placedNets,
			nodeMap,
			netMap,
			updatedNodes,
		)
	}

	// Second Top-Down refinement pass on unlocked Servers/Clients/Others
	if len(gateways) > 0 {
		if len(servers) > 0 {
			for _, n := range servers {
				delete(placedNodes, n.ID)
			}
			placeRowWithCrossingMinimization(
				servers,
				serversY,
				140.0,
				conns,
				lines,
				placedNodes,
				placedNets,
				nodeMap,
				netMap,
				updatedNodes,
			)
		}
		if len(clients) > 0 {
			for _, n := range clients {
				delete(placedNodes, n.ID)
			}
			placeRowWithCrossingMinimization(
				clients,
				clientsY,
				defaultNodeSpacing,
				conns,
				lines,
				placedNodes,
				placedNets,
				nodeMap,
				netMap,
				updatedNodes,
			)
		}
		if len(others) > 0 {
			for _, n := range others {
				delete(placedNodes, n.ID)
			}
			placeRowWithCrossingMinimization(
				others,
				othersY,
				120.0,
				conns,
				lines,
				placedNodes,
				placedNets,
				nodeMap,
				netMap,
				updatedNodes,
			)
		}
	}

	var saveList []*datastore.NodeEnt
	for _, n := range updatedNodes {
		saveList = append(saveList, n)
	}
	if !opts.DryRun {
		if len(saveList) > 0 {
			_ = store.SaveNodes(ctx, saveList)
		}
		_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:  time.Now().UnixNano(),
			Type:  "system",
			Level: "info",
			Event: fmt.Sprintf("Optimized map layout: Categorized (%d nodes, %d networks)", len(saveList), movedNets),
		})
	}

	return buildLayoutResult(nodeList, netList, len(saveList)+movedNets), nil
}
