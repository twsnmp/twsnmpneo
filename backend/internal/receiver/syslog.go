package receiver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/parquet"
	"github.com/twsnmp/twsnmpneo/backend/internal/logreport"
	"gopkg.in/mcuadros/go-syslog.v2"
	"gopkg.in/mcuadros/go-syslog.v2/format"
)

// SyslogConfig holds options for the Syslog receiver.
type SyslogConfig struct {
	UDPPort  int
	TCPPort  int
	Store    datastore.DataStore
	LogStore *parquet.Store
	Reporter logreport.Reporter
	Drop     *atomic.Bool
}

// SyslogServer receives and parses Syslog messages over UDP and TCP using go-syslog.
type SyslogServer struct {
	udpPort  int
	tcpPort  int
	store    datastore.DataStore
	logStore *parquet.Store
	reporter logreport.Reporter
	drop     *atomic.Bool
	mu       sync.Mutex
	running  bool
}

// SyslogMessage holds parsed Syslog fields.
type SyslogMessage struct {
	Time     int64  `json:"time"`
	Facility int    `json:"facility"`
	Severity int    `json:"severity"`
	Host     string `json:"host"`
	Tag      string `json:"tag"`
	Message  string `json:"message"`
	Raw      string `json:"raw"`
}

func NewSyslogServer(cfg SyslogConfig) *SyslogServer {
	return &SyslogServer{
		udpPort:  cfg.UDPPort,
		tcpPort:  cfg.TCPPort,
		store:    cfg.Store,
		logStore: cfg.LogStore,
		reporter: cfg.Reporter,
		drop:     cfg.Drop,
	}
}

func (s *SyslogServer) Start(ctx context.Context) error {
	if s.udpPort <= 0 && s.tcpPort <= 0 {
		return nil
	}

	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	var defaultPortStr string
	if s.udpPort > 0 && s.tcpPort > 0 {
		defaultPortStr = fmt.Sprintf("UDP :%d / TCP :%d", s.udpPort, s.tcpPort)
	} else if s.udpPort > 0 {
		defaultPortStr = fmt.Sprintf("UDP :%d", s.udpPort)
	} else {
		defaultPortStr = fmt.Sprintf("TCP :%d", s.tcpPort)
	}

	syslogCh := make(syslog.LogPartsChannel, 2000)
	server := syslog.NewServer()
	server.SetFormat(syslog.Automatic)
	server.SetHandler(syslog.NewChannelHandler(syslogCh))

	var udpErr, tcpErr error
	if s.udpPort > 0 {
		addr := fmt.Sprintf("0.0.0.0:%d", s.udpPort)
		udpErr = server.ListenUDP(addr)
		if udpErr != nil {
			slog.Error("Failed to start UDP syslog listener", "addr", addr, "error", udpErr)
		} else {
			slog.Info("Started UDP Syslog receiver", "addr", addr)
		}
	}

	if s.tcpPort > 0 {
		addr := fmt.Sprintf("0.0.0.0:%d", s.tcpPort)
		tcpErr = server.ListenTCP(addr)
		if tcpErr != nil {
			slog.Error("Failed to start TCP syslog listener", "addr", addr, "error", tcpErr)
		} else {
			slog.Info("Started TCP Syslog receiver", "addr", addr)
		}
	}

	hasConfiguredUDP := s.udpPort > 0
	hasConfiguredTCP := s.tcpPort > 0
	allFailed := (hasConfiguredUDP && udpErr != nil && (!hasConfiguredTCP || tcpErr != nil)) ||
		(hasConfiguredTCP && tcpErr != nil && (!hasConfiguredUDP || udpErr != nil))

	if allFailed {
		var errStr string
		if hasConfiguredUDP && hasConfiguredTCP {
			errStr = fmt.Sprintf("UDP: %v / TCP: %v", udpErr, tcpErr)
		} else if hasConfiguredUDP {
			errStr = fmt.Sprintf("UDP: %v", udpErr)
		} else {
			errStr = fmt.Sprintf("TCP: %v", tcpErr)
		}
		SetReceiverStatus("syslog", ReceiverStatus{
			Status: "error",
			Port:   defaultPortStr,
			Error:  errStr,
		})
		logReceiverWarn(s.store, fmt.Sprintf("Syslog receiver bind error: %s", errStr))
		<-ctx.Done()
		return fmt.Errorf("syslog bind: %s", errStr)
	}

	if udpErr != nil {
		SetReceiverStatus("syslog", ReceiverStatus{
			Status: "running",
			Port:   fmt.Sprintf("TCP :%d (UDP failed)", s.tcpPort),
			Error:  fmt.Sprintf("UDP: %v", udpErr),
		})
		logReceiverWarn(s.store, fmt.Sprintf("Syslog UDP bind error: %v", udpErr))
	} else if tcpErr != nil {
		SetReceiverStatus("syslog", ReceiverStatus{
			Status: "running",
			Port:   fmt.Sprintf("UDP :%d (TCP failed)", s.udpPort),
			Error:  fmt.Sprintf("TCP: %v", tcpErr),
		})
		logReceiverWarn(s.store, fmt.Sprintf("Syslog TCP bind error: %v", tcpErr))
	} else {
		SetReceiverStatus("syslog", ReceiverStatus{
			Status: "running",
			Port:   defaultPortStr,
		})
	}
	defer ClearReceiverStatus("syslog")

	if err := server.Boot(); err != nil {
		slog.Error("Failed to boot syslog server", "error", err)
		SetReceiverStatus("syslog", ReceiverStatus{
			Status: "error",
			Port:   defaultPortStr,
			Error:  err.Error(),
		})
		logReceiverWarn(s.store, fmt.Sprintf("Syslog receiver boot error: %v", err))
		<-ctx.Done()
		return err
	}

	for {
		select {
		case <-ctx.Done():
			slog.Info("Stopping Syslog receiver...")
			_ = server.Kill()
			return nil
		case sl, ok := <-syslogCh:
			if !ok {
				return nil
			}
			s.handleLogParts(sl)
		}
	}
}

func (s *SyslogServer) handleLogParts(sl format.LogParts) {
	if sl == nil || (s.drop != nil && s.drop.Load()) {
		return
	}
	host, _ := sl["hostname"].(string)
	if host == "" {
		if client, ok := sl["client"].(string); ok && client != "" {
			if h, _, err := net.SplitHostPort(client); err == nil {
				host = h
			} else {
				host = client
			}
		}
		if host != "" {
			sl["hostname"] = host
		}
	}

	timeNano := time.Now().UnixNano()
	if ts, ok := sl["timestamp"].(time.Time); ok && !ts.IsZero() {
		timeNano = ts.UnixNano()
	}

	if s.logStore != nil {
		rawJSON, err := json.Marshal(sl)
		if err == nil {
			_ = s.logStore.WriteLog(&parquet.ParquetLogRecord{
				Time: timeNano,
				Type: "syslog",
				Src:  host,
				Log:  string(rawJSON),
			})
		}
	}

	if s.reporter != nil {
		s.reporter.ProcessSyslog(sl)
	}

	if s.store != nil && host != "" {
		content, _ := sl["content"].(string)
		if content == "" {
			content, _ = sl["message"].(string)
		}
		tag, _ := sl["tag"].(string)
		if tag == "" {
			tag, _ = sl["app_name"].(string)
		}

		kvs := parseTWLogKVs(content)
		tType := kvs["type"]
		switch tType {
		case "Stats":
			param := kvs["param"]
			count, _ := strconv.ParseInt(kvs["count"], 10, 64)
			send, _ := strconv.ParseInt(kvs["send"], 10, 64)
			total, _ := strconv.ParseInt(kvs["total"], 10, 64)
			ps, _ := strconv.ParseFloat(kvs["ps"], 64)
			s.store.CheckSensorStats(host, "syslog", param, count, send, total, ps)
		case "Monitor":
			param := kvs["param"]
			cpu, _ := strconv.ParseFloat(kvs["cpu"], 64)
			mem, _ := strconv.ParseFloat(kvs["mem"], 64)
			load, _ := strconv.ParseFloat(kvs["load"], 64)
			txSpeed, _ := strconv.ParseFloat(kvs["txSpeed"], 64)
			rxSpeed, _ := strconv.ParseFloat(kvs["rxSpeed"], 64)
			sent, _ := strconv.ParseInt(kvs["sent"], 10, 64)
			recv, _ := strconv.ParseInt(kvs["recv"], 10, 64)
			proc, _ := strconv.ParseInt(kvs["process"], 10, 64)
			s.store.CheckSensorMonitor(host, "syslog", param, cpu, mem, load, txSpeed, rxSpeed, sent, recv, proc)
		default:
			sensorType := "syslog"
			param := ""
			if tag != "" {
				switch strings.ToLower(tag) {
				case "twwifiscan":
					sensorType = "twWifiScan"
					param = kvs["param"]
				case "twbluescan":
					sensorType = "twBlueScan"
					param = kvs["param"]
				case "twpcap":
					sensorType = "twpcap"
					param = kvs["param"]
				case "twwinlog":
					sensorType = "twwinlog"
					param = kvs["param"]
				case "twsdrpower":
					sensorType = "twSdrPower"
					param = kvs["param"]
				case "twagentneo", "twagentneo-fim", "twagentneo-resource":
					sensorType = "twagentneo"
					param = tag
				}
			}
			s.store.UpdateSensor(host, sensorType, param, 1)
		}
	}
}

func parseTWLogKVs(content string) map[string]string {
	m := make(map[string]string)
	parts := strings.Split(content, ",")
	for _, part := range parts {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			m[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
		}
	}
	return m
}

// ParseSyslog parses a raw syslog string into structured SyslogMessage using go-syslog.
func ParseSyslog(raw, srcIP string) *SyslogMessage {
	parts := ParseSyslogParts([]byte(raw), srcIP)
	now := time.Now().UnixNano()
	if ts, ok := parts["timestamp"].(time.Time); ok && !ts.IsZero() {
		now = ts.UnixNano()
	}

	fac := 1
	if f, ok := parts["facility"].(int); ok {
		fac = f
	} else if f, ok := parts["facility"].(float64); ok {
		fac = int(f)
	}

	sev := 6
	if s, ok := parts["severity"].(int); ok {
		sev = s
	} else if s, ok := parts["severity"].(float64); ok {
		sev = int(s)
	}

	host, _ := parts["hostname"].(string)
	if host == "" {
		host = srcIP
	}

	tag, _ := parts["tag"].(string)
	if tag == "" {
		tag, _ = parts["app_name"].(string)
	}

	message, _ := parts["content"].(string)
	if message == "" {
		var partsList []string
		for _, k := range []string{"proc_id", "msg_id", "message", "structured_data"} {
			if m, ok := parts[k].(string); ok && m != "" {
				partsList = append(partsList, m)
			}
		}
		if len(partsList) > 0 {
			message = strings.Join(partsList, " ")
		} else {
			if m, ok := parts["message"].(string); ok && m != "" {
				message = m
			} else {
				message = raw
			}
		}
	}

	return &SyslogMessage{
		Time:     now,
		Facility: fac,
		Severity: sev,
		Host:     host,
		Tag:      tag,
		Message:  message,
		Raw:      raw,
	}
}

// ParseSyslogParts parses raw bytes into syslog LogParts map.
func ParseSyslogParts(raw []byte, srcIP string) format.LogParts {
	parser := (&format.Automatic{}).GetParser(raw)
	if err := parser.Parse(); err == nil {
		parts := parser.Dump()
		if parts == nil {
			parts = make(format.LogParts)
		}
		if srcIP != "" {
			if _, ok := parts["client"]; !ok {
				parts["client"] = srcIP
			}
		}
		if h, _ := parts["hostname"].(string); h == "" {
			if srcIP != "" {
				if h2, _, err := net.SplitHostPort(srcIP); err == nil {
					parts["hostname"] = h2
				} else {
					parts["hostname"] = srcIP
				}
			}
		}
		return parts
	}

	// Fallback for non-RFC lines
	parts := make(format.LogParts)
	parts["client"] = srcIP
	parts["hostname"] = srcIP
	parts["content"] = string(raw)
	parts["facility"] = 1
	parts["severity"] = 6
	parts["timestamp"] = time.Now()
	return parts
}
