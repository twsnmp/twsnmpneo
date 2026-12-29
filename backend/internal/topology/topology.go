package topology

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/mib"
)

// NeighborLineEnt represents a candidate topology line with confidence rating, fused score, and rationale.
type NeighborLineEnt struct {
	datastore.LineEnt
	Confidence string            `json:"Confidence"`          // "strict" | "speculative"
	Reason     string            `json:"Reason"`              // "LLDP (Bidir)" | "CDP (Bidir)" | "OSPF" | "FDB" | "ARP" | "Subnet" | ...
	Evidences  []EvidenceSummary `json:"Evidences,omitempty"` // Underlying multi-source evidence details
}

// FindNeighborNetworksAndLinesResp returns detected candidate lines and neighboring networks.
type FindNeighborNetworksAndLinesResp struct {
	Networks []*datastore.NetworkEnt `json:"Networks"`
	Lines    []NeighborLineEnt       `json:"Lines"`
}

// FDBTableEnt represents a Forwarding Database entry.
type FDBTableEnt struct {
	MAC      string `json:"MAC"`
	VLanID   int    `json:"VLanID"`
	Port     int    `json:"Port"`
	IfIndex  int    `json:"IfIndex"`
	PortName string `json:"PortName,omitempty"`
	Node     string `json:"Node"`
	Vendor   string `json:"Vendor"`
}

// FindTopologyForNetwork searches for candidate connections and adjacent networks for a switch
// using the integrated EntityResolver + EvidenceFusion pipeline (including peer verification when available).
func FindTopologyForNetwork(ctx context.Context, store datastore.DataStore, nw *datastore.NetworkEnt) (*FindNeighborNetworksAndLinesResp, error) {
	ret := &FindNeighborNetworksAndLinesResp{
		Networks: []*datastore.NetworkEnt{},
		Lines:    []NeighborLineEnt{},
	}

	if nw == nil {
		return ret, fmt.Errorf("network is nil")
	}

	allNodes, _ := store.ListNodes(ctx)
	allNets, _ := store.ListNetworks(ctx)
	allPollings, _ := store.ListPollings(ctx)
	existingLines, _ := store.ListLines(ctx)

	resolver := NewEntityResolver()
	resolver.SeedFromDatastore(allNodes, allNets)

	now := time.Now().UnixNano()
	var allEvidences []TopologyEvidence
	var allLAGs []LAGBundle
	collectedDevices := make(map[string]bool)
	var candidateUnregNets []*datastore.NetworkEnt

	netByID := make(map[string]*datastore.NetworkEnt, len(allNets))
	for _, n := range allNets {
		if n != nil {
			netByID[n.ID] = n
		}
	}
	netByID[nw.ID] = nw

	if !nw.Unmanaged && nw.IP != "" {
		inheritNetworkSNMPFromNode(ctx, store, nw, allNodes)
		if col, ok := collectOneManagedNetwork(nw, now); ok {
			resolver.AddIdentity(col.Identity)
			allEvidences = append(allEvidences, col.Evidences...)
			allLAGs = append(allLAGs, col.LAGBundles...)
			candidateUnregNets = append(candidateUnregNets, col.UnregisteredNets...)

			resolver.Resolve()
			if dev := resolver.LookupByEntityID("NET:" + nw.ID); dev != nil {
				collectedDevices[dev.ID] = true
			}

			// Opportunistically poll registered managed peer switches referenced by LLDP/CDP
			// so bidirectional LLDP/CDP verification works even on single-switch discovery.
			polledPeers := map[string]bool{nw.ID: true}
			for _, ev := range col.Evidences {
				if neighborProto(ev.Source) == "" {
					continue
				}
				peerDev := resolver.ResolveRef(ev.DstDevice)
				if peerDev == nil || peerDev.NetworkID == "" || polledPeers[peerDev.NetworkID] {
					continue
				}
				peerNet := netByID[peerDev.NetworkID]
				if peerNet == nil || peerNet.Unmanaged || peerNet.IP == "" {
					continue
				}
				polledPeers[peerNet.ID] = true
				inheritNetworkSNMPFromNode(ctx, store, peerNet, allNodes)
				if peerCol, ok := collectOneManagedNetwork(peerNet, now); ok {
					resolver.AddIdentity(peerCol.Identity)
					allEvidences = append(allEvidences, peerCol.Evidences...)
					allLAGs = append(allLAGs, peerCol.LAGBundles...)
					resolver.Resolve()
					if pDev := resolver.LookupByEntityID("NET:" + peerNet.ID); pDev != nil {
						collectedDevices[pDev.ID] = true
					}
				}
			}
		}
	}

	resolver.Resolve()

	// Filter fused links to those touching nw (or its canonical device)
	targetCanon := resolver.LookupByEntityID("NET:" + nw.ID)
	targetCanonID := ""
	if targetCanon != nil {
		targetCanonID = targetCanon.ID
	}

	if len(allEvidences) > 0 {
		fusion := FuseEvidences(resolver, allEvidences, FusionOptions{
			Now:              time.Unix(0, now),
			CollectedDevices: collectedDevices,
			LAGBundles:       allLAGs,
		})
		for _, rl := range fusion.Links {
			if targetCanonID != "" && rl.SrcCanonicalID != targetCanonID && rl.DstCanonicalID != targetCanonID {
				continue
			}
			line, ok := resolvedLinkToNeighborLine(rl, resolver, allNodes, netByID, allPollings)
			if !ok {
				continue
			}
			if !hasLineConnectionOnLayer(existingLines, line.NodeID1, line.NodeID2, line.Layer) &&
				!hasNeighborLine(ret.Lines, &line.LineEnt) {
				ret.Lines = append(ret.Lines, line)
			}
		}

		// Keep genuinely unregistered neighboring networks (not resolved to any existing node or network)
		seenUnreg := make(map[string]bool)
		for _, rn := range candidateUnregNets {
			if rn == nil || (rn.IP == "" && rn.SystemID == "" && rn.Name == "") {
				continue
			}
			if resolver.ResolveRef(firstNonEmpty(rn.SystemID, rn.IP, rn.Name)) != nil {
				continue
			}
			k := firstNonEmpty(rn.SystemID, rn.IP, rn.Name)
			if !seenUnreg[k] {
				seenUnreg[k] = true
				ret.Networks = append(ret.Networks, rn)
			}
		}
	}

	// Fallback to Subnet Heuristics if SNMP yielded no lines
	if len(ret.Lines) == 0 {
		networkIPs := make(map[string]bool, len(allNets))
		networkNodeIDs := make(map[string]bool, len(allNets))
		for _, n := range allNets {
			if n == nil {
				continue
			}
			if n.IP != "" {
				networkIPs[n.IP] = true
			}
			if n.NodeID != "" {
				networkNodeIDs[n.NodeID] = true
			}
		}
		subnetLines := inferSubnetLinesForSwitch(nw, allNodes, networkIPs, networkNodeIDs)
		for _, sl := range subnetLines {
			if !hasLineConnectionOnLayer(existingLines, sl.NodeID1, sl.NodeID2, sl.Layer) &&
				!hasNeighborLine(ret.Lines, &sl.LineEnt) {
				ret.Lines = append(ret.Lines, sl)
			}
		}
	}

	return ret, nil
}

// FindAllTopology searches for candidate connections across all networks and SNMP-enabled router nodes
// with full cross-device Entity Resolution and 2-pass bidirectional LLDP/CDP verification.
func FindAllTopology(ctx context.Context, store datastore.DataStore) (*FindNeighborNetworksAndLinesResp, error) {
	allNets, err := store.ListNetworks(ctx)
	if err != nil {
		return nil, err
	}
	allNodes, _ := store.ListNodes(ctx)
	allPollings, _ := store.ListPollings(ctx)
	existingLines, _ := store.ListLines(ctx)

	resp := &FindNeighborNetworksAndLinesResp{
		Networks: []*datastore.NetworkEnt{},
		Lines:    []NeighborLineEnt{},
	}

	resolver := NewEntityResolver()
	resolver.SeedFromDatastore(allNodes, allNets)

	now := time.Now().UnixNano()
	var allEvidences []TopologyEvidence
	var allLAGs []LAGBundle
	var fdbSnapshots []SwitchFDBSnapshot
	collectedEntityIDs := make(map[string]bool)
	var candidateUnregNets []*datastore.NetworkEnt

	netByID := make(map[string]*datastore.NetworkEnt, len(allNets))
	managedNetIPs := make(map[string]bool)
	for _, nw := range allNets {
		if nw == nil {
			continue
		}
		netByID[nw.ID] = nw
		if nw.IP != "" {
			managedNetIPs[nw.IP] = true
		}
		if nw.Unmanaged || nw.IP == "" {
			continue
		}
		inheritNetworkSNMPFromNode(ctx, store, nw, allNodes)
		if col, ok := collectOneManagedNetwork(nw, now); ok {
			resolver.AddIdentity(col.Identity)
			allEvidences = append(allEvidences, col.Evidences...)
			allLAGs = append(allLAGs, col.LAGBundles...)
			candidateUnregNets = append(candidateUnregNets, col.UnregisteredNets...)
			collectedEntityIDs["NET:"+nw.ID] = true

			confirmedUplinks := make(map[int]bool)
			for _, ev := range col.Evidences {
				if ev.Source == SourceLLDPUnidir || ev.Source == SourceCDPUnidir || ev.Source == SourceSTP {
					if idx, ok := parsePortIfIndex(ev.SrcPort); ok {
						confirmedUplinks[idx] = true
					}
				}
			}
			fdbSnapshots = append(fdbSnapshots, SwitchFDBSnapshot{
				Network:              nw,
				FDBEntries:           col.FDBEntries,
				ConfirmedUplinkPorts: confirmedUplinks,
				IfNames:              col.IfNames,
			})
		}
	}

	// Also collect L3 routing & identity from SNMP-enabled standalone router/L3 nodes not already covered by NetworkEnt
	for _, nd := range allNodes {
		if nd == nil || nd.IP == "" || managedNetIPs[nd.IP] {
			continue
		}
		if nd.SnmpMode == "" || nd.SnmpMode == "none" {
			continue
		}
		if col, ok := collectOneSNMPNode(nd, now); ok {
			resolver.AddIdentity(col.Identity)
			allEvidences = append(allEvidences, col.Evidences...)
			allLAGs = append(allLAGs, col.LAGBundles...)
			collectedEntityIDs[nd.ID] = true
		}
	}

	resolver.Resolve()
	collectedDevices := make(map[string]bool, len(collectedEntityIDs))
	for eid := range collectedEntityIDs {
		if dev := resolver.LookupByEntityID(eid); dev != nil {
			collectedDevices[dev.ID] = true
		}
	}

	// Apply FDB set-intersection uplink inference & virtual unmanaged switch synthesis
	var unmanagedRes *UnmanagedSwitchResult
	if len(fdbSnapshots) > 0 {
		unmanagedRes = AnalyzeFDBTopology(resolver, fdbSnapshots, 2, now)
		if len(unmanagedRes.UplinkEvidences) > 0 {
			allEvidences = append(allEvidences, unmanagedRes.UplinkEvidences...)
		}
	}

	// Track which networks yielded SNMP lines so unmanaged/SNMP-less switches still get subnet fallback
	netHasLines := make(map[string]bool)

	if len(allEvidences) > 0 {
		fusion := FuseEvidences(resolver, allEvidences, FusionOptions{
			Now:              time.Unix(0, now),
			CollectedDevices: collectedDevices,
			LAGBundles:       allLAGs,
		})
		for _, rl := range fusion.Links {
			line, ok := resolvedLinkToNeighborLine(rl, resolver, allNodes, netByID, allPollings)
			if !ok {
				continue
			}
			if strings.HasPrefix(line.NodeID1, "NET:") {
				netHasLines[strings.TrimPrefix(line.NodeID1, "NET:")] = true
			}
			if strings.HasPrefix(line.NodeID2, "NET:") {
				netHasLines[strings.TrimPrefix(line.NodeID2, "NET:")] = true
			}
			if !hasLineConnectionOnLayer(existingLines, line.NodeID1, line.NodeID2, line.Layer) &&
				!hasNeighborLine(resp.Lines, &line.LineEnt) {
				resp.Lines = append(resp.Lines, line)
			}
		}

		if unmanagedRes != nil {
			for _, vn := range unmanagedRes.VirtualNetworks {
				if _, exists := netByID[vn.ID]; !exists {
					resp.Networks = append(resp.Networks, vn)
				}
			}
			for _, vl := range unmanagedRes.VirtualLines {
				if !hasLineConnectionOnLayer(existingLines, vl.NodeID1, vl.NodeID2, vl.Layer) &&
					!hasNeighborLine(resp.Lines, &vl.LineEnt) {
					resp.Lines = append(resp.Lines, vl)
				}
			}
		}

		seenUnreg := make(map[string]bool)
		for _, rn := range candidateUnregNets {
			if rn == nil || (rn.IP == "" && rn.SystemID == "" && rn.Name == "") {
				continue
			}
			if resolver.ResolveRef(firstNonEmpty(rn.SystemID, rn.IP, rn.Name)) != nil {
				continue
			}
			k := firstNonEmpty(rn.SystemID, rn.IP, rn.Name)
			if !seenUnreg[k] {
				seenUnreg[k] = true
				resp.Networks = append(resp.Networks, rn)
			}
		}
	}

	// Subnet heuristic fallback for networks that produced no SNMP lines
	networkIPs := make(map[string]bool, len(allNets))
	networkNodeIDs := make(map[string]bool, len(allNets))
	for _, nw := range allNets {
		if nw == nil {
			continue
		}
		if nw.IP != "" {
			networkIPs[nw.IP] = true
		}
		if nw.NodeID != "" {
			networkNodeIDs[nw.NodeID] = true
		}
	}
	for _, nw := range allNets {
		if nw == nil || netHasLines[nw.ID] {
			continue
		}
		for _, sl := range inferSubnetLinesForSwitch(nw, allNodes, networkIPs, networkNodeIDs) {
			if !hasLineConnectionOnLayer(existingLines, sl.NodeID1, sl.NodeID2, sl.Layer) &&
				!hasNeighborLine(resp.Lines, &sl.LineEnt) {
				resp.Lines = append(resp.Lines, sl)
			}
		}
	}

	return resp, nil
}

// FindPassiveTopology computes multi-layer candidate links (Flow, OTel, Wireless) purely from
// passive data already stored in TWSNMP NEO (logReport/flow, twagentneo, twpcap, OTel DAG, twWifiScan)
// without issuing any active SNMP/SSH/gNMI network probes.
func FindPassiveTopology(ctx context.Context, store datastore.DataStore) ([]NeighborLineEnt, error) {
	if store == nil {
		return []NeighborLineEnt{}, nil
	}
	allNodes, _ := store.ListNodes(ctx)
	allNets, _ := store.ListNetworks(ctx)
	allPollings, _ := store.ListPollings(ctx)
	existingLines, _ := store.ListLines(ctx)

	now := time.Now()
	passive := CollectPassiveTopology(ctx, store, now.UnixNano())
	if len(passive.Evidences) == 0 {
		return []NeighborLineEnt{}, nil
	}

	resolver := NewEntityResolver()
	resolver.SeedFromDatastore(allNodes, allNets)
	for _, id := range passive.Identities {
		resolver.AddIdentity(id)
	}
	resolver.Resolve()

	netByID := make(map[string]*datastore.NetworkEnt, len(allNets))
	for _, nw := range allNets {
		if nw != nil {
			netByID[nw.ID] = nw
		}
	}

	fusion := FuseEvidences(resolver, passive.Evidences, FusionOptions{Now: now})
	out := make([]NeighborLineEnt, 0, len(fusion.Links))
	for _, rl := range fusion.Links {
		line, ok := resolvedLinkToNeighborLine(rl, resolver, allNodes, netByID, allPollings)
		if !ok {
			continue
		}
		if !hasLineConnectionOnLayer(existingLines, line.NodeID1, line.NodeID2, line.Layer) &&
			!hasNeighborLine(out, &line.LineEnt) {
			out = append(out, line)
		}
	}
	return out, nil
}

// FindNodeConnection searches candidate switch connections for a specific regular node.
func FindNodeConnection(ctx context.Context, store datastore.DataStore, nodeID string) ([]NeighborLineEnt, error) {
	cleanID := strings.TrimPrefix(nodeID, "NODE:")
	node, err := store.GetNode(ctx, cleanID)
	if err != nil || node == nil {
		return nil, fmt.Errorf("node not found: %s", cleanID)
	}

	existingLines, _ := store.ListLines(ctx)
	allNets, _ := store.ListNetworks(ctx)
	var candidates []NeighborLineEnt

	// 1. Scan switches with SNMP
	for _, nw := range allNets {
		if nw.Unmanaged || nw.IP == "" {
			continue
		}
		top, err := FindTopologyForNetwork(ctx, store, nw)
		if err == nil && top != nil {
			for _, l := range top.Lines {
				if l.NodeID2 == node.ID || l.NodeID1 == node.ID {
					if !hasNeighborLine(candidates, &l.LineEnt) && !hasLineConnectionOnLayer(existingLines, l.NodeID1, l.NodeID2, l.Layer) {
						candidates = append(candidates, l)
					}
				}
			}
		}
	}

	// 2. If no SNMP connections found, use subnet heuristic matching
	if len(candidates) == 0 {
		subLines := inferSubnetLinesForNode(node, allNets)
		for _, l := range subLines {
			if !hasNeighborLine(candidates, &l.LineEnt) && !hasLineConnectionOnLayer(existingLines, l.NodeID1, l.NodeID2, l.Layer) {
				candidates = append(candidates, l)
			}
		}
	}

	return candidates, nil
}

// ConnectCandidateLines saves a batch of candidate lines into the datastore while preserving ManualLocked lines.
func ConnectCandidateLines(ctx context.Context, store datastore.DataStore, lines []datastore.LineEnt) (int, error) {
	existingLines, _ := store.ListLines(ctx)
	count := 0
	for _, l := range lines {
		lCopy := l
		if lCopy.Width <= 0 {
			lCopy.Width = 2
		}
		if lCopy.State == "" {
			lCopy.State = "normal"
		}
		if lCopy.Layer == "" {
			lCopy.Layer = string(LayerL2Physical)
		}
		if hasManualLockedLine(existingLines, lCopy.NodeID1, lCopy.NodeID2, lCopy.Layer) {
			continue
		}
		if err := store.SaveLine(ctx, &lCopy); err == nil {
			existingLines = append(existingLines, &lCopy)
			count++
		}
	}
	return count, nil
}

// AutoConnectLines automatically detects and creates lines across all network nodes using
// cross-device Entity Resolution and bidirectional LLDP/CDP verification.
func AutoConnectLines(ctx context.Context, store datastore.DataStore, mode int) (int, int, error) {
	if mode <= datastore.AutoLineNone {
		return 0, 0, nil
	}

	existingLines, err := store.ListLines(ctx)
	if err != nil {
		return 0, 0, err
	}

	resp, err := FindAllTopology(ctx, store)
	if err != nil {
		slog.Warn("AutoConnectLines FindAllTopology error", "err", err)
		return 0, 0, err
	}

	strictCount := 0
	speculativeCount := 0
	var allSpeculativeLines []NeighborLineEnt

	for _, l := range resp.Lines {
		lineCopy := l.LineEnt
		if lineCopy.Origin == "" {
			lineCopy.Origin = "auto"
		}
		if lineCopy.Layer == "" {
			lineCopy.Layer = string(LayerL2Physical)
		}
		if l.Confidence == "strict" {
			lineCopy.Status = "confirmed"
			if !hasLineConnectionOnLayer(existingLines, lineCopy.NodeID1, lineCopy.NodeID2, lineCopy.Layer) &&
				!hasManualLockedLine(existingLines, lineCopy.NodeID1, lineCopy.NodeID2, lineCopy.Layer) {
				if err := store.SaveLine(ctx, &lineCopy); err == nil {
					existingLines = append(existingLines, &lineCopy)
					strictCount++
				}
			}
		} else if mode == datastore.AutoLineSpeculative {
			allSpeculativeLines = append(allSpeculativeLines, l)
		}
	}

	if mode == datastore.AutoLineSpeculative {
		for _, l := range allSpeculativeLines {
			lineCopy := l.LineEnt
			if lineCopy.Origin == "" {
				lineCopy.Origin = "auto"
			}
			if lineCopy.Layer == "" {
				lineCopy.Layer = string(LayerL2Physical)
			}
			lineCopy.Status = "pending"
			if !hasLineConnectionOnLayer(existingLines, lineCopy.NodeID1, lineCopy.NodeID2, lineCopy.Layer) &&
				!hasManualLockedLine(existingLines, lineCopy.NodeID1, lineCopy.NodeID2, lineCopy.Layer) {
				if err := store.SaveLine(ctx, &lineCopy); err == nil {
					existingLines = append(existingLines, &lineCopy)
					speculativeCount++
				}
			}
		}
	}

	if strictCount > 0 || speculativeCount > 0 {
		_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:  time.Now().UnixNano(),
			Type:  "system",
			Level: "info",
			Event: fmt.Sprintf("Auto connected lines: %d strict, %d speculative", strictCount, speculativeCount),
		})
	}

	return strictCount, speculativeCount, nil
}

// ApproveLine promotes a pending auto-discovered line to confirmed status and locks it.
func ApproveLine(ctx context.Context, store datastore.DataStore, lineID string) (*datastore.LineEnt, error) {
	l, err := store.GetLine(ctx, lineID)
	if err != nil || l == nil {
		return nil, fmt.Errorf("line not found: %s", lineID)
	}
	l.Status = "confirmed"
	l.Origin = "manual"
	l.ManualLocked = true
	if l.ConfidenceScore < 1.0 {
		l.ConfidenceScore = 1.0
	}
	if err := store.SaveLine(ctx, l); err != nil {
		return nil, err
	}
	_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
		Time:  time.Now().UnixNano(),
		Type:  "user",
		Level: "info",
		Event: fmt.Sprintf("Approved inferred line %s (%s - %s)", l.ID, l.NodeID1, l.NodeID2),
	})
	return l, nil
}

// RejectLine marks an auto-discovered line as rejected so it is hidden and never re-suggested.
func RejectLine(ctx context.Context, store datastore.DataStore, lineID string) error {
	l, err := store.GetLine(ctx, lineID)
	if err != nil || l == nil {
		return fmt.Errorf("line not found: %s", lineID)
	}
	if l.Origin != "auto" && l.Status != "pending" {
		return store.DeleteLine(ctx, lineID)
	}
	l.Status = "rejected"
	if err := store.SaveLine(ctx, l); err != nil {
		return err
	}
	_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
		Time:  time.Now().UnixNano(),
		Type:  "user",
		Level: "info",
		Event: fmt.Sprintf("Rejected inferred line %s (%s - %s)", l.ID, l.NodeID1, l.NodeID2),
	})
	return nil
}

// GetFDBTable retrieves the live FDB (MAC-to-port) table for a managed network switch,
// supporting Q-BRIDGE-MIB, Cisco VLAN Community/Context Indexing, and standard BRIDGE-MIB.
func GetFDBTable(ctx context.Context, store datastore.DataStore, nw *datastore.NetworkEnt) ([]*FDBTableEnt, error) {
	if nw == nil {
		return []*FDBTableEnt{}, fmt.Errorf("network is nil")
	}
	if nw.Unmanaged || nw.IP == "" {
		return []*FDBTableEnt{}, fmt.Errorf("SNMP is not configured for this network")
	}
	agent := GetSNMPAgentForNetwork(nw, 3, 1)
	if agent == nil {
		return []*FDBTableEnt{}, fmt.Errorf("invalid SNMP configuration for this network")
	}
	if err := agent.Connect(); err != nil {
		return []*FDBTableEnt{}, fmt.Errorf("failed to connect to SNMP agent: %w", err)
	}
	defer func() {
		if agent.Conn != nil {
			_ = agent.Conn.Close()
		}
	}()

	portToIFIndexMap := make(map[int]int)
	if basePortOID := mib.NameToOID("dot1dBasePortIfIndex"); basePortOID != "" {
		_ = agent.Walk(basePortOID, func(variable gosnmp.SnmpPDU) error {
			a := strings.SplitN(mib.OIDToName(variable.Name), ".", 2)
			if len(a) != 2 {
				return nil
			}
			if idx, err := strconv.Atoi(a[1]); err == nil {
				portToIFIndexMap[idx] = int(gosnmp.ToBigInt(variable.Value).Int64())
			}
			return nil
		})
	}

	adapter := &goSNMPAdapter{agent: agent, nw: nw}
	fdbList := CollectEnhancedFDBWithVLANs(adapter, portToIFIndexMap)
	if fdbList == nil {
		fdbList = []*FDBTableEnt{}
	}

	macToNode := make(map[string]string)
	if store != nil {
		if nodes, err := store.ListNodes(ctx); err == nil {
			for _, nd := range nodes {
				if nd.MAC != "" {
					macToNode[normalizeMAC(nd.MAC)] = nd.Name
				}
			}
		}
	}

	ifIndexToPortName := make(map[int]string)
	for _, p := range nw.Ports {
		if idx, err := strconv.Atoi(p.Index); err == nil && p.Name != "" {
			ifIndexToPortName[idx] = p.Name
		}
	}

	for _, e := range fdbList {
		norm := normalizeMAC(e.MAC)
		if name, ok := macToNode[norm]; ok {
			e.Node = name
		}
		e.Vendor = datastore.FindVendor(e.MAC)
		if pn, ok := ifIndexToPortName[e.IfIndex]; ok {
			e.PortName = pn
		}
	}

	return fdbList, nil
}

// =============================================================================
// Internal Collection & Mapping Helpers
// =============================================================================

func inheritNetworkSNMPFromNode(ctx context.Context, store datastore.DataStore, nw *datastore.NetworkEnt, allNodes []*datastore.NodeEnt) {
	if nw == nil || strings.EqualFold(nw.SnmpMode, "none") || (nw.Community != "" || strings.HasPrefix(nw.SnmpMode, "v3")) {
		return
	}
	for _, nd := range allNodes {
		if nd != nil && nd.IP == nw.IP && (nd.Community != "" || strings.HasPrefix(nd.SnmpMode, "v3")) {
			nw.Community = nd.Community
			nw.SnmpMode = nd.SnmpMode
			nw.SnmpUser = nd.EffectiveSnmpUser()
			nw.SnmpPassword = nd.EffectiveSnmpPassword()
			nw.User = nd.User
			nw.Password = nd.Password
			if nw.NodeID == "" {
				nw.NodeID = nd.ID
			}
			if nw.SnmpPort == 0 && nd.SnmpPort != 0 {
				nw.SnmpPort = nd.SnmpPort
			}
			_ = store.SaveNetwork(ctx, nw)
			break
		}
	}
}

func collectOneManagedNetwork(nw *datastore.NetworkEnt, now int64) (*SwitchSNMPCollection, bool) {
	agent := GetSNMPAgentForNetwork(nw, 4, 1)
	if agent == nil {
		return nil, false
	}
	if err := agent.Connect(); err != nil {
		nw.Error = fmt.Sprintf("SNMP connect err=%s", err)
		return nil, false
	}
	defer func() {
		if agent.Conn != nil {
			_ = agent.Conn.Close()
		}
	}()
	adapter := &goSNMPAdapter{agent: agent, nw: nw}
	return CollectSwitchEvidenceSNMP(adapter, nw, now), true
}

func collectOneSNMPNode(nd *datastore.NodeEnt, now int64) (*SwitchSNMPCollection, bool) {
	tmpNet := &datastore.NetworkEnt{
		ID:        nd.ID,
		Name:      nd.Name,
		IP:        nd.IP,
		NodeID:    nd.ID,
		SnmpMode:     nd.SnmpMode,
		Community:    nd.Community,
		SnmpUser:     nd.EffectiveSnmpUser(),
		SnmpPassword: nd.EffectiveSnmpPassword(),
		User:         nd.User,
		Password:     nd.Password,
		SnmpPort:     nd.SnmpPort,
	}
	agent := GetSNMPAgentForNetwork(tmpNet, 2, 0)
	if agent == nil {
		return nil, false
	}
	if err := agent.Connect(); err != nil {
		return nil, false
	}
	defer func() {
		if agent.Conn != nil {
			_ = agent.Conn.Close()
		}
	}()
	adapter := &goSNMPAdapter{agent: agent, nw: tmpNet}
	identity, ifNames, ifTypes := CollectDeviceIdentitySNMP(adapter, nd.ID, nd.ID, "", nd.IP, nd.Name)
	localIPs := make(map[string]bool, len(identity.IPs))
	for _, ip := range identity.IPs {
		if norm := normalizeRoutableIP(ip); norm != "" {
			localIPs[norm] = true
		}
	}
	col := &SwitchSNMPCollection{
		Identity:   identity,
		LAGBundles: CollectLAGBundlesSNMP(adapter, nd.ID, ifNames, ifTypes),
		IfNames:    ifNames,
	}
	col.Evidences = append(col.Evidences, CollectL3RoutingSNMP(adapter, nd.ID, localIPs, now)...)
	col.collectLLDPEvidence(adapter, tmpNet, nd.ID, now)
	col.collectCDPEvidence(adapter, nd.ID, now)
	return col, true
}

func resolvedLinkToNeighborLine(
	rl ResolvedLink,
	resolver *EntityResolver,
	allNodes []*datastore.NodeEnt,
	netByID map[string]*datastore.NetworkEnt,
	allPollings []*datastore.PollingEnt,
) (NeighborLineEnt, bool) {
	devA := resolver.LookupByCanonicalID(rl.SrcCanonicalID)
	devB := resolver.LookupByCanonicalID(rl.DstCanonicalID)
	// Require both endpoints to map to registered NodeEnt or NetworkEnt on the map
	if devA == nil || devB == nil {
		return NeighborLineEnt{}, false
	}
	if (devA.NodeID == "" && devA.NetworkID == "") || (devB.NodeID == "" && devB.NetworkID == "") {
		return NeighborLineEnt{}, false
	}

	nodeByID := make(map[string]*datastore.NodeEnt, len(allNodes))
	for _, nd := range allNodes {
		if nd != nil {
			nodeByID[nd.ID] = nd
		}
	}

	mapID1 := rl.SrcMapID
	mapID2 := rl.DstMapID
	if mapID1 == "" || mapID2 == "" || mapID1 == mapID2 {
		return NeighborLineEnt{}, false
	}

	resolveEndpointPolling := func(mapID, portToken string) string {
		if strings.HasPrefix(mapID, "NET:") {
			netID := strings.TrimPrefix(mapID, "NET:")
			nw := netByID[netID]
			if nw == nil {
				return ""
			}
			if lp := resolvePortFlexible(portToken, nw); lp != nil {
				return lp.ID
			}
			return ""
		}
		if nd := nodeByID[mapID]; nd != nil {
			return findBestPollingIDForNode(allPollings, nd, portToken)
		}
		return ""
	}

	pid1 := resolveEndpointPolling(mapID1, rl.SrcPort)
	pid2 := resolveEndpointPolling(mapID2, rl.DstPort)

	// Prefer NET: endpoint first for consistent UI presentation (matching legacy behavior)
	if !strings.HasPrefix(mapID1, "NET:") && strings.HasPrefix(mapID2, "NET:") {
		mapID1, mapID2 = mapID2, mapID1
		pid1, pid2 = pid2, pid1
	}

	portLabel := ""
	if len(rl.LAGMembers) > 0 {
		portLabel = fmt.Sprintf("LAG(%s)", strings.Join(rl.LAGMembers, ","))
	}

	return NeighborLineEnt{
		LineEnt: datastore.LineEnt{
			NodeID1:         mapID1,
			PollingID1:      pid1,
			NodeID2:         mapID2,
			PollingID2:      pid2,
			Width:           2,
			State:           "normal",
			Info:            rl.Reason,
			Port:            portLabel,
			Layer:           string(rl.Layer),
			ConfidenceScore: rl.ConfidenceScore,
			Origin:          "auto",
			LAGMembers:      rl.LAGMembers,
			VLANs:           rl.VLANs,
		},
		Confidence: rl.Confidence,
		Reason:     rl.Reason,
		Evidences:  rl.Evidences,
	}, true
}

// =============================================================================
// Helper Functions
// =============================================================================

func normalizeMAC(s string) string {
	clean := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(s, "-", ""), ":", ""), ".", ""))
	if len(clean) != 12 {
		return strings.ToUpper(strings.TrimSpace(s))
	}
	return fmt.Sprintf("%s:%s:%s:%s:%s:%s", clean[0:2], clean[2:4], clean[4:6], clean[6:8], clean[8:10], clean[10:12])
}

func indexToMacAddress(a []string) (string, error) {
	var ret []string
	for _, s := range a {
		if i, err := strconv.Atoi(s); err == nil {
			ret = append(ret, fmt.Sprintf("%02X", i))
		} else {
			return "", err
		}
	}
	return strings.Join(ret, ":"), nil
}

func findNetwork(networks []*datastore.NetworkEnt, systemID, ip string) *datastore.NetworkEnt {
	normSys := normalizeMAC(systemID)
	for _, nw := range networks {
		if normSys != "" && normalizeMAC(nw.SystemID) == normSys {
			return nw
		}
		if ip != "" && nw.IP == ip {
			return nw
		}
	}
	return nil
}

func findNodeFromIP(nodes []*datastore.NodeEnt, ip string) *datastore.NodeEnt {
	if ip == "" {
		return nil
	}
	for _, nd := range nodes {
		if nd.IP == ip {
			return nd
		}
	}
	return nil
}

func findNodeFromMAC(nodes []*datastore.NodeEnt, mac string) *datastore.NodeEnt {
	norm := normalizeMAC(mac)
	if norm == "" {
		return nil
	}
	for _, nd := range nodes {
		if nd.MAC != "" && normalizeMAC(nd.MAC) == norm {
			return nd
		}
	}
	return nil
}

func resolvePort(indexOrID string, portByIndex, portByID map[string]*datastore.PortEnt, nw *datastore.NetworkEnt) *datastore.PortEnt {
	if p, ok := portByIndex[indexOrID]; ok {
		return p
	}
	if p, ok := portByID[indexOrID]; ok {
		return p
	}
	return resolvePortFlexible(indexOrID, nw)
}

func resolvePortFlexible(token string, nw *datastore.NetworkEnt) *datastore.PortEnt {
	if nw == nil || strings.TrimSpace(token) == "" {
		return nil
	}
	norm := normalizePortToken(token)
	for i := range nw.Ports {
		p := &nw.Ports[i]
		if p.Index == token || p.ID == token || p.Name == token {
			return p
		}
		if normalizePortToken(p.Name) == norm || normalizePortToken(p.ID) == norm || normalizePortToken(p.Index) == norm {
			return p
		}
	}
	return nil
}

func findBestPollingIDForNode(pollings []*datastore.PollingEnt, node *datastore.NodeEnt, ifIndex string) string {
	pid := ""
	pcmp := fmt.Sprintf("ifOperStatus.%s", ifIndex)
	for _, p := range pollings {
		if p.NodeID == node.ID {
			if p.Type == "snmp" && p.Params == pcmp {
				return p.ID
			}
			if pid == "" {
				pid = p.ID
			} else if p.Type == "ping" {
				pid = p.ID
			}
		}
	}
	return pid
}

func normalizeLayerStr(layer string) string {
	if strings.TrimSpace(layer) == "" {
		return string(LayerL2Physical)
	}
	return strings.ToLower(strings.TrimSpace(layer))
}

func hasLineConnection(lines []*datastore.LineEnt, n1, n2 string) bool {
	return hasLineConnectionOnLayer(lines, n1, n2, string(LayerL2Physical))
}

func hasLineConnectionOnLayer(lines []*datastore.LineEnt, n1, n2, layer string) bool {
	targetLayer := normalizeLayerStr(layer)
	for _, l := range lines {
		if normalizeLayerStr(l.Layer) != targetLayer {
			continue
		}
		if (l.NodeID1 == n1 && l.NodeID2 == n2) || (l.NodeID1 == n2 && l.NodeID2 == n1) {
			return true
		}
	}
	return false
}

func hasManualLockedLine(lines []*datastore.LineEnt, n1, n2, layer string) bool {
	targetLayer := normalizeLayerStr(layer)
	for _, l := range lines {
		if !l.ManualLocked || normalizeLayerStr(l.Layer) != targetLayer {
			continue
		}
		if (l.NodeID1 == n1 && l.NodeID2 == n2) || (l.NodeID1 == n2 && l.NodeID2 == n1) {
			return true
		}
	}
	return false
}

func hasNeighborLine(lines []NeighborLineEnt, l1 *datastore.LineEnt) bool {
	targetLayer := normalizeLayerStr(l1.Layer)
	for _, l := range lines {
		if normalizeLayerStr(l.Layer) != targetLayer {
			continue
		}
		if (l.NodeID1 == l1.NodeID1 && l.PollingID1 == l1.PollingID1 &&
			l.NodeID2 == l1.NodeID2 && l.PollingID2 == l1.PollingID2) ||
			(l.NodeID1 == l1.NodeID2 && l.PollingID1 == l1.PollingID2 &&
				l.NodeID2 == l1.NodeID1 && l.PollingID2 == l1.PollingID1) {
			return true
		}
	}
	return false
}

func inferSubnetLinesForSwitch(nw *datastore.NetworkEnt, nodes []*datastore.NodeEnt, networkIPs map[string]bool, networkNodeIDs map[string]bool) []NeighborLineEnt {
	var results []NeighborLineEnt
	switchIP := net.ParseIP(nw.IP).To4()
	if switchIP == nil {
		return results
	}

	for i, nd := range nodes {
		if nd == nil {
			continue
		}
		if (nw.NodeID != "" && nd.ID == nw.NodeID) || networkNodeIDs[nd.ID] {
			continue
		}
		if nw.IP == nd.IP || networkIPs[nd.IP] {
			continue
		}
		nodeIP := net.ParseIP(nd.IP).To4()
		if nodeIP == nil {
			continue
		}

		if switchIP[0] == nodeIP[0] && switchIP[1] == nodeIP[1] && switchIP[2] == nodeIP[2] {
			portID := ""
			if len(nw.Ports) > 0 {
				portIdx := i % len(nw.Ports)
				portID = nw.Ports[portIdx].ID
			}

			reason := "Subnet"
			score := DefaultBaseScore(SourceSubnet)
			results = append(results, NeighborLineEnt{
				LineEnt: datastore.LineEnt{
					NodeID1:         fmt.Sprintf("NET:%s", nw.ID),
					PollingID1:      portID,
					NodeID2:         nd.ID,
					PollingID2:      "",
					Width:           2,
					State:           "normal",
					Info:            reason,
					Layer:           string(LayerL2Physical),
					ConfidenceScore: score,
					Origin:          "auto",
				},
				Confidence: "speculative",
				Reason:     reason,
				Evidences:  []EvidenceSummary{{Source: SourceSubnet, Score: score}},
			})
		}
	}
	return results
}

func inferSubnetLinesForNode(node *datastore.NodeEnt, networks []*datastore.NetworkEnt) []NeighborLineEnt {
	var results []NeighborLineEnt
	nodeIP := net.ParseIP(node.IP).To4()
	if nodeIP == nil || len(networks) == 0 {
		return results
	}

	// Exclude nodes that represent an existing NetworkEnt switch from redundant Subnet heuristic wiring
	for _, nw := range networks {
		if nw != nil && ((nw.NodeID != "" && nw.NodeID == node.ID) || nw.IP == node.IP) {
			return results
		}
	}

	var bestNet *datastore.NetworkEnt
	for _, nw := range networks {
		if nw == nil {
			continue
		}
		swIP := net.ParseIP(nw.IP).To4()
		if swIP != nil && swIP[0] == nodeIP[0] && swIP[1] == nodeIP[1] && swIP[2] == nodeIP[2] {
			bestNet = nw
			break
		}
	}

	if bestNet == nil && len(networks) > 0 {
		bestNet = networks[0]
	}

	if bestNet != nil {
		portID := ""
		if len(bestNet.Ports) > 0 {
			portID = bestNet.Ports[0].ID
		}
		reason := "Subnet"
		score := DefaultBaseScore(SourceSubnet)
		results = append(results, NeighborLineEnt{
			LineEnt: datastore.LineEnt{
				NodeID1:         fmt.Sprintf("NET:%s", bestNet.ID),
				PollingID1:      portID,
				NodeID2:         node.ID,
				PollingID2:      "",
				Width:           2,
				State:           "normal",
				Info:            reason,
				Layer:           string(LayerL2Physical),
				ConfidenceScore: score,
				Origin:          "auto",
			},
			Confidence: "speculative",
			Reason:     reason,
			Evidences:  []EvidenceSummary{{Source: SourceSubnet, Score: score}},
		})
	}
	return results
}
