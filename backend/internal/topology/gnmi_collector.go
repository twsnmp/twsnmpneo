package topology

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	gnmiapi "github.com/openconfig/gnmic/pkg/api"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

const (
	ocPathLLDP             = "/lldp"
	ocPathLLDPLegacy       = "/lldp/interfaces/interface/neighbors"
	ocPathInterfaces       = "/interfaces"
	ocPathInterfacesLegacy = "/interfaces/interface"
	ocPathNetworkInstances = "/network-instances"
	ocPathNetworkInstLeg   = "/network-instances/network-instance"
)

// GNMIGetter abstracts OpenConfig gNMI JSON_IETF Get requests for production and unit tests.
type GNMIGetter interface {
	GetJSON(ctx context.Context, path string) ([]byte, error)
}

type openConfigGNMIGetter struct {
	node     *datastore.NodeEnt
	encoding string
	client   interface {
		Get(context.Context, ...any) (any, error)
	}
}

func newOpenConfigGNMIGetter(node *datastore.NodeEnt) *openConfigGNMIGetter {
	enc := "json_ietf"
	if node != nil && node.GNMIEncoding != "" {
		enc = node.GNMIEncoding
	}
	return &openConfigGNMIGetter{node: node, encoding: enc}
}

func (g *openConfigGNMIGetter) GetJSON(ctx context.Context, path string) ([]byte, error) {
	if g.node == nil || strings.TrimSpace(g.node.IP) == "" {
		return nil, fmt.Errorf("gnmi node IP is empty")
	}
	port := g.node.GNMIPort
	if port == "" {
		port = "57400"
	}
	target := net.JoinHostPort(g.node.IP, port)
	client, err := gnmiapi.NewTarget(
		gnmiapi.Name(g.node.Name),
		gnmiapi.Address(target),
		gnmiapi.Username(g.node.GNMIUser),
		gnmiapi.Password(g.node.GNMIPassword),
		gnmiapi.SkipVerify(true),
		gnmiapi.Timeout(10*time.Second),
	)
	if err != nil {
		return nil, err
	}
	if err := client.CreateGNMIClient(ctx); err != nil {
		_ = client.Close()
		return nil, err
	}
	defer client.Close()

	req, err := gnmiapi.NewGetRequest(gnmiapi.Path(path), gnmiapi.Encoding(g.encoding))
	if err != nil {
		return nil, err
	}
	resp, err := client.Get(ctx, req)
	if err != nil {
		return nil, err
	}
	for _, not := range resp.GetNotification() {
		for _, u := range not.GetUpdate() {
			if raw := u.GetVal().GetJsonIetfVal(); len(raw) > 0 {
				return raw, nil
			}
			if raw := u.GetVal().GetJsonVal(); len(raw) > 0 {
				return raw, nil
			}
		}
	}
	return nil, fmt.Errorf("gnmi response contained no json payload for path %s", path)
}

func isFatalGNMIError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, pat := range []string{
		"unauthenticated",
		"permissiondenied",
		"permission denied",
		"unavailable",
		"connection refused",
		"deadline exceeded",
		"context deadline",
		"handshake",
		"tls",
		"no route to host",
		"i/o timeout",
	} {
		if strings.Contains(msg, pat) {
			return true
		}
	}
	return false
}

// CollectGNMITopology gathers structured L2 (LLDP, interfaces, LAGs, VLANs) and L3
// (network-instances BGP/OSPF/VRF) topology data via OpenConfig gNMI.
func CollectGNMITopology(ctx context.Context, getter GNMIGetter, node *datastore.NodeEnt, now int64) (*CollectResult, error) {
	if node == nil {
		return nil, fmt.Errorf("node is nil")
	}
	if now <= 0 {
		now = time.Now().UnixNano()
	}

	srcRef := node.ID
	if srcRef == "" {
		srcRef = node.IP
	}
	res := &CollectResult{}

	localIPs := make(map[string]bool)
	if norm := normalizeRoutableIP(node.IP); norm != "" {
		localIPs[norm] = true
	}

	// Production path: reuse a single gNMI connection and check Capabilities so wrong
	// credentials / port / TLS errors fail fast and surface in diagnostics.
	if getter == nil {
		return collectGNMILive(ctx, node, srcRef, localIPs, now)
	}

	var lastErr error
	gotAny := false
	tryPaths := func(paths ...string) ([]byte, error) {
		var err error
		for _, p := range paths {
			raw, e := getter.GetJSON(ctx, p)
			if e == nil && len(raw) > 0 {
				return raw, nil
			}
			if e != nil {
				err = e
				if isFatalGNMIError(e) {
					return nil, e
				}
			}
		}
		return nil, err
	}

	// 1. openconfig-interfaces (Identity: IPs/MACs + LAG bundles + VLANs)
	if raw, err := tryPaths(ocPathInterfaces, ocPathInterfacesLegacy); err != nil {
		lastErr = err
		if isFatalGNMIError(err) {
			return nil, err
		}
	} else if len(raw) > 0 {
		gotAny = true
		id, lags, vlans := ParseOpenConfigInterfaces(srcRef, node.ID, "", raw)
		if node.IP != "" {
			id.IPs = append(id.IPs, node.IP)
		}
		if id.SysName == "" {
			id.SysName = node.Name
		}
		for _, ip := range id.IPs {
			if norm := normalizeRoutableIP(ip); norm != "" {
				localIPs[norm] = true
			}
		}
		res.Identities = append(res.Identities, id)
		res.LAGs = append(res.LAGs, lags...)
		res.VLANs = append(res.VLANs, vlans...)
	}

	// 2. openconfig-lldp
	if raw, err := tryPaths(ocPathLLDP, ocPathLLDPLegacy); err != nil {
		lastErr = err
		if isFatalGNMIError(err) {
			return nil, err
		}
	} else if len(raw) > 0 {
		gotAny = true
		evs := ParseOpenConfigLLDP(srcRef, raw, now)
		res.Evidences = append(res.Evidences, evs...)
	}

	// 3. openconfig-network-instance (BGP / OSPF / VRF)
	if raw, err := tryPaths(ocPathNetworkInstances, ocPathNetworkInstLeg); err != nil {
		lastErr = err
		if isFatalGNMIError(err) {
			return nil, err
		}
	} else if len(raw) > 0 {
		gotAny = true
		evs := ParseOpenConfigNetworkInstances(srcRef, localIPs, raw, now)
		res.Evidences = append(res.Evidences, evs...)
	}

	if !gotAny && lastErr != nil {
		return nil, lastErr
	}
	return res, nil
}

func collectGNMILive(ctx context.Context, node *datastore.NodeEnt, srcRef string, localIPs map[string]bool, now int64) (*CollectResult, error) {
	if strings.TrimSpace(node.IP) == "" {
		return nil, fmt.Errorf("gnmi node IP is empty")
	}
	port := strings.TrimSpace(node.GNMIPort)
	if port == "" {
		port = "57400"
	}
	enc := strings.TrimSpace(node.GNMIEncoding)
	if enc == "" {
		enc = "json_ietf"
	}
	addr := net.JoinHostPort(node.IP, port)
	client, err := gnmiapi.NewTarget(
		gnmiapi.Name(node.Name),
		gnmiapi.Address(addr),
		gnmiapi.Username(node.GNMIUser),
		gnmiapi.Password(node.GNMIPassword),
		gnmiapi.SkipVerify(true),
		gnmiapi.Timeout(10*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("gnmi %s: %w", addr, err)
	}
	if err := client.CreateGNMIClient(ctx); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("gnmi %s: %w", addr, err)
	}
	defer client.Close()

	hasLLDP, hasInterfaces, hasNetInst := true, true, true
	var lastErr error
	capResp, capErr := client.Capabilities(ctx)
	if capErr != nil {
		lastErr = capErr
		if isFatalGNMIError(capErr) {
			return nil, fmt.Errorf("gnmi %s: %w", addr, capErr)
		}
	} else if capResp != nil && len(capResp.GetSupportedModels()) > 0 {
		hasLLDP, hasInterfaces, hasNetInst = false, false, false
		for _, m := range capResp.GetSupportedModels() {
			mn := strings.ToLower(m.GetName())
			if strings.Contains(mn, "openconfig-lldp") {
				hasLLDP = true
			}
			if strings.Contains(mn, "openconfig-interfaces") {
				hasInterfaces = true
			}
			if strings.Contains(mn, "openconfig-network-instance") {
				hasNetInst = true
			}
		}
	}

	fetchJSON := func(paths ...string) ([]byte, error) {
		var err error
		for _, p := range paths {
			req, rErr := gnmiapi.NewGetRequest(gnmiapi.Path(p), gnmiapi.Encoding(enc))
			if rErr != nil {
				err = rErr
				continue
			}
			resp, gErr := client.Get(ctx, req)
			if gErr != nil {
				err = gErr
				if isFatalGNMIError(gErr) {
					return nil, gErr
				}
				continue
			}
			for _, not := range resp.GetNotification() {
				for _, u := range not.GetUpdate() {
					if raw := u.GetVal().GetJsonIetfVal(); len(raw) > 0 {
						return raw, nil
					}
					if raw := u.GetVal().GetJsonVal(); len(raw) > 0 {
						return raw, nil
					}
				}
			}
		}
		return nil, err
	}

	res := &CollectResult{}
	gotAny := false

	if hasInterfaces {
		raw, err := fetchJSON(ocPathInterfaces, ocPathInterfacesLegacy)
		if err != nil {
			lastErr = err
			if isFatalGNMIError(err) {
				return nil, fmt.Errorf("gnmi %s: %w", addr, err)
			}
		} else if len(raw) > 0 {
			gotAny = true
			netID := ""
			nodeID := node.ID
			if strings.HasPrefix(node.ID, "NET:") {
				netID = strings.TrimPrefix(node.ID, "NET:")
				nodeID = ""
			}
			id, lags, vlans := ParseOpenConfigInterfaces(srcRef, nodeID, netID, raw)
			if node.IP != "" {
				id.IPs = append(id.IPs, node.IP)
			}
			if id.SysName == "" {
				id.SysName = node.Name
			}
			for _, ip := range id.IPs {
				if norm := normalizeRoutableIP(ip); norm != "" {
					localIPs[norm] = true
				}
			}
			res.Identities = append(res.Identities, id)
			res.LAGs = append(res.LAGs, lags...)
			res.VLANs = append(res.VLANs, vlans...)
		}
	}

	if hasLLDP {
		raw, err := fetchJSON(ocPathLLDP, ocPathLLDPLegacy)
		if err != nil {
			lastErr = err
			if isFatalGNMIError(err) {
				return nil, fmt.Errorf("gnmi %s: %w", addr, err)
			}
		} else if len(raw) > 0 {
			gotAny = true
			res.Evidences = append(res.Evidences, ParseOpenConfigLLDP(srcRef, raw, now)...)
		}
	}

	if hasNetInst {
		raw, err := fetchJSON(ocPathNetworkInstances, ocPathNetworkInstLeg)
		if err != nil {
			lastErr = err
			if isFatalGNMIError(err) {
				return nil, fmt.Errorf("gnmi %s: %w", addr, err)
			}
		} else if len(raw) > 0 {
			gotAny = true
			res.Evidences = append(res.Evidences, ParseOpenConfigNetworkInstances(srcRef, localIPs, raw, now)...)
		}
	}

	if !gotAny && lastErr != nil {
		return nil, fmt.Errorf("gnmi %s: %w", addr, lastErr)
	}
	return res, nil
}

// ParseOpenConfigLLDP parses OpenConfig LLDP neighbor JSON into high-confidence L2 evidences.
func ParseOpenConfigLLDP(srcRef string, rawJSON []byte, now int64) []TopologyEvidence {
	var root any
	if err := json.Unmarshal(rawJSON, &root); err != nil {
		return nil
	}

	// Support wrapped {"openconfig-lldp:lldp": {"interfaces": {"interface": [...]}}}
	// or direct {"interfaces": {"interface": [...]}} or direct [{"name":..., "neighbors":...}]
	ifaces := extractOpenConfigList(root, "interface", "openconfig-lldp:interface")
	var out []TopologyEvidence

	for _, item := range ifaces {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		localPort := ocString(m, "name")
		neighbors := extractOpenConfigList(m, "neighbor", "openconfig-lldp:neighbor")
		for _, nbItem := range neighbors {
			nbMap, ok := nbItem.(map[string]any)
			if !ok {
				continue
			}
			state := ocMap(nbMap, "state", "openconfig-lldp:state")
			if state == nil {
				state = nbMap
			}
			chassisID := ocString(state, "chassis-id")
			sysName := ocString(state, "system-name")
			remPort := ocString(state, "port-id")
			manAddr := ocString(state, "management-address")

			dstRef := firstNonEmpty(chassisID, manAddr, sysName)
			if dstRef == "" {
				continue
			}
			meta := map[string]string{"collector": "gnmi_openconfig"}
			if sysName != "" {
				meta["sys_name"] = sysName
			}
			if manAddr != "" {
				meta["man_ip"] = manAddr
			}
			if chassisID != "" {
				meta["chassis_id"] = chassisID
			}
			out = append(out, TopologyEvidence{
				Layer:      LayerL2Physical,
				Source:     SourceGNMILLDP,
				SrcDevice:  srcRef,
				SrcPort:    localPort,
				DstDevice:  dstRef,
				DstPort:    remPort,
				Direction:  "a_to_b",
				BaseScore:  DefaultBaseScore(SourceGNMILLDP),
				ObservedAt: now,
				TTLSeconds: 3600,
				Metadata:   meta,
			})
		}
	}
	return out
}

// ParseOpenConfigInterfaces extracts device IPs, physical MACs, LAG bundle memberships, and VLANs.
func ParseOpenConfigInterfaces(srcRef, nodeID, networkID string, rawJSON []byte) (DeviceIdentity, []LAGBundle, []VLANMembership) {
	id := DeviceIdentity{
		HintEntityID: srcRef,
		NodeID:       nodeID,
		NetworkID:    networkID,
		Attributes:   map[string]string{"collector": "gnmi_openconfig"},
	}

	var root any
	if err := json.Unmarshal(rawJSON, &root); err != nil {
		return id, nil, nil
	}

	ifaces := extractOpenConfigList(root, "interface", "openconfig-interfaces:interface")
	lagMembersByAgg := make(map[string][]LAGMemberPort)
	var vlans []VLANMembership

	for _, item := range ifaces {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		ifName := ocString(m, "name")
		eth := ocMap(m, "openconfig-if-ethernet:ethernet", "ethernet")
		if eth != nil {
			ethState := ocMap(eth, "state")
			ethCfg := ocMap(eth, "config")
			mac := firstNonEmpty(ocString(ethState, "mac-address"), ocString(ethState, "hw-mac-address"))
			if isValidPhysicalMAC(mac) {
				id.MACs = append(id.MACs, normalizeMAC(mac))
			}
			aggID := firstNonEmpty(ocString(ethState, "openconfig-if-aggregate:aggregate-id"), ocString(ethState, "aggregate-id"), ocString(ethCfg, "openconfig-if-aggregate:aggregate-id"), ocString(ethCfg, "aggregate-id"))
			if aggID != "" && ifName != "" {
				lagMembersByAgg[aggID] = append(lagMembersByAgg[aggID], LAGMemberPort{
					PortID:   ifName,
					PortName: ifName,
				})
			}
			// Switched VLAN membership
			swVlan := ocMap(eth, "openconfig-vlan:switched-vlan", "switched-vlan")
			if swVlan != nil {
				svState := ocMap(swVlan, "state", "config")
				if acc := ocInt(svState, "access-vlan"); acc > 0 {
					id.VLANs = append(id.VLANs, acc)
					vlans = append(vlans, VLANMembership{DeviceID: srcRef, PortID: ifName, VLANID: acc, Tagged: false})
				}
				if rawTrunks, ok := svState["trunk-vlans"].([]any); ok {
					for _, tv := range rawTrunks {
						if vid := parseVLANToken(tv); vid > 0 {
							id.VLANs = append(id.VLANs, vid)
							vlans = append(vlans, VLANMembership{DeviceID: srcRef, PortID: ifName, VLANID: vid, Tagged: true})
						}
					}
				}
			}
		}

		// Subinterfaces -> IPv4 & IPv6 addresses
		subifs := extractOpenConfigList(m, "subinterface", "openconfig-interfaces:subinterface")
		for _, si := range subifs {
			sm, ok := si.(map[string]any)
			if !ok {
				continue
			}
			for _, family := range []string{"openconfig-if-ip:ipv4", "ipv4", "openconfig-if-ip:ipv6", "ipv6"} {
				famMap := ocMap(sm, family)
				if famMap == nil {
					continue
				}
				addrs := extractOpenConfigList(famMap, "address", "openconfig-if-ip:address")
				for _, a := range addrs {
					am, ok := a.(map[string]any)
					if !ok {
						continue
					}
					aState := ocMap(am, "state")
					ip := firstNonEmpty(ocString(am, "ip"), ocString(aState, "ip"))
					if norm := normalizeRoutableIP(ip); norm != "" {
						id.IPs = append(id.IPs, norm)
					}
				}
			}
		}
	}

	var lags []LAGBundle
	for aggName, members := range lagMembersByAgg {
		lags = append(lags, LAGBundle{
			DeviceID:    srcRef,
			AggPortID:   aggName,
			AggPortName: aggName,
			MemberPorts: members,
		})
	}
	return id, lags, vlans
}

// ParseOpenConfigNetworkInstances extracts BGP peers and OSPF neighbors (with VRF context) as L3 evidences.
func ParseOpenConfigNetworkInstances(srcRef string, localIPs map[string]bool, rawJSON []byte, now int64) []TopologyEvidence {
	var root any
	if err := json.Unmarshal(rawJSON, &root); err != nil {
		return nil
	}

	nis := extractOpenConfigList(root, "network-instance", "openconfig-network-instance:network-instance")
	var out []TopologyEvidence

	for _, item := range nis {
		ni, ok := item.(map[string]any)
		if !ok {
			continue
		}
		vrfName := ocString(ni, "name")
		if vrfName == "" {
			vrfName = "default"
		}

		protocols := extractOpenConfigList(ni, "protocol", "openconfig-network-instance:protocol")
		for _, pItem := range protocols {
			pm, ok := pItem.(map[string]any)
			if !ok {
				continue
			}

			// BGP neighbors
			if bgp := ocMap(pm, "bgp", "openconfig-bgp:bgp"); bgp != nil {
				peers := extractOpenConfigList(bgp, "neighbor", "openconfig-bgp:neighbor")
				for _, peer := range peers {
					peerMap, ok := peer.(map[string]any)
					if !ok {
						continue
					}
					st := ocMap(peerMap, "state")
					sessionState := strings.ToUpper(ocString(st, "session-state"))
					if sessionState != "" && sessionState != "ESTABLISHED" {
						continue
					}
					peerIP := normalizeRoutableIP(firstNonEmpty(ocString(peerMap, "neighbor-address"), ocString(st, "neighbor-address")))
					if peerIP == "" || localIPs[peerIP] {
						continue
					}
					meta := map[string]string{"vrf": vrfName, "peer_ip": peerIP, "collector": "gnmi_openconfig"}
					if asn := ocInt(st, "peer-as"); asn > 0 {
						meta["remote_as"] = strconv.Itoa(asn)
					}
					out = append(out, TopologyEvidence{
						Layer:      LayerL3Logical,
						Source:     SourceBGP,
						SrcDevice:  srcRef,
						DstDevice:  peerIP,
						Direction:  "a_to_b",
						BaseScore:  DefaultBaseScore(SourceBGP),
						ObservedAt: now,
						TTLSeconds: 3600,
						Metadata:   meta,
					})
				}
			}

			// OSPF neighbors
			if ospf := ocMap(pm, "ospfv2", "openconfig-ospfv2:ospfv2", "ospfv3"); ospf != nil {
				areas := extractOpenConfigList(ospf, "area", "openconfig-ospfv2:area")
				for _, area := range areas {
					am, ok := area.(map[string]any)
					if !ok {
						continue
					}
					areaID := ocString(am, "identifier")
					nbrs := extractOpenConfigList(am, "neighbor", "openconfig-ospfv2:neighbor")
					for _, nb := range nbrs {
						nbMap, ok := nb.(map[string]any)
						if !ok {
							continue
						}
						st := ocMap(nbMap, "state")
						adjState := strings.ToUpper(ocString(st, "adjacency-state"))
						if adjState != "" && adjState != "FULL" && adjState != "TWO_WAY" {
							continue
						}
						peerIP := normalizeRoutableIP(firstNonEmpty(ocString(st, "address"), ocString(nbMap, "router-id"), ocString(st, "router-id")))
						if peerIP == "" || localIPs[peerIP] {
							continue
						}
						meta := map[string]string{"vrf": vrfName, "peer_ip": peerIP, "collector": "gnmi_openconfig"}
						if areaID != "" {
							meta["area"] = areaID
						}
						if rid := firstNonEmpty(ocString(nbMap, "router-id"), ocString(st, "router-id")); rid != "" {
							meta["router_id"] = rid
						}
						out = append(out, TopologyEvidence{
							Layer:      LayerL3Logical,
							Source:     SourceOSPF,
							SrcDevice:  srcRef,
							DstDevice:  peerIP,
							Direction:  "a_to_b",
							BaseScore:  DefaultBaseScore(SourceOSPF),
							ObservedAt: now,
							TTLSeconds: 3600,
							Metadata:   meta,
						})
					}
				}
			}
		}
	}
	return out
}

// =============================================================================
// OpenConfig JSON Navigation Helpers
// =============================================================================

func extractOpenConfigList(node any, targetKeys ...string) []any {
	if arr, ok := node.([]any); ok {
		return arr
	}
	m, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	for _, tk := range targetKeys {
		if v, exists := m[tk]; exists {
			if arr, ok := v.([]any); ok {
				return arr
			}
		}
	}
	var out []any
	for _, v := range m {
		switch child := v.(type) {
		case map[string]any:
			out = append(out, extractOpenConfigList(child, targetKeys...)...)
		case []any:
			for _, elem := range child {
				if em, ok := elem.(map[string]any); ok {
					out = append(out, extractOpenConfigList(em, targetKeys...)...)
				}
			}
		}
	}
	return out
}

func ocMap(m map[string]any, keys ...string) map[string]any {
	if m == nil {
		return nil
	}
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if sub, ok := v.(map[string]any); ok {
				return sub
			}
		}
	}
	return nil
}

func ocString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		suffix := ":" + key
		for k, val := range m {
			if strings.HasSuffix(k, suffix) && val != nil {
				v = val
				ok = true
				break
			}
		}
	}
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case float64:
		return strconv.FormatInt(int64(s), 10)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func ocInt(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(n))
		return i
	default:
		return 0
	}
}

func parseVLANToken(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(n))
		if err == nil {
			return i
		}
	}
	return 0
}
