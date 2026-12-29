package layout

import (
	"context"
	"fmt"
	"math"
	"net"
	"sort"
	"strings"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

// --------------------------------------------------------------------------------
// 4. VLAN / サブネット クラスタ型レイアウト (AutoLayoutVLANCluster)
// --------------------------------------------------------------------------------
func layoutVLANCluster(ctx context.Context, store datastore.DataStore, opts LayoutOptions) (*LayoutResult, error) {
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
	for _, nw := range netList {
		netMap[nw.ID] = nw
	}

	// Infer VLAN membership from LayoutHints or LineEnt.VLANs
	lineVLANs := make(map[string][]int)
	for _, l := range lines {
		if len(l.VLANs) == 0 {
			continue
		}
		if !strings.HasPrefix(l.NodeID1, "NET:") {
			lineVLANs[l.NodeID1] = append(lineVLANs[l.NodeID1], l.VLANs...)
		}
		if !strings.HasPrefix(l.NodeID2, "NET:") {
			lineVLANs[l.NodeID2] = append(lineVLANs[l.NodeID2], l.VLANs...)
		}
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
		for _, nw := range netList {
			if nw.ManualLocked {
				placedNets[nw.ID] = true
				lockedNets[nw.ID] = true
			}
		}
	}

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

	// Step 1: Place switches in multi-tier hierarchy (Core -> Dist -> Access -> Unmanaged)
	tiers := assignNetworkTiers(netList, conns, isGW, opts.Hints)
	const switchBaseY = 280
	const switchGapX = 80
	const tierGapY = 180
	tierY := switchBaseY
	maxNetBottomY := switchBaseY + defaultNetworkHeight
	movedNets := 0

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

	// Step 2: Partition unlocked non-gateway nodes into VLAN / Subnet clusters
	clusterMap := make(map[string][]*datastore.NodeEnt)
	for _, n := range nodeList {
		if lockedNodes[n.ID] || isGW[n.ID] {
			continue
		}
		key := resolveNodeClusterKey(n, opts.Hints, lineVLANs)
		clusterMap[key] = append(clusterMap[key], n)
	}

	type vlanGroup struct {
		key      string
		nodes    []*datastore.NodeEnt
		idealX   float64
		hasIdeal bool
	}
	groups := make([]vlanGroup, 0, len(clusterMap))
	for k, list := range clusterMap {
		sumX := 0.0
		cnt := 0
		for _, n := range list {
			if ix, ok := nodeIdealX(n.ID, conns, placedNodes, placedNets, nodeMap, netMap); ok {
				sumX += ix
				cnt++
			}
		}
		g := vlanGroup{key: k, nodes: list}
		if cnt > 0 {
			g.idealX = sumX / float64(cnt)
			g.hasIdeal = true
		}
		groups = append(groups, g)
	}

	// Order clusters left-to-right by their mean connected switch port X so inter-cluster lines don't cross
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].hasIdeal != groups[j].hasIdeal {
			return groups[i].hasIdeal
		}
		if groups[i].hasIdeal && math.Abs(groups[i].idealX-groups[j].idealX) > 1e-6 {
			return groups[i].idealX < groups[j].idealX
		}
		return groups[i].key < groups[j].key
	})

	// Step 3: Place each VLAN/Subnet cluster band with crossing minimization
	curY := maxNetBottomY + 110
	for _, g := range groups {
		curY = placeRowWithCrossingMinimization(
			g.nodes,
			curY,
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

	// Step 4: Bottom-Up Gateway alignment at Layer 0 (Y = 100)
	if len(gateways) > 0 {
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
			Event: fmt.Sprintf("Optimized map layout: VLAN Cluster (%d nodes, %d networks, %d clusters)", len(saveList), movedNets, len(groups)),
		})
	}

	return buildLayoutResult(nodeList, netList, len(saveList)+movedNets), nil
}

func resolveNodeClusterKey(n *datastore.NodeEnt, hints *LayoutHints, lineVLANs map[string][]int) string {
	if hints != nil && hints.NodeVLANs != nil {
		if vs := hints.NodeVLANs[n.ID]; len(vs) > 0 && vs[0] > 0 {
			return fmt.Sprintf("VLAN %04d", vs[0])
		}
	}
	if vs := lineVLANs[n.ID]; len(vs) > 0 && vs[0] > 0 {
		return fmt.Sprintf("VLAN %04d", vs[0])
	}
	if ip := net.ParseIP(strings.TrimSpace(n.IP)).To4(); ip != nil {
		return fmt.Sprintf("Subnet %d.%d.%d.0/24", ip[0], ip[1], ip[2])
	}
	return "ZZ-Other"
}
