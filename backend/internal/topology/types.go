package topology

import (
	"context"
	"time"
)

// LayerType identifies the logical or physical plane of a topology link.
type LayerType string

const (
	LayerL2Physical LayerType = "l2_physical"
	LayerL3Logical  LayerType = "l3_logical"
	LayerFlow       LayerType = "flow"
	LayerOTel       LayerType = "otel"
	LayerWireless   LayerType = "wireless"
)

// DeviceRole represents the inferred network role of a canonical device.
type DeviceRole string

const (
	RoleUnknown         DeviceRole = ""
	RoleGatewayRouter   DeviceRole = "gateway_router"
	RoleCoreSwitch      DeviceRole = "core_switch"
	RoleDistSwitch      DeviceRole = "dist_switch"
	RoleAccessSwitch    DeviceRole = "access_switch"
	RoleUnmanagedSwitch DeviceRole = "unmanaged_switch"
	RoleWirelessAP      DeviceRole = "wireless_ap"
	RoleServer          DeviceRole = "server"
	RoleClient          DeviceRole = "client"
	RoleFirewall        DeviceRole = "firewall"
)

// EvidenceSource identifies the discovery protocol or data source that produced an evidence record.
type EvidenceSource string

const (
	SourceLLDPBidir    EvidenceSource = "lldp_bidirectional"
	SourceCDPBidir     EvidenceSource = "cdp_bidirectional"
	SourceGNMILLDP     EvidenceSource = "gnmi_openconfig"
	SourceLLDPUnidir   EvidenceSource = "lldp_unidirectional"
	SourceCDPUnidir    EvidenceSource = "cdp_unidirectional"
	SourceSTP          EvidenceSource = "stp"
	SourceLAG          EvidenceSource = "lag_bundle"
	SourceFDBEdge      EvidenceSource = "fdb_edge"
	SourceFDBCascade   EvidenceSource = "fdb_cascade"
	SourceOSPF         EvidenceSource = "ospf_neighbor"
	SourceBGP          EvidenceSource = "bgp_peer"
	SourceISIS         EvidenceSource = "isis_adjacency"
	SourceRouteNextHop EvidenceSource = "route_nexthop"
	SourceARP          EvidenceSource = "arp"
	SourceNDP          EvidenceSource = "ipv6_ndp"
	SourceSubnet       EvidenceSource = "subnet_heuristic"
	SourceSSHCLI       EvidenceSource = "ssh_cli"
	SourceTwAgent      EvidenceSource = "twagentneo"
	SourceFlow         EvidenceSource = "netflow_sflow"
	SourceOTel         EvidenceSource = "otel_trace"
	SourceTraceroute   EvidenceSource = "traceroute"
	SourceExternalAPI  EvidenceSource = "external_api"
)

// DefaultBaseScore returns the baseline confidence score (0.0-1.0) for an evidence source.
func DefaultBaseScore(src EvidenceSource) float64 {
	switch src {
	case SourceLLDPBidir, SourceGNMILLDP:
		return 0.98
	case SourceCDPBidir:
		return 0.96
	case SourceLAG, SourceOSPF, SourceBGP, SourceISIS:
		return 0.95
	case SourceSSHCLI, SourceExternalAPI:
		return 0.90
	case SourceSTP, SourceTwAgent:
		return 0.85
	case SourceFDBEdge, SourceOTel:
		return 0.80
	case SourceRouteNextHop:
		return 0.75
	case SourceLLDPUnidir, SourceCDPUnidir:
		return 0.70
	case SourceFDBCascade, SourceARP, SourceNDP:
		return 0.65
	case SourceFlow:
		return 0.60
	case SourceTraceroute:
		return 0.55
	case SourceSubnet:
		return 0.45
	default:
		return 0.50
	}
}

// Collector is the common boundary for active and passive topology collectors.
type Collector interface {
	Name() string
	SupportedLayers() []LayerType
	Collect(ctx context.Context, target CollectTarget) (*CollectResult, error)
}

// CollectTarget scopes a topology collection job.
type CollectTarget struct {
	DeviceIDs []string
	JobKind   string // "discover" | "macsuck" | "arpnip" | "routewalk" | "passive"
	Timeout   time.Duration
}

// CollectResult aggregates normalized device identities, link evidences, VLANs, and LAGs.
type CollectResult struct {
	Identities []DeviceIdentity
	Evidences  []TopologyEvidence
	VLANs      []VLANMembership
	LAGs       []LAGBundle
}

// DeviceIdentity holds multi-key attributes used by EntityResolver to deduplicate multihomed devices.
type DeviceIdentity struct {
	HintEntityID  string            // Existing NodeEnt.ID or "NET:<NetworkEnt.ID>"
	NodeID        string            // Known NodeEnt.ID if available
	NetworkID     string            // Known NetworkEnt.ID if available
	SerialNumbers []string          // ENTITY-MIB entPhysicalSerialNum
	ChassisIDs    []string          // lldpLocChassisId / Bridge ID
	SysName       string            // sysName / hostname
	IPs           []string          // All IPv4/IPv6 addresses on the device
	MACs          []string          // All physical interface MAC addresses
	Vendor        string
	SysObjectID   string
	InferredRole  DeviceRole
	IsSTPRoot     bool
	VLANs         []int
	Attributes    map[string]string
}

// CanonicalDevice represents a deduplicated physical or logical device merged across identities.
type CanonicalDevice struct {
	ID            string
	NodeID        string   // Associated NodeEnt.ID (if registered)
	NetworkID     string   // Associated NetworkEnt.ID (if registered)
	NodeIDs       []string // All merged NodeEnt.IDs
	NetworkIDs    []string // All merged NetworkEnt.IDs
	SysName       string
	SerialNumbers []string
	ChassisIDs    []string
	IPs           []string
	MACs          []string
	Vendor        string
	Role          DeviceRole
	IsSTPRoot     bool
	VLANs         []int
	Attributes    map[string]string
}

// MapID returns the preferred map entity identifier for the given layer.
func (d *CanonicalDevice) MapID(layer LayerType) string {
	if d == nil {
		return ""
	}
	// When a NetworkEnt container is registered for this device, always attach
	// topology lines to NET:<NetworkID> rather than the duplicate regular NodeEnt
	// (matching TWSNMP FK behavior).
	if d.NetworkID != "" {
		return "NET:" + d.NetworkID
	}
	if d.NodeID != "" {
		return d.NodeID
	}
	return d.ID
}

// VLANMembership records VLAN assignment on a device port.
type VLANMembership struct {
	DeviceID string
	PortID   string
	VLANID   int
	VLANName string
	Tagged   bool
}

// LAGBundle maps physical member ports to a logical link aggregation bundle (Port-Channel / ae / bond).
type LAGBundle struct {
	DeviceID    string
	AggIfIndex  int
	AggPortID   string
	AggPortName string
	MemberPorts []LAGMemberPort
}

// LAGMemberPort identifies a physical port participating in a LAGBundle.
type LAGMemberPort struct {
	IfIndex  int
	PortID   string
	PortName string
}

// TopologyEvidence is an observation from a single protocol/source about a link between two devices.
type TopologyEvidence struct {
	ID         string            `json:"id,omitempty"`
	Layer      LayerType         `json:"layer"`
	Source     EvidenceSource    `json:"source"`
	SrcDevice  string            `json:"src_device"` // MapID, IP, MAC, or CanonicalDevice.ID
	SrcPort    string            `json:"src_port,omitempty"`
	DstDevice  string            `json:"dst_device"` // MapID, IP, MAC, or CanonicalDevice.ID
	DstPort    string            `json:"dst_port,omitempty"`
	Direction  string            `json:"direction,omitempty"` // "a_to_b" | "b_to_a" | "bidir"
	BaseScore  float64           `json:"base_score"`
	ObservedAt int64             `json:"observed_at,omitempty"` // UnixNano
	TTLSeconds int               `json:"ttl_seconds,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

// EvidenceSummary is a compact representation attached to candidate lines for UI/API/AI inspection.
type EvidenceSummary struct {
	Source     EvidenceSource `json:"source"`
	Score      float64        `json:"score"`
	Detail     string         `json:"detail,omitempty"`
	ObservedAt int64          `json:"observed_at,omitempty"`
}

// CollectionDiagnostic records the per-protocol collection outcome (including auth/connect errors)
// for a single target during topology / neighbor discovery.
type CollectionDiagnostic struct {
	TargetID   string `json:"TargetID"`
	TargetName string `json:"TargetName"`
	TargetIP   string `json:"TargetIP"`
	Protocol   string `json:"Protocol"` // "snmp" | "gnmi" | "ssh" | "engine"
	Status     string `json:"Status"`   // "ok" | "error" | "skipped"
	Message    string `json:"Message"`
	DurationMs int64  `json:"DurationMs"`
}

// CollectionProgressEvent is streamed to clients while neighbor/topology discovery is running.
type CollectionProgressEvent struct {
	Phase      string `json:"Phase"` // "collect" | "infer" | "done"
	TargetID   string `json:"TargetID,omitempty"`
	TargetName string `json:"TargetName,omitempty"`
	TargetIP   string `json:"TargetIP,omitempty"`
	Protocol   string `json:"Protocol,omitempty"`
	Status     string `json:"Status,omitempty"` // "running" | "ok" | "error" | "skipped"
	Message    string `json:"Message,omitempty"`
	Current    int    `json:"Current,omitempty"`
	Total      int    `json:"Total,omitempty"`
	DurationMs int64  `json:"DurationMs,omitempty"`
}

// ProgressCallback receives live CollectionProgressEvent updates during topology discovery.
type ProgressCallback func(CollectionProgressEvent)

// ResolvedLink is the fused topology link produced by EvidenceFusionEngine.
type ResolvedLink struct {
	Layer           LayerType
	SrcCanonicalID  string
	DstCanonicalID  string
	SrcMapID        string
	SrcPort         string
	DstMapID        string
	DstPort         string
	ConfidenceScore float64
	Confidence      string // "strict" | "speculative"
	Reason          string
	Evidences       []EvidenceSummary
	LAGMembers      []string
	VLANs           []int
}
