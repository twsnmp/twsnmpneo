package topology

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

// SwitchFDBSnapshot bundles a switch's FDB entries and known uplink ports for set-intersection analysis.
type SwitchFDBSnapshot struct {
	Network              *datastore.NetworkEnt
	FDBEntries           []*FDBTableEnt
	ConfirmedUplinkPorts map[int]bool // ifIndex -> true if already confirmed by LLDP/CDP/STP/LAG
	IfNames              map[int]string
}

// UnmanagedSwitchResult holds inferred FDB uplinks and synthesized virtual unmanaged switches.
type UnmanagedSwitchResult struct {
	UplinkEvidences []TopologyEvidence
	VirtualNetworks []*datastore.NetworkEnt
	VirtualLines    []NeighborLineEnt
	// HandledEndpoints maps "<switchNetID>|<ifIndex>|<nodeID>" -> true for links moved under a virtual switch.
	HandledEndpoints map[string]bool
}

// AnalyzeFDBTopology applies FDB set-intersection heuristics to:
// 1. Infer switch-to-switch uplinks where LLDP/CDP is disabled:
//    M(A,p) contains a MAC of B, M(B,q) contains a MAC of A, and M(A,p) ∩ M(B,q) == ∅.
// 2. Synthesize virtual unmanaged switches (NetworkEnt{Unmanaged: true}) on non-uplink access ports
//    where >= minHostsPerUnmanaged known endpoint devices share the same switch port.
func AnalyzeFDBTopology(
	resolver *EntityResolver,
	snapshots []SwitchFDBSnapshot,
	minHostsPerUnmanaged int,
	now int64,
) *UnmanagedSwitchResult {
	if minHostsPerUnmanaged <= 1 {
		minHostsPerUnmanaged = 2
	}
	res := &UnmanagedSwitchResult{
		HandledEndpoints: make(map[string]bool),
	}
	if resolver == nil || len(snapshots) == 0 {
		return res
	}

	// Build per-switch port MAC sets and self-MAC sets
	type swInfo struct {
		snap      SwitchFDBSnapshot
		canonID   string
		selfMACs  map[string]bool
		portMACs  map[int]map[string]bool
		uplinkIfs map[int]bool
	}
	infos := make([]*swInfo, 0, len(snapshots))
	knownSwitchCanonIDs := make(map[string]bool)

	for _, snap := range snapshots {
		if snap.Network == nil || snap.Network.ID == "" {
			continue
		}
		dev := resolver.LookupByEntityID("NET:" + snap.Network.ID)
		canonID := "NET:" + snap.Network.ID
		selfMACs := make(map[string]bool)
		if dev != nil {
			canonID = dev.ID
			for _, m := range dev.MACs {
				selfMACs[normalizeMAC(m)] = true
			}
			for _, c := range dev.ChassisIDs {
				if isValidPhysicalMAC(c) {
					selfMACs[normalizeMAC(c)] = true
				}
			}
		}
		if isValidPhysicalMAC(snap.Network.SystemID) {
			selfMACs[normalizeMAC(snap.Network.SystemID)] = true
		}
		knownSwitchCanonIDs[canonID] = true

		portMACs := make(map[int]map[string]bool)
		for _, e := range snap.FDBEntries {
			if e == nil || e.IfIndex <= 0 || !isValidPhysicalMAC(e.MAC) {
				continue
			}
			if portMACs[e.IfIndex] == nil {
				portMACs[e.IfIndex] = make(map[string]bool)
			}
			portMACs[e.IfIndex][normalizeMAC(e.MAC)] = true
		}

		uplinks := make(map[int]bool)
		for idx, ok := range snap.ConfirmedUplinkPorts {
			if ok {
				uplinks[idx] = true
			}
		}

		infos = append(infos, &swInfo{
			snap:      snap,
			canonID:   canonID,
			selfMACs:  selfMACs,
			portMACs:  portMACs,
			uplinkIfs: uplinks,
		})
	}

	// Step 1: FDB Set-Intersection Uplink Inference for LLDP/CDP-disabled inter-switch links
	for i := 0; i < len(infos); i++ {
		a := infos[i]
		for j := i + 1; j < len(infos); j++ {
			b := infos[j]
			if a.canonID == b.canonID || len(a.selfMACs) == 0 || len(b.selfMACs) == 0 {
				continue
			}
			// Find port p on A learning B's MAC, and port q on B learning A's MAC, with disjoint MAC sets
			for pIdx, macsAP := range a.portMACs {
				if !intersectsAny(macsAP, b.selfMACs) {
					continue
				}
				for qIdx, macsBQ := range b.portMACs {
					if !intersectsAny(macsBQ, a.selfMACs) {
						continue
					}
					if setsDisjoint(macsAP, macsBQ) {
						a.uplinkIfs[pIdx] = true
						b.uplinkIfs[qIdx] = true
						res.UplinkEvidences = append(res.UplinkEvidences, TopologyEvidence{
							Layer:      LayerL2Physical,
							Source:     SourceFDBCascade,
							SrcDevice:  "NET:" + a.snap.Network.ID,
							SrcPort:    strconv.Itoa(pIdx),
							DstDevice:  "NET:" + b.snap.Network.ID,
							DstPort:    strconv.Itoa(qIdx),
							Direction:  "bidir",
							BaseScore:  0.78,
							ObservedAt: now,
							TTLSeconds: 1800,
							Metadata:   map[string]string{"inferred": "fdb_set_intersection"},
						})
					}
				}
			}
		}
	}

	// Step 2: Synthesize Virtual Unmanaged Switches on non-uplink access ports with >= minHostsPerUnmanaged endpoints
	for _, info := range infos {
		nw := info.snap.Network
		var portIndices []int
		for pIdx := range info.portMACs {
			portIndices = append(portIndices, pIdx)
		}
		sort.Ints(portIndices)

		for _, pIdx := range portIndices {
			if info.uplinkIfs[pIdx] {
				continue
			}
			macSet := info.portMACs[pIdx]
			if len(macSet) < minHostsPerUnmanaged {
				continue
			}

			// Check if any learned MAC belongs to another known managed switch -> treat as uplink, not unmanaged hub
			hasOtherSwitch := false
			hostNodeIDs := make([]string, 0, len(macSet))
			seenNodes := make(map[string]bool)
			for mac := range macSet {
				dev := resolver.LookupByMAC(mac)
				if dev == nil {
					continue
				}
				if knownSwitchCanonIDs[dev.ID] && dev.ID != info.canonID {
					hasOtherSwitch = true
					break
				}
				if dev.NodeID != "" && !seenNodes[dev.NodeID] && dev.ID != info.canonID {
					seenNodes[dev.NodeID] = true
					hostNodeIDs = append(hostNodeIDs, dev.NodeID)
				}
			}
			if hasOtherSwitch || len(hostNodeIDs) < minHostsPerUnmanaged {
				continue
			}
			sort.Strings(hostNodeIDs)

			portLabel := info.snap.IfNames[pIdx]
			if portLabel == "" {
				if lp := resolvePortFlexible(strconv.Itoa(pIdx), nw); lp != nil && lp.Name != "" {
					portLabel = lp.Name
				} else {
					portLabel = fmt.Sprintf("#%d", pIdx)
				}
			}

			virtID := fmt.Sprintf("unmanaged-%s-p%d", nw.ID, pIdx)
			totalPorts := len(hostNodeIDs) + 1
			if totalPorts < 4 {
				totalPorts = 4
			}
			ports := make([]datastore.PortEnt, 0, totalPorts)
			ports = append(ports, datastore.PortEnt{
				ID:    "uplink",
				Name:  "Uplink",
				Index: "0",
				X:     0,
				Y:     0,
				State: "up",
			})
			for i := 1; i < totalPorts; i++ {
				state := "down"
				if i <= len(hostNodeIDs) {
					state = "up"
				}
				ports = append(ports, datastore.PortEnt{
					ID:    fmt.Sprintf("p%d", i),
					Name:  fmt.Sprintf("#%d", i),
					Index: strconv.Itoa(i),
					X:     i % 8,
					Y:     i / 8,
					State: state,
				})
			}

			virtNet := &datastore.NetworkEnt{
				ID:        virtID,
				Name:      fmt.Sprintf("Unmanaged SW (%s:%s)", nw.Name, portLabel),
				Descr:     fmt.Sprintf("Virtual unmanaged switch inferred from %d MACs on %s port %s", len(hostNodeIDs), nw.Name, portLabel),
				Unmanaged: true,
				HPorts:    8,
				X:         nw.X,
				Y:         nw.Y + nw.H + 100,
				Ports:     ports,
			}
			res.VirtualNetworks = append(res.VirtualNetworks, virtNet)

			// Uplink line: parent managed switch port -> virtual unmanaged switch uplink port
			srcPortID := strconv.Itoa(pIdx)
			if lp := resolvePortFlexible(srcPortID, nw); lp != nil {
				srcPortID = lp.ID
			}
			res.VirtualLines = append(res.VirtualLines, NeighborLineEnt{
				LineEnt: datastore.LineEnt{
					NodeID1:         "NET:" + nw.ID,
					PollingID1:      srcPortID,
					NodeID2:         "NET:" + virtID,
					PollingID2:      "uplink",
					Width:           2,
					State:           "normal",
					Info:            fmt.Sprintf("FDB Virtual SW (%d hosts)", len(hostNodeIDs)),
					Layer:           string(LayerL2Physical),
					ConfidenceScore: 0.72,
					Origin:          "auto",
				},
				Confidence: "speculative",
				Reason:     fmt.Sprintf("FDB Virtual SW (%d)", len(hostNodeIDs)),
				Evidences:  []EvidenceSummary{{Source: SourceFDBCascade, Score: 0.72, Detail: fmt.Sprintf("hosts=%d", len(hostNodeIDs)), ObservedAt: now}},
			})

			// Access lines: virtual unmanaged switch -> each endpoint node
			for idx, nodeID := range hostNodeIDs {
				res.HandledEndpoints[fmt.Sprintf("%s|%d|%s", nw.ID, pIdx, nodeID)] = true
				res.VirtualLines = append(res.VirtualLines, NeighborLineEnt{
					LineEnt: datastore.LineEnt{
						NodeID1:         "NET:" + virtID,
						PollingID1:      fmt.Sprintf("p%d", idx+1),
						NodeID2:         nodeID,
						Width:           2,
						State:           "normal",
						Info:            "FDB (via Unmanaged SW)",
						Layer:           string(LayerL2Physical),
						ConfidenceScore: 0.72,
						Origin:          "auto",
					},
					Confidence: "speculative",
					Reason:     "FDB (Unmanaged SW)",
					Evidences:  []EvidenceSummary{{Source: SourceFDBCascade, Score: 0.72, Detail: "virtual_hub=" + virtID, ObservedAt: now}},
				})
			}
		}
	}

	return res
}

func intersectsAny(a, b map[string]bool) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

func setsDisjoint(a, b map[string]bool) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	for k := range a {
		if b[k] {
			return false
		}
	}
	return true
}

// Helper for checking whether a port token corresponds to a numeric ifIndex.
func parsePortIfIndex(token string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(token))
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}
