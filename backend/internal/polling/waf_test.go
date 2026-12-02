package polling

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/parquet"
	"github.com/twsnmp/twsnmpneo/backend/internal/waf"
)

type mockWAFSummaryProvider struct {
	status waf.WAFStatus
}

func (m *mockWAFSummaryProvider) GetSummary() waf.WAFStatus {
	return m.status
}

func TestWAFPoller_StatsMode(t *testing.T) {
	mockWAF := &mockWAFSummaryProvider{
		status: waf.WAFStatus{
			Mode:             "on",
			Active:           true,
			Checked:          100,
			Detected:         0,
			Blocked:          0,
			RateLimitedDrops: 0,
			RecentEventCount: 0,
		},
	}
	poller := NewWAFPoller(mockWAF, nil)
	ctx := context.Background()

	pe := &datastore.PollingEnt{
		ID:      "waf-stats-1",
		Type:    "waf",
		Mode:    "stats",
		Level:   "warn",
		PollInt: 60,
	}

	// 1st poll: no detections or blocks -> normal
	res, err := poller.Poll(ctx, pe, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.State != StateNormal {
		t.Fatalf("expected normal, got %s (%s)", res.State, res.Message)
	}
	if res.Fields["checked_delta"] != float64(100) {
		t.Fatalf("expected checked_delta 100, got %v", res.Fields["checked_delta"])
	}
	if res.Fields["active"] != float64(1) {
		t.Fatalf("expected active 1, got %v", res.Fields["active"])
	}

	// Simulate subsequent poll with previous Result saved and new blocked requests
	pe.Result = res.Fields
	mockWAF.status.Checked = 150
	mockWAF.status.Blocked = 3
	mockWAF.status.Detected = 1

	res2, err := poller.Poll(ctx, pe, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res2.State != StateWarn {
		t.Fatalf("expected warn on new blocks, got %s (%s)", res2.State, res2.Message)
	}
	if res2.Fields["checked_delta"] != float64(50) {
		t.Fatalf("expected checked_delta 50, got %v", res2.Fields["checked_delta"])
	}
	if res2.Fields["blocked_delta"] != float64(3) {
		t.Fatalf("expected blocked_delta 3, got %v", res2.Fields["blocked_delta"])
	}
	if res2.Fields["total_events_delta"] != float64(4) {
		t.Fatalf("expected total_events_delta 4, got %v", res2.Fields["total_events_delta"])
	}

	// Simulate counter reset (e.g. process restart or stats reset)
	pe.Result = res2.Fields
	mockWAF.status.Checked = 10
	mockWAF.status.Blocked = 0
	mockWAF.status.Detected = 0

	res3, err := poller.Poll(ctx, pe, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res3.State != StateNormal {
		t.Fatalf("expected normal after reset with 0 events, got %s", res3.State)
	}
	if res3.Fields["checked_delta"] != float64(10) {
		t.Fatalf("expected checked_delta 10 after reset, got %v", res3.Fields["checked_delta"])
	}
}

func TestWAFPoller_StatsScriptAndNilManager(t *testing.T) {
	pollerNil := NewWAFPoller(nil, nil)
	pe := &datastore.PollingEnt{
		ID:      "waf-nil",
		Type:    "waf",
		Mode:    "",
		Level:   "high",
		PollInt: 60,
		Script:  "if (active == 0) { setLevel('low'); false; } else { true; }",
	}
	res, err := pollerNil.Poll(context.Background(), pe, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Fields["mode"] != "off" || res.Fields["active"] != float64(0) {
		t.Fatalf("expected mode=off, active=0, got mode=%v active=%v", res.Fields["mode"], res.Fields["active"])
	}
	if lvl, _ := res.Fields["_level"].(string); lvl != "low" {
		t.Fatalf("expected _level=low from setLevel, got %v", res.Fields["_level"])
	}
}

func TestWAFPoller_LogMode(t *testing.T) {
	dir := t.TempDir()
	pqStore, err := parquet.New(parquet.Config{
		Dir:            dir,
		BufferSize:     1,
		BufferInterval: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("failed to create parquet store: %v", err)
	}
	defer func() { _ = pqStore.Close() }()

	now := time.Now()
	writeWAFRec := func(ts time.Time, action, ip, uri string, rules []int) {
		b, _ := json.Marshal(map[string]any{
			"action":    action,
			"client_ip": ip,
			"method":    "GET",
			"uri":       uri,
			"host":      "example.com",
			"rule_ids":  rules,
			"message":   "SQL Injection Attack",
		})
		if err := pqStore.WriteLog(&parquet.ParquetLogRecord{
			Time:      ts.UnixNano(),
			Timestamp: ts.UnixNano(),
			Type:      "waf",
			Src:       ip,
			Log:       string(b),
		}); err != nil {
			t.Fatalf("failed to write log: %v", err)
		}
	}

	writeWAFRec(now.Add(-10*time.Second), "blocked", "10.0.0.1", "/api/login", []int{942100})
	writeWAFRec(now.Add(-5*time.Second), "detected", "10.0.0.2", "/search", []int{941100})
	writeWAFRec(now.Add(-2*time.Second), "blocked", "10.0.0.1", "/admin", []int{942100, 949110})

	poller := NewWAFPoller(nil, pqStore)
	ctx := context.Background()

	// All WAF events
	peAll := &datastore.PollingEnt{
		ID:      "waf-log-all",
		Type:    "waf",
		Mode:    "log",
		Level:   "warn",
		PollInt: 60,
	}
	resAll, err := poller.Poll(ctx, peAll, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resAll.State != StateWarn {
		t.Fatalf("expected warn, got %s", resAll.State)
	}
	if resAll.Fields["count"] != float64(3) || resAll.Fields["blocked"] != float64(2) || resAll.Fields["detected"] != float64(1) {
		t.Fatalf("unexpected counts: %+v", resAll.Fields)
	}
	if resAll.Fields["unique_ips"] != float64(2) {
		t.Fatalf("expected unique_ips=2, got %v", resAll.Fields["unique_ips"])
	}

	// Filtered by action=blocked,rule=942100 and regex on /admin
	peFiltered := &datastore.PollingEnt{
		ID:      "waf-log-filtered",
		Type:    "waf",
		Mode:    "log",
		Params:  "action=blocked,rule=942100",
		Filter:  `/admin`,
		Level:   "high",
		PollInt: 60,
		Script:  "count == 0",
	}
	resFiltered, err := poller.Poll(ctx, peFiltered, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resFiltered.State != StateHigh {
		t.Fatalf("expected high, got %s", resFiltered.State)
	}
	if resFiltered.Fields["count"] != float64(1) {
		t.Fatalf("expected count=1, got %v", resFiltered.Fields["count"])
	}
}

func TestWAFPoller_InvalidMode(t *testing.T) {
	poller := NewWAFPoller(nil, nil)
	res, err := poller.Poll(context.Background(), &datastore.PollingEnt{
		Type: "waf",
		Mode: "invalid_mode",
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.State != StateUnknown {
		t.Fatalf("expected StateUnknown, got %s", res.State)
	}
}
