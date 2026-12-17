package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
)

func TestSyslogAnalyzeRoutes(t *testing.T) {
	e := echo.New()
	g := e.Group("/api")
	registerSyslogAnalyzeRoutes(g, Config{})

	// 1. GET /api/log/syslog/sigma/packs
	req := httptest.NewRequest(http.MethodGet, "/api/log/syslog/sigma/packs", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("sigma packs status=%d body=%s", rec.Code, rec.Body.String())
	}

	now := time.Now().UnixNano()
	logsPayload := []map[string]any{
		{"Time": now, "Host": "h1", "Tag": "sshd", "Severity": 4, "Facility": 4, "Message": "Failed password for root from 192.0.2.1"},
		{"Time": now + int64(time.Second), "Host": "h1", "Tag": "sshd", "Severity": 6, "Facility": 4, "Message": "Accepted publickey for user"},
	}

	// 2. POST /api/log/syslog/anomaly
	anomBody, _ := json.Marshal(map[string]any{"logs": logsPayload, "algo": "zscore", "vmode": "num"})
	req = httptest.NewRequest(http.MethodPost, "/api/log/syslog/anomaly", bytes.NewReader(anomBody))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("syslog anomaly status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. POST /api/log/syslog/sigma/analyze
	sigBody, _ := json.Marshal(map[string]any{"logs": logsPayload, "packs": []string{}})
	req = httptest.NewRequest(http.MethodPost, "/api/log/syslog/sigma/analyze", bytes.NewReader(sigBody))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("syslog sigma analyze status=%d body=%s", rec.Code, rec.Body.String())
	}
}
