package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/topology"
)

func buildCurrentNetJSON(ctx context.Context, store datastore.DataStore, includeMetrics bool, stateFilter map[string]bool) (*topology.NetJSONGraph, error) {
	nodes, err := store.ListNodes(ctx)
	if err != nil {
		return nil, err
	}
	networks, err := store.ListNetworks(ctx)
	if err != nil {
		return nil, err
	}
	lines, err := store.ListLines(ctx)
	if err != nil {
		return nil, err
	}
	var pollings []*datastore.PollingEnt
	if includeMetrics {
		pollings, _ = store.ListPollings(ctx)
	}
	mapName := "TWSNMP NEO"
	if conf, err := store.GetMapConf(ctx); err == nil && conf != nil && conf.MapName != "" {
		mapName = conf.MapName
	}

	if len(stateFilter) > 0 {
		filteredNodes := make([]*datastore.NodeEnt, 0, len(nodes))
		allowedIDs := make(map[string]bool)
		for _, n := range nodes {
			if n != nil && stateFilter[strings.ToLower(n.State)] {
				filteredNodes = append(filteredNodes, n)
				allowedIDs[n.ID] = true
			}
		}
		for _, nw := range networks {
			if nw != nil {
				allowedIDs["NET:"+nw.ID] = true
			}
		}
		filteredLines := make([]*datastore.LineEnt, 0, len(lines))
		for _, l := range lines {
			if l != nil && (allowedIDs[l.NodeID1] || allowedIDs[l.NodeID2]) {
				filteredLines = append(filteredLines, l)
			}
		}
		nodes = filteredNodes
		lines = filteredLines
	}

	return topology.BuildNetJSON(nodes, networks, lines, pollings, mapName, includeMetrics), nil
}

func buildCurrentNwdiag(ctx context.Context, store datastore.DataStore, opts topology.NwdiagOptions) (*topology.NwdiagModel, error) {
	nodes, err := store.ListNodes(ctx)
	if err != nil {
		return nil, err
	}
	networks, err := store.ListNetworks(ctx)
	if err != nil {
		return nil, err
	}
	lines, err := store.ListLines(ctx)
	if err != nil {
		return nil, err
	}
	var arps []*datastore.ArpEnt
	if opts.IncludeARP {
		arps, _ = store.LoadArpTable(ctx)
	}
	mapName := "TWSNMP NEO"
	if conf, err := store.GetMapConf(ctx); err == nil && conf != nil && conf.MapName != "" {
		mapName = conf.MapName
	}
	return topology.BuildNwdiagModel(nodes, networks, lines, arps, mapName, opts), nil
}

func registerTopologyRoutes(apiGroup *echo.Group, store datastore.DataStore) {
	if store == nil {
		return
	}

	// GET /api/topology?format=netjson|twsnmp&include_metrics=true|false&state=high,low
	apiGroup.GET("/topology", func(c echo.Context) error {
		ctx := c.Request().Context()
		format := strings.ToLower(strings.TrimSpace(c.QueryParam("format")))
		includeMetrics := strings.EqualFold(c.QueryParam("include_metrics"), "true") || c.QueryParam("include_metrics") == "1"

		var stateFilter map[string]bool
		if rawState := strings.TrimSpace(c.QueryParam("state")); rawState != "" {
			stateFilter = make(map[string]bool)
			for _, part := range strings.Split(rawState, ",") {
				if s := strings.ToLower(strings.TrimSpace(part)); s != "" {
					stateFilter[s] = true
				}
			}
		}

		if format == "netjson" {
			graph, err := buildCurrentNetJSON(ctx, store, includeMetrics, stateFilter)
			if err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			}
			return c.JSON(http.StatusOK, graph)
		}

		if format == "plantuml" || format == "nwdiag" {
			opts := topology.DefaultNwdiagOptions()
			if c.QueryParam("prefix_len") == "16" {
				opts.PrefixLen = 16
			}
			if strings.EqualFold(c.QueryParam("group_by_vlan"), "true") || c.QueryParam("group_by_vlan") == "1" {
				opts.GroupByVLAN = true
			}
			if strings.EqualFold(c.QueryParam("include_arp"), "true") || c.QueryParam("include_arp") == "1" {
				opts.IncludeARP = true
			}
			if strings.EqualFold(c.QueryParam("include_line_bridges"), "false") || c.QueryParam("include_line_bridges") == "0" {
				opts.IncludeLineBridges = false
			}
			if strings.EqualFold(c.QueryParam("collapse_leaf_ranges"), "false") || c.QueryParam("collapse_leaf_ranges") == "0" {
				opts.CollapseLeafRanges = false
			}
			if strings.EqualFold(c.QueryParam("short_ip"), "false") || c.QueryParam("short_ip") == "0" {
				opts.ShortIP = false
			}
			model, err := buildCurrentNwdiag(ctx, store, opts)
			if err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			}
			if format == "plantuml" {
				return c.String(http.StatusOK, model.PlantUML)
			}
			return c.JSON(http.StatusOK, model)
		}

		nodes, err := store.ListNodes(ctx)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		networks, err := store.ListNetworks(ctx)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		lines, err := store.ListLines(ctx)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		if len(stateFilter) > 0 {
			filtered := make([]*datastore.NodeEnt, 0, len(nodes))
			for _, n := range nodes {
				if n != nil && stateFilter[strings.ToLower(n.State)] {
					filtered = append(filtered, n)
				}
			}
			nodes = filtered
		}
		return c.JSON(http.StatusOK, map[string]any{
			"nodes":    nodes,
			"networks": networks,
			"lines":    lines,
			"summary": map[string]int{
				"nodes":    len(nodes),
				"networks": len(networks),
				"lines":    len(lines),
			},
		})
	})

	// POST /api/topology/receive (OpenWISP Receive strategy compatible NetJSON NetworkGraph ingestion)
	apiGroup.POST("/topology/receive", func(c echo.Context) error {
		body, err := io.ReadAll(io.LimitReader(c.Request().Body, 10*1024*1024))
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		inNodes, inLines, err := topology.ParseNetJSON(body)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}

		ctx := c.Request().Context()
		existingNodes, _ := store.ListNodes(ctx)
		byID := make(map[string]*datastore.NodeEnt, len(existingNodes))
		byIP := make(map[string]*datastore.NodeEnt, len(existingNodes))
		for _, n := range existingNodes {
			if n != nil {
				byID[n.ID] = n
				if n.IP != "" {
					byIP[n.IP] = n
				}
			}
		}

		idRemap := make(map[string]string, len(inNodes))
		addedNodes := 0
		updatedNodes := 0
		for _, n := range inNodes {
			if strings.HasPrefix(n.ID, "NET:") {
				idRemap[n.ID] = n.ID
				continue
			}
			target := byID[n.ID]
			if target == nil && n.IP != "" {
				target = byIP[n.IP]
			}
			if target != nil {
				idRemap[n.ID] = target.ID
				if n.Name != "" && target.Name == "" {
					target.Name = n.Name
				}
				if n.State != "" && n.State != "unknown" {
					target.State = n.State
				}
				if n.Descr != "" {
					target.Descr = n.Descr
				}
				if n.Loc != "" {
					target.Loc = n.Loc
				}
				if err := store.SaveNode(ctx, target); err == nil {
					updatedNodes++
				}
			} else {
				if err := store.SaveNode(ctx, n); err == nil {
					idRemap[n.ID] = n.ID
					addedNodes++
				}
			}
		}

		existingLines, _ := store.ListLines(ctx)
		lineByPair := make(map[string]*datastore.LineEnt, len(existingLines))
		for _, l := range existingLines {
			if l != nil {
				lineByPair[l.NodeID1+"->"+l.NodeID2] = l
				lineByPair[l.NodeID2+"->"+l.NodeID1] = l
			}
		}

		addedLinks := 0
		updatedLinks := 0
		for _, l := range inLines {
			if mapped, ok := idRemap[l.NodeID1]; ok {
				l.NodeID1 = mapped
			}
			if mapped, ok := idRemap[l.NodeID2]; ok {
				l.NodeID2 = mapped
			}
			if existing, ok := lineByPair[l.NodeID1+"->"+l.NodeID2]; ok {
				if l.State != "" {
					existing.State = l.State
				}
				if l.Info != "" {
					existing.Info = l.Info
				}
				if err := store.SaveLine(ctx, existing); err == nil {
					updatedLinks++
				}
			} else {
				if err := store.SaveLine(ctx, l); err == nil {
					lineByPair[l.NodeID1+"->"+l.NodeID2] = l
					addedLinks++
				}
			}
		}

		_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:  time.Now().UnixNano(),
			Type:  "system",
			Level: "info",
			Event: fmt.Sprintf("NetJSON topology received: +%d/~%d nodes, +%d/~%d links",
				addedNodes, updatedNodes, addedLinks, updatedLinks),
		})

		return c.JSON(http.StatusOK, map[string]any{
			"status":        "ok",
			"added_nodes":   addedNodes,
			"updated_nodes": updatedNodes,
			"added_links":   addedLinks,
			"updated_links": updatedLinks,
		})
	})

	// GET /api/topology/snapshots
	apiGroup.GET("/topology/snapshots", func(c echo.Context) error {
		snaps, err := store.ListTopologySnapshots(c.Request().Context())
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, snaps)
	})

	// POST /api/topology/snapshots
	apiGroup.POST("/topology/snapshots", func(c echo.Context) error {
		var req struct {
			Label string `json:"label"`
		}
		_ = c.Bind(&req)
		ctx := c.Request().Context()
		graph, err := buildCurrentNetJSON(ctx, store, false, nil)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		raw, err := json.Marshal(graph)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		label := strings.TrimSpace(req.Label)
		if label == "" {
			label = time.Now().Format("2006-01-02 15:04:05")
		}
		snap := &datastore.TopologySnapshotEnt{
			Time:      time.Now().UnixNano(),
			Label:     label,
			NodeCount: len(graph.Nodes),
			LinkCount: len(graph.Links),
			GraphJSON: string(raw),
		}
		if err := store.SaveTopologySnapshot(ctx, snap); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		snap.GraphJSON = ""
		return c.JSON(http.StatusOK, snap)
	})

	// GET /api/topology/snapshots/:id
	apiGroup.GET("/topology/snapshots/:id", func(c echo.Context) error {
		snap, err := store.GetTopologySnapshot(c.Request().Context(), c.Param("id"))
		if err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
		}
		var graph topology.NetJSONGraph
		if snap.GraphJSON != "" {
			_ = json.Unmarshal([]byte(snap.GraphJSON), &graph)
		}
		return c.JSON(http.StatusOK, map[string]any{
			"id":         snap.ID,
			"time":       snap.Time,
			"label":      snap.Label,
			"node_count": snap.NodeCount,
			"link_count": snap.LinkCount,
			"graph":      graph,
		})
	})

	// DELETE /api/topology/snapshots/:id
	apiGroup.DELETE("/topology/snapshots/:id", func(c echo.Context) error {
		if err := store.DeleteTopologySnapshot(c.Request().Context(), c.Param("id")); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// GET /api/topology/diff?from=<id|latest>&to=<id|current>
	apiGroup.GET("/topology/diff", func(c echo.Context) error {
		ctx := c.Request().Context()
		fromParam := strings.TrimSpace(c.QueryParam("from"))
		toParam := strings.TrimSpace(c.QueryParam("to"))

		resolveGraph := func(ref string) (*topology.NetJSONGraph, string, error) {
			if ref == "" || ref == "current" {
				g, err := buildCurrentNetJSON(ctx, store, false, nil)
				return g, "current", err
			}
			if ref == "latest" {
				snaps, err := store.ListTopologySnapshots(ctx)
				if err != nil {
					return nil, "", err
				}
				if len(snaps) == 0 {
					return &topology.NetJSONGraph{Type: "NetworkGraph"}, "none", nil
				}
				ref = snaps[0].ID
			}
			snap, err := store.GetTopologySnapshot(ctx, ref)
			if err != nil {
				return nil, "", err
			}
			var g topology.NetJSONGraph
			if err := json.Unmarshal([]byte(snap.GraphJSON), &g); err != nil {
				return nil, "", err
			}
			return &g, snap.ID, nil
		}

		if fromParam == "" {
			fromParam = "latest"
		}
		if toParam == "" {
			toParam = "current"
		}

		fromGraph, fromRef, err := resolveGraph(fromParam)
		if err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
		}
		toGraph, toRef, err := resolveGraph(toParam)
		if err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
		}

		diff := topology.ComputeDiff(fromGraph, toGraph)
		return c.JSON(http.StatusOK, map[string]any{
			"from": fromRef,
			"to":   toRef,
			"diff": diff,
		})
	})

	// GET /api/topology/evidences?layer=l2_physical|l3_logical|flow|otel|wireless&include_active=true|false
	apiGroup.GET("/topology/evidences", func(c echo.Context) error {
		ctx := c.Request().Context()
		layerFilter := strings.ToLower(strings.TrimSpace(c.QueryParam("layer")))
		includeActive := strings.EqualFold(c.QueryParam("include_active"), "true") || c.QueryParam("include_active") == "1"

		var lines []topology.NeighborLineEnt
		if passive, err := topology.FindPassiveTopology(ctx, store); err == nil {
			lines = append(lines, passive...)
		}
		if includeActive {
			if activeResp, err := topology.FindAllTopology(ctx, store); err == nil && activeResp != nil {
				lines = append(lines, activeResp.Lines...)
			}
		}
		if layerFilter != "" && layerFilter != "all" {
			filtered := make([]topology.NeighborLineEnt, 0, len(lines))
			for _, l := range lines {
				lLayer := strings.ToLower(strings.TrimSpace(l.Layer))
				if lLayer == "" {
					lLayer = string(topology.LayerL2Physical)
				}
				if lLayer == layerFilter {
					filtered = append(filtered, l)
				}
			}
			lines = filtered
		}
		if lines == nil {
			lines = []topology.NeighborLineEnt{}
		}
		return c.JSON(http.StatusOK, map[string]any{
			"count": len(lines),
			"lines": lines,
		})
	})

	driftMon := topology.NewDriftMonitor()

	// POST /api/topology/drift/check
	apiGroup.POST("/topology/drift/check", func(c echo.Context) error {
		var req struct {
			Label string `json:"label"`
		}
		_ = c.Bind(&req)
		diff, snap, drifted, err := driftMon.EvaluateAndRecordDrift(c.Request().Context(), store, req.Label)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{
			"drifted":  drifted,
			"diff":     diff,
			"snapshot": snap,
		})
	})

	// POST /api/topology/explain-link
	apiGroup.POST("/topology/explain-link", func(c echo.Context) error {
		var req struct {
			Link topology.NeighborLineEnt `json:"link"`
			Lang string                   `json:"lang"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		lang := strings.TrimSpace(req.Lang)
		if lang == "" {
			lang = "ja"
		}
		explanation := topology.ExplainLinkRuleBased(req.Link, lang)
		return c.JSON(http.StatusOK, map[string]any{
			"explanation": explanation,
			"confidence":  req.Link.Confidence,
			"score":       req.Link.ConfidenceScore,
		})
	})

	// POST /api/nwdiag - Build nwdiag subnet model and PlantUML source from current topology
	apiGroup.POST("/nwdiag", func(c echo.Context) error {
		opts := topology.DefaultNwdiagOptions()
		if c.Request().Body != nil && c.Request().ContentLength != 0 {
			if err := c.Bind(&opts); err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
			}
		}
		model, err := buildCurrentNwdiag(c.Request().Context(), store, opts)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, model)
	})

	// POST /api/nwdiag/render - Re-render PlantUML syntax from a user-customized NwdiagModel
	apiGroup.POST("/nwdiag/render", func(c echo.Context) error {
		var model topology.NwdiagModel
		if err := c.Bind(&model); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{
			"plantuml": topology.RenderNwdiagPlantUML(&model),
		})
	})
}
