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
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

func TestCredentialsAndSSHOpsRoutes(t *testing.T) {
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

	// 1. Create credential profile
	req := httptest.NewRequest(http.MethodPost, "/api/credentials", bytes.NewBufferString(`{
		"name": "Cisco-NetOps",
		"type": "ssh",
		"ssh_user": "netops",
		"password": "super-secret-password"
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("create credential failed: %d %s", rec.Code, rec.Body.String())
	}
	// Ensure password is never echoed back
	if strings.Contains(rec.Body.String(), "super-secret-password") || !strings.Contains(rec.Body.String(), `"has_password":true`) {
		t.Fatalf("credential masking failed: %s", rec.Body.String())
	}
	var credResp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &credResp)

	// 2. List credentials
	req = httptest.NewRequest(http.MethodGet, "/api/credentials", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Cisco-NetOps") {
		t.Fatalf("list credentials unexpected: %d %s", rec.Code, rec.Body.String())
	}

	// 3. List config backups (empty initially)
	req = httptest.NewRequest(http.MethodGet, "/api/ssh/backups", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list backups unexpected: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Fetch auto-generated SSH public key (and ensure no private key material is returned)
	req = httptest.NewRequest(http.MethodGet, "/api/ssh/public-key", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ssh-ed25519 ") || strings.Contains(rec.Body.String(), "PRIVATE KEY") {
		t.Fatalf("unexpected ssh public-key response: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Fetch read-only allowlist commands
	req = httptest.NewRequest(http.MethodGet, "/api/ssh/allowed-commands", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "show running-config") {
		t.Fatalf("unexpected allowed-commands response: %d %s", rec.Code, rec.Body.String())
	}

	// 6. Attempt arbitrary SSH command -> must be blocked with 403
	req = httptest.NewRequest(http.MethodPost, "/api/ssh/exec", bytes.NewBufferString(`{
		"node_ids": ["n1"],
		"command": "rm -rf /tmp/test"
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unapproved SSH command, got %d: %s", rec.Code, rec.Body.String())
	}

	// 7. Delete credential
	req = httptest.NewRequest(http.MethodDelete, "/api/credentials/"+credResp.ID, nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete credential unexpected: %d %s", rec.Code, rec.Body.String())
	}
}
