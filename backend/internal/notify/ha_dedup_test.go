package notify_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
	"github.com/twsnmp/twsnmpneo/backend/internal/notify"
)

func TestNotifyDeduplicationAcrossFailover(t *testing.T) {
	var webhookHits atomic.Int32
	whSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer whSrv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dir1 := t.TempDir()
	store1, err := bbolt.New(filepath.Join(dir1, "twsnmpneo.db"))
	if err != nil {
		t.Fatalf("store1: %v", err)
	}
	defer store1.Close()

	_ = store1.SaveNotifyConf(ctx, &datastore.NotifyConfEnt{
		Level:         "warn",
		Interval:      1,
		WebHookNotify: whSrv.URL,
	})

	// Add a critical event on Active BEFORE starting notify (within Interval=1m window)
	evTime := time.Now().Add(-10 * time.Second).UnixNano()
	_ = store1.AddEventLog(ctx, &datastore.EventLogEnt{
		Time:     evTime,
		Type:     "polling",
		Level:    "high",
		NodeName: "Router-1",
		Event:    "Ping failed",
	})

	mgr1 := notify.Start(ctx, store1, nil)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if webhookHits.Load() >= 1 && store1.GetLastNotifyTime() >= evTime {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if webhookHits.Load() != 1 {
		t.Fatalf("expected Active notify to send 1 webhook, got %d", webhookHits.Load())
	}
	mgr1.SetPaused(true)

	// Replicate DB snapshot to Standby and promote Standby -> historical alert must NOT re-fire!
	snapPath := filepath.Join(t.TempDir(), "snap.db")
	if _, err := store1.BackupDB(ctx, snapPath, false); err != nil {
		t.Fatalf("BackupDB: %v", err)
	}

	dir2 := t.TempDir()
	store2, err := bbolt.New(filepath.Join(dir2, "twsnmpneo.db"))
	if err != nil {
		t.Fatalf("store2: %v", err)
	}
	defer store2.Close()

	mgr2 := notify.New(store2, nil)
	mgr2.SetPaused(true)
	mgr2.Start(ctx)

	if err := store2.SyncRestoreDB(snapPath); err != nil {
		t.Fatalf("SyncRestoreDB: %v", err)
	}

	// Promote Standby notify manager
	mgr2.SetPaused(false)
	time.Sleep(300 * time.Millisecond)
	if webhookHits.Load() != 1 {
		t.Fatalf("expected Standby promotion NOT to resend already-notified event, hits=%d", webhookHits.Load())
	}
}
