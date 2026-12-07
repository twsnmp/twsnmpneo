package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/api"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
	"github.com/twsnmp/twsnmpneo/backend/internal/ha"
)

func TestHAHealthAndStandbyReadOnlyAPI(t *testing.T) {
	dir := t.TempDir()
	store, err := bbolt.New(filepath.Join(dir, "twsnmpneo.db"))
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	sec, _ := ha.GenerateSecret()
	haMgr, err := ha.NewManager(ha.Options{
		DataDir: dir,
		Version: "v0.11.0-test",
		Store:   store,
		Overrides: ha.CLIOverrides{
			HasEnable: true,
			Enable:    true,
			NodeID:    "standby-node",
			Priority:  ha.PrioritySecondary,
			Secret:    sec,
		},
	})
	if err != nil {
		t.Fatalf("ha.NewManager: %v", err)
	}

	srv, err := api.NewServer(api.Config{
		DataDir:   dir,
		Store:     store,
		HAManager: haMgr,
		Version:   "v0.11.0-test",
	})
	if err != nil {
		t.Fatalf("api.NewServer: %v", err)
	}
	e := newAuthedEcho(t, srv)

	// 1. In Standby mode: /api/health returns 200 OK, /api/health?ha=active returns 503 Service Unavailable
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/health expected 200, got %d", rec.Code)
	}

	reqActive := httptest.NewRequest(http.MethodGet, "/api/health?ha=active", nil)
	recActive := httptest.NewRecorder()
	e.ServeHTTP(recActive, reqActive)
	if recActive.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /api/health?ha=active on Standby expected 503, got %d: %s", recActive.Code, recActive.Body.String())
	}

	// 2. Mutating topology endpoint (POST /api/nodes) is blocked with 409 Conflict on Standby
	nodePayload := `{"Name":"TestNode","IP":"192.168.1.50"}`
	reqNode := httptest.NewRequest(http.MethodPost, "/api/nodes", bytes.NewReader([]byte(nodePayload)))
	reqNode.Header.Set("Content-Type", "application/json")
	recNode := httptest.NewRecorder()
	e.ServeHTTP(recNode, reqNode)
	if recNode.Code != http.StatusConflict {
		t.Fatalf("POST /api/nodes on Standby expected 409 Conflict, got %d: %s", recNode.Code, recNode.Body.String())
	}

	// 3. Admin HA secret generation & HA config update ARE permitted on Standby
	reqGen := httptest.NewRequest(http.MethodPost, "/api/ha/secret/generate", nil)
	recGen := httptest.NewRecorder()
	e.ServeHTTP(recGen, reqGen)
	if recGen.Code != http.StatusOK {
		t.Fatalf("POST /api/ha/secret/generate expected 200, got %d", recGen.Code)
	}

	// 4. Force-switchover on isolated Standby promotes to Active -> /api/health?ha=active becomes 200 OK!
	reqSw := httptest.NewRequest(http.MethodPost, "/api/ha/switchover", nil)
	recSw := httptest.NewRecorder()
	e.ServeHTTP(recSw, reqSw)
	if recSw.Code != http.StatusOK {
		t.Fatalf("POST /api/ha/switchover expected 200, got %d: %s", recSw.Code, recSw.Body.String())
	}

	reqActive2 := httptest.NewRequest(http.MethodGet, "/api/health?ha=active", nil)
	recActive2 := httptest.NewRecorder()
	e.ServeHTTP(recActive2, reqActive2)
	if recActive2.Code != http.StatusOK {
		t.Fatalf("GET /api/health?ha=active after promotion expected 200, got %d", recActive2.Code)
	}

	// 5. /api/system/info includes live HA status
	reqInfo := httptest.NewRequest(http.MethodGet, "/api/system/info", nil)
	recInfo := httptest.NewRecorder()
	e.ServeHTTP(recInfo, reqInfo)
	if recInfo.Code != http.StatusOK {
		t.Fatalf("GET /api/system/info expected 200, got %d", recInfo.Code)
	}
	var infoMap map[string]any
	if err := json.Unmarshal(recInfo.Body.Bytes(), &infoMap); err != nil {
		t.Fatalf("unmarshal system info: %v", err)
	}
	haField, ok := infoMap["ha"].(map[string]any)
	if !ok || haField["role"] != ha.RoleActive {
		t.Errorf("expected system/info.ha.role=active, got %+v", infoMap["ha"])
	}

	// Cleanup context check
	_ = haMgr.UpdateConfig(context.Background(), ha.Config{Enable: false})
}
