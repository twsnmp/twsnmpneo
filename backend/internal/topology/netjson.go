package topology

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

// NetJSONGraph represents a standard NetJSON NetworkGraph object.
type NetJSONGraph struct {
	Type     string        `json:"type"`
	Protocol string        `json:"protocol"`
	Version  string        `json:"version,omitempty"`
	Metric   string        `json:"metric,omitempty"`
	Label    string        `json:"label,omitempty"`
	Nodes    []NetJSONNode `json:"nodes"`
	Links    []NetJSONLink `json:"links"`
}

// NetJSONNode represents a node in a NetJSON NetworkGraph.
type NetJSONNode struct {
	ID             string         `json:"id"`
	Label          string         `json:"label,omitempty"`
	LocalAddresses []string       `json:"local_addresses,omitempty"`
	Properties     map[string]any `json:"properties,omitempty"`
}

// NetJSONLink represents a link in a NetJSON NetworkGraph.
type NetJSONLink struct {
	Source     string         `json:"source"`
	Target     string         `json:"target"`
	Cost       float64        `json:"cost,omitempty"`
	Properties map[string]any `json:"properties,omitempty"`
}

// NodeChange describes a modified node between two snapshots.
type NodeChange struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	OldState string `json:"old_state"`
	NewState string `json:"new_state"`
}

// LinkChange describes a modified link between two snapshots.
type LinkChange struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	OldState string `json:"old_state"`
	NewState string `json:"new_state"`
}

// TopologyDiff summarizes structural and state differences between two NetJSON graphs.
type TopologyDiff struct {
	AddedNodes   []NetJSONNode `json:"added_nodes"`
	RemovedNodes []NetJSONNode `json:"removed_nodes"`
	ChangedNodes []NodeChange  `json:"changed_nodes"`
	AddedLinks   []NetJSONLink `json:"added_links"`
	RemovedLinks []NetJSONLink `json:"removed_links"`
	ChangedLinks []LinkChange  `json:"changed_links"`
	Summary      struct {
		AddedNodes   int `json:"added_nodes"`
		RemovedNodes int `json:"removed_nodes"`
		ChangedNodes int `json:"changed_nodes"`
		AddedLinks   int `json:"added_links"`
		RemovedLinks int `json:"removed_links"`
		ChangedLinks int `json:"changed_links"`
	} `json:"summary"`
}

// BuildNetJSON converts TWSNMP NEO topology entities into a NetJSON NetworkGraph.
func BuildNetJSON(
	nodes []*datastore.NodeEnt,
	networks []*datastore.NetworkEnt,
	lines []*datastore.LineEnt,
	pollings []*datastore.PollingEnt,
	mapName string,
	includeMetrics bool,
) *NetJSONGraph {
	if mapName == "" {
		mapName = "TWSNMP NEO"
	}
	pollingByID := make(map[string]*datastore.PollingEnt, len(pollings))
	for _, p := range pollings {
		if p != nil {
			pollingByID[p.ID] = p
		}
	}

	graph := &NetJSONGraph{
		Type:     "NetworkGraph",
		Protocol: "twsnmpneo",
		Version:  "1.0",
		Metric:   "state",
		Label:    mapName,
		Nodes:    make([]NetJSONNode, 0, len(nodes)+len(networks)),
		Links:    make([]NetJSONLink, 0, len(lines)),
	}

	for _, n := range nodes {
		if n == nil {
			continue
		}
		props := map[string]any{
			"kind":  "node",
			"ip":    n.IP,
			"mac":   n.MAC,
			"state": n.State,
			"icon":  n.Icon,
			"x":     n.X,
			"y":     n.Y,
		}
		if n.Vendor != "" {
			props["vendor"] = n.Vendor
		}
		if n.Descr != "" {
			props["descr"] = n.Descr
		}
		if n.Loc != "" {
			props["loc"] = n.Loc
		}
		if n.ManualLocked {
			props["manual_locked"] = true
		}
		var addrs []string
		if n.IP != "" {
			addrs = []string{n.IP}
		}
		graph.Nodes = append(graph.Nodes, NetJSONNode{
			ID:             n.ID,
			Label:          n.Name,
			LocalAddresses: addrs,
			Properties:     props,
		})
	}

	for _, nw := range networks {
		if nw == nil {
			continue
		}
		props := map[string]any{
			"kind":      "network",
			"ip":        nw.IP,
			"unmanaged": nw.Unmanaged,
			"ports":     len(nw.Ports),
			"x":         nw.X,
			"y":         nw.Y,
		}
		if nw.Descr != "" {
			props["descr"] = nw.Descr
		}
		if nw.NodeID != "" {
			props["node_id"] = nw.NodeID
		}
		if nw.SystemID != "" {
			props["chassis_id"] = nw.SystemID
		}
		if nw.ManualLocked {
			props["manual_locked"] = true
		}
		var addrs []string
		if nw.IP != "" {
			addrs = []string{nw.IP}
		}
		graph.Nodes = append(graph.Nodes, NetJSONNode{
			ID:             "NET:" + nw.ID,
			Label:          nw.Name,
			LocalAddresses: addrs,
			Properties:     props,
		})
	}

	for _, l := range lines {
		if l == nil || l.NodeID1 == "" || l.NodeID2 == "" {
			continue
		}
		props := map[string]any{
			"id":    l.ID,
			"state": l.State,
			"width": l.Width,
		}
		infoStr := l.Info
		if l.PollingInfo != "" {
			if infoStr != "" {
				infoStr = fmt.Sprintf("%s (%s)", l.PollingInfo, infoStr)
			} else {
				infoStr = l.PollingInfo
			}
		}
		if infoStr != "" {
			props["info"] = infoStr
		}
		if l.Port != "" {
			props["port"] = l.Port
		}
		layer := l.Layer
		if layer == "" {
			layer = string(LayerL2Physical)
		}
		props["layer"] = layer
		if l.ConfidenceScore > 0 {
			props["confidence"] = l.ConfidenceScore
		}
		if l.Origin != "" {
			props["origin"] = l.Origin
		}
		if l.ManualLocked {
			props["manual_locked"] = true
		}
		if len(l.LAGMembers) > 0 {
			props["lag_members"] = l.LAGMembers
		}
		if len(l.VLANs) > 0 {
			props["vlans"] = l.VLANs
		}
		cost := stateToCost(l.State)
		if includeMetrics {
			metrics := make(map[string]any)
			for _, pid := range []string{l.PollingID1, l.PollingID2, l.PollingID} {
				if pid == "" {
					continue
				}
				if p, ok := pollingByID[pid]; ok && p.Result != nil {
					metrics[pid] = p.Result
				}
			}
			if len(metrics) > 0 {
				props["metrics"] = metrics
			}
		}
		graph.Links = append(graph.Links, NetJSONLink{
			Source:     l.NodeID1,
			Target:     l.NodeID2,
			Cost:       cost,
			Properties: props,
		})
	}

	return graph
}

func stateToCost(state string) float64 {
	switch strings.ToLower(state) {
	case "high":
		return 100.0
	case "low":
		return 50.0
	case "warn":
		return 20.0
	case "unknown":
		return 10.0
	default:
		return 1.0
	}
}

// ParseNetJSON parses a NetJSON NetworkGraph payload into TWSNMP NEO nodes and lines.
func ParseNetJSON(data []byte) ([]*datastore.NodeEnt, []*datastore.LineEnt, error) {
	var graph NetJSONGraph
	if err := json.Unmarshal(data, &graph); err != nil {
		return nil, nil, fmt.Errorf("decode netjson: %w", err)
	}
	if graph.Type != "" && !strings.EqualFold(graph.Type, "NetworkGraph") {
		return nil, nil, fmt.Errorf("unsupported NetJSON type %q (expected NetworkGraph)", graph.Type)
	}

	nodes := make([]*datastore.NodeEnt, 0, len(graph.Nodes))
	nodeIDMap := make(map[string]string, len(graph.Nodes))

	total := len(graph.Nodes)
	cols := int(math.Ceil(math.Sqrt(float64(maxInt(total, 1)))))

	for i, nn := range graph.Nodes {
		if nn.ID == "" {
			continue
		}
		id := nn.ID
		name := nn.Label
		if name == "" {
			name = nn.ID
		}
		ip := propString(nn.Properties, "ip")
		if ip == "" && len(nn.LocalAddresses) > 0 {
			ip = nn.LocalAddresses[0]
		}
		mac := propString(nn.Properties, "mac")
		state := propString(nn.Properties, "state")
		if state == "" {
			state = "unknown"
		}
		icon := propString(nn.Properties, "icon")
		if icon == "" {
			icon = "router"
		}
		descr := propString(nn.Properties, "descr")
		vendor := propString(nn.Properties, "vendor")
		loc := propString(nn.Properties, "loc")

		x, okX := propInt(nn.Properties, "x")
		y, okY := propInt(nn.Properties, "y")
		if !okX || !okY {
			x = 120 + (i%cols)*140
			y = 120 + (i/cols)*120
		}

		nodeIDMap[nn.ID] = id
		nodes = append(nodes, &datastore.NodeEnt{
			ID:           id,
			Name:         name,
			IP:           ip,
			MAC:          mac,
			State:        state,
			Icon:         icon,
			Descr:        descr,
			Vendor:       vendor,
			Loc:          loc,
			X:            x,
			Y:            y,
			AddrMode:     "ip",
			ManualLocked: propBool(nn.Properties, "manual_locked"),
		})
	}

	lines := make([]*datastore.LineEnt, 0, len(graph.Links))
	for _, nl := range graph.Links {
		if nl.Source == "" || nl.Target == "" {
			continue
		}
		srcID, okSrc := nodeIDMap[nl.Source]
		dstID, okDst := nodeIDMap[nl.Target]
		if !okSrc {
			srcID = nl.Source
		}
		if !okDst {
			dstID = nl.Target
		}
		id := propString(nl.Properties, "id")
		if id == "" {
			id = datastore.GenerateID()
		}
		state := propString(nl.Properties, "state")
		if state == "" {
			state = "normal"
		}
		info := propString(nl.Properties, "info")
		if info == "" && nl.Cost > 0 {
			info = fmt.Sprintf("cost=%.2f", nl.Cost)
		}
		port := propString(nl.Properties, "port")
		width, okW := propInt(nl.Properties, "width")
		if !okW || width <= 0 {
			width = 2
		}
		lines = append(lines, &datastore.LineEnt{
			ID:              id,
			NodeID1:         srcID,
			NodeID2:         dstID,
			State:           state,
			Info:            info,
			Port:            port,
			Width:           width,
			Layer:           propString(nl.Properties, "layer"),
			ConfidenceScore: propFloat(nl.Properties, "confidence"),
			Origin:          propString(nl.Properties, "origin"),
			ManualLocked:    propBool(nl.Properties, "manual_locked"),
			LAGMembers:      propStringSlice(nl.Properties, "lag_members"),
			VLANs:           propIntSlice(nl.Properties, "vlans"),
		})
	}

	return nodes, lines, nil
}

// ComputeDiff computes structural and state differences between two NetJSON graphs.
func ComputeDiff(from, to *NetJSONGraph) *TopologyDiff {
	diff := &TopologyDiff{
		AddedNodes:   []NetJSONNode{},
		RemovedNodes: []NetJSONNode{},
		ChangedNodes: []NodeChange{},
		AddedLinks:   []NetJSONLink{},
		RemovedLinks: []NetJSONLink{},
		ChangedLinks: []LinkChange{},
	}
	if from == nil {
		from = &NetJSONGraph{}
	}
	if to == nil {
		to = &NetJSONGraph{}
	}

	fromNodes := make(map[string]NetJSONNode, len(from.Nodes))
	for _, n := range from.Nodes {
		fromNodes[n.ID] = n
	}
	toNodes := make(map[string]NetJSONNode, len(to.Nodes))
	for _, n := range to.Nodes {
		toNodes[n.ID] = n
	}

	for id, tn := range toNodes {
		fn, exists := fromNodes[id]
		if !exists {
			diff.AddedNodes = append(diff.AddedNodes, tn)
			continue
		}
		oldState := propString(fn.Properties, "state")
		newState := propString(tn.Properties, "state")
		if oldState != newState {
			diff.ChangedNodes = append(diff.ChangedNodes, NodeChange{
				ID:       id,
				Label:    tn.Label,
				OldState: oldState,
				NewState: newState,
			})
		}
	}
	for id, fn := range fromNodes {
		if _, exists := toNodes[id]; !exists {
			diff.RemovedNodes = append(diff.RemovedNodes, fn)
		}
	}

	linkKey := func(l NetJSONLink) string {
		layer := propString(l.Properties, "layer")
		suffix := ""
		if layer != "" && layer != string(LayerL2Physical) {
			suffix = "|" + layer
		}
		if l.Source <= l.Target {
			return l.Source + "->" + l.Target + suffix
		}
		return l.Target + "->" + l.Source + suffix
	}

	fromLinks := make(map[string]NetJSONLink, len(from.Links))
	for _, l := range from.Links {
		fromLinks[linkKey(l)] = l
	}
	toLinks := make(map[string]NetJSONLink, len(to.Links))
	for _, l := range to.Links {
		toLinks[linkKey(l)] = l
	}

	for k, tl := range toLinks {
		fl, exists := fromLinks[k]
		if !exists {
			diff.AddedLinks = append(diff.AddedLinks, tl)
			continue
		}
		oldState := propString(fl.Properties, "state")
		newState := propString(tl.Properties, "state")
		if oldState != newState {
			diff.ChangedLinks = append(diff.ChangedLinks, LinkChange{
				Source:   tl.Source,
				Target:   tl.Target,
				OldState: oldState,
				NewState: newState,
			})
		}
	}
	for k, fl := range fromLinks {
		if _, exists := toLinks[k]; !exists {
			diff.RemovedLinks = append(diff.RemovedLinks, fl)
		}
	}

	diff.Summary.AddedNodes = len(diff.AddedNodes)
	diff.Summary.RemovedNodes = len(diff.RemovedNodes)
	diff.Summary.ChangedNodes = len(diff.ChangedNodes)
	diff.Summary.AddedLinks = len(diff.AddedLinks)
	diff.Summary.RemovedLinks = len(diff.RemovedLinks)
	diff.Summary.ChangedLinks = len(diff.ChangedLinks)
	return diff
}

func propString(props map[string]any, key string) string {
	if props == nil {
		return ""
	}
	if v, ok := props[key]; ok && v != nil {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprint(v)
	}
	return ""
}

func propInt(props map[string]any, key string) (int, bool) {
	if props == nil {
		return 0, false
	}
	v, ok := props[key]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

func propBool(props map[string]any, key string) bool {
	if props == nil {
		return false
	}
	v, ok := props[key]
	if !ok || v == nil {
		return false
	}
	b, _ := v.(bool)
	return b
}

func propFloat(props map[string]any, key string) float64 {
	if props == nil {
		return 0
	}
	v, ok := props[key]
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return 0
	}
}

func propStringSlice(props map[string]any, key string) []string {
	if props == nil {
		return nil
	}
	v, ok := props[key]
	if !ok || v == nil {
		return nil
	}
	switch s := v.(type) {
	case []string:
		return append([]string(nil), s...)
	case []any:
		out := make([]string, 0, len(s))
		for _, item := range s {
			if str, ok := item.(string); ok && str != "" {
				out = append(out, str)
			}
		}
		return out
	default:
		return nil
	}
}

func propIntSlice(props map[string]any, key string) []int {
	if props == nil {
		return nil
	}
	v, ok := props[key]
	if !ok || v == nil {
		return nil
	}
	switch s := v.(type) {
	case []int:
		return append([]int(nil), s...)
	case []any:
		out := make([]int, 0, len(s))
		for _, item := range s {
			switch n := item.(type) {
			case float64:
				out = append(out, int(n))
			case int:
				out = append(out, n)
			}
		}
		return out
	default:
		return nil
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
