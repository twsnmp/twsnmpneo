package ai

import (
	"testing"
	"time"
)

func TestCalculateSyslogAnomaly(t *testing.T) {
	if res := CalculateSyslogAnomaly(nil, "iforest", "tfidf"); len(res.Logs) != 0 {
		t.Fatalf("expected 0 logs for empty input, got %d", len(res.Logs))
	}

	now := time.Now().UnixNano()
	single := []SyslogAnomalyInput{{Time: now, Host: "h1", Tag: "sshd", Severity: 6, Facility: 4, Message: "Accepted key"}}
	if res := CalculateSyslogAnomaly(single, "iforest", "tfidf"); len(res.Logs) != 1 || res.Logs[0].Score != 50.0 {
		t.Fatalf("expected single log score 50.0, got %+v", res.Logs)
	}

	logs := make([]SyslogAnomalyInput, 20)
	for i := range logs {
		msg := "systemd[1]: Started session user root"
		sev := 6
		if i == 19 {
			msg = "Failed password for invalid user admin from 10.0.0.99; rm -rf /tmp/x && select * from users"
			sev = 2
		}
		logs[i] = SyslogAnomalyInput{
			Time:     now + int64(i)*int64(time.Second),
			Host:     "srv01",
			Tag:      "sshd",
			Severity: sev,
			Facility: 4,
			Message:  msg,
		}
	}

	for _, vmode := range []string{"tfidf", "security", "alltime", "time", "num"} {
		for _, algo := range []string{"iforest", "zscore", "lof", "knn"} {
			res := CalculateSyslogAnomaly(logs, algo, vmode)
			if len(res.Logs) != len(logs) {
				t.Fatalf("vmode=%s algo=%s: expected %d items, got %d", vmode, algo, len(logs), len(res.Logs))
			}
			for _, item := range res.Logs {
				if item.Score < 0 || item.Score > 100 {
					t.Fatalf("vmode=%s algo=%s: score out of range [0,100]: %f", vmode, algo, item.Score)
				}
			}
		}
	}
}
