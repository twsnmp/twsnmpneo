package polling

import (
	"context"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

func TestSNMPPoller_SnmpModeNoneDoesNotPanic(t *testing.T) {
	node := &datastore.NodeEnt{
		ID:       "n1",
		Name:     "NoSNMP",
		IP:       "192.0.2.1",
		SnmpMode: "none",
	}
	if agent := BuildSNMPAgent(nil, 2, 0); agent != nil {
		t.Fatalf("expected nil agent for nil node")
	}
	if agent := BuildSNMPAgent(node, 2, 0); agent != nil {
		t.Fatalf("expected nil agent for SnmpMode=none")
	}

	p := NewSNMPPoller()
	res, err := p.Poll(context.Background(), &datastore.PollingEnt{
		ID:      "p1",
		NodeID:  "n1",
		Type:    "snmp",
		Timeout: 1,
	}, node)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res == nil || res.State != StateUnknown {
		t.Fatalf("expected StateUnknown for SnmpMode=none, got %+v", res)
	}
	if pollings := getAutoSnmpIFPollings(node, &PollingTemplateEnt{}); pollings != nil {
		t.Fatalf("expected nil auto IF pollings for SnmpMode=none, got %+v", pollings)
	}
}
