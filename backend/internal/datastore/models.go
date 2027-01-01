package datastore

import (
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strings"
)

// DrawItemType represents the shape/type of a draw item on the map.
type DrawItemType int

const (
	DrawItemTypeRect DrawItemType = iota
	DrawItemTypeEllipse
	DrawItemTypeText
	DrawItemTypeImage
	DrawItemTypePollingText
	DrawItemTypePollingGauge
	DrawItemTypePollingNewGauge
	DrawItemTypePollingBar
	DrawItemTypePollingLine
	DrawItemTypeGroupFrame
	DrawItemTypeGroupFill
	DrawItemTypePollingKPI
)

// LogMode defines the logging mode for polling operations.
const (
	LogModeNone = iota
	LogModeAlways
	LogModeOnChange
	LogModeAI
)

// NodeEnt represents a managed device/node in TWSNMP NEO.
// Data model is prioritized from twsnmpfk.
type NodeEnt struct {
	ID           string `json:"ID"`
	Name         string `json:"Name"`
	Descr        string `json:"Descr"`
	Icon         string `json:"Icon"`
	Image        string `json:"Image"`
	State        string `json:"State"`
	X            int    `json:"X"`
	Y            int    `json:"Y"`
	IP           string   `json:"IP"`
	AltIPs       []string `json:"AltIPs,omitempty"`
	MAC          string   `json:"MAC"`
	Vendor       string   `json:"Vendor"`
	Role         string   `json:"Role,omitempty"`
	VLAN         int      `json:"VLAN,omitempty"`
	SnmpMode     string   `json:"SnmpMode"`
	Community    string   `json:"Community"`
	SnmpUser     string   `json:"SnmpUser,omitempty"`
	SnmpPassword string   `json:"SnmpPassword,omitempty"`
	User         string   `json:"User"`
	SSHUser      string   `json:"SSHUser"`
	SSHPassword  string   `json:"SSHPassword,omitempty"`
	SSHAuthMode  string   `json:"SSHAuthMode,omitempty"` // "" (legacy), "custom", "profile"
	Password     string   `json:"Password"`
	GNMIPort     string `json:"GNMIPort"`
	GNMIEncoding string `json:"GNMIEncoding"`
	GNMIUser     string `json:"GNMIUser"`
	GNMIPassword string `json:"GNMIPassword"`
	PublicKey    string `json:"PublicKey"`
	CredentialID string   `json:"CredentialID,omitempty"`
	Groups       []string `json:"Groups,omitempty"`
	URL          string   `json:"URL"`
	AddrMode     string `json:"AddrMode"`
	AutoAck      bool   `json:"AutoAck"`
	Loc          string `json:"Loc"`
	SnmpPort     int    `json:"SnmpPort"`
	ManualLocked bool   `json:"ManualLocked,omitempty"`
}

// EffectiveSnmpUser returns the dedicated SNMPv3 user if set, falling back to legacy User for SNMPv3.
func (n *NodeEnt) EffectiveSnmpUser() string {
	if n == nil {
		return ""
	}
	if n.SnmpUser != "" {
		return n.SnmpUser
	}
	if strings.HasPrefix(strings.ToLower(n.SnmpMode), "v3") {
		return n.User
	}
	return ""
}

// EffectiveSnmpPassword returns the dedicated SNMPv3 password if set, falling back to legacy Password for SNMPv3
// when dedicated SnmpUser has not been configured yet.
func (n *NodeEnt) EffectiveSnmpPassword() string {
	if n == nil {
		return ""
	}
	if n.SnmpPassword != "" {
		return n.SnmpPassword
	}
	if n.SnmpUser == "" && strings.HasPrefix(strings.ToLower(n.SnmpMode), "v3") {
		return n.Password
	}
	return ""
}

// MigrateNodeAuth migrates legacy shared User/Password fields on NodeEnt into dedicated
// protocol-specific fields (SNMPv3, SSH) without deleting User/Password (used by EST/SCEP/TWSNMP).
// Returns true if any field was modified.
func MigrateNodeAuth(n *NodeEnt) bool {
	if n == nil {
		return false
	}
	changed := false
	if strings.HasPrefix(strings.ToLower(n.SnmpMode), "v3") && n.SnmpUser == "" && n.User != "" {
		n.SnmpUser = n.User
		if n.SnmpPassword == "" && n.Password != "" {
			n.SnmpPassword = n.Password
		}
		changed = true
	}
	if n.SSHAuthMode == "" {
		if n.CredentialID != "" {
			n.SSHAuthMode = "profile"
			changed = true
		} else if n.SSHUser != "" {
			n.SSHAuthMode = "custom"
			if n.SSHPassword == "" && n.Password != "" {
				n.SSHPassword = n.Password
			}
			changed = true
		}
	}
	return changed
}

// UnmarshalJSON implements custom JSON unmarshaling to seamlessly handle both snake_case
// and PascalCase/camelCase field names from frontend API payloads.
func (n *NodeEnt) UnmarshalJSON(data []byte) error {
	type Alias NodeEnt
	aux := &struct {
		SnakeAddrMode     *string `json:"addr_mode"`
		SnakeAutoAck      *bool   `json:"auto_ack"`
		SnakeSnmpMode     *string `json:"snmp_mode"`
		SnakeSnmpPort     *int    `json:"snmp_port"`
		SnakeSnmpUser     *string `json:"snmp_user"`
		SnakeSnmpPassword *string `json:"snmp_password"`
		SnakeSSHUser      *string `json:"ssh_user"`
		SnakeSSHPassword  *string `json:"ssh_password"`
		SnakeSSHAuthMode  *string `json:"ssh_auth_mode"`
		SnakeCredentialID *string `json:"credential_id"`
		SnakePublicKey    *string `json:"public_key"`
		SnakeGNMIPort     *string `json:"gnmi_port"`
		SnakeGNMIEncoding *string `json:"gnmi_encoding"`
		SnakeGNMIUser     *string `json:"gnmi_user"`
		SnakeGNMIPassword *string `json:"gnmi_password"`
		SnakeLoc          *string `json:"loc"`
		SnakeManualLocked *bool   `json:"manual_locked"`
		*Alias
	}{
		Alias: (*Alias)(n),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if aux.SnakeManualLocked != nil {
		n.ManualLocked = *aux.SnakeManualLocked
	}
	if aux.SnakeLoc != nil {
		n.Loc = *aux.SnakeLoc
	}
	if aux.SnakeAddrMode != nil && *aux.SnakeAddrMode != "" {
		n.AddrMode = *aux.SnakeAddrMode
	}
	if aux.SnakeAutoAck != nil {
		n.AutoAck = *aux.SnakeAutoAck
	}
	if aux.SnakeSnmpMode != nil && *aux.SnakeSnmpMode != "" {
		n.SnmpMode = *aux.SnakeSnmpMode
	}
	if aux.SnakeSnmpPort != nil && *aux.SnakeSnmpPort != 0 {
		n.SnmpPort = *aux.SnakeSnmpPort
	}
	if aux.SnakeSnmpUser != nil && n.SnmpUser == "" {
		n.SnmpUser = *aux.SnakeSnmpUser
	}
	if aux.SnakeSnmpPassword != nil && n.SnmpPassword == "" {
		n.SnmpPassword = *aux.SnakeSnmpPassword
	}
	if aux.SnakeSSHUser != nil && *aux.SnakeSSHUser != "" {
		n.SSHUser = *aux.SnakeSSHUser
	}
	if aux.SnakeSSHPassword != nil && n.SSHPassword == "" {
		n.SSHPassword = *aux.SnakeSSHPassword
	}
	if aux.SnakeSSHAuthMode != nil && n.SSHAuthMode == "" {
		n.SSHAuthMode = *aux.SnakeSSHAuthMode
	}
	if aux.SnakeCredentialID != nil && n.CredentialID == "" {
		n.CredentialID = *aux.SnakeCredentialID
	}
	if aux.SnakePublicKey != nil && *aux.SnakePublicKey != "" {
		n.PublicKey = *aux.SnakePublicKey
	}
	if aux.SnakeGNMIPort != nil && *aux.SnakeGNMIPort != "" {
		n.GNMIPort = *aux.SnakeGNMIPort
	}
	if aux.SnakeGNMIEncoding != nil && *aux.SnakeGNMIEncoding != "" {
		n.GNMIEncoding = *aux.SnakeGNMIEncoding
	}
	if aux.SnakeGNMIUser != nil && *aux.SnakeGNMIUser != "" {
		n.GNMIUser = *aux.SnakeGNMIUser
	}
	if aux.SnakeGNMIPassword != nil && *aux.SnakeGNMIPassword != "" {
		n.GNMIPassword = *aux.SnakeGNMIPassword
	}
	return nil
}

// LineEnt represents a connection between two nodes on the map.
type LineEnt struct {
	ID         string `json:"ID"`
	NodeID1    string `json:"NodeID1"`
	PollingID1 string `json:"PollingID1"`
	State1     string `json:"State1"`
	NodeID2    string `json:"NodeID2"`
	PollingID2 string `json:"PollingID2"`
	State2     string `json:"State2"`
	PollingID  string `json:"PollingID"`
	Width       int     `json:"Width"`
	State       string  `json:"State"`
	Info        string  `json:"Info"`
	PollingInfo     string   `json:"PollingInfo,omitempty"`
	Bps             float64  `json:"Bps,omitempty"`
	FlowDir         int      `json:"FlowDir,omitempty"`
	Port            string   `json:"Port"`
	Layer           string   `json:"Layer,omitempty"`
	ConfidenceScore float64  `json:"ConfidenceScore,omitempty"`
	Origin          string   `json:"Origin,omitempty"`
	Status          string   `json:"Status,omitempty"` // ""|"confirmed"|"pending"|"rejected"
	ManualLocked    bool     `json:"ManualLocked,omitempty"`
	LAGMembers      []string `json:"LAGMembers,omitempty"`
	VLANs           []int    `json:"VLANs,omitempty"`
}

// PortEnt represents a port within a NetworkEnt.
type PortEnt struct {
	ID         string   `json:"ID"`
	Name       string   `json:"Name"`
	Polling    string   `json:"Polling"`
	Index      string   `json:"Index"`
	X          int      `json:"X"`
	Y          int      `json:"Y"`
	State      string   `json:"State"`
	IsLAG      bool     `json:"IsLAG,omitempty"`
	LAGMembers []string `json:"LAGMembers,omitempty"`
}

// NetworkEnt represents a network cloud or switch segment.
type NetworkEnt struct {
	ID            string    `json:"ID"`
	Name          string    `json:"Name"`
	Descr         string    `json:"Descr"`
	IP            string    `json:"IP"`
	AltIPs        []string  `json:"AltIPs,omitempty"`
	NodeID        string    `json:"NodeID,omitempty"`
	Role          string    `json:"Role,omitempty"`
	VLAN          int       `json:"VLAN,omitempty"`
	SnmpMode      string    `json:"SnmpMode"`
	Community     string    `json:"Community"`
	SnmpUser      string    `json:"SnmpUser,omitempty"`
	SnmpPassword  string    `json:"SnmpPassword,omitempty"`
	User          string    `json:"User"`
	Password      string    `json:"Password"`
	SnmpPort      int       `json:"SnmpPort"`
	SSHUser       string    `json:"SSHUser,omitempty"`
	SSHPassword   string    `json:"SSHPassword,omitempty"`
	SSHAuthMode   string    `json:"SSHAuthMode,omitempty"` // "" (legacy), "custom", "profile"
	CredentialID  string    `json:"CredentialID,omitempty"`
	PublicKey     string    `json:"PublicKey,omitempty"`
	GNMIPort      string    `json:"GNMIPort,omitempty"`
	GNMIEncoding  string    `json:"GNMIEncoding,omitempty"`
	GNMIUser      string    `json:"GNMIUser,omitempty"`
	GNMIPassword  string    `json:"GNMIPassword,omitempty"`
	URL           string    `json:"URL"`
	ArpWatch      bool      `json:"ArpWatch"`
	Unmanaged     bool      `json:"Unmanaged"`
	ManualLocked  bool      `json:"ManualLocked,omitempty"`
	HPorts        int       `json:"HPorts"`
	X             int       `json:"X"`
	Y             int       `json:"Y"`
	W             int       `json:"W"`
	H             int       `json:"H"`
	SystemID      string    `json:"SystemID"`
	Error         string    `json:"Error"`
	LLDP          bool      `json:"LLDP"`
	Ports         []PortEnt `json:"Ports"`
	DisplayMode   string    `json:"DisplayMode,omitempty"`   // "" | "grid" | "device"
	DeviceModelID string    `json:"DeviceModelID,omitempty"` // Device catalog ID
	ImageWidth    int       `json:"ImageWidth,omitempty"`    // Panel display width in px (default 480)
}

// EffectiveSnmpUser returns the dedicated SNMPv3 user if set, falling back to legacy User.
func (nw *NetworkEnt) EffectiveSnmpUser() string {
	if nw == nil {
		return ""
	}
	if nw.SnmpUser != "" {
		return nw.SnmpUser
	}
	if strings.HasPrefix(strings.ToLower(nw.SnmpMode), "v3") {
		return nw.User
	}
	return ""
}

// EffectiveSnmpPassword returns the dedicated SNMPv3 password if set, falling back to legacy Password.
func (nw *NetworkEnt) EffectiveSnmpPassword() string {
	if nw == nil {
		return ""
	}
	if nw.SnmpPassword != "" {
		return nw.SnmpPassword
	}
	if nw.SnmpUser == "" && strings.HasPrefix(strings.ToLower(nw.SnmpMode), "v3") {
		return nw.Password
	}
	return ""
}

// MigrateNetworkAuth migrates legacy User/Password SNMPv3 fields on NetworkEnt into SnmpUser/SnmpPassword.
// Returns true if any field was modified.
func MigrateNetworkAuth(nw *NetworkEnt) bool {
	if nw == nil {
		return false
	}
	changed := false
	if strings.HasPrefix(strings.ToLower(nw.SnmpMode), "v3") && nw.SnmpUser == "" && nw.User != "" {
		nw.SnmpUser = nw.User
		if nw.SnmpPassword == "" && nw.Password != "" {
			nw.SnmpPassword = nw.Password
		}
		changed = true
	}
	if nw.SSHAuthMode == "" {
		if nw.CredentialID != "" {
			nw.SSHAuthMode = "profile"
			changed = true
		} else if nw.SSHUser != "" {
			nw.SSHAuthMode = "custom"
			changed = true
		}
	}
	return changed
}

// UnmarshalJSON implements custom JSON unmarshaling to handle both snake_case and PascalCase fields.
func (nw *NetworkEnt) UnmarshalJSON(data []byte) error {
	type Alias NetworkEnt
	aux := &struct {
		SnakeSnmpMode     *string `json:"snmp_mode"`
		SnakeSnmpPort     *int    `json:"snmp_port"`
		SnakeSnmpUser     *string `json:"snmp_user"`
		SnakeSnmpPassword *string `json:"snmp_password"`
		SnakeSSHUser      *string `json:"ssh_user"`
		SnakeSSHPassword  *string `json:"ssh_password"`
		SnakeSSHAuthMode  *string `json:"ssh_auth_mode"`
		SnakeCredentialID *string `json:"credential_id"`
		SnakePublicKey    *string `json:"public_key"`
		SnakeGNMIPort     *string `json:"gnmi_port"`
		SnakeGNMIEncoding *string `json:"gnmi_encoding"`
		SnakeGNMIUser     *string `json:"gnmi_user"`
		SnakeGNMIPassword *string `json:"gnmi_password"`
		SnakeArpWatch     *bool   `json:"arp_watch"`
		SnakeHPorts       *int    `json:"h_ports"`
		SnakeSystemID      *string `json:"system_id"`
		SnakeManualLocked  *bool   `json:"manual_locked"`
		SnakeDisplayMode   *string `json:"display_mode"`
		SnakeDeviceModelID *string `json:"device_model_id"`
		SnakeImageWidth    *int    `json:"image_width"`
		*Alias
	}{
		Alias: (*Alias)(nw),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if aux.SnakeSnmpMode != nil && nw.SnmpMode == "" {
		nw.SnmpMode = *aux.SnakeSnmpMode
	}
	if aux.SnakeSnmpPort != nil && nw.SnmpPort == 0 {
		nw.SnmpPort = *aux.SnakeSnmpPort
	}
	if aux.SnakeSnmpUser != nil && nw.SnmpUser == "" {
		nw.SnmpUser = *aux.SnakeSnmpUser
	}
	if aux.SnakeSnmpPassword != nil && nw.SnmpPassword == "" {
		nw.SnmpPassword = *aux.SnakeSnmpPassword
	}
	if aux.SnakeSSHUser != nil && nw.SSHUser == "" {
		nw.SSHUser = *aux.SnakeSSHUser
	}
	if aux.SnakeSSHPassword != nil && nw.SSHPassword == "" {
		nw.SSHPassword = *aux.SnakeSSHPassword
	}
	if aux.SnakeSSHAuthMode != nil && nw.SSHAuthMode == "" {
		nw.SSHAuthMode = *aux.SnakeSSHAuthMode
	}
	if aux.SnakeCredentialID != nil && nw.CredentialID == "" {
		nw.CredentialID = *aux.SnakeCredentialID
	}
	if aux.SnakePublicKey != nil && nw.PublicKey == "" {
		nw.PublicKey = *aux.SnakePublicKey
	}
	if aux.SnakeGNMIPort != nil && nw.GNMIPort == "" {
		nw.GNMIPort = *aux.SnakeGNMIPort
	}
	if aux.SnakeGNMIEncoding != nil && nw.GNMIEncoding == "" {
		nw.GNMIEncoding = *aux.SnakeGNMIEncoding
	}
	if aux.SnakeGNMIUser != nil && nw.GNMIUser == "" {
		nw.GNMIUser = *aux.SnakeGNMIUser
	}
	if aux.SnakeGNMIPassword != nil && nw.GNMIPassword == "" {
		nw.GNMIPassword = *aux.SnakeGNMIPassword
	}
	if aux.SnakeArpWatch != nil && !nw.ArpWatch {
		nw.ArpWatch = *aux.SnakeArpWatch
	}
	if aux.SnakeHPorts != nil && nw.HPorts == 0 {
		nw.HPorts = *aux.SnakeHPorts
	}
	if aux.SnakeSystemID != nil && nw.SystemID == "" {
		nw.SystemID = *aux.SnakeSystemID
	}
	if aux.SnakeManualLocked != nil && !nw.ManualLocked {
		nw.ManualLocked = *aux.SnakeManualLocked
	}
	if aux.SnakeDisplayMode != nil && nw.DisplayMode == "" {
		nw.DisplayMode = *aux.SnakeDisplayMode
	}
	if aux.SnakeDeviceModelID != nil && nw.DeviceModelID == "" {
		nw.DeviceModelID = *aux.SnakeDeviceModelID
	}
	if aux.SnakeImageWidth != nil && nw.ImageWidth == 0 {
		nw.ImageWidth = *aux.SnakeImageWidth
	}
	return nil
}

// DrawItemEnt represents drawing items (shapes, KPI cards, text) on the map.
type DrawItemEnt struct {
	ID            string       `json:"ID"`
	Type          DrawItemType `json:"Type"`
	X             int          `json:"X"`
	Y             int          `json:"Y"`
	W             int          `json:"W"`
	H             int          `json:"H"`
	Color         string       `json:"Color"`
	Path          string       `json:"Path"`
	Text          string       `json:"Text"`
	Size          int          `json:"Size"`
	PollingID     string       `json:"PollingID"`
	VarName       string       `json:"VarName"`
	Format        string       `json:"Format"`
	Value         float64      `json:"Value"`
	Scale         float64      `json:"Scale"`
	Cond          int          `json:"Cond"`
	Values        []float64    `json:"Values"`
	FormattedText string       `json:"FormattedText,omitempty"`
}

// PollingEnt defines a monitoring task for a node.
type PollingEnt struct {
	ID           string                 `json:"ID"`
	Name         string                 `json:"Name"`
	NodeID       string                 `json:"NodeID"`
	Type         string                 `json:"Type"`
	Mode         string                 `json:"Mode"`
	Params       string                 `json:"Params"`
	Filter       string                 `json:"Filter"`
	Extractor    string                 `json:"Extractor"`
	Script       string                 `json:"Script"`
	Level        string                 `json:"Level"`
	PollInt      int                    `json:"PollInt"`
	Timeout      int                    `json:"Timeout"`
	Retry        int                    `json:"Retry"`
	LogMode      int                    `json:"LogMode"`
	NextTime     int64                  `json:"NextTime"`
	LastTime     int64                  `json:"LastTime"`
	Result       map[string]interface{} `json:"Result"`
	State        string                 `json:"State"`
	FailAction   string                 `json:"FailAction"`
	RepairAction string                 `json:"RepairAction"`
	AIMode       string                 `json:"AIMode"`
	VectorCols   string                 `json:"VectorCols"`
	MqttURL         string                 `json:"MqttURL"`
	MqttTopic       string                 `json:"MqttTopic"`
	MqttCols        string                 `json:"MqttCols"`
	FailTime        int64                  `json:"FailTime"`
	FailTolerance   int                    `json:"FailTolerance"`
	RepairTolerance int                    `json:"RepairTolerance"`
	PendingState    string                 `json:"PendingState,omitempty"`
	PendingSince    int64                  `json:"PendingSince,omitempty"`
}

// PollingLogEnt records a historical polling result.
type PollingLogEnt struct {
	Time      int64                  `json:"Time"`
	PollingID string                 `json:"PollingID"`
	State     string                 `json:"State"`
	Result    map[string]interface{} `json:"Result"`
}

// EventLogEnt records an anomaly, alert, or system event.
type EventLogEnt struct {
	Time      int64  `json:"Time"`
	Type      string `json:"Type"`
	Level     string `json:"Level"`
	NodeName  string `json:"NodeName"`
	NodeID    string `json:"NodeID"`
	Event     string `json:"Event"`
	LastLevel string `json:"LastLevel"`
	Downtime  int64  `json:"Downtime,omitempty"`
}

// EventLogFilter defines query search options for event logs.
type EventLogFilter struct {
	StartTime int64  `json:"start"`
	EndTime   int64  `json:"end"`
	Level     string `json:"level"`
	Type      string `json:"type"`
	NodeID    string `json:"nodeId"`
	NodeName  string `json:"nodeName"`
	Filter    string `json:"filter"`
	Limit     int    `json:"limit"`
}

// BackImageEnt holds background image settings for map rendering.
type BackImageEnt struct {
	X      int    `json:"X"`
	Y      int    `json:"Y"`
	Width  int    `json:"Width"`
	Height int    `json:"Height"`
	Path   string `json:"Path"`
}

// MapConfEnt holds map and general monitoring configuration.
type MapConfEnt struct {
	MapName        string `json:"MapName"`
	PollInt        int    `json:"PollInt"`
	Timeout        int    `json:"Timeout"`
	Retry          int    `json:"Retry"`
	LogDays        int    `json:"LogDays"` // Legacy / fallback log retention
	EventLogDays   int    `json:"EventLogDays"`
	ParquetLogDays int    `json:"ParquetLogDays"`
	SnmpMode       string `json:"SnmpMode"`
	Community      string `json:"Community"`
	SnmpUser       string `json:"SnmpUser"`
	SnmpPassword   string `json:"SnmpPassword"`
	EnableSyslogd  bool   `json:"EnableSyslogd"`
	EnableTrapd    bool   `json:"EnableTrapd"`
	EnableArpWatch bool   `json:"EnableArpWatch"`
	EnableNetflowd bool   `json:"EnableNetflowd"`
	EnableSshd     bool   `json:"EnableSshd"`
	EnableSFlowd   bool   `json:"EnableSFlowd"`
	EnableTcpd     bool   `json:"EnableTcpd"`
	EnableOTel     bool   `json:"EnableOTel"`
	EnableMqtt     bool   `json:"EnableMqtt"`
	MqttToSyslog   bool   `json:"Mqtt2Syslog"`
	EnableMCP      bool   `json:"EnableMCP"`
	MCPMode        string `json:"MCPMode"`
	MCPFrom        string `json:"MCPFrom"`
	MCPTransport   string `json:"MCPTransport,omitempty"`
	MCPEndpoint    string `json:"MCPEndpoint,omitempty"`
	MCPToken       string `json:"MCPToken,omitempty"`
	IconSize       int    `json:"IconSize"`
	MapSize        int     `json:"MapSize"`
	ArpWatchRange  string  `json:"ArpWatchRange"`
	ArpTimeout     int     `json:"ArpTimeout"`
	OTelRetention  int     `json:"OTelRetention"`
	OTelFrom       string  `json:"OTelFrom"`
	ReportDays     int     `json:"ReportDays"`
	ReportLimit    int     `json:"ReportLimit"`
	ScoreThreshold float64 `json:"ScoreThreshold"`
	FumbleThreshold int    `json:"FumbleThreshold"`
	LLMProvider    string  `json:"LLMProvider"`
	LLMBaseURL     string  `json:"LLMBaseURL"`
	LLMAPIKey      string  `json:"LLMAPIKey"`
	LLMModel       string  `json:"LLMModel"`
	LogFormat      string  `json:"LogFormat"`
	GeoIPInfo      string  `json:"GeoIPInfo,omitempty"`
	// Public Dashboard configuration
	EnablePublicDashboard bool                     `json:"EnablePublicDashboard"`
	PublicDashboardKey    string                   `json:"PublicDashboardKey"`
	PublicDashboardItems  []PublicDashboardItemEnt `json:"PublicDashboardItems,omitempty"`
	PublicDashboardAlert  PublicDashboardAlertConf `json:"PublicDashboardAlert,omitempty"`
}

// PublicItemAlertConf defines alert overlay settings for an individual public dashboard item.
type PublicItemAlertConf struct {
	Enable       bool   `json:"enable"`       // Enable Drama Alert for this item
	Level        string `json:"level"`        // "warn" (warn/low/high) or "high" (high only)
	Sound        bool   `json:"sound"`        // Beep audio alert (default false)
	SoundTimeout int    `json:"soundTimeout"` // Beep audio timeout in seconds (default 30)
}

// PublicDashboardItemEnt defines an item registered on the public dashboard.
type PublicDashboardItemEnt struct {
	ID        string              `json:"id"`
	Type      string              `json:"type"`                // "map" or "polling"
	PollingID string              `json:"pollingId,omitempty"` // Polling ID if Type == "polling"
	Title     string              `json:"title"`               // Custom display title
	Alert     PublicItemAlertConf `json:"alert"`               // Item-specific alert configuration
}

// PublicDashboardAlertConf defines alert overlay settings for the public dashboard.
type PublicDashboardAlertConf struct {
	Mode         string `json:"mode"`         // "none", "all", "state", "polling"
	Level        string `json:"level"`        // "warn" (warn/low/high) or "high" (high only)
	PollingID    string `json:"pollingId"`    // Target polling if mode == "polling"
	Sound        bool   `json:"sound"`        // Beep audio alert (default false)
	SoundTimeout int    `json:"soundTimeout"` // Beep audio timeout in seconds (default 30)
}

// PublicDashboardSummaryKPI holds aggregated KPI metrics for the public dashboard.
type PublicDashboardSummaryKPI struct {
	// Node level counts
	NodeTotal   int `json:"nodeTotal"`
	NodeHigh    int `json:"nodeHigh"`
	NodeLow     int `json:"nodeLow"`
	NodeWarn    int `json:"nodeWarn"`
	NodeRepair  int `json:"nodeRepair"`
	NodeNormal  int `json:"nodeNormal"`
	NodeUnknown int `json:"nodeUnknown"`

	// Polling level counts
	PollingTotal   int `json:"pollingTotal"`
	PollingHigh    int `json:"pollingHigh"`
	PollingLow     int `json:"pollingLow"`
	PollingWarn    int `json:"pollingWarn"`
	PollingRepair  int `json:"pollingRepair"`
	PollingNormal  int `json:"pollingNormal"`
	PollingUnknown int `json:"pollingUnknown"`

	// 24H Log counts
	LogEventCount  int `json:"logEventCount"`  // Event log count in past 24h
	LogSyslogCount int `json:"logSyslogCount"` // Syslog count in past 24h
	LogTrapCount   int `json:"logTrapCount"`   // SNMP trap count in past 24h

	// AI Anomaly detection
	AIAnomalyCount int     `json:"aiAnomalyCount"` // Number of pollings with anomaly score exceeding threshold
	AIMaxScore     float64 `json:"aiMaxScore"`     // Maximum anomaly score detected
}

// NetFlowEnt represents a decoded NetFlow / IPFIX flow log entry.
type NetFlowEnt struct {
	Time     int64   `json:"Time"`
	SrcAddr  string  `json:"SrcAddr"`
	SrcPort  int     `json:"SrcPort"`
	SrcLoc   string  `json:"SrcLoc"`
	SrcMAC   string  `json:"SrcMAC"`
	DstAddr  string  `json:"DstAddr"`
	DstPort  int     `json:"DstPort"`
	DstLoc   string  `json:"DstLoc"`
	DstMAC   string  `json:"DstMAC"`
	Bytes    int     `json:"Bytes"`
	Packets  int     `json:"Packets"`
	TCPFlags string  `json:"TCPFlags"`
	Protocol string  `json:"Protocol"`
	ToS      int     `json:"ToS"`
	Start    int64   `json:"Start"`
	End      int64   `json:"End"`
	Dur      float64 `json:"Dur"`
}

// SFlowEnt represents a decoded sFlow flow sample entry.
type SFlowEnt struct {
	Time     int64  `json:"Time"`
	SrcAddr  string `json:"SrcAddr"`
	SrcPort  int    `json:"SrcPort"`
	SrcLoc   string `json:"SrcLoc"`
	SrcMAC   string `json:"SrcMAC"`
	DstAddr  string `json:"DstAddr"`
	DstPort  int    `json:"DstPort"`
	DstLoc   string `json:"DstLoc"`
	DstMAC   string `json:"DstMAC"`
	Bytes    int    `json:"Bytes"`
	TCPFlags string `json:"TCPFlags"`
	Protocol string `json:"Protocol"`
	Reason   int    `json:"Reason"`
}

// SFlowCounterEnt represents an sFlow counter sample entry.
type SFlowCounterEnt struct {
	Type   string `json:"Type"`
	Remote string `json:"Remote"`
	Data   string `json:"Data"`
}

// LocConfEnt holds GIS/geographic map configuration.
type LocConfEnt struct {
	Style    string  `json:"Style"`
	Center   string  `json:"Center"`
	Zoom     float64 `json:"Zoom"`
	IconSize int     `json:"IconSize"`
}

// NotifyConfEnt holds alert notification configuration.
type NotifyConfEnt struct {
	Provider           string `json:"Provider"`
	MailServer         string `json:"MailServer"`
	InsecureSkipVerify bool   `json:"InsecureSkipVerify"`
	User               string `json:"User"`
	Password           string `json:"Password"`
	MailTo             string `json:"MailTo"`
	MailFrom           string `json:"MailFrom"`
	Subject            string `json:"Subject"`
	Interval           int    `json:"Interval"`
	Level              string `json:"Level"`
	Report             bool   `json:"Report"`
	LLMSummary         bool   `json:"LLMSummary"`
	NotifyRepair       bool   `json:"NotifyRepair"`
	CheckDependency    bool   `json:"CheckDependency"`
	ExecCmd            string `json:"ExecCmd"`
	WebHookNotify      string `json:"WebHookNotify"`
	WebHookReport      string `json:"WebHookReport"`
	ClientID           string `json:"ClientID"`
	ClientSecret       string `json:"ClientSecret"`
	MSTenant           string `json:"MSTenant"`
	URL                string `json:"URL"`
}

func (n *NotifyConfEnt) UnmarshalJSON(data []byte) error {
	type notifyConfAlias NotifyConfEnt
	var current notifyConfAlias
	if err := json.Unmarshal(data, &current); err != nil {
		return err
	}
	var legacy struct {
		MailUser        string `json:"MailUser"`
		MailPassword    string `json:"MailPassword"`
		WebhookURL      string `json:"WebhookURL"`
		ChatWebhookURL  string `json:"ChatWebhookURL"`
		SlackWebhookURL string `json:"SlackWebhookURL"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		return err
	}
	*n = NotifyConfEnt(current)
	if n.User == "" {
		n.User = legacy.MailUser
	}
	if n.Password == "" {
		n.Password = legacy.MailPassword
	}
	if n.WebHookNotify == "" {
		switch {
		case legacy.WebhookURL != "":
			n.WebHookNotify = legacy.WebhookURL
		case legacy.SlackWebhookURL != "":
			n.WebHookNotify = legacy.SlackWebhookURL
		case legacy.ChatWebhookURL != "":
			n.WebHookNotify = legacy.ChatWebhookURL
		}
	}
	return nil
}

// AutoLine constants for discovery and topology connection
const (
	AutoLineNone        = 0
	AutoLineStrict      = 1
	AutoLineSpeculative = 2
)

// AutoLayout constants
const (
	AutoLayoutNone         = 0 // Sequential Grid (Default)
	AutoLayoutHierarchical = 1 // Hierarchical (Multi-Tier Tree)
	AutoLayoutCluster      = 2 // Cluster (Hub & Spoke)
	AutoLayoutCategorized  = 3 // Categorized (By device type)
	AutoLayoutVLANCluster  = 4 // VLAN / Subnet Cluster
)

// SnmpConfEnt represents candidate SNMP configuration for discovery.
type SnmpConfEnt struct {
	SnmpMode     string `json:"SnmpMode"`
	Community    string `json:"Community"`
	SnmpUser     string `json:"SnmpUser"`
	SnmpPassword string `json:"SnmpPassword"`
}

// DiscoverConfEnt holds auto-discovery parameters.
type DiscoverConfEnt struct {
	StartIP      string        `json:"StartIP"`
	EndIP        string        `json:"EndIP"`
	Mode         string        `json:"Mode,omitempty"`         // "" | "range" | "seed_bfs"
	SeedIPs      []string      `json:"SeedIPs,omitempty"`      // Seed router/core switch IPs for BFS
	MaxHops      int           `json:"MaxHops,omitempty"`      // Max BFS hop depth (default 3, max 10)
	AllowedCIDRs []string      `json:"AllowedCIDRs,omitempty"` // Safety boundary CIDRs for BFS
	Timeout      int           `json:"Timeout"`
	Retry        int           `json:"Retry"`
	X            int           `json:"X"`
	Y            int           `json:"Y"`
	AddPolling   bool          `json:"AddPolling"`
	PortScan     bool          `json:"PortScan"`
	ReCheck      bool          `json:"ReCheck"`
	AddNetwork   bool          `json:"AddNetwork"`
	AutoDetect   bool          `json:"AutoDetect"`
	AutoDetectAI bool          `json:"AutoDetectAI"`
	AutoLine     int           `json:"AutoLine"`
	AutoLayout   int           `json:"AutoLayout"`
	SnmpConfigs  []SnmpConfEnt `json:"SnmpConfigs"`

	// Legacy / Compatibility fields
	IPRange string `json:"IPRange,omitempty"`
	AutoAck bool   `json:"AutoAck,omitempty"`
}

// ArpEnt represents an entry in the ARP cache table.
type ArpEnt struct {
	IP        string `json:"IP"`
	MAC       string `json:"MAC"`
	NodeID    string `json:"NodeID,omitempty"`
	Vendor    string `json:"Vendor,omitempty"`
	FirstTime int64  `json:"FirstTime"`
	LastTime  int64  `json:"LastTime"`
}

// ArpLogEnt represents an ARP change or discovery log entry.
type ArpLogEnt struct {
	Time      int64  `json:"Time"`
	State     string `json:"State"`
	IP        string `json:"IP"`
	Node      string `json:"Node,omitempty"`
	NewMAC    string `json:"NewMAC"`
	NewVendor string `json:"NewVendor,omitempty"`
	OldMAC    string `json:"OldMAC,omitempty"`
	OldVendor string `json:"OldVendor,omitempty"`
}

// OTelMetricDataPointEnt represents a single data point within an OTel metric.
type OTelMetricDataPointEnt struct {
	Start          int64     `json:"Start"`
	Time           int64     `json:"Time"`
	Attributes     []string  `json:"Attributes"`
	Count          uint64    `json:"Count"`
	BucketCounts   []uint64  `json:"BucketCounts"`
	ExplicitBounds []float64 `json:"ExplicitBounds"`
	Sum            float64   `json:"Sum"`
	Min            float64   `json:"Min"`
	Max            float64   `json:"Max"`
	Gauge          float64   `json:"Gauge"`
	Positive       []uint64  `json:"Positive"`
	Negative       []uint64  `json:"Negative"`
	Scale          int64     `json:"Scale"`
	ZeroCount      int64     `json:"ZeroCount"`
	ZeroThreshold  float64   `json:"ZeroThreshold"`
	Index          int       `json:"Index"`
}

// OTelMetricEnt represents an aggregated OpenTelemetry metric series.
type OTelMetricEnt struct {
	Host        string                    `json:"Host"`
	Service     string                    `json:"Service"`
	Scope       string                    `json:"Scope"`
	Name        string                    `json:"Name"`
	Type        string                    `json:"Type"`
	Description string                    `json:"Description"`
	Unit        string                    `json:"Unit"`
	DataPoints  []*OTelMetricDataPointEnt `json:"DataPoints"`
	Count       int                       `json:"Count"`
	First       int64                     `json:"First"`
	Last        int64                     `json:"Last"`
}

// Clone creates a safe copy of OTelMetricEnt with an isolated DataPoints slice.
func (m *OTelMetricEnt) Clone() *OTelMetricEnt {
	if m == nil {
		return nil
	}
	cp := *m
	if len(m.DataPoints) > 0 {
		cp.DataPoints = make([]*OTelMetricDataPointEnt, len(m.DataPoints))
		copy(cp.DataPoints, m.DataPoints)
	} else {
		cp.DataPoints = make([]*OTelMetricDataPointEnt, 0)
	}
	return &cp
}

// OTelTraceSpanEnt represents a single span within an OpenTelemetry trace.
type OTelTraceSpanEnt struct {
	SpanID       string   `json:"SpanID"`
	ParentSpanID string   `json:"ParentSpanID"`
	Host         string   `json:"Host"`
	Service      string   `json:"Service"`
	Scope        string   `json:"Scope"`
	Name         string   `json:"Name"`
	Start        int64    `json:"Start"`
	End          int64    `json:"End"`
	Dur          float64  `json:"Dur"`
	Attributes   []string `json:"Attributes"`
}

// OTelTraceEnt represents a distributed trace composed of spans.
type OTelTraceEnt struct {
	Bucket    string             `json:"Bucket"`
	TraceID   string             `json:"TraceID"`
	Start     int64              `json:"Start"`
	End       int64              `json:"End"`
	Dur       float64            `json:"Dur"`
	Spans     []OTelTraceSpanEnt `json:"Spans"`
	Last      int64              `json:"Last"`
	SavedLast int64              `json:"-"`
}

// OTelTraceSummaryEnt represents a summarized trace row for table display.
type OTelTraceSummaryEnt struct {
	Bucket   string  `json:"Bucket"`
	TraceID  string  `json:"TraceID"`
	Hosts    string  `json:"Hosts"`
	Services string  `json:"Services"`
	Scopes   string  `json:"Scopes"`
	Start    int64   `json:"Start"`
	End      int64   `json:"End"`
	Dur      float64 `json:"Dur"`
	NumSpan  int     `json:"NumSpan"`
}

// OTelTraceDAGNodeEnt represents a service node in an OTel trace DAG.
type OTelTraceDAGNodeEnt struct {
	Name  string `json:"Name"`
	Count int    `json:"Count"`
}

// OTelTraceDAGLinkEnt represents a directed call relationship between services.
type OTelTraceDAGLinkEnt struct {
	Src   string `json:"Src"`
	Dst   string `json:"Dst"`
	Count int    `json:"Count"`
}

// OTelTraceDAGEnt represents the service dependency graph derived from traces.
type OTelTraceDAGEnt struct {
	Nodes []OTelTraceDAGNodeEnt `json:"Nodes"`
	Links []OTelTraceDAGLinkEnt `json:"Links"`
}

// OTelLogEnt represents a structured OpenTelemetry log record.
type OTelLogEnt struct {
	Time         int64             `json:"time"`
	Host         string            `json:"host"`
	Service      string            `json:"service"`
	Scope        string            `json:"scope"`
	TraceID      string            `json:"traceId"`
	SpanID       string            `json:"spanId"`
	Severity     int               `json:"severity"`     // 1-7, syslog compatible
	SeverityText string            `json:"severityText"` // INFO, WARN, etc.
	Message      string            `json:"message"`
	Attributes   map[string]string `json:"attributes,omitempty"`
}

// MqttStatEnt represents statistical state for an MQTT client and topic.
type MqttStatEnt struct {
	ID       string `json:"ID"`
	State    string `json:"State"`
	ClientID string `json:"ClientID"`
	Topic    string `json:"Topic"`
	Remote   string `json:"Remote"`
	Count    int    `json:"Count"`
	Bytes    int64  `json:"Bytes"`
	First    int64  `json:"First"`
	Last     int64  `json:"Last"`
	Value    string `json:"Value"`
}

// MqttLogEnt represents a structured MQTT log stored in Parquet.
type MqttLogEnt struct {
	Time     int64  `json:"time"`
	Topic    string `json:"topic"`
	ClientID string `json:"clientID"`
	Remote   string `json:"remote"`
	Payload  string `json:"payload"`
}

// CertMonitorEnt represents an external TLS certificate monitor target matching twsnmpfk.
type CertMonitorEnt struct {
	ID                 string `json:"id"`
	State              string `json:"state"` // normal, warn, error
	Target             string `json:"target"`
	Port               int    `json:"port"`
	Subject            string `json:"subject"`
	Issuer             string `json:"issuer"`
	SerialNumber       string `json:"serialNumber"`
	Verify             bool   `json:"verify"`
	NotAfter           int64  `json:"notAfter"`  // unix seconds
	NotBefore          int64  `json:"notBefore"` // unix seconds
	Version            string `json:"version,omitempty"`
	KeyExchange        string `json:"keyExchange,omitempty"`
	PQCKex             bool   `json:"pqcKex,omitempty"`
	SignatureAlgorithm string `json:"signatureAlgorithm,omitempty"`
	PQCCert            bool   `json:"pqcCert,omitempty"`
	PQCStatus          string `json:"pqcStatus,omitempty"`
	Error              string `json:"error"`
	FirstTime          int64  `json:"firstTime"` // unix seconds
	LastTime           int64  `json:"lastTime"`  // unix seconds
}

// SensorEnt represents a remote sensor reporting to TWSNMP (syslog, twWifiScan, twBlueScan, sflow, netflow, mqtt, etc.).
type SensorEnt struct {
	ID          string             `json:"ID"`
	Host        string             `json:"Host"`
	Type        string             `json:"Type"`
	Param       string             `json:"Param"`
	Total       int64              `json:"Total"`
	Send        int64              `json:"Send"`
	State       string             `json:"State"`
	Ignore      bool               `json:"Ignore"`
	Stats       []SensorStatsEnt   `json:"Stats,omitempty"`
	Monitors    []SensorMonitorEnt `json:"Monitors,omitempty"`
	StatsLen    int                `json:"StatsLen"`
	MonitorsLen int                `json:"MonitorsLen"`
	FirstTime   int64              `json:"FirstTime"` // unix nano
	LastTime    int64              `json:"LastTime"`  // unix nano
}

// SensorStatsEnt represents periodic message rate / count telemetry for a sensor.
type SensorStatsEnt struct {
	Time     int64   `json:"Time"` // unix nano
	Total    int64   `json:"Total"`
	Count    int64   `json:"Count"`
	PS       float64 `json:"PS"`
	Send     int64   `json:"Send"`
	LastSend int64   `json:"LastSend"`
}

// SensorMonitorEnt represents periodic system resource monitoring telemetry for a sensor host.
type SensorMonitorEnt struct {
	Time    int64   `json:"Time"` // unix nano
	CPU     float64 `json:"CPU"`
	Mem     float64 `json:"Mem"`
	Load    float64 `json:"Load"`
	Process int64   `json:"Process"`
	Recv    int64   `json:"Recv"`
	Sent    int64   `json:"Sent"`
	TxSpeed float64 `json:"TxSpeed"`
	RxSpeed float64 `json:"RxSpeed"`
}

// IconEnt represents a custom icon definition (MDI unicode or custom image data).
type IconEnt struct {
	ID    string `json:"ID,omitempty"`
	Name  string `json:"Name"`
	Code  int    `json:"Code"`
	Type  string `json:"Type,omitempty"`  // "mdi" (default) or "image"
	Image string `json:"Image,omitempty"` // Base64 Data URL (data:image/...)
}

// UserEnt represents an authenticable user in TWSNMP NEO.
type UserEnt struct {
	User         string `json:"user"`                    // Unique username/login ID
	Name         string `json:"name"`                    // Display name
	PasswordHash string `json:"password_hash,omitempty"` // bcrypt hash for persistence
	Role         string `json:"role"`                    // "admin", "user", "readonly"
	CreatedAt    int64  `json:"created_at"`              // Unix seconds
	UpdatedAt    int64  `json:"updated_at"`              // Unix seconds
}

// ToPublic returns a copy of UserEnt with the PasswordHash cleared for API responses.
func (u *UserEnt) ToPublic() *UserEnt {
	if u == nil {
		return nil
	}
	return &UserEnt{
		User:      u.User,
		Name:      u.Name,
		Role:      u.Role,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}

// BackupConfEnt holds the database backup settings.
type BackupConfEnt struct {
	Mode         string `json:"Mode"`         // "" (disabled), "daily", "once", "once_daily"
	ScheduleTime string `json:"ScheduleTime"` // "03:00" (HH:MM format)
	ConfigOnly   bool   `json:"ConfigOnly"`   // Backup config/topology only, skipping large event logs/traces
	Generation   int    `json:"Generation"`   // Generations to retain (0: 1 generation, 1: 2 generations, 6: 7 generations, etc.)
}

// BackupFileInfo represents a backup file entry on disk.
type BackupFileInfo struct {
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	ModTime    int64  `json:"mod_time"`    // UnixNano
	ConfigOnly bool   `json:"config_only"` // Whether it's a config-only backup
}

// BackupStatusEnt provides runtime backup status for UI and API.
type BackupStatusEnt struct {
	Config         BackupConfEnt    `json:"config"`
	Running        bool             `json:"running"`
	LastBackupTime int64            `json:"last_backup_time"` // UnixNano
	LastBackupFile string           `json:"last_backup_file"`
	LastBackupSize int64            `json:"last_backup_size"`
	NextBackupTime int64            `json:"next_backup_time"` // UnixNano
	Backups        []*BackupFileInfo `json:"backups"`
}

// WAFConfEnt holds built-in Coraza WAF configuration stored in config/wafConf.
type WAFConfEnt struct {
	Mode                    string   `json:"Mode"`                    // "off" (default), "detection", "on"
	ParanoiaLevel           int      `json:"ParanoiaLevel"`           // 1..4 (default: 1)
	InboundAnomalyThreshold int      `json:"InboundAnomalyThreshold"` // >= 1 (default: 5)
	MaxRequestBodyKB        int      `json:"MaxRequestBodyKB"`        // default: 1024 (1 MiB), range: 64..16384
	ApplyTWSNMPPreset       bool     `json:"ApplyTWSNMPPreset"`       // default: true
	TrustedProxies          []string `json:"TrustedProxies"`          // Proxy IP/CIDRs trusted for XFF/X-Real-IP
	AllowedIPs              []string `json:"AllowedIPs"`              // Client IP/CIDRs exempted from WAF inspection
	ExcludedPaths           []string `json:"ExcludedPaths"`           // Paths exempted from WAF inspection
	DisabledRuleIDs         []int    `json:"DisabledRuleIDs"`         // CRS rule IDs to disable via SecRuleRemoveById
	RateLimitPerMin         int      `json:"RateLimitPerMin"`         // Max EventLog writes per minute (default: 30, 0=disabled)
}

// DefaultWAFConf returns the default WAF configuration (off, zero overhead).
func DefaultWAFConf() WAFConfEnt {
	return WAFConfEnt{
		Mode:                    "off",
		ParanoiaLevel:           1,
		InboundAnomalyThreshold: 5,
		MaxRequestBodyKB:        1024,
		ApplyTWSNMPPreset:       true,
		TrustedProxies:          []string{},
		AllowedIPs:              []string{},
		ExcludedPaths:           []string{},
		DisabledRuleIDs:         []int{},
		RateLimitPerMin:         30,
	}
}

// NormalizeWAFConf validates and normalizes a WAFConfEnt in-place.
func NormalizeWAFConf(c *WAFConfEnt) error {
	if c == nil {
		return ErrInvalidParams
	}
	c.Mode = strings.ToLower(strings.TrimSpace(c.Mode))
	switch c.Mode {
	case "", "off":
		c.Mode = "off"
	case "detection", "on":
	default:
		return fmt.Errorf("invalid WAF mode %q: must be off, detection, or on", c.Mode)
	}
	if c.ParanoiaLevel < 1 {
		c.ParanoiaLevel = 1
	} else if c.ParanoiaLevel > 4 {
		c.ParanoiaLevel = 4
	}
	if c.InboundAnomalyThreshold < 1 {
		c.InboundAnomalyThreshold = 5
	}
	if c.MaxRequestBodyKB <= 0 {
		c.MaxRequestBodyKB = 1024
	} else if c.MaxRequestBodyKB < 64 {
		c.MaxRequestBodyKB = 64
	} else if c.MaxRequestBodyKB > 16384 {
		c.MaxRequestBodyKB = 16384
	}
	if c.RateLimitPerMin < 0 {
		c.RateLimitPerMin = 0
	}

	var err error
	if c.TrustedProxies, err = normalizeCIDRList(c.TrustedProxies, "trusted proxy"); err != nil {
		return err
	}
	if c.AllowedIPs, err = normalizeCIDRList(c.AllowedIPs, "allowed IP"); err != nil {
		return err
	}

	paths := make([]string, 0, len(c.ExcludedPaths))
	seenPath := make(map[string]struct{}, len(c.ExcludedPaths))
	for _, raw := range c.ExcludedPaths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		if len(p) > 1 && (p[1] == '/' || p[1] == '\\') {
			return fmt.Errorf("invalid excluded path %q: must not start with // or /\\", raw)
		}
		if _, exists := seenPath[p]; !exists {
			seenPath[p] = struct{}{}
			paths = append(paths, p)
		}
	}
	c.ExcludedPaths = paths

	ruleMap := make(map[int]struct{}, len(c.DisabledRuleIDs))
	rules := make([]int, 0, len(c.DisabledRuleIDs))
	for _, id := range c.DisabledRuleIDs {
		if id < 1 || id > 99999999 {
			return fmt.Errorf("invalid CRS rule ID %d: must be between 1 and 99999999", id)
		}
		if _, exists := ruleMap[id]; !exists {
			ruleMap[id] = struct{}{}
			rules = append(rules, id)
		}
	}
	sort.Ints(rules)
	c.DisabledRuleIDs = rules
	return nil
}

func normalizeCIDRList(items []string, label string) ([]string, error) {
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, raw := range items {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if strings.Contains(s, "/") {
			if _, _, err := net.ParseCIDR(s); err != nil {
				return nil, fmt.Errorf("invalid %s CIDR %q: %w", label, s, err)
			}
		} else {
			if net.ParseIP(s) == nil {
				return nil, fmt.Errorf("invalid %s IP %q", label, s)
			}
		}
		if _, exists := seen[s]; !exists {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out, nil
}

// TopologySnapshotEnt stores a point-in-time NetJSON NetworkGraph snapshot.
type TopologySnapshotEnt struct {
	ID        string `json:"id"`
	Time      int64  `json:"time"`
	Label     string `json:"label"`
	NodeCount int    `json:"node_count"`
	LinkCount int    `json:"link_count"`
	GraphJSON string `json:"graph_json,omitempty"`
}

// IPAMSubnetEnt represents a managed IPv4/IPv6 subnet in IPAM.
type IPAMSubnetEnt struct {
	ID             string `json:"id"`
	CIDR           string `json:"cidr"`
	ParentID       string `json:"parent_id,omitempty"`
	Name           string `json:"name"`
	VLANID         int    `json:"vlan_id,omitempty"`
	Gateway        string `json:"gateway,omitempty"`
	Description    string `json:"description,omitempty"`
	AlertThreshold int    `json:"alert_threshold,omitempty"`
	UpdatedAt      int64  `json:"updated_at"`
}

// IPAMAddressEnt represents a managed/reserved IP address allocation in IPAM.
type IPAMAddressEnt struct {
	ID          string `json:"id"`
	IP          string `json:"ip"`
	SubnetID    string `json:"subnet_id"`
	Status      string `json:"status"` // reserved, static, dhcp
	Hostname    string `json:"hostname,omitempty"`
	MAC         string `json:"mac,omitempty"`
	Owner       string `json:"owner,omitempty"`
	Description string `json:"description,omitempty"`
	NodeID      string `json:"node_id,omitempty"`
	UpdatedAt   int64  `json:"updated_at"`
}

// CredentialEnt stores reusable SSH/SNMP authentication profiles.
type CredentialEnt struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Type         string `json:"type"` // ssh, snmp, both
	SSHUser      string `json:"ssh_user,omitempty"`
	Password     string `json:"password,omitempty"`
	UseSystemKey bool   `json:"use_system_key"`
	SNMPMode     string `json:"snmp_mode,omitempty"`
	Community    string `json:"community,omitempty"`
	SNMPUser     string `json:"snmp_user,omitempty"`
	SNMPPassword string `json:"snmp_password,omitempty"`
	Description  string `json:"description,omitempty"`
	UpdatedAt    int64  `json:"updated_at"`
}

// RADIUSSessionEnt tracks an 802.1X / RADIUS accounting session.
type RADIUSSessionEnt struct {
	ID               string `json:"id"` // Acct-Session-Id
	Username         string `json:"username"`
	CallingStationID string `json:"calling_station_id,omitempty"` // Client MAC
	CalledStationID  string `json:"called_station_id,omitempty"`  // AP MAC / SSID
	NASIP            string `json:"nas_ip,omitempty"`
	FramedIP         string `json:"framed_ip,omitempty"`
	VLAN             string `json:"vlan,omitempty"`
	Status           string `json:"status"` // active, stopped
	InputOctets      int64  `json:"input_octets"`
	OutputOctets     int64  `json:"output_octets"`
	SessionTime      int64  `json:"session_time"`
	TerminateCause   string `json:"terminate_cause,omitempty"`
	StartTime        int64  `json:"start_time"`
	LastUpdate       int64  `json:"last_update"`
}

// MaintenanceWindowEnt defines a scheduled alert suppression window.
type MaintenanceWindowEnt struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	TargetType  string `json:"target_type"` // all, node, group
	TargetID    string `json:"target_id,omitempty"`
	StartTime   int64  `json:"start_time"` // UnixNano
	EndTime     int64  `json:"end_time"`   // UnixNano
	Enabled     bool   `json:"enabled"`
	Description string `json:"description,omitempty"`
}

// ConfigBackupEnt stores a device configuration snapshot retrieved via SSH.
type ConfigBackupEnt struct {
	ID        string `json:"id"`
	NodeID    string `json:"node_id"`
	NodeName  string `json:"node_name"`
	Command   string `json:"command"`
	Content   string `json:"content"`
	Hash      string `json:"hash"`
	Changed   bool   `json:"changed"`
	DiffText  string `json:"diff_text,omitempty"`
	CreatedAt int64  `json:"created_at"`
}






