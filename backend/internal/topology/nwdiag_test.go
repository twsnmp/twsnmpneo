package topology

import (
	"fmt"
	"strings"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

func TestNwdiag_BuildAndRenderPlantUML(t *testing.T) {
	fw := &datastore.NodeEnt{
		ID:     "n-fw",
		Name:   "firewall",
		IP:     "192.168.10.1",
		AltIPs: []string{"10.0.20.1"},
		Role:   "gateway",
		State:  "normal",
	}
	web01 := &datastore.NodeEnt{ID: "n-web01", Name: "web01", IP: "192.168.10.11", Role: "server", State: "normal"}
	web02 := &datastore.NodeEnt{ID: "n-web02", Name: "web02", IP: "192.168.10.12", Role: "server", State: "warn"}
	appDB := &datastore.NodeEnt{ID: "n-appdb", Name: "app-db 01", IP: "10.0.20.10", Role: "server", VLAN: 20, State: "normal"}
	l3sw := &datastore.NetworkEnt{
		ID:     "nw-l3sw",
		Name:   "l3_sw",
		IP:     "10.0.20.2",
		AltIPs: []string{"10.0.10.1"},
		Role:   "switch",
		VLAN:   20,
	}

	nodes := []*datastore.NodeEnt{fw, web01, web02, appDB}
	for i := 50; i < 55; i++ {
		nodes = append(nodes, &datastore.NodeEnt{
			ID:    fmt.Sprintf("n-pc-%d", i),
			Name:  "pc",
			IP:    fmt.Sprintf("10.0.10.%d", i),
			Role:  "client",
			VLAN:  10,
			State: "normal",
		})
	}
	networks := []*datastore.NetworkEnt{l3sw}

	model := BuildNwdiagModel(nodes, networks, nil, nil, "Office LAN", DefaultNwdiagOptions())

	if model.TotalSubnets != 3 {
		t.Fatalf("expected 3 subnets, got %d", model.TotalSubnets)
	}
	if model.TotalBridges != 2 {
		t.Fatalf("expected 2 bridges (firewall, l3_sw), got %d", model.TotalBridges)
	}

	foundCollapsed := false
	for _, s := range model.Subnets {
		if s.CIDR == "10.0.10.0/24" {
			if len(s.Collapsed) != 1 {
				t.Fatalf("expected 1 collapsed group in 10.0.10.0/24, got %d", len(s.Collapsed))
			}
			if s.Collapsed[0].AddressRange != ".50-54" {
				t.Errorf("expected range .50-54, got %s", s.Collapsed[0].AddressRange)
			}
			if s.Collapsed[0].Count != 5 {
				t.Errorf("expected count 5, got %d", s.Collapsed[0].Count)
			}
			foundCollapsed = true
		}
	}
	if !foundCollapsed {
		t.Fatalf("subnet 10.0.10.0/24 not found")
	}

	puml := model.PlantUML
	if !strings.HasPrefix(puml, "@startuml\n") || !strings.Contains(puml, "nwdiag {") || !strings.HasSuffix(puml, "@enduml\n") {
		t.Fatalf("invalid PlantUML wrapper:\n%s", puml)
	}
	if !strings.Contains(puml, `title Office LAN`) {
		t.Errorf("expected title Office LAN in PlantUML:\n%s", puml)
	}
	if !strings.Contains(puml, `firewall [address = "192.168.10.1"];`) {
		t.Errorf("expected firewall DMZ entry in PlantUML:\n%s", puml)
	}
	if !strings.Contains(puml, `firewall [address = "10.0.20.1"];`) {
		t.Errorf("expected firewall VLAN20 entry in PlantUML:\n%s", puml)
	}
	if !strings.Contains(puml, `app_db_01 [address = "10.0.20.10", description = "app-db 01"];`) {
		t.Errorf("expected sanitized app_db_01 with description in PlantUML:\n%s", puml)
	}

	// Verify hiding a subnet excludes it from re-rendered PlantUML
	model.Subnets[0].Hidden = true
	hiddenCIDR := model.Subnets[0].CIDR
	rerendered := RenderNwdiagPlantUML(model)
	if strings.Contains(rerendered, hiddenCIDR) {
		t.Errorf("expected hidden subnet %s to be omitted from PlantUML", hiddenCIDR)
	}
}

func TestNwdiag_LineInferredBridgeAndRejectedExcluded(t *testing.T) {
	rtr := &datastore.NodeEnt{ID: "n-rtr", Name: "core-rtr", IP: "10.1.0.1", Icon: "router", State: "normal"}
	srv := &datastore.NodeEnt{ID: "n-srv", Name: "srv01", IP: "10.2.0.10", Icon: "server", State: "normal"}
	srv2 := &datastore.NodeEnt{ID: "n-srv2", Name: "srv02", IP: "10.3.0.10", Icon: "server", State: "normal"}

	lines := []*datastore.LineEnt{
		{ID: "l-1", NodeID1: rtr.ID, NodeID2: srv.ID, Layer: "L3", Status: "confirmed"},
		{ID: "l-rej", NodeID1: rtr.ID, NodeID2: srv2.ID, Layer: "L3", Status: "rejected"},
	}

	opts := DefaultNwdiagOptions()
	opts.IncludeLineBridges = true
	model := BuildNwdiagModel([]*datastore.NodeEnt{rtr, srv, srv2}, nil, lines, nil, "", opts)

	if model.TotalBridges != 1 {
		t.Fatalf("expected 1 line-inferred bridge, got %d", model.TotalBridges)
	}
	rtrNode := model.Nodes[rtr.ID]
	if !rtrNode.IsBridge {
		t.Errorf("expected router %s to be marked as bridge", rtr.Name)
	}
	if rtrNode.Role != "router" {
		t.Errorf("expected inferred role router from icon, got %q", rtrNode.Role)
	}
	if len(rtrNode.SubnetIDs) != 2 {
		t.Errorf("expected rejected line to be ignored (2 subnets), got %v", rtrNode.SubnetIDs)
	}

	opts.IncludeLineBridges = false
	modelNoLine := BuildNwdiagModel([]*datastore.NodeEnt{rtr, srv, srv2}, nil, lines, nil, "", opts)
	if modelNoLine.TotalBridges != 0 {
		t.Fatalf("expected 0 bridges when IncludeLineBridges=false, got %d", modelNoLine.TotalBridges)
	}
}

func TestNwdiag_DeduplicateNodeAndNetwork(t *testing.T) {
	nodeCore := &datastore.NodeEnt{
		ID:     "n-core",
		Name:   "R-CORE",
		IP:     "10.100.10.1",
		AltIPs: []string{"10.100.20.1"},
		Role:   "router",
		State:  "normal",
	}
	netCore := &datastore.NetworkEnt{
		ID:     "nw-core",
		NodeID: "n-core",
		Name:   "R-CORE",
		IP:     "10.100.10.1",
		AltIPs: []string{"10.100.20.1", "10.100.0.2"},
		Role:   "router",
	}

	model := BuildNwdiagModel([]*datastore.NodeEnt{nodeCore}, []*datastore.NetworkEnt{netCore}, nil, nil, "", DefaultNwdiagOptions())
	if model.TotalNodes != 1 {
		t.Fatalf("expected 1 deduplicated node, got %d", model.TotalNodes)
	}
	if model.TotalSubnets != 3 {
		t.Fatalf("expected 3 subnets (including merged AltIP 10.100.0.2), got %d", model.TotalSubnets)
	}
	for _, s := range model.Subnets {
		if len(s.Members) != 1 {
			t.Errorf("expected 1 member in subnet %s, got %d", s.CIDR, len(s.Members))
		}
	}
}

func TestNwdiag_GroupByVLANFromLinesAndARP(t *testing.T) {
	n1 := &datastore.NodeEnt{ID: "n1", Name: "host1", IP: "10.10.0.10", State: "normal"}
	n2 := &datastore.NodeEnt{ID: "n2", Name: "host2", IP: "10.10.0.20", State: "normal"}
	lines := []*datastore.LineEnt{
		{ID: "l1", NodeID1: "n1", NodeID2: "other", VLANs: []int{100}, Status: "confirmed"},
		{ID: "l2", NodeID1: "n2", NodeID2: "other", VLANs: []int{200}, Status: "confirmed"},
	}
	arps := []*datastore.ArpEnt{
		{IP: "10.10.0.99", MAC: "aa:bb:cc:dd:ee:ff", Vendor: "Apple"},
	}

	opts := DefaultNwdiagOptions()
	opts.GroupByVLAN = true
	opts.IncludeARP = true
	opts.CollapseLeafRanges = false

	model := BuildNwdiagModel([]*datastore.NodeEnt{n1, n2}, nil, lines, arps, "VLAN Test", opts)
	if model.TotalSubnets != 3 {
		t.Fatalf("expected 3 subnets (VLAN100, VLAN200, untagged ARP), got %d", model.TotalSubnets)
	}
	if _, ok := model.Nodes["ARP:10.10.0.99"]; !ok {
		t.Errorf("expected ARP host 10.10.0.99 to be included")
	}
}
