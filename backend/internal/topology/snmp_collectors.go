package topology

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"github.com/gosnmp/gosnmp"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/mib"
)

// Numeric OIDs for standard & vendor MIBs so collection works even when optional MIB modules are absent.
const (
	oidEntPhysicalSerialNum      = ".1.3.6.1.2.1.47.1.1.1.1.11"
	oidIPForwarding              = ".1.3.6.1.2.1.4.1.0"
	oidIPAdEntAddr               = ".1.3.6.1.2.1.4.20.1.1"
	oidIPAddressIfIndex          = ".1.3.6.1.2.1.4.34.1.3"
	oidIPNetToPhysicalPhysAddr   = ".1.3.6.1.2.1.4.35.1.4"
	oidIPNetToMediaPhysAddr      = ".1.3.6.1.2.1.4.22.1.2"
	oidAtPhysAddress             = ".1.3.6.1.2.1.3.1.1.2"
	oidIfDescr                   = ".1.3.6.1.2.1.2.2.1.2"
	oidIfType                    = ".1.3.6.1.2.1.2.2.1.3"
	oidIfPhysAddress             = ".1.3.6.1.2.1.2.2.1.6"
	oidIfName                    = ".1.3.6.1.2.1.31.1.1.1.1"
	oidIfStackStatus             = ".1.3.6.1.2.1.31.1.2.1.3"
	oidDot3adAggPortSelectedAgg  = ".1.2.840.10006.300.43.1.2.1.1.12"
	oidDot1dBaseBridgeAddress    = ".1.3.6.1.2.1.17.1.1.0"
	oidDot1dBasePortIfIndex      = ".1.3.6.1.2.1.17.1.4.1.2"
	oidDot1dStpDesignatedRoot    = ".1.3.6.1.2.1.17.2.5.0"
	oidDot1dStpPortDesigBridge   = ".1.3.6.1.2.1.17.2.15.1.8"
	oidDot1dTpFdbPort            = ".1.3.6.1.2.1.17.4.3.1.2"
	oidDot1qTpFdbPort            = ".1.3.6.1.2.1.17.7.1.2.2.1.2"
	oidCiscoVtpVlanState         = ".1.3.6.1.4.1.9.9.46.1.3.1.1.2"
	oidLLDPLocChassisId          = ".1.0.8802.1.1.2.1.3.2.0"
	oidLLDPLocSysName            = ".1.0.8802.1.1.2.1.3.3.0"
	oidLLDPLocSysCapEnabled      = ".1.0.8802.1.1.2.1.3.6.0"
	oidLLDPRemTable              = ".1.0.8802.1.1.2.1.4"
	oidCDPCacheEntry             = ".1.3.6.1.4.1.9.9.23.1.2.1.1"
	oidOspfNbrIpAddr             = ".1.3.6.1.2.1.14.10.1.1"
	oidOspfNbrRtrId              = ".1.3.6.1.2.1.14.10.1.3"
	oidOspfNbrState              = ".1.3.6.1.2.1.14.10.1.6"
	oidBgpPeerState              = ".1.3.6.1.2.1.15.3.1.2"
	oidBgpPeerRemoteAs           = ".1.3.6.1.2.1.15.3.1.9"
	oidIsisISAdjState            = ".1.3.6.1.2.1.138.1.6.1.1.6"
	oidIsisISAdjIPAddrAddress    = ".1.3.6.1.2.1.138.1.6.3.1.3"
	oidInetCidrRouteIfIndex      = ".1.3.6.1.2.1.4.24.7.1.7"
	oidIPCidrRouteNextHop        = ".1.3.6.1.2.1.4.24.4.1.4"
	maxCiscoIndexedVLANs         = 64
)

// SNMPWalker abstracts gosnmp.GoSNMP Walk and Get operations for production and unit tests.
type SNMPWalker interface {
	Walk(rootOID string, walkFn gosnmp.WalkFunc) error
	Get(oids []string) (*gosnmp.SnmpPacket, error)
}

// VLANIndexedWalker optionally supports Cisco community@vlan / SNMPv3 ContextName per-VLAN walks.
type VLANIndexedWalker interface {
	SNMPWalker
	WalkVLAN(vlanID int, rootOID string, walkFn gosnmp.WalkFunc) error
}

// goSNMPAdapter wraps a connected *gosnmp.GoSNMP and supports Cisco VLAN community/context indexing.
type goSNMPAdapter struct {
	agent *gosnmp.GoSNMP
	nw    *datastore.NetworkEnt
}

func (a *goSNMPAdapter) Walk(rootOID string, walkFn gosnmp.WalkFunc) error {
	return a.agent.Walk(rootOID, walkFn)
}

func (a *goSNMPAdapter) Get(oids []string) (*gosnmp.SnmpPacket, error) {
	return a.agent.Get(oids)
}

func (a *goSNMPAdapter) WalkVLAN(vlanID int, rootOID string, walkFn gosnmp.WalkFunc) error {
	if a.nw == nil || vlanID <= 0 {
		return nil
	}
	clone := *a.nw
	if strings.HasPrefix(clone.SnmpMode, "v3") {
		vAgent := GetSNMPAgentForNetwork(&clone, 2, 0)
		if vAgent == nil {
			return fmt.Errorf("failed to create v3 vlan agent")
		}
		vAgent.ContextName = fmt.Sprintf("vlan-%d", vlanID)
		if err := vAgent.Connect(); err != nil {
			return err
		}
		defer func() {
			if vAgent.Conn != nil {
				_ = vAgent.Conn.Close()
			}
		}()
		return vAgent.Walk(rootOID, walkFn)
	}
	// SNMP v1/v2c Cisco community string indexing: community@<vlanID>
	baseComm := clone.Community
	if baseComm == "" {
		baseComm = "public"
	}
	clone.Community = fmt.Sprintf("%s@%d", baseComm, vlanID)
	vAgent := GetSNMPAgentForNetwork(&clone, 2, 0)
	if vAgent == nil {
		return fmt.Errorf("failed to create vlan agent")
	}
	if err := vAgent.Connect(); err != nil {
		return err
	}
	defer func() {
		if vAgent.Conn != nil {
			_ = vAgent.Conn.Close()
		}
	}()
	return vAgent.Walk(rootOID, walkFn)
}

// NeighborEntry represents an IPv4 ARP or IPv6 NDP table entry.
type NeighborEntry struct {
	IfIndex int
	IP      string
	MAC     string
	IsIPv6  bool
}

// SwitchSNMPCollection holds all structured topology artifacts collected from a single managed device.
type SwitchSNMPCollection struct {
	Identity           DeviceIdentity
	LAGBundles         []LAGBundle
	FDBEntries         []*FDBTableEnt
	Neighbors          []NeighborEntry
	Evidences          []TopologyEvidence
	UnregisteredNets   []*datastore.NetworkEnt
	IfNames            map[int]string
	PortToIfIndex      map[int]int
}

// CollectDeviceIdentitySNMP collects multi-key identity data (ENTITY-MIB serials, LLDP chassis/caps,
// all IPv4/IPv6 addresses, all physical MACs, STP root status, and interface names).
func CollectDeviceIdentitySNMP(walker SNMPWalker, hintEntityID, nodeID, networkID, fallbackIP, fallbackName string) (DeviceIdentity, map[int]string, map[int]int64) {
	id := DeviceIdentity{
		HintEntityID: hintEntityID,
		NodeID:       nodeID,
		NetworkID:    networkID,
		SysName:      fallbackName,
		Attributes:   make(map[string]string),
	}
	if fallbackIP != "" {
		id.IPs = append(id.IPs, fallbackIP)
	}

	ifNames := make(map[int]string)
	ifTypes := make(map[int]int64)

	// 1. Scalar GETs (LLDP local chassis/name/caps, ipForwarding, STP root/bridge address)
	if pkt, err := walker.Get([]string{
		oidLLDPLocChassisId,
		oidLLDPLocSysName,
		oidLLDPLocSysCapEnabled,
		oidIPForwarding,
		oidDot1dBaseBridgeAddress,
		oidDot1dStpDesignatedRoot,
	}); err == nil && pkt != nil {
		var bridgeMAC, stpRootMAC string
		var hasBridgeCap, hasRouterCap, hasIPForwarding bool
		for _, v := range pkt.Variables {
			if v.Type == gosnmp.NoSuchObject || v.Type == gosnmp.NoSuchInstance || v.Value == nil {
				continue
			}
			oid := normalizeOID(v.Name)
			switch oid {
			case oidLLDPLocChassisId:
				if cid := pduToChassisOrMAC(&v); cid != "" {
					id.ChassisIDs = append(id.ChassisIDs, cid)
				}
			case oidLLDPLocSysName:
				if sn := strings.TrimSpace(pduToString(&v)); sn != "" {
					id.SysName = sn
				}
			case oidLLDPLocSysCapEnabled:
				b, r := parseLLDPBridgeRouterCaps(v.Value)
				hasBridgeCap = hasBridgeCap || b
				hasRouterCap = hasRouterCap || r
				role := inferRoleFromLLDPCaps(v.Value)
				if rolePriority(role) > rolePriority(id.InferredRole) {
					id.InferredRole = role
				}
			case oidIPForwarding:
				if gosnmp.ToBigInt(v.Value).Int64() == 1 {
					id.Attributes["ip_forwarding"] = "true"
					hasIPForwarding = true
				}
			case oidDot1dBaseBridgeAddress:
				bridgeMAC = pduToMAC(&v)
				if bridgeMAC != "" {
					id.ChassisIDs = append(id.ChassisIDs, bridgeMAC)
					id.MACs = append(id.MACs, bridgeMAC)
				}
			case oidDot1dStpDesignatedRoot:
				stpRootMAC = pduToBridgeIDMAC(&v)
			}
		}
		isBridgeDevice := hasBridgeCap || bridgeMAC != "" || stpRootMAC != ""
		if bridgeMAC != "" && stpRootMAC != "" && normalizeMAC(bridgeMAC) == normalizeMAC(stpRootMAC) {
			id.IsSTPRoot = true
		}
		// L2/L3 switches (e.g., Cisco vIOS-L2) often report ipForwarding=1 and/or LLDP bridge+router caps;
		// keep them classified as switches in the L2 fabric rather than routers.
		if isBridgeDevice {
			if id.IsSTPRoot {
				id.InferredRole = RoleCoreSwitch
			} else if id.InferredRole == RoleUnknown || id.InferredRole == RoleGatewayRouter || id.InferredRole == RoleClient {
				id.InferredRole = RoleAccessSwitch
			}
		} else if hasIPForwarding || hasRouterCap {
			if rolePriority(RoleGatewayRouter) > rolePriority(id.InferredRole) {
				id.InferredRole = RoleGatewayRouter
			}
		}
	}

	// 2. ENTITY-MIB serial numbers (entPhysicalSerialNum)
	_ = walker.Walk(oidEntPhysicalSerialNum, func(v gosnmp.SnmpPDU) error {
		if sn := normalizeSerial(pduToString(&v)); sn != "" {
			id.SerialNumbers = append(id.SerialNumbers, sn)
		}
		return nil
	})

	// 3. All IPv4 addresses via ipAdEntAddr
	_ = walker.Walk(oidIPAdEntAddr, func(v gosnmp.SnmpPDU) error {
		ipStr := pduToIPString(&v)
		if ipStr == "" {
			suffix := trimOIDPrefix(normalizeOID(v.Name), oidIPAdEntAddr)
			if parts := strings.Split(suffix, "."); len(parts) == 4 {
				ipStr = suffix
			}
		}
		if norm := normalizeRoutableIP(ipStr); norm != "" {
			id.IPs = append(id.IPs, norm)
		}
		return nil
	})

	// 4. All IPv4/IPv6 addresses via IP-MIB::ipAddressIfIndex (.addrType.addrLen.bytes...)
	_ = walker.Walk(oidIPAddressIfIndex, func(v gosnmp.SnmpPDU) error {
		suffix := trimOIDPrefix(normalizeOID(v.Name), oidIPAddressIfIndex)
		if ipStr, _ := parseInetAddressSuffix(suffix); ipStr != "" {
			if norm := normalizeRoutableIP(ipStr); norm != "" {
				id.IPs = append(id.IPs, norm)
			}
		}
		return nil
	})

	// 5. Interface names, types, and physical MAC addresses
	_ = walker.Walk(oidIfName, func(v gosnmp.SnmpPDU) error {
		if idx, ok := lastOIDInt(v.Name); ok {
			if name := strings.TrimSpace(pduToString(&v)); name != "" {
				ifNames[idx] = name
			}
		}
		return nil
	})
	_ = walker.Walk(oidIfDescr, func(v gosnmp.SnmpPDU) error {
		if idx, ok := lastOIDInt(v.Name); ok {
			if _, exists := ifNames[idx]; !exists {
				if name := strings.TrimSpace(pduToString(&v)); name != "" {
					ifNames[idx] = name
				}
			}
		}
		return nil
	})
	_ = walker.Walk(oidIfType, func(v gosnmp.SnmpPDU) error {
		if idx, ok := lastOIDInt(v.Name); ok {
			ifTypes[idx] = gosnmp.ToBigInt(v.Value).Int64()
		}
		return nil
	})
	_ = walker.Walk(oidIfPhysAddress, func(v gosnmp.SnmpPDU) error {
		if mac := pduToMAC(&v); isValidPhysicalMAC(mac) {
			id.MACs = append(id.MACs, mac)
		}
		return nil
	})

	return id, ifNames, ifTypes
}

// CollectLAGBundlesSNMP resolves LAG / Port-Channel bundles using IEEE8023-LAG-MIB
// (dot3adAggPortSelectedAggID) and IF-MIB::ifStackTable (ifStackStatus).
func CollectLAGBundlesSNMP(walker SNMPWalker, deviceID string, ifNames map[int]string, ifTypes map[int]int64) []LAGBundle {
	aggMembers := make(map[int]map[int]bool) // aggIfIndex -> set of memberIfIndex
	addMember := func(aggIdx, memIdx int) {
		if aggIdx <= 0 || memIdx <= 0 || aggIdx == memIdx {
			return
		}
		if aggMembers[aggIdx] == nil {
			aggMembers[aggIdx] = make(map[int]bool)
		}
		aggMembers[aggIdx][memIdx] = true
	}

	// 1. IEEE8023-LAG-MIB: dot3adAggPortSelectedAggID.<memberIfIndex> = <aggIfIndex>
	_ = walker.Walk(oidDot3adAggPortSelectedAgg, func(v gosnmp.SnmpPDU) error {
		memIdx, ok := lastOIDInt(v.Name)
		if !ok {
			return nil
		}
		aggIdx := int(gosnmp.ToBigInt(v.Value).Int64())
		if aggIdx > 0 {
			addMember(aggIdx, memIdx)
		}
		return nil
	})

	// 2. IF-MIB::ifStackStatus.<higherIfIndex>.<lowerIfIndex> = 1 (active)
	_ = walker.Walk(oidIfStackStatus, func(v gosnmp.SnmpPDU) error {
		if gosnmp.ToBigInt(v.Value).Int64() != 1 {
			return nil
		}
		suffix := trimOIDPrefix(normalizeOID(v.Name), oidIfStackStatus)
		parts := strings.Split(suffix, ".")
		if len(parts) != 2 {
			return nil
		}
		higher, err1 := strconv.Atoi(parts[0])
		lower, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil || higher <= 0 || lower <= 0 {
			return nil
		}
		if isLAGInterface(higher, ifNames, ifTypes) && (ifTypes[lower] == 6 || ifTypes[lower] == 0) {
			addMember(higher, lower)
		}
		return nil
	})

	if len(aggMembers) == 0 {
		return nil
	}

	var aggIndices []int
	for aggIdx := range aggMembers {
		aggIndices = append(aggIndices, aggIdx)
	}
	sort.Ints(aggIndices)

	bundles := make([]LAGBundle, 0, len(aggIndices))
	for _, aggIdx := range aggIndices {
		var memIndices []int
		for m := range aggMembers[aggIdx] {
			memIndices = append(memIndices, m)
		}
		sort.Ints(memIndices)

		aggName := ifNames[aggIdx]
		if aggName == "" {
			aggName = fmt.Sprintf("LAG-%d", aggIdx)
		}
		bundle := LAGBundle{
			DeviceID:    deviceID,
			AggIfIndex:  aggIdx,
			AggPortID:   strconv.Itoa(aggIdx),
			AggPortName: aggName,
		}
		for _, mIdx := range memIndices {
			mName := ifNames[mIdx]
			if mName == "" {
				mName = strconv.Itoa(mIdx)
			}
			bundle.MemberPorts = append(bundle.MemberPorts, LAGMemberPort{
				IfIndex:  mIdx,
				PortID:   strconv.Itoa(mIdx),
				PortName: mName,
			})
		}
		bundles = append(bundles, bundle)
	}
	return bundles
}

func isLAGInterface(ifIndex int, ifNames map[int]string, ifTypes map[int]int64) bool {
	ifType := ifTypes[ifIndex]
	if ifType == 161 { // ieee8023adLag
		return true
	}
	// Cisco IOS/IOS-XE/vIOS-L2 reports Port-channel as propVirtual(53)
	if ifType != 53 && ifType != 0 {
		return false
	}
	return isLAGInterfaceName(ifNames[ifIndex])
}

func isLAGInterfaceName(raw string) bool {
	name := strings.ToLower(strings.TrimSpace(raw))
	if name == "" {
		return false
	}
	for _, prefix := range []string{
		"port-channel", "portchannel", "etherchannel",
		"bridge-aggregation", "route-aggregation",
		"eth-trunk", "bond", "lag",
	} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	// Short prefixes must be followed by a digit (e.g., "po1", "ae0", "trk1")
	for _, prefix := range []string{"po", "ae", "trk"} {
		if strings.HasPrefix(name, prefix) && len(name) > len(prefix) &&
			name[len(prefix)] >= '0' && name[len(prefix)] <= '9' {
			return true
		}
	}
	return false
}

// CollectEnhancedFDBWithVLANs collects FDB entries prioritizing Q-BRIDGE-MIB (dot1qTpFdbPort),
// then Cisco VLAN community/context indexing (vtpVlanState + per-VLAN dot1dTpFdbPort),
// and finally standard BRIDGE-MIB (dot1dTpFdbPort).
func CollectEnhancedFDBWithVLANs(walker SNMPWalker, basePortToIfIndex map[int]int) []*FDBTableEnt {
	var ret []*FDBTableEnt

	// 1. Q-BRIDGE-MIB: dot1qTpFdbPort.<vlan>.<mac6>
	_ = walker.Walk(oidDot1qTpFdbPort, func(variable gosnmp.SnmpPDU) error {
		suffix := trimOIDPrefix(normalizeOID(variable.Name), oidDot1qTpFdbPort)
		parts := strings.Split(suffix, ".")
		if len(parts) != 7 {
			return nil
		}
		vlan, err := strconv.Atoi(parts[0])
		if err != nil {
			return nil
		}
		mac, err := indexToMacAddress(parts[1:])
		if err != nil {
			return nil
		}
		port := int(gosnmp.ToBigInt(variable.Value).Int64())
		if port <= 0 {
			return nil
		}
		ifIndex := port
		if mapped, ok := basePortToIfIndex[port]; ok {
			ifIndex = mapped
		}
		ret = append(ret, &FDBTableEnt{
			MAC:     mac,
			VLanID:  vlan,
			Port:    port,
			IfIndex: ifIndex,
		})
		return nil
	})
	if len(ret) > 0 {
		return ret
	}

	// 2. Cisco VLAN Community / SNMPv3 Context Indexing when supported
	if vw, ok := walker.(VLANIndexedWalker); ok {
		vlans := discoverCiscoActiveVLANs(walker)
		if len(vlans) > 0 {
			const maxCiscoVLANsPerDevice = 64
			seen := make(map[string]bool)
			scanned := 0
			consecutiveErrors := 0
			for _, vlanID := range vlans {
				if vlanID <= 1 || (vlanID >= 1002 && vlanID <= 1005) {
					continue
				}
				if scanned >= maxCiscoVLANsPerDevice || consecutiveErrors >= 2 {
					break
				}
				vlanPortMap := make(map[int]int)
				for k, v := range basePortToIfIndex {
					vlanPortMap[k] = v
				}
				gotPort := false
				_ = vw.WalkVLAN(vlanID, oidDot1dBasePortIfIndex, func(variable gosnmp.SnmpPDU) error {
					if bp, ok := lastOIDInt(variable.Name); ok {
						vlanPortMap[bp] = int(gosnmp.ToBigInt(variable.Value).Int64())
						gotPort = true
					}
					return nil
				})
				walkErr := vw.WalkVLAN(vlanID, oidDot1dTpFdbPort, func(variable gosnmp.SnmpPDU) error {
					suffix := trimOIDPrefix(normalizeOID(variable.Name), oidDot1dTpFdbPort)
					parts := strings.Split(suffix, ".")
					if len(parts) != 6 {
						return nil
					}
					mac, err := indexToMacAddress(parts)
					if err != nil {
						return nil
					}
					port := int(gosnmp.ToBigInt(variable.Value).Int64())
					if port <= 0 {
						return nil
					}
					ifIndex := port
					if mapped, ok := vlanPortMap[port]; ok {
						ifIndex = mapped
					}
					dedupKey := fmt.Sprintf("%d|%s|%d", vlanID, mac, ifIndex)
					if seen[dedupKey] {
						return nil
					}
					seen[dedupKey] = true
					ret = append(ret, &FDBTableEnt{
						MAC:     mac,
						VLanID:  vlanID,
						Port:    port,
						IfIndex: ifIndex,
					})
					return nil
				})
				if !gotPort && walkErr != nil {
					consecutiveErrors++
					continue
				}
				consecutiveErrors = 0
				scanned++
			}
			if len(ret) > 0 {
				return ret
			}
		}
	}

	// 3. Fallback: standard BRIDGE-MIB dot1dTpFdbPort.<mac6>
	_ = walker.Walk(oidDot1dTpFdbPort, func(variable gosnmp.SnmpPDU) error {
		suffix := trimOIDPrefix(normalizeOID(variable.Name), oidDot1dTpFdbPort)
		parts := strings.Split(suffix, ".")
		if len(parts) != 6 {
			return nil
		}
		mac, err := indexToMacAddress(parts)
		if err != nil {
			return nil
		}
		port := int(gosnmp.ToBigInt(variable.Value).Int64())
		if port <= 0 {
			return nil
		}
		ifIndex := port
		if mapped, ok := basePortToIfIndex[port]; ok {
			ifIndex = mapped
		}
		ret = append(ret, &FDBTableEnt{
			MAC:     mac,
			VLanID:  0,
			Port:    port,
			IfIndex: ifIndex,
		})
		return nil
	})
	return ret
}

func discoverCiscoActiveVLANs(walker SNMPWalker) []int {
	vlanSet := make(map[int]bool)
	_ = walker.Walk(oidCiscoVtpVlanState, func(variable gosnmp.SnmpPDU) error {
		// vtpVlanState.<mgmtDomain>.<vlanID> = 1 (operational)
		if gosnmp.ToBigInt(variable.Value).Int64() != 1 {
			return nil
		}
		vlanID, ok := lastOIDInt(variable.Name)
		if !ok {
			return nil
		}
		// Skip Cisco default legacy FDDI/TokenRing reserved VLANs 1002-1005
		if vlanID <= 0 || (vlanID >= 1002 && vlanID <= 1005) || vlanID > 4094 {
			return nil
		}
		vlanSet[vlanID] = true
		return nil
	})
	if len(vlanSet) == 0 {
		return nil
	}
	vlans := make([]int, 0, len(vlanSet))
	for v := range vlanSet {
		vlans = append(vlans, v)
	}
	sort.Ints(vlans)
	if len(vlans) > maxCiscoIndexedVLANs {
		vlans = vlans[:maxCiscoIndexedVLANs]
	}
	return vlans
}

// CollectNeighborsIPv4AndIPv6 collects ARP (IPv4) and NDP (IPv6) neighbor tables via
// IP-MIB::ipNetToPhysicalPhysAddress, falling back to ipNetToMediaPhysAddress / atPhysAddress.
func CollectNeighborsIPv4AndIPv6(walker SNMPWalker) []NeighborEntry {
	var entries []NeighborEntry
	seen := make(map[string]bool)

	addEntry := func(ifIdx int, ipStr, mac string, isV6 bool) {
		normIP := normalizeRoutableIP(ipStr)
		if normIP == "" || !isValidPhysicalMAC(mac) {
			return
		}
		normMAC := normalizeMAC(mac)
		key := fmt.Sprintf("%d|%s|%s", ifIdx, normIP, normMAC)
		if seen[key] {
			return
		}
		seen[key] = true
		entries = append(entries, NeighborEntry{
			IfIndex: ifIdx,
			IP:      normIP,
			MAC:     normMAC,
			IsIPv6:  isV6,
		})
	}

	// 1. IP-MIB::ipNetToPhysicalPhysAddress.<ifIndex>.<addrType>.<addrLen>.<addr...>
	_ = walker.Walk(oidIPNetToPhysicalPhysAddr, func(v gosnmp.SnmpPDU) error {
		suffix := trimOIDPrefix(normalizeOID(v.Name), oidIPNetToPhysicalPhysAddr)
		parts := strings.Split(suffix, ".")
		if len(parts) < 3 {
			return nil
		}
		ifIdx, err := strconv.Atoi(parts[0])
		if err != nil {
			return nil
		}
		ipStr, isV6 := parseInetAddressSuffix(strings.Join(parts[1:], "."))
		if ipStr == "" {
			return nil
		}
		mac := pduToMAC(&v)
		addEntry(ifIdx, ipStr, mac, isV6)
		return nil
	})

	// 2. IPv4 fallback: ipNetToMediaPhysAddress.<ifIndex>.a.b.c.d
	hasIPv4 := false
	for _, e := range entries {
		if !e.IsIPv6 {
			hasIPv4 = true
			break
		}
	}
	if !hasIPv4 {
		walkLegacyARP := func(rootOID string) {
			_ = walker.Walk(rootOID, func(v gosnmp.SnmpPDU) error {
				suffix := trimOIDPrefix(normalizeOID(v.Name), rootOID)
				parts := strings.Split(suffix, ".")
				if len(parts) < 5 {
					return nil
				}
				ifIdx, _ := strconv.Atoi(parts[0])
				ipStr := strings.Join(parts[len(parts)-4:], ".")
				mac := pduToMAC(&v)
				addEntry(ifIdx, ipStr, mac, false)
				return nil
			})
		}
		walkLegacyARP(oidIPNetToMediaPhysAddr)
		if len(entries) == 0 {
			walkLegacyARP(oidAtPhysAddress)
		}
	}

	return entries
}

// CollectL3RoutingSNMP gathers L3 logical adjacencies from OSPF-MIB, BGP4-MIB, ISIS-MIB,
// and IP-FORWARD-MIB (inetCidrRouteTable / ipCidrRouteTable).
func CollectL3RoutingSNMP(walker SNMPWalker, srcDeviceRef string, localIPs map[string]bool, now int64) []TopologyEvidence {
	var out []TopologyEvidence

	// 1. OSPF-MIB: ospfNbrIpAddr / ospfNbrRtrId / ospfNbrState
	type ospfNbr struct {
		ip    string
		rtrID string
		state int64
	}
	ospfMap := make(map[string]*ospfNbr)
	getOspf := func(suffix string) *ospfNbr {
		n, ok := ospfMap[suffix]
		if !ok {
			n = &ospfNbr{}
			ospfMap[suffix] = n
		}
		return n
	}
	_ = walker.Walk(oidOspfNbrIpAddr, func(v gosnmp.SnmpPDU) error {
		suffix := trimOIDPrefix(normalizeOID(v.Name), oidOspfNbrIpAddr)
		if suffix == "" {
			return nil
		}
		ip := pduToIPString(&v)
		if ip == "" {
			if parts := strings.Split(suffix, "."); len(parts) >= 4 {
				ip = strings.Join(parts[:4], ".")
			}
		}
		getOspf(suffix).ip = ip
		return nil
	})
	_ = walker.Walk(oidOspfNbrRtrId, func(v gosnmp.SnmpPDU) error {
		suffix := trimOIDPrefix(normalizeOID(v.Name), oidOspfNbrRtrId)
		if suffix != "" {
			getOspf(suffix).rtrID = pduToIPString(&v)
		}
		return nil
	})
	_ = walker.Walk(oidOspfNbrState, func(v gosnmp.SnmpPDU) error {
		suffix := trimOIDPrefix(normalizeOID(v.Name), oidOspfNbrState)
		if suffix != "" {
			getOspf(suffix).state = gosnmp.ToBigInt(v.Value).Int64()
		}
		return nil
	})

	for _, n := range ospfMap {
		// OSPF state: 4=twoWay, 8=full (include >=4 when state reported, or state==0 if only addr walked)
		if n.state > 0 && n.state < 4 {
			continue
		}
		peerIP := normalizeRoutableIP(n.ip)
		if peerIP == "" {
			peerIP = normalizeRoutableIP(n.rtrID)
		}
		if peerIP == "" || localIPs[peerIP] {
			continue
		}
		meta := map[string]string{"peer_ip": peerIP}
		if n.rtrID != "" {
			meta["router_id"] = n.rtrID
		}
		if n.state > 0 {
			meta["state"] = strconv.FormatInt(n.state, 10)
		}
		out = append(out, TopologyEvidence{
			Layer:      LayerL3Logical,
			Source:     SourceOSPF,
			SrcDevice:  srcDeviceRef,
			DstDevice:  peerIP,
			Direction:  "a_to_b",
			BaseScore:  DefaultBaseScore(SourceOSPF),
			ObservedAt: now,
			TTLSeconds: 3600,
			Metadata:   meta,
		})
	}

	// 2. BGP4-MIB: bgpPeerState.<peerIP> == 6 (established), bgpPeerRemoteAs.<peerIP>
	bgpStates := make(map[string]int64)
	bgpAS := make(map[string]int64)
	_ = walker.Walk(oidBgpPeerState, func(v gosnmp.SnmpPDU) error {
		peerIP := trimOIDPrefix(normalizeOID(v.Name), oidBgpPeerState)
		if peerIP != "" {
			bgpStates[peerIP] = gosnmp.ToBigInt(v.Value).Int64()
		}
		return nil
	})
	_ = walker.Walk(oidBgpPeerRemoteAs, func(v gosnmp.SnmpPDU) error {
		peerIP := trimOIDPrefix(normalizeOID(v.Name), oidBgpPeerRemoteAs)
		if peerIP != "" {
			bgpAS[peerIP] = gosnmp.ToBigInt(v.Value).Int64()
		}
		return nil
	})
	for rawIP, st := range bgpStates {
		if st != 6 { // 6 = established
			continue
		}
		peerIP := normalizeRoutableIP(rawIP)
		if peerIP == "" || localIPs[peerIP] {
			continue
		}
		meta := map[string]string{"peer_ip": peerIP}
		if asn := bgpAS[rawIP]; asn > 0 {
			meta["remote_as"] = strconv.FormatInt(asn, 10)
		}
		out = append(out, TopologyEvidence{
			Layer:      LayerL3Logical,
			Source:     SourceBGP,
			SrcDevice:  srcDeviceRef,
			DstDevice:  peerIP,
			Direction:  "a_to_b",
			BaseScore:  DefaultBaseScore(SourceBGP),
			ObservedAt: now,
			TTLSeconds: 3600,
			Metadata:   meta,
		})
	}

	// 3. ISIS-MIB: isisISAdjState == 3 (up) + isisISAdjIPAddrAddress
	isisUp := make(map[string]bool)
	_ = walker.Walk(oidIsisISAdjState, func(v gosnmp.SnmpPDU) error {
		if gosnmp.ToBigInt(v.Value).Int64() == 3 {
			suffix := trimOIDPrefix(normalizeOID(v.Name), oidIsisISAdjState)
			if suffix != "" {
				isisUp[suffix] = true
			}
		}
		return nil
	})
	if len(isisUp) > 0 {
		_ = walker.Walk(oidIsisISAdjIPAddrAddress, func(v gosnmp.SnmpPDU) error {
			suffix := trimOIDPrefix(normalizeOID(v.Name), oidIsisISAdjIPAddrAddress)
			parts := strings.Split(suffix, ".")
			if len(parts) < 2 {
				return nil
			}
			adjKey := parts[0] + "." + parts[1]
			if !isisUp[adjKey] {
				return nil
			}
			peerIP := normalizeRoutableIP(pduToIPString(&v))
			if peerIP == "" || localIPs[peerIP] {
				return nil
			}
			out = append(out, TopologyEvidence{
				Layer:      LayerL3Logical,
				Source:     SourceISIS,
				SrcDevice:  srcDeviceRef,
				DstDevice:  peerIP,
				Direction:  "a_to_b",
				BaseScore:  DefaultBaseScore(SourceISIS),
				ObservedAt: now,
				TTLSeconds: 3600,
				Metadata:   map[string]string{"peer_ip": peerIP},
			})
			return nil
		})
	}

	// 4. IP-FORWARD-MIB: inetCidrRouteIfIndex (preferred IPv4/IPv6) or ipCidrRouteNextHop
	nextHops := make(map[string]string) // nextHopIP -> ifIndex
	_ = walker.Walk(oidInetCidrRouteIfIndex, func(v gosnmp.SnmpPDU) error {
		// Index: destType.destLen.dest.pfxLen.policy(oidLen.oid...).nextHopType.nextHopLen.nextHop
		suffix := trimOIDPrefix(normalizeOID(v.Name), oidInetCidrRouteIfIndex)
		nhIP := extractInetCidrRouteNextHop(suffix)
		if nhIP == "" || localIPs[nhIP] {
			return nil
		}
		ifIdx := strconv.FormatInt(gosnmp.ToBigInt(v.Value).Int64(), 10)
		nextHops[nhIP] = ifIdx
		return nil
	})
	if len(nextHops) == 0 {
		_ = walker.Walk(oidIPCidrRouteNextHop, func(v gosnmp.SnmpPDU) error {
			nhIP := normalizeRoutableIP(pduToIPString(&v))
			if nhIP != "" && !localIPs[nhIP] {
				nextHops[nhIP] = ""
			}
			return nil
		})
	}
	for nhIP, ifIdx := range nextHops {
		out = append(out, TopologyEvidence{
			Layer:      LayerL3Logical,
			Source:     SourceRouteNextHop,
			SrcDevice:  srcDeviceRef,
			SrcPort:    ifIdx,
			DstDevice:  nhIP,
			Direction:  "a_to_b",
			BaseScore:  DefaultBaseScore(SourceRouteNextHop),
			ObservedAt: now,
			TTLSeconds: 3600,
			Metadata:   map[string]string{"nexthop": nhIP},
		})
	}

	return out
}

// CollectSwitchEvidenceSNMP performs a full Phase-1 SNMP collection against one switch/network
// using an SNMPWalker, returning structured identity, LAGs, FDB, IPv4/IPv6 neighbors, and L2/L3 evidences.
func CollectSwitchEvidenceSNMP(
	walker SNMPWalker,
	nw *datastore.NetworkEnt,
	now int64,
) *SwitchSNMPCollection {
	srcRef := "NET:" + nw.ID
	col := &SwitchSNMPCollection{
		PortToIfIndex: make(map[int]int),
	}

	// 1. Multi-key Device Identity + interface map
	identity, ifNames, ifTypes := CollectDeviceIdentitySNMP(walker, srcRef, nw.NodeID, nw.ID, nw.IP, nw.Name)
	if nw.SystemID != "" {
		identity.ChassisIDs = append(identity.ChassisIDs, nw.SystemID)
	}
	col.Identity = identity
	col.IfNames = ifNames

	// 2. Bridge port -> ifIndex map
	_ = walker.Walk(oidDot1dBasePortIfIndex, func(variable gosnmp.SnmpPDU) error {
		if bp, ok := lastOIDInt(variable.Name); ok {
			col.PortToIfIndex[bp] = int(gosnmp.ToBigInt(variable.Value).Int64())
		}
		return nil
	})

	// 3. LAG / Port-Channel bundles
	col.LAGBundles = CollectLAGBundlesSNMP(walker, srcRef, ifNames, ifTypes)

	// 4. LLDP remote neighbors -> SourceLLDPUnidir (upgraded to SourceLLDPBidir in FuseEvidences)
	col.collectLLDPEvidence(walker, nw, srcRef, now)

	// 5. CDP remote neighbors -> SourceCDPUnidir (upgraded to SourceCDPBidir in FuseEvidences)
	col.collectCDPEvidence(walker, srcRef, now)

	// 6. STP designated bridges -> SourceSTP
	col.collectSTPEvidence(walker, nw, srcRef, now)

	// 7. IPv4 ARP + IPv6 NDP neighbors
	col.Neighbors = CollectNeighborsIPv4AndIPv6(walker)
	macToIP := make(map[string]string, len(col.Neighbors))
	portNbrCount := make(map[int]int)
	for _, n := range col.Neighbors {
		macToIP[n.MAC] = n.IP
		portNbrCount[n.IfIndex]++
	}

	// 8. FDB (Q-BRIDGE -> Cisco VLAN Indexing -> BRIDGE)
	col.FDBEntries = CollectEnhancedFDBWithVLANs(walker, col.PortToIfIndex)
	portMacCount := make(map[int]int)
	vlanSet := make(map[int]bool)
	for _, e := range col.FDBEntries {
		portMacCount[e.IfIndex]++
		if e.VLanID > 0 {
			vlanSet[e.VLanID] = true
		}
	}
	for v := range vlanSet {
		col.Identity.VLANs = append(col.Identity.VLANs, v)
	}
	sort.Ints(col.Identity.VLANs)

	for _, e := range col.FDBEntries {
		if !isValidPhysicalMAC(e.MAC) {
			continue
		}
		macCount := portMacCount[e.IfIndex]
		src := SourceFDBEdge
		meta := map[string]string{"mac": e.MAC}
		if e.VLanID > 0 {
			meta["vlan"] = strconv.Itoa(e.VLanID)
		}
		if macCount > 2 {
			src = SourceFDBCascade
			meta["mac_count"] = strconv.Itoa(macCount)
		}
		dstRef := normalizeMAC(e.MAC)
		if ip, ok := macToIP[dstRef]; ok && ip != "" {
			meta["ip"] = ip
		}
		col.Evidences = append(col.Evidences, TopologyEvidence{
			Layer:      LayerL2Physical,
			Source:     src,
			SrcDevice:  srcRef,
			SrcPort:    strconv.Itoa(e.IfIndex),
			DstDevice:  dstRef,
			Direction:  "a_to_b",
			BaseScore:  DefaultBaseScore(src),
			ObservedAt: now,
			TTLSeconds: 1800,
			Metadata:   meta,
		})
	}

	// 9. ARP / IPv6 NDP direct port evidences
	// Skip shared VLAN SVIs / multi-host interfaces (> 2 ARP neighbors on the same ifIndex):
	// ARP on a multi-switch VLAN SVI indicates L3 subnet reachability, not a direct physical cable.
	// (macToIP above still resolves FDB MACs to host IPs.)
	for _, n := range col.Neighbors {
		if portNbrCount[n.IfIndex] > 2 {
			continue
		}
		src := SourceARP
		if n.IsIPv6 {
			src = SourceNDP
		}
		score := DefaultBaseScore(src)
		meta := map[string]string{"ip": n.IP, "mac": n.MAC}
		col.Evidences = append(col.Evidences, TopologyEvidence{
			Layer:      LayerL2Physical,
			Source:     src,
			SrcDevice:  srcRef,
			SrcPort:    strconv.Itoa(n.IfIndex),
			DstDevice:  n.IP,
			Direction:  "a_to_b",
			BaseScore:  score,
			ObservedAt: now,
			TTLSeconds: 1800,
			Metadata:   meta,
		})
	}

	// 10. L3 Dynamic Routing (OSPF, BGP, IS-IS, NextHop)
	localIPs := make(map[string]bool, len(identity.IPs))
	for _, ip := range identity.IPs {
		if norm := normalizeRoutableIP(ip); norm != "" {
			localIPs[norm] = true
		}
	}
	l3Evidences := CollectL3RoutingSNMP(walker, srcRef, localIPs, now)
	col.Evidences = append(col.Evidences, l3Evidences...)

	return col
}

func (col *SwitchSNMPCollection) collectLLDPEvidence(walker SNMPWalker, nw *datastore.NetworkEnt, srcRef string, now int64) {
	// Map lldpLocPortNum -> actual interface name (lldpLocPortId / lldpLocPortDesc)
	// because lldpLocPortNum does not always equal IF-MIB ifIndex (e.g., Cisco IOS, Arista EOS).
	locPortNames := make(map[string]string)
	_ = walker.Walk(".1.0.8802.1.1.2.1.3.7.1.3", func(v gosnmp.SnmpPDU) error { // lldpLocPortId
		if pNum, ok := lastOIDInt(v.Name); ok {
			if name := strings.TrimSpace(pduToString(&v)); name != "" {
				locPortNames[strconv.Itoa(pNum)] = name
			}
		}
		return nil
	})
	_ = walker.Walk(".1.0.8802.1.1.2.1.3.7.1.4", func(v gosnmp.SnmpPDU) error { // lldpLocPortDesc
		if pNum, ok := lastOIDInt(v.Name); ok {
			key := strconv.Itoa(pNum)
			if locPortNames[key] == "" {
				if name := strings.TrimSpace(pduToString(&v)); name != "" {
					locPortNames[key] = name
				}
			}
		}
		return nil
	})

	type lldpRec struct {
		localPortNum string
		chassisID    string
		remPortID    string
		sysName      string
		sysDesc      string
		manIP        string
	}
	recs := make(map[string]*lldpRec)
	getRec := func(key string) *lldpRec {
		r, ok := recs[key]
		if !ok {
			parts := strings.Split(key, ".")
			lp := ""
			if len(parts) >= 2 {
				lp = parts[1]
			}
			r = &lldpRec{localPortNum: lp}
			recs[key] = r
		}
		return r
	}

	_ = walker.Walk(oidLLDPRemTable, func(variable gosnmp.SnmpPDU) error {
		name := mib.OIDToName(variable.Name)
		a := strings.SplitN(name, ".", 2)
		if len(a) == 2 {
			switch a[0] {
			case "lldpRemChassisId":
				getRec(a[1]).chassisID = pduToChassisOrMAC(&variable)
				return nil
			case "lldpRemPortId":
				getRec(a[1]).remPortID = strings.TrimSpace(pduToString(&variable))
				return nil
			case "lldpRemSysName":
				getRec(a[1]).sysName = strings.TrimSpace(pduToString(&variable))
				return nil
			case "lldpRemSysDesc":
				getRec(a[1]).sysDesc = strings.TrimSpace(pduToString(&variable))
				return nil
			case "lldpRemManAddrIfId", "lldpRemManAddrOID", "lldpRemManAddrIfSubtype":
				if prefix, ip := extractLLDPManAddr(a[1]); prefix != "" && ip != "" {
					if r := getRec(prefix); r.manIP == "" {
						r.manIP = ip
					}
				}
				return nil
			}
		}

		// Numeric OID fallback for mock/unloaded MIB environments:
		// .1.0.8802.1.1.2.1.4.1.1.<col>.<timeMark>.<localPortNum>.<remIndex>
		oid := normalizeOID(variable.Name)
		if strings.HasPrefix(oid, ".1.0.8802.1.1.2.1.4.1.1.") {
			rest := strings.TrimPrefix(oid, ".1.0.8802.1.1.2.1.4.1.1.")
			parts := strings.SplitN(rest, ".", 2)
			if len(parts) == 2 {
				switch parts[0] {
				case "5": // lldpRemChassisId
					getRec(parts[1]).chassisID = pduToChassisOrMAC(&variable)
				case "7": // lldpRemPortId
					getRec(parts[1]).remPortID = strings.TrimSpace(pduToString(&variable))
				case "9": // lldpRemSysName
					getRec(parts[1]).sysName = strings.TrimSpace(pduToString(&variable))
				case "10": // lldpRemSysDesc
					getRec(parts[1]).sysDesc = strings.TrimSpace(pduToString(&variable))
				}
			}
		} else if strings.HasPrefix(oid, ".1.0.8802.1.1.2.1.4.2.1.") {
			// lldpRemManAddrTable: .1.0.8802.1.1.2.1.4.2.1.<col>.<timeMark>.<localPort>.<remIdx>.<subtype>.<len>.<addr...>
			rest := strings.TrimPrefix(oid, ".1.0.8802.1.1.2.1.4.2.1.")
			parts := strings.SplitN(rest, ".", 2)
			if len(parts) == 2 {
				if prefix, ip := extractLLDPManAddr(parts[1]); prefix != "" && ip != "" {
					if r := getRec(prefix); r.manIP == "" {
						r.manIP = ip
					}
				}
			}
		}
		return nil
	})

	for _, r := range recs {
		dstRef := firstNonEmpty(r.chassisID, r.manIP, r.sysName)
		if dstRef == "" {
			continue
		}
		meta := map[string]string{}
		if r.sysName != "" {
			meta["sys_name"] = r.sysName
		}
		if r.manIP != "" {
			meta["man_ip"] = r.manIP
		}
		if r.chassisID != "" {
			meta["chassis_id"] = r.chassisID
		}
		localPort := r.localPortNum
		if mapped := locPortNames[r.localPortNum]; mapped != "" {
			localPort = mapped
		}
		col.Evidences = append(col.Evidences, TopologyEvidence{
			Layer:      LayerL2Physical,
			Source:     SourceLLDPUnidir,
			SrcDevice:  srcRef,
			SrcPort:    localPort,
			DstDevice:  dstRef,
			DstPort:    r.remPortID,
			Direction:  "a_to_b",
			BaseScore:  DefaultBaseScore(SourceLLDPUnidir),
			ObservedAt: now,
			TTLSeconds: 3600,
			Metadata:   meta,
		})

		// Keep candidate unregistered network info for UI display if unresolved later
		rn := &datastore.NetworkEnt{
			Name:         r.sysName,
			IP:           r.manIP,
			SystemID:     r.chassisID,
			Descr:        r.sysDesc,
			SnmpMode:     nw.SnmpMode,
			Community:    nw.Community,
			SnmpUser:     nw.EffectiveSnmpUser(),
			SnmpPassword: nw.EffectiveSnmpPassword(),
			Password:     nw.Password,
			User:         nw.User,
			HPorts:       nw.HPorts,
			Ports:        []datastore.PortEnt{},
			X:            nw.X,
			Y:            nw.Y + nw.H,
		}
		col.UnregisteredNets = append(col.UnregisteredNets, rn)
	}
}

func (col *SwitchSNMPCollection) collectCDPEvidence(walker SNMPWalker, srcRef string, now int64) {
	type cdpRec struct {
		localIfIndex string
		deviceID     string
		address      string
		devicePort   string
		platform     string
	}
	recs := make(map[string]*cdpRec)
	getRec := func(key string) *cdpRec {
		r, ok := recs[key]
		if !ok {
			parts := strings.Split(key, ".")
			r = &cdpRec{localIfIndex: parts[0]}
			recs[key] = r
		}
		return r
	}

	_ = walker.Walk(oidCDPCacheEntry, func(variable gosnmp.SnmpPDU) error {
		oid := normalizeOID(variable.Name)
		rest := trimOIDPrefix(oid, oidCDPCacheEntry)
		parts := strings.SplitN(rest, ".", 2)
		if len(parts) != 2 {
			return nil
		}
		colNum, key := parts[0], parts[1]
		if len(strings.Split(key, ".")) < 2 {
			return nil
		}
		r := getRec(key)
		switch colNum {
		case "4": // cdpCacheAddress
			r.address = pduToIPString(&variable)
		case "6": // cdpCacheDeviceId
			r.deviceID = strings.TrimSpace(pduToString(&variable))
		case "7": // cdpCacheDevicePort
			r.devicePort = strings.TrimSpace(pduToString(&variable))
		case "8": // cdpCachePlatform
			r.platform = strings.TrimSpace(pduToString(&variable))
		}
		return nil
	})

	for _, r := range recs {
		dstRef := firstNonEmpty(r.address, r.deviceID)
		if dstRef == "" {
			continue
		}
		meta := map[string]string{}
		if r.deviceID != "" {
			meta["device_id"] = r.deviceID
		}
		if r.address != "" {
			meta["ip"] = r.address
		}
		if r.platform != "" {
			meta["platform"] = r.platform
		}
		col.Evidences = append(col.Evidences, TopologyEvidence{
			Layer:      LayerL2Physical,
			Source:     SourceCDPUnidir,
			SrcDevice:  srcRef,
			SrcPort:    r.localIfIndex,
			DstDevice:  dstRef,
			DstPort:    r.devicePort,
			Direction:  "a_to_b",
			BaseScore:  DefaultBaseScore(SourceCDPUnidir),
			ObservedAt: now,
			TTLSeconds: 3600,
			Metadata:   meta,
		})
	}
}

func (col *SwitchSNMPCollection) collectSTPEvidence(walker SNMPWalker, nw *datastore.NetworkEnt, srcRef string, now int64) {
	_ = walker.Walk(oidDot1dStpPortDesigBridge, func(variable gosnmp.SnmpPDU) error {
		portNum, ok := lastOIDInt(variable.Name)
		if !ok {
			return nil
		}
		ifIndex := portNum
		if mapped, exists := col.PortToIfIndex[portNum]; exists {
			ifIndex = mapped
		}
		mac := pduToBridgeIDMAC(&variable)
		if mac == "" || normalizeMAC(mac) == normalizeMAC(nw.SystemID) {
			return nil
		}
		col.Evidences = append(col.Evidences, TopologyEvidence{
			Layer:      LayerL2Physical,
			Source:     SourceSTP,
			SrcDevice:  srcRef,
			SrcPort:    strconv.Itoa(ifIndex),
			DstDevice:  normalizeMAC(mac),
			Direction:  "a_to_b",
			BaseScore:  DefaultBaseScore(SourceSTP),
			ObservedAt: now,
			TTLSeconds: 3600,
			Metadata:   map[string]string{"designated_bridge": normalizeMAC(mac)},
		})
		return nil
	})
}

// =============================================================================
// OID & PDU Parsing Helpers
// =============================================================================

func normalizeOID(oid string) string {
	if oid == "" {
		return ""
	}
	if !strings.HasPrefix(oid, ".") {
		return "." + oid
	}
	return oid
}

func trimOIDPrefix(oid, prefix string) string {
	oid = normalizeOID(oid)
	prefix = normalizeOID(prefix)
	if !strings.HasPrefix(oid, prefix+".") {
		return ""
	}
	return strings.TrimPrefix(oid, prefix+".")
}

func lastOIDInt(oid string) (int, bool) {
	parts := strings.Split(oid, ".")
	if len(parts) == 0 {
		return 0, false
	}
	v, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return 0, false
	}
	return v, true
}

func pduToString(v *gosnmp.SnmpPDU) string {
	if v == nil || v.Value == nil {
		return ""
	}
	switch val := v.Value.(type) {
	case string:
		return val
	case []byte:
		return string(val)
	default:
		return fmt.Sprintf("%v", val)
	}
}

func pduToMAC(v *gosnmp.SnmpPDU) string {
	if v == nil || v.Value == nil {
		return ""
	}
	switch val := v.Value.(type) {
	case []byte:
		if len(val) == 6 {
			return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", val[0], val[1], val[2], val[3], val[4], val[5])
		}
		if isValidMACSyntax(string(val)) {
			return normalizeMAC(string(val))
		}
	case string:
		if len(val) == 6 && !isValidMACSyntax(val) {
			b := []byte(val)
			return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", b[0], b[1], b[2], b[3], b[4], b[5])
		}
		if isValidMACSyntax(val) {
			return normalizeMAC(val)
		}
	}
	return ""
}

func pduToChassisOrMAC(v *gosnmp.SnmpPDU) string {
	if mac := pduToMAC(v); mac != "" {
		return mac
	}
	return strings.TrimSpace(pduToString(v))
}

func pduToBridgeIDMAC(v *gosnmp.SnmpPDU) string {
	if v == nil || v.Value == nil {
		return ""
	}
	var b []byte
	switch val := v.Value.(type) {
	case []byte:
		b = val
	case string:
		if isValidMACSyntax(val) {
			return normalizeMAC(val)
		}
		b = []byte(val)
	default:
		return ""
	}
	if len(b) >= 8 {
		return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", b[2], b[3], b[4], b[5], b[6], b[7])
	}
	if len(b) == 6 {
		return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", b[0], b[1], b[2], b[3], b[4], b[5])
	}
	return ""
}

func pduToIPString(v *gosnmp.SnmpPDU) string {
	if v == nil || v.Value == nil {
		return ""
	}
	switch val := v.Value.(type) {
	case []byte:
		if len(val) == 4 || len(val) == 16 {
			return net.IP(val).String()
		}
		if ip := net.ParseIP(strings.TrimSpace(string(val))); ip != nil {
			return ip.String()
		}
	case string:
		if ip := net.ParseIP(strings.TrimSpace(val)); ip != nil {
			return ip.String()
		}
		if len(val) == 4 || len(val) == 16 {
			return net.IP([]byte(val)).String()
		}
	}
	return ""
}

// parseInetAddressSuffix decodes SNMP InetAddressType.Len.Octets... (IPv4=1, IPv6=2).
func parseInetAddressSuffix(suffix string) (string, bool) {
	parts := strings.Split(suffix, ".")
	if len(parts) < 3 {
		return "", false
	}
	addrType, err := strconv.Atoi(parts[0])
	if err != nil {
		return "", false
	}
	// Handle both explicit-length encoding (type.len.b0...bn) and fixed-length (type.b0...bn)
	if addrType == 1 {
		if len(parts) >= 6 && parts[1] == "4" {
			return strings.Join(parts[2:6], "."), false
		}
		if len(parts) == 5 {
			return strings.Join(parts[1:5], "."), false
		}
	} else if addrType == 2 {
		var octets []string
		if len(parts) >= 18 && parts[1] == "16" {
			octets = parts[2:18]
		} else if len(parts) == 17 {
			octets = parts[1:17]
		}
		if len(octets) == 16 {
			ipBytes := make([]byte, 16)
			for i, s := range octets {
				n, err := strconv.Atoi(s)
				if err != nil || n < 0 || n > 255 {
					return "", false
				}
				ipBytes[i] = byte(n)
			}
			return net.IP(ipBytes).String(), true
		}
	}
	return "", false
}

// extractLLDPManAddr extracts the remote table index prefix and IPv4/IPv6 management address.
func extractLLDPManAddr(indexSuffix string) (string, string) {
	b := strings.Split(indexSuffix, ".")
	for i := 0; i < len(b); i++ {
		if b[i] == "1" && i+5 < len(b) && b[i+1] == "4" {
			ip := strings.Join(b[i+2:i+6], ".")
			return strings.Join(b[:i], "."), ip
		}
		if b[i] == "2" && i+17 < len(b) && b[i+1] == "16" {
			ipStr, _ := parseInetAddressSuffix(strings.Join(b[i:i+18], "."))
			return strings.Join(b[:i], "."), ipStr
		}
	}
	return "", ""
}

// extractInetCidrRouteNextHop parses the trailing next-hop InetAddress from an inetCidrRouteTable OID suffix.
func extractInetCidrRouteNextHop(suffix string) string {
	parts := strings.Split(suffix, ".")
	// Walk from the start: destType(0), destLen(1), dest(destLen), pfxLen, policyLen, policy(policyLen), nhType, nhLen, nh...
	if len(parts) < 8 {
		return ""
	}
	pos := 0
	destLen, err := strconv.Atoi(parts[pos+1])
	if err != nil || destLen < 0 {
		return ""
	}
	pos += 2 + destLen // now at pfxLen
	if pos+1 >= len(parts) {
		return ""
	}
	pos++ // skip pfxLen -> now at policy OID sub-id length
	policyLen, err := strconv.Atoi(parts[pos])
	if err != nil || policyLen < 0 {
		return ""
	}
	pos += 1 + policyLen // now at nextHopType
	if pos >= len(parts) {
		return ""
	}
	nhIP, _ := parseInetAddressSuffix(strings.Join(parts[pos:], "."))
	return normalizeRoutableIP(nhIP)
}

func parseLLDPBridgeRouterCaps(val any) (hasBridge, hasRouter bool) {
	var b []byte
	switch v := val.(type) {
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return false, false
	}
	if len(b) == 0 {
		return false, false
	}
	octet := b[0]
	return octet&0x20 != 0, octet&0x08 != 0
}

func inferRoleFromLLDPCaps(val any) DeviceRole {
	var b []byte
	switch v := val.(type) {
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return RoleUnknown
	}
	if len(b) == 0 {
		return RoleUnknown
	}
	// RFC 4188 / IEEE 802.1AB BITS encoding (MSB first in octet 0):
	// bit 0: other (0x80), bit 1: repeater (0x40), bit 2: bridge (0x20),
	// bit 3: wlanAccessPoint (0x10), bit 4: router (0x08), bit 7: stationOnly (0x01)
	octet := b[0]
	if octet&0x20 != 0 {
		// Bridge (including L3 switches with both bridge+router bits) stays switch in L2 fabric
		return RoleAccessSwitch
	}
	if octet&0x08 != 0 {
		return RoleGatewayRouter
	}
	if octet&0x10 != 0 {
		return RoleWirelessAP
	}
	if octet&0x01 != 0 {
		return RoleClient
	}
	return RoleUnknown
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
