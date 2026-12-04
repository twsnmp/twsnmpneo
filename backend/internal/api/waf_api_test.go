package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/api"
	"github.com/twsnmp/twsnmpneo/backend/internal/auth"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/waf"
	"golang.org/x/crypto/bcrypt"
)

func setupWAFAPITest(t *testing.T) (datastore.DataStore, *waf.Manager, *api.Server, func()) {
	t.Helper()
	bStore, pqStore, mcpSrv, cleanup := setupTestAPIEnv(t)

	ctx := context.Background()
	wafMgr, err := waf.NewManager(ctx, bStore, pqStore)
	if err != nil {
		cleanup()
		t.Fatalf("waf.NewManager: %v", err)
	}
	authMgr, err := auth.NewManager(bStore)
	if err != nil {
		cleanup()
		t.Fatalf("auth.NewManager: %v", err)
	}
	// Seed admin, user, readonly accounts
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	for _, u := range []*datastore.UserEnt{
		{User: "admin", Name: "Admin", PasswordHash: string(hash), Role: "admin"},
		{User: "opuser", Name: "Operator", PasswordHash: string(hash), Role: "user"},
		{User: "viewer", Name: "Viewer", PasswordHash: string(hash), Role: "readonly"},
	} {
		if err := bStore.SaveUser(ctx, u); err != nil {
			cleanup()
			t.Fatalf("SaveUser(%s): %v", u.User, err)
		}
	}

	srv, err := api.NewServer(api.Config{
		Store:       bStore,
		LogStore:    pqStore,
		MCPServer:   mcpSrv,
		AuthManager: authMgr,
		WAFManager:  wafMgr,
	})
	if err != nil {
		cleanup()
		t.Fatalf("api.NewServer: %v", err)
	}
	return bStore, wafMgr, srv, cleanup
}

func loginForTest(t *testing.T, srv *api.Server, user, pass string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"user": user, "password": pass})
	req := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:50000"
	rec := httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login(%s) failed: %d %s", user, rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	tok, _ := resp["token"].(string)
	if tok == "" {
		t.Fatalf("empty token for %s", user)
	}
	return tok
}

func TestWAFAPI_RBACAndConfigHotReload(t *testing.T) {
	_, wafMgr, srv, cleanup := setupWAFAPITest(t)
	defer cleanup()

	adminTok := loginForTest(t, srv, "admin", "secret")
	userTok := loginForTest(t, srv, "opuser", "secret")
	viewTok := loginForTest(t, srv, "viewer", "secret")

	// 1. All authenticated roles can GET /api/waf/status
	for _, tok := range []string{adminTok, userTok, viewTok} {
		req := httptest.NewRequest(http.MethodGet, "/api/waf/status", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		srv.GetEcho().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("GET /api/waf/status expected 200, got %d", rec.Code)
		}
	}

	// 2. Non-admin roles get 403 on GET/POST /api/waf/config
	for _, tok := range []string{userTok, viewTok} {
		req := httptest.NewRequest(http.MethodGet, "/api/waf/config", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		srv.GetEcho().ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("non-admin GET /api/waf/config expected 403, got %d", rec.Code)
		}

		reqPost := httptest.NewRequest(http.MethodPost, "/api/waf/config", bytes.NewBufferString(`{"Mode":"on"}`))
		reqPost.Header.Set("Authorization", "Bearer "+tok)
		reqPost.Header.Set("Content-Type", "application/json")
		recPost := httptest.NewRecorder()
		srv.GetEcho().ServeHTTP(recPost, reqPost)
		if recPost.Code != http.StatusForbidden {
			t.Errorf("non-admin POST /api/waf/config expected 403, got %d", recPost.Code)
		}
	}

	// 3. Invalid CIDR is rejected with 400
	badReq := httptest.NewRequest(http.MethodPost, "/api/waf/config", bytes.NewBufferString(`{"Mode":"on","TrustedProxies":["not-an-ip"]}`))
	badReq.Header.Set("Authorization", "Bearer "+adminTok)
	badReq.Header.Set("Content-Type", "application/json")
	badRec := httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid CIDR, got %d", badRec.Code)
	}

	// 4. Admin enables WAF Mode="on"
	conf := datastore.DefaultWAFConf()
	conf.Mode = "on"
	confBytes, _ := json.Marshal(conf)
	okReq := httptest.NewRequest(http.MethodPost, "/api/waf/config", bytes.NewReader(confBytes))
	okReq.Header.Set("Authorization", "Bearer "+adminTok)
	okReq.Header.Set("Content-Type", "application/json")
	okRec := httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("admin POST /api/waf/config expected 200, got %d %s", okRec.Code, okRec.Body.String())
	}
	if !wafMgr.GetSummary().Active {
		t.Fatalf("expected WAF to be active after hot-reload")
	}

	// 5. Unauthenticated SQLi on /api/login is blocked (403)
	sqliReq := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"user":"admin' OR '1'='1","password":"x"}`))
	sqliReq.Header.Set("Content-Type", "application/json")
	sqliReq.RemoteAddr = "203.0.113.50:12345"
	sqliRec := httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(sqliRec, sqliReq)
	if sqliRec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for SQLi on /api/login, got %d", sqliRec.Code)
	}

	// 6. Authenticated operational route (e.g. /api/ai/ask with script/SQL-like prompt) is NOT blocked by TWSNMP preset
	aiBody := `{"system":"Analyze","prompt":"SELECT * FROM logs WHERE msg LIKE '%<script>%'"}`
	aiReq := httptest.NewRequest(http.MethodPost, "/api/ai/ask", bytes.NewBufferString(aiBody))
	aiReq.Header.Set("Authorization", "Bearer "+adminTok)
	aiReq.Header.Set("Content-Type", "application/json")
	aiReq.RemoteAddr = "203.0.113.50:12345"
	aiRec := httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(aiRec, aiReq)
	if aiRec.Code == http.StatusForbidden {
		t.Errorf("expected authenticated /api/ai/ask not to be blocked by WAF (got 403)")
	}

	// 7. Authenticated POST /api/ha/config with IP-based peer_url is NOT blocked by rule 931100
	haBody := `{"enable":true,"priority":"primary","peer_url":"https://192.168.1.43:443","witness_ips":"192.168.1.1"}`
	haReq := httptest.NewRequest(http.MethodPost, "/api/ha/config", bytes.NewBufferString(haBody))
	haReq.Header.Set("Authorization", "Bearer "+adminTok)
	haReq.Header.Set("Content-Type", "application/json")
	haReq.RemoteAddr = "127.0.0.1:50000"
	haRec := httptest.NewRecorder()
	srv.GetEcho().ServeHTTP(haRec, haReq)
	if haRec.Code == http.StatusForbidden {
		t.Errorf("expected authenticated /api/ha/config not to be blocked by WAF (got 403: %s)", haRec.Body.String())
	}
}
