package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/api"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
	"github.com/twsnmp/twsnmpneo/backend/internal/topology"
)

func TestTopologyHTTPRoutes(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := bbolt.New(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("failed to open bbolt: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "r1", Name: "Cisco-Core", IP: "10.0.0.1", State: "normal", X: 100, Y: 100})
	_ = store.SaveNode(ctx, &datastore.NodeEnt{ID: "s1", Name: "Cisco-Access", IP: "10.0.0.2", State: "low", X: 250, Y: 100})
	_ = store.SaveLine(ctx, &datastore.LineEnt{ID: "l1", NodeID1: "r1", NodeID2: "s1", State: "normal", Width: 2})

	srv, err := api.NewServer(api.Config{
		Store:   store,
		DataDir: tmpDir,
	})
	if err != nil {
		t.Fatalf("api.NewServer: %v", err)
	}
	e := newAuthedEcho(t, srv)

	// 1. GET /api/topology?format=netjson
	req := httptest.NewRequest(http.MethodGet, "/api/topology?format=netjson", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/topology?format=netjson, got %d: %s", rec.Code, rec.Body.String())
	}
	var graph topology.NetJSONGraph
	if err := json.Unmarshal(rec.Body.Bytes(), &graph); err != nil {
		t.Fatalf("unmarshal netjson: %v", err)
	}
	if graph.Type != "NetworkGraph" || len(graph.Nodes) != 2 || len(graph.Links) != 1 {
		t.Fatalf("unexpected netjson graph: %+v", graph)
	}

	// 2. POST /api/topology/snapshots
	req = httptest.NewRequest(http.MethodPost, "/api/topology/snapshots", bytes.NewBufferString(`{"label":"baseline"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/topology/snapshots, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. POST /api/topology/receive (Push new node + link)
	pushPayload := `{
		"type": "NetworkGraph",
		"protocol": "lldp",
		"nodes": [
			{"id": "r1", "label": "Cisco-Core", "local_addresses": ["10.0.0.1"], "properties": {"state": "normal"}},
			{"id": "r2", "label": "Branch-Router", "local_addresses": ["10.0.1.1"], "properties": {"state": "high"}}
		],
		"links": [
			{"source": "r1", "target": "r2", "properties": {"state": "high"}}
		]
	}`
	req = httptest.NewRequest(http.MethodPost, "/api/topology/receive", bytes.NewBufferString(pushPayload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/topology/receive, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. GET /api/topology/diff?from=latest&to=current
	req = httptest.NewRequest(http.MethodGet, "/api/topology/diff?from=latest&to=current", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/topology/diff, got %d: %s", rec.Code, rec.Body.String())
	}
	var diffResp struct {
		Diff topology.TopologyDiff `json:"diff"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &diffResp); err != nil {
		t.Fatalf("unmarshal diff: %v", err)
	}
	if diffResp.Diff.Summary.AddedNodes != 1 || diffResp.Diff.Summary.AddedLinks != 1 {
		t.Fatalf("expected 1 added node and 1 added link, got %+v", diffResp.Diff.Summary)
	}

	// 5. POST /api/nwdiag
	req = httptest.NewRequest(http.MethodPost, "/api/nwdiag", bytes.NewBufferString(`{"PrefixLen":24,"IncludeLineBridges":true}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/nwdiag, got %d: %s", rec.Code, rec.Body.String())
	}
	var nwModel topology.NwdiagModel
	if err := json.Unmarshal(rec.Body.Bytes(), &nwModel); err != nil {
		t.Fatalf("unmarshal nwdiag model: %v", err)
	}
	if nwModel.TotalSubnets != 2 || nwModel.TotalNodes != 3 {
		t.Fatalf("unexpected nwdiag summary: subnets=%d nodes=%d", nwModel.TotalSubnets, nwModel.TotalNodes)
	}
	if !strings.Contains(nwModel.PlantUML, "nwdiag {") {
		t.Fatalf("expected PlantUML output in nwdiag model: %s", nwModel.PlantUML)
	}

	// 6. POST /api/nwdiag/render
	nwModel.Subnets[0].Name = "DMZ_Custom"
	renderBody, _ := json.Marshal(nwModel)
	req = httptest.NewRequest(http.MethodPost, "/api/nwdiag/render", bytes.NewReader(renderBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/nwdiag/render, got %d: %s", rec.Code, rec.Body.String())
	}
	var renderResp struct {
		PlantUML string `json:"plantuml"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &renderResp); err != nil {
		t.Fatalf("unmarshal render response: %v", err)
	}
	if !strings.Contains(renderResp.PlantUML, "network DMZ_Custom {") {
		t.Fatalf("expected customized subnet name in rendered PlantUML: %s", renderResp.PlantUML)
	}

	// 7. GET /api/topology?format=plantuml
	req = httptest.NewRequest(http.MethodGet, "/api/topology?format=plantuml", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/topology?format=plantuml, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(rec.Body.String(), "@startuml\n") {
		t.Fatalf("expected @startuml prefix, got: %s", rec.Body.String())
	}
}
