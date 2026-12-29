package bbolt

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/i18n"
	"go.etcd.io/bbolt"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"
	"golang.org/x/oauth2"
)

var (
	bucketNodes       = []byte("nodes")
	bucketLines       = []byte("lines")
	bucketNetworks    = []byte("networks")
	bucketItems       = []byte("items")
	bucketPollings    = []byte("pollings")
	bucketConfig      = []byte("config")
	bucketEventLog    = []byte("eventlog")
	bucketArp         = []byte("arp")
	bucketOTelMetric  = []byte("otelMetric")
	bucketOTelTrace   = []byte("otelTrace")
	bucketMqttStat    = []byte("mqttStat")
	bucketPKICerts    = []byte("pkiCertificates")
	bucketCerts       = []byte("certs")
	bucketCertMonitor = []byte("certMonitor")
	bucketLogReport   = []byte("logReport")
	bucketSensor            = []byte("sensor")
	bucketUsers             = []byte("users")
	bucketTopologySnapshots = []byte("topologySnapshots")
	bucketIPAMSubnets       = []byte("ipamSubnets")
	bucketIPAMAddresses     = []byte("ipamAddresses")
	bucketCredentials       = []byte("credentials")
	bucketConfigBackups     = []byte("configBackups")
	bucketRADIUSSessions    = []byte("radiusSessions")
	bucketMaintenance       = []byte("maintenanceWindows")

	keyMapConf           = []byte("mapConf")
	keyNotifyConf        = []byte("notifyConf")
	keyLocConf           = []byte("locConf")
	keyBackImage         = []byte("backImage")
	keyDiscoverConf      = []byte("discoverConf")
	keyNotifyOAuth2Token = []byte("notifyOAuth2Token")
	keyCustomIcons       = []byte("customIcons")
	keyAuthSecret        = []byte("authSecret")
	keyPKIConf           = []byte("pkiConf")
	keyBackupConf        = []byte("backupConf")
	keyWAFConf           = []byte("wafConf")
	keyLastNotifyTime    = []byte("lastNotifyTime")
)


const maxRecentEventLogs = 20000

type kvPair struct {
	id  string
	key []byte
	val []byte
}

// Store implements datastore.DataStore using bbolt.
type Store struct {
	db     *bbolt.DB
	path   string
	closed bool
	mu     sync.RWMutex

	// In-memory cache for ultra-fast queries
	nodes        sync.Map // string -> *datastore.NodeEnt
	lines        sync.Map // string -> *datastore.LineEnt
	networks     sync.Map // string -> *datastore.NetworkEnt
	items        sync.Map // string -> *datastore.DrawItemEnt
	pollings     sync.Map // string -> *datastore.PollingEnt
	otelMetrics  sync.Map // string -> *datastore.OTelMetricEnt
	mqttStats    sync.Map // string -> *datastore.MqttStatEnt
	sensors      sync.Map // string -> *datastore.SensorEnt
	users        sync.Map // string -> *datastore.UserEnt
	aiResults    sync.Map // string -> *datastore.AIResultEnt
	arpTable     sync.Map // string (IP) -> *datastore.ArpEnt
	certMonitors sync.Map // string (ID) -> *datastore.CertMonitorEnt
	pkiCerts     sync.Map // string (ID) -> *datastore.PKICertEnt
	logReports   sync.Map // string (kind) -> *sync.Map (id -> []byte)

	// Dirty tracking for deferred batch persistence (twsnmpfc style)
	dirtyNodes       sync.Map // string (nodeID) -> struct{}
	dirtyPollings    sync.Map // string (pollingID) -> struct{}
	dirtyArp         sync.Map // string (IP) -> struct{}
	dirtyLogReports  sync.Map // string (kind) -> *sync.Map (id -> struct{})
	dirtyOTelMetrics sync.Map // string (metricKey) -> struct{}
	dirtyMqttStats   sync.Map // string (statID) -> struct{}
	dirtySensors     sync.Map // string (sensorID) -> struct{}
	sensorsMu        sync.Mutex
	flushMu          sync.Mutex
	flushStopOnce    sync.Once
	flushStopCh      chan struct{}
	flushDoneCh      chan struct{}

	// Event log in-memory cache (sorted oldest -> newest) & async write buffer
	recentEventsMu  sync.RWMutex
	recentEvents    []*datastore.EventLogEnt
	pendingEventsMu sync.Mutex
	pendingEvents   []kvPair
	eventLogCount   atomic.Int64

	mapConf      datastore.MapConfEnt
	notifyConf   datastore.NotifyConfEnt
	locConf      datastore.LocConfEnt
	backImage    datastore.BackImageEnt
	discoverConf datastore.DiscoverConfEnt
	pkiConf      datastore.PKIConfEnt
	aiConf       datastore.AIConfEnt
	backupConf   datastore.BackupConfEnt
	wafConf      datastore.WAFConfEnt
	confMu       sync.RWMutex

	customIcons []*datastore.IconEnt
	iconsMu     sync.RWMutex

	// Notify OAuth2 token (in-memory cache)
	notifyOAuth2Token *oauth2.Token
	tokenMu           sync.RWMutex
	lastNotifyTime    atomic.Int64

	// Mail templates (in-memory cache loaded from disk or embedded defaults)
	mailTemplates map[string]string
	templateMu    sync.RWMutex
}

// New opens or creates a bbolt database file and initializes buckets and caches.
func New(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	db, err := bbolt.Open(dbPath, 0600, &bbolt.Options{
		Timeout: 2 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("open bbolt db: %w", err)
	}

	s := &Store{
		db:          db,
		path:        dbPath,
		flushStopCh: make(chan struct{}),
		flushDoneCh: make(chan struct{}),
	}

	// Initialize default buckets
	err = db.Update(func(tx *bbolt.Tx) error {
		buckets := [][]byte{
			bucketNodes,
			bucketLines,
			bucketNetworks,
			bucketItems,
			bucketPollings,
			bucketConfig,
			bucketEventLog,
			bucketArp,
			bucketOTelMetric,
			bucketOTelTrace,
			bucketMqttStat,
			bucketPKICerts,
			bucketCerts,
			bucketCertMonitor,
			bucketSensor,
			bucketUsers,
			bucketTopologySnapshots,
			bucketIPAMSubnets,
			bucketIPAMAddresses,
			bucketCredentials,
			bucketConfigBackups,
			bucketRADIUSSessions,
			bucketMaintenance,
		}
		for _, b := range buckets {
			if _, err := tx.CreateBucketIfNotExists(b); err != nil {
				return fmt.Errorf("create bucket %s: %w", string(b), err)
			}
		}

		// Initialize default user if none exists
		userBucket := tx.Bucket(bucketUsers)
		if userBucket != nil {
			var hasAdmin bool
			var userCount int
			_ = userBucket.ForEach(func(k, v []byte) error {
				userCount++
				var u datastore.UserEnt
				if err := json.Unmarshal(v, &u); err == nil {
					if u.Role == "admin" && len(u.PasswordHash) > 0 {
						hasAdmin = true
					}
				}
				return nil
			})

			// If no admin user exists, or no user exists at all, seed default twsnmp user
			twsnmpData := userBucket.Get([]byte("twsnmp"))
			if !hasAdmin || userCount == 0 {
				hash, err := bcrypt.GenerateFromPassword([]byte("twsnmp"), bcrypt.DefaultCost)
				if err != nil {
					return fmt.Errorf("hash default password: %w", err)
				}
				now := time.Now().Unix()
				defaultUser := datastore.UserEnt{
					User:         "twsnmp",
					Name:         "TWSNMP Administrator",
					PasswordHash: string(hash),
					Role:         "admin",
					CreatedAt:    now,
					UpdatedAt:    now,
				}
				data, err := json.Marshal(defaultUser)
				if err != nil {
					return fmt.Errorf("marshal default user: %w", err)
				}
				if err := userBucket.Put([]byte("twsnmp"), data); err != nil {
					return fmt.Errorf("save default user: %w", err)
				}
			} else if twsnmpData != nil {
				// Ensure twsnmp user has a valid password hash
				var u datastore.UserEnt
				if err := json.Unmarshal(twsnmpData, &u); err == nil {
					if u.PasswordHash == "" || !strings.HasPrefix(u.PasswordHash, "$2") {
						hash, err := bcrypt.GenerateFromPassword([]byte("twsnmp"), bcrypt.DefaultCost)
						if err == nil {
							u.PasswordHash = string(hash)
							if u.Role == "" {
								u.Role = "admin"
							}
							if data, err := json.Marshal(u); err == nil {
								_ = userBucket.Put([]byte("twsnmp"), data)
							}
						}
					}
				}
			}
		}

		return nil
	})
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init buckets: %w", err)
	}

	// Load existing data into memory cache
	if err := s.loadCache(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("load cache: %w", err)
	}

	go s.runBackgroundFlusher()

	slog.Info("Initialized bbolt datastore", "path", dbPath)
	return s, nil
}

func (s *Store) loadCache() error {
	err := s.db.View(func(tx *bbolt.Tx) error {
		// Load nodes
		if b := tx.Bucket(bucketNodes); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var n datastore.NodeEnt
				if err := json.Unmarshal(v, &n); err == nil {
					s.nodes.Store(n.ID, &n)
				}
				return nil
			})
		}
		// Load lines
		if b := tx.Bucket(bucketLines); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var l datastore.LineEnt
				if err := json.Unmarshal(v, &l); err == nil {
					s.lines.Store(l.ID, &l)
				}
				return nil
			})
		}
		// Load networks
		if b := tx.Bucket(bucketNetworks); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var nw datastore.NetworkEnt
				if err := json.Unmarshal(v, &nw); err == nil {
					s.networks.Store(nw.ID, &nw)
				}
				return nil
			})
		}
		// Load items
		if b := tx.Bucket(bucketItems); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var item datastore.DrawItemEnt
				if err := json.Unmarshal(v, &item); err == nil {
					s.items.Store(item.ID, &item)
				}
				return nil
			})
		}
		// Load pollings
		if b := tx.Bucket(bucketPollings); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var p datastore.PollingEnt
				if err := json.Unmarshal(v, &p); err == nil {
					s.pollings.Store(p.ID, &p)
				}
				return nil
			})
		}
		// Load configs
		if b := tx.Bucket(bucketConfig); b != nil {
			s.confMu.Lock()
			s.mapConf = datastore.MapConfEnt{}
			if v := b.Get(keyMapConf); v != nil {
				_ = json.Unmarshal(v, &s.mapConf)
				var rawMap map[string]any
				if err := json.Unmarshal(v, &rawMap); err == nil {
					if _, hasOTel := rawMap["EnableOTel"]; !hasOTel {
						s.mapConf.EnableOTel = false
					}
					if _, hasMCP := rawMap["EnableMCP"]; !hasMCP {
						s.mapConf.EnableMCP = false
					}
					if s.mapConf.MCPMode == "" {
						s.mapConf.MCPMode = "auth"
					}
					if s.mapConf.EventLogDays <= 0 {
						if s.mapConf.LogDays > 0 {
							s.mapConf.EventLogDays = s.mapConf.LogDays
						} else {
							s.mapConf.EventLogDays = 30
						}
					}
					if s.mapConf.ParquetLogDays <= 0 {
						if s.mapConf.LogDays > 0 {
							s.mapConf.ParquetLogDays = s.mapConf.LogDays
						} else {
							s.mapConf.ParquetLogDays = 14
						}
					}
					if s.mapConf.ReportDays <= 0 {
						s.mapConf.ReportDays = 30
					}
					if s.mapConf.ReportLimit <= 0 {
						s.mapConf.ReportLimit = 10000
					}
					if s.mapConf.ScoreThreshold <= 0 {
						s.mapConf.ScoreThreshold = 35.0
					}
					if s.mapConf.FumbleThreshold <= 0 {
						s.mapConf.FumbleThreshold = 10
					}
				}
			} else {
				s.initDefaultMapConf()
			}
			s.notifyConf = datastore.NotifyConfEnt{}
			if v := b.Get(keyNotifyConf); v != nil {
				_ = json.Unmarshal(v, &s.notifyConf)
				if s.notifyConf.Interval <= 0 {
					s.notifyConf.Interval = 60
				}
			} else {
				s.initDefaultNotifyConf()
			}
			s.locConf = datastore.LocConfEnt{}
			if v := b.Get(keyLocConf); v != nil {
				_ = json.Unmarshal(v, &s.locConf)
				if s.locConf.Center == "" {
					s.locConf.Center = "139.75,35.68"
				}
				if s.locConf.Zoom <= 0 {
					s.locConf.Zoom = 10
				}
				if s.locConf.IconSize <= 0 {
					s.locConf.IconSize = 24
				}
			} else {
				s.initDefaultLocConf()
			}
			s.backImage = datastore.BackImageEnt{}
			if v := b.Get(keyBackImage); v != nil {
				_ = json.Unmarshal(v, &s.backImage)
			}
			if v := b.Get(keyDiscoverConf); v != nil {
				s.discoverConf = datastore.DiscoverConfEnt{}
				_ = json.Unmarshal(v, &s.discoverConf)
			} else {
				s.discoverConf = datastore.DiscoverConfEnt{
					Timeout:     1,
					Retry:       1,
					AddPolling:  true,
					PortScan:    true,
					AddNetwork:  true,
					AutoLayout:  datastore.AutoLayoutNone,
					SnmpConfigs: []datastore.SnmpConfEnt{},
				}
			}
			// Load PKI Conf
			s.pkiConf = datastore.DefaultPKIConf()
			if v := b.Get(keyPKIConf); v != nil {
				_ = json.Unmarshal(v, &s.pkiConf)
			}
			// Load AI Conf
			s.aiConf = datastore.AIConfEnt{}
			if v := b.Get([]byte("aiConf")); v != nil {
				_ = json.Unmarshal(v, &s.aiConf)
			}
			// Load Backup Conf
			s.backupConf = datastore.BackupConfEnt{
				Mode:         "",
				ScheduleTime: "03:00",
				ConfigOnly:   true,
				Generation:   6,
			}
			if v := b.Get(keyBackupConf); v != nil {
				_ = json.Unmarshal(v, &s.backupConf)
				if s.backupConf.ScheduleTime == "" {
					s.backupConf.ScheduleTime = "03:00"
				}
			}
			// Load WAF Conf
			s.wafConf = datastore.DefaultWAFConf()
			if v := b.Get(keyWAFConf); v != nil {
				_ = json.Unmarshal(v, &s.wafConf)
				_ = datastore.NormalizeWAFConf(&s.wafConf)
			}
			s.confMu.Unlock()

			// Load OAuth2 token
			s.tokenMu.Lock()
			s.notifyOAuth2Token = nil
			if v := b.Get(keyNotifyOAuth2Token); v != nil {
				var t oauth2.Token
				if err := json.Unmarshal(v, &t); err == nil {
					s.notifyOAuth2Token = &t
				}
			}
			s.tokenMu.Unlock()

			// Load last notify timestamp
			if v := b.Get(keyLastNotifyTime); len(v) == 8 {
				s.lastNotifyTime.Store(int64(binary.BigEndian.Uint64(v)))
			} else if len(v) > 0 {
				if parsed, err := strconv.ParseInt(string(v), 10, 64); err == nil {
					s.lastNotifyTime.Store(parsed)
				}
			}

			// Load Custom Icons
			s.iconsMu.Lock()
			s.customIcons = nil
			if v := b.Get(keyCustomIcons); v != nil {
				var icons []*datastore.IconEnt
				if err := json.Unmarshal(v, &icons); err == nil {
					s.customIcons = icons
				}
			}
			s.iconsMu.Unlock()
		}
		// Load OTel metrics
		if b := tx.Bucket(bucketOTelMetric); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var m datastore.OTelMetricEnt
				if err := json.Unmarshal(v, &m); err == nil {
					s.otelMetrics.Store(string(k), &m)
				}
				return nil
			})
		}
		// Load MQTT stats
		if b := tx.Bucket(bucketMqttStat); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var ms datastore.MqttStatEnt
				if err := json.Unmarshal(v, &ms); err == nil {
					s.mqttStats.Store(ms.ID, &ms)
				}
				return nil
			})
		}
		// Load Sensors
		if b := tx.Bucket(bucketSensor); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var sn datastore.SensorEnt
				if err := json.Unmarshal(v, &sn); err == nil {
					sn.StatsLen = len(sn.Stats)
					sn.MonitorsLen = len(sn.Monitors)
					s.sensors.Store(sn.ID, &sn)
				}
				return nil
			})
		}
		// Load Users
		if b := tx.Bucket(bucketUsers); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var u datastore.UserEnt
				if err := json.Unmarshal(v, &u); err == nil {
					s.users.Store(u.User, &u)
				}
				return nil
			})
		}
		// Load AI Results
		if b := tx.Bucket([]byte("ai")); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var r datastore.AIResultEnt
				if err := json.Unmarshal(v, &r); err == nil && r.PollingID != "" {
					s.aiResults.Store(r.PollingID, &r)
				}
				return nil
			})
		}
		// Load ARP Table
		if b := tx.Bucket(bucketArp); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var ent datastore.ArpEnt
				if err := json.Unmarshal(v, &ent); err == nil && ent.IP != "" {
					s.arpTable.Store(ent.IP, &ent)
				}
				return nil
			})
		}
		// Load Cert Monitors
		if b := tx.Bucket(bucketCertMonitor); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				var ent datastore.CertMonitorEnt
				if err := json.Unmarshal(v, &ent); err == nil && ent.ID != "" {
					s.certMonitors.Store(ent.ID, &ent)
				}
				return nil
			})
		}
		// Load PKI Certs & update max serial
		if b := tx.Bucket(bucketCerts); b != nil {
			_ = b.ForEach(func(k, v []byte) error {
				if sn, err := strconv.ParseInt(string(k), 16, 64); err == nil {
					if sn >= s.pkiConf.Serial {
						s.pkiConf.Serial = sn + 1
					}
				}
				var cert datastore.PKICertEnt
				if err := json.Unmarshal(v, &cert); err == nil && cert.ID != "" {
					s.pkiCerts.Store(cert.ID, &cert)
				}
				return nil
			})
		}
		// Load Log Reports
		if root := tx.Bucket(bucketLogReport); root != nil {
			_ = root.ForEachBucket(func(k []byte) error {
				kind := string(k)
				b := root.Bucket(k)
				if b == nil {
					return nil
				}
				m := &sync.Map{}
				_ = b.ForEach(func(ik, iv []byte) error {
					cp := append([]byte(nil), iv...)
					m.Store(string(ik), cp)
					return nil
				})
				s.logReports.Store(kind, m)
				return nil
			})
		}
		// Load Event Log count & recent entries
		if b := tx.Bucket(bucketEventLog); b != nil {
			s.eventLogCount.Store(int64(b.Stats().KeyN))
			c := b.Cursor()
			rev := make([]*datastore.EventLogEnt, 0, maxRecentEventLogs)
			for k, v := c.Last(); k != nil && len(rev) < maxRecentEventLogs; k, v = c.Prev() {
				var ev datastore.EventLogEnt
				if err := json.Unmarshal(v, &ev); err == nil {
					rev = append(rev, &ev)
				}
			}
			for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
				rev[i], rev[j] = rev[j], rev[i]
			}
			s.recentEventsMu.Lock()
			s.recentEvents = rev
			s.recentEventsMu.Unlock()
		} else {
			s.eventLogCount.Store(0)
			s.recentEventsMu.Lock()
			s.recentEvents = nil
			s.recentEventsMu.Unlock()
		}
		return nil
	})
	if err != nil {
		return err
	}

	s.migrateNodeAndNetworkAuth()

	// Initialize mail templates map
	s.mailTemplates = make(map[string]string)

	// Clean up any orphaned pollings or lines left from previously deleted nodes
	s.cleanupOrphans()
	return nil
}

// migrateNodeAndNetworkAuth idempotently migrates legacy shared User/Password fields
// into dedicated protocol-specific fields (SNMPv3, SSH) while keeping User/Password intact
// for EST/SCEP/TWSNMP.
func (s *Store) migrateNodeAndNetworkAuth() {
	var updatedNodes []*datastore.NodeEnt
	s.nodes.Range(func(_, v any) bool {
		n := v.(*datastore.NodeEnt)
		if datastore.MigrateNodeAuth(n) {
			updatedNodes = append(updatedNodes, n)
		}
		return true
	})

	var updatedNetworks []*datastore.NetworkEnt
	s.networks.Range(func(_, v any) bool {
		nw := v.(*datastore.NetworkEnt)
		if datastore.MigrateNetworkAuth(nw) {
			updatedNetworks = append(updatedNetworks, nw)
		}
		return true
	})

	if len(updatedNodes) == 0 && len(updatedNetworks) == 0 {
		return
	}
	_ = s.db.Update(func(tx *bbolt.Tx) error {
		if len(updatedNodes) > 0 {
			if b := tx.Bucket(bucketNodes); b != nil {
				for _, n := range updatedNodes {
					if data, err := json.Marshal(n); err == nil {
						_ = b.Put([]byte(n.ID), data)
					}
				}
			}
		}
		if len(updatedNetworks) > 0 {
			if b := tx.Bucket(bucketNetworks); b != nil {
				for _, nw := range updatedNetworks {
					if data, err := json.Marshal(nw); err == nil {
						_ = b.Put([]byte(nw.ID), data)
					}
				}
			}
		}
		return nil
	})
}

// cleanupOrphans purges pollings and lines whose referencing nodes or networks no longer exist (matches twsnmpfk spec).
func (s *Store) cleanupOrphans() {
	nodeMap := make(map[string]bool)
	s.nodes.Range(func(k, _ any) bool {
		nodeMap[k.(string)] = true
		return true
	})

	netMap := make(map[string]bool)
	s.networks.Range(func(k, _ any) bool {
		netMap[k.(string)] = true
		return true
	})

	var delPollings []string
	s.pollings.Range(func(k, v any) bool {
		p := v.(*datastore.PollingEnt)
		if p.NodeID != "" && !nodeMap[p.NodeID] {
			delPollings = append(delPollings, p.ID)
		}
		return true
	})

	var delLines []string
	s.lines.Range(func(k, v any) bool {
		l := v.(*datastore.LineEnt)
		ok1 := false
		if strings.HasPrefix(l.NodeID1, "NET:") {
			ok1 = netMap[strings.TrimPrefix(l.NodeID1, "NET:")]
		} else {
			ok1 = nodeMap[l.NodeID1]
		}

		ok2 := false
		if strings.HasPrefix(l.NodeID2, "NET:") {
			ok2 = netMap[strings.TrimPrefix(l.NodeID2, "NET:")]
		} else {
			ok2 = nodeMap[l.NodeID2]
		}

		if !ok1 || !ok2 {
			delLines = append(delLines, l.ID)
		}
		return true
	})

	if len(delPollings) > 0 || len(delLines) > 0 {
		_ = s.db.Update(func(tx *bbolt.Tx) error {
			if pb := tx.Bucket(bucketPollings); pb != nil {
				for _, pid := range delPollings {
					_ = pb.Delete([]byte(pid))
				}
			}
			if lb := tx.Bucket(bucketLines); lb != nil {
				for _, lid := range delLines {
					_ = lb.Delete([]byte(lid))
				}
			}
			return nil
		})
		for _, pid := range delPollings {
			s.pollings.Delete(pid)
		}
		for _, lid := range delLines {
			s.lines.Delete(lid)
		}
		slog.Info("Cleaned up orphaned entries", "pollings", len(delPollings), "lines", len(delLines))
	}
}

func (s *Store) initDefaultMapConf() {
	s.mapConf = datastore.MapConfEnt{
		MapName:         "TWSNMP NEO",
		PollInt:         60,
		Timeout:         1,
		Retry:           1,
		LogDays:         14,
		EventLogDays:    30,
		ParquetLogDays:  14,
		SnmpMode:        "v2c",
		Community:       "public",
		EnableSyslogd:   true,
		EnableTrapd:     true,
		EnableArpWatch:  true,
		EnableOTel:      false,
		OTelRetention:   24,
		EnableMCP:       false,
		MCPMode:         "auth",
		ReportDays:      30,
		ReportLimit:     10000,
		ScoreThreshold:  35.0,
		FumbleThreshold: 10,
		IconSize:        2,
		LogFormat:       "parquet",
	}
}

func (s *Store) initDefaultNotifyConf() {
	s.notifyConf = datastore.NotifyConfEnt{
		InsecureSkipVerify: true,
		Interval:           60,
		Subject:            i18n.Trans("Notify from TWSNMP"),
		Level:              "none",
		Provider:           "smtp",
	}
}

func (s *Store) initDefaultLocConf() {
	s.locConf = datastore.LocConfEnt{
		Style:    "",
		Center:   "139.75,35.68",
		Zoom:     10,
		IconSize: 24,
	}
}

func (s *Store) runBackgroundFlusher() {
	defer close(s.flushDoneCh)
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.flushStopCh:
			return
		case <-ticker.C:
			s.FlushAll()
		}
	}
}

// FlushAll persists all dirty in-memory states (nodes, pollings, arp, log reports, event logs)
// to bbolt in a single transaction to minimize disk fsync overhead.
func (s *Store) FlushAll() {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed || s.db == nil {
		return
	}

	var nodePairs []kvPair
	s.dirtyNodes.Range(func(k, _ any) bool {
		id := k.(string)
		s.dirtyNodes.Delete(id)
		if v, ok := s.nodes.Load(id); ok {
			if data, err := json.Marshal(v.(*datastore.NodeEnt)); err == nil {
				nodePairs = append(nodePairs, kvPair{id: id, key: []byte(id), val: data})
			}
		}
		return true
	})

	var pollingPairs []kvPair
	s.dirtyPollings.Range(func(k, _ any) bool {
		id := k.(string)
		s.dirtyPollings.Delete(id)
		if v, ok := s.pollings.Load(id); ok {
			if data, err := json.Marshal(v.(*datastore.PollingEnt)); err == nil {
				pollingPairs = append(pollingPairs, kvPair{id: id, key: []byte(id), val: data})
			}
		}
		return true
	})

	var arpPairs []kvPair
	s.dirtyArp.Range(func(k, _ any) bool {
		ip := k.(string)
		s.dirtyArp.Delete(ip)
		if v, ok := s.arpTable.Load(ip); ok {
			if data, err := json.Marshal(v.(*datastore.ArpEnt)); err == nil {
				arpPairs = append(arpPairs, kvPair{id: ip, key: []byte(ip), val: data})
			}
		}
		return true
	})

	reportBatches := make(map[string][]kvPair)
	s.dirtyLogReports.Range(func(k, v any) bool {
		kind := k.(string)
		dm := v.(*sync.Map)
		var pairs []kvPair
		dm.Range(func(ik, _ any) bool {
			id := ik.(string)
			dm.Delete(id)
			if mVal, ok := s.logReports.Load(kind); ok {
				if val, ok := mVal.(*sync.Map).Load(id); ok {
					pairs = append(pairs, kvPair{id: id, key: []byte(id), val: val.([]byte)})
				}
			}
			return true
		})
		if len(pairs) > 0 {
			reportBatches[kind] = pairs
		}
		return true
	})

	var otelMetricPairs []kvPair
	s.dirtyOTelMetrics.Range(func(k, _ any) bool {
		key := k.(string)
		s.dirtyOTelMetrics.Delete(key)
		if v, ok := s.otelMetrics.Load(key); ok {
			if data, err := json.Marshal(v.(*datastore.OTelMetricEnt)); err == nil {
				otelMetricPairs = append(otelMetricPairs, kvPair{id: key, key: []byte(key), val: data})
			}
		}
		return true
	})

	var mqttStatPairs []kvPair
	s.dirtyMqttStats.Range(func(k, _ any) bool {
		id := k.(string)
		s.dirtyMqttStats.Delete(id)
		if v, ok := s.mqttStats.Load(id); ok {
			if data, err := json.Marshal(v.(*datastore.MqttStatEnt)); err == nil {
				mqttStatPairs = append(mqttStatPairs, kvPair{id: id, key: []byte(id), val: data})
			}
		}
		return true
	})

	var sensorPairs []kvPair
	s.dirtySensors.Range(func(k, _ any) bool {
		id := k.(string)
		s.dirtySensors.Delete(id)
		s.sensorsMu.Lock()
		if v, ok := s.sensors.Load(id); ok {
			if data, err := json.Marshal(v.(*datastore.SensorEnt)); err == nil {
				sensorPairs = append(sensorPairs, kvPair{id: id, key: []byte(id), val: data})
			}
		}
		s.sensorsMu.Unlock()
		return true
	})

	s.pendingEventsMu.Lock()
	events := s.pendingEvents
	s.pendingEvents = nil
	s.pendingEventsMu.Unlock()

	if len(nodePairs) == 0 && len(pollingPairs) == 0 && len(arpPairs) == 0 && len(reportBatches) == 0 && len(otelMetricPairs) == 0 && len(mqttStatPairs) == 0 && len(sensorPairs) == 0 && len(events) == 0 {
		return
	}

	flushStart := time.Now()
	_ = s.db.Update(func(tx *bbolt.Tx) error {
		if len(nodePairs) > 0 {
			if b := tx.Bucket(bucketNodes); b != nil {
				for _, kv := range nodePairs {
					if _, exists := s.nodes.Load(kv.id); exists {
						_ = b.Put(kv.key, kv.val)
					}
				}
			}
		}
		if len(pollingPairs) > 0 {
			if b := tx.Bucket(bucketPollings); b != nil {
				for _, kv := range pollingPairs {
					if _, exists := s.pollings.Load(kv.id); exists {
						_ = b.Put(kv.key, kv.val)
					}
				}
			}
		}
		if len(arpPairs) > 0 {
			if b := tx.Bucket(bucketArp); b != nil {
				for _, kv := range arpPairs {
					if _, exists := s.arpTable.Load(kv.id); exists {
						_ = b.Put(kv.key, kv.val)
					}
				}
			}
		}
		if len(reportBatches) > 0 {
			if root, err := tx.CreateBucketIfNotExists(bucketLogReport); err == nil {
				for kind, pairs := range reportBatches {
					mVal, kindExists := s.logReports.Load(kind)
					if !kindExists {
						continue
					}
					m := mVal.(*sync.Map)
					if b, err := root.CreateBucketIfNotExists([]byte(kind)); err == nil {
						for _, kv := range pairs {
							if _, exists := m.Load(kv.id); exists {
								_ = b.Put(kv.key, kv.val)
							}
						}
					}
				}
			}
		}
		if len(otelMetricPairs) > 0 {
			if b := tx.Bucket(bucketOTelMetric); b != nil {
				for _, kv := range otelMetricPairs {
					if _, exists := s.otelMetrics.Load(kv.id); exists {
						_ = b.Put(kv.key, kv.val)
					}
				}
			}
		}
		if len(mqttStatPairs) > 0 {
			if b := tx.Bucket(bucketMqttStat); b != nil {
				for _, kv := range mqttStatPairs {
					if _, exists := s.mqttStats.Load(kv.id); exists {
						_ = b.Put(kv.key, kv.val)
					}
				}
			}
		}
		if len(sensorPairs) > 0 {
			if b := tx.Bucket(bucketSensor); b != nil {
				for _, kv := range sensorPairs {
					if _, exists := s.sensors.Load(kv.id); exists {
						_ = b.Put(kv.key, kv.val)
					}
				}
			}
		}
		if len(events) > 0 {
			if b := tx.Bucket(bucketEventLog); b != nil {
				for _, kv := range events {
					_ = b.Put(kv.key, kv.val)
				}
			}
		}
		return nil
	})
	if dur := time.Since(flushStart); dur >= 500*time.Millisecond {
		slog.Warn("Slow bbolt FlushAll transaction",
			"duration", dur,
			"nodes", len(nodePairs),
			"pollings", len(pollingPairs),
			"arp", len(arpPairs),
			"otelMetrics", len(otelMetricPairs),
			"mqttStats", len(mqttStatPairs),
			"sensors", len(sensorPairs),
			"events", len(events),
		)
	}
}

func (s *Store) flushPendingEventLogs() {
	s.pendingEventsMu.Lock()
	if len(s.pendingEvents) == 0 {
		s.pendingEventsMu.Unlock()
		return
	}
	events := s.pendingEvents
	s.pendingEvents = nil
	s.pendingEventsMu.Unlock()

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed || s.db == nil {
		return
	}
	_ = s.db.Update(func(tx *bbolt.Tx) error {
		if b := tx.Bucket(bucketEventLog); b != nil {
			for _, kv := range events {
				_ = b.Put(kv.key, kv.val)
			}
		}
		return nil
	})
}

func (s *Store) Close() error {
	s.mu.RLock()
	closed := s.closed
	s.mu.RUnlock()
	if closed {
		return nil
	}

	s.flushStopOnce.Do(func() {
		if s.flushStopCh != nil {
			close(s.flushStopCh)
		}
	})
	if s.flushDoneCh != nil {
		<-s.flushDoneCh
	}

	s.FlushAll()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.db.Close()
}

// GetDataDir returns the directory containing the database and related assets.
func (s *Store) GetDataDir() string {
	if s.path == "" {
		return "."
	}
	fi, err := os.Stat(s.path)
	if err == nil && fi.IsDir() {
		return s.path
	}
	return filepath.Dir(s.path)
}

// Generate unique ID
func makeID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// --- Node Operations ---

func (s *Store) GetNode(_ context.Context, id string) (*datastore.NodeEnt, error) {
	if val, ok := s.nodes.Load(id); ok {
		cp := *val.(*datastore.NodeEnt)
		return &cp, nil
	}
	return nil, datastore.ErrNotFound
}

func (s *Store) ListNodes(_ context.Context) ([]*datastore.NodeEnt, error) {
	res := make([]*datastore.NodeEnt, 0)
	s.nodes.Range(func(_, val any) bool {
		cp := *val.(*datastore.NodeEnt)
		res = append(res, &cp)
		return true
	})
	sort.Slice(res, func(i, j int) bool {
		return res[i].Name < res[j].Name
	})
	return res, nil
}

func (s *Store) SaveNode(_ context.Context, node *datastore.NodeEnt) error {
	if node == nil {
		return datastore.ErrInvalidParams
	}
	if node.ID == "" {
		node.ID = makeID()
	}
	cp := *node
	data, err := json.Marshal(&cp)
	if err != nil {
		return fmt.Errorf("marshal node: %w", err)
	}

	start := time.Now()
	err = s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketNodes).Put([]byte(cp.ID), data)
	})
	logSlowWrite("SaveNode", start)
	if err != nil {
		return err
	}
	s.nodes.Store(cp.ID, &cp)
	s.dirtyNodes.Delete(cp.ID)
	return nil
}

func logSlowWrite(op string, start time.Time) {
	if dur := time.Since(start); dur >= 500*time.Millisecond {
		slog.Warn("Slow bbolt write transaction", "op", op, "duration", dur)
	}
}

func (s *Store) SaveNodes(_ context.Context, nodes []*datastore.NodeEnt) error {
	if len(nodes) == 0 {
		return nil
	}
	return s.db.Batch(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketNodes)
		for _, node := range nodes {
			if node == nil {
				continue
			}
			if node.ID == "" {
				node.ID = makeID()
			}
			cp := *node
			data, err := json.Marshal(&cp)
			if err != nil {
				return fmt.Errorf("marshal node %s: %w", cp.ID, err)
			}
			if err := b.Put([]byte(cp.ID), data); err != nil {
				return err
			}
			s.nodes.Store(cp.ID, &cp)
			s.dirtyNodes.Delete(cp.ID)
		}
		return nil
	})
}

// UpdateNodeState updates the node in the in-memory sync.Map cache and marks it dirty
// for periodic batch persistence (matching twsnmpfc's updateNodeState design).
func (s *Store) UpdateNodeState(_ context.Context, node *datastore.NodeEnt) error {
	if node == nil || node.ID == "" {
		return datastore.ErrInvalidParams
	}
	cp := *node
	s.nodes.Store(cp.ID, &cp)
	s.dirtyNodes.Store(cp.ID, struct{}{})
	return nil
}

func (s *Store) DeleteNode(_ context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}

	// 1. Identify pollings associated with this node
	var delPollings []string
	s.pollings.Range(func(k, v any) bool {
		p := v.(*datastore.PollingEnt)
		if p.NodeID == id {
			delPollings = append(delPollings, p.ID)
		}
		return true
	})

	// 2. Identify lines connected to this node or using its pollings
	var delLines []string
	s.lines.Range(func(k, v any) bool {
		l := v.(*datastore.LineEnt)
		if l.NodeID1 == id || l.NodeID2 == id {
			delLines = append(delLines, l.ID)
			return true
		}
		for _, pid := range delPollings {
			if l.PollingID1 == pid || l.PollingID2 == pid || l.PollingID == pid {
				delLines = append(delLines, l.ID)
				return true
			}
		}
		return true
	})

	// Remove from memory & dirty sets first so background flusher cannot re-insert
	s.nodes.Delete(id)
	s.dirtyNodes.Delete(id)
	for _, pid := range delPollings {
		s.pollings.Delete(pid)
		s.dirtyPollings.Delete(pid)
	}
	for _, lid := range delLines {
		s.lines.Delete(lid)
	}

	// 3. Delete from DB atomically
	err := s.db.Update(func(tx *bbolt.Tx) error {
		if nb := tx.Bucket(bucketNodes); nb != nil {
			if err := nb.Delete([]byte(id)); err != nil {
				return err
			}
		}
		if pb := tx.Bucket(bucketPollings); pb != nil {
			for _, pid := range delPollings {
				_ = pb.Delete([]byte(pid))
			}
		}
		if lb := tx.Bucket(bucketLines); lb != nil {
			for _, lid := range delLines {
				_ = lb.Delete([]byte(lid))
			}
		}
		// Clear PollingID binding on draw items for deleted pollings
		if ib := tx.Bucket(bucketItems); ib != nil {
			s.items.Range(func(k, v any) bool {
				item := v.(*datastore.DrawItemEnt)
				for _, pid := range delPollings {
					if item.PollingID == pid {
						item.PollingID = ""
						if data, err := json.Marshal(item); err == nil {
							_ = ib.Put([]byte(item.ID), data)
						}
						break
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		return err
	}

	// 4. Cleanup any potential remaining orphans
	s.cleanupOrphans()
	return nil
}

// --- Line Operations ---

func (s *Store) populateLineState(l *datastore.LineEnt) *datastore.LineEnt {
	if l == nil {
		return nil
	}
	cp := *l
	if strings.HasPrefix(cp.NodeID1, "NET:") {
		netID := strings.TrimPrefix(cp.NodeID1, "NET:")
		if v, ok := s.networks.Load(netID); ok {
			nw := v.(*datastore.NetworkEnt)
			if nw.Error != "" {
				cp.State1 = "high"
			} else if cp.PollingID1 != "" {
				cp.State1 = "unknown"
				for _, pt := range nw.Ports {
					if pt.ID == cp.PollingID1 {
						cp.State1 = pt.State
						break
					}
				}
			}
		}
	} else if cp.PollingID1 != "" {
		if v, ok := s.pollings.Load(cp.PollingID1); ok {
			p := v.(*datastore.PollingEnt)
			cp.State1 = p.State
		}
	}

	if strings.HasPrefix(cp.NodeID2, "NET:") {
		netID := strings.TrimPrefix(cp.NodeID2, "NET:")
		if v, ok := s.networks.Load(netID); ok {
			nw := v.(*datastore.NetworkEnt)
			if nw.Error != "" {
				cp.State2 = "high"
			} else if cp.PollingID2 != "" {
				cp.State2 = "unknown"
				for _, pt := range nw.Ports {
					if pt.ID == cp.PollingID2 {
						cp.State2 = pt.State
						break
					}
				}
			}
		}
	} else if cp.PollingID2 != "" {
		if v, ok := s.pollings.Load(cp.PollingID2); ok {
			p := v.(*datastore.PollingEnt)
			cp.State2 = p.State
		}
	}

	if cp.PollingID != "" {
		if v, ok := s.pollings.Load(cp.PollingID); ok {
			p := v.(*datastore.PollingEnt)
			cp.State = p.State
			info, width, bps := formatLinePollingInfo(p)
			if info != "" {
				cp.PollingInfo = info
			}
			if width > 0 {
				cp.Width = width
			}
			if bps > 0 {
				cp.Bps = bps
				cp.FlowDir = calcLineFlowDir(&cp, p)
			}
		}
	}
	return &cp
}

func toFloat64Value(val any) (float64, bool) {
	switch tv := val.(type) {
	case float64:
		return tv, true
	case float32:
		return float64(tv), true
	case int64:
		return float64(tv), true
	case int:
		return float64(tv), true
	case uint64:
		return float64(tv), true
	default:
		return 0, false
	}
}

func extractLineTrafficRates(p *datastore.PollingEnt) (inBps float64, outBps float64, hasIn bool, hasOut bool) {
	if p == nil || p.Result == nil {
		return 0, 0, false, false
	}
	if val, exists := p.Result["bps"]; exists {
		if b, isNum := toFloat64Value(val); isNum && b >= 0 {
			inBps = b
			hasIn = true
		}
	}
	if val, exists := p.Result["obps"]; exists {
		if ob, isNum := toFloat64Value(val); isNum && ob >= 0 {
			outBps = ob
			hasOut = true
		}
	}
	if hasIn || hasOut {
		return inBps, outBps, hasIn, hasOut
	}

	// Fallback for SNMP "ps" mode polling (e.g., ifHCInOctets*_PS / ifHCOutOctets*_PS in bytes/sec)
	var inPS, outPS float64
	for k, v := range p.Result {
		if !strings.HasSuffix(k, "_PS") {
			continue
		}
		val, isNum := toFloat64Value(v)
		if !isNum || val < 0 {
			continue
		}
		if strings.HasPrefix(k, "ifHCInOctets") || strings.HasPrefix(k, "ifInOctets") {
			if !hasIn || strings.HasPrefix(k, "ifHCInOctets") {
				inPS = val
				hasIn = true
			}
		} else if strings.HasPrefix(k, "ifHCOutOctets") || strings.HasPrefix(k, "ifOutOctets") {
			if !hasOut || strings.HasPrefix(k, "ifHCOutOctets") {
				outPS = val
				hasOut = true
			}
		}
	}
	if hasIn || hasOut {
		return inPS * 8.0, outPS * 8.0, hasIn, hasOut
	}
	return 0, 0, false, false
}

func formatBps(bps float64) string {
	switch {
	case bps >= 1e9:
		return fmt.Sprintf("%.1f Gbps", bps/1e9)
	case bps >= 1e6:
		return fmt.Sprintf("%.1f Mbps", bps/1e6)
	case bps >= 1e3:
		return fmt.Sprintf("%.1f Kbps", bps/1e3)
	default:
		return fmt.Sprintf("%.0f bps", bps)
	}
}

func calcLineFlowDir(line *datastore.LineEnt, p *datastore.PollingEnt) int {
	if line == nil || p == nil || p.NodeID == "" {
		return 1
	}
	bps, obps, hasIn, hasOut := extractLineTrafficRates(p)
	if !hasIn && !hasOut {
		return 1
	}
	if p.NodeID == line.NodeID1 {
		// Inbound (bps) enters NodeID1 from NodeID2 (-1); outbound (obps) leaves NodeID1 to NodeID2 (+1).
		if obps > bps {
			return 1
		}
		return -1
	}
	if p.NodeID == line.NodeID2 {
		// Inbound (bps) enters NodeID2 from NodeID1 (+1); outbound (obps) leaves NodeID2 to NodeID1 (-1).
		if obps > bps {
			return -1
		}
		return 1
	}
	return 1
}

func formatLinePollingInfo(p *datastore.PollingEnt) (string, int, float64) {
	if p == nil {
		return "", 0, 0
	}
	if p.Result != nil {
		if inBps, outBps, hasIn, hasOut := extractLineTrafficRates(p); hasIn || hasOut {
			totalBps := inBps + outBps
			w := 0
			if totalBps > 0 {
				if totalBps >= 5e7 {
					w = 5
				} else {
					w = int(totalBps / 1e7)
					if w < 1 {
						w = 1
					}
				}
			}
			var info string
			if hasIn && hasOut {
				info = fmt.Sprintf("%s / %s", formatBps(inBps), formatBps(outBps))
			} else if hasIn {
				info = formatBps(inBps)
			} else {
				info = formatBps(outBps)
			}
			return info, w, totalBps
		}
		if val, ok := p.Result["rtt"]; ok {
			if rttNs, ok := toFloat64Value(val); ok && rttNs > 0 {
				var info string
				if rttNs >= 1e9 {
					info = fmt.Sprintf("%.2f s", rttNs/1e9)
				} else if rttNs >= 1e6 {
					info = fmt.Sprintf("%.1f ms", rttNs/1e6)
				} else if rttNs >= 1e3 {
					info = fmt.Sprintf("%.0f µs", rttNs/1e3)
				} else {
					info = fmt.Sprintf("%.0f ns", rttNs)
				}
				if lossVal, ok := p.Result["loss"]; ok {
					if loss, ok := toFloat64Value(lossVal); ok && (loss > 0 || p.Mode == "smoke") {
						info = fmt.Sprintf("%s (%.0f%% loss)", info, loss)
					}
				}
				return info, 0, 0
			}
		}
		if val, ok := p.Result["rate"]; ok {
			if rate, ok := toFloat64Value(val); ok {
				return fmt.Sprintf("%.1f%%", rate), 0, 0
			}
		}
		if val, ok := p.Result["val"]; ok {
			if v, ok := toFloat64Value(val); ok {
				if v == float64(int64(v)) {
					return fmt.Sprintf("%.0f", v), 0, 0
				}
				return fmt.Sprintf("%.2f", v), 0, 0
			}
		}
		if val, ok := p.Result["count"]; ok {
			if c, ok := toFloat64Value(val); ok {
				return fmt.Sprintf("%.0f", c), 0, 0
			}
		}
	}
	if p.State != "" {
		return strings.ToUpper(p.State), 0, 0
	}
	return "", 0, 0
}

func (s *Store) GetLine(_ context.Context, id string) (*datastore.LineEnt, error) {
	if val, ok := s.lines.Load(id); ok {
		return s.populateLineState(val.(*datastore.LineEnt)), nil
	}
	return nil, datastore.ErrNotFound
}

func (s *Store) ListLines(_ context.Context) ([]*datastore.LineEnt, error) {
	res := make([]*datastore.LineEnt, 0)
	s.lines.Range(func(_, val any) bool {
		res = append(res, s.populateLineState(val.(*datastore.LineEnt)))
		return true
	})
	return res, nil
}

func (s *Store) SaveLine(_ context.Context, line *datastore.LineEnt) error {
	if line == nil {
		return datastore.ErrInvalidParams
	}
	if line.ID == "" {
		line.ID = makeID()
	}
	line.PollingInfo = ""
	line.Bps = 0
	line.FlowDir = 0
	data, err := json.Marshal(line)
	if err != nil {
		return fmt.Errorf("marshal line: %w", err)
	}

	err = s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketLines).Put([]byte(line.ID), data)
	})
	if err != nil {
		return err
	}
	s.lines.Store(line.ID, line)
	return nil
}

func (s *Store) DeleteLine(_ context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}
	err := s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketLines).Delete([]byte(id))
	})
	if err != nil {
		return err
	}
	s.lines.Delete(id)
	return nil
}

// --- Network Operations ---

func (s *Store) GetNetwork(_ context.Context, id string) (*datastore.NetworkEnt, error) {
	if val, ok := s.networks.Load(id); ok {
		return val.(*datastore.NetworkEnt), nil
	}
	return nil, datastore.ErrNotFound
}

func (s *Store) ListNetworks(_ context.Context) ([]*datastore.NetworkEnt, error) {
	res := make([]*datastore.NetworkEnt, 0)
	s.networks.Range(func(_, val any) bool {
		res = append(res, val.(*datastore.NetworkEnt))
		return true
	})
	return res, nil
}

func checkNetwork(n *datastore.NetworkEnt) {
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
	if n.HPorts < 1 {
		n.HPorts = 24
	}
	if n.SystemID == "" {
		n.SystemID = n.IP
	}
}

func (s *Store) SaveNetwork(_ context.Context, nw *datastore.NetworkEnt) error {
	if nw == nil {
		return datastore.ErrInvalidParams
	}
	if nw.ID == "" {
		nw.ID = makeID()
	}
	checkNetwork(nw)
	data, err := json.Marshal(nw)
	if err != nil {
		return fmt.Errorf("marshal network: %w", err)
	}

	err = s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketNetworks).Put([]byte(nw.ID), data)
	})
	if err != nil {
		return err
	}
	s.networks.Store(nw.ID, nw)
	return nil
}

func (s *Store) DeleteNetwork(_ context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}

	netTarget := "NET:" + id
	var delLines []string
	s.lines.Range(func(k, v any) bool {
		l := v.(*datastore.LineEnt)
		if l.NodeID1 == netTarget || l.NodeID2 == netTarget || l.NodeID1 == id || l.NodeID2 == id {
			delLines = append(delLines, l.ID)
		}
		return true
	})

	err := s.db.Update(func(tx *bbolt.Tx) error {
		if nb := tx.Bucket(bucketNetworks); nb != nil {
			if err := nb.Delete([]byte(id)); err != nil {
				return err
			}
		}
		if lb := tx.Bucket(bucketLines); lb != nil {
			for _, lid := range delLines {
				_ = lb.Delete([]byte(lid))
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.networks.Delete(id)
	for _, lid := range delLines {
		s.lines.Delete(lid)
	}
	s.cleanupOrphans()
	return nil
}

// --- DrawItem Operations ---

func (s *Store) GetDrawItem(_ context.Context, id string) (*datastore.DrawItemEnt, error) {
	if val, ok := s.items.Load(id); ok {
		return val.(*datastore.DrawItemEnt), nil
	}
	return nil, datastore.ErrNotFound
}

func (s *Store) ListDrawItems(_ context.Context) ([]*datastore.DrawItemEnt, error) {
	res := make([]*datastore.DrawItemEnt, 0)
	s.items.Range(func(_, val any) bool {
		res = append(res, val.(*datastore.DrawItemEnt))
		return true
	})
	return res, nil
}

func (s *Store) SaveDrawItem(_ context.Context, item *datastore.DrawItemEnt) error {
	if item == nil {
		return datastore.ErrInvalidParams
	}
	if item.ID == "" {
		item.ID = makeID()
	}
	data, err := json.Marshal(item)
	if err != nil {
		return fmt.Errorf("marshal item: %w", err)
	}

	err = s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketItems).Put([]byte(item.ID), data)
	})
	if err != nil {
		return err
	}
	s.items.Store(item.ID, item)
	return nil
}

func (s *Store) DeleteDrawItem(_ context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}
	err := s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketItems).Delete([]byte(id))
	})
	if err != nil {
		return err
	}
	s.items.Delete(id)
	return nil
}

// ClearMapElements atomically removes all topology map elements (nodes, networks,
// draw items, lines, pollings, and AI anomaly results) while preserving system
// configurations, users, background images, and logs.
func (s *Store) ClearMapElements(_ context.Context) (*datastore.ClearMapResult, error) {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}

	res := &datastore.ClearMapResult{}
	s.nodes.Range(func(_, _ any) bool {
		res.Nodes++
		return true
	})
	s.networks.Range(func(_, _ any) bool {
		res.Networks++
		return true
	})
	s.items.Range(func(_, _ any) bool {
		res.DrawItems++
		return true
	})
	s.lines.Range(func(_, _ any) bool {
		res.Lines++
		return true
	})
	s.pollings.Range(func(_, _ any) bool {
		res.Pollings++
		return true
	})

	// Clear dirty tracking first so no pending deferred write can resurrect deleted records.
	clearSyncMap := func(m *sync.Map) {
		m.Range(func(k, _ any) bool {
			m.Delete(k)
			return true
		})
	}
	clearSyncMap(&s.dirtyNodes)
	clearSyncMap(&s.dirtyPollings)

	err := s.db.Update(func(tx *bbolt.Tx) error {
		buckets := [][]byte{
			bucketNodes,
			bucketNetworks,
			bucketItems,
			bucketLines,
			bucketPollings,
			[]byte("ai"),
		}
		for _, b := range buckets {
			if err := tx.DeleteBucket(b); err != nil && err != bbolt.ErrBucketNotFound {
				return fmt.Errorf("delete bucket %s: %w", string(b), err)
			}
			if _, err := tx.CreateBucketIfNotExists(b); err != nil {
				return fmt.Errorf("recreate bucket %s: %w", string(b), err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	clearSyncMap(&s.nodes)
	clearSyncMap(&s.networks)
	clearSyncMap(&s.items)
	clearSyncMap(&s.lines)
	clearSyncMap(&s.pollings)
	clearSyncMap(&s.aiResults)

	return res, nil
}

// --- Polling Operations ---

func clonePolling(p *datastore.PollingEnt) *datastore.PollingEnt {
	if p == nil {
		return nil
	}
	cp := *p
	if p.Result != nil {
		cp.Result = make(map[string]interface{}, len(p.Result))
		for k, v := range p.Result {
			cp.Result[k] = v
		}
	}
	return &cp
}

func (s *Store) GetPolling(_ context.Context, id string) (*datastore.PollingEnt, error) {
	if val, ok := s.pollings.Load(id); ok {
		return clonePolling(val.(*datastore.PollingEnt)), nil
	}
	return nil, datastore.ErrNotFound
}

func (s *Store) ListPollings(_ context.Context) ([]*datastore.PollingEnt, error) {
	res := make([]*datastore.PollingEnt, 0)
	s.pollings.Range(func(_, val any) bool {
		res = append(res, clonePolling(val.(*datastore.PollingEnt)))
		return true
	})
	return res, nil
}

func (s *Store) SavePolling(_ context.Context, p *datastore.PollingEnt) error {
	if p == nil {
		return datastore.ErrInvalidParams
	}
	if p.ID == "" {
		p.ID = makeID()
	}
	cp := clonePolling(p)
	data, err := json.Marshal(cp)
	if err != nil {
		return fmt.Errorf("marshal polling: %w", err)
	}

	err = s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketPollings).Put([]byte(cp.ID), data)
	})
	if err != nil {
		return err
	}
	s.pollings.Store(cp.ID, cp)
	s.dirtyPollings.Delete(cp.ID)
	return nil
}

// UpdatePollingState updates the polling runtime state in the in-memory sync.Map cache
// and marks it dirty for periodic batch persistence (matching twsnmpfc's UpdatePolling design).
func (s *Store) UpdatePollingState(_ context.Context, p *datastore.PollingEnt) error {
	if p == nil || p.ID == "" {
		return datastore.ErrInvalidParams
	}
	cp := clonePolling(p)
	s.pollings.Store(cp.ID, cp)
	s.dirtyPollings.Store(cp.ID, struct{}{})
	return nil
}

func (s *Store) DeletePolling(_ context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}

	var delLines []string
	s.lines.Range(func(k, v any) bool {
		l := v.(*datastore.LineEnt)
		if l.PollingID1 == id || l.PollingID2 == id || l.PollingID == id {
			delLines = append(delLines, l.ID)
		}
		return true
	})

	s.pollings.Delete(id)
	s.dirtyPollings.Delete(id)
	for _, lid := range delLines {
		s.lines.Delete(lid)
	}

	err := s.db.Update(func(tx *bbolt.Tx) error {
		if pb := tx.Bucket(bucketPollings); pb != nil {
			if err := pb.Delete([]byte(id)); err != nil {
				return err
			}
		}
		if lb := tx.Bucket(bucketLines); lb != nil {
			for _, lid := range delLines {
				_ = lb.Delete([]byte(lid))
			}
		}
		// Clear PollingID binding on draw items
		if ib := tx.Bucket(bucketItems); ib != nil {
			s.items.Range(func(k, v any) bool {
				item := v.(*datastore.DrawItemEnt)
				if item.PollingID == id {
					item.PollingID = ""
					if data, err := json.Marshal(item); err == nil {
						_ = ib.Put([]byte(item.ID), data)
					}
				}
				return true
			})
		}
		return nil
	})
	return err
}

// --- Config Operations ---

func (s *Store) GetMapConf(_ context.Context) (*datastore.MapConfEnt, error) {
	s.confMu.RLock()
	defer s.confMu.RUnlock()
	c := s.mapConf
	return &c, nil
}

func (s *Store) SaveMapConf(_ context.Context, conf *datastore.MapConfEnt) error {
	if conf == nil {
		return datastore.ErrInvalidParams
	}
	if conf.EventLogDays <= 0 {
		if conf.LogDays > 0 {
			conf.EventLogDays = conf.LogDays
		} else {
			conf.EventLogDays = 30
		}
	}
	if conf.ParquetLogDays <= 0 {
		if conf.LogDays > 0 {
			conf.ParquetLogDays = conf.LogDays
		} else {
			conf.ParquetLogDays = 14
		}
	}
	if conf.LogDays <= 0 {
		conf.LogDays = conf.ParquetLogDays
	}
	data, err := json.Marshal(conf)
	if err != nil {
		return err
	}

	start := time.Now()
	err = s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketConfig).Put(keyMapConf, data)
	})
	logSlowWrite("SaveMapConf", start)
	if err != nil {
		return err
	}
	s.confMu.Lock()
	s.mapConf = *conf
	s.confMu.Unlock()
	return nil
}

func (s *Store) GetNotifyConf(_ context.Context) (*datastore.NotifyConfEnt, error) {
	s.confMu.RLock()
	defer s.confMu.RUnlock()
	c := s.notifyConf
	return &c, nil
}

func (s *Store) SaveNotifyConf(_ context.Context, conf *datastore.NotifyConfEnt) error {
	if conf == nil {
		return datastore.ErrInvalidParams
	}
	data, err := json.Marshal(conf)
	if err != nil {
		return err
	}

	start := time.Now()
	err = s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketConfig).Put(keyNotifyConf, data)
	})
	logSlowWrite("SaveNotifyConf", start)
	if err != nil {
		return err
	}
	s.confMu.Lock()
	s.notifyConf = *conf
	s.confMu.Unlock()
	return nil
}

func (s *Store) GetLocConf(_ context.Context) (*datastore.LocConfEnt, error) {
	s.confMu.RLock()
	defer s.confMu.RUnlock()
	c := s.locConf
	return &c, nil
}

func (s *Store) SaveLocConf(_ context.Context, conf *datastore.LocConfEnt) error {
	if conf == nil {
		return datastore.ErrInvalidParams
	}
	data, err := json.Marshal(conf)
	if err != nil {
		return err
	}

	start := time.Now()
	err = s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketConfig).Put(keyLocConf, data)
	})
	logSlowWrite("SaveLocConf", start)
	if err != nil {
		return err
	}
	s.confMu.Lock()
	s.locConf = *conf
	s.confMu.Unlock()
	return nil
}

func (s *Store) GetBackImage(_ context.Context) (*datastore.BackImageEnt, error) {
	s.confMu.RLock()
	defer s.confMu.RUnlock()
	b := s.backImage
	return &b, nil
}

func (s *Store) SaveBackImage(_ context.Context, bi *datastore.BackImageEnt) error {
	if bi == nil {
		return datastore.ErrInvalidParams
	}
	data, err := json.Marshal(bi)
	if err != nil {
		return err
	}
	start := time.Now()
	err = s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketConfig).Put(keyBackImage, data)
	})
	logSlowWrite("SaveBackImage", start)
	if err != nil {
		return err
	}
	s.confMu.Lock()
	s.backImage = *bi
	s.confMu.Unlock()
	return nil
}

func (s *Store) GetDiscoverConf(_ context.Context) (*datastore.DiscoverConfEnt, error) {
	s.confMu.RLock()
	defer s.confMu.RUnlock()
	c := s.discoverConf
	return &c, nil
}

func (s *Store) SaveDiscoverConf(_ context.Context, conf *datastore.DiscoverConfEnt) error {
	if conf == nil {
		return datastore.ErrInvalidParams
	}
	data, err := json.Marshal(conf)
	if err != nil {
		return err
	}
	err = s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketConfig).Put(keyDiscoverConf, data)
	})
	if err != nil {
		return err
	}
	s.confMu.Lock()
	s.discoverConf = *conf
	s.confMu.Unlock()
	return nil
}

// --- Custom Icon Operations ---

func (s *Store) GetCustomIcons(_ context.Context) ([]*datastore.IconEnt, error) {
	s.iconsMu.RLock()
	defer s.iconsMu.RUnlock()
	if s.customIcons == nil {
		return []*datastore.IconEnt{}, nil
	}
	res := make([]*datastore.IconEnt, len(s.customIcons))
	for i, ic := range s.customIcons {
		cp := *ic
		res[i] = &cp
	}
	return res, nil
}

func (s *Store) SaveCustomIcon(_ context.Context, icon *datastore.IconEnt) error {
	if icon == nil || icon.Name == "" {
		return datastore.ErrInvalidParams
	}
	if icon.Type != "image" && icon.Image == "" && icon.Code == 0 {
		return datastore.ErrInvalidParams
	}
	s.iconsMu.Lock()
	defer s.iconsMu.Unlock()
	found := false
	for i, ic := range s.customIcons {
		if strings.EqualFold(ic.Name, icon.Name) || (icon.ID != "" && ic.ID == icon.ID) {
			s.customIcons[i] = icon
			found = true
			break
		}
	}
	if !found {
		if icon.ID == "" {
			icon.ID = datastore.GenerateID()
		}
		s.customIcons = append(s.customIcons, icon)
	}
	data, err := json.Marshal(s.customIcons)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketConfig).Put(keyCustomIcons, data)
	})
}

func (s *Store) SaveCustomIcons(_ context.Context, icons []*datastore.IconEnt) error {
	s.iconsMu.Lock()
	defer s.iconsMu.Unlock()
	if icons == nil {
		icons = []*datastore.IconEnt{}
	}
	for _, ic := range icons {
		if ic.ID == "" {
			ic.ID = datastore.GenerateID()
		}
	}
	s.customIcons = icons
	data, err := json.Marshal(s.customIcons)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketConfig).Put(keyCustomIcons, data)
	})
}

func (s *Store) DeleteCustomIcon(_ context.Context, nameOrID string) error {
	s.iconsMu.Lock()
	defer s.iconsMu.Unlock()
	newIcons := make([]*datastore.IconEnt, 0, len(s.customIcons))
	for _, ic := range s.customIcons {
		if !strings.EqualFold(ic.Name, nameOrID) && ic.ID != nameOrID {
			newIcons = append(newIcons, ic)
		}
	}
	s.customIcons = newIcons
	data, err := json.Marshal(s.customIcons)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketConfig).Put(keyCustomIcons, data)
	})
}


// --- Event Log Operations ---

var eventSeq uint32

func (s *Store) AddEventLog(_ context.Context, event *datastore.EventLogEnt) error {
	if event == nil {
		return datastore.ErrInvalidParams
	}
	if event.Time == 0 {
		event.Time = time.Now().UnixNano()
	}
	cp := *event
	data, err := json.Marshal(&cp)
	if err != nil {
		return fmt.Errorf("marshal event log: %w", err)
	}

	seq := atomic.AddUint32(&eventSeq, 1)
	key := make([]byte, 12)
	binary.BigEndian.PutUint64(key[0:8], uint64(cp.Time))
	binary.BigEndian.PutUint32(key[8:12], seq)

	s.recentEventsMu.Lock()
	n := len(s.recentEvents)
	if n == 0 || cp.Time >= s.recentEvents[n-1].Time {
		s.recentEvents = append(s.recentEvents, &cp)
	} else {
		idx := sort.Search(n, func(i int) bool {
			return s.recentEvents[i].Time > cp.Time
		})
		s.recentEvents = append(s.recentEvents, nil)
		copy(s.recentEvents[idx+1:], s.recentEvents[idx:n])
		s.recentEvents[idx] = &cp
	}
	if len(s.recentEvents) > maxRecentEventLogs*2 {
		trimmed := make([]*datastore.EventLogEnt, maxRecentEventLogs)
		copy(trimmed, s.recentEvents[len(s.recentEvents)-maxRecentEventLogs:])
		s.recentEvents = trimmed
	}
	s.recentEventsMu.Unlock()

	s.eventLogCount.Add(1)

	s.pendingEventsMu.Lock()
	s.pendingEvents = append(s.pendingEvents, kvPair{key: key, val: data})
	shouldFlush := len(s.pendingEvents) >= 1000
	s.pendingEventsMu.Unlock()

	if shouldFlush {
		s.flushPendingEventLogs()
	}
	return nil
}

func (s *Store) ListEventLogs(ctx context.Context, limit int) ([]*datastore.EventLogEnt, error) {
	if limit <= 0 {
		limit = 100
	}
	return s.QueryEventLogs(ctx, datastore.EventLogFilter{Limit: limit})
}

func hasRegexMeta(s string) bool {
	return regexp.QuoteMeta(s) != s
}

func containsFold(s, substr string) bool {
	if substr == "" {
		return true
	}
	if len(substr) > len(s) {
		return false
	}
	// Fast ASCII case-insensitive search without allocations
	n := len(substr)
	first := substr[0]
	if first >= 'A' && first <= 'Z' {
		first += 'a' - 'A'
	}
	limit := len(s) - n
	for i := 0; i <= limit; i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c == first && strings.EqualFold(s[i:i+n], substr) {
			return true
		}
	}
	return false
}

func (s *Store) QueryEventLogs(ctx context.Context, filter datastore.EventLogFilter) ([]*datastore.EventLogEnt, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 10000
	}
	if limit > 20000 {
		limit = 20000
	}
	logs := make([]*datastore.EventLogEnt, 0, 256)

	var regexType *regexp.Regexp
	if filter.Type != "" && filter.Type != "all" && hasRegexMeta(filter.Type) {
		regexType, _ = regexp.Compile("(?i)" + filter.Type)
	}
	var regexNode *regexp.Regexp
	if filter.NodeName != "" && hasRegexMeta(filter.NodeName) {
		regexNode, _ = regexp.Compile("(?i)" + filter.NodeName)
	}
	var regexKeyword *regexp.Regexp
	if filter.Filter != "" && hasRegexMeta(filter.Filter) {
		regexKeyword, _ = regexp.Compile("(?i)" + filter.Filter)
	}

	getLevelNum := func(l string) int {
		switch strings.ToLower(l) {
		case "high":
			return 3
		case "low":
			return 2
		case "warn":
			return 1
		default:
			return 0
		}
	}
	targetLevel := strings.ToLower(filter.Level)
	matchLevel := func(evLevel string) bool {
		if targetLevel == "" || targetLevel == "all" || targetLevel == "0" {
			return true
		}
		evLower := strings.ToLower(evLevel)
		switch targetLevel {
		case "high", "high+", "3":
			return getLevelNum(evLower) >= 3
		case "low", "low+", "2":
			return getLevelNum(evLower) >= 2
		case "warn", "warn+", "1":
			return getLevelNum(evLower) >= 1
		case "normal":
			return evLower == "normal" || evLower == "repair"
		default:
			return evLower == targetLevel
		}
	}

	matchEvent := func(ev *datastore.EventLogEnt) bool {
		if filter.NodeID != "" && ev.NodeID != filter.NodeID {
			return false
		}
		if !matchLevel(ev.Level) {
			return false
		}
		if filter.NodeName != "" {
			if regexNode != nil {
				if !regexNode.MatchString(ev.NodeName) {
					return false
				}
			} else if !containsFold(ev.NodeName, filter.NodeName) {
				return false
			}
		}
		if filter.Type != "" && filter.Type != "all" {
			if regexType != nil {
				if !regexType.MatchString(ev.Type) {
					return false
				}
			} else if !containsFold(ev.Type, filter.Type) {
				return false
			}
		}
		if filter.Filter != "" {
			if regexKeyword != nil {
				if !regexKeyword.MatchString(ev.Event) &&
					!regexKeyword.MatchString(ev.NodeName) &&
					!regexKeyword.MatchString(ev.Type) &&
					!regexKeyword.MatchString(ev.Level) {
					return false
				}
			} else {
				if !containsFold(ev.Event, filter.Filter) &&
					!containsFold(ev.NodeName, filter.Filter) &&
					!containsFold(ev.Type, filter.Filter) &&
					!containsFold(ev.Level, filter.Filter) {
					return false
				}
			}
		}
		return true
	}

	// Fast path: check in-memory recentEvents cache first
	s.recentEventsMu.RLock()
	recentLen := len(s.recentEvents)
	var snapshot []*datastore.EventLogEnt
	if recentLen > 0 {
		snapshot = make([]*datastore.EventLogEnt, recentLen)
		copy(snapshot, s.recentEvents)
	}
	s.recentEventsMu.RUnlock()

	totalCount := s.eventLogCount.Load()
	allInMemory := totalCount <= int64(recentLen)
	hitStartCutoff := false

	for i := len(snapshot) - 1; i >= 0 && len(logs) < limit; i-- {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		ev := snapshot[i]
		if filter.EndTime > 0 && ev.Time > filter.EndTime {
			continue
		}
		if filter.StartTime > 0 && ev.Time < filter.StartTime {
			hitStartCutoff = true
			break
		}
		if !matchEvent(ev) {
			continue
		}
		cp := *ev
		logs = append(logs, &cp)
	}

	if allInMemory || len(logs) >= limit || hitStartCutoff {
		return logs, nil
	}

	// Fallback: scan bbolt only for historical events strictly older than snapshot[0]
	var maxDiskTime int64 = filter.EndTime
	if len(snapshot) > 0 {
		oldestMem := snapshot[0].Time - 1
		if maxDiskTime <= 0 || oldestMem < maxDiskTime {
			maxDiskTime = oldestMem
		}
	}

	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketEventLog)
		if b == nil {
			return nil
		}
		c := b.Cursor()

		var k, v []byte
		if maxDiskTime > 0 {
			endKey := make([]byte, 12)
			binary.BigEndian.PutUint64(endKey[0:8], uint64(maxDiskTime))
			binary.BigEndian.PutUint32(endKey[8:12], 0xFFFFFFFF)
			k, v = c.Seek(endKey)
			if k == nil {
				k, v = c.Last()
			} else if len(k) >= 8 && int64(binary.BigEndian.Uint64(k[0:8])) > maxDiskTime {
				k, v = c.Prev()
			}
		} else {
			k, v = c.Last()
		}

		for ; k != nil && len(logs) < limit; k, v = c.Prev() {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if len(k) >= 8 {
				kt := int64(binary.BigEndian.Uint64(k[0:8]))
				if maxDiskTime > 0 && kt > maxDiskTime {
					continue
				}
				if filter.StartTime > 0 && kt < filter.StartTime {
					break // Keys are monotonically increasing by timestamp, stop early
				}
			}

			var ev datastore.EventLogEnt
			if err := json.Unmarshal(v, &ev); err != nil {
				continue
			}

			if maxDiskTime > 0 && ev.Time > maxDiskTime {
				continue
			}
			if filter.StartTime > 0 && ev.Time < filter.StartTime {
				break
			}
			if !matchEvent(&ev) {
				continue
			}

			logs = append(logs, &ev)
		}
		return nil
	})
	return logs, err
}

func (s *Store) DeleteEventLogs(_ context.Context) error {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()

	s.pendingEventsMu.Lock()
	s.pendingEvents = nil
	s.pendingEventsMu.Unlock()

	s.recentEventsMu.Lock()
	s.recentEvents = nil
	s.recentEventsMu.Unlock()

	s.eventLogCount.Store(0)

	return s.db.Update(func(tx *bbolt.Tx) error {
		if err := tx.DeleteBucket(bucketEventLog); err != nil && err != bbolt.ErrBucketNotFound {
			return err
		}
		_, err := tx.CreateBucketIfNotExists(bucketEventLog)
		return err
	})
}

// CleanOldEventLogs deletes event logs older than the specified retention days
// in bounded chunks so interactive writes are not blocked by a single long transaction.
func (s *Store) CleanOldEventLogs(ctx context.Context, days int) (int, error) {
	if days <= 0 {
		return 0, nil
	}
	s.flushPendingEventLogs()

	const cleanBatchSize = 1000
	cutoffTime := time.Now().AddDate(0, 0, -days).UnixNano()
	cutoff := uint64(cutoffTime)
	deleted := 0

	var remainingCount int64
	var err error
	for {
		if ctx != nil && ctx.Err() != nil {
			err = ctx.Err()
			break
		}
		batchDeleted := 0
		hasMore := false
		start := time.Now()
		err = s.db.Update(func(tx *bbolt.Tx) error {
			b := tx.Bucket(bucketEventLog)
			if b == nil {
				return nil
			}
			c := b.Cursor()
			var delKeys [][]byte
			for k, _ := c.First(); k != nil; k, _ = c.Next() {
				if ctx != nil && ctx.Err() != nil {
					return ctx.Err()
				}
				if len(k) < 8 {
					continue
				}
				t := binary.BigEndian.Uint64(k[0:8])
				if t >= cutoff {
					break
				}
				if len(delKeys) >= cleanBatchSize {
					hasMore = true
					break
				}
				delKeys = append(delKeys, append([]byte(nil), k...))
			}

			for _, k := range delKeys {
				if err := b.Delete(k); err != nil {
					return err
				}
				batchDeleted++
			}
			remainingCount = int64(b.Stats().KeyN) - int64(batchDeleted)
			if remainingCount < 0 {
				remainingCount = 0
			}
			return nil
		})
		logSlowWrite("CleanOldEventLogs", start)
		deleted += batchDeleted
		if err != nil || !hasMore || batchDeleted == 0 {
			break
		}
	}
	if deleted > 0 {
		s.recentEventsMu.Lock()
		idx := sort.Search(len(s.recentEvents), func(i int) bool {
			return s.recentEvents[i].Time >= cutoffTime
		})
		if idx > 0 {
			s.recentEvents = append([]*datastore.EventLogEnt(nil), s.recentEvents[idx:]...)
		}
		s.recentEventsMu.Unlock()
		s.eventLogCount.Store(remainingCount)
	}
	return deleted, err
}

func (s *Store) CountEventLogs(_ context.Context) (int64, error) {
	return s.eventLogCount.Load(), nil
}

// SaveArpTable saves the provided ARP table entries into memory cache and marks them dirty for batch persistence.
func (s *Store) SaveArpTable(_ context.Context, entries []*datastore.ArpEnt) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}

	for _, e := range entries {
		if e == nil || e.IP == "" {
			continue
		}
		cp := *e
		s.arpTable.Store(cp.IP, &cp)
		s.dirtyArp.Store(cp.IP, struct{}{})
	}
	return nil
}

// LoadArpTable loads all stored ARP table entries from the in-memory sync.Map cache.
func (s *Store) LoadArpTable(_ context.Context) ([]*datastore.ArpEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}

	results := make([]*datastore.ArpEnt, 0)
	s.arpTable.Range(func(_, v any) bool {
		if ent, ok := v.(*datastore.ArpEnt); ok {
			cp := *ent
			results = append(results, &cp)
		}
		return true
	})
	return results, nil
}

// DeleteArpEntries removes specific IP entries from the ARP table.
func (s *Store) DeleteArpEntries(_ context.Context, ips []string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}

	for _, ip := range ips {
		s.arpTable.Delete(ip)
		s.dirtyArp.Delete(ip)
	}

	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketArp)
		if b == nil {
			return nil
		}
		for _, ip := range ips {
			_ = b.Delete([]byte(ip))
		}
		return nil
	})
}

// ResetArpTable removes all entries in the ARP table bucket.
func (s *Store) ResetArpTable(_ context.Context) error {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}

	s.arpTable = sync.Map{}
	s.dirtyArp = sync.Map{}

	return s.db.Update(func(tx *bbolt.Tx) error {
		_ = tx.DeleteBucket(bucketArp)
		_, err := tx.CreateBucketIfNotExists(bucketArp)
		return err
	})
}

// getOTelMetricKey computes unique sha1 key for an OTel metric series.
func getOTelMetricKey(host, service, scope, name string) string {
	h := sha1.Sum(fmt.Appendf(nil, "%s\t%s\t%s\t%s", host, service, scope, name))
	return hex.EncodeToString(h[:])
}

// ListOTelMetrics returns all registered OTel metric summary entries.
func (s *Store) ListOTelMetrics(_ context.Context) ([]*datastore.OTelMetricEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}

	results := make([]*datastore.OTelMetricEnt, 0)
	s.otelMetrics.Range(func(_, value any) bool {
		if m, ok := value.(*datastore.OTelMetricEnt); ok {
			results = append(results, m.Clone())
		}
		return true
	})

	sort.Slice(results, func(i, j int) bool {
		return results[i].Last > results[j].Last
	})
	return results, nil
}

// GetOTelMetric returns a single metric series with its data points.
func (s *Store) GetOTelMetric(_ context.Context, host, service, scope, name string) (*datastore.OTelMetricEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}

	key := getOTelMetricKey(host, service, scope, name)
	if val, ok := s.otelMetrics.Load(key); ok {
		if m, ok := val.(*datastore.OTelMetricEnt); ok {
			return m.Clone(), nil
		}
	}
	return nil, datastore.ErrNotFound
}

// ForEachOTelMetric iterates over all registered OTel metric series in memory.
// It stops iteration early if fn returns false.
func (s *Store) ForEachOTelMetric(fn func(*datastore.OTelMetricEnt) bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return
	}
	s.otelMetrics.Range(func(_, value any) bool {
		if m, ok := value.(*datastore.OTelMetricEnt); ok {
			return fn(m)
		}
		return true
	})
}

// SaveOTelMetric stores or updates an OTel metric series in memory and marks it dirty
// for periodic batch persistence via FlushAll to avoid per-metric fsync contention.
func (s *Store) SaveOTelMetric(_ context.Context, m *datastore.OTelMetricEnt) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	if m == nil {
		return datastore.ErrInvalidParams
	}

	cloned := m.Clone()
	key := getOTelMetricKey(cloned.Host, cloned.Service, cloned.Scope, cloned.Name)
	s.otelMetrics.Store(key, cloned)
	s.dirtyOTelMetrics.Store(key, struct{}{})
	return nil
}

// DeleteOTelMetric removes a metric series from cache and bbolt.
func (s *Store) DeleteOTelMetric(_ context.Context, host, service, scope, name string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}

	key := getOTelMetricKey(host, service, scope, name)
	s.otelMetrics.Delete(key)
	s.dirtyOTelMetrics.Delete(key)

	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketOTelMetric)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(key))
	})
}

// GetOTelTraceBuckets returns a sorted list of trace time buckets (YYYY-MM-DDTHH:mm).
func (s *Store) GetOTelTraceBuckets(_ context.Context) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}

	buckets := make([]string, 0)
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketOTelTrace)
		if b == nil {
			return nil
		}
		return b.ForEachBucket(func(k []byte) error {
			buckets = append(buckets, string(k))
			return nil
		})
	})
	if err != nil {
		return make([]string, 0), err
	}
	sort.Strings(buckets)
	return buckets, nil
}

// ListOTelTraces returns summarized trace rows for given buckets or all if empty, capped at limit.
func (s *Store) ListOTelTraces(_ context.Context, buckets []string, limit int) ([]*datastore.OTelTraceSummaryEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	if limit <= 0 {
		limit = 5000
	}

	results := make([]*datastore.OTelTraceSummaryEnt, 0)
	err := s.db.View(func(tx *bbolt.Tx) error {
		root := tx.Bucket(bucketOTelTrace)
		if root == nil {
			return nil
		}

		var targetBuckets []string
		if len(buckets) > 0 {
			targetBuckets = buckets
		} else {
			c := root.Cursor()
			for k, _ := c.Last(); k != nil; k, _ = c.Prev() {
				targetBuckets = append(targetBuckets, string(k))
			}
		}

		for _, bName := range targetBuckets {
			if len(results) >= limit {
				break
			}
			b := root.Bucket([]byte(bName))
			if b == nil {
				continue
			}
			_ = b.ForEach(func(k, v []byte) error {
				if len(results) >= limit {
					return nil
				}
				var t datastore.OTelTraceEnt
				if err := json.Unmarshal(v, &t); err != nil {
					return nil
				}
				hosts := make([]string, 0)
				services := make([]string, 0)
				scopes := make([]string, 0)
				hostMap := make(map[string]bool)
				serviceMap := make(map[string]bool)
				scopeMap := make(map[string]bool)

				for _, sp := range t.Spans {
					if sp.Host != "" && !hostMap[sp.Host] {
						hostMap[sp.Host] = true
						hosts = append(hosts, sp.Host)
					}
					if sp.Service != "" && !serviceMap[sp.Service] {
						serviceMap[sp.Service] = true
						services = append(services, sp.Service)
					}
					if sp.Scope != "" && !scopeMap[sp.Scope] {
						scopeMap[sp.Scope] = true
						scopes = append(scopes, sp.Scope)
					}
				}

				results = append(results, &datastore.OTelTraceSummaryEnt{
					Bucket:   bName,
					TraceID:  t.TraceID,
					Hosts:    strings.Join(hosts, " "),
					Services: strings.Join(services, " "),
					Scopes:   strings.Join(scopes, " "),
					Start:    t.Start,
					End:      t.End,
					Dur:      t.Dur,
					NumSpan:  len(t.Spans),
				})
				return nil
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Start > results[j].Start
	})
	return results, nil
}

// GetOTelTrace returns a complete trace entity with all its spans.
func (s *Store) GetOTelTrace(_ context.Context, bucket, traceID string) (*datastore.OTelTraceEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}

	var result *datastore.OTelTraceEnt
	err := s.db.View(func(tx *bbolt.Tx) error {
		root := tx.Bucket(bucketOTelTrace)
		if root == nil {
			return nil
		}
		b := root.Bucket([]byte(bucket))
		if b == nil {
			return nil
		}
		v := b.Get([]byte(traceID))
		if v == nil {
			return nil
		}
		var t datastore.OTelTraceEnt
		if err := json.Unmarshal(v, &t); err == nil {
			result = &t
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, datastore.ErrNotFound
	}
	return result, nil
}

// SaveOTelTraces persists a slice of traces into their respective time buckets.
func (s *Store) SaveOTelTraces(_ context.Context, traces []*datastore.OTelTraceEnt) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	if len(traces) == 0 {
		return nil
	}

	return s.db.Batch(func(tx *bbolt.Tx) error {
		root := tx.Bucket(bucketOTelTrace)
		if root == nil {
			return nil
		}
		for _, t := range traces {
			if t.Bucket == "" || t.TraceID == "" {
				continue
			}
			b, err := root.CreateBucketIfNotExists([]byte(t.Bucket))
			if err != nil {
				continue
			}
			data, err := json.Marshal(t)
			if err != nil {
				continue
			}
			_ = b.Put([]byte(t.TraceID), data)
		}
		return nil
	})
}

var errStopOTelIteration = errors.New("stop otel iteration")

// ForEachOTelTrace iterates over all traces within a specific time bucket.
// It stops iteration early if fn returns false.
func (s *Store) ForEachOTelTrace(bucket string, fn func(*datastore.OTelTraceEnt) bool) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}

	err := s.db.View(func(tx *bbolt.Tx) error {
		root := tx.Bucket(bucketOTelTrace)
		if root == nil {
			return nil
		}
		b := root.Bucket([]byte(bucket))
		if b == nil {
			return nil
		}
		return b.ForEach(func(_, v []byte) error {
			var t datastore.OTelTraceEnt
			if err := json.Unmarshal(v, &t); err == nil {
				if !fn(&t) {
					return errStopOTelIteration
				}
			}
			return nil
		})
	})
	if errors.Is(err, errStopOTelIteration) {
		return nil
	}
	return err
}

// GetOTelTraceDAG builds service call dependency graph for selected buckets.
func (s *Store) GetOTelTraceDAG(_ context.Context, buckets []string) (*datastore.OTelTraceDAGEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}

	ret := &datastore.OTelTraceDAGEnt{
		Nodes: make([]datastore.OTelTraceDAGNodeEnt, 0),
		Links: make([]datastore.OTelTraceDAGLinkEnt, 0),
	}

	spanMap := make(map[string]string)  // traceID:spanID -> service
	nodeMap := make(map[string]int)     // service -> count
	spanLinkMap := make(map[string]int) // traceID:parentSpanID \t traceID:spanID -> count

	err := s.db.View(func(tx *bbolt.Tx) error {
		root := tx.Bucket(bucketOTelTrace)
		if root == nil {
			return nil
		}
		var targetBuckets []string
		if len(buckets) > 0 {
			targetBuckets = buckets
		} else {
			c := root.Cursor()
			for k, _ := c.Last(); k != nil; k, _ = c.Prev() {
				targetBuckets = append(targetBuckets, string(k))
				if len(targetBuckets) >= 100 {
					break
				}
			}
		}

		for _, bName := range targetBuckets {
			b := root.Bucket([]byte(bName))
			if b == nil {
				continue
			}
			_ = b.ForEach(func(k, v []byte) error {
				var t datastore.OTelTraceEnt
				if err := json.Unmarshal(v, &t); err != nil {
					return nil
				}
				for _, sp := range t.Spans {
					sk := fmt.Sprintf("%s:%s", t.TraceID, sp.SpanID)
					spanMap[sk] = sp.Service
					nodeMap[sp.Service]++
					if sp.ParentSpanID != "" {
						lk := fmt.Sprintf("%s:%s\t%s:%s", t.TraceID, sp.ParentSpanID, t.TraceID, sp.SpanID)
						spanLinkMap[lk]++
					}
				}
				return nil
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	linkMap := make(map[string]int)
	for k, c := range spanLinkMap {
		parts := strings.SplitN(k, "\t", 2)
		if len(parts) != 2 {
			continue
		}
		srcSvc, srcOk := spanMap[parts[0]]
		dstSvc, dstOk := spanMap[parts[1]]
		if srcOk && dstOk && srcSvc != dstSvc {
			linkMap[fmt.Sprintf("%s\t%s", srcSvc, dstSvc)] += c
		}
	}

	for n, c := range nodeMap {
		ret.Nodes = append(ret.Nodes, datastore.OTelTraceDAGNodeEnt{
			Name:  n,
			Count: c,
		})
	}
	for l, c := range linkMap {
		parts := strings.SplitN(l, "\t", 2)
		if len(parts) == 2 {
			ret.Links = append(ret.Links, datastore.OTelTraceDAGLinkEnt{
				Src:   parts[0],
				Dst:   parts[1],
				Count: c,
			})
		}
	}

	return ret, nil
}

// DeleteAllOTelData purges all OTel metrics and traces from bbolt.
func (s *Store) DeleteAllOTelData(_ context.Context) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}

	s.otelMetrics.Range(func(key, _ any) bool {
		s.otelMetrics.Delete(key)
		s.dirtyOTelMetrics.Delete(key)
		return true
	})

	return s.db.Update(func(tx *bbolt.Tx) error {
		_ = tx.DeleteBucket(bucketOTelMetric)
		_, err := tx.CreateBucketIfNotExists(bucketOTelMetric)
		if err != nil {
			return err
		}
		_ = tx.DeleteBucket(bucketOTelTrace)
		_, err = tx.CreateBucketIfNotExists(bucketOTelTrace)
		return err
	})
}

// CleanOldOTelData deletes metrics and trace buckets older than retention hours.
func (s *Store) CleanOldOTelData(_ context.Context, retentionHours int) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	if retentionHours <= 0 {
		retentionHours = 24
	}

	cutoff := time.Now().Add(-time.Hour * time.Duration(retentionHours))
	cutoffNano := cutoff.UnixNano()
	cutoffBucket := cutoff.Format("2006-01-02T15:04")

	var delMetricKeys []string
	s.otelMetrics.Range(func(k, v any) bool {
		if m, ok := v.(*datastore.OTelMetricEnt); ok {
			if m.Last < cutoffNano {
				delMetricKeys = append(delMetricKeys, k.(string))
			}
		}
		return true
	})
	for _, k := range delMetricKeys {
		s.otelMetrics.Delete(k)
		s.dirtyOTelMetrics.Delete(k)
	}

	return s.db.Update(func(tx *bbolt.Tx) error {
		if b := tx.Bucket(bucketOTelMetric); b != nil {
			for _, k := range delMetricKeys {
				_ = b.Delete([]byte(k))
			}
		}

		if root := tx.Bucket(bucketOTelTrace); root != nil {
			var delBuckets [][]byte
			_ = root.ForEachBucket(func(k []byte) error {
				if string(k) < cutoffBucket {
					delBuckets = append(delBuckets, k)
				}
				return nil
			})
			for _, bk := range delBuckets {
				_ = root.DeleteBucket(bk)
			}
		}
		return nil
	})
}

// ListMqttStats returns all MQTT topic statistics with dynamic State computation.
func (s *Store) ListMqttStats(_ context.Context) ([]*datastore.MqttStatEnt, error) {
	now := time.Now()
	warnTime := now.AddDate(0, 0, -1).UnixNano()
	lowTime := now.AddDate(0, 0, -5).UnixNano()

	var ret []*datastore.MqttStatEnt
	s.mqttStats.Range(func(_, v any) bool {
		if stat, ok := v.(*datastore.MqttStatEnt); ok {
			cp := *stat
			if cp.Last < lowTime {
				cp.State = "low"
			} else if cp.Last < warnTime {
				cp.State = "warn"
			} else {
				cp.State = "normal"
			}
			ret = append(ret, &cp)
		}
		return true
	})

	sort.Slice(ret, func(i, j int) bool {
		if ret[i].Topic == ret[j].Topic {
			return ret[i].ClientID < ret[j].ClientID
		}
		return ret[i].Topic < ret[j].Topic
	})

	return ret, nil
}

// SaveMqttStat stores or updates a single MQTT stat in cache and marks it dirty
// for periodic batch persistence via FlushAll to avoid per-message fsync contention.
func (s *Store) SaveMqttStat(_ context.Context, stat *datastore.MqttStatEnt) error {
	if stat == nil || stat.ID == "" {
		return fmt.Errorf("invalid mqtt stat")
	}
	cp := *stat
	s.mqttStats.Store(cp.ID, &cp)
	s.dirtyMqttStats.Store(cp.ID, struct{}{})
	return nil
}

// SaveMqttStats batch stores MQTT stats in cache and marks them dirty for FlushAll.
func (s *Store) SaveMqttStats(_ context.Context, stats []*datastore.MqttStatEnt) error {
	if len(stats) == 0 {
		return nil
	}
	for _, stat := range stats {
		if stat != nil && stat.ID != "" {
			cp := *stat
			s.mqttStats.Store(cp.ID, &cp)
			s.dirtyMqttStats.Store(cp.ID, struct{}{})
		}
	}
	return nil
}

// DeleteMqttStats removes specific MQTT stats by their IDs.
func (s *Store) DeleteMqttStats(_ context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	for _, id := range ids {
		s.mqttStats.Delete(id)
		s.dirtyMqttStats.Delete(id)
	}

	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketMqttStat)
		if b == nil {
			return nil
		}
		for _, id := range ids {
			_ = b.Delete([]byte(id))
		}
		return nil
	})
}

// DeleteAllMqttStats purges all MQTT stats from memory and disk.
func (s *Store) DeleteAllMqttStats(_ context.Context) error {
	s.mqttStats.Range(func(k, _ any) bool {
		s.mqttStats.Delete(k)
		s.dirtyMqttStats.Delete(k)
		return true
	})

	return s.db.Update(func(tx *bbolt.Tx) error {
		_ = tx.DeleteBucket(bucketMqttStat)
		_, err := tx.CreateBucketIfNotExists(bucketMqttStat)
		return err
	})
}

// CleanOldMqttStats deletes MQTT stats whose last message is older than days.
func (s *Store) CleanOldMqttStats(_ context.Context, days int) error {
	if days <= 0 {
		days = 14
	}
	cutoff := time.Now().AddDate(0, 0, -days).UnixNano()

	var delIDs []string
	s.mqttStats.Range(func(k, v any) bool {
		if stat, ok := v.(*datastore.MqttStatEnt); ok {
			if stat.Last < cutoff {
				delIDs = append(delIDs, k.(string))
			}
		}
		return true
	})

	if len(delIDs) == 0 {
		return nil
	}

	for _, id := range delIDs {
		s.mqttStats.Delete(id)
		s.dirtyMqttStats.Delete(id)
	}

	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketMqttStat)
		if b == nil {
			return nil
		}
		for _, id := range delIDs {
			_ = b.Delete([]byte(id))
		}
		return nil
	})
}

// PKI (Private Certificate Authority) methods

func (s *Store) GetPKIConf(ctx context.Context) (*datastore.PKIConfEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	s.confMu.RLock()
	conf := s.pkiConf
	s.confMu.RUnlock()

	s.pkiCerts.Range(func(k, _ any) bool {
		if sn, err := strconv.ParseInt(k.(string), 16, 64); err == nil {
			if sn >= conf.Serial {
				conf.Serial = sn + 1
			}
		}
		return true
	})
	return &conf, nil
}

func (s *Store) SavePKIConf(ctx context.Context, conf *datastore.PKIConfEnt) error {
	if conf == nil {
		return datastore.ErrInvalidParams
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	v, err := json.Marshal(conf)
	if err != nil {
		return fmt.Errorf("marshal pkiConf: %w", err)
	}
	err = s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketConfig)
		if b == nil {
			return fmt.Errorf("config bucket not found")
		}
		return b.Put(keyPKIConf, v)
	})
	if err == nil {
		s.confMu.Lock()
		s.pkiConf = *conf
		s.confMu.Unlock()
	}
	return err
}

func (s *Store) ListPKICerts(ctx context.Context) ([]*datastore.PKICertEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	certs := make([]*datastore.PKICertEnt, 0)
	s.pkiCerts.Range(func(_, v any) bool {
		if cert, ok := v.(*datastore.PKICertEnt); ok {
			cp := *cert
			certs = append(certs, &cp)
		}
		return true
	})
	return certs, nil
}

func (s *Store) GetPKICert(ctx context.Context, id string) (*datastore.PKICertEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	if v, ok := s.pkiCerts.Load(id); ok {
		if cert, ok := v.(*datastore.PKICertEnt); ok {
			cp := *cert
			return &cp, nil
		}
	}
	return nil, datastore.ErrNotFound
}

func (s *Store) SavePKICert(ctx context.Context, cert *datastore.PKICertEnt) error {
	if cert == nil || cert.ID == "" {
		return datastore.ErrInvalidParams
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	cp := *cert
	v, err := json.Marshal(&cp)
	if err != nil {
		return fmt.Errorf("marshal cert: %w", err)
	}
	err = s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketCerts)
		if b == nil {
			return fmt.Errorf("certs bucket not found")
		}
		return b.Put([]byte(cp.ID), v)
	})
	if err == nil {
		s.pkiCerts.Store(cp.ID, &cp)
	}
	return err
}

func (s *Store) DeletePKICert(ctx context.Context, id string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	s.pkiCerts.Delete(id)
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketCerts)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(id))
	})
}

func (s *Store) DeleteAllPKICerts(ctx context.Context) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	s.pkiCerts.Range(func(k, _ any) bool {
		s.pkiCerts.Delete(k)
		return true
	})
	return s.db.Update(func(tx *bbolt.Tx) error {
		if err := tx.DeleteBucket(bucketCerts); err != nil && err != bbolt.ErrBucketNotFound {
			return err
		}
		_, err := tx.CreateBucket(bucketCerts)
		return err
	})
}

func (s *Store) ForEachPKICert(fn func(*datastore.PKICertEnt) bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return
	}
	s.pkiCerts.Range(func(_, v any) bool {
		if cert, ok := v.(*datastore.PKICertEnt); ok {
			cp := *cert
			return fn(&cp)
		}
		return true
	})
}

// CertMonitor methods

func (s *Store) ListCertMonitors(ctx context.Context) ([]*datastore.CertMonitorEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	monitors := make([]*datastore.CertMonitorEnt, 0)
	s.certMonitors.Range(func(_, v any) bool {
		if ent, ok := v.(*datastore.CertMonitorEnt); ok {
			cp := *ent
			monitors = append(monitors, &cp)
		}
		return true
	})
	return monitors, nil
}

func (s *Store) GetCertMonitor(ctx context.Context, id string) (*datastore.CertMonitorEnt, error) {
	if id == "" {
		return nil, datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	if v, ok := s.certMonitors.Load(id); ok {
		if ent, ok := v.(*datastore.CertMonitorEnt); ok {
			cp := *ent
			return &cp, nil
		}
	}
	return nil, datastore.ErrNotFound
}

func (s *Store) SaveCertMonitor(ctx context.Context, c *datastore.CertMonitorEnt) error {
	if c == nil {
		return datastore.ErrInvalidParams
	}
	if c.ID == "" {
		c.ID = datastore.GenerateID()
	}
	cp := *c
	v, err := json.Marshal(&cp)
	if err != nil {
		return fmt.Errorf("encode cert monitor: %w", err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	err = s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketCertMonitor)
		if b == nil {
			var bErr error
			b, bErr = tx.CreateBucketIfNotExists(bucketCertMonitor)
			if bErr != nil {
				return bErr
			}
		}
		return b.Put([]byte(cp.ID), v)
	})
	if err == nil {
		s.certMonitors.Store(cp.ID, &cp)
	}
	return err
}

func (s *Store) DeleteCertMonitor(ctx context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	s.certMonitors.Delete(id)
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketCertMonitor)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(id))
	})
}

// User & Authentication methods

func (s *Store) GetUser(ctx context.Context, username string) (*datastore.UserEnt, error) {
	if username == "" {
		return nil, datastore.ErrInvalidParams
	}
	if val, ok := s.users.Load(username); ok {
		if u, ok := val.(*datastore.UserEnt); ok {
			cp := *u
			return &cp, nil
		}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	var u *datastore.UserEnt
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketUsers)
		if b == nil {
			return datastore.ErrNotFound
		}
		v := b.Get([]byte(username))
		if v == nil {
			return datastore.ErrNotFound
		}
		u = &datastore.UserEnt{}
		return json.Unmarshal(v, u)
	})
	if err == nil && u != nil {
		cp := *u
		s.users.Store(username, &cp)
	}
	return u, err
}

func (s *Store) ListUsers(ctx context.Context) ([]*datastore.UserEnt, error) {
	users := make([]*datastore.UserEnt, 0)
	s.users.Range(func(_, v any) bool {
		if u, ok := v.(*datastore.UserEnt); ok {
			cp := *u
			users = append(users, &cp)
		}
		return true
	})
	if len(users) > 0 {
		sort.Slice(users, func(i, j int) bool {
			return users[i].User < users[j].User
		})
		return users, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketUsers)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var u datastore.UserEnt
			if err := json.Unmarshal(v, &u); err == nil {
				cp := u
				s.users.Store(u.User, &cp)
				users = append(users, &u)
			}
			return nil
		})
	})
	return users, err
}

func (s *Store) SaveUser(ctx context.Context, u *datastore.UserEnt) error {
	if u == nil || u.User == "" {
		return datastore.ErrInvalidParams
	}
	now := time.Now().Unix()
	if u.CreatedAt == 0 {
		u.CreatedAt = now
	}
	u.UpdatedAt = now
	data, err := json.Marshal(u)
	if err != nil {
		return fmt.Errorf("marshal user: %w", err)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	err = s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketUsers)
		if b == nil {
			var bErr error
			b, bErr = tx.CreateBucketIfNotExists(bucketUsers)
			if bErr != nil {
				return bErr
			}
		}
		return b.Put([]byte(u.User), data)
	})
	if err == nil {
		cp := *u
		s.users.Store(u.User, &cp)
	}
	return err
}

func (s *Store) DeleteUser(ctx context.Context, username string) error {
	if username == "" {
		return datastore.ErrInvalidParams
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	err := s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketUsers)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(username))
	})
	if err == nil {
		s.users.Delete(username)
	}
	return err
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	count := 0
	s.users.Range(func(_, _ any) bool {
		count++
		return true
	})
	if count > 0 {
		return count, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return 0, datastore.ErrDBNotOpen
	}
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketUsers)
		if b != nil {
			return b.ForEach(func(k, v []byte) error {
				count++
				return nil
			})
		}
		return nil
	})
	return count, err
}

func (s *Store) GetAuthSecret(ctx context.Context) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	var secret []byte
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketConfig)
		if b == nil {
			return nil
		}
		v := b.Get(keyAuthSecret)
		if v != nil {
			secret = make([]byte, len(v))
			copy(secret, v)
		}
		return nil
	})
	return secret, err
}

func (s *Store) SaveAuthSecret(ctx context.Context, secret []byte) error {
	if len(secret) == 0 {
		return datastore.ErrInvalidParams
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketConfig)
		if b == nil {
			var bErr error
			b, bErr = tx.CreateBucketIfNotExists(bucketConfig)
			if bErr != nil {
				return bErr
			}
		}
		return b.Put(keyAuthSecret, secret)
	})
}

// --- Topology Snapshot Operations ---

const maxTopologySnapshots = 90

func (s *Store) SaveTopologySnapshot(ctx context.Context, snap *datastore.TopologySnapshotEnt) error {
	if snap == nil {
		return datastore.ErrInvalidParams
	}
	if snap.ID == "" {
		snap.ID = makeID()
	}
	if snap.Time == 0 {
		snap.Time = time.Now().UnixNano()
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("marshal topology snapshot: %w", err)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketTopologySnapshots)
		if err != nil {
			return err
		}
		if err := b.Put([]byte(snap.ID), data); err != nil {
			return err
		}
		// Enforce retention cap (oldest first)
		var all []*datastore.TopologySnapshotEnt
		_ = b.ForEach(func(_, v []byte) error {
			var item datastore.TopologySnapshotEnt
			if err := json.Unmarshal(v, &item); err == nil {
				all = append(all, &item)
			}
			return nil
		})
		if len(all) > maxTopologySnapshots {
			sort.Slice(all, func(i, j int) bool {
				return all[i].Time < all[j].Time
			})
			excess := len(all) - maxTopologySnapshots
			for i := 0; i < excess; i++ {
				_ = b.Delete([]byte(all[i].ID))
			}
		}
		return nil
	})
}

func (s *Store) ListTopologySnapshots(ctx context.Context) ([]*datastore.TopologySnapshotEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	res := make([]*datastore.TopologySnapshotEnt, 0)
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketTopologySnapshots)
		if b == nil {
			return nil
		}
		return b.ForEach(func(_, v []byte) error {
			var item datastore.TopologySnapshotEnt
			if err := json.Unmarshal(v, &item); err == nil {
				item.GraphJSON = "" // omit payload in list view
				res = append(res, &item)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i].Time > res[j].Time
	})
	return res, nil
}

func (s *Store) GetTopologySnapshot(ctx context.Context, id string) (*datastore.TopologySnapshotEnt, error) {
	if id == "" {
		return nil, datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	var snap datastore.TopologySnapshotEnt
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketTopologySnapshots)
		if b == nil {
			return datastore.ErrNotFound
		}
		v := b.Get([]byte(id))
		if v == nil {
			return datastore.ErrNotFound
		}
		return json.Unmarshal(v, &snap)
	})
	if err != nil {
		return nil, err
	}
	return &snap, nil
}

func (s *Store) DeleteTopologySnapshot(ctx context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketTopologySnapshots)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(id))
	})
}

// --- Managed IPAM Operations ---

func (s *Store) ListIPAMSubnets(_ context.Context) ([]*datastore.IPAMSubnetEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	res := make([]*datastore.IPAMSubnetEnt, 0)
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketIPAMSubnets)
		if b == nil {
			return nil
		}
		return b.ForEach(func(_, v []byte) error {
			var item datastore.IPAMSubnetEnt
			if err := json.Unmarshal(v, &item); err == nil {
				res = append(res, &item)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i].CIDR < res[j].CIDR
	})
	return res, nil
}

func (s *Store) GetIPAMSubnet(_ context.Context, id string) (*datastore.IPAMSubnetEnt, error) {
	if id == "" {
		return nil, datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	var item datastore.IPAMSubnetEnt
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketIPAMSubnets)
		if b == nil {
			return datastore.ErrNotFound
		}
		v := b.Get([]byte(id))
		if v == nil {
			return datastore.ErrNotFound
		}
		return json.Unmarshal(v, &item)
	})
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Store) SaveIPAMSubnet(_ context.Context, subnet *datastore.IPAMSubnetEnt) error {
	if subnet == nil || subnet.CIDR == "" {
		return datastore.ErrInvalidParams
	}
	if subnet.ID == "" {
		subnet.ID = makeID()
	}
	subnet.UpdatedAt = time.Now().UnixNano()
	data, err := json.Marshal(subnet)
	if err != nil {
		return fmt.Errorf("marshal ipam subnet: %w", err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketIPAMSubnets)
		if err != nil {
			return err
		}
		return b.Put([]byte(subnet.ID), data)
	})
}

func (s *Store) DeleteIPAMSubnet(_ context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		if b := tx.Bucket(bucketIPAMSubnets); b != nil {
			if err := b.Delete([]byte(id)); err != nil {
				return err
			}
		}
		if ab := tx.Bucket(bucketIPAMAddresses); ab != nil {
			var toDelete [][]byte
			_ = ab.ForEach(func(k, v []byte) error {
				var addr datastore.IPAMAddressEnt
				if err := json.Unmarshal(v, &addr); err == nil && addr.SubnetID == id {
					cp := make([]byte, len(k))
					copy(cp, k)
					toDelete = append(toDelete, cp)
				}
				return nil
			})
			for _, k := range toDelete {
				_ = ab.Delete(k)
			}
		}
		return nil
	})
}

func (s *Store) ListIPAMAddresses(_ context.Context, subnetID string) ([]*datastore.IPAMAddressEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	res := make([]*datastore.IPAMAddressEnt, 0)
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketIPAMAddresses)
		if b == nil {
			return nil
		}
		return b.ForEach(func(_, v []byte) error {
			var item datastore.IPAMAddressEnt
			if err := json.Unmarshal(v, &item); err == nil {
				if subnetID == "" || item.SubnetID == subnetID {
					res = append(res, &item)
				}
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i].IP < res[j].IP
	})
	return res, nil
}

func (s *Store) SaveIPAMAddress(_ context.Context, addr *datastore.IPAMAddressEnt) error {
	if addr == nil || addr.IP == "" {
		return datastore.ErrInvalidParams
	}
	if addr.ID == "" {
		addr.ID = makeID()
	}
	addr.UpdatedAt = time.Now().UnixNano()
	data, err := json.Marshal(addr)
	if err != nil {
		return fmt.Errorf("marshal ipam address: %w", err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketIPAMAddresses)
		if err != nil {
			return err
		}
		return b.Put([]byte(addr.ID), data)
	})
}

func (s *Store) DeleteIPAMAddress(_ context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketIPAMAddresses)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(id))
	})
}

// --- Credentials & Config Backup Operations ---

func (s *Store) ListCredentials(_ context.Context) ([]*datastore.CredentialEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	res := make([]*datastore.CredentialEnt, 0)
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketCredentials)
		if b == nil {
			return nil
		}
		return b.ForEach(func(_, v []byte) error {
			var item datastore.CredentialEnt
			if err := json.Unmarshal(v, &item); err == nil {
				res = append(res, &item)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i].Name < res[j].Name
	})
	return res, nil
}

func (s *Store) GetCredential(_ context.Context, id string) (*datastore.CredentialEnt, error) {
	if id == "" {
		return nil, datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	var item datastore.CredentialEnt
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketCredentials)
		if b == nil {
			return datastore.ErrNotFound
		}
		v := b.Get([]byte(id))
		if v == nil {
			return datastore.ErrNotFound
		}
		return json.Unmarshal(v, &item)
	})
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Store) SaveCredential(_ context.Context, cred *datastore.CredentialEnt) error {
	if cred == nil || cred.Name == "" {
		return datastore.ErrInvalidParams
	}
	if cred.ID == "" {
		cred.ID = makeID()
	}
	cred.UpdatedAt = time.Now().UnixNano()
	data, err := json.Marshal(cred)
	if err != nil {
		return fmt.Errorf("marshal credential: %w", err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketCredentials)
		if err != nil {
			return err
		}
		return b.Put([]byte(cred.ID), data)
	})
}

func (s *Store) DeleteCredential(_ context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketCredentials)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(id))
	})
}

func (s *Store) ListConfigBackups(_ context.Context, nodeID string) ([]*datastore.ConfigBackupEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	res := make([]*datastore.ConfigBackupEnt, 0)
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketConfigBackups)
		if b == nil {
			return nil
		}
		return b.ForEach(func(_, v []byte) error {
			var item datastore.ConfigBackupEnt
			if err := json.Unmarshal(v, &item); err == nil {
				if nodeID == "" || item.NodeID == nodeID {
					res = append(res, &item)
				}
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i].CreatedAt > res[j].CreatedAt
	})
	return res, nil
}

func (s *Store) GetConfigBackup(_ context.Context, id string) (*datastore.ConfigBackupEnt, error) {
	if id == "" {
		return nil, datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	var item datastore.ConfigBackupEnt
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketConfigBackups)
		if b == nil {
			return datastore.ErrNotFound
		}
		v := b.Get([]byte(id))
		if v == nil {
			return datastore.ErrNotFound
		}
		return json.Unmarshal(v, &item)
	})
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Store) SaveConfigBackup(_ context.Context, bkp *datastore.ConfigBackupEnt) error {
	if bkp == nil || bkp.NodeID == "" {
		return datastore.ErrInvalidParams
	}
	if bkp.ID == "" {
		bkp.ID = makeID()
	}
	if bkp.CreatedAt == 0 {
		bkp.CreatedAt = time.Now().UnixNano()
	}
	data, err := json.Marshal(bkp)
	if err != nil {
		return fmt.Errorf("marshal config backup: %w", err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketConfigBackups)
		if err != nil {
			return err
		}
		if err := b.Put([]byte(bkp.ID), data); err != nil {
			return err
		}
		// Keep up to 30 backups per node
		var sameNode []*datastore.ConfigBackupEnt
		_ = b.ForEach(func(_, v []byte) error {
			var item datastore.ConfigBackupEnt
			if err := json.Unmarshal(v, &item); err == nil && item.NodeID == bkp.NodeID {
				sameNode = append(sameNode, &item)
			}
			return nil
		})
		if len(sameNode) > 30 {
			sort.Slice(sameNode, func(i, j int) bool {
				return sameNode[i].CreatedAt < sameNode[j].CreatedAt
			})
			for i := 0; i < len(sameNode)-30; i++ {
				_ = b.Delete([]byte(sameNode[i].ID))
			}
		}
		return nil
	})
}

func (s *Store) DeleteConfigBackup(_ context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketConfigBackups)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(id))
	})
}

// --- System SSH Client Keypair Operations ---

var keySSHClientKeypair = []byte("sshClientKeypair")

type sshKeypairRecord struct {
	PrivatePEM string `json:"private_pem"`
	PublicAuth string `json:"public_auth"`
}

func generateEd25519SSHKeypair() (*sshKeypairRecord, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ed25519 key: %w", err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "twsnmpneo")
	if err != nil {
		return nil, fmt.Errorf("marshal ssh private key: %w", err)
	}
	privPEM := string(pem.EncodeToMemory(block))
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return nil, fmt.Errorf("new ssh public key: %w", err)
	}
	pubAuth := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))) + " twsnmpneo"
	return &sshKeypairRecord{
		PrivatePEM: privPEM,
		PublicAuth: pubAuth,
	}, nil
}

func (s *Store) GetOrCreateSSHKeyPair(_ context.Context) (string, string, error) {
	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return "", "", datastore.ErrDBNotOpen
	}
	var rec sshKeypairRecord
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketConfig)
		if b == nil {
			return datastore.ErrNotFound
		}
		v := b.Get(keySSHClientKeypair)
		if v == nil {
			return datastore.ErrNotFound
		}
		return json.Unmarshal(v, &rec)
	})
	s.mu.RUnlock()
	if err == nil && rec.PrivatePEM != "" && rec.PublicAuth != "" {
		return rec.PrivatePEM, rec.PublicAuth, nil
	}

	// Generate and persist a new Ed25519 keypair serialized via bbolt write transaction
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return "", "", datastore.ErrDBNotOpen
	}
	var privPEM, pubAuth string
	if err := s.db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketConfig)
		if err != nil {
			return err
		}
		if v := b.Get(keySSHClientKeypair); v != nil {
			if err := json.Unmarshal(v, &rec); err == nil && rec.PrivatePEM != "" && rec.PublicAuth != "" {
				privPEM = rec.PrivatePEM
				pubAuth = rec.PublicAuth
				return nil
			}
		}
		generated, err := generateEd25519SSHKeypair()
		if err != nil {
			return err
		}
		data, err := json.Marshal(generated)
		if err != nil {
			return err
		}
		if err := b.Put(keySSHClientKeypair, data); err != nil {
			return err
		}
		privPEM = generated.PrivatePEM
		pubAuth = generated.PublicAuth
		return nil
	}); err != nil {
		return "", "", err
	}
	return privPEM, pubAuth, nil
}

func (s *Store) RegenerateSSHKeyPair(_ context.Context) (string, error) {
	generated, err := generateEd25519SSHKeypair()
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(generated)
	if err != nil {
		return "", err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return "", datastore.ErrDBNotOpen
	}
	if err := s.db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketConfig)
		if err != nil {
			return err
		}
		return b.Put(keySSHClientKeypair, data)
	}); err != nil {
		return "", err
	}
	return generated.PublicAuth, nil
}

// --- RADIUS 802.1X Session Operations ---

func (s *Store) ListRADIUSSessions(_ context.Context) ([]*datastore.RADIUSSessionEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	res := make([]*datastore.RADIUSSessionEnt, 0)
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketRADIUSSessions)
		if b == nil {
			return nil
		}
		return b.ForEach(func(_, v []byte) error {
			var item datastore.RADIUSSessionEnt
			if err := json.Unmarshal(v, &item); err == nil {
				res = append(res, &item)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i].LastUpdate > res[j].LastUpdate
	})
	return res, nil
}

func (s *Store) SaveRADIUSSession(_ context.Context, sess *datastore.RADIUSSessionEnt) error {
	if sess == nil || sess.ID == "" {
		return datastore.ErrInvalidParams
	}
	if sess.LastUpdate == 0 {
		sess.LastUpdate = time.Now().UnixNano()
	}
	if sess.StartTime == 0 {
		sess.StartTime = sess.LastUpdate
	}
	data, err := json.Marshal(sess)
	if err != nil {
		return fmt.Errorf("marshal radius session: %w", err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketRADIUSSessions)
		if err != nil {
			return err
		}
		if err := b.Put([]byte(sess.ID), data); err != nil {
			return err
		}
		// Keep up to 2000 sessions (evict oldest first)
		var all []*datastore.RADIUSSessionEnt
		_ = b.ForEach(func(_, v []byte) error {
			var item datastore.RADIUSSessionEnt
			if err := json.Unmarshal(v, &item); err == nil {
				all = append(all, &item)
			}
			return nil
		})
		if len(all) > 2000 {
			sort.Slice(all, func(i, j int) bool {
				return all[i].LastUpdate < all[j].LastUpdate
			})
			for i := 0; i < len(all)-2000; i++ {
				_ = b.Delete([]byte(all[i].ID))
			}
		}
		return nil
	})
}

func (s *Store) DeleteRADIUSSession(_ context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketRADIUSSessions)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(id))
	})
}

// --- Maintenance Window Operations ---

func (s *Store) ListMaintenanceWindows(_ context.Context) ([]*datastore.MaintenanceWindowEnt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, datastore.ErrDBNotOpen
	}
	res := make([]*datastore.MaintenanceWindowEnt, 0)
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketMaintenance)
		if b == nil {
			return nil
		}
		return b.ForEach(func(_, v []byte) error {
			var item datastore.MaintenanceWindowEnt
			if err := json.Unmarshal(v, &item); err == nil {
				res = append(res, &item)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i].StartTime > res[j].StartTime
	})
	return res, nil
}

func (s *Store) SaveMaintenanceWindow(_ context.Context, w *datastore.MaintenanceWindowEnt) error {
	if w == nil || w.Name == "" {
		return datastore.ErrInvalidParams
	}
	if w.ID == "" {
		w.ID = makeID()
	}
	data, err := json.Marshal(w)
	if err != nil {
		return fmt.Errorf("marshal maintenance window: %w", err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketMaintenance)
		if err != nil {
			return err
		}
		return b.Put([]byte(w.ID), data)
	})
}

func (s *Store) DeleteMaintenanceWindow(_ context.Context, id string) error {
	if id == "" {
		return datastore.ErrInvalidID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return datastore.ErrDBNotOpen
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketMaintenance)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(id))
	})
}



