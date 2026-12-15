package polling_test

import (
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/mib"
	"github.com/twsnmp/twsnmpneo/backend/internal/polling"
)

func TestEvaluateSNMPGetVariables_BaseNameAndEquality(t *testing.T) {
	operOID := mib.NameToOID("ifOperStatus.2")

	// 1. ifOperStatus == 2 and === 2 should work without ReferenceError
	pe := &datastore.PollingEnt{
		Mode:   "get",
		Params: "ifOperStatus.2",
		Script: "ifOperStatus == 2 && ifOperStatus === 2;",
		Level:  "low",
	}
	vars := []gosnmp.SnmpPDU{
		{Name: operOID, Type: gosnmp.Integer, Value: 2},
	}
	res := polling.EvaluateSNMPGetVariables(pe, vars, 10*time.Millisecond, 1000)
	if res.State != polling.StateNormal {
		t.Fatalf("expected StateNormal for ifOperStatus==2, got %s (msg=%s)", res.State, res.Message)
	}

	// 2. When ifOperStatus is 1, ifOperStatus == 2 should evaluate to false -> failureState("low")
	varsUp := []gosnmp.SnmpPDU{
		{Name: operOID, Type: gosnmp.Integer, Value: 1},
	}
	resFail := polling.EvaluateSNMPGetVariables(pe, varsUp, 10*time.Millisecond, 2000)
	if resFail.State != polling.StateLow {
		t.Fatalf("expected StateLow when script returns false, got %s (msg=%s)", resFail.State, resFail.Message)
	}

	// 3. Filter matching should still work on stringified enum representation
	peFilter := &datastore.PollingEnt{
		Mode:   "get",
		Params: "ifOperStatus.2",
		Filter: "down",
		Level:  "low",
	}
	resFilter := polling.EvaluateSNMPGetVariables(peFilter, vars, 10*time.Millisecond, 3000)
	if resFilter.State != polling.StateNormal {
		t.Fatalf("expected StateNormal when filter matches 'down', got %s (msg=%s)", resFilter.State, resFilter.Message)
	}
}

func TestEvaluateSNMPGetVariables_PSMode(t *testing.T) {
	inOID := mib.NameToOID("ifHCInOctets.1")
	outOID := mib.NameToOID("ifHCOutOctets.1")
	uptimeOID := mib.NameToOID("sysUpTime.0")

	pe := &datastore.PollingEnt{
		Mode:    "ps",
		Params:  "ifHCInOctets.1,ifHCOutOctets.1",
		Script:  "Mbps=8*(ifHCInOctets_PS+ifHCOutOctets_PS)/1000000;Mbps < 1000",
		Level:   "low",
		PollInt: 60,
	}

	// 1st poll: initial baseline -> StateUnknown
	vars1 := []gosnmp.SnmpPDU{
		{Name: inOID, Type: gosnmp.Counter64, Value: uint64(1000000)},
		{Name: outOID, Type: gosnmp.Counter64, Value: uint64(2000000)},
		{Name: uptimeOID, Type: gosnmp.TimeTicks, Value: uint32(10000)},
	}
	res1 := polling.EvaluateSNMPGetVariables(pe, vars1, 5*time.Millisecond, 1e9)
	if res1.State != polling.StateUnknown {
		t.Fatalf("expected StateUnknown on initial ps sample, got %s (msg=%s)", res1.State, res1.Message)
	}

	// 2nd poll: 10 seconds later (+1000 TimeTicks = 10s), +1,250,000 bytes in, +1,250,000 bytes out => 2 Mbps (< 1000)
	pe.Result = res1.Fields
	vars2 := []gosnmp.SnmpPDU{
		{Name: inOID, Type: gosnmp.Counter64, Value: uint64(2250000)},
		{Name: outOID, Type: gosnmp.Counter64, Value: uint64(3250000)},
		{Name: uptimeOID, Type: gosnmp.TimeTicks, Value: uint32(11000)},
	}
	res2 := polling.EvaluateSNMPGetVariables(pe, vars2, 5*time.Millisecond, 11e9)
	if res2.State != polling.StateNormal {
		t.Fatalf("expected StateNormal on 2nd ps sample, got %s (msg=%s)", res2.State, res2.Message)
	}
	if got, ok := res2.Fields["ifHCInOctets_PS"].(float64); !ok || got != 125000 {
		t.Fatalf("expected ifHCInOctets_PS=125000, got %v", res2.Fields["ifHCInOctets_PS"])
	}

	// 3rd poll: threshold exceeded (e.g. Mbps < 1)
	pe.Result = res2.Fields
	pe.Script = "Mbps=8*(ifHCInOctets_PS+ifHCOutOctets_PS)/1000000;Mbps < 1"
	vars3 := []gosnmp.SnmpPDU{
		{Name: inOID, Type: gosnmp.Counter64, Value: uint64(3500000)},
		{Name: outOID, Type: gosnmp.Counter64, Value: uint64(4500000)},
		{Name: uptimeOID, Type: gosnmp.TimeTicks, Value: uint32(12000)},
	}
	res3 := polling.EvaluateSNMPGetVariables(pe, vars3, 5*time.Millisecond, 21e9)
	if res3.State != polling.StateLow {
		t.Fatalf("expected StateLow when Mbps >= 1, got %s (msg=%s)", res3.State, res3.Message)
	}

	// Verify sysUpTimeInstance_Delta (6000 ticks = 60s) is used even if lastTime delta differs
	pe2 := &datastore.PollingEnt{
		Mode:   "ps",
		Params: "ifHCInOctets.1",
		Result: map[string]interface{}{
			"ifHCInOctets.1":    float64(1000000),
			"sysUpTimeInstance": float64(10000),
			"lastTime":          float64(1e9),
		},
	}
	vars4 := []gosnmp.SnmpPDU{
		{Name: inOID, Type: gosnmp.Counter64, Value: uint64(7000000)}, // +6,000,000 bytes over 60s => 100,000 B/s
		{Name: uptimeOID, Type: gosnmp.TimeTicks, Value: uint32(16000)},
	}
	res4 := polling.EvaluateSNMPGetVariables(pe2, vars4, 5*time.Millisecond, 2e9) // wall clock only +1s, but sysUpTimeInstance +60s
	if got, ok := res4.Fields["ifHCInOctets.1_PS"].(float64); !ok || got != 100000 {
		t.Fatalf("expected ifHCInOctets.1_PS=100000 using sysUpTimeInstance_Delta, got %v", res4.Fields["ifHCInOctets.1_PS"])
	}
}
