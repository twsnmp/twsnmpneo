package discover

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/layout"
	"github.com/twsnmp/twsnmpneo/backend/internal/topology"
)

const (
	defaultSeedMaxHops = 3
	maxAllowedSeedHops = 10
	maxSeedBFSDevices  = 1024
)

// NeighborIPFetcher discovers adjacent device IPs from a single host (LLDP/CDP/ARP/OSPF/BGP/Route).
type NeighborIPFetcher func(ctx context.Context, ip string) []string

// DiscoveredHop records an IP discovered during seed-based BFS and its hop distance from the seed.
type DiscoveredHop struct {
	IP  string
	Hop int
}

// ParseAllowedCIDRs parses user-configured CIDR boundaries. When empty, defaults to RFC1918
// private ranges plus /24 subnets of all seed IPs so BFS never leaks onto the public Internet.
func ParseAllowedCIDRs(cidrs []string, seedIPs []string) []*net.IPNet {
	var nets []*net.IPNet
	for _, raw := range cidrs {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if !strings.Contains(s, "/") {
			if ip := net.ParseIP(s); ip != nil {
				if ip.To4() != nil {
					s += "/32"
				} else {
					s += "/128"
				}
			}
		}
		if _, ipnet, err := net.ParseCIDR(s); err == nil {
			nets = append(nets, ipnet)
		} else {
			slog.Warn("seed BFS: invalid AllowedCIDR ignored", "cidr", raw, "err", err)
		}
	}
	if len(nets) > 0 {
		return nets
	}

	// Default safe boundary: RFC1918 private ranges + ULA IPv6 + seed /24s
	for _, def := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"} {
		if _, ipnet, err := net.ParseCIDR(def); err == nil {
			nets = append(nets, ipnet)
		}
	}
	for _, s := range seedIPs {
		if ip := net.ParseIP(strings.TrimSpace(s)); ip != nil {
			if ip4 := ip.To4(); ip4 != nil {
				mask := net.CIDRMask(24, 32)
				nets = append(nets, &net.IPNet{IP: ip4.Mask(mask), Mask: mask})
			}
		}
	}
	return nets
}

// FindInvalidCIDRs returns any non-empty CIDR entries that fail net.ParseCIDR
// (plain IP addresses without a mask are accepted as /32 or /128).
func FindInvalidCIDRs(cidrs []string) []string {
	var invalid []string
	for _, raw := range cidrs {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		check := s
		if !strings.Contains(check, "/") {
			if ip := net.ParseIP(check); ip != nil {
				if ip.To4() != nil {
					check += "/32"
				} else {
					check += "/128"
				}
			}
		}
		if _, _, err := net.ParseCIDR(check); err != nil {
			invalid = append(invalid, s)
		}
	}
	return invalid
}

// IsIPAllowed reports whether ipStr falls inside at least one allowed CIDR boundary.
func IsIPAllowed(ipStr string, allowed []*net.IPNet) bool {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return false
	}
	for _, n := range allowed {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// RunSeedBFS performs breadth-first recursive discovery starting from seedIPs, bounded by
// maxHops, allowed CIDR boundaries, and maxDevices.
func RunSeedBFS(
	ctx context.Context,
	seedIPs []string,
	maxHops int,
	allowed []*net.IPNet,
	maxDevices int,
	fetcher NeighborIPFetcher,
) []DiscoveredHop {
	if maxHops <= 0 {
		maxHops = defaultSeedMaxHops
	}
	if maxHops > maxAllowedSeedHops {
		maxHops = maxAllowedSeedHops
	}
	if maxDevices <= 0 {
		maxDevices = maxSeedBFSDevices
	}

	visited := make(map[string]bool)
	queue := make([]DiscoveredHop, 0, len(seedIPs))
	for _, raw := range seedIPs {
		ip := strings.TrimSpace(raw)
		if net.ParseIP(ip) == nil || visited[ip] {
			continue
		}
		visited[ip] = true
		queue = append(queue, DiscoveredHop{IP: ip, Hop: 0})
	}

	var discovered []DiscoveredHop
	for len(queue) > 0 && len(discovered) < maxDevices {
		if ctx.Err() != nil {
			break
		}
		curr := queue[0]
		queue = queue[1:]
		discovered = append(discovered, curr)

		if curr.Hop >= maxHops || fetcher == nil {
			continue
		}
		neighbors := fetcher(ctx, curr.IP)
		for _, nbRaw := range neighbors {
			nb := strings.TrimSpace(nbRaw)
			if nb == "" || visited[nb] {
				continue
			}
			if !IsIPAllowed(nb, allowed) {
				continue
			}
			visited[nb] = true
			queue = append(queue, DiscoveredHop{IP: nb, Hop: curr.Hop + 1})
		}
	}
	return discovered
}

// runSeedBFSScan executes streaming seed-based recursive BFS discovery in the background,
// updating stats and registering nodes immediately as each hop is explored.
func (e *Engine) runSeedBFSScan(ctx context.Context, conf *datastore.DiscoverConfEnt) {
	defer func() {
		e.mu.Lock()
		e.stat.Running = false
		e.stat.Phase = ""
		e.stat.Wait = 0
		e.stat.Now = time.Now().Unix()
		foundCount := e.stat.Found
		e.mu.Unlock()

		_ = e.store.AddEventLog(context.Background(), &datastore.EventLogEnt{
			Type:  "system",
			Level: "info",
			Event: fmt.Sprintf("End seed BFS discover (seeds: %s, found: %d)", strings.Join(conf.SeedIPs, ","), foundCount),
		})
	}()

	mapConf, _ := e.store.GetMapConf(ctx)
	if invalid := FindInvalidCIDRs(conf.AllowedCIDRs); len(invalid) > 0 {
		msg := fmt.Sprintf("invalid AllowedCIDRs: %s", strings.Join(invalid, ", "))
		slog.Warn("seed BFS discover", "warning", msg)
		_ = e.store.AddEventLog(ctx, &datastore.EventLogEnt{
			Type:  "system",
			Level: "warn",
			Event: msg,
		})
	}
	allowed := ParseAllowedCIDRs(conf.AllowedCIDRs, conf.SeedIPs)
	maxHops := conf.MaxHops
	if maxHops <= 0 {
		maxHops = defaultSeedMaxHops
	}
	if maxHops > maxAllowedSeedHops {
		maxHops = maxAllowedSeedHops
	}

	visited := make(map[string]bool)
	selfIPsSeen := make(map[string]bool)
	queue := make([]DiscoveredHop, 0, len(conf.SeedIPs))
	for _, raw := range conf.SeedIPs {
		ip := strings.TrimSpace(raw)
		if net.ParseIP(ip) == nil || visited[ip] {
			continue
		}
		visited[ip] = true
		queue = append(queue, DiscoveredHop{IP: ip, Hop: 0})
	}

	e.mu.Lock()
	e.stat.Total = uint32(len(queue))
	e.stat.Now = time.Now().Unix()
	e.mu.Unlock()

	pacer := time.NewTicker(80 * time.Millisecond)
	defer pacer.Stop()

	processed := 0
	for len(queue) > 0 && processed < maxSeedBFSDevices {
		select {
		case <-ctx.Done():
			return
		case <-pacer.C:
		}

		e.mu.Lock()
		if e.stop {
			e.mu.Unlock()
			return
		}
		curr := queue[0]
		queue = queue[1:]
		if selfIPsSeen[curr.IP] {
			e.stat.Sent++
			e.stat.Now = time.Now().Unix()
			e.mu.Unlock()
			slog.Info("seed BFS skip secondary self IP", "ip", curr.IP, "hop", curr.Hop)
			continue
		}
		processed++
		e.stat.Sent++
		if curr.Hop > e.stat.Depth {
			e.stat.Depth = curr.Hop
		}
		e.stat.Wait = len(queue)
		e.stat.Now = time.Now().Unix()
		e.mu.Unlock()

		// Scan and register this IP immediately
		matchedSnmp := e.scanSingleIP(ctx, curr.IP, conf, mapConf)

		// Expand BFS neighbors if within hop limit and device speaks SNMP
		if curr.Hop < maxHops && ctx.Err() == nil {
			var neighbors, selfIPs []string
			var snmpOK bool
			if matchedSnmp != nil {
				neighbors, selfIPs, snmpOK = e.fetchSNMPNeighborIPsWithConf(ctx, curr.IP, matchedSnmp, conf.Timeout, conf.Retry)
			} else if curr.Hop == 0 {
				// Even if seed ping was blocked (ICMP filtered) or already existed without ReCheck,
				// still attempt fast SNMP probe on seed IPs so BFS can expand.
				neighbors, selfIPs, snmpOK = e.fetchSNMPNeighborIPs(ctx, curr.IP, conf, mapConf)
			}

			// Mark all secondary/interface IPs of this discovered device as visited & self-owned
			// to prevent redundant probing of multi-homed routers/switches (even if already queued).
			for _, sip := range selfIPs {
				sip = strings.TrimSpace(sip)
				if sip != "" {
					visited[sip] = true
					if sip != curr.IP {
						selfIPsSeen[sip] = true
					}
				}
			}

			added := 0
			for _, nbRaw := range neighbors {
				nb := strings.TrimSpace(nbRaw)
				if nb == "" || visited[nb] {
					continue
				}
				if !IsIPAllowed(nb, allowed) {
					continue
				}
				if len(visited) >= maxSeedBFSDevices {
					break
				}
				visited[nb] = true
				queue = append(queue, DiscoveredHop{IP: nb, Hop: curr.Hop + 1})
				added++
			}
			slog.Info("seed BFS hop", "ip", curr.IP, "hop", curr.Hop, "snmp", snmpOK, "selfIPs", len(selfIPs), "neighbors", len(neighbors), "enqueued", added)
			if added > 0 {
				e.mu.Lock()
				e.stat.Total += uint32(added)
				e.stat.Now = time.Now().Unix()
				e.mu.Unlock()
			}
		}
	}

	e.mu.Lock()
	stopped := e.stop || ctx.Err() != nil
	e.mu.Unlock()
	if stopped {
		return
	}

	if conf.AutoLine > datastore.AutoLineNone {
		e.mu.Lock()
		e.stat.Phase = "autoline"
		e.stat.Now = time.Now().Unix()
		e.mu.Unlock()
		_, _, _ = topology.AutoConnectLines(ctx, e.store, conf.AutoLine)
	}

	e.mu.Lock()
	stopped = e.stop || ctx.Err() != nil
	e.mu.Unlock()
	if stopped {
		return
	}

	if conf.AutoLayout > datastore.AutoLayoutNone {
		e.mu.Lock()
		e.stat.Phase = "autolayout"
		e.stat.Now = time.Now().Unix()
		e.mu.Unlock()
		_, _ = layout.OptimizeLayout(ctx, e.store, conf.AutoLayout)
	}
}

// scanSingleIP probes and registers/updates a single IP and returns the working SnmpConfEnt if SNMP responded.
func (e *Engine) scanSingleIP(ctx context.Context, ipStr string, conf *datastore.DiscoverConfEnt, mapConf *datastore.MapConfEnt) *datastore.SnmpConfEnt {
	nodes, _ := e.store.ListNodes(ctx)
	var existingNode *datastore.NodeEnt
	for _, n := range nodes {
		if n.IP == ipStr {
			existingNode = n
			break
		}
	}
	if existingNode != nil && !conf.ReCheck {
		if existingNode.SnmpMode != "" && existingNode.SnmpMode != "none" {
			return &datastore.SnmpConfEnt{
				SnmpMode:     existingNode.SnmpMode,
				Community:    existingNode.Community,
				SnmpUser:     existingNode.EffectiveSnmpUser(),
				SnmpPassword: existingNode.EffectiveSnmpPassword(),
			}
		}
		return nil
	}
	if !e.doPing(ipStr, conf.Timeout, conf.Retry) {
		return nil
	}

	dent := &discoverInfoEnt{
		IP:         ipStr,
		IfMap:      make(map[string]string),
		ServerList: make(map[string]bool),
	}

	arps, _ := e.store.LoadArpTable(ctx)
	for _, a := range arps {
		if a.IP == ipStr {
			dent.MAC = a.MAC
			dent.Vendor = a.Vendor
			break
		}
	}
	if dent.Vendor == "" && dent.MAC != "" {
		dent.Vendor = datastore.FindVendor(dent.MAC)
	}

	r := &net.Resolver{}
	dnsCtx, dnsCancel := context.WithTimeout(ctx, 2*time.Second)
	names, err := r.LookupAddr(dnsCtx, ipStr)
	dnsCancel()
	if err == nil && len(names) > 0 {
		dent.HostName = strings.TrimRight(names[0], ".")
	}

	e.getSnmpInfo(ipStr, conf, mapConf, dent)
	if conf.PortScan && ctx.Err() == nil {
		e.checkServer(ctx, dent, conf.Timeout)
	}

	e.mu.Lock()
	dent.X = e.posX
	dent.Y = e.posY
	e.stat.Found++
	if existingNode == nil {
		e.posX += GRID
		if e.posX > GRID*10 {
			e.posX = GRID
			e.posY += GRID
		}
	}
	if dent.SysName != "" || dent.SysObjectID != "" {
		e.stat.Snmp++
	}
	if dent.ServerList["http"] || dent.ServerList["https"] {
		e.stat.Web++
	}
	if dent.ServerList["cifs"] || dent.ServerList["nfs"] {
		e.stat.File++
	}
	if dent.ServerList["rdp"] || dent.ServerList["vnc"] {
		e.stat.RDP++
	}
	if dent.ServerList["ldap"] || dent.ServerList["ldaps"] || dent.ServerList["kerberos"] {
		e.stat.LDAP++
	}
	if dent.ServerList["smtp"] || dent.ServerList["imap"] || dent.ServerList["pop3"] {
		e.stat.Mail++
	}
	if dent.ServerList["ssh"] {
		e.stat.SSH++
	}
	if existingNode == nil {
		e.addFoundNode(ctx, dent, conf, mapConf)
	} else {
		e.updateNode(ctx, existingNode, dent, conf, mapConf)
	}
	e.mu.Unlock()

	return dent.SnmpConf
}

// fetchSNMPNeighborIPs probes candidate SNMP configs with a fast 1-GET reachability check
// before walking lightweight neighbor tables (LLDP/CDP/ARP/NDP/OSPF/BGP/Route).
func (e *Engine) fetchSNMPNeighborIPs(ctx context.Context, ip string, conf *datastore.DiscoverConfEnt, mapConf *datastore.MapConfEnt) ([]string, []string, bool) {
	for _, sc := range getSnmpConfigs(conf, mapConf) {
		if ctx.Err() != nil {
			return nil, nil, false
		}
		scCopy := sc
		if ips, selfIPs, ok := e.probeAndFetchNeighbors(ctx, ip, &scCopy, conf.Timeout, conf.Retry); ok {
			return ips, selfIPs, true
		}
	}
	return nil, nil, false
}

func (e *Engine) fetchSNMPNeighborIPsWithConf(ctx context.Context, ip string, sc *datastore.SnmpConfEnt, timeoutSec, retry int) ([]string, []string, bool) {
	if sc == nil {
		return nil, nil, false
	}
	return e.probeAndFetchNeighbors(ctx, ip, sc, timeoutSec, retry)
}

func (e *Engine) probeAndFetchNeighbors(ctx context.Context, ip string, sc *datastore.SnmpConfEnt, timeoutSec, retry int) ([]string, []string, bool) {
	if ctx.Err() != nil || sc == nil {
		return nil, nil, false
	}
	if timeoutSec <= 0 {
		timeoutSec = 2
	}
	nw := &datastore.NetworkEnt{
		ID:        "seed-" + ip,
		Name:      ip,
		IP:        ip,
		SnmpMode:  sc.SnmpMode,
		Community: sc.Community,
		User:      sc.SnmpUser,
		Password:  sc.SnmpPassword,
	}
	agent := topology.GetSNMPAgentForNetwork(nw, timeoutSec, retry)
	if agent == nil {
		return nil, nil, false
	}
	if err := agent.Connect(); err != nil {
		return nil, nil, false
	}
	defer func() {
		if agent.Conn != nil {
			_ = agent.Conn.Close()
		}
	}()

	// Fast 1-GET reachability & community verification to avoid walking wrong communities
	pkt, err := agent.Get([]string{".1.3.6.1.2.1.1.2.0", ".1.3.6.1.2.1.1.5.0"})
	if err != nil || pkt == nil || len(pkt.Variables) == 0 {
		return nil, nil, false
	}
	if ctx.Err() != nil {
		return nil, nil, true
	}

	walker := &simpleSNMPWalker{agent: agent}
	selfSet := map[string]bool{ip: true}
	// 0. Collect device's own IPv4 interface addresses (ipAdEntAddr) so multi-homed
	// routers/switches are not redundantly re-probed via secondary IPs.
	_ = walker.Walk(".1.3.6.1.2.1.4.20.1.1", func(v gosnmp.SnmpPDU) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var raw string
		switch val := v.Value.(type) {
		case string:
			raw = val
		case []byte:
			if len(val) == 4 {
				raw = net.IP(val).String()
			} else {
				raw = string(val)
			}
		}
		if parsed := net.ParseIP(strings.TrimSpace(raw)); parsed != nil && !parsed.IsLoopback() && !parsed.IsUnspecified() {
			selfSet[parsed.String()] = true
		}
		return nil
	})
	if ctx.Err() != nil {
		return nil, setKeys(selfSet), true
	}

	ipSet := make(map[string]bool)
	addIP := func(raw string) {
		if parsed := net.ParseIP(strings.TrimSpace(raw)); parsed != nil && !selfSet[parsed.String()] {
			ipSet[parsed.String()] = true
		}
	}

	// 1. ARP & IPv6 NDP neighbors
	for _, n := range topology.CollectNeighborsIPv4AndIPv6(walker) {
		addIP(n.IP)
	}
	if ctx.Err() != nil {
		return setKeys(ipSet), setKeys(selfSet), true
	}

	// 2. L3 Routing neighbors (OSPF / BGP / IS-IS / Route NextHop)
	for _, ev := range topology.CollectL3RoutingSNMP(walker, ip, selfSet, time.Now().UnixNano()) {
		addIP(ev.DstDevice)
		if ev.Metadata != nil {
			addIP(ev.Metadata["peer_ip"])
			addIP(ev.Metadata["nexthop"])
		}
	}
	if ctx.Err() != nil {
		return setKeys(ipSet), setKeys(selfSet), true
	}

	// 3. LLDP remote management addresses (.1.0.8802.1.1.2.1.4.2.1)
	_ = walker.Walk(".1.0.8802.1.1.2.1.4.2.1", func(v gosnmp.SnmpPDU) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		parts := strings.Split(v.Name, ".")
		for i := 0; i < len(parts); i++ {
			if parts[i] == "1" && i+5 < len(parts) && parts[i+1] == "4" {
				addIP(strings.Join(parts[i+2:i+6], "."))
				break
			}
		}
		return nil
	})

	// 4. CDP neighbor addresses (.1.3.6.1.4.1.9.9.23.1.2.1.1.4)
	_ = walker.Walk(".1.3.6.1.4.1.9.9.23.1.2.1.1.4", func(v gosnmp.SnmpPDU) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		switch val := v.Value.(type) {
		case []byte:
			if len(val) == 4 || len(val) == 16 {
				addIP(net.IP(val).String())
			}
		case string:
			if len(val) == 4 || len(val) == 16 {
				addIP(net.IP([]byte(val)).String())
			} else {
				addIP(val)
			}
		}
		return nil
	})

	return setKeys(ipSet), setKeys(selfSet), true
}

func setKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

type simpleSNMPWalker struct {
	agent *gosnmp.GoSNMP
}

func (w *simpleSNMPWalker) Walk(rootOID string, walkFn gosnmp.WalkFunc) error {
	return w.agent.Walk(rootOID, walkFn)
}

func (w *simpleSNMPWalker) Get(oids []string) (*gosnmp.SnmpPacket, error) {
	return w.agent.Get(oids)
}
