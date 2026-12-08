package ha

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	RoleStandalone = "standalone"
	RoleActive     = "active"
	RoleStandby    = "standby"

	PriorityPrimary   = "primary"
	PrioritySecondary = "secondary"

	StandbyReceiverSilentDrop = "silent_drop"
	StandbyReceiverClose      = "close"

	configFileName = "ha.json"
)

// Config defines node-local High Availability configuration stored in <datadir>/ha.json.
// Keeping this outside twsnmpneo.db ensures database replication never overwrites node identity or peer URLs.
type Config struct {
	Enable             bool   `json:"enable"`
	NodeID             string `json:"node_id"`
	Priority           string `json:"priority"`             // "primary" or "secondary"
	PeerURL            string `json:"peer_url"`             // e.g. "https://192.168.1.102:8080"
	Secret             string `json:"secret,omitempty"`     // 256-bit shared secret (hex)
	HasSecret          bool   `json:"has_secret,omitempty"` // populated for UI responses when Secret is masked
	AllowedPeerIPs     string `json:"allowed_peer_ips"`     // optional comma-separated IPs/CIDRs ("*" to allow any IP with valid HMAC)
	WitnessIPs         string `json:"witness_ips"`          // optional comma-separated IPs or host:port targets
	HeartbeatSec       int    `json:"heartbeat_sec"`        // default: 5
	FailThreshold      int    `json:"fail_threshold"`       // default: 3
	SyncIntervalSec    int    `json:"sync_interval_sec"`    // default: 60
	SyncParquet        bool   `json:"sync_parquet"`         // default: true
	StandbyReceiver    string `json:"standby_receiver"`     // "silent_drop" or "close"
	InsecureSkipVerify bool   `json:"insecure_skip_verify"` // allow self-signed TLS on peer
	Epoch              uint64 `json:"epoch"`                // monotonic term counter
}

// CLIOverrides captures explicit CLI flags or TWSNMP_HA_* environment variables.
type CLIOverrides struct {
	HasEnable          bool
	Enable             bool
	NodeID             string
	Priority           string
	PeerURL            string
	Secret             string
	AllowedPeerIPs     string
	WitnessIPs         string
	HeartbeatSec       int
	FailThreshold      int
	SyncIntervalSec    int
	HasSyncParquet     bool
	SyncParquet        bool
	StandbyReceiver    string
	HasInsecureSkipTLS bool
	InsecureSkipTLS    bool
}

// DefaultConfig returns a normalized default HA configuration.
func DefaultConfig() Config {
	return Config{
		Enable:          false,
		NodeID:          generateNodeID(),
		Priority:        PriorityPrimary,
		HeartbeatSec:    5,
		FailThreshold:   3,
		SyncIntervalSec: 60,
		SyncParquet:     true,
		StandbyReceiver: StandbyReceiverSilentDrop,
		Epoch:           1,
	}
}

func generateNodeID() string {
	host, err := os.Hostname()
	host = strings.TrimSpace(host)
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	suffix := hex.EncodeToString(b)
	if err == nil && host != "" {
		return fmt.Sprintf("%s-%s", host, suffix)
	}
	return "node-" + suffix
}

// GenerateSecret generates a cryptographically random 256-bit hex secret.
func GenerateSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate random secret: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// Normalize validates and fills default values on Config.
func (c *Config) Normalize() {
	if strings.TrimSpace(c.NodeID) == "" {
		c.NodeID = generateNodeID()
	}
	p := strings.ToLower(strings.TrimSpace(c.Priority))
	if p != PrioritySecondary {
		c.Priority = PriorityPrimary
	} else {
		c.Priority = PrioritySecondary
	}
	c.PeerURL = strings.TrimRight(strings.TrimSpace(c.PeerURL), "/")
	c.Secret = strings.TrimSpace(c.Secret)
	c.AllowedPeerIPs = strings.TrimSpace(c.AllowedPeerIPs)
	c.WitnessIPs = strings.TrimSpace(c.WitnessIPs)

	if c.HeartbeatSec < 1 {
		c.HeartbeatSec = 5
	}
	if c.HeartbeatSec > 300 {
		c.HeartbeatSec = 300
	}
	if c.FailThreshold < 1 {
		c.FailThreshold = 3
	}
	if c.FailThreshold > 60 {
		c.FailThreshold = 60
	}
	if c.SyncIntervalSec < 5 {
		c.SyncIntervalSec = 60
	}
	if c.SyncIntervalSec > 86400 {
		c.SyncIntervalSec = 86400
	}
	sr := strings.ToLower(strings.TrimSpace(c.StandbyReceiver))
	if sr == StandbyReceiverClose {
		c.StandbyReceiver = StandbyReceiverClose
	} else {
		c.StandbyReceiver = StandbyReceiverSilentDrop
	}
	if c.Epoch == 0 {
		c.Epoch = 1
	}
}

// ValidatePeerURL validates and normalizes an HA peer base URL.
// An empty string is allowed (peer not configured). Non-empty URLs must use
// http or https, specify a non-empty host, and omit credentials, paths, queries,
// fragments, and link-local addresses.
func ValidatePeerURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid peer_url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("invalid peer_url scheme %q: must be http or https", u.Scheme)
	}
	if u.User != nil {
		return "", fmt.Errorf("invalid peer_url: userinfo is not allowed")
	}
	host := u.Hostname()
	if host == "" || strings.TrimSpace(host) != host {
		return "", fmt.Errorf("invalid peer_url: missing or invalid host")
	}
	if u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("invalid peer_url: path, query, and fragment are not allowed")
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLinkLocalUnicast() {
		return "", fmt.Errorf("invalid peer_url: link-local address is not allowed")
	}
	return (&url.URL{Scheme: scheme, Host: u.Host}).String(), nil
}

func buildPeerURL(baseURL, path string, query url.Values) (string, error) {
	normalized, err := ValidatePeerURL(baseURL)
	if err != nil {
		return "", err
	}
	if normalized == "" {
		return "", fmt.Errorf("peer not configured")
	}
	u, err := url.Parse(normalized)
	if err != nil {
		return "", err
	}
	u.Path = path
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}
	return u.String(), nil
}

// Public returns a sanitized copy suitable for returning to the Web UI (secret masked).
func (c Config) Public() Config {
	cp := c
	cp.HasSecret = cp.Secret != ""
	cp.Secret = ""
	return cp
}

// ApplyOverrides merges explicit CLI flags / environment variables onto cfg.
func (c *Config) ApplyOverrides(o CLIOverrides) {
	if o.HasEnable {
		c.Enable = o.Enable
	}
	if o.NodeID != "" {
		c.NodeID = o.NodeID
	}
	if o.Priority != "" {
		c.Priority = o.Priority
	}
	if o.PeerURL != "" {
		c.PeerURL = o.PeerURL
	}
	if o.Secret != "" {
		c.Secret = o.Secret
	}
	if o.AllowedPeerIPs != "" {
		c.AllowedPeerIPs = o.AllowedPeerIPs
	}
	if o.WitnessIPs != "" {
		c.WitnessIPs = o.WitnessIPs
	}
	if o.HeartbeatSec > 0 {
		c.HeartbeatSec = o.HeartbeatSec
	}
	if o.FailThreshold > 0 {
		c.FailThreshold = o.FailThreshold
	}
	if o.SyncIntervalSec > 0 {
		c.SyncIntervalSec = o.SyncIntervalSec
	}
	if o.HasSyncParquet {
		c.SyncParquet = o.SyncParquet
	}
	if o.StandbyReceiver != "" {
		c.StandbyReceiver = o.StandbyReceiver
	}
	if o.HasInsecureSkipTLS {
		c.InsecureSkipVerify = o.InsecureSkipTLS
	}
	c.Normalize()
}

// LoadConfig loads <datadir>/ha.json, returning DefaultConfig() if the file does not yet exist.
func LoadConfig(dataDir string) (Config, error) {
	cfg := DefaultConfig()
	if dataDir == "" {
		return cfg, nil
	}
	path := filepath.Join(dataDir, configFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read ha config: %w", err)
	}
	var raw map[string]any
	_ = json.Unmarshal(data, &raw)
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse ha config: %w", err)
	}
	if raw != nil {
		if _, ok := raw["sync_parquet"]; !ok {
			cfg.SyncParquet = true
		}
	}
	cfg.Normalize()
	return cfg, nil
}

// SaveConfig atomically writes <datadir>/ha.json with 0600 permissions.
func SaveConfig(dataDir string, cfg Config) error {
	if dataDir == "" {
		return fmt.Errorf("empty data directory")
	}
	cfg.Normalize()
	cfg.HasSecret = false

	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal ha config: %w", err)
	}
	path := filepath.Join(dataDir, configFileName)
	tmpFile, err := os.CreateTemp(dataDir, configFileName+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp ha config: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmpFile.Chmod(0600); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("chmod temp ha config: %w", err)
	}
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write temp ha config: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp ha config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename ha config: %w", err)
	}
	cleanup = false
	return nil
}
