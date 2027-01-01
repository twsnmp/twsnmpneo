package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/ai"
	"github.com/twsnmp/twsnmpneo/backend/internal/api"
	"github.com/twsnmp/twsnmpneo/backend/internal/certmgr"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/parquet"
	"github.com/twsnmp/twsnmpneo/backend/internal/polling"
	"github.com/twsnmp/twsnmpneo/backend/internal/updater"
)

func setupTestAPIEnv(t *testing.T) (datastore.DataStore, *parquet.Store, *ai.MCPServer, func()) {
	t.Helper()
	dir, err := os.MkdirTemp("", "twsnmpneo-api-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}

	bStore, err := bbolt.New(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("create bbolt store: %v", err)
	}

	pqStore, err := parquet.New(parquet.Config{
		Dir:            filepath.Join(dir, "logs"),
		BufferSize:     2,
		BufferInterval: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("create parquet store: %v", err)
	}

	mcpSvr := ai.NewMCPServer(ai.MCPConfig{
		Store:    bStore,
		LogStore: pqStore,
		Version:  "v0.1.0-api-test",
	})

	cleanup := func() {
		_ = bStore.Close()
		_ = pqStore.Close()
		_ = os.RemoveAll(dir)
	}
	return bStore, pqStore, mcpSvr, cleanup
}

type authedHandler struct {
	handler http.Handler
	token   string
}

func (a *authedHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if a.token != "" && r.Header.Get("Authorization") == "" && !strings.HasPrefix(r.URL.Path, "/api/login") {
		r.Header.Set("Authorization", "Bearer "+a.token)
	}
	a.handler.ServeHTTP(w, r)
}

func newAuthedEcho(t *testing.T, srv *api.Server) http.Handler {
	t.Helper()
	e := srv.GetEcho()
	loginReq := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"user":"twsnmp","password":"twsnmp"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, loginReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("test login failed: %d, body: %s", rec.Code, rec.Body.String())
	}
	var res struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	return &authedHandler{
		handler: e,
		token:   res.Token,
	}
}

func TestAPIServer_Endpoints(t *testing.T) {
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()

	srv, err := api.NewServer(api.Config{
		Port:      9099,
		Debug:     true,
		Version:   "v0.1.0-test",
		Store:     bStore,
		LogStore:  pqStore,
		MCPServer: mcpSvr,
	})
	if err != nil {
		t.Fatalf("create api server failed: %v", err)
	}

	e := newAuthedEcho(t, srv)


	// 1. GET /api/health
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("health returned status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "v0.1.0-test") {
		t.Errorf("expected version in health response: %s", rec.Body.String())
	}

	// 2. Nodes CRUD: POST, GET, GET/:id, DELETE/:id
	nodePayload := `{"id":"n-api-1","name":"Core Router","ip":"192.168.1.1","state":"normal"}`
	req = httptest.NewRequest(http.MethodPost, "/api/nodes", strings.NewReader(nodePayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("post node returned %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/nodes", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Core Router") {
		t.Errorf("get nodes failed: code %d, body: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/nodes/n-api-1", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "192.168.1.1") {
		t.Errorf("get node by id failed: code %d, body: %s", rec.Code, rec.Body.String())
	}

	// Test: moving a node must NOT generate an event log
	logs, _ := bStore.QueryEventLogs(context.Background(), datastore.EventLogFilter{NodeID: "n-api-1"})
	initialCount := len(logs)
	if initialCount == 0 {
		t.Errorf("expected event log for newly added node, got 0")
	}

	// Move node by updating only X and Y coordinates via POST /api/nodes
	movePayload := `{"id":"n-api-1","name":"Core Router","ip":"192.168.1.1","state":"normal","X":500,"Y":600}`
	req = httptest.NewRequest(http.MethodPost, "/api/nodes", strings.NewReader(movePayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("moving node returned %d: %s", rec.Code, rec.Body.String())
	}
	logsAfterMove, _ := bStore.QueryEventLogs(context.Background(), datastore.EventLogFilter{NodeID: "n-api-1"})
	if len(logsAfterMove) != initialCount {
		t.Errorf("expected no new event log when moving node, before: %d, after: %d", initialCount, len(logsAfterMove))
	}

	// Move node via POST /api/nodes/positions
	posPayload := `[{"ID":"n-api-1","X":700,"Y":800}]`
	req = httptest.NewRequest(http.MethodPost, "/api/nodes/positions", strings.NewReader(posPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("posting positions returned %d: %s", rec.Code, rec.Body.String())
	}
	logsAfterBatchMove, _ := bStore.QueryEventLogs(context.Background(), datastore.EventLogFilter{NodeID: "n-api-1"})
	if len(logsAfterBatchMove) != initialCount {
		t.Errorf("expected no new event log when moving node via positions, before: %d, after: %d", initialCount, len(logsAfterBatchMove))
	}

	// Updating node property (e.g. Descr) SHOULD output an event log
	editPayload := `{"id":"n-api-1","name":"Core Router","ip":"192.168.1.1","descr":"Updated Description","X":700,"Y":800}`
	req = httptest.NewRequest(http.MethodPost, "/api/nodes", strings.NewReader(editPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("updating node property returned %d: %s", rec.Code, rec.Body.String())
	}
	logsAfterEdit, _ := bStore.QueryEventLogs(context.Background(), datastore.EventLogFilter{NodeID: "n-api-1"})
	if len(logsAfterEdit) != initialCount+1 {
		t.Errorf("expected 1 new event log when updating node properties, before: %d, after: %d", initialCount, len(logsAfterEdit))
	}

	// 2.5 Test node creation with addr_mode="host" and no auto-created ping
	hostNodePayload := `{"id":"n-host-1","name":"localhost","addr_mode":"host"}`
	req = httptest.NewRequest(http.MethodPost, "/api/nodes", strings.NewReader(hostNodePayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("post host node returned %d: %s", rec.Code, rec.Body.String())
	}
	var createdHostNode datastore.NodeEnt
	if err := json.Unmarshal(rec.Body.Bytes(), &createdHostNode); err != nil {
		t.Fatalf("unmarshal created host node: %v", err)
	}
	if createdHostNode.IP == "" {
		t.Errorf("expected localhost to resolve to IP, got empty")
	}
	if createdHostNode.State != "unknown" {
		t.Errorf("expected new node without explicit state to default to unknown, got %q", createdHostNode.State)
	}
	// Verify no automatic ping was created
	allPolls, _ := bStore.ListPollings(context.Background())
	for _, p := range allPolls {
		if p.NodeID == "n-host-1" {
			t.Errorf("expected no auto-created polling for node n-host-1, but found %s", p.Name)
		}
	}


	// 3. Pollings CRUD: POST, GET, DELETE/:id
	pollPayload := `{"ID":"p-api-1","NodeID":"n-api-1","Name":"Ping Check","Type":"ping","Mode":"smoke","Params":"count=5,size=128","Filter":"filter","Extractor":"extractor","Script":"loss < 100","Level":"warn","PollInt":45,"Timeout":2,"Retry":3,"LogMode":2,"FailAction":"failure action","RepairAction":"repair action","AIMode":"zscore","VectorCols":"rtt,loss","MqttURL":"tcp://localhost:1883","MqttTopic":"polling","MqttCols":"state,rtt","State":"normal"}`
	req = httptest.NewRequest(http.MethodPost, "/api/pollings", strings.NewReader(pollPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("post polling returned %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/pollings", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Ping Check") ||
		!strings.Contains(rec.Body.String(), `"Mode":"smoke"`) ||
		!strings.Contains(rec.Body.String(), `"Params":"count=5,size=128"`) ||
		!strings.Contains(rec.Body.String(), `"Filter":"filter"`) ||
		!strings.Contains(rec.Body.String(), `"Extractor":"extractor"`) ||
		!strings.Contains(rec.Body.String(), `"Script":"loss \u003c 100"`) ||
		!strings.Contains(rec.Body.String(), `"Level":"warn"`) ||
		!strings.Contains(rec.Body.String(), `"PollInt":45`) ||
		!strings.Contains(rec.Body.String(), `"Timeout":2`) ||
		!strings.Contains(rec.Body.String(), `"Retry":3`) ||
		!strings.Contains(rec.Body.String(), `"LogMode":2`) ||
		!strings.Contains(rec.Body.String(), `"FailAction":"failure action"`) ||
		!strings.Contains(rec.Body.String(), `"RepairAction":"repair action"`) ||
		!strings.Contains(rec.Body.String(), `"AIMode":"zscore"`) ||
		!strings.Contains(rec.Body.String(), `"VectorCols":"rtt,loss"`) ||
		!strings.Contains(rec.Body.String(), `"MqttURL":"tcp://localhost:1883"`) ||
		!strings.Contains(rec.Body.String(), `"MqttTopic":"polling"`) ||
		!strings.Contains(rec.Body.String(), `"MqttCols":"state,rtt"`) {
		t.Errorf("get pollings failed: code %d", rec.Code)
	}

	// 4. Lines: POST, GET
	linePayload := `{"id":"l-api-1","node_id1":"n-api-1","node_id2":"n-api-2","state":"normal"}`
	req = httptest.NewRequest(http.MethodPost, "/api/lines", strings.NewReader(linePayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("post line returned %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/lines", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "l-api-1") {
		t.Errorf("get lines failed: code %d", rec.Code)
	}

	// 5. Networks: POST, GET
	netPayload := `{"id":"net-api-1","name":"LAN 1","ip":"192.168.1.0/24"}`
	req = httptest.NewRequest(http.MethodPost, "/api/networks", strings.NewReader(netPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("post network returned %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/networks", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "LAN 1") {
		t.Errorf("get networks failed: code %d", rec.Code)
	}

	// 5.1 Networks: POST managed network with empty name and valid IP triggers SNMP fetch & name fallback
	autoNetPayload := `{"name":"","ip":"192.0.2.10","snmp_mode":"v2c","community":"public","unmanaged":false,"ports":[]}`
	req = httptest.NewRequest(http.MethodPost, "/api/networks", strings.NewReader(autoNetPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("post auto-fetch network returned %d: %s", rec.Code, rec.Body.String())
	}
	var autoNet datastore.NetworkEnt
	if err := json.Unmarshal(rec.Body.Bytes(), &autoNet); err != nil {
		t.Fatalf("unmarshal auto-fetch network failed: %v", err)
	}
	if autoNet.Name != "192.0.2.10" {
		t.Errorf("expected fallback name '192.0.2.10', got %q", autoNet.Name)
	}
	if autoNet.Error == "" {
		t.Errorf("expected SNMP error to be recorded for unreachable managed network")
	}

	// 5.5 DrawItems: POST, GET, COPY, DELETE
	itemPayload := `{"id":"di-test-1","type":11,"text":"KPI Metric","x":150,"y":220,"w":220,"h":84,"color":"#00d2ffff"}`
	req = httptest.NewRequest(http.MethodPost, "/api/drawitems", strings.NewReader(itemPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("post drawitem returned %d", rec.Code)
	}

	// Test Copy: POST /api/drawitems/di-test-1/copy
	req = httptest.NewRequest(http.MethodPost, "/api/drawitems/di-test-1/copy", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("copy drawitem returned %d: %s", rec.Code, rec.Body.String())
	}
	var copiedItem datastore.DrawItemEnt
	if err := json.Unmarshal(rec.Body.Bytes(), &copiedItem); err != nil {
		t.Fatalf("unmarshal copied item failed: %v", err)
	}
	if copiedItem.ID == "di-test-1" || copiedItem.ID == "" {
		t.Errorf("expected new ID for copied item, got %s", copiedItem.ID)
	}
	if copiedItem.X != 250 || copiedItem.Y != 220 {
		t.Errorf("expected copied coords (250, 220), got (%d, %d)", copiedItem.X, copiedItem.Y)
	}
	if copiedItem.Text != "KPI Metric" || copiedItem.Type != 11 {
		t.Errorf("expected preserved text and type, got text=%s type=%d", copiedItem.Text, copiedItem.Type)
	}

	// Verify both items present in GET /api/drawitems
	req = httptest.NewRequest(http.MethodGet, "/api/drawitems", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), copiedItem.ID) {
		t.Errorf("expected copied item in list, got %s", rec.Body.String())
	}

	// Delete copied item
	req = httptest.NewRequest(http.MethodDelete, "/api/drawitems/"+copiedItem.ID, nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("delete drawitem returned %d", rec.Code)
	}

	// 6. Map Conf: GET, POST
	confPayload := `{"MapName":"Test Network Map","LLMProvider":"local","LLMModel":"tensai-1","EnableMCP":true}`
	req = httptest.NewRequest(http.MethodPost, "/api/map/conf", strings.NewReader(confPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("post map conf returned %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/map/conf", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Test Network Map") {
		t.Errorf("get map conf failed: code %d", rec.Code)
	}

	// 6b. Loc Conf (GIS Map): GET, POST
	locPayload := `{"Style":"https://tile.openstreetmap.jp/styles/osm-bright-ja/style.json","Center":"139.75,35.68","Zoom":12,"IconSize":32}`
	req = httptest.NewRequest(http.MethodPost, "/api/conf/loc", strings.NewReader(locPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("post loc conf returned %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/conf/loc", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "osm-bright-ja") {
		t.Errorf("get loc conf failed: code %d", rec.Code)
	}

	// 7. Event Logs & Parquet Query
	_ = bStore.AddEventLog(context.Background(), &datastore.EventLogEnt{
		Time:  time.Now().UnixNano(),
		Type:  "system",
		Level: "info",
		Event: "Server Started",
	})
	req = httptest.NewRequest(http.MethodGet, "/api/logs/events?level=info&limit=100", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Server Started") {
		t.Errorf("get event logs failed: code %d", rec.Code)
	}

	_ = pqStore.WriteLog(&parquet.ParquetLogRecord{
		Time: time.Now().UnixNano(),
		Type: "syslog",
		Src:  "192.168.1.1",
		Log:  `{"msg":"interface up"}`,
	})
	_ = pqStore.Flush()

	req = httptest.NewRequest(http.MethodGet, "/api/logs/query?type=syslog&limit=50", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "interface up") {
		t.Errorf("query logs failed: code %d, body: %s", rec.Code, rec.Body.String())
	}

	// Test DELETE /api/logs/events
	delEvReq := httptest.NewRequest(http.MethodDelete, "/api/logs/events", nil)
	delEvRec := httptest.NewRecorder()
	e.ServeHTTP(delEvRec, delEvReq)
	if delEvRec.Code != http.StatusOK {
		t.Errorf("delete event logs returned %d", delEvRec.Code)
	}

	// Test DELETE /api/logs/query?type=syslog
	delPqReq := httptest.NewRequest(http.MethodDelete, "/api/logs/query?type=syslog", nil)
	delPqRec := httptest.NewRecorder()
	e.ServeHTTP(delPqRec, delPqReq)
	if delPqRec.Code != http.StatusOK {
		t.Errorf("delete parquet logs returned %d", delPqRec.Code)
	}

	// 8. AI Ask & Diagnose (using local tensai provider configured above without model file)
	askPayload := `{"prompt":"Check link status","system":"system instructions"}`
	req = httptest.NewRequest(http.MethodPost, "/api/ai/ask", strings.NewReader(askPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "local model not found") {
		t.Errorf("ai ask failed: code %d, body: %s", rec.Code, rec.Body.String())
	}

	diagPayload := `{"alert_event":"High Memory Usage","node_context":"Router 10.0.0.1"}`
	req = httptest.NewRequest(http.MethodPost, "/api/ai/diagnose", strings.NewReader(diagPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "local model not found") {
		t.Errorf("ai diagnose failed: code %d, body: %s", rec.Code, rec.Body.String())
	}

	// 8b. AI Anomaly Report Endpoints
	req = httptest.NewRequest(http.MethodGet, "/api/ai/list", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("ai list failed: code %d, body: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/ai/result/p-api-1", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("ai result failed: code %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/ai/result/p-api-1", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("ai delete result failed: code %d", rec.Code)
	}

	// 9. MCP Endpoint
	req = httptest.NewRequest(http.MethodGet, "/api/mcp", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("mcp endpoint returned %d", rec.Code)
	}

	// 10. Delete Polling and Node
	req = httptest.NewRequest(http.MethodDelete, "/api/pollings/p-api-1", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("delete polling returned %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/nodes/n-api-1", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("delete node returned %d", rec.Code)
	}

	// 11. Not found and bad requests
	req = httptest.NewRequest(http.MethodGet, "/api/nodes/non-existent-id", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for non existent node, got %d", rec.Code)
	}

	badReqs := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/nodes"},
		{http.MethodPost, "/api/pollings"},
		{http.MethodPost, "/api/lines"},
		{http.MethodPost, "/api/networks"},
		{http.MethodPost, "/api/map/conf"},
		{http.MethodPost, "/api/ai/ask"},
		{http.MethodPost, "/api/ai/diagnose"},
	}
	for _, br := range badReqs {
		r := httptest.NewRequest(br.method, br.path, strings.NewReader(`{invalid json`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for %s %s, got %d", br.method, br.path, w.Code)
		}
	}

	// 12. Static file / SPA routing
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	// Could be 200 or 404 depending on whether static assets are present
	if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
		t.Errorf("unexpected status for root path: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/dashboard/map", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
		t.Errorf("unexpected status for SPA path: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/pki/not-registered", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Errorf("unexpected response for unknown API path: status=%d content-type=%q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// 10. Test GeoIP endpoints
	req = httptest.NewRequest(http.MethodDelete, "/api/conf/geoip", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for DELETE /api/conf/geoip, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/map/conf", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for GET /api/map/conf, got %d", rec.Code)
	}

	// 11. Test ARP endpoints (GET, DELETE single, DELETE all)
	_ = bStore.SaveArpTable(context.Background(), []*datastore.ArpEnt{
		{IP: "192.168.1.100", MAC: "00:11:22:33:44:55"},
		{IP: "192.168.1.101", MAC: "00:11:22:33:44:66"},
	})
	req = httptest.NewRequest(http.MethodGet, "/api/arp", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for GET /api/arp, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/arp?ip=192.168.1.100", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for DELETE /api/arp?ip=..., got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/arp?all=true", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for DELETE /api/arp?all=true, got %d", rec.Code)
	}
}

func TestAPIServer_StartShutdown(t *testing.T) {
	srv, err := api.NewServer(api.Config{
		Port:    19098,
		Version: "v0.1.0-test",
	})
	if err != nil {
		t.Fatalf("new server failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Start(ctx)
	}()

	// Wait briefly for server to bind
	time.Sleep(100 * time.Millisecond)

	// Cancel context to trigger shutdown
	cancel()

	select {
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			t.Fatalf("unexpected shutdown error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server shutdown timed out")
	}
}

func TestAPIServer_OTelEndpoints(t *testing.T) {
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()

	srv, err := api.NewServer(api.Config{
		Port:      9099,
		Version:   "v0.1.0-api-test",
		Store:     bStore,
		LogStore:  pqStore,
		MCPServer: mcpSvr,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	e := newAuthedEcho(t, srv)
	ctx := context.Background()

	// Pre-populate metric and trace
	_ = bStore.SaveOTelMetric(ctx, &datastore.OTelMetricEnt{
		Host:    "host-1",
		Service: "order-service",
		Scope:   "orders",
		Name:    "order.count",
		Type:    "Sum",
		Count:   10,
		DataPoints: []*datastore.OTelMetricDataPointEnt{
			{Time: time.Now().UnixNano(), Sum: 100},
		},
	})
	_ = bStore.SaveOTelTraces(ctx, []*datastore.OTelTraceEnt{
		{
			Bucket:  "2026-09-23T10:00",
			TraceID: "trace-12345",
			Start:   time.Now().UnixNano(),
			End:     time.Now().UnixNano() + 1000000,
			Dur:     0.001,
			Spans: []datastore.OTelTraceSpanEnt{
				{
					SpanID:  "span-1",
					Host:    "host-1",
					Service: "order-service",
					Name:    "process-order",
				},
			},
		},
	})

	// Test GET /api/otel/metrics
	req := httptest.NewRequest(http.MethodGet, "/api/otel/metrics", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "order.count") {
		t.Errorf("GET /api/otel/metrics failed: code %d, body %s", rec.Code, rec.Body.String())
	}

	// Test GET /api/otel/metrics/detail
	req = httptest.NewRequest(http.MethodGet, "/api/otel/metrics/detail?host=host-1&service=order-service&scope=orders&name=order.count", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "order.count") {
		t.Errorf("GET /api/otel/metrics/detail failed: code %d, body %s", rec.Code, rec.Body.String())
	}

	// Test GET /api/otel/traces/buckets
	req = httptest.NewRequest(http.MethodGet, "/api/otel/traces/buckets", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "2026-09-23T10:00") {
		t.Errorf("GET /api/otel/traces/buckets failed: code %d, body %s", rec.Code, rec.Body.String())
	}

	// Test GET /api/otel/traces
	req = httptest.NewRequest(http.MethodGet, "/api/otel/traces?bucket=2026-09-23T10:00", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "trace-12345") {
		t.Errorf("GET /api/otel/traces failed: code %d, body %s", rec.Code, rec.Body.String())
	}

	// Test GET /api/otel/traces/detail
	req = httptest.NewRequest(http.MethodGet, "/api/otel/traces/detail?bucket=2026-09-23T10:00&traceId=trace-12345", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "trace-12345") {
		t.Errorf("GET /api/otel/traces/detail failed: code %d, body %s", rec.Code, rec.Body.String())
	}

	// Test POST /api/otel/traces/dag
	req = httptest.NewRequest(http.MethodPost, "/api/otel/traces/dag", strings.NewReader(`{"buckets":["2026-09-23T10:00"]}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "order-service") {
		t.Errorf("POST /api/otel/traces/dag failed: code %d, body %s", rec.Code, rec.Body.String())
	}

	// Test DELETE /api/otel/all
	req = httptest.NewRequest(http.MethodDelete, "/api/otel/all", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("DELETE /api/otel/all failed: code %d", rec.Code)
	}
}

func TestAPIServer_MqttEndpoints(t *testing.T) {
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()
	ctx := context.Background()

	// Seed MQTT stat and log
	stat := &datastore.MqttStatEnt{
		ID:       "stat-api-1",
		ClientID: "test-client",
		Topic:    "devices/temp",
		Remote:   "192.168.1.100",
		Count:    10,
		Bytes:    2048,
		First:    time.Now().UnixNano(),
		Last:     time.Now().UnixNano(),
		Value:    "25.2",
	}
	_ = bStore.SaveMqttStat(ctx, stat)

	_ = pqStore.WriteLog(&parquet.ParquetLogRecord{
		Time: time.Now().UnixNano(),
		Type: "mqtt",
		Src:  "192.168.1.100",
		Log:  `{"topic":"devices/temp","clientID":"test-client","remote":"192.168.1.100","payload":"25.2"}`,
	})
	_ = pqStore.Flush()

	srv, err := api.NewServer(api.Config{
		Port:      9099,
		Store:     bStore,
		LogStore:  pqStore,
		MCPServer: mcpSvr,
	})
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	e := newAuthedEcho(t, srv)

	// 1. GET /api/mqtt/stats
	req := httptest.NewRequest(http.MethodGet, "/api/mqtt/stats", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("GET /api/mqtt/stats failed: code %d, body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "devices/temp") {
		t.Errorf("expected devices/temp in response, got %s", rec.Body.String())
	}

	// 2. GET /api/logs/query?type=mqtt
	req = httptest.NewRequest(http.MethodGet, "/api/logs/query?type=mqtt", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("GET /api/logs/query?type=mqtt failed: code %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "test-client") {
		t.Errorf("expected test-client in mqtt logs query response, got %s", rec.Body.String())
	}

	// 3. DELETE /api/mqtt/stats?id=stat-api-1
	req = httptest.NewRequest(http.MethodDelete, "/api/mqtt/stats?id=stat-api-1", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("DELETE /api/mqtt/stats failed: code %d", rec.Code)
	}

	// 4. DELETE /api/mqtt/stats/all
	_ = bStore.SaveMqttStat(ctx, stat)
	req = httptest.NewRequest(http.MethodDelete, "/api/mqtt/stats/all", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("DELETE /api/mqtt/stats/all failed: code %d", rec.Code)
	}
}

func TestIPAMAPI(t *testing.T) {
	ctx := context.Background()
	bStore, _, _, cleanup := setupTestAPIEnv(t)
	defer cleanup()

	// Configure multiple ranges in MapConf
	mapConf := &datastore.MapConfEnt{
		ArpWatchRange: "192.168.1.0/24, 10.0.0.0/16, 172.16.1.10-172.16.1.20",
	}
	_ = bStore.SaveMapConf(ctx, mapConf)

	// Save test nodes and ARP entries
	_ = bStore.SaveNode(ctx, &datastore.NodeEnt{
		ID:   "n1",
		Name: "Node1",
		IP:   "192.168.1.15",
	})
	_ = bStore.SaveNode(ctx, &datastore.NodeEnt{
		ID:   "n2",
		Name: "Node2",
		IP:   "10.0.5.20",
	})
	_ = bStore.SaveArpTable(ctx, []*datastore.ArpEnt{
		{IP: "192.168.1.50", MAC: "00:11:22:33:44:55", LastTime: time.Now().Unix()},
		{IP: "172.16.1.15", MAC: "aa:bb:cc:dd:ee:ff", LastTime: time.Now().Unix()},
	})

	srv, err := api.NewServer(api.Config{
		Port:    9099,
		Version: "v0.1.0-test",
		Store:   bStore,
	})
	if err != nil {
		t.Fatalf("create api server failed: %v", err)
	}
	e := newAuthedEcho(t, srv)

	req := httptest.NewRequest(http.MethodGet, "/api/ipam", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp api.IPAMReportResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal error: %v, body: %s", err, rec.Body.String())
	}

	if resp.TotalRanges != 3 {
		t.Errorf("expected 3 ranges, got %d", resp.TotalRanges)
	}

	// Range 1: 192.168.1.0/24
	r1 := resp.Ranges[0]
	if r1.Size != 254 {
		t.Errorf("expected 254 size for /24, got %d", r1.Size)
	}
	if r1.Used != 2 { // 192.168.1.15 and 192.168.1.50
		t.Errorf("expected 2 used for range 1, got %d", r1.Used)
	}

	// Range 2: 10.0.0.0/16
	r2 := resp.Ranges[1]
	if r2.Size != 65534 {
		t.Errorf("expected 65534 size for /16, got %d", r2.Size)
	}
	if r2.Used != 1 { // 10.0.5.20
		t.Errorf("expected 1 used for range 2, got %d", r2.Used)
	}
	if len(r2.Subnets) == 0 {
		t.Errorf("expected /24 subnets for /16 range, got 0")
	}

	// Range 3: 172.16.1.10-172.16.1.20 (11 IPs)
	r3 := resp.Ranges[2]
	if r3.Size != 11 {
		t.Errorf("expected 11 size for range 3, got %d", r3.Size)
	}
	if r3.Used != 1 { // 172.16.1.15
		t.Errorf("expected 1 used for range 3, got %d", r3.Used)
	}
}

func TestAPIServer_MapAndLayoutEndpoints(t *testing.T) {
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()
	ctx := context.Background()

	pollMgr := polling.NewManager(polling.Config{
		Store:    bStore,
		LogStore: pqStore,
	})

	srv, err := api.NewServer(api.Config{
		Store:          bStore,
		LogStore:       pqStore,
		MCPServer:      mcpSvr,
		PollingManager: pollMgr,
	})
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	e := newAuthedEcho(t, srv)

	// 1. Test the all-node and per-node polling triggers.
	req := httptest.NewRequest(http.MethodPost, "/api/polling/check-all", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("POST /api/polling/check-all failed: code %d", rec.Code)
	}

	// 2. Seed a node and test node-scoped polling and map position updates.
	_ = bStore.SaveNode(ctx, &datastore.NodeEnt{
		ID:   "pos-node-1",
		Name: "Node Pos",
		X:    10,
		Y:    10,
	})
	_ = bStore.SaveNode(ctx, &datastore.NodeEnt{ID: "other-node", Name: "Other Node"})
	_ = bStore.SavePolling(ctx, &datastore.PollingEnt{
		ID: "node-poll-active", NodeID: "pos-node-1", Type: "unsupported-test", Level: "warn",
	})
	_ = bStore.SavePolling(ctx, &datastore.PollingEnt{
		ID: "node-poll-disabled", NodeID: "pos-node-1", Type: "unsupported-test", Level: "off",
	})
	_ = bStore.SavePolling(ctx, &datastore.PollingEnt{
		ID: "other-poll-active", NodeID: "other-node", Type: "unsupported-test", Level: "warn",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/polling/check/pos-node-1", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("POST /api/polling/check/pos-node-1 failed: code %d, body=%s", rec.Code, rec.Body.String())
	} else {
		var body struct {
			Count int `json:"count"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode per-node polling response: %v", err)
		}
		if body.Count != 1 {
			t.Errorf("per-node polling count = %d, want 1", body.Count)
		}
	}
	req = httptest.NewRequest(http.MethodPost, "/api/polling/check/unknown-node", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("POST /api/polling/check/unknown-node returned %d, want %d", rec.Code, http.StatusNotFound)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/tools/snmp", strings.NewReader(`{"node_id":"pos-node-1","oid":".1.3.6.1.2.1.1","mode":"invalid"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /api/tools/snmp with invalid mode returned %d, want %d", rec.Code, http.StatusBadRequest)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/tools/gnmi/capabilities", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /api/tools/gnmi/capabilities without node_id returned %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if err := bStore.SaveNode(ctx, &datastore.NodeEnt{
		ID: "unmanaged-peer", Name: "Unmanaged peer", IP: "192.168.100.10", State: "normal",
	}); err != nil {
		t.Fatalf("save peer node: %v", err)
	}
	if err := bStore.SavePolling(ctx, &datastore.PollingEnt{
		ID: "unmanaged-peer-ping", NodeID: "unmanaged-peer", Name: "PING", Type: "ping", State: "normal",
	}); err != nil {
		t.Fatalf("save peer polling: %v", err)
	}
	if err := bStore.SaveNetwork(ctx, &datastore.NetworkEnt{
		ID: "unmanaged-check", Name: "Unmanaged check", Unmanaged: true,
		Ports: []datastore.PortEnt{
			{ID: "p1", Name: "Port 1", State: "down"},
			{ID: "p2", Name: "Port 2", State: "down"},
		},
	}); err != nil {
		t.Fatalf("save unmanaged network: %v", err)
	}
	if err := bStore.SaveLine(ctx, &datastore.LineEnt{
		ID: "unmanaged-line-1", NodeID1: "NET:unmanaged-check", PollingID1: "p2",
		NodeID2: "unmanaged-peer", PollingID2: "unmanaged-peer-ping",
	}); err != nil {
		t.Fatalf("save unmanaged line: %v", err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/networks/unmanaged-check/check", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/networks/unmanaged-check/check returned %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var checkedNetwork datastore.NetworkEnt
	if err := json.Unmarshal(rec.Body.Bytes(), &checkedNetwork); err != nil {
		t.Fatalf("decode checked network: %v", err)
	}
	if checkedNetwork.Error != "" || checkedNetwork.Ports[0].State != "unknown" || checkedNetwork.Ports[1].State != "normal" {
		t.Errorf("no-IP unmanaged network check = error %q, port states (%q, %q); want empty error and (unknown, normal)", checkedNetwork.Error, checkedNetwork.Ports[0].State, checkedNetwork.Ports[1].State)
	}
	posReqBody := `[{"ID":"pos-node-1","X":150,"Y":250}]`
	req = httptest.NewRequest(http.MethodPost, "/api/nodes/positions", strings.NewReader(posReqBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("POST /api/nodes/positions failed: code %d", rec.Code)
	}
	updatedNode, _ := bStore.GetNode(ctx, "pos-node-1")
	if updatedNode.X != 150 || updatedNode.Y != 250 {
		t.Errorf("expected node coords (150, 250), got (%d, %d)", updatedNode.X, updatedNode.Y)
	}

	// 3. Test AutoLayout endpoints
	layoutReqBody := `{"mode":1}`
	req = httptest.NewRequest(http.MethodPost, "/api/map/autolayout", strings.NewReader(layoutReqBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("POST /api/map/autolayout failed: code %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/map/autolayout/undo", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "true") {
		t.Errorf("GET /api/map/autolayout/undo failed: %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/map/autolayout/undo", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("POST /api/map/autolayout/undo failed: code %d", rec.Code)
	}

	// 4. Test BackImage endpoints
	backReqBody := `{"X":10,"Y":20,"Width":800,"Height":600,"Path":"/test.png"}`
	req = httptest.NewRequest(http.MethodPost, "/api/map/backimage", strings.NewReader(backReqBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("POST /api/map/backimage failed: code %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/map/backimage", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/test.png") {
		t.Errorf("GET /api/map/backimage failed: %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/map/backimage", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("DELETE /api/map/backimage failed: code %d", rec.Code)
	}

	// 5. Test Map Import
	importReqBody := `{
		"nodes":[{"ID":"imp-node-1","Name":"Imp Node","X":50,"Y":50}],
		"lines":[{"ID":"imp-line-1","NodeID1":"imp-node-1","NodeID2":"pos-node-1"}],
		"networks":[{"ID":"imp-net-1","Name":"Imp Net","X":100,"Y":100}],
		"drawItems":[{"ID":"imp-item-1","Text":"Test Text","X":20,"Y":20}]
	}`
	req = httptest.NewRequest(http.MethodPost, "/api/map/import", strings.NewReader(importReqBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Errorf("POST /api/map/import failed: %s", rec.Body.String())
	}
}

func TestAPIServer_PollingDrawItems(t *testing.T) {
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()

	ctx := context.Background()
	// Add test polling with rtt in nanoseconds (e.g. 5,230,000 ns = 5.23 ms)
	p := &datastore.PollingEnt{
		ID:     "poll-kpi-1",
		NodeID: "node-1",
		Name:   "Ping Gateway",
		Type:   "ping",
		State:  "normal",
		Result: map[string]interface{}{
			"rtt": float64(5230000), // nanoseconds
			"ttl": float64(64),
		},
	}
	if err := bStore.SavePolling(ctx, p); err != nil {
		t.Fatalf("save polling: %v", err)
	}

	srv, err := api.NewServer(api.Config{
		Port:      19099,
		Store:     bStore,
		LogStore:  pqStore,
		MCPServer: mcpSvr,
	})
	if err != nil {
		t.Fatalf("create api server: %v", err)
	}
	e := newAuthedEcho(t, srv)

	// 1. Create KPI Card (Type 11) for this polling
	kpiPayload := `{
		"Type": 11,
		"X": 100,
		"Y": 100,
		"PollingID": "poll-kpi-1",
		"VarName": "rtt",
		"Scale": 0.000001,
		"Format": "%.2f ms"
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/drawitems", strings.NewReader(kpiPayload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST KPI drawitem failed: %d %s", rec.Code, rec.Body.String())
	}
	var createdKPI datastore.DrawItemEnt
	if err := json.Unmarshal(rec.Body.Bytes(), &createdKPI); err != nil {
		t.Fatalf("unmarshal created KPI: %v", err)
	}
	if createdKPI.Value < 5.0 || createdKPI.Value > 6.0 {
		t.Errorf("expected KPI Value ~5.23, got %f", createdKPI.Value)
	}
	if !strings.Contains(createdKPI.FormattedText, "5.23 ms") {
		t.Errorf("expected FormattedText '5.23 ms', got '%s'", createdKPI.FormattedText)
	}

	// 2. Create Polling Text (Type 4) with empty text
	ptPayload := `{
		"Type": 4,
		"X": 150,
		"Y": 150,
		"PollingID": "poll-kpi-1",
		"VarName": "rtt"
	}`
	req = httptest.NewRequest(http.MethodPost, "/api/drawitems", strings.NewReader(ptPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST PollingText drawitem failed: %d %s", rec.Code, rec.Body.String())
	}
	var createdPT datastore.DrawItemEnt
	if err := json.Unmarshal(rec.Body.Bytes(), &createdPT); err != nil {
		t.Fatalf("unmarshal created PT: %v", err)
	}
	if createdPT.Text == "" {
		t.Errorf("expected non-empty Text for PollingText, got empty")
	}
	if !strings.Contains(createdPT.FormattedText, "5.23 ms") {
		t.Errorf("expected FormattedText '5.23 ms', got '%s'", createdPT.FormattedText)
	}

	// 3. Verify GET /api/drawitems returns both items properly formatted
	req = httptest.NewRequest(http.MethodGet, "/api/drawitems", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/drawitems failed: %d", rec.Code)
	}
	var list []*datastore.DrawItemEnt
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("unmarshal draw items list: %v", err)
	}
	if len(list) < 2 {
		t.Fatalf("expected at least 2 draw items, got %d", len(list))
	}
	for _, it := range list {
		if it.Type == datastore.DrawItemTypePollingKPI {
			if it.Value == 0.0 {
				t.Errorf("KPI card value should not be 0.0")
			}
			if it.FormattedText == "" || it.FormattedText == "0.0" {
				t.Errorf("KPI card formattedText should not be empty or 0.0, got '%s'", it.FormattedText)
			}
		}
		if it.Type == datastore.DrawItemTypePollingText {
			if it.Text == "" {
				t.Errorf("PollingText Text should not be empty")
			}
		}
	}
}

func TestResolveNameToOID(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "system", want: ".1.3.6.1.2.1.1"},
		{input: "sysDescr", want: ".1.3.6.1.2.1.1.1"},
		{input: "sysDescr.0", want: ".1.3.6.1.2.1.1.1.0"},
		{input: "interfaces", want: ".1.3.6.1.2.1.2"},
		{input: ".1.3.6.1.2.1.1", want: ".1.3.6.1.2.1.1"},
		{input: "1.3.6.1.2.1.1", want: ".1.3.6.1.2.1.1"},
		{input: ".1", want: ".1.3"},
		{input: "unknown_mib_symbol_xyz", want: ""},
		{input: "", want: ""},
	}
	for _, tt := range tests {
		got := api.ResolveNameToOID(tt.input)
		if got != tt.want {
			t.Errorf("ResolveNameToOID(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestAPIServer_MIBModuleEndpoints(t *testing.T) {
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()

	tempDataDir, err := os.MkdirTemp("", "twsnmpneo-mib-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDataDir)

	srv, err := api.NewServer(api.Config{
		Port:      9101,
		Debug:     true,
		Version:   "v0.1.0-test",
		Store:     bStore,
		LogStore:  pqStore,
		MCPServer: mcpSvr,
		DataDir:   tempDataDir,
	})
	if err != nil {
		t.Fatalf("create api server failed: %v", err)
	}
	e := newAuthedEcho(t, srv)

	// 1. GET /api/mib/modules
	req := httptest.NewRequest(http.MethodGet, "/api/mib/modules", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/mib/modules failed: %d", rec.Code)
	}

	// 2. POST /api/mib/reload
	req = httptest.NewRequest(http.MethodPost, "/api/mib/reload", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/mib/reload failed: %d", rec.Code)
	}

	// 3. DELETE /api/mib/modules without valid file returns error
	delPayload := `{"file":"invalid.txt"}`
	req = httptest.NewRequest(http.MethodDelete, "/api/mib/modules", strings.NewReader(delPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Errorf("expected error deleting non-existent file, got 200")
	}
}

func TestServerCertStatusEndpoint(t *testing.T) {
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()

	tmpDir := t.TempDir()
	mgr := certmgr.New(certmgr.Config{
		DataDir:   tmpDir,
		Host:      "apitest.local",
		EnableTLS: true,
	}, bStore)

	if err := mgr.LoadOrResolve(context.Background()); err != nil {
		t.Fatalf("LoadOrResolve failed: %v", err)
	}

	srv, err := api.NewServer(api.Config{
		Port:        8080,
		Store:       bStore,
		LogStore:    pqStore,
		MCPServer:   mcpSvr,
		CertManager: mgr,
		UseTLS:      true,
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	e := newAuthedEcho(t, srv)
	req := httptest.NewRequest(http.MethodGet, "/api/cert/status", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/cert/status failed with code %d: %s", rec.Code, rec.Body.String())
	}

	var status certmgr.CertStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("parse cert status JSON: %v", err)
	}

	if !status.Enabled {
		t.Errorf("expected enabled=true")
	}
	if status.Mode != certmgr.ModeSelfSigned {
		t.Errorf("expected mode selfsigned, got %s", status.Mode)
	}
	if status.Subject != "apitest.local" {
		t.Errorf("expected subject apitest.local, got %s", status.Subject)
	}
}

func TestSelfUpdateEndpoints(t *testing.T) {
	dir, err := os.MkdirTemp("", "twsnmpneo-update-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	store, err := bbolt.New(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	upd := updater.New(updater.Config{
		CurrentVersion: "v0.1.0",
		RepoOwner:      "twsnmp",
		RepoName:       "twsnmpneo",
	})

	srv, err := api.NewServer(api.Config{
		Port:    19099,
		Store:   store,
		Version: "v0.1.0",
		Updater: upd,
	})
	if err != nil {
		t.Fatal(err)
	}

	e := newAuthedEcho(t, srv)

	// 1. GET /api/system/update/check
	req := httptest.NewRequest(http.MethodGet, "/api/system/update/check", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/system/update/check failed with code %d: %s", rec.Code, rec.Body.String())
	}

	var checkResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &checkResp); err != nil {
		t.Fatalf("unmarshal check resp: %v", err)
	}
	if checkResp["current_version"] != "v0.1.0" {
		t.Errorf("expected current_version v0.1.0, got %v", checkResp["current_version"])
	}

	// 2. GET /api/system/update/status
	req = httptest.NewRequest(http.MethodGet, "/api/system/update/status", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/system/update/status failed with code %d: %s", rec.Code, rec.Body.String())
	}
	var statusResp updater.UpdateStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &statusResp); err != nil {
		t.Fatalf("unmarshal status resp: %v", err)
	}
	if statusResp.State != "idle" {
		t.Errorf("expected state idle, got %s", statusResp.State)
	}

	// 3. POST /api/system/update/apply as readonly/normal user should fail with 403
	// Create a regular user via admin API
	createReq := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{"user":"operator","name":"Operator","password":"password123","role":"user"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	e.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("failed to create regular user: %d, %s", createRec.Code, createRec.Body.String())
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"user":"operator","password":"password123"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(loginRec, loginReq)

	var loginData struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginData)

	req = httptest.NewRequest(http.MethodPost, "/api/system/update/apply", nil)
	req.Header.Set("Authorization", "Bearer "+loginData.Token)
	rec = httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for non-admin user, got %d", rec.Code)
	}
}

func TestPublicDashboardAPI(t *testing.T) {
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()
	srv, err := api.NewServer(api.Config{
		Store:     bStore,
		LogStore:  pqStore,
		MCPServer: mcpSvr,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	e := srv.GetEcho()
	ctx := context.Background()

	// 1. Initial state: public dashboard is disabled by default
	req := httptest.NewRequest(http.MethodGet, "/public/api/dashboard/invalidkey", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden when dashboard disabled, got %d", rec.Code)
	}

	// 2. Prepare test data: Node, Polling, EventLog
	node := &datastore.NodeEnt{
		ID:       "node-1",
		Name:     "Test Server",
		IP:       "192.168.1.100", // Confidential! Must be sanitized
		MAC:      "aa:bb:cc:dd:ee:ff", // Confidential!
		State:    "normal",
		Icon:     "server",
		X:        100,
		Y:        200,
	}
	_ = bStore.SaveNode(ctx, node)

	poll := &datastore.PollingEnt{
		ID:       "poll-1",
		Name:     "Ping Test",
		NodeID:   "node-1",
		Type:     "ping",
		State:    "normal",
		LastTime: time.Now().UnixNano(),
		Result: map[string]interface{}{
			"rtt": 12.5,
		},
	}
	_ = bStore.SavePolling(ctx, poll)

	_ = bStore.AddEventLog(ctx, &datastore.EventLogEnt{
		Time:     time.Now().UnixNano(),
		Type:     "ping",
		Level:    "info",
		NodeName: "Test Server",
		Event:    "Ping restored",
	})

	// 3. Configure Public Dashboard
	testKey := "secret-dashboard-key-12345"
	conf, _ := bStore.GetMapConf(ctx)
	conf.EnablePublicDashboard = true
	conf.PublicDashboardKey = testKey
	conf.Community = "supersecretcommunity"
	conf.LLMAPIKey = "sk-secret-llm-key"
	conf.PublicDashboardItems = []datastore.PublicDashboardItemEnt{
		{
			ID:    "item-1",
			Type:  "map",
			Title: "Main Network",
			Alert: datastore.PublicItemAlertConf{
				Enable: true,
				Level:  "warn",
			},
		},
		{
			ID:        "item-2",
			Type:      "polling",
			PollingID: "poll-1",
			Title:     "Ping Monitor",
			Alert: datastore.PublicItemAlertConf{
				Enable: true,
				Level:  "high",
			},
		},
	}
	conf.PublicDashboardAlert = datastore.PublicDashboardAlertConf{
		Mode:  "all",
		Level: "warn",
		Sound: false,
	}
	_ = bStore.SaveMapConf(ctx, conf)
	_ = bStore.SaveBackImage(ctx, &datastore.BackImageEnt{
		Path:   "/api/map/image/japanesemap-10012-500x500.png",
		Width:  500,
		Height: 500,
	})

	// 4. Test wrong key -> 403 Forbidden
	req = httptest.NewRequest(http.MethodGet, "/public/api/dashboard/wrongkey", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for wrong key, got %d", rec.Code)
	}

	// 5. Test valid key -> 200 OK (No auth required)
	req = httptest.NewRequest(http.MethodGet, "/public/api/dashboard/"+testKey, nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for valid dashboard key, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify iframe embedding headers
	if rec.Header().Get("X-Frame-Options") != "" {
		t.Errorf("expected X-Frame-Options to be removed for embedding, got: %s", rec.Header().Get("X-Frame-Options"))
	}
	if rec.Header().Get("Content-Security-Policy") != "frame-ancestors *" {
		t.Errorf("expected Content-Security-Policy to allow frame-ancestors *, got: %s", rec.Header().Get("Content-Security-Policy"))
	}

	var resp struct {
		MapName    string                              `json:"mapName"`
		Items      []datastore.PublicDashboardItemEnt  `json:"items"`
		SummaryKPI datastore.PublicDashboardSummaryKPI `json:"summaryKpi"`
		Map        map[string]interface{}              `json:"map"`
		Pollings   map[string]map[string]interface{}   `json:"pollings"`
		ItemAlerts map[string]interface{}              `json:"itemAlerts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal public dashboard response: %v", err)
	}

	if len(resp.Items) != 2 {
		t.Errorf("expected 2 items, got %d", len(resp.Items))
	}
	if resp.SummaryKPI.NodeTotal < 1 {
		t.Errorf("expected nodeTotal >= 1, got %d", resp.SummaryKPI.NodeTotal)
	}
	if resp.SummaryKPI.PollingTotal < 1 {
		t.Errorf("expected pollingTotal >= 1, got %d", resp.SummaryKPI.PollingTotal)
	}

	// Verify sanitization: Ensure community, LLMAPIKey, node IP, and MAC are NOT leaked
	bodyStr := rec.Body.String()
	if strings.Contains(bodyStr, "supersecretcommunity") {
		t.Errorf("security violation: community string leaked in public dashboard response")
	}
	if strings.Contains(bodyStr, "sk-secret-llm-key") {
		t.Errorf("security violation: LLM API key leaked in public dashboard response")
	}
	if strings.Contains(bodyStr, "192.168.1.100") {
		t.Errorf("security violation: node IP leaked in public dashboard response")
	}
	if strings.Contains(bodyStr, "aa:bb:cc:dd:ee:ff") {
		t.Errorf("security violation: node MAC leaked in public dashboard response")
	}

	// Verify polling object is present
	pObj, exists := resp.Pollings["poll-1"]
	if !exists {
		t.Fatalf("expected pollings to contain poll-1")
	}
	if pObj["Name"] != "Ping Test" {
		t.Errorf("expected polling name 'Ping Test', got %v", pObj["Name"])
	}

	// Verify BackImage is returned in Map object
	biObj, biExists := resp.Map["BackImage"]
	if !biExists || biObj == nil {
		t.Errorf("expected BackImage to be present in Map object")
	}

	// 6. Test Legacy TWSNMP FC map endpoint: /public/api/map/:key and /api/public/dashboard/:key
	req = httptest.NewRequest(http.MethodGet, "/api/public/dashboard/"+testKey, nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for /api/public/dashboard/:key, got %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/public/api/map/"+testKey, nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for legacy map endpoint, got %d", rec.Code)
	}

	// 7. Test Public Image endpoint with valid key and invalid key
	req = httptest.NewRequest(http.MethodGet, "/api/public/dashboard/wrongkey/image/japanesemap-10012-500x500.png", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for wrong key on image endpoint, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/public/dashboard/"+testKey+"/image/japanesemap-10012-500x500.png", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
		t.Errorf("expected 200 OK or 404 for image endpoint, got %d", rec.Code)
	}
}

func TestPollingDetailEndpointsAndRBAC(t *testing.T) {
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()

	srv, err := api.NewServer(api.Config{
		Store:     bStore,
		LogStore:  pqStore,
		MCPServer: mcpSvr,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	adminEcho := newAuthedEcho(t, srv)
	ctx := context.Background()

	// Seed node and two pollings
	if err := bStore.SaveNode(ctx, &datastore.NodeEnt{
		ID:    "node-pdet-1",
		Name:  "Polling Target Router",
		IP:    "192.0.2.10",
		State: "normal",
	}); err != nil {
		t.Fatalf("SaveNode: %v", err)
	}
	if err := bStore.SavePolling(ctx, &datastore.PollingEnt{
		ID:      "poll-det-1",
		NodeID:  "node-pdet-1",
		Name:    "PING RTT",
		Type:    "ping",
		PollInt: 60,
		Timeout: 1,
		LogMode: datastore.LogModeAlways,
		State:   "normal",
		Result:  map[string]interface{}{"rtt": 15000000.0},
	}); err != nil {
		t.Fatalf("SavePolling 1: %v", err)
	}
	if err := bStore.SavePolling(ctx, &datastore.PollingEnt{
		ID:      "poll-det-2",
		NodeID:  "node-pdet-1",
		Name:    "PING Keep",
		Type:    "ping",
		PollInt: 60,
		LogMode: datastore.LogModeAlways,
		State:   "normal",
	}); err != nil {
		t.Fatalf("SavePolling 2: %v", err)
	}

	// Seed AI result and 36 hours of polling logs
	_ = bStore.SaveAIResult(ctx, &datastore.AIResultEnt{
		PollingID: "poll-det-1",
		LastTime:  time.Now().Unix(),
		ScoreData: [][]float64{{float64(time.Now().Unix()), 10.0}},
	})
	base := time.Now().Add(-36 * time.Hour).Truncate(time.Hour)
	for m := 0; m < 36*60; m += 30 {
		ts := base.Add(time.Duration(m) * time.Minute)
		_ = pqStore.WriteLog(&parquet.ParquetLogRecord{
			Time: ts.UnixNano(),
			Type: "polling",
			Src:  "poll-det-1",
			Log:  fmt.Sprintf(`{"State":"normal","Result":{"rtt":%d}}`, (10+m%20)*1000000),
		})
	}
	_ = pqStore.WriteLog(&parquet.ParquetLogRecord{
		Time: time.Now().UnixNano(),
		Type: "polling",
		Src:  "poll-det-2",
		Log:  `{"State":"normal","Result":{"rtt":12000000}}`,
	})
	if err := pqStore.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	// 1. GET /api/pollings/:id
	req := httptest.NewRequest(http.MethodGet, "/api/pollings/poll-det-1", nil)
	rec := httptest.NewRecorder()
	adminEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "PING RTT") {
		t.Fatalf("GET /api/pollings/:id failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/pollings/missing-id", nil)
	rec = httptest.NewRecorder()
	adminEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for missing polling, got %d", rec.Code)
	}

	// 2. GET /api/pollings/:id/logs (all time, range filter, limit + truncated)
	req = httptest.NewRequest(http.MethodGet, "/api/pollings/poll-det-1/logs", nil)
	rec = httptest.NewRecorder()
	adminEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET logs failed: %d %s", rec.Code, rec.Body.String())
	}
	var logsResp struct {
		Logs      []datastore.PollingLogEnt `json:"logs"`
		Truncated bool                      `json:"truncated"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &logsResp); err != nil {
		t.Fatalf("unmarshal logs: %v", err)
	}
	if len(logsResp.Logs) != 72 || logsResp.Truncated {
		t.Errorf("expected 72 untruncated logs, got %d (truncated=%v)", len(logsResp.Logs), logsResp.Truncated)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/pollings/poll-det-1/logs?limit=10", nil)
	rec = httptest.NewRecorder()
	adminEcho.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &logsResp); err != nil {
		t.Fatalf("unmarshal limited logs: %v", err)
	}
	if len(logsResp.Logs) != 10 || !logsResp.Truncated {
		t.Errorf("expected 10 truncated logs, got %d (truncated=%v)", len(logsResp.Logs), logsResp.Truncated)
	}

	// 3. GET /api/pollings/:id/time-analyze
	req = httptest.NewRequest(http.MethodGet, "/api/pollings/poll-det-1/time-analyze", nil)
	rec = httptest.NewRecorder()
	adminEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET time-analyze failed: %d %s", rec.Code, rec.Body.String())
	}
	var taResp ai.TimeAnalyzeResult
	if err := json.Unmarshal(rec.Body.Bytes(), &taResp); err != nil {
		t.Fatalf("unmarshal time-analyze: %v", err)
	}
	if len(taResp.TimeH) == 0 || taResp.StlMapH["rtt"] == nil || len(taResp.FFTH["rtt"]) == 0 {
		t.Errorf("expected populated STL and FFT results for rtt, got TimeH=%d StlH=%v FFTH=%v",
			len(taResp.TimeH), taResp.StlMapH["rtt"] != nil, len(taResp.FFTH["rtt"]))
	}

	// 4. Configure local LLM (without model) and verify POST /api/ai/explain/report executes polling_detail branch
	confReq := httptest.NewRequest(http.MethodPost, "/api/map/conf", strings.NewReader(`{"LLMProvider":"local","LLMModel":"tensai-1"}`))
	confReq.Header.Set("Content-Type", "application/json")
	confRec := httptest.NewRecorder()
	adminEcho.ServeHTTP(confRec, confReq)
	if confRec.Code != http.StatusOK {
		t.Fatalf("save map conf: %d", confRec.Code)
	}

	explainPayload := `{"report_type":"polling_detail","data":{"title":"PING RTT","polling_id":"poll-det-1","start_time":0,"end_time":0,"summary":"OK"},"lang":"en"}`
	req = httptest.NewRequest(http.MethodPost, "/api/ai/explain/report", strings.NewReader(explainPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	adminEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "local model not found") {
		t.Errorf("expected polling_detail explain report to build context and hit local model check, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Create readonly user and verify RBAC on read vs DELETE /api/pollings/:id/logs
	createUserReq := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{"user":"viewer1","name":"Viewer","password":"password123","role":"readonly"}`))
	createUserReq.Header.Set("Content-Type", "application/json")
	createUserRec := httptest.NewRecorder()
	adminEcho.ServeHTTP(createUserRec, createUserReq)
	if createUserRec.Code != http.StatusOK {
		t.Fatalf("create readonly user: %d %s", createUserRec.Code, createUserRec.Body.String())
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"user":"viewer1","password":"password123"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(loginRec, loginReq)
	var viewerLogin struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &viewerLogin)

	// Readonly can GET logs & time-analyze
	req = httptest.NewRequest(http.MethodGet, "/api/pollings/poll-det-1/logs", nil)
	req.Header.Set("Authorization", "Bearer "+viewerLogin.Token)
	rec = httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for readonly GET polling logs, got %d", rec.Code)
	}

	// Readonly is forbidden from DELETE /api/pollings/:id/logs
	req = httptest.NewRequest(http.MethodDelete, "/api/pollings/poll-det-1/logs", nil)
	req.Header.Set("Authorization", "Bearer "+viewerLogin.Token)
	rec = httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for readonly DELETE polling logs, got %d", rec.Code)
	}

	// 6. Admin DELETE /api/pollings/:id/logs clears poll-det-1 only and deletes AIResult
	req = httptest.NewRequest(http.MethodDelete, "/api/pollings/poll-det-1/logs", nil)
	rec = httptest.NewRecorder()
	adminEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/pollings/:id/logs failed: %d %s", rec.Code, rec.Body.String())
	}

	afterDelLogs, _, _ := pqStore.QueryPollingLogs(ctx, "poll-det-1", 0, 0, 100)
	if len(afterDelLogs) != 0 {
		t.Errorf("expected 0 logs after delete for poll-det-1, got %d", len(afterDelLogs))
	}
	keepLogs, _, _ := pqStore.QueryPollingLogs(ctx, "poll-det-2", 0, 0, 100)
	if len(keepLogs) != 1 {
		t.Errorf("expected 1 log kept for poll-det-2, got %d", len(keepLogs))
	}
	if aiRes, _ := bStore.GetAIResult("poll-det-1"); aiRes != nil {
		t.Errorf("expected AIResult deleted on clear logs")
	}

	// 7. DELETE /api/pollings/:id also deletes polling logs
	req = httptest.NewRequest(http.MethodDelete, "/api/pollings/poll-det-2", nil)
	rec = httptest.NewRecorder()
	adminEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/pollings/:id failed: %d", rec.Code)
	}
	afterPollDel, _, _ := pqStore.QueryPollingLogs(ctx, "poll-det-2", 0, 0, 100)
	if len(afterPollDel) != 0 {
		t.Errorf("expected 0 logs remaining after polling deletion, got %d", len(afterPollDel))
	}
}

func TestAPIServer_SecurityDefaultsAndAuth(t *testing.T) {
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()

	srv, err := api.NewServer(api.Config{
		Port:      9099,
		Debug:     true,
		Version:   "v0.1.0-test",
		Store:     bStore,
		LogStore:  pqStore,
		MCPServer: mcpSvr,
	})
	if err != nil {
		t.Fatalf("create api server failed: %v", err)
	}

	unauthedEcho := srv.GetEcho()
	authedEcho := newAuthedEcho(t, srv)

	// 1. Default MCP endpoint: unauthenticated request should receive 401 (MCPMode == "auth")
	req := httptest.NewRequest(http.MethodGet, "/api/mcp", nil)
	rec := httptest.NewRecorder()
	unauthedEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for unauthenticated /api/mcp by default, got %d", rec.Code)
	}

	// 2. Default MCP endpoint: authenticated request should receive 404 (EnableMCP == false)
	req = httptest.NewRequest(http.MethodGet, "/api/mcp", nil)
	rec = httptest.NewRecorder()
	authedEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for authenticated /api/mcp when disabled by default, got %d", rec.Code)
	}

	// 3. OAuth2 endpoints other than /callback must require authentication
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/notify/oauth2/start"},
		{http.MethodDelete, "/api/notify/oauth2/token"},
		{http.MethodGet, "/api/notify/oauth2/status"},
	} {
		req = httptest.NewRequest(tc.method, tc.path, nil)
		rec = httptest.NewRecorder()
		unauthedEcho.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected 401 for unauthenticated %s %s, got %d", tc.method, tc.path, rec.Code)
		}
	}

	// 4. OAuth2 callback remains accessible without authentication (returns 400 on error param)
	req = httptest.NewRequest(http.MethodGet, "/api/notify/oauth2/callback?error=access_denied", nil)
	rec = httptest.NewRecorder()
	unauthedEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unauthenticated /api/notify/oauth2/callback?error=access_denied, got %d", rec.Code)
	}
}

func TestNetworkPortsAndFDBEndpoints(t *testing.T) {
	ctx := context.Background()
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()

	if err := bStore.SaveNetwork(ctx, &datastore.NetworkEnt{
		ID:        "unmanaged-net",
		Name:      "Unmanaged Switch",
		Unmanaged: true,
	}); err != nil {
		t.Fatalf("save unmanaged network: %v", err)
	}

	if err := bStore.SaveNetwork(ctx, &datastore.NetworkEnt{
		ID:        "noip-net",
		Name:      "No IP Switch",
		Unmanaged: false,
		IP:        "",
	}); err != nil {
		t.Fatalf("save no-ip network: %v", err)
	}

	srv, err := api.NewServer(api.Config{
		Port:      9099,
		Debug:     true,
		Version:   "v0.1.0-test",
		Store:     bStore,
		LogStore:  pqStore,
		MCPServer: mcpSvr,
	})
	if err != nil {
		t.Fatalf("create api server failed: %v", err)
	}
	e := newAuthedEcho(t, srv)

	for _, path := range []string{"/api/networks/missing/ports", "/api/networks/missing/fdb"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s returned %d, want 404", path, rec.Code)
		}
	}

	for _, id := range []string{"unmanaged-net", "noip-net"} {
		req := httptest.NewRequest(http.MethodGet, "/api/networks/"+id+"/ports", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/networks/%s/ports returned %d", id, rec.Code)
		}
		var resp struct {
			Supported bool   `json:"supported"`
			Reason    string `json:"reason"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode ports response: %v", err)
		}
		if resp.Supported || resp.Reason != "snmp_not_configured" {
			t.Errorf("GET /api/networks/%s/ports = %+v, want supported=false, reason=snmp_not_configured", id, resp)
		}

		req = httptest.NewRequest(http.MethodGet, "/api/networks/"+id+"/fdb", nil)
		rec = httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/networks/%s/fdb returned %d", id, rec.Code)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode fdb response: %v", err)
		}
		if resp.Supported || resp.Reason != "snmp_not_configured" {
			t.Errorf("GET /api/networks/%s/fdb = %+v, want supported=false, reason=snmp_not_configured", id, resp)
		}
	}
}

func TestAPIServer_BulkUpdatePollings(t *testing.T) {
	bStore, pqStore, mcpSvr, cleanup := setupTestAPIEnv(t)
	defer cleanup()

	srv, err := api.NewServer(api.Config{
		Port:      9099,
		Debug:     true,
		Store:     bStore,
		LogStore:  pqStore,
		MCPServer: mcpSvr,
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	adminEcho := newAuthedEcho(t, srv)
	ctx := context.Background()

	// Create test pollings
	p1 := &datastore.PollingEnt{
		ID:      "bulk-p1",
		NodeID:  "bulk-node-1",
		Name:    "PING 1",
		Type:    "ping",
		Level:   "high",
		LogMode: 1,
		Params:  "old-1",
		PollInt: 60,
		Timeout: 1,
		Retry:   1,
		State:   "normal",
	}
	p2 := &datastore.PollingEnt{
		ID:      "bulk-p2",
		NodeID:  "bulk-node-1",
		Name:    "PING 2",
		Type:    "ping",
		Level:   "warn",
		LogMode: 2,
		Params:  "old-2",
		PollInt: 120,
		Timeout: 2,
		Retry:   2,
		State:   "normal",
	}
	if err := bStore.SavePolling(ctx, p1); err != nil {
		t.Fatalf("SavePolling p1 failed: %v", err)
	}
	if err := bStore.SavePolling(ctx, p2); err != nil {
		t.Fatalf("SavePolling p2 failed: %v", err)
	}

	// 1. Bulk update level to "off" and log_mode to 0 (explicit zero reset)
	body1 := `{"ids":["bulk-p1","bulk-p2","missing-id"],"level":"OFF","log_mode":0}`
	req := httptest.NewRequest(http.MethodPost, "/api/pollings/bulk", strings.NewReader(body1))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	adminEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/pollings/bulk failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp1 struct {
		Updated  int      `json:"updated"`
		NotFound []string `json:"not_found"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp1); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}
	if resp1.Updated != 2 || len(resp1.NotFound) != 1 || resp1.NotFound[0] != "missing-id" {
		t.Fatalf("unexpected response: %+v", resp1)
	}
	got1, _ := bStore.GetPolling(ctx, "bulk-p1")
	got2, _ := bStore.GetPolling(ctx, "bulk-p2")
	if got1.Level != "off" || got1.LogMode != 0 || got1.PollInt != 60 || got1.Params != "old-1" {
		t.Errorf("p1 mismatch after bulk update 1: %+v", got1)
	}
	if got2.Level != "off" || got2.LogMode != 0 || got2.PollInt != 120 || got2.Params != "old-2" {
		t.Errorf("p2 mismatch after bulk update 1: %+v", got2)
	}

	// 2. Bulk update parameters only (level and log_mode must remain unchanged)
	body2 := `{"ids":["bulk-p1","bulk-p2"],"params":"new-param","poll_int":30,"timeout":5,"retry":3,"fail_tolerance":2,"repair_tolerance":1,"fail_action":"mail","repair_action":"webhook"}`
	req = httptest.NewRequest(http.MethodPost, "/api/pollings/bulk", strings.NewReader(body2))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	adminEcho.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/pollings/bulk params failed: %d %s", rec.Code, rec.Body.String())
	}
	got1, _ = bStore.GetPolling(ctx, "bulk-p1")
	got2, _ = bStore.GetPolling(ctx, "bulk-p2")
	for _, g := range []*datastore.PollingEnt{got1, got2} {
		if g.Level != "off" || g.LogMode != 0 {
			t.Errorf("expected level=off log_mode=0 preserved for %s, got level=%s log_mode=%d", g.ID, g.Level, g.LogMode)
		}
		if g.Params != "new-param" || g.PollInt != 30 || g.Timeout != 5 || g.Retry != 3 ||
			g.FailTolerance != 2 || g.RepairTolerance != 1 || g.FailAction != "mail" || g.RepairAction != "webhook" {
			t.Errorf("parameter fields mismatch for %s: %+v", g.ID, g)
		}
	}

	// 3. Validation errors
	badPayloads := []string{
		`{"ids":[],"level":"high"}`,
		`{"ids":["bulk-p1"]}`,
		`{"ids":["bulk-p1"],"level":"critical"}`,
		`{"ids":["bulk-p1"],"log_mode":9}`,
		`{"ids":["bulk-p1"],"poll_int":0}`,
	}
	for _, payload := range badPayloads {
		req = httptest.NewRequest(http.MethodPost, "/api/pollings/bulk", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		adminEcho.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("payload %s: expected 400, got %d (%s)", payload, rec.Code, rec.Body.String())
		}
	}

	// 4. Readonly RBAC check
	createUserReq := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{"user":"bulk-viewer","name":"Viewer","password":"password123","role":"readonly"}`))
	createUserReq.Header.Set("Content-Type", "application/json")
	createUserRec := httptest.NewRecorder()
	adminEcho.ServeHTTP(createUserRec, createUserReq)
	if createUserRec.Code != http.StatusOK {
		t.Fatalf("create readonly user: %d %s", createUserRec.Code, createUserRec.Body.String())
	}
	loginReq := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"user":"bulk-viewer","password":"password123"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("viewer login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var loginResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginResp)

	req = httptest.NewRequest(http.MethodPost, "/api/pollings/bulk", strings.NewReader(`{"ids":["bulk-p1"],"level":"high"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+loginResp.Token)
	rec = httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for readonly user, got %d", rec.Code)
	}
}





