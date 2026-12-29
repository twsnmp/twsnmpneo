package layout

import (
	"math"
	"sort"
	"strings"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

// assignNetworkTiers groups NetworkEnt switches into hierarchical tiers (Core -> Dist -> Access -> Unmanaged)
// when multi-tier relationships exist (STP Root, Gateway-anchored switch, managed->unmanaged hub, or 3+ switch tree).
// For flat or simple 2-switch peer topologies, all switches stay in a single Tier 0 for backwards compatibility.
func assignNetworkTiers(
	netList []*datastore.NetworkEnt,
	conns map[string][]nodeLineConn,
	isGW map[string]bool,
	hints *LayoutHints,
) [][]*datastore.NetworkEnt {
	if len(netList) <= 1 {
		if len(netList) == 0 {
			return nil
		}
		return [][]*datastore.NetworkEnt{netList}
	}

	netByID := make(map[string]*datastore.NetworkEnt, len(netList))
	netAdj := make(map[string][]string, len(netList))
	hasInterSwitchLink := false
	hasManagedToUnmanaged := false
	gwConnectedNets := make(map[string]bool)

	for _, nw := range netList {
		netByID[nw.ID] = nw
	}
	for _, nw := range netList {
		seenPeer := make(map[string]bool)
		for _, c := range conns["NET:"+nw.ID] {
			if strings.HasPrefix(c.targetID, "NET:") {
				peerID := strings.TrimPrefix(c.targetID, "NET:")
				if peerID != nw.ID && netByID[peerID] != nil && !seenPeer[peerID] {
					seenPeer[peerID] = true
					netAdj[nw.ID] = append(netAdj[nw.ID], peerID)
					hasInterSwitchLink = true
					if !nw.Unmanaged && netByID[peerID].Unmanaged {
						hasManagedToUnmanaged = true
					}
				}
			} else if isGW[c.targetID] {
				gwConnectedNets[nw.ID] = true
			}
		}
	}

	if !hasInterSwitchLink {
		return [][]*datastore.NetworkEnt{orderNetworks(netList, conns)}
	}

	// Determine whether multi-tier layout should activate
	var roots []string
	rootSet := make(map[string]bool)
	addRoot := func(id string) {
		if id != "" && netByID[id] != nil && !rootSet[id] {
			rootSet[id] = true
			roots = append(roots, id)
		}
	}

	if hints != nil && hints.STPRootNetID != "" {
		addRoot(hints.STPRootNetID)
	}
	if hints != nil && hints.DeviceRoles != nil {
		for _, nw := range netList {
			role := strings.ToLower(hints.DeviceRoles["NET:"+nw.ID])
			if role == "core_switch" {
				addRoot(nw.ID)
			}
		}
	}
	if len(roots) == 0 {
		for _, nw := range netList {
			if gwConnectedNets[nw.ID] && !nw.Unmanaged {
				addRoot(nw.ID)
			}
		}
	}
	if len(roots) == 0 && hasManagedToUnmanaged {
		for _, nw := range netList {
			if !nw.Unmanaged && len(netAdj[nw.ID]) > 0 {
				addRoot(nw.ID)
			}
		}
	}
	// For 3+ connected switches with a clear hub (degree >= 2), elect the highest-degree managed switch as root
	if len(roots) == 0 && len(netList) >= 3 {
		bestID := ""
		bestDeg := 1
		for _, nw := range netList {
			if nw.Unmanaged {
				continue
			}
			deg := len(netAdj[nw.ID])
			if deg > bestDeg || (deg == bestDeg && bestID != "" && nw.Name < netByID[bestID].Name) {
				bestDeg = deg
				bestID = nw.ID
			}
		}
		if bestID != "" {
			addRoot(bestID)
		}
	}

	// No multi-tier anchor -> preserve flat single-row ordering
	if len(roots) == 0 {
		return [][]*datastore.NetworkEnt{orderNetworks(netList, conns)}
	}

	// BFS from roots to assign tier depth
	tierOf := make(map[string]int, len(netList))
	queue := make([]string, 0, len(netList))
	for _, r := range roots {
		tierOf[r] = 0
		queue = append(queue, r)
	}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		currTier := tierOf[curr]
		for _, peerID := range netAdj[curr] {
			if _, visited := tierOf[peerID]; !visited {
				tierOf[peerID] = currTier + 1
				queue = append(queue, peerID)
			}
		}
	}

	// Unreached switches (separate components) sit in Tier 0 unless they are unmanaged hubs
	maxTier := 0
	for _, t := range tierOf {
		if t > maxTier {
			maxTier = t
		}
	}
	for _, nw := range netList {
		if _, ok := tierOf[nw.ID]; !ok {
			if nw.Unmanaged && maxTier > 0 {
				tierOf[nw.ID] = maxTier
			} else {
				tierOf[nw.ID] = 0
			}
		}
	}

	// Group by tier
	maxTier = 0
	for _, t := range tierOf {
		if t > maxTier {
			maxTier = t
		}
	}
	tiers := make([][]*datastore.NetworkEnt, maxTier+1)
	for _, nw := range netList {
		t := tierOf[nw.ID]
		tiers[t] = append(tiers[t], nw)
	}
	for t := range tiers {
		tiers[t] = orderNetworks(tiers[t], conns)
		if t == 0 {
			tiers[t] = prioritizeSTPRoot(tiers[t], hints)
		}
	}
	return tiers
}

// networkIdealX computes the mean X coordinate of already-placed parent switch ports or nodes connected to net.
func networkIdealX(
	net *datastore.NetworkEnt,
	conns map[string][]nodeLineConn,
	placedNets map[string]bool,
	netMap map[string]*datastore.NetworkEnt,
) (float64, bool) {
	sumX := 0.0
	cnt := 0
	for _, c := range conns["NET:"+net.ID] {
		if !strings.HasPrefix(c.targetID, "NET:") {
			continue
		}
		peerID := strings.TrimPrefix(c.targetID, "NET:")
		if !placedNets[peerID] {
			continue
		}
		peer := netMap[peerID]
		if peer == nil {
			continue
		}
		dx, _ := portOffset(peer, c.targetPortID)
		sumX += float64(peer.X) + dx
		cnt++
	}
	if cnt == 0 {
		return 0, false
	}
	return sumX / float64(cnt), true
}

// placeNetworkTierRow positions a horizontal row of child-tier switches aligned beneath their parent ports
// without overlapping each other.
func placeNetworkTierRow(
	tierNets []*datastore.NetworkEnt,
	tierY int,
	gapX int,
	conns map[string][]nodeLineConn,
	isGW map[string]bool,
	nodeMap map[string]*datastore.NodeEnt,
	netMap map[string]*datastore.NetworkEnt,
	placedNets map[string]bool,
	lockedNets map[string]bool,
) (maxBottomY int, moved []*datastore.NetworkEnt) {
	type netPlacement struct {
		net    *datastore.NetworkEnt
		w      int
		h      int
		spanW  int
		idealX float64
		hasRef bool
	}

	var items []netPlacement
	maxBottomY = tierY + defaultNetworkHeight

	for _, net := range tierNets {
		w, h := networkDimensions(net)
		if lockedNets[net.ID] {
			if net.Y+h > maxBottomY {
				maxBottomY = net.Y + h
			}
			continue
		}
		childSet := make(map[string]bool)
		for _, c := range conns["NET:"+net.ID] {
			if !strings.HasPrefix(c.targetID, "NET:") && !isGW[c.targetID] && nodeMap[c.targetID] != nil {
				childSet[c.targetID] = true
			}
		}
		spanW := w
		if len(childSet) > 0 {
			if needed := len(childSet) * int(defaultNodeSpacing); needed > spanW {
				spanW = needed
			}
		}
		ix, ok := networkIdealX(net, conns, placedNets, netMap)
		items = append(items, netPlacement{
			net:    net,
			w:      w,
			h:      h,
			spanW:  spanW,
			idealX: ix,
			hasRef: ok,
		})
	}

	// Sort child-tier switches by parent port X so inter-tier trunk lines do not cross
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].hasRef != items[j].hasRef {
			return items[i].hasRef
		}
		if items[i].hasRef && math.Abs(items[i].idealX-items[j].idealX) > 1e-6 {
			return items[i].idealX < items[j].idealX
		}
		if items[i].net.Name != items[j].net.Name {
			return items[i].net.Name < items[j].net.Name
		}
		return items[i].net.ID < items[j].net.ID
	})

	curLeftX := int(defaultMinX)
	for _, it := range items {
		desiredLeft := curLeftX
		if it.hasRef {
			centered := int(math.Round(it.idealX)) - it.spanW/2
			if centered > desiredLeft {
				desiredLeft = centered
			}
		}
		it.net.X = desiredLeft + (it.spanW-it.w)/2
		it.net.Y = tierY
		placedNets[it.net.ID] = true
		moved = append(moved, it.net)
		if it.net.Y+it.h > maxBottomY {
			maxBottomY = it.net.Y + it.h
		}
		curLeftX = desiredLeft + it.spanW + gapX
	}

	return maxBottomY, moved
}
