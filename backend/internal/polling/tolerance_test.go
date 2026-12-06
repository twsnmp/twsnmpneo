package polling

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

type stubPoller struct {
	state string
	msg   string
}

func (s *stubPoller) Poll(_ context.Context, _ *datastore.PollingEnt, _ *datastore.NodeEnt) (*Result, error) {
	return &Result{
		State:   s.state,
		Message: s.msg,
	}, nil
}

func TestPollingManager_FailAndRepairTolerance(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := bbolt.New(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("failed to open bbolt: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	node := &datastore.NodeEnt{ID: "node-1", Name: "router-1", IP: "10.0.0.1", State: StateNormal}
	if err := store.SaveNode(ctx, node); err != nil {
		t.Fatalf("save node: %v", err)
	}

	p := &datastore.PollingEnt{
		ID:              "poll-1",
		Name:            "tolerance-test",
		NodeID:          "node-1",
		Type:            "stub",
		Level:           StateHigh,
		State:           StateNormal,
		PollInt:         60,
		FailTolerance:   2,
		RepairTolerance: 2,
	}
	if err := store.SavePolling(ctx, p); err != nil {
		t.Fatalf("save polling: %v", err)
	}

	mgr := NewManager(Config{Store: store})
	poller := &stubPoller{state: StateHigh, msg: "spike"}
	mgr.RegisterPoller("stub", poller)

	// 1st failure: within FailTolerance (2s) -> should stay Normal and set PendingState
	if _, err := mgr.ExecuteOne(ctx, p); err != nil {
		t.Fatalf("exec 1: %v", err)
	}
	got, _ := store.GetPolling(ctx, "poll-1")
	if got.State != StateNormal {
		t.Fatalf("expected StateNormal during tolerance window, got %s", got.State)
	}
	if got.PendingState != StateHigh || got.PendingSince == 0 {
		t.Fatalf("expected PendingState=high and PendingSince>0, got %+v", got)
	}

	// Spike clears before FailTolerance -> PendingState should reset
	poller.state = StateNormal
	poller.msg = "ok"
	if _, err := mgr.ExecuteOne(ctx, got); err != nil {
		t.Fatalf("exec 2: %v", err)
	}
	got, _ = store.GetPolling(ctx, "poll-1")
	if got.State != StateNormal || got.PendingState != "" || got.PendingSince != 0 {
		t.Fatalf("expected pending state reset after recovery, got %+v", got)
	}

	// Sustained failure exceeding FailTolerance
	poller.state = StateHigh
	poller.msg = "down"
	if _, err := mgr.ExecuteOne(ctx, got); err != nil {
		t.Fatalf("exec 3: %v", err)
	}
	time.Sleep(2100 * time.Millisecond)
	if _, err := mgr.ExecuteOne(ctx, got); err != nil {
		t.Fatalf("exec 4: %v", err)
	}
	got, _ = store.GetPolling(ctx, "poll-1")
	if got.State != StateHigh {
		t.Fatalf("expected StateHigh after FailTolerance elapsed, got %s", got.State)
	}
	if got.PendingState != "" || got.FailTime == 0 {
		t.Fatalf("expected FailTime set and PendingState cleared, got %+v", got)
	}

	// Recovery within RepairTolerance -> stays High with PendingState=normal
	poller.state = StateNormal
	poller.msg = "recovered"
	if _, err := mgr.ExecuteOne(ctx, got); err != nil {
		t.Fatalf("exec 5: %v", err)
	}
	got, _ = store.GetPolling(ctx, "poll-1")
	if got.State != StateHigh || got.PendingState != StateNormal {
		t.Fatalf("expected StateHigh with PendingState=normal, got %+v", got)
	}

	// Sustained recovery exceeding RepairTolerance -> transitions to StateRepair
	time.Sleep(2100 * time.Millisecond)
	if _, err := mgr.ExecuteOne(ctx, got); err != nil {
		t.Fatalf("exec 6: %v", err)
	}
	got, _ = store.GetPolling(ctx, "poll-1")
	if got.State != StateRepair {
		t.Fatalf("expected StateRepair after RepairTolerance elapsed, got %s", got.State)
	}
}
