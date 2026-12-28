package datastore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"

	"golang.org/x/oauth2"
)

var (
	ErrNotFound       = errors.New("record not found")
	ErrAlreadyExists  = errors.New("record already exists")
	ErrInvalidID      = errors.New("invalid id")
	ErrInvalidParams  = errors.New("invalid parameters")
	ErrDBNotOpen      = errors.New("database not open")
)

// GenerateID generates a random 16-hex character ID matching twsnmpfk.
func GenerateID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// DataStore is the interface for managing topology and configuration persistence.
type DataStore interface {
	// Lifecycle
	Close() error
	GetDataDir() string

	// Nodes
	GetNode(ctx context.Context, id string) (*NodeEnt, error)
	ListNodes(ctx context.Context) ([]*NodeEnt, error)
	SaveNode(ctx context.Context, node *NodeEnt) error
	SaveNodes(ctx context.Context, nodes []*NodeEnt) error
	UpdateNodeState(ctx context.Context, node *NodeEnt) error
	DeleteNode(ctx context.Context, id string) error

	// Lines
	GetLine(ctx context.Context, id string) (*LineEnt, error)
	ListLines(ctx context.Context) ([]*LineEnt, error)
	SaveLine(ctx context.Context, line *LineEnt) error
	DeleteLine(ctx context.Context, id string) error

	// Networks
	GetNetwork(ctx context.Context, id string) (*NetworkEnt, error)
	ListNetworks(ctx context.Context) ([]*NetworkEnt, error)
	SaveNetwork(ctx context.Context, nw *NetworkEnt) error
	DeleteNetwork(ctx context.Context, id string) error

	// DrawItems
	GetDrawItem(ctx context.Context, id string) (*DrawItemEnt, error)
	ListDrawItems(ctx context.Context) ([]*DrawItemEnt, error)
	SaveDrawItem(ctx context.Context, item *DrawItemEnt) error
	DeleteDrawItem(ctx context.Context, id string) error

	// Bulk Map Clear (Nodes, Networks, DrawItems, Lines, Pollings, AIResults)
	ClearMapElements(ctx context.Context) (*ClearMapResult, error)

	// Pollings
	GetPolling(ctx context.Context, id string) (*PollingEnt, error)
	ListPollings(ctx context.Context) ([]*PollingEnt, error)
	SavePolling(ctx context.Context, p *PollingEnt) error
	UpdatePollingState(ctx context.Context, p *PollingEnt) error
	DeletePolling(ctx context.Context, id string) error

	// Configurations
	GetMapConf(ctx context.Context) (*MapConfEnt, error)
	SaveMapConf(ctx context.Context, conf *MapConfEnt) error
	GetNotifyConf(ctx context.Context) (*NotifyConfEnt, error)
	SaveNotifyConf(ctx context.Context, conf *NotifyConfEnt) error
	GetLocConf(ctx context.Context) (*LocConfEnt, error)
	SaveLocConf(ctx context.Context, conf *LocConfEnt) error
	GetBackImage(ctx context.Context) (*BackImageEnt, error)
	SaveBackImage(ctx context.Context, bi *BackImageEnt) error
	GetDiscoverConf(ctx context.Context) (*DiscoverConfEnt, error)
	SaveDiscoverConf(ctx context.Context, conf *DiscoverConfEnt) error

	// Notify OAuth2 Token & Deduplication State
	GetNotifyOAuth2Token() *oauth2.Token
	SaveNotifyOAuth2Token(token *oauth2.Token)
	DeleteNotifyOAuth2Token()
	HasValidNotifyOAuth2Token(n *NotifyConfEnt) bool
	GetLastNotifyTime() int64
	SaveLastNotifyTime(t int64) error

	// Mail Templates
	LoadMailTemplate(t string) string

	// Event Logs
	AddEventLog(ctx context.Context, event *EventLogEnt) error
	ListEventLogs(ctx context.Context, limit int) ([]*EventLogEnt, error)
	QueryEventLogs(ctx context.Context, filter EventLogFilter) ([]*EventLogEnt, error)
	DeleteEventLogs(ctx context.Context) error
	CleanOldEventLogs(ctx context.Context, days int) (int, error)
	CountEventLogs(ctx context.Context) (int64, error)

	// ForEach iterators (in-memory cache, no error return, callback returns false to stop)
	ForEachNodes(fn func(*NodeEnt) bool)
	ForEachNetworks(fn func(*NetworkEnt) bool)
	ForEachLines(fn func(*LineEnt) bool)
	ForEachPollings(fn func(*PollingEnt) bool)
	// ForEachLastEventLog iterates event logs in reverse chronological order
	ForEachLastEventLog(fn func(*EventLogEnt) bool)

	// AI Results & Config
	GetAIResult(pollingID string) (*AIResultEnt, error)
	SaveAIResult(ctx context.Context, result *AIResultEnt) error
	DeleteAIResult(ctx context.Context, id string) error
	GetAIConf(ctx context.Context) (*AIConfEnt, error)
	SaveAIConf(ctx context.Context, conf *AIConfEnt) error
	GetDBSize() int64

	// ARP Table
	SaveArpTable(ctx context.Context, entries []*ArpEnt) error
	LoadArpTable(ctx context.Context) ([]*ArpEnt, error)
	DeleteArpEntries(ctx context.Context, ips []string) error
	ResetArpTable(ctx context.Context) error

	// OpenTelemetry (OTel)
	ListOTelMetrics(ctx context.Context) ([]*OTelMetricEnt, error)
	GetOTelMetric(ctx context.Context, host, service, scope, name string) (*OTelMetricEnt, error)
	SaveOTelMetric(ctx context.Context, m *OTelMetricEnt) error
	DeleteOTelMetric(ctx context.Context, host, service, scope, name string) error
	ForEachOTelMetric(fn func(*OTelMetricEnt) bool)
	GetOTelTraceBuckets(ctx context.Context) ([]string, error)
	ListOTelTraces(ctx context.Context, buckets []string, limit int) ([]*OTelTraceSummaryEnt, error)
	GetOTelTrace(ctx context.Context, bucket, traceID string) (*OTelTraceEnt, error)
	SaveOTelTraces(ctx context.Context, traces []*OTelTraceEnt) error
	ForEachOTelTrace(bucket string, fn func(*OTelTraceEnt) bool) error
	GetOTelTraceDAG(ctx context.Context, buckets []string) (*OTelTraceDAGEnt, error)
	DeleteAllOTelData(ctx context.Context) error
	CleanOldOTelData(ctx context.Context, retentionHours int) error

	// MQTT Stats
	ListMqttStats(ctx context.Context) ([]*MqttStatEnt, error)
	SaveMqttStat(ctx context.Context, s *MqttStatEnt) error
	SaveMqttStats(ctx context.Context, stats []*MqttStatEnt) error
	DeleteMqttStats(ctx context.Context, ids []string) error
	DeleteAllMqttStats(ctx context.Context) error
	CleanOldMqttStats(ctx context.Context, days int) error

	// Certificate Monitors (External TLS Monitor)
	ListCertMonitors(ctx context.Context) ([]*CertMonitorEnt, error)
	GetCertMonitor(ctx context.Context, id string) (*CertMonitorEnt, error)
	SaveCertMonitor(ctx context.Context, c *CertMonitorEnt) error
	DeleteCertMonitor(ctx context.Context, id string) error

	// Sensors (Remote Sensors Reporting to TWSNMP)
	ListSensors(ctx context.Context) ([]*SensorEnt, error)
	GetSensor(ctx context.Context, id string) (*SensorEnt, error)
	SaveSensor(ctx context.Context, s *SensorEnt) error
	DeleteSensors(ctx context.Context, ids []string) error
	DeleteAllSensors(ctx context.Context) error
	ToggleSensorIgnore(ctx context.Context, id string) error
	UpdateSensor(host, sensorType, param string, count int64)
	CheckSensorStats(host, sensorType, param string, count, send, total int64, ps float64)
	CheckSensorMonitor(host, sensorType, param string, cpu, mem, load, txSpeed, rxSpeed float64, sent, recv, proc int64)
	EvaluateSensorStates(ctx context.Context)

	// Log-derived reports (twWifiScan, twBlueScan, twpcap, twwinlog).
	// Entities are stored as JSON per report kind and keyed by entity ID.
	// GetLogReportData returns (nil, nil) when the entity does not exist.
	GetLogReportData(ctx context.Context, kind, id string) ([]byte, error)
	ListLogReportData(ctx context.Context, kind string) (map[string][]byte, error)
	SaveLogReportData(ctx context.Context, kind string, items map[string][]byte) error
	DeleteLogReportData(ctx context.Context, kind string, ids []string) error
	// ResetLogReportData removes every entity of the kind. Kind "" removes all kinds.
	ResetLogReportData(ctx context.Context, kind string) error

	// Custom Icons
	GetCustomIcons(ctx context.Context) ([]*IconEnt, error)
	SaveCustomIcon(ctx context.Context, icon *IconEnt) error
	SaveCustomIcons(ctx context.Context, icons []*IconEnt) error
	DeleteCustomIcon(ctx context.Context, name string) error

	// Users & Authentication
	GetUser(ctx context.Context, user string) (*UserEnt, error)
	ListUsers(ctx context.Context) ([]*UserEnt, error)
	SaveUser(ctx context.Context, user *UserEnt) error
	DeleteUser(ctx context.Context, user string) error
	CountUsers(ctx context.Context) (int, error)
	GetAuthSecret(ctx context.Context) ([]byte, error)
	SaveAuthSecret(ctx context.Context, secret []byte) error

	// PKI (Private Certificate Authority)
	GetPKIConf(ctx context.Context) (*PKIConfEnt, error)
	SavePKIConf(ctx context.Context, conf *PKIConfEnt) error
	ListPKICerts(ctx context.Context) ([]*PKICertEnt, error)
	GetPKICert(ctx context.Context, id string) (*PKICertEnt, error)
	SavePKICert(ctx context.Context, cert *PKICertEnt) error
	DeletePKICert(ctx context.Context, id string) error
	DeleteAllPKICerts(ctx context.Context) error
	ForEachPKICert(fn func(*PKICertEnt) bool)

	// Database Backup, Rotation & Restore
	GetBackupConf(ctx context.Context) (*BackupConfEnt, error)
	SaveBackupConf(ctx context.Context, conf *BackupConfEnt) error
	GetWAFConf(ctx context.Context) (*WAFConfEnt, error)
	SaveWAFConf(ctx context.Context, conf *WAFConfEnt) error
	BackupDB(ctx context.Context, dstFile string, configOnly bool) (int64, error)
	RotateBackups(backupDir string, maxGenerations int) error
	ListBackups(backupDir string) ([]*BackupFileInfo, error)
	DeleteBackup(backupDir, name string) error
	GetBackupFilePath(backupDir, name string) (string, error)
	RestoreDB(backupFile string) error
	SyncRestoreDB(snapshotFile string) error
	CompactDB(dstFile string) error
	FlushAll()

	// Topology Snapshots
	SaveTopologySnapshot(ctx context.Context, snap *TopologySnapshotEnt) error
	ListTopologySnapshots(ctx context.Context) ([]*TopologySnapshotEnt, error)
	GetTopologySnapshot(ctx context.Context, id string) (*TopologySnapshotEnt, error)
	DeleteTopologySnapshot(ctx context.Context, id string) error

	// Managed IPAM (Subnets & Addresses)
	ListIPAMSubnets(ctx context.Context) ([]*IPAMSubnetEnt, error)
	GetIPAMSubnet(ctx context.Context, id string) (*IPAMSubnetEnt, error)
	SaveIPAMSubnet(ctx context.Context, subnet *IPAMSubnetEnt) error
	DeleteIPAMSubnet(ctx context.Context, id string) error
	ListIPAMAddresses(ctx context.Context, subnetID string) ([]*IPAMAddressEnt, error)
	SaveIPAMAddress(ctx context.Context, addr *IPAMAddressEnt) error
	DeleteIPAMAddress(ctx context.Context, id string) error

	// Credentials & Configuration Backups
	ListCredentials(ctx context.Context) ([]*CredentialEnt, error)
	GetCredential(ctx context.Context, id string) (*CredentialEnt, error)
	SaveCredential(ctx context.Context, cred *CredentialEnt) error
	DeleteCredential(ctx context.Context, id string) error
	ListConfigBackups(ctx context.Context, nodeID string) ([]*ConfigBackupEnt, error)
	GetConfigBackup(ctx context.Context, id string) (*ConfigBackupEnt, error)
	SaveConfigBackup(ctx context.Context, b *ConfigBackupEnt) error
	DeleteConfigBackup(ctx context.Context, id string) error

	// System SSH Client Keypair (auto-generated Ed25519)
	GetOrCreateSSHKeyPair(ctx context.Context) (privPEM string, pubAuthorized string, err error)
	RegenerateSSHKeyPair(ctx context.Context) (pubAuthorized string, err error)

	// RADIUS 802.1X Sessions
	ListRADIUSSessions(ctx context.Context) ([]*RADIUSSessionEnt, error)
	SaveRADIUSSession(ctx context.Context, s *RADIUSSessionEnt) error
	DeleteRADIUSSession(ctx context.Context, id string) error

	// Maintenance Windows
	ListMaintenanceWindows(ctx context.Context) ([]*MaintenanceWindowEnt, error)
	SaveMaintenanceWindow(ctx context.Context, w *MaintenanceWindowEnt) error
	DeleteMaintenanceWindow(ctx context.Context, id string) error
}


// AIResultEnt holds AI anomaly detection results for a polling.
type AIResultEnt struct {
	PollingID string      `json:"PollingID"`
	ScoreData [][]float64 `json:"ScoreData"`
	LastTime  int64       `json:"LastTime"`
}

// AIListEnt represents an entry in the AI anomaly detection list report.
type AIListEnt struct {
	ID       string  `json:"ID"`
	Node     string  `json:"Node"`
	Polling  string  `json:"Polling"`
	Score    float64 `json:"Score"`
	Count    int     `json:"Count"`
	LastTime int64   `json:"LastTime"`
}

// AIConfEnt defines anomaly detection threshold settings.
type AIConfEnt struct {
	HighThreshold float64 `json:"HighThreshold"`
	LowThreshold  float64 `json:"LowThreshold"`
	WarnThreshold float64 `json:"WarnThreshold"`
}

// ClearMapResult summarizes the number of map elements removed by ClearMapElements.
type ClearMapResult struct {
	Nodes     int `json:"nodes"`
	Networks  int `json:"networks"`
	DrawItems int `json:"draw_items"`
	Lines     int `json:"lines"`
	Pollings  int `json:"pollings"`
}

