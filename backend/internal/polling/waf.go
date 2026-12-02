package polling

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/robertkrimen/otto"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/parquet"
	"github.com/twsnmp/twsnmpneo/backend/internal/waf"
)

// WAFSummaryProvider provides runtime Coraza WAF status and counters.
type WAFSummaryProvider interface {
	GetSummary() waf.WAFStatus
}

// WAFPoller monitors built-in Coraza WAF runtime counters ("stats") and Parquet WAF logs ("log").
type WAFPoller struct {
	wafMgr   WAFSummaryProvider
	logStore *parquet.Store
}

// NewWAFPoller creates a new WAFPoller. Either wafMgr or logStore may be nil.
func NewWAFPoller(wafMgr WAFSummaryProvider, logStore *parquet.Store) *WAFPoller {
	return &WAFPoller{
		wafMgr:   wafMgr,
		logStore: logStore,
	}
}

// Poll executes a WAF monitoring check according to pe.Mode ("", "stats", "log", "count").
func (p *WAFPoller) Poll(ctx context.Context, pe *datastore.PollingEnt, _ *datastore.NodeEnt) (*Result, error) {
	if pe == nil {
		return &Result{
			State:   StateUnknown,
			Message: "polling entity is nil",
			Fields:  map[string]interface{}{"error": "polling entity is nil"},
		}, nil
	}

	start := time.Now()
	mode := strings.ToLower(strings.TrimSpace(pe.Mode))
	switch mode {
	case "", "stats":
		return p.pollStats(pe, start)
	case "log", "count":
		return p.pollLog(ctx, pe, start)
	default:
		msg := fmt.Sprintf("unsupported waf mode: %s", pe.Mode)
		return &Result{
			State:   StateUnknown,
			Message: msg,
			Fields:  map[string]interface{}{"error": msg},
		}, nil
	}
}

func (p *WAFPoller) pollStats(pe *datastore.PollingEnt, start time.Time) (*Result, error) {
	summary := waf.WAFStatus{Mode: "off"}
	if p.wafMgr != nil {
		summary = p.wafMgr.GetSummary()
	}

	nowNano := time.Now().UnixNano()
	activeVal := 0.0
	if summary.Active {
		activeVal = 1.0
	}

	checkedDelta := computeCounterDelta(summary.Checked, pe.Result, "checked")
	detectedDelta := computeCounterDelta(summary.Detected, pe.Result, "detected")
	blockedDelta := computeCounterDelta(summary.Blocked, pe.Result, "blocked")
	rateDropsDelta := computeCounterDelta(summary.RateLimitedDrops, pe.Result, "rate_limited_drops")
	totalEventsDelta := detectedDelta + blockedDelta

	elapsedSec := float64(pe.PollInt)
	if pe.Result != nil {
		if lt, ok := toFloat64(pe.Result["lastTime"]); ok && lt > 0 {
			diff := float64(nowNano-int64(lt)) / float64(time.Second)
			if diff > 0 {
				elapsedSec = diff
			}
		}
	}
	if elapsedSec <= 0 {
		elapsedSec = 60.0
	}

	rtt := time.Since(start)
	fields := map[string]interface{}{
		"mode":                     summary.Mode,
		"active":                   activeVal,
		"checked":                  float64(summary.Checked),
		"detected":                 float64(summary.Detected),
		"blocked":                  float64(summary.Blocked),
		"rate_limited_drops":       float64(summary.RateLimitedDrops),
		"recent_event_count":       float64(summary.RecentEventCount),
		"checked_delta":            checkedDelta,
		"detected_delta":           detectedDelta,
		"blocked_delta":            blockedDelta,
		"rate_limited_drops_delta": rateDropsDelta,
		"total_events_delta":       totalEventsDelta,
		"checked_ps":               checkedDelta / elapsedSec,
		"detected_ps":              detectedDelta / elapsedSec,
		"blocked_ps":               blockedDelta / elapsedSec,
		"lastTime":                 float64(nowNano),
		"rtt":                      float64(rtt.Nanoseconds()),
	}

	msgSummary := fmt.Sprintf("waf mode=%s active=%v checked_delta=%.0f detected_delta=%.0f blocked_delta=%.0f",
		summary.Mode, summary.Active, checkedDelta, detectedDelta, blockedDelta)

	return evaluateWAFScript(pe, fields, rtt, msgSummary, func() bool {
		return detectedDelta == 0 && blockedDelta == 0
	})
}

func (p *WAFPoller) pollLog(ctx context.Context, pe *datastore.PollingEnt, start time.Time) (*Result, error) {
	now := time.Now()
	pollInt := pe.PollInt
	if pollInt <= 0 {
		pollInt = 60
	}
	st := now.Add(-time.Duration(pollInt) * time.Second).UnixNano()
	if pe.Result != nil {
		if lt, ok := toFloat64(pe.Result["lastTime"]); ok && int64(lt) > 0 {
			st = int64(lt)
		}
	}
	et := now.UnixNano()

	var reg *regexp.Regexp
	if strings.TrimSpace(pe.Filter) != "" {
		r, err := regexp.Compile(pe.Filter)
		if err != nil {
			return &Result{
				State:   StateUnknown,
				Message: fmt.Sprintf("invalid filter regex: %v", err),
				Fields:  map[string]interface{}{"error": err.Error()},
			}, nil
		}
		reg = r
	}

	params := parseWAFParams(pe.Params)
	actionFilter := strings.ToLower(params["action"])
	ipFilter := params["ip"]
	ruleFilter := params["rule"]
	uriFilter := params["uri"]

	var logs []*parquet.ParquetLogRecord
	if p.logStore != nil {
		l, _ := p.logStore.Query(ctx, parquet.LogFilter{
			Type:      "waf",
			StartTime: st,
			EndTime:   et,
			Limit:     10000,
		})
		logs = l
	}

	type wafLogPayload struct {
		Action   string `json:"action"`
		ClientIP string `json:"client_ip"`
		Method   string `json:"method"`
		URI      string `json:"uri"`
		Host     string `json:"host"`
		RuleIDs  []int  `json:"rule_ids"`
		Message  string `json:"message"`
	}

	count := 0
	detected := 0
	blocked := 0
	ipSet := make(map[string]struct{})
	ruleSet := make(map[int]struct{})
	uriSet := make(map[string]struct{})

	for _, rec := range logs {
		if reg != nil && !reg.MatchString(rec.Log) {
			continue
		}
		var pl wafLogPayload
		_ = json.Unmarshal([]byte(rec.Log), &pl)

		if actionFilter != "" && strings.ToLower(pl.Action) != actionFilter {
			continue
		}
		if ipFilter != "" && pl.ClientIP != ipFilter {
			continue
		}
		if uriFilter != "" && !strings.Contains(pl.URI, uriFilter) {
			continue
		}
		if ruleFilter != "" && !containsRuleID(pl.RuleIDs, ruleFilter) {
			continue
		}

		count++
		if strings.EqualFold(pl.Action, "blocked") {
			blocked++
		} else {
			detected++
		}
		if pl.ClientIP != "" {
			ipSet[pl.ClientIP] = struct{}{}
		}
		for _, rid := range pl.RuleIDs {
			ruleSet[rid] = struct{}{}
		}
		if pl.URI != "" {
			uriSet[pl.URI] = struct{}{}
		}
	}

	rtt := time.Since(start)
	fields := map[string]interface{}{
		"count":        float64(count),
		"detected":     float64(detected),
		"blocked":      float64(blocked),
		"unique_ips":   float64(len(ipSet)),
		"unique_rules": float64(len(ruleSet)),
		"unique_uris":  float64(len(uriSet)),
		"lastTime":     float64(et),
		"rtt":          float64(rtt.Nanoseconds()),
	}

	msgSummary := fmt.Sprintf("waf log count=%d detected=%d blocked=%d unique_ips=%d",
		count, detected, blocked, len(ipSet))

	return evaluateWAFScript(pe, fields, rtt, msgSummary, func() bool {
		return count == 0
	})
}

func evaluateWAFScript(
	pe *datastore.PollingEnt,
	fields map[string]interface{},
	rtt time.Duration,
	msgSummary string,
	defaultOK func() bool,
) (*Result, error) {
	if strings.TrimSpace(pe.Script) == "" {
		state := StateNormal
		if !defaultOK() && pe.Level != "off" {
			state = failureState(pe.Level)
		}
		return &Result{
			State:   state,
			RTT:     rtt,
			Message: msgSummary,
			Fields:  fields,
		}, nil
	}

	vm := otto.New()
	SetupOttoVM(pe, vm, fields)
	_ = vm.Set("interval", float64(pe.PollInt))
	for k, v := range fields {
		_ = vm.Set(k, v)
	}

	val, err := vm.Run(pe.Script)
	if err != nil {
		return &Result{
			State:   StateUnknown,
			RTT:     rtt,
			Message: fmt.Sprintf("waf script error: %v", err),
			Fields:  fields,
		}, nil
	}

	pass, _ := val.ToBoolean()
	if pass {
		return &Result{
			State:   StateNormal,
			RTT:     rtt,
			Message: msgSummary,
			Fields:  fields,
		}, nil
	}

	return &Result{
		State:   failureState(pe.Level),
		RTT:     rtt,
		Message: msgSummary + " (threshold breached)",
		Fields:  fields,
	}, nil
}

func computeCounterDelta(current uint64, prevResult map[string]interface{}, key string) float64 {
	cur := float64(current)
	if prevResult == nil {
		return cur
	}
	prev, ok := toFloat64(prevResult[key])
	if !ok || prev < 0 || cur < prev {
		// First run or counter reset (process restart / stats reset)
		return cur
	}
	return cur - prev
}

func toFloat64(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	default:
		return 0, false
	}
}

func parseWAFParams(raw string) map[string]string {
	res := make(map[string]string)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			k := strings.ToLower(strings.TrimSpace(kv[0]))
			v := strings.TrimSpace(kv[1])
			if k != "" && v != "" {
				res[k] = v
			}
		}
	}
	return res
}

func containsRuleID(ruleIDs []int, target string) bool {
	tid, err := strconv.Atoi(target)
	if err != nil {
		return false
	}
	for _, id := range ruleIDs {
		if id == tid {
			return true
		}
	}
	return false
}
