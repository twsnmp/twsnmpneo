package topology

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/ping"
)

// HopProbeResult represents a single TTL probe response along a traceroute path.
type HopProbeResult struct {
	TTL     int
	HopIP   string
	Reached bool
	RTTNs   int64
}

// HopProber abstracts ICMP/UDP TTL probing for production and unit tests.
type HopProber interface {
	Probe(ctx context.Context, targetIP string, ttl int, timeoutSec int) HopProbeResult
}

type defaultPingHopProber struct{}

func (defaultPingHopProber) Probe(_ context.Context, targetIP string, ttl int, timeoutSec int) HopProbeResult {
	pe := ping.DoPing(targetIP, timeoutSec, 0, 64, ttl)
	if pe == nil {
		return HopProbeResult{TTL: ttl}
	}
	switch pe.Stat {
	case ping.PingOK:
		return HopProbeResult{TTL: ttl, HopIP: targetIP, Reached: true, RTTNs: pe.Time}
	case ping.PingTimeExceeded:
		hop := strings.TrimSpace(pe.RecvSrc)
		if hop == "" {
			hop = strings.TrimSpace(pe.Router)
		}
		return HopProbeResult{TTL: ttl, HopIP: hop, Reached: false, RTTNs: pe.Time}
	default:
		return HopProbeResult{TTL: ttl}
	}
}

// CollectTracerouteTopology probes paths to targetIPs to infer L3 hops across SNMP-less
// firewalls and WAN routers, emitting LayerL3Logical / SourceTraceroute evidences.
func CollectTracerouteTopology(
	ctx context.Context,
	srcDeviceRef string,
	targetIPs []string,
	maxHops int,
	timeoutSec int,
	prober HopProber,
	now int64,
) *CollectResult {
	res := &CollectResult{}
	if prober == nil {
		prober = defaultPingHopProber{}
	}
	if maxHops <= 0 {
		maxHops = 8
	}
	if maxHops > 30 {
		maxHops = 30
	}
	if timeoutSec <= 0 {
		timeoutSec = 1
	}
	if now <= 0 {
		now = time.Now().UnixNano()
	}

	seenEdge := make(map[string]bool)
	for _, rawTarget := range targetIPs {
		target := strings.TrimSpace(rawTarget)
		if net.ParseIP(target) == nil {
			continue
		}
		prevHop := srcDeviceRef
		for ttl := 1; ttl <= maxHops; ttl++ {
			if ctx.Err() != nil {
				return res
			}
			hr := prober.Probe(ctx, target, ttl, timeoutSec)
			hopIP := normalizeRoutableIP(hr.HopIP)
			if hopIP == "" {
				continue
			}
			if prevHop != "" && prevHop != hopIP {
				edgeKey := prevHop + "->" + hopIP
				if !seenEdge[edgeKey] {
					seenEdge[edgeKey] = true
					res.Evidences = append(res.Evidences, TopologyEvidence{
						Layer:      LayerL3Logical,
						Source:     SourceTraceroute,
						SrcDevice:  prevHop,
						DstDevice:  hopIP,
						Direction:  "a_to_b",
						BaseScore:  DefaultBaseScore(SourceTraceroute),
						ObservedAt: now,
						TTLSeconds: 3600,
						Metadata:   map[string]string{"ttl": strconv.Itoa(ttl), "target": target},
					})
				}
			}
			prevHop = hopIP
			if hr.Reached || hopIP == target {
				break
			}
		}
	}
	return res
}

// ExternalTopologyProvider defines the plugin boundary for cloud / virtualization / SDN adapters
// (e.g. vSphere, Proxmox, Kubernetes, Meraki, UniFi) to feed into the unified fusion engine.
type ExternalTopologyProvider interface {
	ProviderName() string
	FetchTopology(ctx context.Context) (*CollectResult, error)
}

// ConvertNetJSONToCollectResult adapts an external NetJSON NetworkGraph payload into
// DeviceIdentity and TopologyEvidence records for the unified fusion pipeline.
func ConvertNetJSONToCollectResult(providerName string, graph *NetJSONGraph, now int64) *CollectResult {
	res := &CollectResult{}
	if graph == nil {
		return res
	}
	if now <= 0 {
		now = time.Now().UnixNano()
	}
	if providerName == "" {
		providerName = firstNonEmpty(graph.Protocol, "external_netjson")
	}

	for _, n := range graph.Nodes {
		if n.ID == "" {
			continue
		}
		id := DeviceIdentity{
			HintEntityID: n.ID,
			SysName:      firstNonEmpty(n.Label, n.ID),
			IPs:          append([]string(nil), n.LocalAddresses...),
			Attributes:   map[string]string{"provider": providerName},
		}
		if ip := propString(n.Properties, "ip"); ip != "" {
			id.IPs = append(id.IPs, ip)
		}
		if mac := propString(n.Properties, "mac"); isValidPhysicalMAC(mac) {
			id.MACs = append(id.MACs, mac)
		}
		if sn := propString(n.Properties, "serial"); sn != "" {
			id.SerialNumbers = append(id.SerialNumbers, sn)
		}
		if cid := propString(n.Properties, "chassis_id"); cid != "" {
			id.ChassisIDs = append(id.ChassisIDs, cid)
		}
		res.Identities = append(res.Identities, id)
	}

	for _, l := range graph.Links {
		if l.Source == "" || l.Target == "" {
			continue
		}
		layer := LayerType(propString(l.Properties, "layer"))
		if layer == "" {
			layer = LayerL2Physical
		}
		score := propFloat(l.Properties, "confidence")
		if score <= 0 {
			score = DefaultBaseScore(SourceExternalAPI)
		}
		res.Evidences = append(res.Evidences, TopologyEvidence{
			Layer:      layer,
			Source:     SourceExternalAPI,
			SrcDevice:  l.Source,
			SrcPort:    propString(l.Properties, "src_port"),
			DstDevice:  l.Target,
			DstPort:    propString(l.Properties, "dst_port"),
			Direction:  "bidir",
			BaseScore:  score,
			ObservedAt: now,
			TTLSeconds: 3600,
			Metadata: map[string]string{
				"provider": providerName,
				"info":     fmt.Sprintf("%s", propString(l.Properties, "info")),
			},
		})
	}
	return res
}
