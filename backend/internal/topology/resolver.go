package topology

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"sort"
	"strings"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

// EntityResolver deduplicates multihomed devices (L3 switches, routers, servers with multiple NICs)
// using prioritized identity keys: SerialNumber > ChassisID > Unicast IP > Unicast MAC > SysName+Subnet.
type EntityResolver struct {
	identities []DeviceIdentity
	resolved   bool

	devices      []*CanonicalDevice
	byCanonical  map[string]*CanonicalDevice
	byEntityID   map[string]*CanonicalDevice
	bySerial     map[string]*CanonicalDevice
	byChassis    map[string]*CanonicalDevice
	byIP         map[string]*CanonicalDevice
	byMAC        map[string]*CanonicalDevice
	bySysName    map[string][]*CanonicalDevice
	sharedMACs   map[string]bool
	parent       []int
}

// NewEntityResolver creates an empty EntityResolver.
func NewEntityResolver() *EntityResolver {
	return &EntityResolver{}
}

// SeedFromDatastore loads existing NodeEnt and NetworkEnt records as baseline identities.
func (r *EntityResolver) SeedFromDatastore(nodes []*datastore.NodeEnt, networks []*datastore.NetworkEnt) {
	for _, n := range nodes {
		if n == nil || n.ID == "" {
			continue
		}
		id := DeviceIdentity{
			HintEntityID: n.ID,
			NodeID:       n.ID,
			SysName:      n.Name,
			Vendor:       n.Vendor,
		}
		if n.IP != "" {
			id.IPs = []string{n.IP}
		}
		if n.MAC != "" {
			id.MACs = []string{n.MAC}
		}
		r.AddIdentity(id)
	}
	for _, nw := range networks {
		if nw == nil || nw.ID == "" {
			continue
		}
		id := DeviceIdentity{
			HintEntityID: "NET:" + nw.ID,
			NetworkID:    nw.ID,
			NodeID:       nw.NodeID,
			SysName:      nw.Name,
		}
		if nw.IP != "" {
			id.IPs = []string{nw.IP}
		}
		if nw.SystemID != "" {
			id.ChassisIDs = []string{nw.SystemID}
			// Many switches report bridge MAC as SystemID; add as MAC if valid physical unicast MAC.
			if isValidPhysicalMAC(nw.SystemID) {
				id.MACs = []string{nw.SystemID}
			}
		}
		if nw.Unmanaged {
			id.InferredRole = RoleUnmanagedSwitch
		}
		r.AddIdentity(id)
	}
}

// AddIdentity registers an additional observed identity record before Resolve().
func (r *EntityResolver) AddIdentity(id DeviceIdentity) {
	r.identities = append(r.identities, id)
	r.resolved = false
}

func (r *EntityResolver) find(i int) int {
	for r.parent[i] != i {
		r.parent[i] = r.parent[r.parent[i]]
		i = r.parent[i]
	}
	return i
}

func (r *EntityResolver) union(a, b int) {
	ra, rb := r.find(a), r.find(b)
	if ra != rb {
		if ra < rb {
			r.parent[rb] = ra
		} else {
			r.parent[ra] = rb
		}
	}
}

// Resolve merges all registered identities into deduplicated CanonicalDevice instances.
func (r *EntityResolver) Resolve() []*CanonicalDevice {
	n := len(r.identities)
	r.parent = make([]int, n)
	for i := range r.parent {
		r.parent[i] = i
	}

	// Track first index seen for each strong key
	entityIdx := make(map[string]int, n)
	serialIdx := make(map[string]int)
	chassisIdx := make(map[string]int)
	ipIdx := make(map[string]int)
	macIdx := make(map[string]int)

	// Priority 0: Explicit entity ID / NodeID / NetworkID references
	for i, id := range r.identities {
		keys := make([]string, 0, 3)
		if id.HintEntityID != "" {
			keys = append(keys, id.HintEntityID)
		}
		if id.NodeID != "" {
			keys = append(keys, id.NodeID)
		}
		if id.NetworkID != "" {
			keys = append(keys, "NET:"+id.NetworkID)
		}
		for _, k := range keys {
			if prev, ok := entityIdx[k]; ok {
				r.union(prev, i)
			} else {
				entityIdx[k] = i
			}
		}
	}

	// Priority 1: ENTITY-MIB Serial Numbers
	for i, id := range r.identities {
		for _, raw := range id.SerialNumbers {
			sn := normalizeSerial(raw)
			if sn == "" {
				continue
			}
			if prev, ok := serialIdx[sn]; ok {
				r.union(prev, i)
			} else {
				serialIdx[sn] = i
			}
		}
	}

	// Detect shared/cloned MACs (e.g., Cisco vIOS-L2 dummy bridge MAC CC:CC:00:00:00:02)
	// appearing across distinct devices with disjoint IP sets so they never cross-merge.
	r.sharedMACs = detectSharedMACs(r.identities)

	// Priority 2: LLDP / Bridge Chassis IDs
	for i, id := range r.identities {
		for _, raw := range id.ChassisIDs {
			cid := normalizeChassisID(raw)
			if cid == "" || r.sharedMACs[normalizeMAC(raw)] {
				continue
			}
			if prev, ok := chassisIdx[cid]; ok {
				r.union(prev, i)
			} else {
				chassisIdx[cid] = i
			}
		}
	}

	// Priority 3: Unicast Non-Link-Local IP Addresses
	for i, id := range r.identities {
		for _, raw := range id.IPs {
			ip := normalizeRoutableIP(raw)
			if ip == "" {
				continue
			}
			if prev, ok := ipIdx[ip]; ok {
				r.union(prev, i)
			} else {
				ipIdx[ip] = i
			}
		}
	}

	// Priority 4: Unicast Physical MAC Addresses (excluding VRRP/HSRP/GLBP & shared virtual bridge MACs)
	for i, id := range r.identities {
		for _, raw := range id.MACs {
			if !isValidPhysicalMAC(raw) {
				continue
			}
			mac := normalizeMAC(raw)
			if r.sharedMACs[mac] {
				continue
			}
			if prev, ok := macIdx[mac]; ok {
				r.union(prev, i)
			} else {
				macIdx[mac] = i
			}
		}
	}

	// Priority 5: Normalized SysName + Shared Subnet (or missing IP on one side)
	type sysNameEntry struct {
		idx     int
		subnets map[string]bool
	}
	sysNameGroups := make(map[string][]sysNameEntry)
	for i, id := range r.identities {
		sn := normalizeSysName(id.SysName)
		if sn == "" {
			continue
		}
		subs := extractSubnets(id.IPs)
		for _, prev := range sysNameGroups[sn] {
			if len(subs) == 0 || len(prev.subnets) == 0 || hasCommonKey(subs, prev.subnets) {
				r.union(prev.idx, i)
				break
			}
		}
		sysNameGroups[sn] = append(sysNameGroups[sn], sysNameEntry{idx: i, subnets: subs})
	}

	// Build merged CanonicalDevice per connected component
	groups := make(map[int][]int)
	var roots []int
	for i := 0; i < n; i++ {
		root := r.find(i)
		if _, exists := groups[root]; !exists {
			roots = append(roots, root)
		}
		groups[root] = append(groups[root], i)
	}
	sort.Ints(roots)

	r.devices = make([]*CanonicalDevice, 0, len(roots))
	r.byCanonical = make(map[string]*CanonicalDevice, len(roots))
	r.byEntityID = make(map[string]*CanonicalDevice)
	r.bySerial = make(map[string]*CanonicalDevice)
	r.byChassis = make(map[string]*CanonicalDevice)
	r.byIP = make(map[string]*CanonicalDevice)
	r.byMAC = make(map[string]*CanonicalDevice)
	r.bySysName = make(map[string][]*CanonicalDevice)

	for _, root := range roots {
		dev := mergeIdentities(r.identities, groups[root])
		r.devices = append(r.devices, dev)
		r.byCanonical[dev.ID] = dev

		for _, idx := range groups[root] {
			id := r.identities[idx]
			if id.HintEntityID != "" {
				r.byEntityID[id.HintEntityID] = dev
			}
			if id.NodeID != "" {
				r.byEntityID[id.NodeID] = dev
			}
			if id.NetworkID != "" {
				r.byEntityID["NET:"+id.NetworkID] = dev
			}
		}
		for _, sn := range dev.SerialNumbers {
			r.bySerial[sn] = dev
		}
		for _, cid := range dev.ChassisIDs {
			r.byChassis[cid] = dev
		}
		for _, ip := range dev.IPs {
			r.byIP[ip] = dev
		}
		for _, mac := range dev.MACs {
			r.byMAC[mac] = dev
		}
		if normName := normalizeSysName(dev.SysName); normName != "" {
			r.bySysName[normName] = append(r.bySysName[normName], dev)
		}
	}

	r.resolved = true
	return r.devices
}

func (r *EntityResolver) ensureResolved() {
	if !r.resolved {
		r.Resolve()
	}
}

// Devices returns all resolved CanonicalDevices.
func (r *EntityResolver) Devices() []*CanonicalDevice {
	r.ensureResolved()
	return r.devices
}

// LookupByCanonicalID returns the CanonicalDevice for a canonical ID.
func (r *EntityResolver) LookupByCanonicalID(id string) *CanonicalDevice {
	r.ensureResolved()
	return r.byCanonical[id]
}

// LookupByEntityID returns the CanonicalDevice for a NodeEnt.ID or "NET:<NetworkEnt.ID>".
func (r *EntityResolver) LookupByEntityID(entityID string) *CanonicalDevice {
	r.ensureResolved()
	if dev, ok := r.byEntityID[entityID]; ok {
		return dev
	}
	if dev, ok := r.byCanonical[entityID]; ok {
		return dev
	}
	return nil
}

// LookupByIP resolves a device by any of its IPv4/IPv6 addresses.
func (r *EntityResolver) LookupByIP(ip string) *CanonicalDevice {
	r.ensureResolved()
	norm := normalizeRoutableIP(ip)
	if norm == "" {
		return nil
	}
	return r.byIP[norm]
}

// LookupByMAC resolves a device by any of its physical MAC addresses.
func (r *EntityResolver) LookupByMAC(mac string) *CanonicalDevice {
	r.ensureResolved()
	if !isValidPhysicalMAC(mac) {
		return nil
	}
	return r.byMAC[normalizeMAC(mac)]
}

// LookupByChassisID resolves a device by its LLDP/Bridge chassis ID.
func (r *EntityResolver) LookupByChassisID(cid string) *CanonicalDevice {
	r.ensureResolved()
	norm := normalizeChassisID(cid)
	if norm == "" {
		return nil
	}
	if dev, ok := r.byChassis[norm]; ok {
		return dev
	}
	// Fallback: chassis ID may be a MAC address matching a known interface MAC.
	if isValidPhysicalMAC(cid) {
		return r.byMAC[normalizeMAC(cid)]
	}
	return nil
}

// LookupBySerial resolves a device by its ENTITY-MIB serial number.
func (r *EntityResolver) LookupBySerial(serial string) *CanonicalDevice {
	r.ensureResolved()
	norm := normalizeSerial(serial)
	if norm == "" {
		return nil
	}
	return r.bySerial[norm]
}

// LookupBySysName resolves a device by normalized sysName when unambiguous.
func (r *EntityResolver) LookupBySysName(name string) *CanonicalDevice {
	r.ensureResolved()
	norm := normalizeSysName(name)
	if norm == "" {
		return nil
	}
	list := r.bySysName[norm]
	if len(list) == 1 {
		return list[0]
	}
	// If multiple canonical entries share the same normalized hostname (e.g., a NodeEnt
	// and a NetworkEnt with different management IPs), prefer the single NetworkEnt.
	if len(list) > 1 {
		var netMatches []*CanonicalDevice
		for _, d := range list {
			if d.NetworkID != "" {
				netMatches = append(netMatches, d)
			}
		}
		if len(netMatches) == 1 {
			return netMatches[0]
		}
	}
	return nil
}

// ResolveRef resolves an arbitrary reference (canonical ID, entity ID, IP, MAC, chassis ID, or sysName).
func (r *EntityResolver) ResolveRef(ref string) *CanonicalDevice {
	r.ensureResolved()
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	if dev := r.LookupByEntityID(ref); dev != nil {
		return dev
	}
	if dev := r.LookupByIP(ref); dev != nil {
		return dev
	}
	if dev := r.LookupByMAC(ref); dev != nil {
		return dev
	}
	if dev := r.LookupByChassisID(ref); dev != nil {
		return dev
	}
	if dev := r.LookupBySerial(ref); dev != nil {
		return dev
	}
	return r.LookupBySysName(ref)
}

// SameDevice reports whether two map entity references belong to the same physical device.
func (r *EntityResolver) SameDevice(refA, refB string) bool {
	if refA == "" || refB == "" {
		return false
	}
	if refA == refB {
		return true
	}
	a := r.ResolveRef(refA)
	b := r.ResolveRef(refB)
	return a != nil && b != nil && a.ID == b.ID
}

func mergeIdentities(all []DeviceIdentity, indices []int) *CanonicalDevice {
	dev := &CanonicalDevice{
		Attributes: make(map[string]string),
	}
	nodeSet := make(map[string]bool)
	netSet := make(map[string]bool)
	serialSet := make(map[string]bool)
	chassisSet := make(map[string]bool)
	ipSet := make(map[string]bool)
	macSet := make(map[string]bool)
	vlanSet := make(map[int]bool)

	for _, idx := range indices {
		id := all[idx]
		if id.NodeID != "" && !nodeSet[id.NodeID] {
			nodeSet[id.NodeID] = true
			dev.NodeIDs = append(dev.NodeIDs, id.NodeID)
			if dev.NodeID == "" {
				dev.NodeID = id.NodeID
			}
		}
		if id.NetworkID != "" && !netSet[id.NetworkID] {
			netSet[id.NetworkID] = true
			dev.NetworkIDs = append(dev.NetworkIDs, id.NetworkID)
			if dev.NetworkID == "" {
				dev.NetworkID = id.NetworkID
			}
		}
		if id.SysName != "" && (dev.SysName == "" || isIPAddress(dev.SysName)) {
			dev.SysName = id.SysName
		}
		if id.Vendor != "" && (dev.Vendor == "" || dev.Vendor == "Unknown") {
			dev.Vendor = id.Vendor
		}
		if id.IsSTPRoot {
			dev.IsSTPRoot = true
		}
		if rolePriority(id.InferredRole) > rolePriority(dev.Role) {
			dev.Role = id.InferredRole
		}
		for _, raw := range id.SerialNumbers {
			if sn := normalizeSerial(raw); sn != "" && !serialSet[sn] {
				serialSet[sn] = true
				dev.SerialNumbers = append(dev.SerialNumbers, sn)
			}
		}
		for _, raw := range id.ChassisIDs {
			if cid := normalizeChassisID(raw); cid != "" && !chassisSet[cid] {
				chassisSet[cid] = true
				dev.ChassisIDs = append(dev.ChassisIDs, cid)
			}
		}
		for _, raw := range id.IPs {
			if ip := normalizeRoutableIP(raw); ip != "" && !ipSet[ip] {
				ipSet[ip] = true
				dev.IPs = append(dev.IPs, ip)
			}
		}
		for _, raw := range id.MACs {
			if isValidPhysicalMAC(raw) {
				mac := normalizeMAC(raw)
				if !macSet[mac] {
					macSet[mac] = true
					dev.MACs = append(dev.MACs, mac)
				}
			}
		}
		for _, v := range id.VLANs {
			if v > 0 && !vlanSet[v] {
				vlanSet[v] = true
				dev.VLANs = append(dev.VLANs, v)
			}
		}
		for k, v := range id.Attributes {
			if v != "" {
				dev.Attributes[k] = v
			}
		}
	}

	sort.Strings(dev.NodeIDs)
	sort.Strings(dev.NetworkIDs)
	sort.Strings(dev.SerialNumbers)
	sort.Strings(dev.ChassisIDs)
	sort.Strings(dev.IPs)
	sort.Strings(dev.MACs)
	sort.Ints(dev.VLANs)

	if len(dev.NodeIDs) > 0 {
		dev.NodeID = dev.NodeIDs[0]
	}
	if len(dev.NetworkIDs) > 0 {
		dev.NetworkID = dev.NetworkIDs[0]
	}
	if dev.IsSTPRoot && dev.Role == RoleUnknown {
		dev.Role = RoleCoreSwitch
	}

	dev.ID = buildCanonicalID(dev)
	return dev
}

func buildCanonicalID(dev *CanonicalDevice) string {
	var seed string
	switch {
	case len(dev.SerialNumbers) > 0:
		seed = "sn:" + dev.SerialNumbers[0]
	case len(dev.ChassisIDs) > 0:
		seed = "ch:" + dev.ChassisIDs[0]
	case dev.NetworkID != "":
		seed = "net:" + dev.NetworkID
	case dev.NodeID != "":
		seed = "node:" + dev.NodeID
	case len(dev.IPs) > 0:
		seed = "ip:" + dev.IPs[0]
	case len(dev.MACs) > 0:
		seed = "mac:" + dev.MACs[0]
	default:
		seed = "name:" + normalizeSysName(dev.SysName)
	}
	sum := sha256.Sum256([]byte(seed))
	return "dev-" + hex.EncodeToString(sum[:8])
}

func rolePriority(r DeviceRole) int {
	switch r {
	case RoleGatewayRouter:
		return 90
	case RoleFirewall:
		return 85
	case RoleCoreSwitch:
		return 80
	case RoleDistSwitch:
		return 70
	case RoleAccessSwitch:
		return 60
	case RoleUnmanagedSwitch:
		return 50
	case RoleWirelessAP:
		return 40
	case RoleServer:
		return 30
	case RoleClient:
		return 20
	default:
		return 0
	}
}

func normalizeSerial(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if len(s) < 3 {
		return ""
	}
	switch s {
	case "N/A", "NA", "NONE", "UNKNOWN", "DEFAULT", "NULL", "EMPTY", "NOT APPLICABLE", "TO BE FILLED BY O.E.M.":
		return ""
	}
	// Reject strings consisting of a single repeated character (e.g. "00000000", "FFFFFFFF")
	allSame := true
	first := s[0]
	for i := 1; i < len(s); i++ {
		if s[i] != first {
			allSame = false
			break
		}
	}
	if allSame {
		return ""
	}
	return s
}

func normalizeChassisID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if isValidMACSyntax(s) {
		if !isValidPhysicalMAC(s) {
			return ""
		}
		return normalizeMAC(s)
	}
	return strings.ToUpper(s)
}

func normalizeRoutableIP(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Strip CIDR suffix if present (e.g. "10.0.0.1/24")
	if idx := strings.IndexByte(s, '/'); idx > 0 {
		s = s[:idx]
	}
	// Strip IPv6 zone identifier if present
	if idx := strings.IndexByte(s, '%'); idx > 0 {
		s = s[:idx]
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return ""
	}
	if ip.IsUnspecified() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return ""
	}
	if ip4 := ip.To4(); ip4 != nil {
		return ip4.String()
	}
	return ip.String()
}

func isIPAddress(s string) bool {
	return net.ParseIP(strings.TrimSpace(s)) != nil
}

func isValidMACSyntax(s string) bool {
	clean := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), "-", ""), ":", ""), ".", ""))
	if len(clean) != 12 {
		return false
	}
	for i := 0; i < len(clean); i++ {
		c := clean[i]
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// isValidPhysicalMAC returns true only for unicast, non-zero, non-virtual (non-VRRP/HSRP/GLBP) MAC addresses.
func isValidPhysicalMAC(raw string) bool {
	if !isValidMACSyntax(raw) {
		return false
	}
	norm := normalizeMAC(raw)
	if norm == "00:00:00:00:00:00" || norm == "FF:FF:FF:FF:FF:FF" {
		return false
	}
	hw, err := net.ParseMAC(norm)
	if err != nil || len(hw) != 6 {
		return false
	}
	// Reject multicast/broadcast MAC (LSB of first octet is 1)
	if hw[0]&0x01 != 0 {
		return false
	}
	// Reject VRRP IPv4 (00:00:5E:00:01:xx) & IPv6 (00:00:5E:00:02:xx) / CARP
	if hw[0] == 0x00 && hw[1] == 0x00 && hw[2] == 0x5E && hw[3] == 0x00 && (hw[4] == 0x01 || hw[4] == 0x02) {
		return false
	}
	// Reject Cisco HSRP v1 (00:00:0C:07:AC:xx) & HSRP v2 (00:00:0C:9F:F0:00 - 00:00:0C:9F:FF:FF)
	if hw[0] == 0x00 && hw[1] == 0x00 && hw[2] == 0x0C {
		if (hw[3] == 0x07 && hw[4] == 0xAC) || (hw[3] == 0x9F && (hw[4]&0xF0) == 0xF0) {
			return false
		}
	}
	// Reject Cisco GLBP (00:07:B4:00:xx:xx)
	if hw[0] == 0x00 && hw[1] == 0x07 && hw[2] == 0xB4 && hw[3] == 0x00 {
		return false
	}
	return true
}

func normalizeSysName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || isIPAddress(s) {
		return ""
	}
	// Strip FQDN domain suffix (e.g. "core-sw1.corp.local" -> "core-sw1")
	if idx := strings.IndexByte(s, '.'); idx > 0 {
		s = s[:idx]
	}
	if len(s) < 2 {
		return ""
	}
	return s
}

func extractSubnets(ips []string) map[string]bool {
	subs := make(map[string]bool)
	for _, raw := range ips {
		norm := normalizeRoutableIP(raw)
		if norm == "" {
			continue
		}
		ip := net.ParseIP(norm)
		if ip == nil {
			continue
		}
		if ip4 := ip.To4(); ip4 != nil {
			mask := net.CIDRMask(24, 32)
			subs[ip4.Mask(mask).String()+"/24"] = true
		} else {
			mask := net.CIDRMask(64, 128)
			subs[ip.Mask(mask).String()+"/64"] = true
		}
	}
	return subs
}

func hasCommonKey(a, b map[string]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

// detectSharedMACs finds MAC addresses that appear across multiple distinct observed devices
// (disjoint IP sets and different SysNames/HintEntityIDs), such as virtualized dummy bridge MACs
// (e.g., CC:CC:00:00:00:02 on Cisco vIOS-L2) or cloned virtual switch MACs.
func detectSharedMACs(identities []DeviceIdentity) map[string]bool {
	shared := make(map[string]bool)
	type obsOwner struct {
		entityID string
		sysName  string
		ips      map[string]bool
	}
	macOwners := make(map[string][]obsOwner)

	for _, id := range identities {
		owner := obsOwner{
			entityID: id.HintEntityID,
			sysName:  normalizeSysName(id.SysName),
			ips:      make(map[string]bool),
		}
		for _, rawIP := range id.IPs {
			if ip := normalizeRoutableIP(rawIP); ip != "" {
				owner.ips[ip] = true
			}
		}
		seenInID := make(map[string]bool)
		collect := func(raw string) {
			if !isValidPhysicalMAC(raw) {
				return
			}
			nm := normalizeMAC(raw)
			if nm != "" && !seenInID[nm] {
				seenInID[nm] = true
				macOwners[nm] = append(macOwners[nm], owner)
			}
		}
		for _, ch := range id.ChassisIDs {
			collect(ch)
		}
		for _, m := range id.MACs {
			collect(m)
		}
	}

	for mac, owners := range macOwners {
		if len(owners) < 2 {
			continue
		}
		for i := 0; i < len(owners); i++ {
			for j := i + 1; j < len(owners); j++ {
				a, b := owners[i], owners[j]
				if len(a.ips) > 0 && len(b.ips) > 0 && hasCommonKey(a.ips, b.ips) {
					continue
				}
				diffName := a.sysName != "" && b.sysName != "" && a.sysName != b.sysName
				diffEntity := a.entityID != "" && b.entityID != "" && a.entityID != b.entityID
				if (len(a.ips) > 0 && len(b.ips) > 0) && (diffName || diffEntity) {
					shared[mac] = true
					break
				}
			}
			if shared[mac] {
				break
			}
		}
	}
	return shared
}
