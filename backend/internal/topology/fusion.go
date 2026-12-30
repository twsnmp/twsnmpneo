package topology

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// StrictConfidenceThreshold is the fused score at or above which a link is classified as "strict".
	StrictConfidenceThreshold = 0.85
	// CandidateConfidenceThreshold is the minimum score to include a link as a candidate.
	CandidateConfidenceThreshold = 0.40
	// UnidirMismatchScore is applied when LLDP/CDP is seen only from one side although the peer was also polled.
	UnidirMismatchScore = 0.55
	// UnidirUnpolledScore is applied when LLDP/CDP is seen from one side and the peer was not SNMP/gNMI polled.
	UnidirUnpolledScore = 0.70
)

// FusionOptions configures EvidenceFusionEngine behavior.
type FusionOptions struct {
	Now              time.Time
	CollectedDevices map[string]bool // CanonicalDevice.IDs whose neighbor tables were actively collected
	LAGBundles       []LAGBundle
	MinScore         float64 // Defaults to CandidateConfidenceThreshold if <= 0
}

// FusionResult holds fused topology links along with diagnostics about suppressed contradictions.
type FusionResult struct {
	Links               []ResolvedLink
	SuppressedEvidences []TopologyEvidence
}

type normalizedEvidence struct {
	raw        TopologyEvidence
	layer      LayerType
	srcCanon   string
	dstCanon   string
	srcPort    string
	dstPort    string
	lagMembers []string
	vlans      []int
}

// FuseEvidences resolves device identities, aggregates LAG member ports, performs 2-pass
// bidirectional LLDP/CDP verification, suppresses contradictory indirect L2 learnings, and
// computes fused confidence scores via time-decayed Noisy-OR.
func FuseEvidences(resolver *EntityResolver, evidences []TopologyEvidence, opts FusionOptions) *FusionResult {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	minScore := opts.MinScore
	if minScore <= 0 {
		minScore = CandidateConfidenceThreshold
	}

	// Build LAG member lookup: (canonicalID, normalizedMemberPort) -> LAGBundle
	lagLookup := make(map[string]LAGBundle)
	for _, b := range opts.LAGBundles {
		dev := resolver.ResolveRef(b.DeviceID)
		canonID := b.DeviceID
		if dev != nil {
			canonID = dev.ID
		}
		for _, m := range b.MemberPorts {
			for _, key := range []string{m.PortID, m.PortName, strconv.Itoa(m.IfIndex)} {
				k := strings.ToLower(strings.TrimSpace(key))
				if k != "" && k != "0" {
					lagLookup[canonID+"|"+k] = b
				}
			}
		}
	}

	// Pass 1: Normalize device refs, remove self-loops, map LAG member ports to bundle ports.
	normList := make([]normalizedEvidence, 0, len(evidences))
	for _, ev := range evidences {
		layer := ev.Layer
		if layer == "" {
			layer = LayerL2Physical
		}
		srcDev := resolver.ResolveRef(ev.SrcDevice)
		dstDev := resolver.ResolveRef(ev.DstDevice)
		if dstDev == nil && ev.Metadata != nil {
			for _, key := range []string{"man_ip", "ip", "sys_name", "device_id", "chassis_id", "mac", "peer_ip", "nexthop"} {
				if v := strings.TrimSpace(ev.Metadata[key]); v != "" {
					if d := resolver.ResolveRef(v); d != nil {
						dstDev = d
						break
					}
				}
			}
		}
		srcCanon := ev.SrcDevice
		if srcDev != nil {
			srcCanon = srcDev.ID
		}
		dstCanon := ev.DstDevice
		if dstDev != nil {
			dstCanon = dstDev.ID
		}
		if srcCanon == "" || dstCanon == "" || srcCanon == dstCanon {
			continue // Drop unresolved or physical self-loop
		}

		ne := normalizedEvidence{
			raw:      ev,
			layer:    layer,
			srcCanon: srcCanon,
			dstCanon: dstCanon,
			srcPort:  strings.TrimSpace(ev.SrcPort),
			dstPort:  strings.TrimSpace(ev.DstPort),
		}
		if ne.raw.BaseScore <= 0 {
			ne.raw.BaseScore = DefaultBaseScore(ev.Source)
		}

		// Extract VLAN metadata if present
		if ev.Metadata != nil {
			if vStr := ev.Metadata["vlan"]; vStr != "" {
				for _, part := range strings.Split(vStr, ",") {
					if v, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && v > 0 {
						ne.vlans = append(ne.vlans, v)
					}
				}
			}
		}

		// Map physical member ports to parent LAG bundle if applicable
		if layer == LayerL2Physical {
			if ne.srcPort != "" {
				if b, ok := lagLookup[srcCanon+"|"+strings.ToLower(ne.srcPort)]; ok {
					ne.lagMembers = append(ne.lagMembers, ne.srcPort)
					if b.AggPortID != "" {
						ne.srcPort = b.AggPortID
					} else if b.AggPortName != "" {
						ne.srcPort = b.AggPortName
					}
				}
			}
			if ne.dstPort != "" {
				if b, ok := lagLookup[dstCanon+"|"+strings.ToLower(ne.dstPort)]; ok {
					ne.lagMembers = append(ne.lagMembers, ne.dstPort)
					if b.AggPortID != "" {
						ne.dstPort = b.AggPortID
					} else if b.AggPortName != "" {
						ne.dstPort = b.AggPortName
					}
				}
			}
		}

		normList = append(normList, ne)
	}

	// Pass 2: Bidirectional LLDP / CDP verification.
	// Index directed LLDP/CDP observations by (proto, srcCanon, dstCanon)
	type dirKey struct {
		proto string // "lldp" | "cdp"
		src   string
		dst   string
	}
	dirObserved := make(map[dirKey][]normalizedEvidence)
	for _, ne := range normList {
		proto := neighborProto(ne.raw.Source)
		if proto == "" {
			continue
		}
		k := dirKey{proto: proto, src: ne.srcCanon, dst: ne.dstCanon}
		dirObserved[k] = append(dirObserved[k], ne)
	}

	for i := range normList {
		ne := &normList[i]
		proto := neighborProto(ne.raw.Source)
		if proto == "" {
			continue
		}
		if ne.raw.Source == SourceLLDPBidir || ne.raw.Source == SourceCDPBidir {
			continue
		}
		revList := dirObserved[dirKey{proto: proto, src: ne.dstCanon, dst: ne.srcCanon}]
		matchedBidir := false
		for _, rev := range revList {
			// Bidirectional match: peer reports us back, and ports do not conflict when both are known.
			if portsCompatible(ne.srcPort, rev.dstPort) && portsCompatible(ne.dstPort, rev.srcPort) {
				matchedBidir = true
				if ne.dstPort == "" && rev.srcPort != "" {
					ne.dstPort = rev.srcPort
				}
				break
			}
		}
		if matchedBidir {
			if proto == "lldp" {
				ne.raw.Source = SourceLLDPBidir
				ne.raw.BaseScore = DefaultBaseScore(SourceLLDPBidir)
			} else {
				ne.raw.Source = SourceCDPBidir
				ne.raw.BaseScore = DefaultBaseScore(SourceCDPBidir)
			}
			ne.raw.Direction = "bidir"
		} else {
			// Unidirectional: demote more strongly if peer was also actively collected.
			if opts.CollectedDevices != nil && opts.CollectedDevices[ne.dstCanon] {
				ne.raw.BaseScore = math.Min(ne.raw.BaseScore, UnidirMismatchScore)
			} else {
				ne.raw.BaseScore = math.Min(ne.raw.BaseScore, UnidirUnpolledScore)
			}
		}
	}

	// Pass 3: Identify occupied L2 uplink/confirmed ports, confirmed L2 device pairs,
	// and non-network endpoints that already have a strong L2 link (LLDP/CDP/FDB-Edge)
	// to suppress contradictory indirect FDB/ARP/Subnet edges.
	// Key: (canonID, normalizedPort) -> set of confirmed neighbor canonIDs
	confirmedPorts := make(map[string]map[string]bool)
	confirmedL2Pairs := make(map[string]bool)
	endpointHasStrongL2 := make(map[string]bool)
	recordConfirmed := func(dev, port, peer string) {
		p := strings.ToLower(strings.TrimSpace(port))
		if dev == "" || p == "" {
			return
		}
		k := dev + "|" + p
		if confirmedPorts[k] == nil {
			confirmedPorts[k] = make(map[string]bool)
		}
		confirmedPorts[k][peer] = true
	}

	for _, ne := range normList {
		if ne.layer != LayerL2Physical {
			continue
		}
		if isAuthoritativeL2Source(ne.raw.Source) || ne.raw.Source == SourceFDBEdge {
			if d := resolver.LookupByCanonicalID(ne.srcCanon); d != nil && d.NetworkID == "" {
				endpointHasStrongL2[ne.srcCanon] = true
			}
			if d := resolver.LookupByCanonicalID(ne.dstCanon); d != nil && d.NetworkID == "" {
				endpointHasStrongL2[ne.dstCanon] = true
			}
		}
		if isAuthoritativeL2Source(ne.raw.Source) {
			recordConfirmed(ne.srcCanon, ne.srcPort, ne.dstCanon)
			recordConfirmed(ne.dstCanon, ne.dstPort, ne.srcCanon)
			a, b := ne.srcCanon, ne.dstCanon
			if a > b {
				a, b = b, a
			}
			confirmedL2Pairs[a+"|"+b] = true
		}
	}

	// Group surviving evidences by canonical undirected edge key (layer, endpointA, endpointB)
	type edgeGroup struct {
		layer      LayerType
		canonA     string
		portA      string
		canonB     string
		portB      string
		evidences  []normalizedEvidence
		lagMembers map[string]bool
		vlans      map[int]bool
	}
	groups := make(map[string]*edgeGroup)
	var groupKeys []string
	res := &FusionResult{}

	for _, ne := range normList {
		// Suppress indirect L2 learning (FDB/ARP/NDP/Subnet) on a port already confirmed to connect to a different neighbor,
		// between a device pair that already has an authoritative L2 link,
		// or for a host endpoint that already has an authoritative / FDB-Edge L2 attachment.
		if ne.layer == LayerL2Physical && isIndirectL2Source(ne.raw.Source) {
			pa, pb := ne.srcCanon, ne.dstCanon
			if pa > pb {
				pa, pb = pb, pa
			}
			isWeakARPOrSubnet := ne.raw.Source == SourceARP || ne.raw.Source == SourceNDP || ne.raw.Source == SourceSubnet
			if confirmedL2Pairs[pa+"|"+pb] ||
				(isWeakARPOrSubnet && (endpointHasStrongL2[ne.srcCanon] || endpointHasStrongL2[ne.dstCanon])) ||
				isPortOccupiedByOther(confirmedPorts, ne.srcCanon, ne.srcPort, ne.dstCanon) ||
				isPortOccupiedByOther(confirmedPorts, ne.dstCanon, ne.dstPort, ne.srcCanon) {
				res.SuppressedEvidences = append(res.SuppressedEvidences, ne.raw)
				continue
			}
		}

		// Canonical endpoint ordering (A <= B) so A->B and B->A fuse into one link
		cA, pA, cB, pB := ne.srcCanon, ne.srcPort, ne.dstCanon, ne.dstPort
		if cA > cB || (cA == cB && pA > pB) {
			cA, pA, cB, pB = cB, pB, cA, pA
		}

		// Group key: for L2 physical links between two devices, merge when ports match or one side is unspecified.
		// Only split parallel non-LAG links by port for authoritative L2 sources (LLDP/CDP/gNMI/SSH);
		// indirect sources (ARP/NDP/FDB/Subnet) and L3/Flow links always collapse into one edge per device pair.
		key := fmt.Sprintf("%s|%s|%s", ne.layer, cA, cB)
		if ne.layer == LayerL2Physical && isAuthoritativeL2Source(ne.raw.Source) {
			if existing, ok := groups[key]; ok {
				if !portsCompatible(existing.portA, pA) || !portsCompatible(existing.portB, pB) {
					key = fmt.Sprintf("%s|%s:%s|%s:%s", ne.layer, cA, strings.ToLower(pA), cB, strings.ToLower(pB))
				}
			}
		}

		g, ok := groups[key]
		if !ok {
			g = &edgeGroup{
				layer:      ne.layer,
				canonA:     cA,
				portA:      pA,
				canonB:     cB,
				portB:      pB,
				lagMembers: make(map[string]bool),
				vlans:      make(map[int]bool),
			}
			groups[key] = g
			groupKeys = append(groupKeys, key)
		} else {
			if g.portA == "" && pA != "" {
				g.portA = pA
			}
			if g.portB == "" && pB != "" {
				g.portB = pB
			}
		}
		g.evidences = append(g.evidences, ne)
		for _, m := range ne.lagMembers {
			g.lagMembers[m] = true
		}
		for _, v := range ne.vlans {
			g.vlans[v] = true
		}
	}

	sort.Strings(groupKeys)

	// Pass 4: Compute Noisy-OR fused confidence score per edge group
	for _, k := range groupKeys {
		g := groups[k]

		// Deduplicate identical (source, direction) evidences keeping highest decayed weight
		bestBySrc := make(map[EvidenceSource]EvidenceSummary)
		for _, ne := range g.evidences {
			w := decayedScore(ne.raw.BaseScore, ne.raw.ObservedAt, ne.raw.TTLSeconds, now)
			detail := buildEvidenceDetail(ne.raw)
			prev, exists := bestBySrc[ne.raw.Source]
			if !exists || w > prev.Score {
				bestBySrc[ne.raw.Source] = EvidenceSummary{
					Source:     ne.raw.Source,
					Score:      roundScore(w),
					Detail:     detail,
					ObservedAt: ne.raw.ObservedAt,
				}
			}
		}

		// If LAG members were aggregated, add implicit LAG reinforcement
		var lagMembers []string
		for m := range g.lagMembers {
			lagMembers = append(lagMembers, m)
		}
		sort.Strings(lagMembers)
		if len(lagMembers) > 0 {
			if _, exists := bestBySrc[SourceLAG]; !exists {
				bestBySrc[SourceLAG] = EvidenceSummary{
					Source: SourceLAG,
					Score:  DefaultBaseScore(SourceLAG),
					Detail: strings.Join(lagMembers, ","),
				}
			}
		}

		// Noisy-OR: S = 1 - prod(1 - w_i)
		prodComplement := 1.0
		summaries := make([]EvidenceSummary, 0, len(bestBySrc))
		for _, sum := range bestBySrc {
			summaries = append(summaries, sum)
			prodComplement *= (1.0 - clamp01(sum.Score))
		}
		sort.Slice(summaries, func(i, j int) bool {
			if summaries[i].Score != summaries[j].Score {
				return summaries[i].Score > summaries[j].Score
			}
			return summaries[i].Source < summaries[j].Source
		})

		fused := roundScore(1.0 - prodComplement)
		if fused < minScore {
			continue
		}

		confidence := "speculative"
		if fused >= StrictConfidenceThreshold {
			confidence = "strict"
		}

		devA := resolver.LookupByCanonicalID(g.canonA)
		devB := resolver.LookupByCanonicalID(g.canonB)
		mapA := g.canonA
		if devA != nil {
			mapA = devA.MapID(g.layer)
		}
		mapB := g.canonB
		if devB != nil {
			mapB = devB.MapID(g.layer)
		}

		var vlans []int
		for v := range g.vlans {
			vlans = append(vlans, v)
		}
		sort.Ints(vlans)

		res.Links = append(res.Links, ResolvedLink{
			Layer:           g.layer,
			SrcCanonicalID:  g.canonA,
			DstCanonicalID:  g.canonB,
			SrcMapID:        mapA,
			SrcPort:         g.portA,
			DstMapID:        mapB,
			DstPort:         g.portB,
			ConfidenceScore: fused,
			Confidence:      confidence,
			Reason:          formatPrimaryReason(summaries, len(lagMembers) > 0),
			Evidences:       summaries,
			LAGMembers:      lagMembers,
			VLANs:           vlans,
		})
	}

	// Deterministic output ordering: highest confidence first, then layer & endpoints
	sort.Slice(res.Links, func(i, j int) bool {
		if res.Links[i].ConfidenceScore != res.Links[j].ConfidenceScore {
			return res.Links[i].ConfidenceScore > res.Links[j].ConfidenceScore
		}
		if res.Links[i].Layer != res.Links[j].Layer {
			return res.Links[i].Layer < res.Links[j].Layer
		}
		if res.Links[i].SrcMapID != res.Links[j].SrcMapID {
			return res.Links[i].SrcMapID < res.Links[j].SrcMapID
		}
		return res.Links[i].DstMapID < res.Links[j].DstMapID
	})

	return res
}

func neighborProto(src EvidenceSource) string {
	switch src {
	case SourceLLDPUnidir, SourceLLDPBidir:
		return "lldp"
	case SourceCDPUnidir, SourceCDPBidir:
		return "cdp"
	default:
		return ""
	}
}

func isAuthoritativeL2Source(src EvidenceSource) bool {
	switch src {
	case SourceLLDPBidir, SourceCDPBidir, SourceGNMILLDP, SourceSTP, SourceLAG:
		return true
	default:
		return false
	}
}

func isIndirectL2Source(src EvidenceSource) bool {
	switch src {
	case SourceFDBEdge, SourceFDBCascade, SourceARP, SourceNDP, SourceSubnet:
		return true
	default:
		return false
	}
}

func isPortOccupiedByOther(confirmed map[string]map[string]bool, dev, port, candidatePeer string) bool {
	p := strings.ToLower(strings.TrimSpace(port))
	if dev == "" || p == "" {
		return false
	}
	peers := confirmed[dev+"|"+p]
	if len(peers) == 0 {
		return false
	}
	// If candidatePeer itself is confirmed on this port, do not suppress (it reinforces the confirmed link).
	if peers[candidatePeer] {
		return false
	}
	return true
}

func portsCompatible(a, b string) bool {
	na := normalizePortToken(a)
	nb := normalizePortToken(b)
	if na == "" || nb == "" {
		return true
	}
	return na == nb
}

func normalizePortToken(p string) string {
	s := strings.ToLower(strings.TrimSpace(p))
	if s == "" {
		return ""
	}
	// Normalize common Cisco/vendor short vs long interface names for bidirectional comparison
	replacements := []struct{ prefix, short string }{
		{"gigabitethernet", "gi"},
		{"tengigabitethernet", "te"},
		{"fastethernet", "fa"},
		{"fortygigabitethernet", "fo"},
		{"hundredgigabitethernet", "hu"},
		{"port-channel", "po"},
		{"ethernet", "eth"},
	}
	for _, r := range replacements {
		if strings.HasPrefix(s, r.prefix) {
			return r.short + strings.TrimPrefix(s, r.prefix)
		}
	}
	return s
}

func decayedScore(base float64, observedAt int64, ttlSeconds int, now time.Time) float64 {
	base = clamp01(base)
	if observedAt <= 0 || ttlSeconds <= 0 {
		return base
	}
	ageSec := now.Sub(time.Unix(0, observedAt)).Seconds()
	if ageSec <= 0 {
		return base
	}
	// Exponential half-life decay with floor at 0.2 of base score
	decay := math.Exp(-math.Ln2 * (ageSec / float64(ttlSeconds)))
	if decay < 0.2 {
		decay = 0.2
	}
	return clamp01(base * decay)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func roundScore(v float64) float64 {
	return math.Round(clamp01(v)*1000) / 1000
}

func buildEvidenceDetail(ev TopologyEvidence) string {
	if len(ev.Metadata) == 0 {
		return ""
	}
	keys := make([]string, 0, len(ev.Metadata))
	for k := range ev.Metadata {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		if v := ev.Metadata[k]; v != "" {
			parts = append(parts, k+"="+v)
		}
	}
	return strings.Join(parts, " ")
}

func formatPrimaryReason(summaries []EvidenceSummary, hasLAG bool) string {
	if len(summaries) == 0 {
		return "Unknown"
	}
	top := summaries[0]
	label := ""
	switch top.Source {
	case SourceLLDPBidir:
		label = "LLDP (Bidir)"
	case SourceLLDPUnidir:
		label = "LLDP (Unidir)"
	case SourceCDPBidir:
		label = "CDP (Bidir)"
	case SourceCDPUnidir:
		label = "CDP (Unidir)"
	case SourceGNMILLDP:
		label = "gNMI"
	case SourceLAG:
		label = "LAG"
	case SourceSTP:
		label = "STP"
	case SourceFDBEdge:
		label = "FDB"
	case SourceFDBCascade:
		if top.Detail != "" {
			label = "FDB (" + top.Detail + ")"
		} else {
			label = "FDB"
		}
	case SourceOSPF:
		label = "OSPF"
	case SourceBGP:
		label = "BGP"
	case SourceISIS:
		label = "IS-IS"
	case SourceRouteNextHop:
		label = "Route"
	case SourceNDP:
		label = "IPv6 NDP"
	case SourceARP:
		label = "ARP"
	case SourceSubnet:
		label = "Subnet"
	case SourceSSHCLI:
		label = "SSH"
	case SourceTwAgent:
		label = "twagentneo"
	case SourceFlow:
		label = "Flow"
	case SourceOTel:
		label = "OTel"
	case SourceTraceroute:
		label = "Traceroute"
	default:
		label = string(top.Source)
	}
	if hasLAG && top.Source != SourceLAG {
		label = "LAG+" + label
	}
	return label
}
