package waf

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/corazawaf/coraza/v3/types"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/parquet"
)

const maxRecentEvents = 50

// WAFEventEnt represents a single summarized WAF detection or block event.
type WAFEventEnt struct {
	Time     int64  `json:"time"` // UnixNano
	ClientIP string `json:"client_ip"`
	SrcLoc   string `json:"src_loc,omitempty"`
	Method   string `json:"method"`
	URI      string `json:"uri"`
	Host     string `json:"host"`
	Action   string `json:"action"` // "blocked" or "detected"
	RuleIDs  []int  `json:"rule_ids"`
	Message  string `json:"message"`
}

// WAFStatus holds runtime WAF statistics and configuration summary.
type WAFStatus struct {
	Mode             string `json:"mode"`
	Active           bool   `json:"active"`
	Checked          uint64 `json:"checked"`
	Detected         uint64 `json:"detected"`
	Blocked          uint64 `json:"blocked"`
	RateLimitedDrops uint64 `json:"rate_limited_drops"`
	RecentEventCount int    `json:"recent_event_count"`
}

type wafStats struct {
	checked          atomic.Uint64
	detected         atomic.Uint64
	blocked          atomic.Uint64
	rateLimitedDrops atomic.Uint64

	eventsMu sync.Mutex
	events   []WAFEventEnt
}

func (s *wafStats) pushEvent(ev WAFEventEnt) {
	s.eventsMu.Lock()
	defer s.eventsMu.Unlock()
	s.events = append(s.events, ev)
	if len(s.events) > maxRecentEvents {
		s.events = s.events[len(s.events)-maxRecentEvents:]
	}
}

func (s *wafStats) getEvents() []WAFEventEnt {
	s.eventsMu.Lock()
	defer s.eventsMu.Unlock()
	out := make([]WAFEventEnt, len(s.events))
	// Return newest first
	for i := range s.events {
		out[i] = s.events[len(s.events)-1-i]
	}
	return out
}

func (s *wafStats) reset() {
	s.checked.Store(0)
	s.detected.Store(0)
	s.blocked.Store(0)
	s.rateLimitedDrops.Store(0)
	s.eventsMu.Lock()
	s.events = nil
	s.eventsMu.Unlock()
}

// summarizeMatchedRules extracts meaningful CRS/SecRule IDs and a representative message.
func summarizeMatchedRules(matched []types.MatchedRule, interruptionRuleID int) ([]int, string) {
	seen := make(map[int]struct{})
	var ruleIDs []int
	var repMsg string

	for _, mr := range matched {
		r := mr.Rule()
		id := r.ID()
		msg := strings.TrimSpace(mr.Message())
		// Skip CRS initialization rules (901xxx) and anomaly-score evaluation wrappers
		if (id >= 901000 && id <= 901999) || id == 949110 || id == 959100 || id == 980130 || id == 980140 {
			continue
		}
		if msg == "" {
			continue
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			ruleIDs = append(ruleIDs, id)
		}
		if repMsg == "" {
			repMsg = msg
		}
	}

	if len(ruleIDs) == 0 && interruptionRuleID > 0 {
		ruleIDs = append(ruleIDs, interruptionRuleID)
	}
	if repMsg == "" && len(ruleIDs) > 0 {
		repMsg = fmt.Sprintf("Matched WAF rule %d", ruleIDs[0])
	}
	return ruleIDs, repMsg
}

func (m *Manager) recordEvent(_ context.Context, clientIP, method, uri, host, action string, ruleIDs []int, message string, haStandby bool) {
	now := time.Now()
	if action == "blocked" {
		m.stats.blocked.Add(1)
	} else {
		m.stats.detected.Add(1)
	}

	srcLoc := datastore.GetLoc(clientIP)
	ev := WAFEventEnt{
		Time:     now.UnixNano(),
		ClientIP: clientIP,
		SrcLoc:   srcLoc,
		Method:   method,
		URI:      uri,
		Host:     host,
		Action:   action,
		RuleIDs:  ruleIDs,
		Message:  message,
	}
	m.stats.pushEvent(ev)

	slog.Warn("Coraza WAF event",
		"action", action,
		"client_ip", clientIP,
		"src_loc", srcLoc,
		"method", method,
		"uri", uri,
		"host", host,
		"rule_ids", ruleIDs,
		"message", message,
	)

	if m.logStore != nil && !haStandby {
		level := "warn"
		if action == "blocked" {
			level = "high"
		}
		payload, err := json.Marshal(map[string]any{
			"action":    action,
			"client_ip": clientIP,
			"src_loc":   srcLoc,
			"method":    method,
			"uri":       uri,
			"host":      host,
			"rule_ids":  ruleIDs,
			"message":   message,
			"level":     level,
		})
		if err == nil {
			_ = m.logStore.WriteLog(&parquet.ParquetLogRecord{
				Time:      now.UnixNano(),
				Timestamp: now.UnixNano(),
				Type:      "waf",
				Src:       clientIP,
				Log:       string(payload),
			})
		}
	}
}
