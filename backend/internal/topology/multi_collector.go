package topology

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/sshops"
)

// MultiCollectOutcome aggregates multi-protocol (SNMP, gNMI, SSH) observations and diagnostics for one target.
type MultiCollectOutcome struct {
	Identities       []DeviceIdentity
	Evidences        []TopologyEvidence
	LAGBundles       []LAGBundle
	FDBEntries       []*FDBTableEnt
	IfNames          map[int]string
	UnregisteredNets []*datastore.NetworkEnt
	Diagnostics      []CollectionDiagnostic
	AnySucceeded     bool
}

func canUseSNMPMode(mode string) bool {
	m := strings.ToLower(strings.TrimSpace(mode))
	return m != "" && m != "none"
}

func canUseNetworkSNMP(nw *datastore.NetworkEnt) bool {
	if nw == nil || nw.Unmanaged || strings.TrimSpace(nw.IP) == "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(nw.SnmpMode), "none") {
		return false
	}
	if strings.HasPrefix(strings.ToLower(nw.SnmpMode), "v3") {
		return nw.EffectiveSnmpUser() != ""
	}
	return strings.TrimSpace(nw.Community) != "" || canUseSNMPMode(nw.SnmpMode)
}

func canUseNodeSNMP(nd *datastore.NodeEnt) bool {
	if nd == nil || strings.TrimSpace(nd.IP) == "" {
		return false
	}
	if !canUseSNMPMode(nd.SnmpMode) {
		return false
	}
	if strings.HasPrefix(strings.ToLower(nd.SnmpMode), "v3") {
		return nd.EffectiveSnmpUser() != ""
	}
	return true
}

func canUseGNMI(ip, port, user string) bool {
	return strings.TrimSpace(ip) != "" && (strings.TrimSpace(user) != "" || strings.TrimSpace(port) != "")
}

func canUseSSH(ip, sshUser, credID, authMode string) bool {
	if strings.TrimSpace(ip) == "" || strings.EqualFold(strings.TrimSpace(authMode), "none") {
		return false
	}
	return strings.TrimSpace(sshUser) != "" || strings.TrimSpace(credID) != ""
}

func syntheticNodeFromNetwork(nw *datastore.NetworkEnt) *datastore.NodeEnt {
	return &datastore.NodeEnt{
		ID:           "NET:" + nw.ID,
		Name:         nw.Name,
		IP:           nw.IP,
		SnmpMode:     nw.SnmpMode,
		SnmpPort:     nw.SnmpPort,
		Community:    nw.Community,
		SnmpUser:     nw.SnmpUser,
		SnmpPassword: nw.SnmpPassword,
		User:         nw.User,
		Password:     nw.Password,
		SSHUser:      nw.SSHUser,
		SSHPassword:  nw.SSHPassword,
		SSHAuthMode:  nw.SSHAuthMode,
		CredentialID: nw.CredentialID,
		PublicKey:    nw.PublicKey,
		GNMIPort:     nw.GNMIPort,
		GNMIEncoding: nw.GNMIEncoding,
		GNMIUser:     nw.GNMIUser,
		GNMIPassword: nw.GNMIPassword,
	}
}

func summarizeEvidences(evs []TopologyEvidence, fdbCount, ifCount, lagCount int) string {
	var lldp, cdp, arp, l3, sshCLI int
	for _, ev := range evs {
		switch ev.Source {
		case SourceLLDPUnidir, SourceLLDPBidir, SourceGNMILLDP:
			lldp++
		case SourceCDPUnidir, SourceCDPBidir:
			cdp++
		case SourceARP, SourceNDP:
			arp++
		case SourceOSPF, SourceBGP, SourceISIS, SourceRouteNextHop:
			l3++
		case SourceSSHCLI:
			sshCLI++
		}
	}
	var parts []string
	if ifCount > 0 {
		parts = append(parts, fmt.Sprintf("IF:%d", ifCount))
	}
	if lldp > 0 {
		parts = append(parts, fmt.Sprintf("LLDP:%d", lldp))
	}
	if cdp > 0 {
		parts = append(parts, fmt.Sprintf("CDP:%d", cdp))
	}
	if sshCLI > 0 {
		parts = append(parts, fmt.Sprintf("SSH:%d", sshCLI))
	}
	if lagCount > 0 {
		parts = append(parts, fmt.Sprintf("LAG:%d", lagCount))
	}
	if fdbCount > 0 {
		parts = append(parts, fmt.Sprintf("FDB:%d", fdbCount))
	}
	if arp > 0 {
		parts = append(parts, fmt.Sprintf("ARP:%d", arp))
	}
	if l3 > 0 {
		parts = append(parts, fmt.Sprintf("L3:%d", l3))
	}
	if len(parts) == 0 {
		return "no topology data"
	}
	return strings.Join(parts, ", ")
}

func emitProgress(cb ProgressCallback, ev CollectionProgressEvent) {
	if cb != nil {
		cb(ev)
	}
}

// CollectNetworkMultiProtocol runs configured SNMP, gNMI, and SSH collectors for a NetworkEnt,
// streaming live progress events and returning per-protocol diagnostics.
func CollectNetworkMultiProtocol(
	ctx context.Context,
	store datastore.DataStore,
	nw *datastore.NetworkEnt,
	now int64,
	current, total int,
	onProgress ProgressCallback,
) *MultiCollectOutcome {
	out := &MultiCollectOutcome{
		IfNames: make(map[int]string),
	}
	if nw == nil {
		return out
	}
	tID := "NET:" + nw.ID
	tName := firstNonEmpty(nw.Name, nw.IP, nw.ID)
	snmpYieldedRich := false

	// 1. SNMP
	if canUseNetworkSNMP(nw) {
		emitProgress(onProgress, CollectionProgressEvent{
			Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nw.IP,
			Protocol: "snmp", Status: "running", Message: "Collecting via SNMP...",
			Current: current, Total: total,
		})
		start := time.Now()
		col, err := collectOneManagedNetworkWithErr(nw, now)
		durMs := time.Since(start).Milliseconds()
		if err != nil {
			diag := CollectionDiagnostic{
				TargetID: tID, TargetName: tName, TargetIP: nw.IP,
				Protocol: "snmp", Status: "error", Message: err.Error(), DurationMs: durMs,
			}
			out.Diagnostics = append(out.Diagnostics, diag)
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nw.IP,
				Protocol: "snmp", Status: "error", Message: diag.Message,
				Current: current, Total: total, DurationMs: durMs,
			})
		} else if col != nil {
			out.AnySucceeded = true
			out.Identities = append(out.Identities, col.Identity)
			out.Evidences = append(out.Evidences, col.Evidences...)
			out.LAGBundles = append(out.LAGBundles, col.LAGBundles...)
			out.FDBEntries = append(out.FDBEntries, col.FDBEntries...)
			for k, v := range col.IfNames {
				out.IfNames[k] = v
			}
			out.UnregisteredNets = append(out.UnregisteredNets, col.UnregisteredNets...)
			if len(col.Evidences) > 0 || len(col.FDBEntries) > 0 {
				snmpYieldedRich = true
			}
			summary := summarizeEvidences(col.Evidences, len(col.FDBEntries), len(col.IfNames), len(col.LAGBundles))
			diag := CollectionDiagnostic{
				TargetID: tID, TargetName: tName, TargetIP: nw.IP,
				Protocol: "snmp", Status: "ok", Message: summary, DurationMs: durMs,
			}
			out.Diagnostics = append(out.Diagnostics, diag)
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nw.IP,
				Protocol: "snmp", Status: "ok", Message: summary,
				Current: current, Total: total, DurationMs: durMs,
			})
		}
	}

	synNode := syntheticNodeFromNetwork(nw)

	// 2. gNMI (OpenConfig)
	if ctx.Err() == nil && canUseGNMI(nw.IP, nw.GNMIPort, nw.GNMIUser) {
		emitProgress(onProgress, CollectionProgressEvent{
			Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nw.IP,
			Protocol: "gnmi", Status: "running", Message: "Collecting via gNMI...",
			Current: current, Total: total,
		})
		start := time.Now()
		gnmiCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		res, err := CollectGNMITopology(gnmiCtx, nil, synNode, now)
		cancel()
		durMs := time.Since(start).Milliseconds()
		if err != nil {
			diag := CollectionDiagnostic{
				TargetID: tID, TargetName: tName, TargetIP: nw.IP,
				Protocol: "gnmi", Status: "error", Message: err.Error(), DurationMs: durMs,
			}
			out.Diagnostics = append(out.Diagnostics, diag)
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nw.IP,
				Protocol: "gnmi", Status: "error", Message: diag.Message,
				Current: current, Total: total, DurationMs: durMs,
			})
		} else if res != nil {
			out.AnySucceeded = true
			out.Identities = append(out.Identities, res.Identities...)
			out.Evidences = append(out.Evidences, res.Evidences...)
			out.LAGBundles = append(out.LAGBundles, res.LAGs...)
			summary := summarizeEvidences(res.Evidences, 0, 0, len(res.LAGs))
			diag := CollectionDiagnostic{
				TargetID: tID, TargetName: tName, TargetIP: nw.IP,
				Protocol: "gnmi", Status: "ok", Message: summary, DurationMs: durMs,
			}
			out.Diagnostics = append(out.Diagnostics, diag)
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nw.IP,
				Protocol: "gnmi", Status: "ok", Message: summary,
				Current: current, Total: total, DurationMs: durMs,
			})
		}
	}

	// 3. SSH read-only fallback / supplement
	if ctx.Err() == nil && canUseSSH(nw.IP, nw.SSHUser, nw.CredentialID, nw.SSHAuthMode) {
		if snmpYieldedRich {
			diag := CollectionDiagnostic{
				TargetID: tID, TargetName: tName, TargetIP: nw.IP,
				Protocol: "ssh", Status: "skipped", Message: "SNMP succeeded",
			}
			out.Diagnostics = append(out.Diagnostics, diag)
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nw.IP,
				Protocol: "ssh", Status: "skipped", Message: diag.Message,
				Current: current, Total: total,
			})
		} else {
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nw.IP,
				Protocol: "ssh", Status: "running", Message: "Collecting via SSH...",
				Current: current, Total: total,
			})
			start := time.Now()
			sshCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			res, err := CollectSSHTopologyWithError(sshCtx, store, nil, synNode, "auto", now)
			cancel()
			durMs := time.Since(start).Milliseconds()
			if err != nil {
				diag := CollectionDiagnostic{
					TargetID: tID, TargetName: tName, TargetIP: nw.IP,
					Protocol: "ssh", Status: "error", Message: err.Error(), DurationMs: durMs,
				}
				out.Diagnostics = append(out.Diagnostics, diag)
				emitProgress(onProgress, CollectionProgressEvent{
					Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nw.IP,
					Protocol: "ssh", Status: "error", Message: diag.Message,
					Current: current, Total: total, DurationMs: durMs,
				})
			} else if res != nil {
				out.AnySucceeded = true
				out.Identities = append(out.Identities, res.Identities...)
				out.Evidences = append(out.Evidences, res.Evidences...)
				out.LAGBundles = append(out.LAGBundles, res.LAGs...)
				summary := summarizeEvidences(res.Evidences, 0, 0, len(res.LAGs))
				diag := CollectionDiagnostic{
					TargetID: tID, TargetName: tName, TargetIP: nw.IP,
					Protocol: "ssh", Status: "ok", Message: summary, DurationMs: durMs,
				}
				out.Diagnostics = append(out.Diagnostics, diag)
				emitProgress(onProgress, CollectionProgressEvent{
					Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nw.IP,
					Protocol: "ssh", Status: "ok", Message: summary,
					Current: current, Total: total, DurationMs: durMs,
				})
			}
		}
	}

	return out
}

// CollectNodeMultiProtocol runs configured SNMP, gNMI, and SSH collectors directly against a regular NodeEnt,
// streaming live progress events and returning per-protocol diagnostics.
func CollectNodeMultiProtocol(
	ctx context.Context,
	store datastore.DataStore,
	nd *datastore.NodeEnt,
	now int64,
	current, total int,
	onProgress ProgressCallback,
) *MultiCollectOutcome {
	out := &MultiCollectOutcome{
		IfNames: make(map[int]string),
	}
	if nd == nil {
		return out
	}
	tID := nd.ID
	tName := firstNonEmpty(nd.Name, nd.IP, nd.ID)
	snmpYieldedRich := false

	// 1. SNMP
	if canUseNodeSNMP(nd) {
		emitProgress(onProgress, CollectionProgressEvent{
			Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nd.IP,
			Protocol: "snmp", Status: "running", Message: "Collecting via SNMP...",
			Current: current, Total: total,
		})
		start := time.Now()
		col, err := collectOneSNMPNodeWithErr(nd, now)
		durMs := time.Since(start).Milliseconds()
		if err != nil {
			diag := CollectionDiagnostic{
				TargetID: tID, TargetName: tName, TargetIP: nd.IP,
				Protocol: "snmp", Status: "error", Message: err.Error(), DurationMs: durMs,
			}
			out.Diagnostics = append(out.Diagnostics, diag)
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nd.IP,
				Protocol: "snmp", Status: "error", Message: diag.Message,
				Current: current, Total: total, DurationMs: durMs,
			})
		} else if col != nil {
			out.AnySucceeded = true
			out.Identities = append(out.Identities, col.Identity)
			out.Evidences = append(out.Evidences, col.Evidences...)
			out.LAGBundles = append(out.LAGBundles, col.LAGBundles...)
			for k, v := range col.IfNames {
				out.IfNames[k] = v
			}
			out.UnregisteredNets = append(out.UnregisteredNets, col.UnregisteredNets...)
			if len(col.Evidences) > 0 {
				snmpYieldedRich = true
			}
			summary := summarizeEvidences(col.Evidences, 0, len(col.IfNames), len(col.LAGBundles))
			diag := CollectionDiagnostic{
				TargetID: tID, TargetName: tName, TargetIP: nd.IP,
				Protocol: "snmp", Status: "ok", Message: summary, DurationMs: durMs,
			}
			out.Diagnostics = append(out.Diagnostics, diag)
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nd.IP,
				Protocol: "snmp", Status: "ok", Message: summary,
				Current: current, Total: total, DurationMs: durMs,
			})
		}
	}

	// 2. gNMI
	if ctx.Err() == nil && canUseGNMI(nd.IP, nd.GNMIPort, nd.GNMIUser) {
		emitProgress(onProgress, CollectionProgressEvent{
			Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nd.IP,
			Protocol: "gnmi", Status: "running", Message: "Collecting via gNMI...",
			Current: current, Total: total,
		})
		start := time.Now()
		gnmiCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		res, err := CollectGNMITopology(gnmiCtx, nil, nd, now)
		cancel()
		durMs := time.Since(start).Milliseconds()
		if err != nil {
			diag := CollectionDiagnostic{
				TargetID: tID, TargetName: tName, TargetIP: nd.IP,
				Protocol: "gnmi", Status: "error", Message: err.Error(), DurationMs: durMs,
			}
			out.Diagnostics = append(out.Diagnostics, diag)
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nd.IP,
				Protocol: "gnmi", Status: "error", Message: diag.Message,
				Current: current, Total: total, DurationMs: durMs,
			})
		} else if res != nil {
			out.AnySucceeded = true
			out.Identities = append(out.Identities, res.Identities...)
			out.Evidences = append(out.Evidences, res.Evidences...)
			out.LAGBundles = append(out.LAGBundles, res.LAGs...)
			summary := summarizeEvidences(res.Evidences, 0, 0, len(res.LAGs))
			diag := CollectionDiagnostic{
				TargetID: tID, TargetName: tName, TargetIP: nd.IP,
				Protocol: "gnmi", Status: "ok", Message: summary, DurationMs: durMs,
			}
			out.Diagnostics = append(out.Diagnostics, diag)
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nd.IP,
				Protocol: "gnmi", Status: "ok", Message: summary,
				Current: current, Total: total, DurationMs: durMs,
			})
		}
	}

	// 3. SSH
	if ctx.Err() == nil && canUseSSH(nd.IP, nd.SSHUser, nd.CredentialID, nd.SSHAuthMode) {
		if snmpYieldedRich {
			diag := CollectionDiagnostic{
				TargetID: tID, TargetName: tName, TargetIP: nd.IP,
				Protocol: "ssh", Status: "skipped", Message: "SNMP succeeded",
			}
			out.Diagnostics = append(out.Diagnostics, diag)
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nd.IP,
				Protocol: "ssh", Status: "skipped", Message: diag.Message,
				Current: current, Total: total,
			})
		} else {
			emitProgress(onProgress, CollectionProgressEvent{
				Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nd.IP,
				Protocol: "ssh", Status: "running", Message: "Collecting via SSH...",
				Current: current, Total: total,
			})
			start := time.Now()
			sshCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			res, err := CollectSSHTopologyWithError(sshCtx, store, nil, nd, "auto", now)
			cancel()
			durMs := time.Since(start).Milliseconds()
			if err != nil {
				diag := CollectionDiagnostic{
					TargetID: tID, TargetName: tName, TargetIP: nd.IP,
					Protocol: "ssh", Status: "error", Message: err.Error(), DurationMs: durMs,
				}
				out.Diagnostics = append(out.Diagnostics, diag)
				emitProgress(onProgress, CollectionProgressEvent{
					Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nd.IP,
					Protocol: "ssh", Status: "error", Message: diag.Message,
					Current: current, Total: total, DurationMs: durMs,
				})
			} else if res != nil {
				out.AnySucceeded = true
				out.Identities = append(out.Identities, res.Identities...)
				out.Evidences = append(out.Evidences, res.Evidences...)
				out.LAGBundles = append(out.LAGBundles, res.LAGs...)
				summary := summarizeEvidences(res.Evidences, 0, 0, len(res.LAGs))
				diag := CollectionDiagnostic{
					TargetID: tID, TargetName: tName, TargetIP: nd.IP,
					Protocol: "ssh", Status: "ok", Message: summary, DurationMs: durMs,
				}
				out.Diagnostics = append(out.Diagnostics, diag)
				emitProgress(onProgress, CollectionProgressEvent{
					Phase: "collect", TargetID: tID, TargetName: tName, TargetIP: nd.IP,
					Protocol: "ssh", Status: "ok", Message: summary,
					Current: current, Total: total, DurationMs: durMs,
				})
			}
		}
	}

	return out
}

func isFatalSSHError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, pat := range []string{
		"connect failed",
		"handshake failed",
		"unable to authenticate",
		"no ssh authentication",
		"host key",
		"invalid node ssh",
		"connection refused",
		"i/o timeout",
		"no route to host",
		"session failed",
		"context deadline",
		"keys are insecure",
	} {
		if strings.Contains(msg, pat) {
			return true
		}
	}
	return false
}

// CollectSSHTopologyWithError runs CollectSSHTopology and propagates connection/auth failures
// immediately when a fatal SSH error occurs, and auto-falls back between Linux and Cisco/Arista CLI.
func CollectSSHTopologyWithError(ctx context.Context, store datastore.DataStore, runner SSHCommandRunner, node *datastore.NodeEnt, profile string, now int64) (*CollectResult, error) {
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
		if strings.Contains(strings.ToLower(node.Icon), "linux") ||
			strings.Contains(strings.ToLower(node.Descr), "linux") ||
			strings.Contains(strings.ToLower(node.Descr), "ubuntu") ||
			strings.Contains(strings.ToLower(node.Descr), "debian") {
			prof = "linux"
		} else {
			prof = "cisco"
		}
	}

	var firstErr, fatalErr error
	anyOK := false
	runCmd := func(cmd string) (string, bool) {
		if fatalErr != nil || ctx.Err() != nil {
			return "", false
		}
		out, err := runner.Run(ctx, node, cmd)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if isFatalSSHError(err) {
				fatalErr = err
			}
			return "", false
		}
		anyOK = true
		return out, strings.TrimSpace(out) != ""
	}

	runLinux := func() {
		if out, ok := runCmd("lldpctl -f json"); ok {
			res.Evidences = append(res.Evidences, ParseLinuxLLDPCTLJSON(srcRef, out, now)...)
		}
		if out, ok := runCmd("ip -j neigh"); ok {
			res.Evidences = append(res.Evidences, ParseLinuxIPNeighJSON(srcRef, out, now)...)
		}
	}

	runCisco := func() {
		if out, ok := runCmd("show lldp neighbors detail"); ok {
			res.Evidences = append(res.Evidences, ParseCiscoLLDPNeighborsDetail(srcRef, out, now)...)
		}
		if out, ok := runCmd("show cdp neighbors detail"); ok {
			res.Evidences = append(res.Evidences, ParseCiscoCDPNeighborsDetail(srcRef, out, now)...)
		}
		if out, ok := runCmd("show etherchannel summary"); ok {
			res.LAGs = append(res.LAGs, ParseCiscoEtherChannelSummary(srcRef, out)...)
		}
		if out, ok := runCmd("show ip ospf neighbor"); ok {
			res.Evidences = append(res.Evidences, ParseCiscoOSPFNeighbor(srcRef, out, now)...)
		}
		if out, ok := runCmd("show ip bgp summary"); ok {
			res.Evidences = append(res.Evidences, ParseCiscoBGPSummary(srcRef, out, now)...)
		}
	}

	isAuto := profile == "" || strings.EqualFold(profile, "auto")
	switch prof {
	case "linux":
		runLinux()
		if fatalErr == nil && isAuto && len(res.Evidences) == 0 {
			runCisco()
		}
	default:
		runCisco()
		if fatalErr == nil && isAuto && len(res.Evidences) == 0 {
			runLinux()
		}
	}

	if fatalErr != nil {
		return nil, fatalErr
	}
	if !anyOK && firstErr != nil {
		return nil, firstErr
	}
	return res, nil
}

// FetchNetworkPortsMultiProtocol attempts SNMP first (unless SnmpMode == "none"),
// then falls back to gNMI (/interfaces/interface) and SSH (show interfaces status / ip -j link).
func FetchNetworkPortsMultiProtocol(ctx context.Context, store datastore.DataStore, nw *datastore.NetworkEnt, timeoutSec, retries int) ([]datastore.PortEnt, error) {
	if nw == nil {
		return nil, fmt.Errorf("network is nil")
	}
	var lastErr error
	if canUseNetworkSNMP(nw) {
		ports, err := FetchNetworkPorts(ctx, nw, timeoutSec, retries)
		if err == nil && len(ports) > 0 {
			return ports, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	synNode := syntheticNodeFromNetwork(nw)
	if canUseGNMI(nw.IP, nw.GNMIPort, nw.GNMIUser) {
		if ports, err := fetchPortsViaGNMI(ctx, synNode); err == nil && len(ports) > 0 {
			nw.Error = ""
			return ports, nil
		} else if err != nil {
			lastErr = err
		}
	}
	if canUseSSH(nw.IP, nw.SSHUser, nw.CredentialID, nw.SSHAuthMode) {
		if ports, err := fetchPortsViaSSH(ctx, store, synNode); err == nil && len(ports) > 0 {
			nw.Error = ""
			return ports, nil
		} else if err != nil {
			lastErr = err
		}
	}
	if lastErr != nil {
		nw.Error = lastErr.Error()
		return nil, lastErr
	}
	return nil, fmt.Errorf("no SNMP, gNMI, or SSH credentials configured on this network")
}

func fetchPortsViaGNMI(ctx context.Context, node *datastore.NodeEnt) ([]datastore.PortEnt, error) {
	getter := newOpenConfigGNMIGetter(node)
	gCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := getter.GetJSON(gCtx, ocPathInterfaces)
	if err != nil {
		return nil, err
	}
	return parsePortsFromOpenConfigInterfaces(raw), nil
}

func parsePortsFromOpenConfigInterfaces(raw []byte) []datastore.PortEnt {
	var wrapper struct {
		Interfaces []struct {
			Name  string `json:"name"`
			State struct {
				OperStatus string `json:"oper-status"`
				IfIndex    int    `json:"ifindex"`
			} `json:"state"`
		} `json:"openconfig-interfaces:interface"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return nil
	}
	var ports []datastore.PortEnt
	for _, ifc := range wrapper.Interfaces {
		name := strings.TrimSpace(ifc.Name)
		if name == "" || strings.EqualFold(name, "lo") || strings.HasPrefix(strings.ToLower(name), "loopback") {
			continue
		}
		idx := len(ports)
		idxStr := fmt.Sprintf("%d", ifc.State.IfIndex)
		if ifc.State.IfIndex <= 0 {
			idxStr = fmt.Sprintf("%d", idx+1)
		}
		st := "down"
		if strings.EqualFold(ifc.State.OperStatus, "UP") {
			st = "up"
		}
		ports = append(ports, datastore.PortEnt{
			ID:    idxStr,
			Name:  name,
			Index: idxStr,
			State: st,
			X:     idx % 24,
			Y:     idx / 24,
		})
	}
	return ports
}

func fetchPortsViaSSH(ctx context.Context, store datastore.DataStore, node *datastore.NodeEnt) ([]datastore.PortEnt, error) {
	res := sshops.ExecuteCommand(ctx, store, node, "show interfaces status", 22, 10)
	if res.OK && strings.TrimSpace(res.Output) != "" {
		if ports := parsePortsFromCiscoInterfacesStatus(res.Output); len(ports) > 0 {
			return ports, nil
		}
	}
	res2 := sshops.ExecuteCommand(ctx, store, node, "ip -j link", 22, 10)
	if res2.OK && strings.TrimSpace(res2.Output) != "" {
		if ports := parsePortsFromLinuxIPLink(res2.Output); len(ports) > 0 {
			return ports, nil
		}
	}
	if !res.OK {
		return nil, fmt.Errorf("ssh port query failed: %s", res.Error)
	}
	return nil, fmt.Errorf("ssh returned no parseable interfaces")
}

func parsePortsFromCiscoInterfacesStatus(output string) []datastore.PortEnt {
	var ports []datastore.PortEnt
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		name := fields[0]
		if strings.EqualFold(name, "Port") || strings.HasPrefix(name, "---") {
			continue
		}
		st := "down"
		for _, f := range fields[1:] {
			lf := strings.ToLower(f)
			if lf == "connected" || lf == "up" {
				st = "up"
				break
			}
		}
		idx := len(ports)
		idxStr := fmt.Sprintf("%d", idx+1)
		ports = append(ports, datastore.PortEnt{
			ID:    idxStr,
			Name:  name,
			Index: idxStr,
			State: st,
			X:     idx % 24,
			Y:     idx / 24,
		})
	}
	return ports
}

func parsePortsFromLinuxIPLink(output string) []datastore.PortEnt {
	var links []struct {
		IfIndex   int    `json:"ifindex"`
		IfName    string `json:"ifname"`
		OperState string `json:"operstate"`
	}
	if err := json.Unmarshal([]byte(output), &links); err != nil {
		return nil
	}
	var ports []datastore.PortEnt
	for _, l := range links {
		if l.IfName == "" || l.IfName == "lo" {
			continue
		}
		idx := len(ports)
		idxStr := fmt.Sprintf("%d", l.IfIndex)
		if l.IfIndex <= 0 {
			idxStr = fmt.Sprintf("%d", idx+1)
		}
		st := "down"
		if strings.EqualFold(l.OperState, "UP") {
			st = "up"
		}
		ports = append(ports, datastore.PortEnt{
			ID:    idxStr,
			Name:  l.IfName,
			Index: idxStr,
			State: st,
			X:     idx % 24,
			Y:     idx / 24,
		})
	}
	return ports
}
