package topology

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/sshops"
)

// SSHCommandRunner abstracts read-only SSH command execution for production and unit tests.
type SSHCommandRunner interface {
	Run(ctx context.Context, node *datastore.NodeEnt, cmd string) (string, error)
}

type allowlistedSSHRunner struct {
	store      datastore.DataStore
	port       int
	timeoutSec int
}

func (r *allowlistedSSHRunner) Run(ctx context.Context, node *datastore.NodeEnt, cmd string) (string, error) {
	// sshops.ExecuteCommand strictly enforces sshops.ValidateAllowedCommand before dialing.
	res := sshops.ExecuteCommand(ctx, r.store, node, cmd, r.port, r.timeoutSec)
	if !res.OK {
		return res.Output, fmt.Errorf("ssh command %q failed: %s", cmd, res.Error)
	}
	return res.Output, nil
}

// CollectSSHTopology runs read-only allowlisted CLI commands to supplement topology evidence
// on SNMP-restricted devices, VRF routers, or Linux hosts.
// profile may be "cisco", "linux", or "" ("auto": tries Cisco then Linux commands).
func CollectSSHTopology(ctx context.Context, store datastore.DataStore, runner SSHCommandRunner, node *datastore.NodeEnt, profile string, now int64) (*CollectResult, error) {
	if node == nil {
		return nil, fmt.Errorf("node is nil")
	}
	if runner == nil {
		runner = &allowlistedSSHRunner{store: store, port: 22, timeoutSec: 12}
	}
	if now <= 0 {
		now = time.Now().UnixNano()
	}

	srcRef := node.ID
	if srcRef == "" {
		srcRef = node.IP
	}
	res := &CollectResult{}
	prof := strings.ToLower(strings.TrimSpace(profile))
	if prof == "" || prof == "auto" {
		if strings.Contains(strings.ToLower(node.Icon), "linux") || strings.Contains(strings.ToLower(node.Descr), "linux") {
			prof = "linux"
		} else {
			prof = "cisco"
		}
	}

	switch prof {
	case "linux":
		if out, err := runner.Run(ctx, node, "lldpctl -f json"); err == nil && strings.TrimSpace(out) != "" {
			res.Evidences = append(res.Evidences, ParseLinuxLLDPCTLJSON(srcRef, out, now)...)
		}
		if out, err := runner.Run(ctx, node, "ip -j neigh"); err == nil && strings.TrimSpace(out) != "" {
			res.Evidences = append(res.Evidences, ParseLinuxIPNeighJSON(srcRef, out, now)...)
		}
	default: // "cisco" / network OS style
		if out, err := runner.Run(ctx, node, "show lldp neighbors detail"); err == nil && strings.TrimSpace(out) != "" {
			res.Evidences = append(res.Evidences, ParseCiscoLLDPNeighborsDetail(srcRef, out, now)...)
		}
		if out, err := runner.Run(ctx, node, "show cdp neighbors detail"); err == nil && strings.TrimSpace(out) != "" {
			res.Evidences = append(res.Evidences, ParseCiscoCDPNeighborsDetail(srcRef, out, now)...)
		}
		if out, err := runner.Run(ctx, node, "show etherchannel summary"); err == nil && strings.TrimSpace(out) != "" {
			res.LAGs = append(res.LAGs, ParseCiscoEtherChannelSummary(srcRef, out)...)
		}
		if out, err := runner.Run(ctx, node, "show ip ospf neighbor"); err == nil && strings.TrimSpace(out) != "" {
			res.Evidences = append(res.Evidences, ParseCiscoOSPFNeighbor(srcRef, out, now)...)
		}
		if out, err := runner.Run(ctx, node, "show ip bgp summary"); err == nil && strings.TrimSpace(out) != "" {
			res.Evidences = append(res.Evidences, ParseCiscoBGPSummary(srcRef, out, now)...)
		}
	}

	return res, nil
}

// =============================================================================
// Deterministic CLI Output Parsers (Cisco IOS/NX-OS & Linux JSON)
// =============================================================================

var (
	reCiscoEtherChannel = regexp.MustCompile(`(?i)^\s*\d+\s+(Po\d+)\([^)]*\)\s+\S+\s+(.+)$`)
	reCiscoPortToken    = regexp.MustCompile(`([A-Za-z]+[\d/\.]+)\([^)]*\)`)
	reIPv4              = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3})\b`)
	reDashDivider       = regexp.MustCompile(`(?m)^-{5,}`)
	reAristaLLDPIf      = regexp.MustCompile(`^Interface\s+(\S+)\s+detected\s+(\d+)\s+LLDP\s+neighbors:`)
)

// ParseCiscoLLDPNeighborsDetail parses Cisco IOS/NX-OS and Arista EOS `show lldp neighbors detail` output into L2 evidences.
func ParseCiscoLLDPNeighborsDetail(srcRef, output string, now int64) []TopologyEvidence {
	if strings.Contains(output, " LLDP neighbors:") {
		return ParseAristaLLDPNeighborsDetail(srcRef, output, now)
	}
	blocks := reDashDivider.Split(output, -1)
	var out []TopologyEvidence

	for _, blk := range blocks {
		var localPort, chassisID, remPort, sysName, mgmtIP string
		for _, rawLine := range strings.Split(blk, "\n") {
			line := strings.TrimSpace(rawLine)
			lower := strings.ToLower(line)
			switch {
			case strings.HasPrefix(lower, "local intf:"):
				localPort = strings.TrimSpace(line[len("local intf:"):])
			case strings.HasPrefix(lower, "chassis id:"):
				chassisID = strings.TrimSpace(line[len("chassis id:"):])
			case strings.HasPrefix(lower, "port id:"):
				remPort = strings.TrimSpace(line[len("port id:"):])
			case strings.HasPrefix(lower, "system name:"):
				sysName = strings.TrimSpace(line[len("system name:"):])
			case strings.HasPrefix(lower, "ip:") || strings.HasPrefix(lower, "ipv4:") || strings.HasPrefix(lower, "management address:"):
				if m := reIPv4.FindStringSubmatch(line); len(m) > 1 {
					mgmtIP = m[1]
				}
			}
		}
		dstRef := firstNonEmpty(chassisID, mgmtIP, sysName)
		if dstRef == "" || localPort == "" {
			continue
		}
		meta := map[string]string{"collector": "ssh_cli"}
		if sysName != "" {
			meta["sys_name"] = sysName
		}
		if mgmtIP != "" {
			meta["man_ip"] = mgmtIP
		}
		if chassisID != "" {
			meta["chassis_id"] = chassisID
		}
		out = append(out, TopologyEvidence{
			Layer:      LayerL2Physical,
			Source:     SourceSSHCLI,
			SrcDevice:  srcRef,
			SrcPort:    localPort,
			DstDevice:  dstRef,
			DstPort:    remPort,
			Direction:  "a_to_b",
			BaseScore:  DefaultBaseScore(SourceSSHCLI),
			ObservedAt: now,
			TTLSeconds: 3600,
			Metadata:   meta,
		})
	}
	return out
}

// ParseAristaLLDPNeighborsDetail parses Arista EOS `show lldp neighbors detail` output into L2 evidences.
func ParseAristaLLDPNeighborsDetail(srcRef, output string, now int64) []TopologyEvidence {
	var out []TopologyEvidence
	var currentIf string
	var chassisID, remPort, sysName, mgmtIP string
	inNeighbor := false

	flush := func() {
		if !inNeighbor || currentIf == "" {
			inNeighbor = false
			return
		}
		dstRef := firstNonEmpty(chassisID, mgmtIP, sysName)
		if dstRef != "" {
			meta := map[string]string{"collector": "ssh_cli", "vendor": "arista"}
			if sysName != "" {
				meta["sys_name"] = sysName
			}
			if mgmtIP != "" {
				meta["man_ip"] = mgmtIP
			}
			if chassisID != "" {
				meta["chassis_id"] = chassisID
			}
			out = append(out, TopologyEvidence{
				Layer:      LayerL2Physical,
				Source:     SourceSSHCLI,
				SrcDevice:  srcRef,
				SrcPort:    currentIf,
				DstDevice:  dstRef,
				DstPort:    remPort,
				Direction:  "a_to_b",
				BaseScore:  DefaultBaseScore(SourceSSHCLI),
				ObservedAt: now,
				TTLSeconds: 3600,
				Metadata:   meta,
			})
		}
		inNeighbor = false
		chassisID, remPort, sysName, mgmtIP = "", "", "", ""
	}

	unquote := func(s string) string {
		return strings.Trim(strings.TrimSpace(s), `"`)
	}

	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if m := reAristaLLDPIf.FindStringSubmatch(line); len(m) >= 2 {
			flush()
			currentIf = m[1]
			continue
		}
		if strings.HasPrefix(line, "Neighbor ") && currentIf != "" {
			flush()
			inNeighbor = true
			continue
		}
		if !inNeighbor {
			continue
		}
		cleaned := strings.TrimSpace(strings.TrimPrefix(line, "-"))
		idx := strings.Index(cleaned, ":")
		if idx <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(cleaned[:idx]))
		val := unquote(cleaned[idx+1:])
		switch key {
		case "chassis id":
			if val != "" {
				chassisID = val
			}
		case "port id":
			if val != "" {
				remPort = val
			}
		case "system name":
			if val != "" {
				sysName = val
			}
		case "management address":
			if m := reIPv4.FindStringSubmatch(val); len(m) > 1 && mgmtIP == "" {
				mgmtIP = m[1]
			}
		}
	}
	flush()
	return out
}

// ParseCiscoCDPNeighborsDetail parses `show cdp neighbors detail` output into L2 evidences.
func ParseCiscoCDPNeighborsDetail(srcRef, output string, now int64) []TopologyEvidence {
	blocks := strings.Split(output, "-------------------------")
	var out []TopologyEvidence

	for _, blk := range blocks {
		var deviceID, ipAddr, localPort, remPort string
		for _, rawLine := range strings.Split(blk, "\n") {
			line := strings.TrimSpace(rawLine)
			lower := strings.ToLower(line)
			switch {
			case strings.HasPrefix(lower, "device id:"):
				deviceID = strings.TrimSpace(line[len("device id:"):])
			case strings.HasPrefix(lower, "ip address:") || strings.HasPrefix(lower, "ipv4 address:"):
				if m := reIPv4.FindStringSubmatch(line); len(m) > 1 && ipAddr == "" {
					ipAddr = m[1]
				}
			case strings.HasPrefix(lower, "interface:"):
				// Format: "Interface: GigabitEthernet1/0/1,  Port ID (outgoing port): GigabitEthernet0/1"
				parts := strings.Split(line, ",")
				if len(parts) >= 1 {
					localPort = strings.TrimSpace(strings.TrimPrefix(parts[0], "Interface:"))
				}
				if len(parts) >= 2 {
					if idx := strings.Index(parts[1], ":"); idx >= 0 {
						remPort = strings.TrimSpace(parts[1][idx+1:])
					}
				}
			}
		}
		dstRef := firstNonEmpty(ipAddr, deviceID)
		if dstRef == "" || localPort == "" {
			continue
		}
		meta := map[string]string{"collector": "ssh_cli", "proto": "cdp"}
		if deviceID != "" {
			meta["device_id"] = deviceID
			meta["sys_name"] = deviceID
		}
		if ipAddr != "" {
			meta["ip"] = ipAddr
		}
		out = append(out, TopologyEvidence{
			Layer:      LayerL2Physical,
			Source:     SourceSSHCLI,
			SrcDevice:  srcRef,
			SrcPort:    localPort,
			DstDevice:  dstRef,
			DstPort:    remPort,
			Direction:  "a_to_b",
			BaseScore:  DefaultBaseScore(SourceSSHCLI),
			ObservedAt: now,
			TTLSeconds: 3600,
			Metadata:   meta,
		})
	}
	return out
}

// ParseCiscoEtherChannelSummary parses `show etherchannel summary` into LAGBundle definitions.
func ParseCiscoEtherChannelSummary(deviceID, output string) []LAGBundle {
	var bundles []LAGBundle
	for _, rawLine := range strings.Split(output, "\n") {
		m := reCiscoEtherChannel.FindStringSubmatch(rawLine)
		if len(m) < 3 {
			continue
		}
		poName := m[1]
		portsSection := m[2]
		matches := reCiscoPortToken.FindAllStringSubmatch(portsSection, -1)
		if len(matches) == 0 {
			continue
		}
		b := LAGBundle{
			DeviceID:    deviceID,
			AggPortID:   poName,
			AggPortName: poName,
		}
		for _, pm := range matches {
			b.MemberPorts = append(b.MemberPorts, LAGMemberPort{
				PortID:   pm[1],
				PortName: pm[1],
			})
		}
		bundles = append(bundles, b)
	}
	return bundles
}

// ParseCiscoOSPFNeighbor parses `show ip ospf neighbor` into L3 OSPF evidences.
func ParseCiscoOSPFNeighbor(srcRef, output string, now int64) []TopologyEvidence {
	var out []TopologyEvidence
	for _, rawLine := range strings.Split(output, "\n") {
		fields := strings.Fields(rawLine)
		if len(fields) < 6 {
			continue
		}
		rtrID := normalizeRoutableIP(fields[0])
		state := strings.ToUpper(fields[2])
		peerIP := normalizeRoutableIP(fields[4])
		iface := fields[5]
		if rtrID == "" || peerIP == "" {
			continue
		}
		if !strings.HasPrefix(state, "FULL") && !strings.HasPrefix(state, "2WAY") {
			continue
		}
		out = append(out, TopologyEvidence{
			Layer:      LayerL3Logical,
			Source:     SourceOSPF,
			SrcDevice:  srcRef,
			SrcPort:    iface,
			DstDevice:  peerIP,
			Direction:  "a_to_b",
			BaseScore:  DefaultBaseScore(SourceOSPF),
			ObservedAt: now,
			TTLSeconds: 3600,
			Metadata:   map[string]string{"collector": "ssh_cli", "router_id": rtrID, "state": state},
		})
	}
	return out
}

// ParseCiscoBGPSummary parses `show ip bgp summary` into L3 BGP evidences (established peers only).
func ParseCiscoBGPSummary(srcRef, output string, now int64) []TopologyEvidence {
	var out []TopologyEvidence
	for _, rawLine := range strings.Split(output, "\n") {
		fields := strings.Fields(rawLine)
		if len(fields) < 10 {
			continue
		}
		peerIP := normalizeRoutableIP(fields[0])
		if peerIP == "" {
			continue
		}
		asn := fields[2]
		statePfx := fields[len(fields)-1]
		// In Cisco `show ip bgp summary`, an established peer displays a numeric prefix count in State/PfxRcd.
		isNumeric := len(statePfx) > 0
		for i := 0; i < len(statePfx); i++ {
			if statePfx[i] < '0' || statePfx[i] > '9' {
				isNumeric = false
				break
			}
		}
		if !isNumeric {
			continue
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
			Metadata:   map[string]string{"collector": "ssh_cli", "remote_as": asn, "prefixes": statePfx},
		})
	}
	return out
}

// ParseLinuxLLDPCTLJSON parses `lldpctl -f json` output on Linux hosts.
func ParseLinuxLLDPCTLJSON(srcRef, output string, now int64) []TopologyEvidence {
	var payload map[string]any
	if err := json.Unmarshal([]byte(output), &payload); err != nil {
		return nil
	}
	lldpMap := ocMap(payload, "lldp")
	if lldpMap == nil {
		return nil
	}
	var out []TopologyEvidence
	ifaces, _ := lldpMap["interface"].([]any)
	for _, item := range ifaces {
		im, ok := item.(map[string]any)
		if !ok {
			continue
		}
		for localPort, rawDetail := range im {
			detail, ok := rawDetail.(map[string]any)
			if !ok {
				continue
			}
			var chassisID, sysName, mgmtIP, remPort string
			if chassis, ok := detail["chassis"].(map[string]any); ok {
				for name, cVal := range chassis {
					sysName = name
					if cm, ok := cVal.(map[string]any); ok {
						if idMap := ocMap(cm, "id"); idMap != nil {
							chassisID = ocString(idMap, "value")
						}
						mgmtIP = ocString(cm, "mgmt-ip")
					}
					break
				}
			}
			if portMap := ocMap(detail, "port"); portMap != nil {
				if idMap := ocMap(portMap, "id"); idMap != nil {
					remPort = ocString(idMap, "value")
				}
			}
			dstRef := firstNonEmpty(chassisID, mgmtIP, sysName)
			if dstRef == "" {
				continue
			}
			out = append(out, TopologyEvidence{
				Layer:      LayerL2Physical,
				Source:     SourceSSHCLI,
				SrcDevice:  srcRef,
				SrcPort:    localPort,
				DstDevice:  dstRef,
				DstPort:    remPort,
				Direction:  "a_to_b",
				BaseScore:  DefaultBaseScore(SourceSSHCLI),
				ObservedAt: now,
				TTLSeconds: 3600,
				Metadata:   map[string]string{"collector": "ssh_lldpctl", "sys_name": sysName},
			})
		}
	}
	return out
}

// ParseLinuxIPNeighJSON parses `ip -j neigh` (IPv4 ARP + IPv6 NDP) output on Linux hosts.
func ParseLinuxIPNeighJSON(srcRef, output string, now int64) []TopologyEvidence {
	var rows []struct {
		Dst    string   `json:"dst"`
		Dev    string   `json:"dev"`
		LLAddr string   `json:"lladdr"`
		State  []string `json:"state"`
	}
	if err := json.Unmarshal([]byte(output), &rows); err != nil {
		return nil
	}
	var out []TopologyEvidence
	for _, r := range rows {
		ip := normalizeRoutableIP(r.Dst)
		if ip == "" || !isValidPhysicalMAC(r.LLAddr) {
			continue
		}
		src := SourceARP
		if strings.Contains(ip, ":") {
			src = SourceNDP
		}
		out = append(out, TopologyEvidence{
			Layer:      LayerL2Physical,
			Source:     src,
			SrcDevice:  srcRef,
			SrcPort:    r.Dev,
			DstDevice:  ip,
			Direction:  "a_to_b",
			BaseScore:  DefaultBaseScore(src),
			ObservedAt: now,
			TTLSeconds: 1800,
			Metadata:   map[string]string{"collector": "ssh_ip_neigh", "mac": normalizeMAC(r.LLAddr)},
		})
	}
	return out
}
