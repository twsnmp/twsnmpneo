package api_test

import (
	"context"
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

func TestAPIServer_ClearMapElements(t *testing.T) {
	dir := t.TempDir()
	store, err := bbolt.New(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	srv, err := api.NewServer(api.Config{
		Port:    9099,
		Debug:   true,
		Version: "v0.1.0-test",
		Store:   store,
	})
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	e := srv.GetEcho()

	loginAs := func(user, password string) string {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{"user": user, "password": password})
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(string(payload)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login as %s failed: %d %s", user, rec.Code, rec.Body.String())
		}
		var resp struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal login resp: %v", err)
		}
		return resp.Token
	}

	adminToken := loginAs("twsnmp", "twsnmp")

	// Create operator ("user") and "readonly" accounts via admin API
	createUser := func(username, password, role string) {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{
			"user":     username,
			"name":     username,
			"password": password,
			"role":     role,
		})
		req := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(string(payload)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("create user %s failed: %d %s", username, rec.Code, rec.Body.String())
		}
	}
	createUser("operator", "oppass123", "user")
	createUser("viewer", "viewpass123", "readonly")

	opToken := loginAs("operator", "oppass123")
	roToken := loginAs("viewer", "viewpass123")

	// Seed map elements
	ctx := context.Background()
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "n1", Name: "Router", IP: "10.0.0.1"})
	_ = store.SaveNetwork(ctx, &datastore.NetworkEnt{ID: "nw1", Name: "Switch", IP: "10.0.0.2"})
	_ = store.SaveDrawItem(ctx, &datastore.DrawItemEnt{ID: "it1", Type: 2, Text: "Note"})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l1", NodeID1: "n1", NodeID2: "NET:nw1"})
	_ = store.SavePolling(ctx, &datastore.PollingEnt{ID: "p1", NodeID: "n1", Name: "PING", Type: "ping"})

	// 1. Verify /api/system/info reports all map element counts
	req := httptest.NewRequest(http.MethodGet, "/api/system/info", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/system/info: %d %s", rec.Code, rec.Body.String())
	}
	var sysInfo map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &sysInfo); err != nil {
		t.Fatalf("unmarshal system info: %v", err)
	}
	for _, key := range []string{"node_count", "network_count", "draw_item_count", "line_count", "poll_count"} {
		if sysInfo[key] != float64(1) {
			t.Fatalf("expected %s == 1, got %v", key, sysInfo[key])
		}
	}

	// 2. Non-admin ("user" and "readonly") must be rejected with 403 Forbidden
	for _, tc := range []struct {
		name  string
		token string
	}{
		{"operator", opToken},
		{"readonly", roToken},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/map/clear", strings.NewReader(`{"confirm":"CLEAR MAP"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tc.token)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s expected 403, got %d: %s", tc.name, rec.Code, rec.Body.String())
		}
	}

	// 3. Admin with wrong confirmation phrase must be rejected with 400 Bad Request
	for _, body := range []string{`{}`, `{"confirm":""}`, `{"confirm":"clear map"}`, `{"confirm":"DELETE"}`} {
		req := httptest.NewRequest(http.MethodPost, "/api/map/clear", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s expected 400, got %d: %s", body, rec.Code, rec.Body.String())
		}
	}
	// Ensure data is still intact after failed attempts
	if nodes, _ := store.ListNodes(ctx); len(nodes) != 1 {
		t.Fatalf("expected node still present after rejected attempts, got %d", len(nodes))
	}

	// 4. Admin with exact confirmation phrase succeeds
	req = httptest.NewRequest(http.MethodPost, "/api/map/clear", strings.NewReader(`{"confirm":"CLEAR MAP","clear_polling_logs":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin clear, got %d: %s", rec.Code, rec.Body.String())
	}

	var clearResp struct {
		Status  string                   `json:"status"`
		Deleted datastore.ClearMapResult `json:"deleted"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &clearResp); err != nil {
		t.Fatalf("unmarshal clear resp: %v", err)
	}
	if clearResp.Status != "cleared" {
		t.Fatalf("expected status 'cleared', got %q", clearResp.Status)
	}
	if clearResp.Deleted.Nodes != 1 || clearResp.Deleted.Networks != 1 || clearResp.Deleted.DrawItems != 1 || clearResp.Deleted.Lines != 1 || clearResp.Deleted.Pollings != 1 {
		t.Fatalf("unexpected deleted summary: %+v", clearResp.Deleted)
	}

	// Verify all map elements are gone
	if nodes, _ := store.ListNodes(ctx); len(nodes) != 0 {
		t.Fatalf("expected 0 nodes, got %d", len(nodes))
	}
	if nws, _ := store.ListNetworks(ctx); len(nws) != 0 {
		t.Fatalf("expected 0 networks, got %d", len(nws))
	}
	if items, _ := store.ListDrawItems(ctx); len(items) != 0 {
		t.Fatalf("expected 0 draw items, got %d", len(items))
	}
	if lines, _ := store.ListLines(ctx); len(lines) != 0 {
		t.Fatalf("expected 0 lines, got %d", len(lines))
	}
	if polls, _ := store.ListPollings(ctx); len(polls) != 0 {
		t.Fatalf("expected 0 pollings, got %d", len(polls))
	}

	// Verify audit event log was recorded
	events, err := store.ListEventLogs(ctx, 10)
	if err != nil || len(events) == 0 {
		t.Fatalf("expected audit event log recorded, got %d (err=%v)", len(events), err)
	}
	found := false
	for _, ev := range events {
		if ev.Type == "user" && ev.Level == "warn" && strings.Contains(ev.Event, "twsnmp") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected warn user audit event log mentioning 'twsnmp', got %+v", events)
	}
}
