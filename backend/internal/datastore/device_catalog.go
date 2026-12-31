package datastore

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed conf/devices/*.json
var embeddedDeviceCatalogFS embed.FS

// ErrDeviceCatalogDirNotSet is returned when user device catalog operations are called without a data directory.
var ErrDeviceCatalogDirNotSet = errors.New("device catalog data directory is not configured")

// DeviceStyleEnt defines parametric rendering colors and options for a device panel.
type DeviceStyleEnt struct {
	ChassisColor string `json:"chassisColor,omitempty"`
	BezelColor   string `json:"bezelColor,omitempty"`
	AccentColor  string `json:"accentColor,omitempty"`
	RackEars     bool   `json:"rackEars"`
	LabelText    string `json:"labelText,omitempty"`
}

// DeviceSNMPMatchEnt defines SNMP-based identification rules.
type DeviceSNMPMatchEnt struct {
	SysObjectIDs         []string `json:"sysObjectIDs,omitempty"`
	EntPhysicalModelName []string `json:"entPhysicalModelName,omitempty"`
	SysDescr             []string `json:"sysDescr,omitempty"`
	MinPorts             int      `json:"minPorts,omitempty"`
	MaxPorts             int      `json:"maxPorts,omitempty"`
}

// DeviceGNMIMatchEnt defines gNMI-based identification rules.
type DeviceGNMIMatchEnt struct {
	PartNo []string `json:"partNo,omitempty"`
}

// DeviceSSHMatchEnt defines SSH-based identification rules.
type DeviceSSHMatchEnt struct {
	Command string `json:"command,omitempty"`
	Pattern string `json:"pattern,omitempty"`
}

// DeviceMatchEnt groups all device identification rules.
type DeviceMatchEnt struct {
	SNMP DeviceSNMPMatchEnt `json:"snmp,omitempty"`
	GNMI DeviceGNMIMatchEnt `json:"gnmi,omitempty"`
	SSH  DeviceSSHMatchEnt  `json:"ssh,omitempty"`
}

// DeviceImageEnt holds optional bundled/custom image reference.
type DeviceImageEnt struct {
	File string `json:"file,omitempty"`
}

// DevicePortDefEnt describes a single physical port and its normalized panel coordinates.
type DevicePortDefEnt struct {
	ID                  string   `json:"id"`
	Label               string   `json:"label"`
	Aliases             []string `json:"aliases,omitempty"`
	Type                string   `json:"type,omitempty"` // "1000base-t" | "1000base-x-sfp" | "10gbase-x-sfpp" | "console" | ...
	X                   float64  `json:"x"`              // 0.0 - 1.0
	Y                   float64  `json:"y"`              // 0.0 - 1.0
	Row                 string   `json:"row,omitempty"`  // "top" | "bottom"
	CoordinatesVerified bool     `json:"coordinatesVerified,omitempty"`
}

// DeviceCatalogEnt represents one device definition in the catalog.
type DeviceCatalogEnt struct {
	SchemaVersion int                `json:"schemaVersion"`
	ID            string             `json:"id"`
	Vendor        string             `json:"vendor"`
	Model         string             `json:"model"`
	Category      string             `json:"category,omitempty"` // "switch" | "router" | "firewall"
	RackUnits     int                `json:"rackUnits,omitempty"`
	AspectRatio   float64            `json:"aspectRatio,omitempty"`
	Style         DeviceStyleEnt     `json:"style,omitempty"`
	Match         DeviceMatchEnt     `json:"match,omitempty"`
	Image         DeviceImageEnt     `json:"image,omitempty"`
	Ports         []DevicePortDefEnt `json:"ports,omitempty"`
	Source        string             `json:"source,omitempty"`   // "builtin" | "user"
	HasImage      bool               `json:"hasImage,omitempty"` // computed at load/query time
}

var (
	deviceCatalogDataDir string
	deviceCatalogMap     = map[string]*DeviceCatalogEnt{}
	deviceCatalogList    = []*DeviceCatalogEnt{}
	deviceCatalogLock    sync.RWMutex
	validDeviceIDRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	deviceImageExts      = []string{".png", ".webp", ".jpg", ".jpeg", ".svg"}
)

// SetDeviceCatalogDataDir configures the base data directory used for user device definitions and images.
func SetDeviceCatalogDataDir(dataDir string) {
	deviceCatalogLock.Lock()
	deviceCatalogDataDir = strings.TrimSpace(dataDir)
	deviceCatalogLock.Unlock()
}

// GetDeviceCatalogDataDir returns the configured base data directory.
func GetDeviceCatalogDataDir() string {
	deviceCatalogLock.RLock()
	defer deviceCatalogLock.RUnlock()
	return deviceCatalogDataDir
}

// IsValidDeviceID validates that a device ID is safe for filenames and lookups.
func IsValidDeviceID(id string) bool {
	return validDeviceIDRe.MatchString(id)
}

// GetDeviceCatalogDir returns the user device catalog directory (<dataDir>/devices).
func GetDeviceCatalogDir() string {
	dir := GetDeviceCatalogDataDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "devices")
}

// GetDeviceImagesDir returns the user device images directory (<dataDir>/devices/images).
func GetDeviceImagesDir() string {
	dir := GetDeviceCatalogDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "images")
}

// ParseDeviceDefsJSON parses either a single DeviceCatalogEnt JSON object or an array of them.
func ParseDeviceDefsJSON(data []byte) ([]*DeviceCatalogEnt, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty device catalog JSON")
	}
	if trimmed[0] == '[' {
		var list []*DeviceCatalogEnt
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return nil, err
		}
		return list, nil
	}
	var single DeviceCatalogEnt
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return nil, err
	}
	return []*DeviceCatalogEnt{&single}, nil
}

// ValidateDeviceDef validates and normalizes a device definition.
func ValidateDeviceDef(d *DeviceCatalogEnt) error {
	if d == nil {
		return fmt.Errorf("nil device definition")
	}
	d.ID = strings.TrimSpace(d.ID)
	if !IsValidDeviceID(d.ID) {
		return fmt.Errorf("invalid device id: %q (must match ^[a-z0-9][a-z0-9._-]{0,63}$)", d.ID)
	}
	if d.SchemaVersion == 0 {
		d.SchemaVersion = 1
	}
	if d.RackUnits <= 0 {
		d.RackUnits = 1
	}
	if d.AspectRatio <= 0 {
		d.AspectRatio = 8.5
	}
	if d.Model == "" {
		d.Model = d.ID
	}
	if d.Image.File != "" {
		d.Image.File = filepath.Base(d.Image.File)
		if d.Image.File == "." || d.Image.File == ".." || d.Image.File == string(filepath.Separator) {
			d.Image.File = ""
		}
	}
	for i := range d.Ports {
		if d.Ports[i].X < 0 {
			d.Ports[i].X = 0
		} else if d.Ports[i].X > 1 {
			d.Ports[i].X = 1
		}
		if d.Ports[i].Y < 0 {
			d.Ports[i].Y = 0
		} else if d.Ports[i].Y > 1 {
			d.Ports[i].Y = 1
		}
	}
	return nil
}

// LoadDeviceCatalog loads embedded device definitions and merges user overrides from <dataDir>/devices/*.json.
func LoadDeviceCatalog() {
	loaded := make(map[string]*DeviceCatalogEnt)

	// 1. Load embedded conf/devices/*.json
	entries, err := fs.ReadDir(embeddedDeviceCatalogFS, "conf/devices")
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
				continue
			}
			data, err := fs.ReadFile(embeddedDeviceCatalogFS, "conf/devices/"+entry.Name())
			if err != nil {
				slog.Warn("LoadDeviceCatalog embedded read failed", "file", entry.Name(), "err", err)
				continue
			}
			defs, err := ParseDeviceDefsJSON(data)
			if err != nil {
				slog.Warn("LoadDeviceCatalog embedded parse failed", "file", entry.Name(), "err", err)
				continue
			}
			for _, d := range defs {
				if err := ValidateDeviceDef(d); err != nil {
					slog.Warn("LoadDeviceCatalog embedded validate failed", "file", entry.Name(), "err", err)
					continue
				}
				d.Source = "builtin"
				loaded[d.ID] = d
			}
		}
	} else {
		slog.Warn("LoadDeviceCatalog read embedded dir failed", "err", err)
	}

	// 2. Load user overrides from <dataDir>/devices/*.json
	userDir := GetDeviceCatalogDir()
	if userDir != "" {
		if userEntries, err := os.ReadDir(userDir); err == nil {
			for _, entry := range userEntries {
				if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
					continue
				}
				fullPath := filepath.Join(userDir, entry.Name())
				data, err := os.ReadFile(fullPath)
				if err != nil {
					slog.Warn("LoadDeviceCatalog user read failed", "file", fullPath, "err", err)
					continue
				}
				defs, err := ParseDeviceDefsJSON(data)
				if err != nil {
					slog.Warn("LoadDeviceCatalog user parse failed", "file", fullPath, "err", err)
					continue
				}
				for _, d := range defs {
					if err := ValidateDeviceDef(d); err != nil {
						slog.Warn("LoadDeviceCatalog user validate failed", "file", fullPath, "err", err)
						continue
					}
					d.Source = "user"
					loaded[d.ID] = d
				}
			}
		}
	}

	list := make([]*DeviceCatalogEnt, 0, len(loaded))
	for _, d := range loaded {
		d.HasImage = hasDeviceImage(d)
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Source != list[j].Source {
			// Show user definitions first
			return list[i].Source == "user"
		}
		if list[i].Vendor != list[j].Vendor {
			return list[i].Vendor < list[j].Vendor
		}
		return list[i].Model < list[j].Model
	})

	deviceCatalogLock.Lock()
	deviceCatalogMap = loaded
	deviceCatalogList = list
	deviceCatalogLock.Unlock()
}

// ReloadDeviceCatalog refreshes the in-memory device catalog from embedded and user directories.
func ReloadDeviceCatalog() {
	LoadDeviceCatalog()
}

// GetDeviceCatalog returns a copy of all loaded device catalog entries.
func GetDeviceCatalog() []*DeviceCatalogEnt {
	deviceCatalogLock.RLock()
	if len(deviceCatalogList) == 0 {
		deviceCatalogLock.RUnlock()
		LoadDeviceCatalog()
		deviceCatalogLock.RLock()
	}
	defer deviceCatalogLock.RUnlock()

	ret := make([]*DeviceCatalogEnt, len(deviceCatalogList))
	for i, d := range deviceCatalogList {
		cp := *d
		cp.HasImage = hasDeviceImage(&cp)
		ret[i] = &cp
	}
	return ret
}

// GetDeviceModel returns a single device definition by ID, or nil if not found.
func GetDeviceModel(id string) *DeviceCatalogEnt {
	if id == "" {
		return nil
	}
	deviceCatalogLock.RLock()
	if len(deviceCatalogMap) == 0 {
		deviceCatalogLock.RUnlock()
		LoadDeviceCatalog()
		deviceCatalogLock.RLock()
	}
	d, ok := deviceCatalogMap[id]
	deviceCatalogLock.RUnlock()
	if !ok || d == nil {
		return nil
	}
	cp := *d
	cp.HasImage = hasDeviceImage(&cp)
	return &cp
}

func hasDeviceImage(d *DeviceCatalogEnt) bool {
	if d == nil || !IsValidDeviceID(d.ID) {
		return false
	}
	if p := FindUserDeviceImagePath(d.ID); p != "" {
		return true
	}
	if d.Image.File != "" {
		if _, err := fs.Stat(embeddedDeviceCatalogFS, "conf/devices/images/"+d.Image.File); err == nil {
			return true
		}
	}
	return false
}

// FindUserDeviceImagePath returns the path to a user-provided image for the given device ID, if present.
func FindUserDeviceImagePath(id string) string {
	if !IsValidDeviceID(id) {
		return ""
	}
	imgDir := GetDeviceImagesDir()
	if imgDir == "" {
		return ""
	}
	for _, ext := range deviceImageExts {
		p := filepath.Join(imgDir, id+ext)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

// ReadDeviceImage returns the raw image bytes and file extension (".png", ".svg", etc.) for a device ID.
// User images in <dataDir>/devices/images/ take precedence over embedded images.
func ReadDeviceImage(id string) ([]byte, string, error) {
	if !IsValidDeviceID(id) {
		return nil, "", fmt.Errorf("invalid device id: %q", id)
	}
	if userPath := FindUserDeviceImagePath(id); userPath != "" {
		b, err := os.ReadFile(userPath)
		if err != nil {
			return nil, "", err
		}
		return b, strings.ToLower(filepath.Ext(userPath)), nil
	}
	d := GetDeviceModel(id)
	if d != nil && d.Image.File != "" {
		b, err := fs.ReadFile(embeddedDeviceCatalogFS, "conf/devices/images/"+d.Image.File)
		if err == nil {
			return b, strings.ToLower(filepath.Ext(d.Image.File)), nil
		}
	}
	return nil, "", os.ErrNotExist
}

// SaveUserDeviceDef saves a single device definition JSON into <dataDir>/devices/<id>.json and reloads the catalog.
func SaveUserDeviceDef(d *DeviceCatalogEnt) error {
	if err := ValidateDeviceDef(d); err != nil {
		return err
	}
	dir := GetDeviceCatalogDir()
	if dir == "" {
		return ErrDeviceCatalogDirNotSet
	}
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	toSave := *d
	toSave.Source = ""
	toSave.HasImage = false
	b, err := json.MarshalIndent(&toSave, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(dir, d.ID+".json")
	if err := os.WriteFile(target, b, 0600); err != nil {
		return err
	}
	ReloadDeviceCatalog()
	return nil
}

// DeleteUserDeviceImage removes any user-uploaded image for the given device ID.
func DeleteUserDeviceImage(id string) error {
	if !IsValidDeviceID(id) {
		return fmt.Errorf("invalid device id: %q", id)
	}
	imgDir := GetDeviceImagesDir()
	if imgDir == "" {
		return ErrDeviceCatalogDirNotSet
	}
	for _, ext := range deviceImageExts {
		p := filepath.Join(imgDir, id+ext)
		if _, err := os.Stat(p); err == nil {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
	}
	ReloadDeviceCatalog()
	return nil
}

// DeleteUserDeviceModel deletes a user-defined device JSON (<dataDir>/devices/<id>.json)
// and any associated user image (<dataDir>/devices/images/<id>.*), then reloads the catalog.
func DeleteUserDeviceModel(id string) error {
	if !IsValidDeviceID(id) {
		return fmt.Errorf("invalid device id: %q", id)
	}
	dir := GetDeviceCatalogDir()
	if dir == "" {
		return ErrDeviceCatalogDirNotSet
	}
	defPath := filepath.Join(dir, id+".json")
	if _, err := os.Stat(defPath); err == nil {
		if err := os.Remove(defPath); err != nil {
			return err
		}
	}
	imgDir := GetDeviceImagesDir()
	if imgDir != "" {
		for _, ext := range deviceImageExts {
			p := filepath.Join(imgDir, id+ext)
			if _, err := os.Stat(p); err == nil {
				if err := os.Remove(p); err != nil {
					return err
				}
			}
		}
	}
	ReloadDeviceCatalog()
	return nil
}

// NormalizeNetworkDimensions computes and normalizes NetworkEnt W/H/ImageWidth/HPorts/SystemID
// based on DisplayMode ("device" vs grid).
func NormalizeNetworkDimensions(n *NetworkEnt) {
	if n == nil {
		return
	}
	if n.DisplayMode == "device" {
		w := n.ImageWidth
		if w <= 0 {
			w = 480
		} else if w < 240 {
			w = 240
		} else if w > 1200 {
			w = 1200
		}
		n.ImageWidth = w
		aspect := 8.0
		minH := 86
		if m := GetDeviceModel(n.DeviceModelID); m != nil {
			if m.AspectRatio > 0 {
				aspect = m.AspectRatio
			}
			if m.HasImage {
				minH = 40
			}
		}
		panelH := int(math.Round(float64(w) / aspect))
		if panelH < minH {
			panelH = minH
		}
		n.W = w
		n.H = 24 + panelH + 8
	} else {
		xMax := 5 // 最小幅は5ポート分
		yMax := 0 // 最小の高さは1ポート分
		for _, p := range n.Ports {
			if xMax < p.X {
				xMax = p.X
			}
			if yMax < p.Y {
				yMax = p.Y
			}
		}
		n.W = (xMax+1)*45 + 20
		n.H = (yMax+1)*55 + 12 + 20
	}
	if n.HPorts < 1 {
		n.HPorts = 24
	}
	if n.SystemID == "" {
		n.SystemID = n.IP
	}
}
