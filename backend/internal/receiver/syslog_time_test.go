package receiver

import (
	"context"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/parquet"
	"gopkg.in/mcuadros/go-syslog.v2/format"
)

func TestSyslogHandleLogParts_UsesReceiveTime(t *testing.T) {
	pqStore, err := parquet.New(parquet.Config{
		Dir:            t.TempDir(),
		BufferSize:     100,
		BufferInterval: time.Minute,
	})
	if err != nil {
		t.Fatalf("failed to create parquet store: %v", err)
	}
	defer func() {
		_ = pqStore.Close()
	}()

	srv := NewSyslogServer(SyslogConfig{
		LogStore: pqStore,
	})

	// Simulate an RFC3164 parsed timestamp shifted +9 hours into the future (UTC interpretation of JST)
	before := time.Now().UnixNano()
	futureTS := time.Now().Add(9 * time.Hour).UTC()
	srv.handleLogParts(format.LogParts{
		"hostname":  "router01",
		"tag":       "mytag",
		"content":   "port up",
		"facility":  1,
		"severity":  6,
		"timestamp": futureTS,
	})
	after := time.Now().UnixNano()

	logs, err := pqStore.Query(context.Background(), parquet.LogFilter{
		Type:      "syslog",
		StartTime: before - int64(time.Second),
		EndTime:   after + int64(time.Second),
		Limit:     10,
	})
	if err != nil {
		t.Fatalf("query failed: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("expected 1 syslog record within receive-time window, got %d", len(logs))
	}
	if logs[0].Time < before || logs[0].Time > after {
		t.Errorf("expected stored Time between %d and %d, got %d", before, after, logs[0].Time)
	}
}
