package polling_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/parquet"
	"github.com/twsnmp/twsnmpneo/backend/internal/polling"
)

func setupLogPollingTestStore(t *testing.T) *parquet.Store {
	t.Helper()
	pqStore, err := parquet.New(parquet.Config{
		Dir:            t.TempDir(),
		BufferSize:     100,
		BufferInterval: time.Minute,
	})
	if err != nil {
		t.Fatalf("failed to create parquet store: %v", err)
	}
	t.Cleanup(func() {
		_ = pqStore.Close()
	})
	return pqStore
}

func TestArpLogPoller_CountsArpLogRecordsAndNewMAC(t *testing.T) {
	ctx := context.Background()
	pqStore := setupLogPollingTestStore(t)
	now := time.Now().UnixNano()

	newEnt := datastore.ArpLogEnt{
		Time:   now,
		State:  "New",
		IP:     "192.168.1.10",
		NewMAC: "AA:BB:CC:DD:EE:01",
	}
	changeEnt := datastore.ArpLogEnt{
		Time:   now,
		State:  "Change",
		IP:     "192.168.1.20",
		NewMAC: "AA:BB:CC:DD:EE:02",
		OldMAC: "AA:BB:CC:DD:EE:99",
	}
	newJSON, _ := json.Marshal(newEnt)
	changeJSON, _ := json.Marshal(changeEnt)

	_ = pqStore.WriteLog(&parquet.ParquetLogRecord{
		Time: now,
		Type: "arplog",
		Src:  newEnt.IP,
		Log:  string(newJSON),
	})
	_ = pqStore.WriteLog(&parquet.ParquetLogRecord{
		Time: now,
		Type: "arplog",
		Src:  changeEnt.IP,
		Log:  string(changeJSON),
	})

	poller := polling.NewArpLogPoller(nil, pqStore)

	// 1. Exact State filter "New" must count only New (not Change even though JSON has "NewMAC")
	resNew, err := poller.Poll(ctx, &datastore.PollingEnt{
		Type:    "arplog",
		Mode:    "",
		Filter:  "New",
		Script:  "count < 1",
		Level:   "warn",
		PollInt: 60,
	}, nil)
	if err != nil {
		t.Fatalf("arplog poll error: %v", err)
	}
	if resNew.State != polling.StateWarn {
		t.Fatalf("expected StateWarn when count=1 with script 'count < 1', got %s", resNew.State)
	}
	if resNew.Fields["count"] != float64(1) {
		t.Errorf("expected count=1, got %v", resNew.Fields["count"])
	}
	if resNew.Fields["MACs"] != float64(1) {
		t.Errorf("expected MACs=1 from NewMAC, got %v", resNew.Fields["MACs"])
	}
	if resNew.Fields["pattern"] != float64(1) {
		t.Errorf("expected pattern=1, got %v", resNew.Fields["pattern"])
	}

	// 2. Regex filter "New|Change" must match both records
	resBoth, err := poller.Poll(ctx, &datastore.PollingEnt{
		Type:    "arplog",
		Mode:    "stats",
		Filter:  "New|Change",
		Script:  "count == 2",
		Level:   "warn",
		PollInt: 60,
	}, nil)
	if err != nil {
		t.Fatalf("arplog regex poll error: %v", err)
	}
	if resBoth.State != polling.StateNormal {
		t.Fatalf("expected StateNormal when count=2, got %s", resBoth.State)
	}
	if resBoth.Fields["count"] != float64(2) || resBoth.Fields["MACs"] != float64(2) || resBoth.Fields["states"] != float64(2) {
		t.Errorf("unexpected stats fields: %v", resBoth.Fields)
	}
}

func TestSnmpTrapPoller_ParenthesizedParamsAndEmptyParams(t *testing.T) {
	ctx := context.Background()
	pqStore := setupLogPollingTestStore(t)
	now := time.Now().UnixNano()

	_ = pqStore.WriteLog(&parquet.ParquetLogRecord{
		Time: now,
		Type: "trap",
		Src:  "192.168.10.5(sw01)",
		Log:  `{"Time":1700000000,"FromAddress":"192.168.10.5(sw01)","TrapType":"linkDown","Variables":"ifIndex.1=1, ifDescr.1=eth0"}`,
	})
	_ = pqStore.WriteLog(&parquet.ParquetLogRecord{
		Time: now,
		Type: "trap",
		Src:  "192.168.10.6(sw02)",
		Log:  `{"Time":1700000000,"FromAddress":"192.168.10.6(sw02)","TrapType":"coldStart","Variables":"sysUpTime.0=10"}`,
	})

	poller := polling.NewSnmpTrapPoller(nil, pqStore)
	mgmtNode := &datastore.NodeEnt{ID: "mgmt", Name: "twsnmp", IP: "127.0.0.1"}

	// 1. Parenthesized FromAddress in Params must match literally (not fail due to regex parens)
	resParen, err := poller.Poll(ctx, &datastore.PollingEnt{
		Type:    "trap",
		Mode:    "count",
		Params:  "192.168.10.5(sw01)",
		Filter:  "linkDown",
		Script:  "count < 1",
		Level:   "low",
		PollInt: 60,
	}, mgmtNode)
	if err != nil {
		t.Fatalf("trap poll error: %v", err)
	}
	if resParen.State != polling.StateLow {
		t.Fatalf("expected StateLow when matching trap count=1, got %s (fields=%v)", resParen.State, resParen.Fields)
	}
	if resParen.Fields["count"] != float64(1) {
		t.Errorf("expected count=1, got %v", resParen.Fields["count"])
	}
	if resParen.Fields["froms"] != float64(1) || resParen.Fields["types"] != float64(1) || resParen.Fields["typeFroms"] != float64(1) {
		t.Errorf("unexpected trap stat fields: %v", resParen.Fields)
	}

	// 2. Empty Params on management node must count traps across all sources
	resAll, err := poller.Poll(ctx, &datastore.PollingEnt{
		Type:    "trap",
		Mode:    "count",
		Params:  "",
		Filter:  "linkDown|coldStart",
		Script:  "count == 2",
		Level:   "low",
		PollInt: 60,
	}, mgmtNode)
	if err != nil {
		t.Fatalf("trap poll all error: %v", err)
	}
	if resAll.State != polling.StateNormal || resAll.Fields["count"] != float64(2) {
		t.Fatalf("expected count=2 and StateNormal, got state=%s count=%v", resAll.State, resAll.Fields["count"])
	}
}

func TestSyslogPoller_TagFilterWithEmptyParamsAndPriContent(t *testing.T) {
	ctx := context.Background()
	pqStore := setupLogPollingTestStore(t)
	now := time.Now().UnixNano()

	// RFC3164-style syslog with hostname (not IP) as Src
	_ = pqStore.WriteLog(&parquet.ParquetLogRecord{
		Time: now,
		Type: "syslog",
		Src:  "router01",
		Log:  `{"facility":1,"severity":4,"hostname":"router01","tag":"MYTAG","content":"interface gig0/1 down"}`,
	})
	// RFC5424-style syslog with app_name
	_ = pqStore.WriteLog(&parquet.ParquetLogRecord{
		Time: now,
		Type: "syslog",
		Src:  "server02",
		Log:  `{"facility":16,"severity":3,"hostname":"server02","app_name":"authapp","message":"login failed"}`,
	})

	poller := polling.NewSyslogPoller(nil, pqStore)
	mgmtNode := &datastore.NodeEnt{ID: "mgmt", Name: "twsnmp", IP: "127.0.0.1"}

	// 1. count mode with empty Params and tag name in Filter
	resCount, err := poller.Poll(ctx, &datastore.PollingEnt{
		Type:    "syslog",
		Mode:    "count",
		Params:  "",
		Filter:  "MYTAG",
		Script:  "count < 1",
		Level:   "warn",
		PollInt: 60,
	}, mgmtNode)
	if err != nil {
		t.Fatalf("syslog count error: %v", err)
	}
	if resCount.State != polling.StateWarn || resCount.Fields["count"] != float64(1) {
		t.Fatalf("expected StateWarn and count=1 for MYTAG, got state=%s count=%v", resCount.State, resCount.Fields["count"])
	}

	// 2. pri mode must inspect RFC3164 content and RFC5424 app_name
	resPri, err := poller.Poll(ctx, &datastore.PollingEnt{
		Type:    "syslog",
		Mode:    "pri",
		Params:  "",
		Filter:  "gig0/1|authapp",
		Script:  "count == 2",
		Level:   "warn",
		PollInt: 60,
	}, mgmtNode)
	if err != nil {
		t.Fatalf("syslog pri error: %v", err)
	}
	if resPri.State != polling.StateNormal || resPri.Fields["count"] != float64(2) {
		t.Fatalf("expected StateNormal and count=2 in pri mode, got state=%s count=%v", resPri.State, resPri.Fields["count"])
	}
}
