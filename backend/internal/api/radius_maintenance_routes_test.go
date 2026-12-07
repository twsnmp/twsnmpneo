package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/api"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

func TestRADIUSAndMaintenanceRoutes(t *testing.T) {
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

	// 1. Ingest RADIUS Accounting Start
	req := httptest.NewRequest(http.MethodPost, "/api/radius/accounting", bytes.NewBufferString(`{
		"acct_session_id": "sess-001",
		"acct_status_type": "Start",
		"username": "alice@corp",
		"calling_station_id": "AA:BB:CC:DD:EE:01",
		"nas_ip": "10.0.0.1",
		"vlan": "100"
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"active"`) {
		t.Fatalf("radius accounting start failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. List active RADIUS sessions
	req = httptest.NewRequest(http.MethodGet, "/api/radius/sessions?status=active", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "alice@corp") {
		t.Fatalf("list radius sessions failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Create maintenance window
	start := time.Now().UnixNano()
	end := time.Now().Add(2 * time.Hour).UnixNano()
	mwPayload, _ := json.Marshal(map[string]any{
		"name":        "Core Switch Upgrade",
		"target_type": "group",
		"target_id":   "core",
		"start_time":  start,
		"end_time":    end,
		"enabled":     true,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/maintenance", bytes.NewReader(mwPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("create maintenance window failed: %d %s", rec.Code, rec.Body.String())
	}
	var mwResp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &mwResp)

	// 4. List maintenance windows
	req = httptest.NewRequest(http.MethodGet, "/api/maintenance", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Core Switch Upgrade") {
		t.Fatalf("list maintenance windows failed: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Delete maintenance window
	req = httptest.NewRequest(http.MethodDelete, "/api/maintenance/"+mwResp.ID, nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete maintenance window failed: %d %s", rec.Code, rec.Body.String())
	}
}
