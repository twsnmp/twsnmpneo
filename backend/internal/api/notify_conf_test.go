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
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

func TestNotifyConfPasswordMasking(t *testing.T) {
	dir := t.TempDir()
	store, err := bbolt.New(filepath.Join(dir, "twsnmpneo.db"))
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	server, err := api.NewServer(api.Config{
		Store:   store,
		Version: "v0.1.0-test",
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	e := newAuthedEcho(t, server)
	ctx := context.Background()

	type notifyResp struct {
		Provider    string `json:"Provider"`
		MailServer  string `json:"MailServer"`
		User        string `json:"User"`
		Password    string `json:"Password"`
		MailFrom    string `json:"MailFrom"`
		MailTo      string `json:"MailTo"`
		Subject     string `json:"Subject"`
		HasPassword bool   `json:"HasPassword"`
	}

	postConf := func(conf datastore.NotifyConfEnt) notifyResp {
		t.Helper()
		body, _ := json.Marshal(conf)
		req := httptest.NewRequest(http.MethodPost, "/api/notify/conf", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /api/notify/conf returned %d: %s", rec.Code, rec.Body.String())
		}
		var resp notifyResp
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal POST response: %v", err)
		}
		return resp
	}

	getConf := func() notifyResp {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/notify/conf", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/notify/conf returned %d: %s", rec.Code, rec.Body.String())
		}
		var resp notifyResp
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal GET response: %v", err)
		}
		return resp
	}

	// 1. Save initial SMTP password; response must mask Password and set HasPassword=true.
	saved := postConf(datastore.NotifyConfEnt{
		Provider:   "smtp",
		MailServer: "smtp.example.com:587",
		User:       "alice@example.com",
		Password:   "s3cr3t!",
		MailFrom:   "from@example.com",
		MailTo:     "to@example.com",
	})
	if saved.Password != "" {
		t.Errorf("POST response leaked Password: %q", saved.Password)
	}
	if !saved.HasPassword {
		t.Errorf("POST response expected HasPassword=true")
	}

	// 2. GET must mask Password and report HasPassword=true.
	got := getConf()
	if got.Password != "" {
		t.Errorf("GET response leaked Password: %q", got.Password)
	}
	if !got.HasPassword {
		t.Errorf("GET response expected HasPassword=true")
	}

	// 3. Updating non-auth fields with empty Password must preserve stored password.
	updated := postConf(datastore.NotifyConfEnt{
		Provider:   "smtp",
		MailServer: "smtp.example.com:587",
		User:       "alice@example.com",
		Password:   "",
		MailFrom:   "from@example.com",
		MailTo:     "to@example.com",
		Subject:    "Updated Subject",
	})
	if updated.Password != "" || !updated.HasPassword {
		t.Errorf("POST update expected masked Password and HasPassword=true, got %+v", updated)
	}
	stored, _ := store.GetNotifyConf(ctx)
	if stored.Password != "s3cr3t!" {
		t.Errorf("stored Password = %q, want %q", stored.Password, "s3cr3t!")
	}

	// 4. Changing MailServer with empty Password must NOT reuse the old password.
	changedServer := postConf(datastore.NotifyConfEnt{
		Provider:   "smtp",
		MailServer: "other.example.com:587",
		User:       "alice@example.com",
		Password:   "",
	})
	if changedServer.HasPassword {
		t.Errorf("expected HasPassword=false after changing MailServer with empty password")
	}
	stored, _ = store.GetNotifyConf(ctx)
	if stored.Password != "" {
		t.Errorf("expected stored Password cleared after changing MailServer, got %q", stored.Password)
	}

	// 5. Re-save password, then change User with empty Password -> must clear stored password.
	_ = postConf(datastore.NotifyConfEnt{
		Provider:   "smtp",
		MailServer: "other.example.com:587",
		User:       "alice@example.com",
		Password:   "pw2",
	})
	changedUser := postConf(datastore.NotifyConfEnt{
		Provider:   "smtp",
		MailServer: "other.example.com:587",
		User:       "bob@example.com",
		Password:   "",
	})
	if changedUser.HasPassword {
		t.Errorf("expected HasPassword=false after changing User with empty password")
	}
	stored, _ = store.GetNotifyConf(ctx)
	if stored.Password != "" {
		t.Errorf("expected stored Password cleared after changing User, got %q", stored.Password)
	}
}
