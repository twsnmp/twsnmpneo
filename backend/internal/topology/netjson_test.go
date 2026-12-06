package topology

import (
	"encoding/json"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

func TestBuildAndParseNetJSON(t *testing.T) {
	nodes := []*datastore.NodeEnt{
		{ID: "n1", Name: "core-rtr", IP: "10.0.0.1", MAC: "00:11:22:33:44:55", State: "normal", Icon: "router", X: 100, Y: 200},
		{ID: "n2", Name: "dist-sw", IP: "10.0.0.2", State: "low", Icon: "switch", X: 300, Y: 200},
	}
	networks := []*datastore.NetworkEnt{
		{ID: "nw1", Name: "LAN-1", IP: "10.0.1.0/24", X: 500, Y: 200},
	}
	lines := []*datastore.LineEnt{
		{ID: "l1", NodeID1: "n1", NodeID2: "n2", State: "normal", Width: 3, PollingID1: "p1"},
		{ID: "l2", NodeID1: "n2", NodeID2: "NET:nw1", State: "high", Width: 2},
	}
	pollings := []*datastore.PollingEnt{
		{ID: "p1", Result: map[string]any{"bps": 1250000}},
	}

	graph := BuildNetJSON(nodes, networks, lines, pollings, "Office", true)
	if graph.Type != "NetworkGraph" {
		t.Fatalf("expected NetworkGraph, got %s", graph.Type)
	}
	if len(graph.Nodes) != 3 {
		t.Fatalf("expected 3 nodes (2 nodes + 1 network), got %d", len(graph.Nodes))
	}
	if len(graph.Links) != 2 {
		t.Fatalf("expected 2 links, got %d", len(graph.Links))
	}

	raw, err := json.Marshal(graph)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	parsedNodes, parsedLines, err := ParseNetJSON(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsedNodes) != 3 || len(parsedLines) != 2 {
		t.Fatalf("unexpected parsed counts: nodes=%d lines=%d", len(parsedNodes), len(parsedLines))
	}
	if parsedNodes[0].IP != "10.0.0.1" || parsedNodes[0].X != 100 {
		t.Fatalf("unexpected parsed node[0]: %+v", parsedNodes[0])
	}
}

func TestComputeDiff(t *testing.T) {
	from := &NetJSONGraph{
		Type: "NetworkGraph",
		Nodes: []NetJSONNode{
			{ID: "n1", Label: "R1", Properties: map[string]any{"state": "normal"}},
			{ID: "n2", Label: "R2", Properties: map[string]any{"state": "normal"}},
		},
		Links: []NetJSONLink{
			{Source: "n1", Target: "n2", Properties: map[string]any{"state": "normal"}},
		},
	}
	to := &NetJSONGraph{
		Type: "NetworkGraph",
		Nodes: []NetJSONNode{
			{ID: "n1", Label: "R1", Properties: map[string]any{"state": "high"}},
			{ID: "n3", Label: "R3", Properties: map[string]any{"state": "normal"}},
		},
		Links: []NetJSONLink{
			{Source: "n1", Target: "n3", Properties: map[string]any{"state": "normal"}},
		},
	}

	diff := ComputeDiff(from, to)
	if diff.Summary.AddedNodes != 1 || diff.Summary.RemovedNodes != 1 || diff.Summary.ChangedNodes != 1 {
		t.Fatalf("unexpected node diff summary: %+v", diff.Summary)
	}
	if diff.Summary.AddedLinks != 1 || diff.Summary.RemovedLinks != 1 {
		t.Fatalf("unexpected link diff summary: %+v", diff.Summary)
	}
}
