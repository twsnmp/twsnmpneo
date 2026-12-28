package bbolt_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

func setupTestStore(t *testing.T) (*bbolt.Store, func()) {
	t.Helper()
	dir, err := os.MkdirTemp("", "twsnmpneo-bbolt-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	dbPath := filepath.Join(dir, "test.db")
	store, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}

	cleanup := func() {
		_ = store.Close()
		_ = os.RemoveAll(dir)
	}
	return store, cleanup
}

func TestStore_NodeOperations(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	// 1. Save and Get
	node := &datastore.NodeEnt{
		Name:     "Test Router",
		IP:       "192.168.1.1",
		SnmpMode: "v2c",
	}
	if err := store.SaveNode(ctx, node); err != nil {
		t.Fatalf("save node failed: %v", err)
	}
	if node.ID == "" {
		t.Fatal("expected node.ID to be populated")
	}

	got, err := store.GetNode(ctx, node.ID)
	if err != nil {
		t.Fatalf("get node failed: %v", err)
	}
	if got.Name != "Test Router" || got.IP != "192.168.1.1" {
		t.Errorf("unexpected node data: %+v", got)
	}

	// 2. List
	nodes, err := store.ListNodes(ctx)
	if err != nil {
		t.Fatalf("list nodes failed: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(nodes))
	}

	// 3. Delete
	if err := store.DeleteNode(ctx, node.ID); err != nil {
		t.Fatalf("delete node failed: %v", err)
	}
	_, err = store.GetNode(ctx, node.ID)
	if err != datastore.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestStore_LineOperations(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	line := &datastore.LineEnt{
		NodeID1: "n1",
		NodeID2: "n2",
		Width:   2,
	}
	if err := store.SaveLine(ctx, line); err != nil {
		t.Fatalf("save line failed: %v", err)
	}

	got, err := store.GetLine(ctx, line.ID)
	if err != nil {
		t.Fatalf("get line failed: %v", err)
	}
	if got.NodeID1 != "n1" || got.Width != 2 {
		t.Errorf("unexpected line data: %+v", got)
	}

	lines, err := store.ListLines(ctx)
	if err != nil || len(lines) != 1 {
		t.Fatalf("list lines failed: %v, count=%d", err, len(lines))
	}

	if err := store.DeleteLine(ctx, line.ID); err != nil {
		t.Fatalf("delete line failed: %v", err)
	}
	_, err = store.GetLine(ctx, line.ID)
	if err != datastore.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestStore_NetworkOperations(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	nw := &datastore.NetworkEnt{
		Name: "Core Switch",
		IP:   "10.0.0.1",
	}
	if err := store.SaveNetwork(ctx, nw); err != nil {
		t.Fatalf("save network failed: %v", err)
	}

	got, err := store.GetNetwork(ctx, nw.ID)
	if err != nil {
		t.Fatalf("get network failed: %v", err)
	}
	if got.Name != "Core Switch" {
		t.Errorf("unexpected network data: %+v", got)
	}

	list, err := store.ListNetworks(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list networks failed: %v, count=%d", err, len(list))
	}

	if err := store.DeleteNetwork(ctx, nw.ID); err != nil {
		t.Fatalf("delete network failed: %v", err)
	}
	_, err = store.GetNetwork(ctx, nw.ID)
	if err != datastore.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestStore_DrawItemOperations(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	item := &datastore.DrawItemEnt{
		Type: datastore.DrawItemTypeRect,
		Text: "Server Rack A",
	}
	if err := store.SaveDrawItem(ctx, item); err != nil {
		t.Fatalf("save draw item failed: %v", err)
	}

	got, err := store.GetDrawItem(ctx, item.ID)
	if err != nil {
		t.Fatalf("get draw item failed: %v", err)
	}
	if got.Text != "Server Rack A" {
		t.Errorf("unexpected draw item data: %+v", got)
	}

	items, err := store.ListDrawItems(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("list draw items failed: %v, count=%d", err, len(items))
	}

	if err := store.DeleteDrawItem(ctx, item.ID); err != nil {
		t.Fatalf("delete draw item failed: %v", err)
	}
	_, err = store.GetDrawItem(ctx, item.ID)
	if err != datastore.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestStore_PollingOperations(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	p := &datastore.PollingEnt{
		Name:    "Ping",
		NodeID:  "node-1",
		Type:    "ping",
		PollInt: 60,
	}
	if err := store.SavePolling(ctx, p); err != nil {
		t.Fatalf("save polling failed: %v", err)
	}

	got, err := store.GetPolling(ctx, p.ID)
	if err != nil {
		t.Fatalf("get polling failed: %v", err)
	}
	if got.Name != "Ping" || got.Type != "ping" {
		t.Errorf("unexpected polling data: %+v", got)
	}

	list, err := store.ListPollings(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list pollings failed: %v, count=%d", err, len(list))
	}

	if err := store.DeletePolling(ctx, p.ID); err != nil {
		t.Fatalf("delete polling failed: %v", err)
	}
	_, err = store.GetPolling(ctx, p.ID)
	if err != datastore.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestStore_Configs(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	// MapConf
	mapConf, err := store.GetMapConf(ctx)
	if err != nil {
		t.Fatalf("get default map conf failed: %v", err)
	}
	if mapConf.MapName != "TWSNMP NEO" {
		t.Errorf("unexpected default map name: %s", mapConf.MapName)
	}
	mapConf.MapName = "Custom Map"
	if err := store.SaveMapConf(ctx, mapConf); err != nil {
		t.Fatalf("save map conf failed: %v", err)
	}
	gotMap, _ := store.GetMapConf(ctx)
	if gotMap.MapName != "Custom Map" {
		t.Errorf("expected Custom Map, got %s", gotMap.MapName)
	}

	// NotifyConf
	notifyConf := &datastore.NotifyConfEnt{
		Provider: "smtp",
		Subject:  "Alert Notification",
	}
	if err := store.SaveNotifyConf(ctx, notifyConf); err != nil {
		t.Fatalf("save notify conf failed: %v", err)
	}
	gotNotify, _ := store.GetNotifyConf(ctx)
	if gotNotify.Subject != "Alert Notification" {
		t.Errorf("expected Alert Notification, got %s", gotNotify.Subject)
	}

	// LocConf
	locConf := &datastore.LocConfEnt{
		Center: "139.69,35.68",
		Zoom:   12,
	}
	if err := store.SaveLocConf(ctx, locConf); err != nil {
		t.Fatalf("save loc conf failed: %v", err)
	}
	gotLoc, _ := store.GetLocConf(ctx)
	if gotLoc.Center != "139.69,35.68" {
		t.Errorf("expected 139.69,35.68, got %s", gotLoc.Center)
	}
}

func TestStore_EventLogs(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	ev1 := &datastore.EventLogEnt{
		Time:     time.Now().UnixNano() - 1000,
		Type:     "node",
		Level:    "warn",
		NodeName: "Node A",
		Event:    "High CPU",
	}
	ev2 := &datastore.EventLogEnt{
		Time:     time.Now().UnixNano(),
		Type:     "node",
		Level:    "high",
		NodeName: "Node B",
		Event:    "Ping Timeout",
	}
	if err := store.AddEventLog(ctx, ev1); err != nil {
		t.Fatalf("add ev1 failed: %v", err)
	}
	if err := store.AddEventLog(ctx, ev2); err != nil {
		t.Fatalf("add ev2 failed: %v", err)
	}

	logs, err := store.ListEventLogs(ctx, 10)
	if err != nil {
		t.Fatalf("list event logs failed: %v", err)
	}
	if len(logs) != 2 {
		t.Fatalf("expected 2 logs, got %d", len(logs))
	}
	// Descending order check (latest first)
	if logs[0].Event != "Ping Timeout" {
		t.Errorf("expected first log to be Ping Timeout, got %s", logs[0].Event)
	}

	// Query with level filter
	qHigh, err := store.QueryEventLogs(ctx, datastore.EventLogFilter{Level: "high"})
	if err != nil || len(qHigh) != 1 || qHigh[0].Event != "Ping Timeout" {
		t.Fatalf("query high level logs failed: %v, count=%d", err, len(qHigh))
	}

	// Query with normal level should include both normal and repair
	evNormal := &datastore.EventLogEnt{
		Time:     time.Now().UnixNano() + 1000,
		Type:     "polling",
		Level:    "normal",
		NodeName: "Node C",
		Event:    "Status Normal",
	}
	evRepair := &datastore.EventLogEnt{
		Time:     time.Now().UnixNano() + 2000,
		Type:     "polling",
		Level:    "repair",
		NodeName: "Node B",
		Event:    "Ping Repaired",
	}
	if err := store.AddEventLog(ctx, evNormal); err != nil {
		t.Fatalf("add evNormal failed: %v", err)
	}
	if err := store.AddEventLog(ctx, evRepair); err != nil {
		t.Fatalf("add evRepair failed: %v", err)
	}
	qNormal, err := store.QueryEventLogs(ctx, datastore.EventLogFilter{Level: "normal"})
	if err != nil || len(qNormal) != 2 {
		t.Fatalf("query normal level logs failed: err=%v, count=%d (expected 2)", err, len(qNormal))
	}

	// Query with keyword filter
	qCPU, err := store.QueryEventLogs(ctx, datastore.EventLogFilter{Filter: "CPU"})
	if err != nil || len(qCPU) != 1 || qCPU[0].Event != "High CPU" {
		t.Fatalf("query keyword filter logs failed: %v, count=%d", err, len(qCPU))
	}

	// Delete all event logs
	if err := store.DeleteEventLogs(ctx); err != nil {
		t.Fatalf("delete event logs failed: %v", err)
	}
	delLogs, err := store.ListEventLogs(ctx, 10)
	if err != nil || len(delLogs) != 0 {
		t.Fatalf("expected 0 logs after delete, got %d (err=%v)", len(delLogs), err)
	}
}

func TestStore_CleanOldEventLogs(t *testing.T) {
	dir, err := os.MkdirTemp("", "twsnmpneo-event-clean-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(dir)

	store, err := bbolt.New(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	ctx := context.Background()

	// 1. Insert 3 logs: 40 days ago, 5 days ago, and now
	oldEv := &datastore.EventLogEnt{
		Time:     time.Now().AddDate(0, 0, -40).UnixNano(),
		Type:     "system",
		Level:    "warn",
		NodeName: "Server-Old",
		Event:    "Old event 40 days ago",
	}
	recentEv := &datastore.EventLogEnt{
		Time:     time.Now().AddDate(0, 0, -5).UnixNano(),
		Type:     "system",
		Level:    "info",
		NodeName: "Server-Recent",
		Event:    "Recent event 5 days ago",
	}
	nowEv := &datastore.EventLogEnt{
		Time:     time.Now().UnixNano(),
		Type:     "polling",
		Level:    "high",
		NodeName: "Server-Now",
		Event:    "Event right now",
	}

	for _, ev := range []*datastore.EventLogEnt{oldEv, recentEv, nowEv} {
		if err := store.AddEventLog(ctx, ev); err != nil {
			t.Fatalf("add event log: %v", err)
		}
	}

	count, _ := store.CountEventLogs(ctx)
	if count != 3 {
		t.Fatalf("expected 3 event logs before clean, got %d", count)
	}

	// 2. Clean logs older than 30 days
	deleted, err := store.CleanOldEventLogs(ctx, 30)
	if err != nil {
		t.Fatalf("CleanOldEventLogs failed: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("expected 1 deleted log, got %d", deleted)
	}

	// 3. Verify remaining logs
	remaining, err := store.ListEventLogs(ctx, 10)
	if err != nil {
		t.Fatalf("list event logs: %v", err)
	}
	if len(remaining) != 2 {
		t.Fatalf("expected 2 remaining logs, got %d", len(remaining))
	}
	for _, ev := range remaining {
		if ev.Event == "Old event 40 days ago" {
			t.Errorf("found old event that should have been deleted: %s", ev.Event)
		}
	}

	// 4. Test days <= 0 (noop)
	noopDel, err := store.CleanOldEventLogs(ctx, 0)
	if err != nil || noopDel != 0 {
		t.Fatalf("expected 0 deleted with days=0, got %d (err=%v)", noopDel, err)
	}
}

func TestStore_PersistenceReload(t *testing.T) {
	dir, err := os.MkdirTemp("", "twsnmpneo-persist-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(dir)
	dbPath := filepath.Join(dir, "persist.db")
	ctx := context.Background()

	// 1. Open and write
	store1, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("open store1 failed: %v", err)
	}
	_ = store1.SaveNode(ctx, &datastore.NodeEnt{ID: "n1", Name: "Server 1"})
	_ = store1.Close()

	// 2. Re-open and verify
	store2, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("open store2 failed: %v", err)
	}
	defer store2.Close()

	n, err := store2.GetNode(ctx, "n1")
	if err != nil {
		t.Fatalf("get node after reload failed: %v", err)
	}
	if n.Name != "Server 1" {
		t.Errorf("expected Server 1, got %s", n.Name)
	}
}

func TestStore_ErrorCases(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	// nil params
	if err := store.SaveNode(ctx, nil); err != datastore.ErrInvalidParams {
		t.Errorf("expected ErrInvalidParams, got %v", err)
	}
	if err := store.DeleteNode(ctx, ""); err != datastore.ErrInvalidID {
		t.Errorf("expected ErrInvalidID, got %v", err)
	}
	if err := store.SaveLine(ctx, nil); err != datastore.ErrInvalidParams {
		t.Errorf("expected ErrInvalidParams, got %v", err)
	}
	if err := store.DeleteLine(ctx, ""); err != datastore.ErrInvalidID {
		t.Errorf("expected ErrInvalidID, got %v", err)
	}
	if err := store.SaveNetwork(ctx, nil); err != datastore.ErrInvalidParams {
		t.Errorf("expected ErrInvalidParams, got %v", err)
	}
	if err := store.DeleteNetwork(ctx, ""); err != datastore.ErrInvalidID {
		t.Errorf("expected ErrInvalidID, got %v", err)
	}
	if err := store.SaveDrawItem(ctx, nil); err != datastore.ErrInvalidParams {
		t.Errorf("expected ErrInvalidParams, got %v", err)
	}
	if err := store.DeleteDrawItem(ctx, ""); err != datastore.ErrInvalidID {
		t.Errorf("expected ErrInvalidID, got %v", err)
	}
	if err := store.SavePolling(ctx, nil); err != datastore.ErrInvalidParams {
		t.Errorf("expected ErrInvalidParams, got %v", err)
	}
	if err := store.DeletePolling(ctx, ""); err != datastore.ErrInvalidID {
		t.Errorf("expected ErrInvalidID, got %v", err)
	}
	if err := store.SaveMapConf(ctx, nil); err != datastore.ErrInvalidParams {
		t.Errorf("expected ErrInvalidParams, got %v", err)
	}
	if err := store.SaveNotifyConf(ctx, nil); err != datastore.ErrInvalidParams {
		t.Errorf("expected ErrInvalidParams, got %v", err)
	}
	if err := store.SaveLocConf(ctx, nil); err != datastore.ErrInvalidParams {
		t.Errorf("expected ErrInvalidParams, got %v", err)
	}
	if err := store.AddEventLog(ctx, nil); err != datastore.ErrInvalidParams {
		t.Errorf("expected ErrInvalidParams, got %v", err)
	}

	// not found cases
	if _, err := store.GetLine(ctx, "nonexistent"); err != datastore.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
	if _, err := store.GetNetwork(ctx, "nonexistent"); err != datastore.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
	if _, err := store.GetDrawItem(ctx, "nonexistent"); err != datastore.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
	if _, err := store.GetPolling(ctx, "nonexistent"); err != datastore.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestStore_DeleteNodeCascade(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	// Create Node 1 and Node 2
	n1 := &datastore.NodeEnt{Name: "Node1", IP: "192.168.1.1"}
	if err := store.SaveNode(ctx, n1); err != nil {
		t.Fatalf("save node 1 failed: %v", err)
	}
	n2 := &datastore.NodeEnt{Name: "Node2", IP: "192.168.1.2"}
	if err := store.SaveNode(ctx, n2); err != nil {
		t.Fatalf("save node 2 failed: %v", err)
	}

	// Create Polling on Node 1
	p1 := &datastore.PollingEnt{Name: "Ping1", NodeID: n1.ID, Type: "ping"}
	if err := store.SavePolling(ctx, p1); err != nil {
		t.Fatalf("save polling failed: %v", err)
	}

	// Create Line between Node 1 and Node 2 referencing Polling 1
	l1 := &datastore.LineEnt{NodeID1: n1.ID, NodeID2: n2.ID, PollingID: p1.ID}
	if err := store.SaveLine(ctx, l1); err != nil {
		t.Fatalf("save line failed: %v", err)
	}

	// Verify they all exist
	if _, err := store.GetNode(ctx, n1.ID); err != nil {
		t.Fatalf("node 1 not found")
	}
	if _, err := store.GetPolling(ctx, p1.ID); err != nil {
		t.Fatalf("polling 1 not found")
	}
	if _, err := store.GetLine(ctx, l1.ID); err != nil {
		t.Fatalf("line 1 not found")
	}

	// Delete Node 1
	if err := store.DeleteNode(ctx, n1.ID); err != nil {
		t.Fatalf("delete node 1 failed: %v", err)
	}

	// Verify Node 1 is deleted
	if _, err := store.GetNode(ctx, n1.ID); err != datastore.ErrNotFound {
		t.Errorf("expected node 1 to be deleted, got %v", err)
	}

	// Verify Polling 1 was cascade deleted
	if _, err := store.GetPolling(ctx, p1.ID); err != datastore.ErrNotFound {
		t.Errorf("expected polling 1 to be cascade deleted, got %v", err)
	}

	// Verify Line 1 was cascade deleted
	if _, err := store.GetLine(ctx, l1.ID); err != datastore.ErrNotFound {
		t.Errorf("expected line 1 to be cascade deleted, got %v", err)
	}

	// Verify Node 2 still exists
	if _, err := store.GetNode(ctx, n2.ID); err != nil {
		t.Errorf("expected node 2 to still exist, got %v", err)
	}
}

func TestStore_CleanupOrphansOnLoad(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "orphan_test.db")
	ctx := context.Background()

	// 1. First store instance: save nodes, polling, and line
	s1, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("new store failed: %v", err)
	}

	n1 := &datastore.NodeEnt{Name: "Node1", IP: "10.0.0.1"}
	_ = s1.SaveNode(ctx, n1)
	n2 := &datastore.NodeEnt{Name: "Node2", IP: "10.0.0.2"}
	_ = s1.SaveNode(ctx, n2)

	p := &datastore.PollingEnt{Name: "TempPoll", NodeID: n1.ID, Type: "ping"}
	_ = s1.SavePolling(ctx, p)

	l := &datastore.LineEnt{NodeID1: n1.ID, NodeID2: n2.ID}
	_ = s1.SaveLine(ctx, l)

	// Delete Node 1 with cascade
	if err := s1.DeleteNode(ctx, n1.ID); err != nil {
		t.Fatalf("delete node failed: %v", err)
	}
	_ = s1.Close()

	// 2. Second store instance: opening should confirm no orphaned polling or line
	s2, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("reopen store failed: %v", err)
	}
	defer s2.Close()

	if _, err := s2.GetPolling(ctx, p.ID); err != datastore.ErrNotFound {
		t.Errorf("expected polling to remain deleted on reload, got %v", err)
	}
	if _, err := s2.GetLine(ctx, l.ID); err != datastore.ErrNotFound {
		t.Errorf("expected line to remain deleted on reload, got %v", err)
	}
}

func TestStore_MqttStatOperations(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	now := time.Now().UnixNano()
	s1 := &datastore.MqttStatEnt{
		ID:       "stat-1",
		ClientID: "client-1",
		Topic:    "sensor/temp",
		Remote:   "192.168.1.50",
		Count:    10,
		Bytes:    1024,
		First:    now,
		Last:     now,
		Value:    "23.5",
	}
	s2 := &datastore.MqttStatEnt{
		ID:       "stat-2",
		ClientID: "client-2",
		Topic:    "sensor/humidity",
		Remote:   "192.168.1.51",
		Count:    5,
		Bytes:    512,
		First:    time.Now().AddDate(0, 0, -20).UnixNano(),
		Last:     time.Now().AddDate(0, 0, -20).UnixNano(), // old
		Value:    "60",
	}

	if err := store.SaveMqttStat(ctx, s1); err != nil {
		t.Fatalf("save mqtt stat failed: %v", err)
	}
	if err := store.SaveMqttStats(ctx, []*datastore.MqttStatEnt{s2}); err != nil {
		t.Fatalf("save mqtt stats failed: %v", err)
	}

	list, err := store.ListMqttStats(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("list mqtt stats failed: count=%d, err=%v", len(list), err)
	}

	// Verify State calculation: s1 should be normal, s2 should be low (older than 5 days)
	var found1, found2 *datastore.MqttStatEnt
	for _, it := range list {
		if it.ID == "stat-1" {
			found1 = it
		}
		if it.ID == "stat-2" {
			found2 = it
		}
	}
	if found1 == nil || found1.State != "normal" {
		t.Errorf("expected stat-1 state normal, got %+v", found1)
	}
	if found2 == nil || found2.State != "low" {
		t.Errorf("expected stat-2 state low, got %+v", found2)
	}

	// Clean old stats older than 14 days -> stat-2 should be removed
	if err := store.CleanOldMqttStats(ctx, 14); err != nil {
		t.Fatalf("clean old stats failed: %v", err)
	}
	listAfterClean, _ := store.ListMqttStats(ctx)
	if len(listAfterClean) != 1 || listAfterClean[0].ID != "stat-1" {
		t.Errorf("expected only stat-1 remaining after clean, got count=%d", len(listAfterClean))
	}

	// Delete single stat
	if err := store.DeleteMqttStats(ctx, []string{"stat-1"}); err != nil {
		t.Fatalf("delete mqtt stats failed: %v", err)
	}
	listAfterDel, _ := store.ListMqttStats(ctx)
	if len(listAfterDel) != 0 {
		t.Errorf("expected empty list after delete, got %d", len(listAfterDel))
	}

	// DeleteAllMqttStats
	_ = store.SaveMqttStat(ctx, s1)
	if err := store.DeleteAllMqttStats(ctx); err != nil {
		t.Fatalf("delete all mqtt stats failed: %v", err)
	}
	listEmpty, _ := store.ListMqttStats(ctx)
	if len(listEmpty) != 0 {
		t.Errorf("expected empty list after delete all, got %d", len(listEmpty))
	}
}

func TestStore_DiscoverConf(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	// Default config should exist
	conf, err := store.GetDiscoverConf(ctx)
	if err != nil {
		t.Fatalf("get default discover conf failed: %v", err)
	}
	if conf.Timeout != 1 || conf.Retry != 1 || !conf.AddPolling || !conf.PortScan {
		t.Errorf("unexpected default discover conf: %+v", conf)
	}

	// Save updated config
	conf.StartIP = "192.168.1.1"
	conf.EndIP = "192.168.1.100"
	conf.AutoLine = datastore.AutoLineStrict
	conf.AutoLayout = datastore.AutoLayoutHierarchical
	conf.SnmpConfigs = []datastore.SnmpConfEnt{
		{SnmpMode: "v2c", Community: "secret"},
		{SnmpMode: "v3auth", SnmpUser: "admin", SnmpPassword: "pwd"},
	}

	if err := store.SaveDiscoverConf(ctx, conf); err != nil {
		t.Fatalf("save discover conf failed: %v", err)
	}

	got, err := store.GetDiscoverConf(ctx)
	if err != nil {
		t.Fatalf("get updated discover conf failed: %v", err)
	}
	if got.StartIP != "192.168.1.1" || got.EndIP != "192.168.1.100" || got.AutoLine != datastore.AutoLineStrict || got.AutoLayout != datastore.AutoLayoutHierarchical || len(got.SnmpConfigs) != 2 {
		t.Errorf("unexpected discover conf retrieved: %+v", got)
	}
}

func TestStore_CustomIcons(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	// Initial list should be empty
	icons, err := store.GetCustomIcons(ctx)
	if err != nil {
		t.Fatalf("get custom icons failed: %v", err)
	}
	if len(icons) != 0 {
		t.Fatalf("expected 0 icons, got %d", len(icons))
	}

	// Save single custom icon
	ic1 := &datastore.IconEnt{
		Name: "test",
		Code: 983043,
	}
	if err := store.SaveCustomIcon(ctx, ic1); err != nil {
		t.Fatalf("save custom icon failed: %v", err)
	}

	icons, err = store.GetCustomIcons(ctx)
	if err != nil {
		t.Fatalf("get custom icons after save failed: %v", err)
	}
	if len(icons) != 1 || icons[0].Name != "test" || icons[0].Code != 983043 {
		t.Fatalf("unexpected custom icons: %+v", icons)
	}

	// Update existing icon
	ic1Updated := &datastore.IconEnt{
		Name: "test",
		Code: 983044,
	}
	if err := store.SaveCustomIcon(ctx, ic1Updated); err != nil {
		t.Fatalf("update custom icon failed: %v", err)
	}
	icons, _ = store.GetCustomIcons(ctx)
	if len(icons) != 1 || icons[0].Code != 983044 {
		t.Fatalf("expected updated icon code 983044, got: %+v", icons)
	}

	// Batch save
	batch := []*datastore.IconEnt{
		{Name: "wifi-ap", Code: 984169},
		{Name: "cctv", Code: 984998},
	}
	if err := store.SaveCustomIcons(ctx, batch); err != nil {
		t.Fatalf("batch save custom icons failed: %v", err)
	}
	icons, _ = store.GetCustomIcons(ctx)
	if len(icons) != 2 {
		t.Fatalf("expected 2 custom icons from batch, got %d", len(icons))
	}

	// Delete icon
	if err := store.DeleteCustomIcon(ctx, "wifi-ap"); err != nil {
		t.Fatalf("delete custom icon failed: %v", err)
	}
	icons, _ = store.GetCustomIcons(ctx)
	if len(icons) != 1 || icons[0].Name != "cctv" {
		t.Fatalf("expected 1 custom icon remaining (cctv), got %+v", icons)
	}
}

func TestStore_PKIConf_SerialAutoCorrection(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	// 1. Save PKIConf with Serial = 100
	conf := datastore.DefaultPKIConf()
	conf.Serial = 100
	if err := store.SavePKIConf(ctx, &conf); err != nil {
		t.Fatalf("SavePKIConf: %v", err)
	}

	// 2. Save a certificate with a higher hex serial (0x200 = 512)
	cert := &datastore.PKICertEnt{
		ID:      "200",
		Subject: "CN=test",
	}
	if err := store.SavePKICert(ctx, cert); err != nil {
		t.Fatalf("SavePKICert: %v", err)
	}

	// 3. GetPKIConf should automatically correct Serial to 513
	loaded, err := store.GetPKIConf(ctx)
	if err != nil {
		t.Fatalf("GetPKIConf: %v", err)
	}
	if loaded.Serial != 513 {
		t.Fatalf("expected Serial to be adjusted to 513, got %d", loaded.Serial)
	}
}

func TestStore_DeferredPersistenceAndLineState(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "deferred_test.db")
	ctx := context.Background()

	s1, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("new store failed: %v", err)
	}

	n1 := &datastore.NodeEnt{Name: "Node1", IP: "10.0.0.1", State: "unknown"}
	n2 := &datastore.NodeEnt{Name: "Node2", IP: "10.0.0.2", State: "unknown"}
	if err := s1.SaveNode(ctx, n1); err != nil {
		t.Fatalf("SaveNode n1: %v", err)
	}
	if err := s1.SaveNode(ctx, n2); err != nil {
		t.Fatalf("SaveNode n2: %v", err)
	}

	p1 := &datastore.PollingEnt{Name: "Ping1", NodeID: n1.ID, Type: "ping", State: "unknown"}
	p2 := &datastore.PollingEnt{Name: "Traffic", NodeID: n2.ID, Type: "snmp", Mode: "traffic", State: "unknown"}
	if err := s1.SavePolling(ctx, p1); err != nil {
		t.Fatalf("SavePolling p1: %v", err)
	}
	if err := s1.SavePolling(ctx, p2); err != nil {
		t.Fatalf("SavePolling p2: %v", err)
	}

	line := &datastore.LineEnt{
		NodeID1:    n1.ID,
		PollingID1: p1.ID,
		NodeID2:    n2.ID,
		PollingID2: p1.ID,
		PollingID:  p2.ID,
		Width:      1,
		Info:       "Uplink",
	}
	if err := s1.SaveLine(ctx, line); err != nil {
		t.Fatalf("SaveLine: %v", err)
	}

	// Update states via deferred in-memory state updates
	n1.State = "high"
	if err := s1.UpdateNodeState(ctx, n1); err != nil {
		t.Fatalf("UpdateNodeState: %v", err)
	}
	p1.State = "high"
	p1.LastTime = 123456789
	if err := s1.UpdatePollingState(ctx, p1); err != nil {
		t.Fatalf("UpdatePollingState p1: %v", err)
	}
	p2.State = "normal"
	p2.Result = map[string]interface{}{"bps": float64(2500000000)}
	if err := s1.UpdatePollingState(ctx, p2); err != nil {
		t.Fatalf("UpdatePollingState p2: %v", err)
	}

	// Verify dynamic line state population from in-memory pollings
	gotLine, err := s1.GetLine(ctx, line.ID)
	if err != nil {
		t.Fatalf("GetLine: %v", err)
	}
	if gotLine.State1 != "high" || gotLine.State2 != "high" || gotLine.Width != 5 {
		t.Fatalf("expected dynamically populated line State1=high, State2=high, Width=5, got %+v", gotLine)
	}
	if gotLine.Info != "Uplink" || gotLine.PollingInfo != "2.5 Gbps" || gotLine.Bps != 2500000000 {
		t.Fatalf("expected preserved Info=Uplink and PollingInfo='2.5 Gbps', got Info=%q PollingInfo=%q Bps=%v", gotLine.Info, gotLine.PollingInfo, gotLine.Bps)
	}

	// Verify PING RTT polling info population
	p3 := &datastore.PollingEnt{
		Name:   "PingRTT",
		NodeID: n1.ID,
		Type:   "ping",
		State:  "normal",
		Result: map[string]interface{}{"rtt": float64(1500000)}, // 1.5 ms
	}
	if err := s1.SavePolling(ctx, p3); err != nil {
		t.Fatalf("SavePolling p3: %v", err)
	}
	linePing := &datastore.LineEnt{
		NodeID1:   n1.ID,
		NodeID2:   n2.ID,
		PollingID: p3.ID,
		Width:     2,
	}
	if err := s1.SaveLine(ctx, linePing); err != nil {
		t.Fatalf("SaveLine linePing: %v", err)
	}
	gotPingLine, err := s1.GetLine(ctx, linePing.ID)
	if err != nil {
		t.Fatalf("GetLine linePing: %v", err)
	}
	if gotPingLine.PollingInfo != "1.5 ms" || gotPingLine.State != "normal" {
		t.Fatalf("expected PollingInfo='1.5 ms' and State='normal', got %+v", gotPingLine)
	}

	// Verify PS mode traffic extraction and directional FlowDir
	pPS := &datastore.PollingEnt{
		Name:   "SwitchPort103",
		NodeID: n1.ID,
		Type:   "snmp",
		Mode:   "ps",
		State:  "normal",
		Result: map[string]interface{}{
			"ifHCInOctets.103_PS":  float64(17127412), // ~137 Mbps inbound to n1
			"ifHCOutOctets.103_PS": float64(4073135),  // ~32.6 Mbps outbound from n1
		},
	}
	if err := s1.SavePolling(ctx, pPS); err != nil {
		t.Fatalf("SavePolling pPS: %v", err)
	}
	linePS := &datastore.LineEnt{
		NodeID1:   n1.ID,
		NodeID2:   n2.ID,
		PollingID: pPS.ID,
		Width:     2,
	}
	if err := s1.SaveLine(ctx, linePS); err != nil {
		t.Fatalf("SaveLine linePS: %v", err)
	}
	gotPSLine, err := s1.GetLine(ctx, linePS.ID)
	if err != nil {
		t.Fatalf("GetLine linePS: %v", err)
	}
	expectedPSBps := float64(17127412+4073135) * 8.0
	if gotPSLine.PollingInfo != "137.0 Mbps / 32.6 Mbps" || gotPSLine.Width != 5 || gotPSLine.Bps != expectedPSBps || gotPSLine.FlowDir != -1 {
		t.Fatalf("expected PollingInfo='137.0 Mbps / 32.6 Mbps' Width=5 Bps=%v FlowDir=-1 (n2->n1), got PollingInfo=%q Width=%d Bps=%v FlowDir=%d", expectedPSBps, gotPSLine.PollingInfo, gotPSLine.Width, gotPSLine.Bps, gotPSLine.FlowDir)
	}
	// Flip polling node to n2: inbound to n2 flows n1->n2 (+1)
	pPS.NodeID = n2.ID
	if err := s1.UpdatePollingState(ctx, pPS); err != nil {
		t.Fatalf("UpdatePollingState pPS: %v", err)
	}
	gotPSLine2, err := s1.GetLine(ctx, linePS.ID)
	if err != nil {
		t.Fatalf("GetLine linePS2: %v", err)
	}
	if gotPSLine2.FlowDir != 1 {
		t.Fatalf("expected FlowDir=1 (n1->n2) when polling is on NodeID2, got %d", gotPSLine2.FlowDir)
	}

	// Verify asymmetric outbound-heavy traffic mode (small In, large Out) reflects both directions and uses total Bps for width/speed
	pTraffic := &datastore.PollingEnt{
		Name:   "SwitchPort10121",
		NodeID: n1.ID,
		Type:   "snmp",
		Mode:   "traffic",
		State:  "normal",
		Result: map[string]interface{}{
			"bps":  float64(171029.4329727958),
			"obps": float64(80624844.70665355),
			"rtt":  float64(95662362),
		},
	}
	if err := s1.SavePolling(ctx, pTraffic); err != nil {
		t.Fatalf("SavePolling pTraffic: %v", err)
	}
	lineTraffic := &datastore.LineEnt{
		NodeID1:   n1.ID,
		NodeID2:   n2.ID,
		PollingID: pTraffic.ID,
		Width:     2,
	}
	if err := s1.SaveLine(ctx, lineTraffic); err != nil {
		t.Fatalf("SaveLine lineTraffic: %v", err)
	}
	gotTrafficLine, err := s1.GetLine(ctx, lineTraffic.ID)
	if err != nil {
		t.Fatalf("GetLine lineTraffic: %v", err)
	}
	expectedTrafficBps := 171029.4329727958 + 80624844.70665355
	if gotTrafficLine.PollingInfo != "171.0 Kbps / 80.6 Mbps" || gotTrafficLine.Width != 5 || gotTrafficLine.Bps != expectedTrafficBps || gotTrafficLine.FlowDir != 1 {
		t.Fatalf("expected PollingInfo='171.0 Kbps / 80.6 Mbps' Width=5 Bps=%v FlowDir=1 (n1->n2), got PollingInfo=%q Width=%d Bps=%v FlowDir=%d", expectedTrafficBps, gotTrafficLine.PollingInfo, gotTrafficLine.Width, gotTrafficLine.Bps, gotTrafficLine.FlowDir)
	}

	// Verify idle bidirectional traffic shows 0 bps / 0 bps instead of falling back to SNMP RTT
	pTraffic.Result = map[string]interface{}{
		"bps":  float64(0),
		"obps": float64(0),
		"rtt":  float64(8500000),
	}
	if err := s1.UpdatePollingState(ctx, pTraffic); err != nil {
		t.Fatalf("UpdatePollingState pTraffic idle: %v", err)
	}
	gotIdleTrafficLine, err := s1.GetLine(ctx, lineTraffic.ID)
	if err != nil {
		t.Fatalf("GetLine lineTraffic idle: %v", err)
	}
	if gotIdleTrafficLine.PollingInfo != "0 bps / 0 bps" || gotIdleTrafficLine.Width != 2 || gotIdleTrafficLine.Bps != 0 {
		t.Fatalf("expected idle PollingInfo='0 bps / 0 bps' Width=2 Bps=0, got PollingInfo=%q Width=%d Bps=%v", gotIdleTrafficLine.PollingInfo, gotIdleTrafficLine.Width, gotIdleTrafficLine.Bps)
	}

	// Deferred ARP, LogReport, and EventLog writes
	if err := s1.SaveArpTable(ctx, []*datastore.ArpEnt{
		{IP: "10.0.0.1", MAC: "00:11:22:33:44:55", NodeID: n1.ID},
	}); err != nil {
		t.Fatalf("SaveArpTable: %v", err)
	}
	if err := s1.SaveLogReportData(ctx, "devices", map[string][]byte{"00:11:22:33:44:55": []byte(`{"id":"00:11:22:33:44:55"}`)}); err != nil {
		t.Fatalf("SaveLogReportData: %v", err)
	}
	if err := s1.AddEventLog(ctx, &datastore.EventLogEnt{
		Time:     time.Now().UnixNano(),
		Type:     "polling",
		Level:    "high",
		NodeID:   n1.ID,
		NodeName: n1.Name,
		Event:    "Deferred event",
	}); err != nil {
		t.Fatalf("AddEventLog: %v", err)
	}

	// Close flushes all dirty states to disk
	if err := s1.Close(); err != nil {
		t.Fatalf("Close s1: %v", err)
	}

	// Reopen and verify all deferred writes were persisted to bbolt
	s2, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer s2.Close()

	reloadedNode, err := s2.GetNode(ctx, n1.ID)
	if err != nil || reloadedNode.State != "high" {
		t.Fatalf("expected persisted node state 'high', got %+v (err=%v)", reloadedNode, err)
	}
	reloadedPoll, err := s2.GetPolling(ctx, p1.ID)
	if err != nil || reloadedPoll.State != "high" || reloadedPoll.LastTime != 123456789 {
		t.Fatalf("expected persisted polling state 'high', got %+v (err=%v)", reloadedPoll, err)
	}
	arps, err := s2.LoadArpTable(ctx)
	if err != nil || len(arps) != 1 || arps[0].MAC != "00:11:22:33:44:55" {
		t.Fatalf("expected 1 persisted ARP entry, got %+v (err=%v)", arps, err)
	}
	lr, err := s2.GetLogReportData(ctx, "devices", "00:11:22:33:44:55")
	if err != nil || string(lr) != `{"id":"00:11:22:33:44:55"}` {
		t.Fatalf("expected persisted logReport data, got %s (err=%v)", string(lr), err)
	}
	evLogs, err := s2.ListEventLogs(ctx, 10)
	if err != nil || len(evLogs) != 1 || evLogs[0].Event != "Deferred event" {
		t.Fatalf("expected 1 persisted event log, got %+v (err=%v)", evLogs, err)
	}
}

func TestStore_SecurityDefaults(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "sec.db")

	s1, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("bbolt.New: %v", err)
	}
	ctx := context.Background()

	conf, err := s1.GetMapConf(ctx)
	if err != nil {
		t.Fatalf("GetMapConf: %v", err)
	}
	if conf.EnableMCP {
		t.Errorf("expected EnableMCP to be false by default")
	}
	if conf.MCPMode != "auth" {
		t.Errorf("expected MCPMode to be 'auth' by default, got %q", conf.MCPMode)
	}
	if conf.EnableOTel {
		t.Errorf("expected EnableOTel to be false by default")
	}

	// Add another admin user and delete default twsnmp user; twsnmp must not be recreated on reopen.
	err = s1.SaveUser(ctx, &datastore.UserEnt{
		User:         "admin2",
		Name:         "Second Admin",
		PasswordHash: "$2a$10$7EqJtq98hPqEX7fNZaFWoOHi7cK3hW6qZ5s9w2K3a1b2c3d4e5f6g",
		Role:         "admin",
	})
	if err != nil {
		t.Fatalf("SaveUser admin2: %v", err)
	}
	if err := s1.DeleteUser(ctx, "twsnmp"); err != nil {
		t.Fatalf("DeleteUser twsnmp: %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("Close s1: %v", err)
	}

	s2, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("reopen bbolt.New: %v", err)
	}
	defer s2.Close()

	if u, _ := s2.GetUser(ctx, "twsnmp"); u != nil {
		t.Errorf("expected deleted default 'twsnmp' user not to be recreated when another admin exists")
	}
	if u2, _ := s2.GetUser(ctx, "admin2"); u2 == nil {
		t.Errorf("expected 'admin2' user to persist across reopen")
	}
}

func TestDeferredBatchPersistOTelMqttAndSensor(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "deferred.db")
	ctx := context.Background()

	s1, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("bbolt.New: %v", err)
	}

	now := time.Now().UnixNano()
	if err := s1.SaveOTelMetric(ctx, &datastore.OTelMetricEnt{
		Host:    "host1",
		Service: "svc1",
		Scope:   "scope1",
		Name:    "cpu.usage",
		Type:    "Gauge",
		Count:   3,
		First:   now,
		Last:    now,
	}); err != nil {
		t.Fatalf("SaveOTelMetric: %v", err)
	}
	if err := s1.SaveMqttStat(ctx, &datastore.MqttStatEnt{
		ID:       "mqtt-1",
		ClientID: "client1",
		Topic:    "sensors/temp",
		Count:    5,
		First:    now,
		Last:     now,
		Value:    "23.5",
	}); err != nil {
		t.Fatalf("SaveMqttStat: %v", err)
	}
	s1.UpdateSensor("host1", "syslog", "p1", 10)

	// Immediately visible in memory before FlushAll
	if m, err := s1.GetOTelMetric(ctx, "host1", "svc1", "scope1", "cpu.usage"); err != nil || m == nil || m.Count != 3 {
		t.Fatalf("expected OTel metric in memory, got %+v err=%v", m, err)
	}
	if stats, err := s1.ListMqttStats(ctx); err != nil || len(stats) != 1 || stats[0].Count != 5 {
		t.Fatalf("expected MQTT stat in memory, got %+v err=%v", stats, err)
	}
	if sensors, err := s1.ListSensors(ctx); err != nil || len(sensors) != 1 || sensors[0].Total != 10 {
		t.Fatalf("expected sensor in memory, got %+v err=%v", sensors, err)
	}

	// Close flushes dirty caches to disk
	if err := s1.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s2, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("reopen bbolt.New: %v", err)
	}
	defer s2.Close()

	if m, err := s2.GetOTelMetric(ctx, "host1", "svc1", "scope1", "cpu.usage"); err != nil || m == nil || m.Count != 3 {
		t.Fatalf("expected OTel metric persisted across reopen, got %+v err=%v", m, err)
	}
	if stats, err := s2.ListMqttStats(ctx); err != nil || len(stats) != 1 || stats[0].Count != 5 {
		t.Fatalf("expected MQTT stat persisted across reopen, got %+v err=%v", stats, err)
	}
	if sensors, err := s2.ListSensors(ctx); err != nil || len(sensors) != 1 || sensors[0].Total != 10 {
		t.Fatalf("expected sensor persisted across reopen, got %+v err=%v", sensors, err)
	}
}

func TestCleanOldEventLogsChunked(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()

	oldTime := time.Now().AddDate(0, 0, -40).UnixNano()
	recentTime := time.Now().UnixNano()

	const oldCount = 2250
	const recentCount = 15
	for i := 0; i < oldCount; i++ {
		if err := store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:  oldTime + int64(i),
			Type:  "system",
			Level: "info",
			Event: fmt.Sprintf("old-%d", i),
		}); err != nil {
			t.Fatalf("AddEventLog old %d: %v", i, err)
		}
	}
	for i := 0; i < recentCount; i++ {
		if err := store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:  recentTime + int64(i),
			Type:  "system",
			Level: "info",
			Event: fmt.Sprintf("recent-%d", i),
		}); err != nil {
			t.Fatalf("AddEventLog recent %d: %v", i, err)
		}
	}

	deleted, err := store.CleanOldEventLogs(ctx, 30)
	if err != nil {
		t.Fatalf("CleanOldEventLogs: %v", err)
	}
	if deleted != oldCount {
		t.Fatalf("expected %d deleted, got %d", oldCount, deleted)
	}
	remaining, err := store.CountEventLogs(ctx)
	if err != nil {
		t.Fatalf("CountEventLogs: %v", err)
	}
	if remaining != recentCount {
		t.Fatalf("expected %d remaining, got %d", recentCount, remaining)
	}
}

func TestConcurrentWritesWithBackupAndTelemetry(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()
	ctx := context.Background()
	backupPath := filepath.Join(t.TempDir(), "snap.db")

	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		now := time.Now().UnixNano()
		for i := 0; i < 100; i++ {
			_ = store.SaveOTelMetric(ctx, &datastore.OTelMetricEnt{
				Host: "h", Service: "s", Scope: "sc", Name: fmt.Sprintf("m-%d", i%10),
				Type: "Gauge", Count: i + 1, First: now, Last: now,
			})
			_ = store.SaveMqttStat(ctx, &datastore.MqttStatEnt{
				ID: fmt.Sprintf("id-%d", i%10), ClientID: "c", Topic: "t", Count: i + 1, First: now, Last: now,
			})
			store.UpdateSensor("h", "syslog", "", 1)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: fmt.Sprintf("n-%d", i%5), Name: "node", IP: "10.0.0.1"})
			_ = store.SaveMapConf(ctx, &datastore.MapConfEnt{MapName: fmt.Sprintf("map-%d", i)})
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			_ = store.SaveCertMonitor(ctx, &datastore.CertMonitorEnt{ID: fmt.Sprintf("cm-%d", i%3), Target: "example.com"})
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 3; i++ {
			_, _ = store.BackupDB(ctx, backupPath, false)
		}
	}()
	wg.Wait()
	store.FlushAll()
}

func TestStore_ClearMapElements(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "clear_map.db")
	ctx := context.Background()

	store, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("bbolt.New: %v", err)
	}

	// Populate map elements
	n1 := &datastore.NodeEnt{ID: "n1", Name: "Router-1", IP: "192.168.1.1"}
	n2 := &datastore.NodeEnt{ID: "n2", Name: "Server-1", IP: "192.168.1.2"}
	if err := store.SaveNode(ctx, n1); err != nil {
		t.Fatalf("SaveNode n1: %v", err)
	}
	if err := store.SaveNode(ctx, n2); err != nil {
		t.Fatalf("SaveNode n2: %v", err)
	}
	// Mark node dirty via UpdateNodeState to verify dirty tracking is also cleared
	n1.State = "high"
	_ = store.UpdateNodeState(ctx, n1)

	nw1 := &datastore.NetworkEnt{ID: "nw1", Name: "Core-SW", IP: "192.168.1.254"}
	if err := store.SaveNetwork(ctx, nw1); err != nil {
		t.Fatalf("SaveNetwork: %v", err)
	}
	item1 := &datastore.DrawItemEnt{ID: "item1", Type: 2, Text: "Label"}
	if err := store.SaveDrawItem(ctx, item1); err != nil {
		t.Fatalf("SaveDrawItem: %v", err)
	}
	line1 := &datastore.LineEnt{ID: "line1", NodeID1: "n1", NodeID2: "NET:nw1"}
	if err := store.SaveLine(ctx, line1); err != nil {
		t.Fatalf("SaveLine: %v", err)
	}
	p1 := &datastore.PollingEnt{ID: "p1", NodeID: "n1", Name: "PING", Type: "ping"}
	if err := store.SavePolling(ctx, p1); err != nil {
		t.Fatalf("SavePolling: %v", err)
	}
	p1.State = "normal"
	_ = store.UpdatePollingState(ctx, p1)

	if err := store.SaveAIResult(ctx, &datastore.AIResultEnt{PollingID: "p1", LastTime: 123}); err != nil {
		t.Fatalf("SaveAIResult: %v", err)
	}

	// Populate preserved settings/data
	if err := store.SaveMapConf(ctx, &datastore.MapConfEnt{MapName: "KeepMeMap"}); err != nil {
		t.Fatalf("SaveMapConf: %v", err)
	}
	if err := store.SaveBackImage(ctx, &datastore.BackImageEnt{Path: "bg.png", Width: 1000, Height: 800}); err != nil {
		t.Fatalf("SaveBackImage: %v", err)
	}
	if err := store.AddEventLog(ctx, &datastore.EventLogEnt{Time: time.Now().UnixNano(), Type: "system", Level: "info", Event: "KeepEvent"}); err != nil {
		t.Fatalf("AddEventLog: %v", err)
	}

	// Execute bulk clear
	res, err := store.ClearMapElements(ctx)
	if err != nil {
		t.Fatalf("ClearMapElements: %v", err)
	}
	if res.Nodes != 2 || res.Networks != 1 || res.DrawItems != 1 || res.Lines != 1 || res.Pollings != 1 {
		t.Fatalf("unexpected ClearMapResult: %+v", res)
	}

	// FlushAll must not resurrect cleared dirty entries
	store.FlushAll()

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
	if aiRes, err := store.GetAIResult("p1"); err == nil && aiRes != nil {
		t.Fatalf("expected AI result cleared, got %+v", aiRes)
	}

	// Verify preserved data
	if conf, err := store.GetMapConf(ctx); err != nil || conf.MapName != "KeepMeMap" {
		t.Fatalf("expected map conf preserved, got %+v (err=%v)", conf, err)
	}
	if bi, err := store.GetBackImage(ctx); err != nil || bi.Path != "bg.png" {
		t.Fatalf("expected backImage preserved, got %+v (err=%v)", bi, err)
	}
	if users, err := store.ListUsers(ctx); err != nil || len(users) == 0 {
		t.Fatalf("expected users preserved, got %d (err=%v)", len(users), err)
	}

	// Reopen DB to verify persistence of clear and ability to insert new items
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	store2, err := bbolt.New(dbPath)
	if err != nil {
		t.Fatalf("reopen bbolt.New: %v", err)
	}
	defer store2.Close()

	if nodes, _ := store2.ListNodes(ctx); len(nodes) != 0 {
		t.Fatalf("expected 0 nodes after reopen, got %d", len(nodes))
	}
	if err := store2.SaveNode(ctx, &datastore.NodeEnt{ID: "n-new", Name: "NewNode", IP: "10.0.0.1"}); err != nil {
		t.Fatalf("SaveNode after clear: %v", err)
	}
	if evs, _ := store2.ListEventLogs(ctx, 10); len(evs) != 1 {
		t.Fatalf("expected event logs preserved after reopen, got %d", len(evs))
	}
}





