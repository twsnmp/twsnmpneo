package topology

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

// mockSNMPWalker implements VLANIndexedWalker for deterministic offline testing.
type mockSNMPWalker struct {
	pdus     map[string]gosnmp.SnmpPDU         // exact OID -> PDU
	vlanPDUs map[int]map[string]gosnmp.SnmpPDU // vlanID -> exact OID -> PDU
}

func (m *mockSNMPWalker) Walk(rootOID string, walkFn gosnmp.WalkFunc) error {
	return walkMap(m.pdus, rootOID, walkFn)
}

func (m *mockSNMPWalker) Get(oids []string) (*gosnmp.SnmpPacket, error) {
	pkt := &gosnmp.SnmpPacket{}
	for _, oid := range oids {
		n := normalizeOID(oid)
		if pdu, ok := m.pdus[n]; ok {
			pkt.Variables = append(pkt.Variables, pdu)
		}
	}
	return pkt, nil
}

func (m *mockSNMPWalker) WalkVLAN(vlanID int, rootOID string, walkFn gosnmp.WalkFunc) error {
	if m.vlanPDUs == nil {
		return nil
	}
	return walkMap(m.vlanPDUs[vlanID], rootOID, walkFn)
}

func walkMap(table map[string]gosnmp.SnmpPDU, rootOID string, walkFn gosnmp.WalkFunc) error {
	if table == nil {
		return nil
	}
	prefix := normalizeOID(rootOID)
	for oid, pdu := range table {
		n := normalizeOID(oid)
		if n == prefix || strings.HasPrefix(n, prefix+".") {
			if err := walkFn(pdu); err != nil {
				return err
			}
		}
	}
	return nil
}

func TestEntityResolver_MultihomedAndVRRPExclusion(t *testing.T) {
	resolver := NewEntityResolver()

	// Seed a multihomed L3 switch represented as both a NodeEnt and a NetworkEnt, plus two VRRP routers
	nodes := []*datastore.NodeEnt{
		{ID: "node-core1", Name: "core-sw-01.corp.local", IP: "10.0.0.1", MAC: "AA:BB:CC:00:01:01"},
		{ID: "node-core1-dup", Name: "10.0.10.1", IP: "10.0.10.1", MAC: "AA:BB:CC:00:01:02"},
		// Two distinct routers sharing VRRP virtual MAC & generic serial "N/A"
		{ID: "rtr-a", Name: "edge-rtr-a", IP: "10.1.0.2", MAC: "00:00:5E:00:01:0A"},
		{ID: "rtr-b", Name: "edge-rtr-b", IP: "10.1.0.3", MAC: "00:00:5E:00:01:0A"},
	}
	nets := []*datastore.NetworkEnt{
		{ID: "net-core1", Name: "core-sw-01", IP: "10.0.0.1", SystemID: "AA:BB:CC:00:01:01"},
	}
	resolver.SeedFromDatastore(nodes, nets)

	// SNMP identity observation for core-sw-01 reveals all its IPs, MACs, and ENTITY-MIB serial
	resolver.AddIdentity(DeviceIdentity{
		HintEntityID:  "NET:net-core1",
		NetworkID:     "net-core1",
		SerialNumbers: []string{"FOC2314X0AB", "N/A"},
		ChassisIDs:    []string{"AA:BB:CC:00:01:01"},
		SysName:       "core-sw-01",
		IPs:           []string{"10.0.0.1", "10.0.10.1", "2001:db8::1", "169.254.10.1", "fe80::1"},
		MACs:          []string{"AA:BB:CC:00:01:01", "AA:BB:CC:00:01:02", "00:00:5E:00:01:0A"},
		IsSTPRoot:     true,
	})
	// Add generic serial and HSRP virtual MAC to rtr-a and rtr-b: must NOT merge them!
	resolver.AddIdentity(DeviceIdentity{
		HintEntityID:  "rtr-a",
		NodeID:        "rtr-a",
		SerialNumbers: []string{"00000000", "N/A"},
		IPs:           []string{"10.1.0.2", "169.254.1.1"},
		MACs:          []string{"00:00:0C:07:AC:01", "11:22:33:44:55:01"},
	})
	resolver.AddIdentity(DeviceIdentity{
		HintEntityID:  "rtr-b",
		NodeID:        "rtr-b",
		SerialNumbers: []string{"00000000", "UNKNOWN"},
		IPs:           []string{"10.1.0.3", "169.254.1.1"},
		MACs:          []string{"00:00:0C:07:AC:01", "11:22:33:44:55:02"},
	})

	devices := resolver.Resolve()
	if len(devices) != 3 {
		t.Fatalf("expected 3 canonical devices (core1 merged, rtr-a, rtr-b), got %d", len(devices))
	}

	if !resolver.SameDevice("NET:net-core1", "node-core1") {
		t.Errorf("expected NET:net-core1 and node-core1 to resolve to the same device")
	}
	if !resolver.SameDevice("NET:net-core1", "node-core1-dup") {
		t.Errorf("expected multihomed node-core1-dup (10.0.10.1) to merge with core-sw-01")
	}
	if resolver.SameDevice("rtr-a", "rtr-b") {
		t.Errorf("VRRP/HSRP virtual MACs and generic serials must NOT merge distinct routers rtr-a and rtr-b")
	}

	core := resolver.LookupBySerial("foc2314x0ab")
	if core == nil || core.NetworkID != "net-core1" || !core.IsSTPRoot {
		t.Fatalf("unexpected core canonical device: %+v", core)
	}
	if resolver.LookupByIP("2001:db8::1") != core {
		t.Errorf("expected IPv6 lookup to resolve core-sw-01")
	}
}

func TestFuseEvidences_BidirectionalLLDP_LAG_AndSuppression(t *testing.T) {
	resolver := NewEntityResolver()
	resolver.SeedFromDatastore(
		[]*datastore.NodeEnt{
			{ID: "srv1", Name: "app-srv-01", IP: "10.0.1.10", MAC: "10:20:30:40:50:01"},
			{ID: "srv2", Name: "edge-host-02", IP: "10.0.1.11", MAC: "10:20:30:40:50:02"},
		},
		[]*datastore.NetworkEnt{
			{ID: "swA", Name: "Core-A", IP: "10.0.0.1", SystemID: "AA:00:00:00:00:01"},
			{ID: "swB", Name: "Edge-B", IP: "10.0.0.2", SystemID: "AA:00:00:00:00:02"},
			{ID: "swC", Name: "Edge-C", IP: "10.0.0.3", SystemID: "AA:00:00:00:00:03"},
		},
	)
	resolver.Resolve()

	now := time.Now()
	nowNs := now.UnixNano()
	collected := map[string]bool{
		resolver.LookupByEntityID("NET:swA").ID: true,
		resolver.LookupByEntityID("NET:swB").ID: true,
		resolver.LookupByEntityID("NET:swC").ID: true,
	}

	// LAG bundle on swA (Po100 = members 23, 24) and swB (Po100 = members 47, 48)
	lags := []LAGBundle{
		{
			DeviceID: "NET:swA", AggIfIndex: 100, AggPortID: "100", AggPortName: "Po1",
			MemberPorts: []LAGMemberPort{{IfIndex: 23, PortID: "23", PortName: "Gi1/0/23"}, {IfIndex: 24, PortID: "24", PortName: "Gi1/0/24"}},
		},
		{
			DeviceID: "NET:swB", AggIfIndex: 100, AggPortID: "100", AggPortName: "Po1",
			MemberPorts: []LAGMemberPort{{IfIndex: 47, PortID: "47", PortName: "Gi1/0/47"}, {IfIndex: 48, PortID: "48", PortName: "Gi1/0/48"}},
		},
	}

	evidences := []TopologyEvidence{
		// 1. Bidirectional LLDP across 2 LAG member ports between swA and swB
		{Layer: LayerL2Physical, Source: SourceLLDPUnidir, SrcDevice: "NET:swA", SrcPort: "23", DstDevice: "NET:swB", DstPort: "47", ObservedAt: nowNs},
		{Layer: LayerL2Physical, Source: SourceLLDPUnidir, SrcDevice: "NET:swB", SrcPort: "47", DstDevice: "NET:swA", DstPort: "23", ObservedAt: nowNs},
		{Layer: LayerL2Physical, Source: SourceLLDPUnidir, SrcDevice: "NET:swA", SrcPort: "24", DstDevice: "NET:swB", DstPort: "48", ObservedAt: nowNs},
		{Layer: LayerL2Physical, Source: SourceLLDPUnidir, SrcDevice: "NET:swB", SrcPort: "48", DstDevice: "NET:swA", DstPort: "24", ObservedAt: nowNs},

		// 2. Unidirectional LLDP from swA -> swC (swC was also polled, but did NOT report swA back -> demote to 0.55)
		{Layer: LayerL2Physical, Source: SourceLLDPUnidir, SrcDevice: "NET:swA", SrcPort: "10", DstDevice: "NET:swC", DstPort: "1", ObservedAt: nowNs},

		// 3. Unidirectional LLDP from swB -> unpolled server srv1 (0.70) + FDB edge (0.80) -> Noisy-OR 0.94 (strict!)
		{Layer: LayerL2Physical, Source: SourceLLDPUnidir, SrcDevice: "NET:swB", SrcPort: "5", DstDevice: "srv1", DstPort: "eth0", ObservedAt: nowNs},
		{Layer: LayerL2Physical, Source: SourceFDBEdge, SrcDevice: "NET:swB", SrcPort: "5", DstDevice: "10:20:30:40:50:01", ObservedAt: nowNs},

		// 4. Indirect FDB learning of srv1 on swA's uplink LAG port 23 (mapped to Po100) -> MUST be suppressed!
		{Layer: LayerL2Physical, Source: SourceFDBEdge, SrcDevice: "NET:swA", SrcPort: "23", DstDevice: "10:20:30:40:50:01", ObservedAt: nowNs},

		// 5. FDB edge for srv2 on swB port 6 (no uplink conflict) -> retained
		{Layer: LayerL2Physical, Source: SourceFDBEdge, SrcDevice: "NET:swB", SrcPort: "6", DstDevice: "10:20:30:40:50:02", ObservedAt: nowNs},
	}

	res := FuseEvidences(resolver, evidences, FusionOptions{
		Now:              now,
		CollectedDevices: collected,
		LAGBundles:       lags,
	})

	// Expect indirect FDB on swA uplink port to be suppressed
	if len(res.SuppressedEvidences) != 1 {
		t.Fatalf("expected 1 suppressed indirect FDB evidence, got %d", len(res.SuppressedEvidences))
	}

	findLink := func(a, b string) *ResolvedLink {
		for i := range res.Links {
			l := &res.Links[i]
			if (l.SrcMapID == a && l.DstMapID == b) || (l.SrcMapID == b && l.DstMapID == a) {
				return l
			}
		}
		return nil
	}

	// Verify swA <-> swB aggregated LAG + Bidir LLDP
	ab := findLink("NET:swA", "NET:swB")
	if ab == nil {
		t.Fatalf("expected fused link between NET:swA and NET:swB")
	}
	if ab.Confidence != "strict" || ab.ConfidenceScore < 0.98 {
		t.Errorf("expected strict bidir+LAG score >= 0.98, got %s (%.3f)", ab.Confidence, ab.ConfidenceScore)
	}
	if len(ab.LAGMembers) < 2 {
		t.Errorf("expected LAG members preserved, got %v", ab.LAGMembers)
	}
	if !strings.Contains(ab.Reason, "LAG") || !strings.Contains(ab.Reason, "LLDP (Bidir)") {
		t.Errorf("expected Reason to reflect LAG + Bidir LLDP, got %q", ab.Reason)
	}

	// Verify swA -> swC unidirectional mismatch demoted to 0.55 speculative
	ac := findLink("NET:swA", "NET:swC")
	if ac == nil {
		t.Fatalf("expected candidate link between NET:swA and NET:swC")
	}
	if ac.Confidence != "speculative" || math.Abs(ac.ConfidenceScore-UnidirMismatchScore) > 0.01 {
		t.Errorf("expected demoted speculative score %.2f, got %s (%.3f)", UnidirMismatchScore, ac.Confidence, ac.ConfidenceScore)
	}

	// Verify swB -> srv1 boosted via Noisy-OR (0.70 + 0.80 -> 0.94 strict)
	bs1 := findLink("NET:swB", "srv1")
	if bs1 == nil {
		t.Fatalf("expected fused link between NET:swB and srv1")
	}
	if bs1.Confidence != "strict" || math.Abs(bs1.ConfidenceScore-0.94) > 0.01 {
		t.Errorf("expected Noisy-OR fused score ~0.94 (strict), got %s (%.3f)", bs1.Confidence, bs1.ConfidenceScore)
	}

	// Verify swA -> srv1 was NOT emitted (suppressed on uplink)
	if findLink("NET:swA", "srv1") != nil {
		t.Errorf("expected indirect swA -> srv1 FDB link to be suppressed")
	}
}

func TestSNMPCollectors_CiscoVLAN_LAG_IPv6NDP_L3Routing(t *testing.T) {
	mock := &mockSNMPWalker{
		pdus: map[string]gosnmp.SnmpPDU{
			// Identity: Serial, STP Root, ipForwarding, Interfaces
			oidEntPhysicalSerialNum + ".1": {Name: oidEntPhysicalSerialNum + ".1", Value: []byte("CAT9K-SN-001")},
			oidLLDPLocChassisId:            {Name: oidLLDPLocChassisId, Value: []byte{0xAA, 0xBB, 0xCC, 0x01, 0x02, 0x03}},
			oidLLDPLocSysName:              {Name: oidLLDPLocSysName, Value: []byte("dist-sw-01")},
			oidIPForwarding:                {Name: oidIPForwarding, Value: 1},
			oidDot1dBaseBridgeAddress:      {Name: oidDot1dBaseBridgeAddress, Value: []byte{0xAA, 0xBB, 0xCC, 0x01, 0x02, 0x03}},
			oidDot1dStpDesignatedRoot:      {Name: oidDot1dStpDesignatedRoot, Value: []byte{0x80, 0x00, 0xAA, 0xBB, 0xCC, 0x01, 0x02, 0x03}},
			oidIPAdEntAddr + ".10.0.0.1":   {Name: oidIPAdEntAddr + ".10.0.0.1", Value: "10.0.0.1"},
			oidIfName + ".23":              {Name: oidIfName + ".23", Value: []byte("Gi1/0/23")},
			oidIfName + ".24":              {Name: oidIfName + ".24", Value: []byte("Gi1/0/24")},
			oidIfName + ".100":             {Name: oidIfName + ".100", Value: []byte("Po1")},
			oidIfType + ".100":             {Name: oidIfType + ".100", Value: 161}, // ieee8023adLag

			// LAG via dot3ad + ifStackTable
			oidDot3adAggPortSelectedAgg + ".23": {Name: oidDot3adAggPortSelectedAgg + ".23", Value: 100},
			oidIfStackStatus + ".100.24":        {Name: oidIfStackStatus + ".100.24", Value: 1},

			// Cisco VTP active VLANs: 10, 20, plus reserved 1002 (must be skipped)
			oidCiscoVtpVlanState + ".1.10":   {Name: oidCiscoVtpVlanState + ".1.10", Value: 1},
			oidCiscoVtpVlanState + ".1.20":   {Name: oidCiscoVtpVlanState + ".1.20", Value: 1},
			oidCiscoVtpVlanState + ".1.1002": {Name: oidCiscoVtpVlanState + ".1.1002", Value: 1},

			// IP-MIB ipNetToPhysicalPhysAddress: IPv4 + Global IPv6 + Link-Local IPv6 (filtered)
			oidIPNetToPhysicalPhysAddr + ".5.1.4.10.0.1.50": {
				Name:  oidIPNetToPhysicalPhysAddr + ".5.1.4.10.0.1.50",
				Value: []byte{0x10, 0x11, 0x12, 0x13, 0x14, 0x15},
			},
			// 2001:0db8::10 -> 32,1,13,184,0,0,0,0,0,0,0,0,0,0,0,16
			oidIPNetToPhysicalPhysAddr + ".5.2.16.32.1.13.184.0.0.0.0.0.0.0.0.0.0.0.16": {
				Name:  oidIPNetToPhysicalPhysAddr + ".5.2.16.32.1.13.184.0.0.0.0.0.0.0.0.0.0.0.16",
				Value: []byte{0x10, 0x11, 0x12, 0x13, 0x14, 0x16},
			},
			// fe80::1 -> 254,128,... (must be filtered out as link-local)
			oidIPNetToPhysicalPhysAddr + ".5.2.16.254.128.0.0.0.0.0.0.0.0.0.0.0.0.0.1": {
				Name:  oidIPNetToPhysicalPhysAddr + ".5.2.16.254.128.0.0.0.0.0.0.0.0.0.0.0.1",
				Value: []byte{0x10, 0x11, 0x12, 0x13, 0x14, 0x17},
			},

			// L3 Routing: OSPF Full neighbor, BGP Established peer, BGP Idle peer (ignored)
			oidOspfNbrIpAddr + ".10.0.0.2.0": {Name: oidOspfNbrIpAddr + ".10.0.0.2.0", Value: "10.0.0.2"},
			oidOspfNbrRtrId + ".10.0.0.2.0":  {Name: oidOspfNbrRtrId + ".10.0.0.2.0", Value: "2.2.2.2"},
			oidOspfNbrState + ".10.0.0.2.0":  {Name: oidOspfNbrState + ".10.0.0.2.0", Value: 8},
			oidBgpPeerState + ".10.0.0.3":    {Name: oidBgpPeerState + ".10.0.0.3", Value: 6},
			oidBgpPeerRemoteAs + ".10.0.0.3": {Name: oidBgpPeerRemoteAs + ".10.0.0.3", Value: 65002},
			oidBgpPeerState + ".10.0.0.4":    {Name: oidBgpPeerState + ".10.0.0.4", Value: 1}, // idle -> ignored
			// inetCidrRouteIfIndex: dest=0.0.0.0/0, policy=0.0, nextHop=10.0.0.254
			oidInetCidrRouteIfIndex + ".1.4.0.0.0.0.0.2.0.0.1.4.10.0.0.254": {
				Name:  oidInetCidrRouteIfIndex + ".1.4.0.0.0.0.0.2.0.0.1.4.10.0.0.254",
				Value: 100,
			},
		},
		vlanPDUs: map[int]map[string]gosnmp.SnmpPDU{
			10: {
				oidDot1dBasePortIfIndex + ".1":              {Name: oidDot1dBasePortIfIndex + ".1", Value: 101},
				oidDot1dTpFdbPort + ".16.17.18.19.20.21":    {Name: oidDot1dTpFdbPort + ".16.17.18.19.20.21", Value: 1},
			},
			20: {
				oidDot1dBasePortIfIndex + ".2":              {Name: oidDot1dBasePortIfIndex + ".2", Value: 102},
				oidDot1dTpFdbPort + ".16.17.18.19.20.22":    {Name: oidDot1dTpFdbPort + ".16.17.18.19.20.22", Value: 2},
			},
		},
	}

	nw := &datastore.NetworkEnt{ID: "sw1", Name: "dist-sw-01", IP: "10.0.0.1"}
	col := CollectSwitchEvidenceSNMP(mock, nw, time.Now().UnixNano())

	// 1. Identity assertions
	if !col.Identity.IsSTPRoot {
		t.Errorf("expected IsSTPRoot=true")
	}
	if len(col.Identity.SerialNumbers) == 0 || col.Identity.SerialNumbers[0] != "CAT9K-SN-001" {
		t.Errorf("expected serial CAT9K-SN-001, got %v", col.Identity.SerialNumbers)
	}

	// 2. LAG assertions
	if len(col.LAGBundles) != 1 || col.LAGBundles[0].AggIfIndex != 100 || len(col.LAGBundles[0].MemberPorts) != 2 {
		t.Fatalf("expected 1 LAG bundle (Po1, 2 members), got %+v", col.LAGBundles)
	}

	// 3. Cisco VLAN-indexed FDB assertions
	if len(col.FDBEntries) != 2 {
		t.Fatalf("expected 2 Cisco VLAN-indexed FDB entries, got %d", len(col.FDBEntries))
	}
	vlanSeen := map[int]bool{}
	for _, f := range col.FDBEntries {
		vlanSeen[f.VLanID] = true
	}
	if !vlanSeen[10] || !vlanSeen[20] {
		t.Errorf("expected VLAN 10 and 20 in FDB entries, got %v", vlanSeen)
	}

	// 4. IPv4 ARP + IPv6 NDP assertions (link-local excluded)
	if len(col.Neighbors) != 2 {
		t.Fatalf("expected 2 routable neighbors (1 IPv4 + 1 IPv6), got %+v", col.Neighbors)
	}
	hasV4, hasV6 := false, false
	for _, n := range col.Neighbors {
		if n.IsIPv6 && n.IP == "2001:db8::10" {
			hasV6 = true
		}
		if !n.IsIPv6 && n.IP == "10.0.1.50" {
			hasV4 = true
		}
	}
	if !hasV4 || !hasV6 {
		t.Errorf("expected both IPv4 10.0.1.50 and IPv6 2001:db8::10, got %+v", col.Neighbors)
	}

	// 5. L3 Routing evidences (OSPF, BGP, RouteNextHop)
	srcSeen := map[EvidenceSource]bool{}
	for _, ev := range col.Evidences {
		if ev.Layer == LayerL3Logical {
			srcSeen[ev.Source] = true
		}
	}
	for _, want := range []EvidenceSource{SourceOSPF, SourceBGP, SourceRouteNextHop} {
		if !srcSeen[want] {
			t.Errorf("expected L3 evidence source %s to be collected", want)
		}
	}
}

func TestManualLockedProtectionAndMultilayerNetJSON(t *testing.T) {
	ctx := context.Background()
	store, err := bbolt.New(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Save a manually locked line between n1 and n2
	lockedLine := &datastore.LineEnt{
		ID:           "locked-1",
		NodeID1:      "n1",
		NodeID2:      "n2",
		Layer:        string(LayerL2Physical),
		ManualLocked: true,
		Origin:       "manual",
		Info:         "Manually pinned",
	}
	if err := store.SaveLine(ctx, lockedLine); err != nil {
		t.Fatal(err)
	}

	// Attempting to connect another L2 candidate line between n1 and n2 must be skipped
	n, err := ConnectCandidateLines(ctx, store, []datastore.LineEnt{
		{NodeID1: "n1", NodeID2: "n2", Layer: string(LayerL2Physical), Info: "Auto overwrite attempt"},
		{NodeID1: "n1", NodeID2: "n2", Layer: string(LayerL3Logical), ConfidenceScore: 0.95, Info: "OSPF"},
	})
	if err != nil {
		t.Fatalf("ConnectCandidateLines error: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected only L3 line to be added while locked L2 line is protected, got %d", n)
	}

	// Verify NetJSON round-trip preserves Layer, ConfidenceScore, ManualLocked, LAGMembers, VLANs
	nodes := []*datastore.NodeEnt{
		{ID: "n1", Name: "R1", IP: "10.0.0.1", ManualLocked: true},
		{ID: "n2", Name: "R2", IP: "10.0.0.2"},
	}
	lines := []*datastore.LineEnt{
		{
			ID: "l-l2", NodeID1: "n1", NodeID2: "n2", State: "normal",
			Layer: string(LayerL2Physical), ConfidenceScore: 0.98, ManualLocked: true,
			LAGMembers: []string{"Gi1/0/23", "Gi1/0/24"}, VLANs: []int{10, 20},
		},
		{
			ID: "l-l3", NodeID1: "n1", NodeID2: "n2", State: "normal",
			Layer: string(LayerL3Logical), ConfidenceScore: 0.95,
		},
	}
	g := BuildNetJSON(nodes, nil, lines, nil, "Multilayer", false)
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	pNodes, pLines, err := ParseNetJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(pNodes) != 2 || !pNodes[0].ManualLocked {
		t.Fatalf("expected ManualLocked preserved on node, got %+v", pNodes[0])
	}
	if len(pLines) != 2 || pLines[0].ConfidenceScore != 0.98 || len(pLines[0].LAGMembers) != 2 || len(pLines[0].VLANs) != 2 {
		t.Fatalf("expected extended link fields preserved, got %+v", pLines[0])
	}

	// Verify ComputeDiff distinguishes L2 vs L3 links between the same pair
	gOnlyL2 := BuildNetJSON(nodes, nil, lines[:1], nil, "Multilayer", false)
	diff := ComputeDiff(gOnlyL2, g)
	if diff.Summary.AddedLinks != 1 || diff.Summary.RemovedLinks != 0 {
		t.Fatalf("expected 1 added L3 link in diff, got %+v", diff.Summary)
	}
}

func TestEVENGFixes_SharedMAC_LAG_Role_SubnetGuard(t *testing.T) {
	// 1. Shared virtual bridge MAC (e.g. Cisco vIOS-L2 CC:CC:00:00:00:02) must NOT merge distinct switches
	r := NewEntityResolver()
	r.AddIdentity(DeviceIdentity{
		HintEntityID: "NET:sw1",
		NetworkID:    "sw1",
		SysName:      "SW-CORE1",
		IPs:          []string{"10.100.10.11"},
		ChassisIDs:   []string{"50:00:00:04:00:00"},
		MACs:         []string{"CC:CC:00:00:00:02", "50:00:00:04:00:00"},
	})
	r.AddIdentity(DeviceIdentity{
		HintEntityID: "NET:sw2",
		NetworkID:    "sw2",
		SysName:      "SW-DIST-IOS",
		IPs:          []string{"10.100.10.12"},
		ChassisIDs:   []string{"50:00:00:05:00:00"},
		MACs:         []string{"CC:CC:00:00:00:02", "50:00:00:05:00:00"},
	})
	devs := r.Resolve()
	if len(devs) != 2 {
		t.Fatalf("expected 2 separate switches despite shared bridge MAC, got %d", len(devs))
	}

	// 2. Cisco propVirtual(53) LAG interface detection
	ifNames := map[int]string{1: "Po1", 2: "Vlan10", 3: "Port-channel2", 4: "policy0", 5: "Gi0/1"}
	ifTypes := map[int]int64{1: 53, 2: 53, 3: 161, 4: 53, 5: 6}
	if !isLAGInterface(1, ifNames, ifTypes) {
		t.Errorf("expected Po1 (propVirtual 53) to be detected as LAG")
	}
	if isLAGInterface(2, ifNames, ifTypes) {
		t.Errorf("expected Vlan10 (propVirtual 53) NOT to be detected as LAG")
	}
	if !isLAGInterface(3, ifNames, ifTypes) {
		t.Errorf("expected Port-channel2 (161) to be detected as LAG")
	}
	if isLAGInterface(4, ifNames, ifTypes) {
		t.Errorf("expected policy0 NOT to match short 'po' prefix")
	}
	if isLAGInterface(5, ifNames, ifTypes) {
		t.Errorf("expected Gi0/1 (6) NOT to be detected as LAG")
	}

	// 3. L2/L3 switch with LLDP bridge+router caps (0x28) stays switch
	if role := inferRoleFromLLDPCaps([]byte{0x28}); role != RoleAccessSwitch {
		t.Errorf("expected bridge+router LLDP cap (0x28) to classify as switch, got %s", role)
	}
	if role := inferRoleFromLLDPCaps([]byte{0x08}); role != RoleGatewayRouter {
		t.Errorf("expected router-only LLDP cap (0x08) to classify as router, got %s", role)
	}

	// 4. Subnet heuristic excludes nodes that represent another existing NetworkEnt
	sw1 := &datastore.NetworkEnt{ID: "sw1", Name: "SW1", IP: "10.100.10.11"}
	nodes := []*datastore.NodeEnt{
		{ID: "nd-sw2", Name: "SW2-node", IP: "10.100.10.12"},
		{ID: "nd-pc1", Name: "PC1", IP: "10.100.10.101"},
	}
	netIPs := map[string]bool{"10.100.10.11": true, "10.100.10.12": true}
	netNodeIDs := map[string]bool{"nd-sw2": true}
	subLines := inferSubnetLinesForSwitch(sw1, nodes, netIPs, netNodeIDs)
	if len(subLines) != 1 || subLines[0].NodeID2 != "nd-pc1" {
		t.Fatalf("expected only PC1 subnet link (excluding switch node nd-sw2), got %+v", subLines)
	}

	// 5. ApproveLine & RejectLine lifecycle
	ctx := context.Background()
	store, err := bbolt.New(t.TempDir() + "/approve_reject.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	l1 := &datastore.LineEnt{ID: "l-pend-1", NodeID1: "a", NodeID2: "b", Origin: "auto", Status: "pending", ConfidenceScore: 0.6}
	l2 := &datastore.LineEnt{ID: "l-pend-2", NodeID1: "b", NodeID2: "c", Origin: "auto", Status: "pending", ConfidenceScore: 0.5}
	_ = store.SaveLine(ctx, l1)
	_ = store.SaveLine(ctx, l2)

	approved, err := ApproveLine(ctx, store, l1.ID)
	if err != nil || approved.Status != "confirmed" || !approved.ManualLocked || approved.ConfidenceScore != 1.0 {
		t.Fatalf("ApproveLine unexpected result: %+v err=%v", approved, err)
	}
	if err := RejectLine(ctx, store, l2.ID); err != nil {
		t.Fatalf("RejectLine err=%v", err)
	}
	gotL2, _ := store.GetLine(ctx, l2.ID)
	if gotL2 == nil || gotL2.Status != "rejected" {
		t.Fatalf("expected l2 status=rejected, got %+v", gotL2)
	}
}
