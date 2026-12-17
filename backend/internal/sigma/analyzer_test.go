package sigma

import (
	"testing"
	"time"
)

func TestAnalyzeSyslogLogs(t *testing.T) {
	packs := GetAllSigmaPacksInfo()
	if len(packs) == 0 {
		t.Fatal("expected embedded sigma packs to be non-empty")
	}

	now := time.Now().UnixNano()
	logs := []SyslogInput{
		{
			Time:     now,
			Host:     "web01",
			Tag:      "sshd",
			Severity: 4,
			Facility: 4,
			Message:  "Failed password for invalid user root from 192.0.2.55 port 22 ssh2",
		},
		{
			Time:     now + int64(time.Minute),
			Host:     "web01",
			Tag:      "nginx",
			Severity: 6,
			Facility: 16,
			Message:  "GET /index.html HTTP/1.1 200 OK",
		},
	}

	res, err := AnalyzeSyslogLogs(logs, nil, nil, "")
	if err != nil {
		t.Fatalf("AnalyzeSyslogLogs failed: %v", err)
	}
	if res.Stats.TotalLogs != 2 {
		t.Fatalf("expected TotalLogs=2, got %d", res.Stats.TotalLogs)
	}
	if res.Stats.ActiveRules == 0 {
		t.Fatal("expected ActiveRules > 0")
	}
}
