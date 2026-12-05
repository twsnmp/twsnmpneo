package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/logreport"
)

type mcpSensorMonitorEnt struct {
	CPU     float64 `json:"cpu"`
	Memory  float64 `json:"memory"`
	Load    float64 `json:"load"`
	Process int64   `json:"process"`
}

type mcpSensorEnt struct {
	Host      string              `json:"host"`
	Type      string              `json:"type"`
	Total     int64               `json:"total"`
	Send      int64               `json:"send"`
	State     string              `json:"state"`
	Monitor   mcpSensorMonitorEnt `json:"monitor"`
	FirstTime string              `json:"first_time"`
	LastTime  string              `json:"last_time"`
}

type mcpGetSensorListParams struct {
	TypeFilter  string `json:"type_filter,omitempty" jsonschema:"Sensor type regex filter (e.g. twWifiScan, twBlueScan, twpcap, twwinlog, twagentneo). If blank, all sensors are returned."`
	StateFilter string `json:"state_filter,omitempty" jsonschema:"state_filter uses a regular expression to specify criteria for sensor state (normal,warn,low,high,unknown)."`
}

type mcpGetReportSummaryParams struct {
	ReportType string `json:"report_type" jsonschema:"Report kind name (e.g. wifiAP, blueDevice, envMonitor, earthEnv, dnsq, winEventID, twAgentAlert, twAgentInfo)."`
	Limit      int    `json:"limit,omitempty" jsonschema:"Maximum number of records to return (1-200, default 50)."`
}

type mcpMACEnt struct {
	MAC       string  `json:"mac"`
	Name      string  `json:"name"`
	IP        string  `json:"ip"`
	Vendor    string  `json:"vendor"`
	Score     float64 `json:"score"`
	Penalty   int64   `json:"penalty"`
	FirstTime string  `json:"first_time"`
	LastTime  string  `json:"last_time"`
}

type mcpIPEnt struct {
	IP        string  `json:"ip"`
	MAC       string  `json:"mac"`
	Name      string  `json:"name"`
	Location  string  `json:"location"`
	Vendor    string  `json:"vendor"`
	Count     int64   `json:"count"`
	Change    int64   `json:"change"`
	Score     float64 `json:"score"`
	Penalty   int64   `json:"penalty"`
	FirstTime string  `json:"first_time"`
	LastTime  string  `json:"last_time"`
}

type mcpWifiAPEnt struct {
	Host      string `json:"host"`
	BSSID     string `json:"bssid"`
	SSID      string `json:"ssid"`
	RSSI      int    `json:"rssi"`
	Channel   string `json:"channel"`
	Vendor    string `json:"vendor"`
	Info      string `json:"info"`
	Count     int    `json:"count"`
	Change    int    `json:"change"`
	FirstTime string `json:"first_time"`
	LastTime  string `json:"last_time"`
}

type mcpBluetoothDeviceEnt struct {
	Host        string `json:"host"`
	Address     string `json:"address"`
	Name        string `json:"name"`
	AddressType string `json:"address_type"`
	RSSI        int    `json:"rssi"`
	Info        string `json:"info"`
	Vendor      string `json:"vendor"`
	Count       int64  `json:"count"`
	FirstTime   string `json:"first_time"`
	LastTime    string `json:"last_time"`
}

type mcpGetBluetoothDeviceListParams struct {
	PublicAddressOnly bool `json:"public_address_only,omitempty" jsonschema:"List only devices with Bluetooth address type Public"`
}

type mcpServerCertificateEnt struct {
	Server             string  `json:"server"`
	Port               int     `json:"port"`
	Subject            string  `json:"subject"`
	Issuer             string  `json:"issuer"`
	SerialNumber       string  `json:"serial_number"`
	Verify             bool    `json:"verify"`
	NotAfter           string  `json:"not_after"`
	NotBefore          string  `json:"not_before"`
	Version            string  `json:"version,omitempty"`
	KeyExchange        string  `json:"key_exchange,omitempty"`
	PQCKex             bool    `json:"pqc_kex,omitempty"`
	SignatureAlgorithm string  `json:"signature_algorithm,omitempty"`
	PQCCert            bool    `json:"pqc_cert,omitempty"`
	PQCStatus          string  `json:"pqc_status,omitempty"`
	Error              string  `json:"error"`
	Score              float64 `json:"score"`
	Penalty            int64   `json:"penalty"`
	FirstTime          string  `json:"first_time"`
	LastTime           string  `json:"last_time"`
}

type mcpResourceMonitorEnt struct {
	Time   string `json:"time"`
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
	Swap   string `json:"swap"`
	Disk   string `json:"disk"`
	Load   string `json:"load"`
}

func (s *MCPServer) registerReportTools(server *mcp.Server) {
	// 1. get_sensor_list
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_sensor_list",
		Description: "Get list of remote monitoring sensors reporting to TWSNMP NEO",
	}, s.getSensorList)

	// 1b. analyze_polling_correlation
	mcp.AddTool(server, &mcp.Tool{
		Name:        "analyze_polling_correlation",
		Description: "Analyze statistical and ML correlation between two pollings using Pearson, Spearman, Kendall, Cross-Correlation (time-lag), Distance Correlation, and tensai ML (MLP, LSTM, kNN regime).",
	}, s.analyzePollingCorrelationTool)

	// 1c. discover_polling_correlations
	mcp.AddTool(server, &mcp.Tool{
		Name:        "discover_polling_correlations",
		Description: "Automatically discover strongly correlated polling pairs across all monitored nodes or relative to a base polling.",
	}, s.discoverPollingCorrelationsTool)

	// 2. get_mac_address_list
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_mac_address_list",
		Description: "Get list of MAC addresses and LAN devices tracked by TWSNMP NEO",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ any) (*mcp.CallToolResult, any, error) {
		if s.store == nil {
			return jsonResult([]mcpMACEnt{})
		}
		arps, _ := s.store.LoadArpTable(ctx)
		nodes, _ := s.store.ListNodes(ctx)
		nodeMap := make(map[string]*datastore.NodeEnt)
		for _, n := range nodes {
			if n.MAC != "" {
				nodeMap[strings.ToLower(n.MAC)] = n
			}
		}

		list := make([]mcpMACEnt, 0)
		for _, a := range arps {
			name := a.IP
			vendor := ""
			normMAC := strings.ToLower(a.MAC)
			if n, ok := nodeMap[normMAC]; ok {
				name = n.Name
				vendor = n.Vendor
			}
			firstTime := formatUnixTimestamp(a.FirstTime, time.RFC3339Nano)
			lastTime := formatUnixTimestamp(a.LastTime, time.RFC3339Nano)
			list = append(list, mcpMACEnt{
				MAC:       a.MAC,
				Name:      name,
				IP:        a.IP,
				Vendor:    vendor,
				FirstTime: firstTime,
				LastTime:  lastTime,
			})
		}
		return jsonResult(list)
	})

	// 3. get_ip_address_list
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_ip_address_list",
		Description: "Get list of IP addresses discovered on the managed network",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ any) (*mcp.CallToolResult, any, error) {
		if s.store == nil {
			return jsonResult([]mcpIPEnt{})
		}
		arps, _ := s.store.LoadArpTable(ctx)
		nodes, _ := s.store.ListNodes(ctx)
		nodeMap := make(map[string]*datastore.NodeEnt)
		for _, n := range nodes {
			nodeMap[n.IP] = n
		}

		list := make([]mcpIPEnt, 0)
		for _, a := range arps {
			name := a.IP
			vendor := ""
			if n, ok := nodeMap[a.IP]; ok {
				name = n.Name
				vendor = n.Vendor
			}
			firstTime := formatUnixTimestamp(a.FirstTime, time.RFC3339Nano)
			lastTime := formatUnixTimestamp(a.LastTime, time.RFC3339Nano)
			list = append(list, mcpIPEnt{
				IP:        a.IP,
				MAC:       a.MAC,
				Name:      name,
				Vendor:    vendor,
				FirstTime: firstTime,
				LastTime:  lastTime,
			})
		}
		return jsonResult(list)
	})

	// 4. get_wifi_ap_list
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_wifi_ap_list",
		Description: "Get list of Wi-Fi access points detected by wireless sensors",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ any) (*mcp.CallToolResult, any, error) {
		if s.store == nil {
			return jsonResult([]mcpWifiAPEnt{})
		}
		rawMap, err := s.store.ListLogReportData(ctx, logreport.KindWifiAP)
		if err != nil {
			return nil, nil, err
		}
		list := make([]mcpWifiAPEnt, 0)
		for _, b := range rawMap {
			var ap logreport.WifiAPEnt
			if err := json.Unmarshal(b, &ap); err == nil {
				rssi := 0
				if len(ap.RSSI) > 0 {
					rssi = ap.RSSI[len(ap.RSSI)-1].Value
				}
				list = append(list, mcpWifiAPEnt{
					Host:      ap.Host,
					BSSID:     ap.BSSID,
					SSID:      ap.SSID,
					Channel:   ap.Channel,
					Vendor:    ap.Vendor,
					Info:      ap.Info,
					RSSI:      rssi,
					Count:     ap.Count,
					Change:    ap.Change,
					FirstTime: time.Unix(0, ap.FirstTime).Format(time.RFC3339Nano),
					LastTime:  time.Unix(0, ap.LastTime).Format(time.RFC3339Nano),
				})
			}
		}
		return jsonResult(list)
	})

	// 5. get_bluetooth_device_list
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_bluetooth_device_list",
		Description: "Get list of Bluetooth devices detected by BLE scan sensors",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args mcpGetBluetoothDeviceListParams) (*mcp.CallToolResult, any, error) {
		if s.store == nil {
			return jsonResult([]mcpBluetoothDeviceEnt{})
		}
		rawMap, err := s.store.ListLogReportData(ctx, logreport.KindBlueDevice)
		if err != nil {
			return nil, nil, err
		}
		list := make([]mcpBluetoothDeviceEnt, 0)
		for _, b := range rawMap {
			var dev logreport.BlueDeviceEnt
			if err := json.Unmarshal(b, &dev); err == nil {
				if args.PublicAddressOnly && !strings.Contains(dev.AddressType, "Public") {
					continue
				}
				rssi := 0
				if len(dev.RSSI) > 0 {
					rssi = dev.RSSI[len(dev.RSSI)-1].Value
				}
				list = append(list, mcpBluetoothDeviceEnt{
					Host:        dev.Host,
					Address:     dev.Address,
					Name:        dev.Name,
					AddressType: dev.AddressType,
					RSSI:        rssi,
					Info:        dev.Info,
					Vendor:      dev.Vendor,
					Count:       int64(dev.Count),
					FirstTime:   time.Unix(0, dev.FirstTime).Format(time.RFC3339Nano),
					LastTime:    time.Unix(0, dev.LastTime).Format(time.RFC3339Nano),
				})
			}
		}
		return jsonResult(list)
	})

	// 6. get_server_certificate_list
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_server_certificate_list",
		Description: "Get list of TLS/SSL server certificates and validity periods",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ any) (*mcp.CallToolResult, any, error) {
		if s.store == nil {
			return jsonResult([]mcpServerCertificateEnt{})
		}
		certs, err := s.store.ListCertMonitors(ctx)
		if err != nil {
			return nil, nil, err
		}
		list := make([]mcpServerCertificateEnt, 0)
		for _, c := range certs {
			nb := ""
			na := ""
			if c.NotBefore > 0 {
				nb = time.Unix(c.NotBefore, 0).Format(time.RFC3339)
			}
			if c.NotAfter > 0 {
				na = time.Unix(c.NotAfter, 0).Format(time.RFC3339)
			}
			list = append(list, mcpServerCertificateEnt{
				Server:             c.Target,
				Port:               c.Port,
				Subject:            c.Subject,
				Issuer:             c.Issuer,
				SerialNumber:       c.SerialNumber,
				Verify:             c.Verify,
				NotBefore:          nb,
				NotAfter:           na,
				Version:            c.Version,
				KeyExchange:        c.KeyExchange,
				PQCKex:             c.PQCKex,
				SignatureAlgorithm: c.SignatureAlgorithm,
				PQCCert:            c.PQCCert,
				PQCStatus:          c.PQCStatus,
				Error:              c.Error,
			})
		}
		return jsonResult(list)
	})

	// 7. get_resource_monitor_list
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_resource_monitor_list",
		Description: "Get historical system resource metrics (CPU, Memory, Swap, Disk, Load)",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ any) (*mcp.CallToolResult, any, error) {
		list := make([]mcpResourceMonitorEnt, 0)
		if s.monitor != nil {
			history := s.monitor.GetData()
			skip := 1
			if len(history) > 120 {
				skip = len(history) / 60
			}
			for i, m := range history {
				if i%skip != 0 {
					continue
				}
				list = append(list, mcpResourceMonitorEnt{
					Time:   formatUnixTimestamp(m.Time, time.RFC3339),
					CPU:    fmt.Sprintf("%.02f%%", m.CPU),
					Memory: fmt.Sprintf("%.02f%%", m.Mem),
					Swap:   fmt.Sprintf("%.02f%%", m.Swap),
					Disk:   fmt.Sprintf("%.02f%%", m.Disk),
					Load:   fmt.Sprintf("%.02f", m.Load),
				})
			}
		}
		return jsonResult(list)
	})

	// 8. get_report_summary
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_report_summary",
		Description: "Get report summary (wifiAP, blueDevice, envMonitor, earthEnv, dnsq, winEventID, twAgentAlert, twAgentInfo, etc.) from TWSNMP NEO",
	}, s.getReportSummary)
}

func (s *MCPServer) getSensorList(ctx context.Context, req *mcp.CallToolRequest, args mcpGetSensorListParams) (*mcp.CallToolResult, any, error) {
	if s.store == nil {
		return jsonResult([]mcpSensorEnt{})
	}
	sensors, err := s.store.ListSensors(ctx)
	if err != nil {
		return nil, nil, err
	}
	typeFilter := makeRegexFilter(args.TypeFilter)
	stateFilter := makeRegexFilter(args.StateFilter)
	list := make([]mcpSensorEnt, 0)
	for _, sn := range sensors {
		if sn.Ignore {
			continue
		}
		if typeFilter != nil && !typeFilter.MatchString(sn.Type) {
			continue
		}
		if stateFilter != nil && !stateFilter.MatchString(sn.State) {
			continue
		}
		mon := mcpSensorMonitorEnt{}
		if len(sn.Monitors) > 0 {
			last := sn.Monitors[len(sn.Monitors)-1]
			mon.CPU = last.CPU
			mon.Memory = last.Mem
			mon.Load = last.Load
			mon.Process = last.Process
		}
		list = append(list, mcpSensorEnt{
			Host:      sn.Host,
			Type:      sn.Type,
			Total:     sn.Total,
			Send:      sn.Send,
			State:     sn.State,
			Monitor:   mon,
			FirstTime: time.Unix(0, sn.FirstTime).Format(time.RFC3339Nano),
			LastTime:  time.Unix(0, sn.LastTime).Format(time.RFC3339Nano),
		})
	}
	return jsonResult(list)
}

func (s *MCPServer) getReportSummary(ctx context.Context, req *mcp.CallToolRequest, args mcpGetReportSummaryParams) (*mcp.CallToolResult, any, error) {
	if s.store == nil {
		return jsonResult([]any{})
	}
	if args.ReportType == "" {
		return textResult("report_type is required (e.g. wifiAP, blueDevice, envMonitor, dnsq, winEventID, twAgentAlert, twAgentInfo)"), nil, nil
	}
	limit := args.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rawMap, err := s.store.ListLogReportData(ctx, args.ReportType)
	if err != nil {
		return textResult(fmt.Sprintf("failed to get report data: %v", err)), nil, nil
	}
	list := make([]any, 0, limit)
	count := 0
	for _, b := range rawMap {
		var obj any
		if err := json.Unmarshal(b, &obj); err == nil {
			list = append(list, obj)
			count++
			if count >= limit {
				break
			}
		}
	}
	return jsonResult(list)
}

type mcpAnalyzeCorrelationParams struct {
	PollingID1   string   `json:"polling_id_1" jsonschema:"First polling ID"`
	PollingID2   string   `json:"polling_id_2" jsonschema:"Second polling ID"`
	Vars1        []string `json:"vars_1,omitempty" jsonschema:"Optional variable names from first polling"`
	Vars2        []string `json:"vars_2,omitempty" jsonschema:"Optional variable names from second polling"`
	Hours        int      `json:"hours,omitempty" jsonschema:"Lookback window in hours (default 24)"`
	BucketSec    int      `json:"bucket_sec,omitempty" jsonschema:"Time-bucket width in seconds (0 = auto)"`
	Algorithm    string   `json:"algorithm,omitempty" jsonschema:"Correlation algorithm: pearson, spearman, kendall, crosscorr, dcor, mlp, lstm, or knn (default pearson)"`
	MaxLag       int      `json:"max_lag,omitempty" jsonschema:"Maximum lag in buckets for crosscorr (default 12)"`
	IncludeState bool     `json:"include_state,omitempty" jsonschema:"Include polling state changes (normal=1, unknown=0.5, else=0)"`
}

type mcpDiscoverCorrelationsParams struct {
	BasePollingID string  `json:"base_polling_id,omitempty" jsonschema:"Optional base polling ID (empty = all pairs)"`
	Hours         int     `json:"hours,omitempty" jsonschema:"Lookback window in hours (default 24)"`
	BucketSec     int     `json:"bucket_sec,omitempty" jsonschema:"Time-bucket width in seconds (0 = auto)"`
	Algorithm     string  `json:"algorithm,omitempty" jsonschema:"Correlation algorithm: pearson, spearman, kendall, crosscorr, dcor, mlp, or knn (default pearson)"`
	MaxLag        int     `json:"max_lag,omitempty" jsonschema:"Maximum lag in buckets for crosscorr (default 6)"`
	MinAbsScore   float64 `json:"min_abs_score,omitempty" jsonschema:"Minimum absolute correlation score (default 0.5)"`
	MinSamples    int     `json:"min_samples,omitempty" jsonschema:"Minimum aligned samples (default 10)"`
	CrossNodeOnly bool    `json:"cross_node_only,omitempty" jsonschema:"Only report pairs across different nodes"`
	IncludeState  bool    `json:"include_state,omitempty" jsonschema:"Include polling state changes"`
	Limit         int     `json:"limit,omitempty" jsonschema:"Maximum pairs to return (default 30)"`
}

func (s *MCPServer) analyzePollingCorrelationTool(ctx context.Context, req *mcp.CallToolRequest, args mcpAnalyzeCorrelationParams) (*mcp.CallToolResult, any, error) {
	if s.store == nil || s.logStore == nil {
		return textResult("datastore or log store is not initialized"), nil, nil
	}
	if args.PollingID1 == "" || args.PollingID2 == "" {
		return textResult("polling_id_1 and polling_id_2 are required"), nil, nil
	}
	now := time.Now().Unix()
	hours := args.Hours
	if hours <= 0 {
		hours = 24
	}
	res := AnalyzePollingCorrelation(ctx, s.store, s.logStore, CorrelationPairReq{
		PollingID1:   args.PollingID1,
		PollingID2:   args.PollingID2,
		Vars1:        args.Vars1,
		Vars2:        args.Vars2,
		StartTime:    now - int64(hours)*3600,
		EndTime:      now,
		BucketSec:    args.BucketSec,
		Algorithm:    args.Algorithm,
		MaxLag:       args.MaxLag,
		IncludeState: args.IncludeState,
	})
	// Trim raw time series arrays so LLM context stays compact
	res.Series = nil
	res.NormSeries = nil
	return jsonResult(res)
}

func (s *MCPServer) discoverPollingCorrelationsTool(ctx context.Context, req *mcp.CallToolRequest, args mcpDiscoverCorrelationsParams) (*mcp.CallToolResult, any, error) {
	if s.store == nil || s.logStore == nil {
		return textResult("datastore or log store is not initialized"), nil, nil
	}
	now := time.Now().Unix()
	hours := args.Hours
	if hours <= 0 {
		hours = 24
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 30
	}
	res := DiscoverPollingCorrelations(ctx, s.store, s.logStore, CorrelationDiscoverReq{
		BasePollingID: args.BasePollingID,
		StartTime:     now - int64(hours)*3600,
		EndTime:       now,
		BucketSec:     args.BucketSec,
		Algorithm:     args.Algorithm,
		MaxLag:        args.MaxLag,
		MinAbsScore:   args.MinAbsScore,
		MinSamples:    args.MinSamples,
		CrossNodeOnly: args.CrossNodeOnly,
		IncludeState:  args.IncludeState,
		Limit:         limit,
	})
	return jsonResult(res)
}
