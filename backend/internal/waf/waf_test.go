package waf_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/parquet"
	"github.com/twsnmp/twsnmpneo/backend/internal/waf"
)

func setupWAFTestStore(t *testing.T) (datastore.DataStore, *parquet.Store, func()) {
	t.Helper()
	dir := t.TempDir()
	s, err := bbolt.New(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("bbolt.New: %v", err)
	}
	pq, err := parquet.New(parquet.Config{
		Dir:            filepath.Join(dir, "logs"),
		BufferSize:     1,
		BufferInterval: 20 * time.Millisecond,
	})
	if err != nil {
		_ = s.Close()
		t.Fatalf("parquet.New: %v", err)
	}
	return s, pq, func() {
		_ = pq.Close()
		_ = s.Close()
	}
}

func TestWAF_OffModeZeroOverhead(t *testing.T) {
	store, pq, cleanup := setupWAFTestStore(t)
	defer cleanup()

	mgr, err := waf.NewManager(context.Background(), store, pq)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	sum := mgr.GetSummary()
	if sum.Mode != "off" || sum.Active {
		t.Fatalf("expected off/inactive, got %+v", sum)
	}

	e := echo.New()
	e.Use(mgr.EchoMiddleware(nil, nil))
	e.GET("/search", func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/search?q=<script>alert(1)</script>", nil)
	req.RemoteAddr = "203.0.113.10:12345"
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 in off mode, got %d", rec.Code)
	}
	if mgr.GetSummary().Checked != 0 {
		t.Fatalf("expected Checked=0 in off mode, got %d", mgr.GetSummary().Checked)
	}
}

func TestWAF_OnModeBlocksAttacksAndWritesParquetNotEventLog(t *testing.T) {
	store, pq, cleanup := setupWAFTestStore(t)
	defer cleanup()

	mgr, err := waf.NewManager(context.Background(), store, pq)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	conf := datastore.DefaultWAFConf()
	conf.Mode = "on"
	if err := mgr.ApplyConfig(conf); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}

	e := echo.New()
	e.Use(mgr.EchoMiddleware(nil, nil))
	e.GET("/api/test", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"ok": "1"})
	})

	attacks := []string{
		"/api/test?id=1'%20OR%20'1'='1",
		"/api/test?q=<script>alert(1)</script>",
		"/api/test?file=../../../../etc/passwd",
	}
	for _, target := range attacks {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.RemoteAddr = "203.0.113.10:12345"
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("expected 403 for %s, got %d (body=%s)", target, rec.Code, rec.Body.String())
		}
	}

	sum := mgr.GetSummary()
	if sum.Blocked != uint64(len(attacks)) {
		t.Errorf("expected Blocked=%d, got %d", len(attacks), sum.Blocked)
	}

	// Verify EventLog (bbolt) has 0 WAF entries
	eventLogs, err := store.ListEventLogs(context.Background(), 20)
	if err != nil {
		t.Fatalf("ListEventLogs: %v", err)
	}
	if len(eventLogs) != 0 {
		t.Errorf("expected 0 EventLogs in bbolt, got %d", len(eventLogs))
	}

	// Verify Parquet (type="waf") has 3 entries
	if err := pq.Flush(); err != nil {
		t.Fatalf("pq.Flush: %v", err)
	}
	pqLogs, err := pq.Query(context.Background(), parquet.LogFilter{Type: "waf", Limit: 50})
	if err != nil {
		t.Fatalf("pq.Query: %v", err)
	}
	if len(pqLogs) != len(attacks) {
		t.Errorf("expected %d Parquet waf logs, got %d", len(attacks), len(pqLogs))
	}
}

func TestWAF_NumericIPHostAllowedWithPreset(t *testing.T) {
	store, pq, cleanup := setupWAFTestStore(t)
	defer cleanup()

	mgr, err := waf.NewManager(context.Background(), store, pq)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	conf := datastore.DefaultWAFConf()
	conf.Mode = "detection"
	conf.ApplyTWSNMPPreset = true
	if err := mgr.ApplyConfig(conf); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}

	e := echo.New()
	e.Use(mgr.EchoMiddleware(nil, nil))
	e.GET("/api/pollings", func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/pollings", nil)
	req.Host = "127.0.0.1:8080"
	req.RemoteAddr = "127.0.0.1:54321"
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if mgr.GetSummary().Detected != 0 {
		t.Fatalf("expected 0 detections for numeric IP host access (920350 excluded), got %d (events=%+v)", mgr.GetSummary().Detected, mgr.GetEvents())
	}
}

func TestWAF_RESTMethodsAllowed(t *testing.T) {
	store, pq, cleanup := setupWAFTestStore(t)
	defer cleanup()

	mgr, err := waf.NewManager(context.Background(), store, pq)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	conf := datastore.DefaultWAFConf()
	conf.Mode = "on"
	if err := mgr.ApplyConfig(conf); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}

	e := echo.New()
	e.Use(mgr.EchoMiddleware(nil, nil))
	for _, m := range []string{http.MethodDelete, http.MethodPut, http.MethodPatch} {
		e.Add(m, "/api/logs/events", func(c echo.Context) error {
			return c.NoContent(http.StatusOK)
		})
	}

	for _, m := range []string{http.MethodDelete, http.MethodPut, http.MethodPatch} {
		req := httptest.NewRequest(m, "/api/logs/events", nil)
		req.RemoteAddr = "127.0.0.1:54321"
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("method %s expected 200, got %d (body=%s)", m, rec.Code, rec.Body.String())
		}
	}
}

func TestWAF_DetectionModeAllowsAndLogsParquet(t *testing.T) {
	store, pq, cleanup := setupWAFTestStore(t)
	defer cleanup()

	mgr, err := waf.NewManager(context.Background(), store, pq)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	conf := datastore.DefaultWAFConf()
	conf.Mode = "detection"
	if err := mgr.ApplyConfig(conf); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}

	e := echo.New()
	e.Use(mgr.EchoMiddleware(nil, nil))
	e.GET("/api/test", func(c echo.Context) error {
		return c.String(http.StatusOK, "passed")
	})

	req := httptest.NewRequest(http.MethodGet, "/api/test?q=<script>alert(1)</script>", nil)
	req.RemoteAddr = "203.0.113.20:12345"
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 in detection mode, got %d", rec.Code)
	}
	sum := mgr.GetSummary()
	if sum.Detected == 0 || sum.Blocked != 0 {
		t.Fatalf("expected Detected>0 and Blocked=0, got %+v", sum)
	}

	_ = pq.Flush()
	pqLogs, err := pq.Query(context.Background(), parquet.LogFilter{Type: "waf", Limit: 50})
	if err != nil {
		t.Fatalf("pq.Query: %v", err)
	}
	if len(pqLogs) != 1 {
		t.Fatalf("expected 1 Parquet waf log, got %d", len(pqLogs))
	}
}

func TestWAF_BodyPreservedAfterInspection(t *testing.T) {
	store, pq, cleanup := setupWAFTestStore(t)
	defer cleanup()

	mgr, err := waf.NewManager(context.Background(), store, pq)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	conf := datastore.DefaultWAFConf()
	conf.Mode = "on"
	conf.MaxRequestBodyKB = 64 // 64 KiB limit
	if err := mgr.ApplyConfig(conf); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}

	e := echo.New()
	e.Use(mgr.EchoMiddleware(nil, nil))
	e.POST("/api/echo", func(c echo.Context) error {
		body, err := io.ReadAll(c.Request().Body)
		if err != nil {
			return err
		}
		return c.String(http.StatusOK, string(body))
	})

	// 1. Normal 10 KB JSON body
	smallPayload := `{"data":"` + strings.Repeat("a", 10*1024) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/echo", strings.NewReader(smallPayload))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.30:12345"
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != smallPayload {
		t.Fatalf("small body corrupted or blocked: code=%d len=%d (want %d)", rec.Code, rec.Body.Len(), len(smallPayload))
	}

	// 2. Oversized 128 KB body (> MaxRequestBodyKB=64) must still reach handler intact
	largePayload := `{"data":"` + strings.Repeat("b", 128*1024) + `"}`
	req2 := httptest.NewRequest(http.MethodPost, "/api/echo", bytes.NewBufferString(largePayload))
	req2.Header.Set("Content-Type", "application/json")
	req2.RemoteAddr = "203.0.113.30:12345"
	rec2 := httptest.NewRecorder()
	e.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Body.Len() != len(largePayload) {
		t.Fatalf("large body corrupted or blocked: code=%d len=%d (want %d)", rec2.Code, rec2.Body.Len(), len(largePayload))
	}
}

func TestWAF_IPSpoofingPrevention(t *testing.T) {
	store, pq, cleanup := setupWAFTestStore(t)
	defer cleanup()

	mgr, err := waf.NewManager(context.Background(), store, pq)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	conf := datastore.DefaultWAFConf()
	conf.Mode = "on"
	conf.AllowedIPs = []string{"127.0.0.1/32"}
	if err := mgr.ApplyConfig(conf); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}

	e := echo.New()
	e.Use(mgr.EchoMiddleware(nil, nil))
	e.GET("/api/test", func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/api/test?q=<script>alert(1)</script>", nil)
	req.RemoteAddr = "203.0.113.5:55555"
	req.Header.Set("X-Forwarded-For", "127.0.0.1")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when XFF spoofed without TrustedProxies, got %d", rec.Code)
	}

	conf.TrustedProxies = []string{"10.0.0.1/32"}
	conf.AllowedIPs = []string{"198.51.100.2/32"}
	if err := mgr.ApplyConfig(conf); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/test?q=<script>alert(1)</script>", nil)
	req2.RemoteAddr = "10.0.0.1:44444"
	req2.Header.Set("X-Forwarded-For", "198.51.100.2")
	rec2 := httptest.NewRecorder()
	e.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 when TrustedProxies trusts proxy and client is in AllowedIPs, got %d", rec2.Code)
	}
}

func TestWAF_GeoIPLocationStored(t *testing.T) {
	datastore.CloseGeoIP()
	store, pq, cleanup := setupWAFTestStore(t)
	defer cleanup()

	mgr, err := waf.NewManager(context.Background(), store, pq)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	conf := datastore.DefaultWAFConf()
	conf.Mode = "on"
	if err := mgr.ApplyConfig(conf); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}

	e := echo.New()
	e.Use(mgr.EchoMiddleware(nil, nil))
	e.GET("/api/test", func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/api/test?q=<script>alert(1)</script>", nil)
	req.RemoteAddr = "192.168.10.20:12345"
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}

	events := mgr.GetEvents()
	if len(events) == 0 {
		t.Fatal("expected at least 1 WAF event")
	}
	if events[0].SrcLoc != "LOCAL,0,0," {
		t.Errorf("expected event SrcLoc='LOCAL,0,0,', got %q", events[0].SrcLoc)
	}

	if err := pq.Flush(); err != nil {
		t.Fatalf("pq.Flush: %v", err)
	}
	pqLogs, err := pq.Query(context.Background(), parquet.LogFilter{Type: "waf", Limit: 10})
	if err != nil {
		t.Fatalf("pq.Query: %v", err)
	}
	if len(pqLogs) == 0 {
		t.Fatal("expected Parquet waf log")
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(pqLogs[0].Log), &payload); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if got, _ := payload["src_loc"].(string); got != "LOCAL,0,0," {
		t.Errorf("expected parquet payload src_loc='LOCAL,0,0,', got %q", got)
	}
}
