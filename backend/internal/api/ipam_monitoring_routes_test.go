package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/api"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

func TestManagedIPAMAndDeviceMonitoringRoutes(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := bbolt.New(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("failed to open bbolt: %v", err)
	}
	defer store.Close()

	srv, err := api.NewServer(api.Config{
		Store:   store,
		DataDir: tmpDir,
	})
	if err != nil {
		t.Fatalf("api.NewServer: %v", err)
	}
	e := newAuthedEcho(t, srv)

	// 1. Create subnet
	req := httptest.NewRequest(http.MethodPost, "/api/ipam/subnets", bytes.NewBufferString(`{
		"cidr": "10.10.20.0/24",
		"name": "Corp-WiFi",
		"vlan_id": 20,
		"gateway": "10.10.20.1",
		"alert_threshold": 80
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("create subnet failed: %d %s", rec.Code, rec.Body.String())
	}
	var sub datastore.IPAMSubnetEnt
	if err := json.Unmarshal(rec.Body.Bytes(), &sub); err != nil {
		t.Fatalf("unmarshal subnet: %v", err)
	}

	// 2. Request next available IP (should skip gateway 10.10.20.1 -> return 10.10.20.2)
	req = httptest.NewRequest(http.MethodPost, "/api/ipam/subnets/"+sub.ID+"/request-ip", bytes.NewBufferString(`{
		"hostname": "ap-floor1",
		"mac": "00:11:22:33:44:55",
		"owner": "netops"
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("request-ip failed: %d %s", rec.Code, rec.Body.String())
	}
	var alloc datastore.IPAMAddressEnt
	_ = json.Unmarshal(rec.Body.Bytes(), &alloc)
	if alloc.IP != "10.10.20.2" {
		t.Fatalf("expected 10.10.20.2, got %s", alloc.IP)
	}

	// 3. Export CSV
	req = httptest.NewRequest(http.MethodGet, "/api/ipam/export", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "10.10.20.2") {
		t.Fatalf("export CSV unexpected: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Import CSV (auto-creates new IPv6 subnet)
	csvBody := "subnet_name,subnet_cidr,ip_address,status,hostname,mac,owner,description\n" +
		"Edge-v6,fd00:10::/64,fd00:10::10,static,edge-gw,aa:bb:cc:dd:ee:ff,netops,IPv6 GW\n"
	req = httptest.NewRequest(http.MethodPost, "/api/ipam/import", bytes.NewBufferString(csvBody))
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"created_subnets":1`) {
		t.Fatalf("import CSV unexpected: %d %s", rec.Code, rec.Body.String())
	}

	// 5. NetJSON DeviceMonitoring ingestion
	monBody := `{
		"type": "DeviceMonitoring",
		"general": {"hostname": "branch-openwrt-01", "uptime": 3600},
		"resources": {
			"cpus": 2,
			"load": [0.5, 0.4, 0.3],
			"memory": {"total": 1000, "available": 600}
		},
		"interfaces": [
			{
				"name": "wlan0",
				"type": "wireless",
				"up": true,
				"wireless": {"ssid": "CorpWiFi", "channel": 36, "clients": [{"mac": "11:22:33:44:55:66"}, {"mac": "aa:bb:cc:dd:ee:01"}]}
			},
			{
				"name": "wwan0",
				"type": "mobile",
				"up": true,
				"mobile": {"operator_name": "NTT DOCOMO", "technology": "5G", "rsrp": -118, "sinr": 8}
			}
		]
	}`
	req = httptest.NewRequest(http.MethodPost, "/api/monitoring/netjson", bytes.NewBufferString(monBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("device monitoring failed: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"wifi_clients":2`) || !strings.Contains(rec.Body.String(), `"mobile_interfaces":1`) {
		t.Fatalf("unexpected device monitoring response: %s", rec.Body.String())
	}
}
