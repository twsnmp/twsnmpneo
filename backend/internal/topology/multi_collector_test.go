package topology

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

type failingSSHRunner struct{}

func (failingSSHRunner) Run(_ context.Context, _ *datastore.NodeEnt, _ string) (string, error) {
	return "", fmt.Errorf("ssh: handshake failed: unable to authenticate")
}

func TestMultiCollector_SNMPNoneGuardAndSSHAuthError(t *testing.T) {
	nw := &datastore.NetworkEnt{ID: "nw1", Name: "SW1", IP: "10.0.0.1", SnmpMode: "none", Community: "public"}
	if canUseNetworkSNMP(nw) {
		t.Fatalf("expected canUseNetworkSNMP to return false when SnmpMode=none")
	}
	if GetSNMPAgentForNetwork(nw, 2, 0) != nil {
		t.Fatalf("expected GetSNMPAgentForNetwork to return nil when SnmpMode=none")
	}

	nd := &datastore.NodeEnt{ID: "nd1", Name: "N1", IP: "10.0.0.2", SnmpMode: "none", Community: "public"}
	if canUseNodeSNMP(nd) {
		t.Fatalf("expected canUseNodeSNMP to return false when SnmpMode=none")
	}

	_, err := CollectSSHTopologyWithError(context.Background(), nil, failingSSHRunner{}, nd, "auto", 0)
	if err == nil {
		t.Fatalf("expected CollectSSHTopologyWithError to propagate SSH auth error")
	}
}

func TestMultiCollector_PortParsersGNMIAndSSH(t *testing.T) {
	gnmiJSON := []byte(`{
		"openconfig-interfaces:interface": [
			{"name": "Loopback0", "state": {"oper-status": "UP", "ifindex": 1}},
			{"name": "Ethernet1", "state": {"oper-status": "UP", "ifindex": 10}},
			{"name": "Ethernet2", "state": {"oper-status": "DOWN", "ifindex": 11}}
		]
	}`)
	gPorts := parsePortsFromOpenConfigInterfaces(gnmiJSON)
	if len(gPorts) != 2 || gPorts[0].Name != "Ethernet1" || gPorts[0].State != "up" || gPorts[1].State != "down" {
		t.Fatalf("unexpected gNMI ports: %+v", gPorts)
	}

	ciscoOut := "Port      Name               Status       Vlan       Duplex  Speed Type\nGi0/1     uplink             connected    trunk      a-full  a-1000\nGi0/2     pc1                notconnect   10         auto    auto\n"
	cPorts := parsePortsFromCiscoInterfacesStatus(ciscoOut)
	if len(cPorts) != 2 || cPorts[0].Name != "Gi0/1" || cPorts[0].State != "up" || cPorts[1].State != "down" {
		t.Fatalf("unexpected Cisco SSH ports: %+v", cPorts)
	}

	linuxJSON := `[{"ifindex":1,"ifname":"lo","operstate":"UNKNOWN"},{"ifindex":2,"ifname":"eth0","operstate":"UP"}]`
	lPorts := parsePortsFromLinuxIPLink(linuxJSON)
	if len(lPorts) != 1 || lPorts[0].Name != "eth0" || lPorts[0].State != "up" {
		t.Fatalf("unexpected Linux SSH ports: %+v", lPorts)
	}
}

func TestFindTopologyForNetworkWithProgress_DiagnosticsWhenNoCreds(t *testing.T) {
	ctx := context.Background()
	store, err := bbolt.New(t.TempDir() + "/diag.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	nw := &datastore.NetworkEnt{
		ID:       "nw-nocreds",
		Name:     "SW-NOCREDS",
		IP:       "192.0.2.10",
		SnmpMode: "none",
	}
	_ = store.SaveNetwork(ctx, nw)

	var events []CollectionProgressEvent
	resp, err := FindTopologyForNetworkWithProgress(ctx, store, nw, func(ev CollectionProgressEvent) {
		events = append(events, ev)
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Diagnostics) == 0 || resp.Diagnostics[0].Status != "error" {
		t.Fatalf("expected error diagnostic when no protocols configured, got %+v", resp.Diagnostics)
	}
	if len(events) == 0 || events[len(events)-1].Phase != "done" {
		t.Fatalf("expected final progress event phase=done, got %+v", events)
	}
}

func TestUnregCredInheritanceAndDedup(t *testing.T) {
	src := &datastore.NetworkEnt{
		SnmpMode:     "v2c",
		Community:    "twsnmp",
		GNMIPort:     "57400",
		GNMIUser:     "admin",
		GNMIPassword: "secret",
		SSHUser:      "netops",
	}
	rn1 := &datastore.NetworkEnt{Name: "SW2", IP: "10.0.0.2", SystemID: "aa:bb:cc:dd:ee:02"}
	inheritUnregCredsFromNetwork(rn1, src)
	if rn1.GNMIPort != "57400" || rn1.SSHUser != "netops" || rn1.Community != "twsnmp" {
		t.Fatalf("expected creds inherited onto unregistered network, got %+v", rn1)
	}
	list := []*datastore.NetworkEnt{rn1}
	if !isDuplicateUnregNet(list, &datastore.NetworkEnt{IP: "10.0.0.2"}) {
		t.Errorf("expected duplicate by IP to be detected")
	}
	if !isDuplicateUnregNet(list, &datastore.NetworkEnt{SystemID: "AA:BB:CC:DD:EE:02"}) {
		t.Errorf("expected duplicate by SystemID (case-insensitive) to be detected")
	}
}

type failingGNMIGetter struct{ err error }

func (f failingGNMIGetter) GetJSON(_ context.Context, _ string) ([]byte, error) {
	return nil, f.err
}

func TestGNMI_AuthErrorPropagatesAndAristaSSHLLDPParses(t *testing.T) {
	nd := &datastore.NodeEnt{ID: "nd-gnmi", Name: "SW-VEOS", IP: "10.100.10.13", GNMIPort: "6030", GNMIUser: "admin", GNMIPassword: "wrong"}
	_, err := CollectGNMITopology(context.Background(), failingGNMIGetter{
		err: fmt.Errorf("rpc error: code = Unauthenticated desc = invalid credentials"),
	}, nd, 0)
	if err == nil {
		t.Fatalf("expected CollectGNMITopology to return fatal Unauthenticated error, got nil")
	}

	aristaOut := `Interface Ethernet1 detected 1 LLDP neighbors:

  Neighbor 5000.0004.0000/"Gi0/3", age 0:00:12
  - Chassis ID type: MAC address (4)
    Chassis ID     : 5000.0004.0000
  - Port ID type   : Interface name (5)
    Port ID        : "Gi0/3"
  - System Name: "SW-CORE1"
  - Management Address : 10.100.10.11
`
	evs := ParseCiscoLLDPNeighborsDetail("NET:veos", aristaOut, 1000)
	if len(evs) != 1 {
		t.Fatalf("expected 1 Arista EOS LLDP evidence, got %d", len(evs))
	}
	if evs[0].SrcPort != "Ethernet1" || evs[0].DstPort != "Gi0/3" || evs[0].Metadata["sys_name"] != "SW-CORE1" || evs[0].Metadata["man_ip"] != "10.100.10.11" {
		t.Fatalf("unexpected Arista LLDP evidence: %+v", evs[0])
	}

	// Verify SSH CDP resolves via Device ID / sys_name fallback even when CDP reports an unregistered secondary IP
	cdpOut := `-------------------------
Device ID: SW-CORE1.lab.local
Entry address(es):
  IP address: 10.100.99.11
Platform: Cisco IOSv,  Capabilities: Switch IGMP
Interface: GigabitEthernet0/1,  Port ID (outgoing port): GigabitEthernet0/2
`
	cdpEvs := ParseCiscoCDPNeighborsDetail("nd-dist", cdpOut, 1000)
	if len(cdpEvs) != 1 {
		t.Fatalf("expected 1 CDP evidence, got %d", len(cdpEvs))
	}
	res := NewEntityResolver()
	res.SeedFromDatastore(
		[]*datastore.NodeEnt{
			{ID: "nd-dist", Name: "SW-DIST-IOS.lab.local", IP: "10.100.10.12"},
			{ID: "nd-core-dup", Name: "SW-CORE1", IP: "10.100.1.2"},
		},
		[]*datastore.NetworkEnt{
			{ID: "nw-core", Name: "SW-CORE1", IP: "10.100.10.11"},
		},
	)
	res.Resolve()
	fused := FuseEvidences(res, cdpEvs, FusionOptions{Now: time.Unix(0, 1000)})
	if len(fused.Links) != 1 {
		t.Fatalf("expected 1 fused SSH-CDP link via sys_name fallback, got %d (%+v)", len(fused.Links), fused.Links)
	}
	if fused.Links[0].SrcMapID != "NET:nw-core" && fused.Links[0].DstMapID != "NET:nw-core" {
		t.Fatalf("expected link to resolve to NET:nw-core, got %+v", fused.Links[0])
	}

	// Verify OpenConfig gNMI parser handles module-prefixed JSON_IETF keys
	ocJSON := []byte(`{
		"openconfig-lldp:interfaces": {
			"openconfig-lldp:interface": [{
				"openconfig-lldp:name": "Ethernet1",
				"openconfig-lldp:neighbors": {
					"openconfig-lldp:neighbor": [{
						"openconfig-lldp:state": {
							"openconfig-lldp:chassis-id": "50:00:00:04:00:00",
							"openconfig-lldp:system-name": "SW-CORE1.lab.local",
							"openconfig-lldp:port-id": "Gi0/3",
							"openconfig-lldp:management-address": "10.100.10.11"
						}
					}]
				}
			}]
		}
	}`)
	gnmiEvs := ParseOpenConfigLLDP("NET:veos", ocJSON, 1000)
	if len(gnmiEvs) != 1 || gnmiEvs[0].SrcPort != "Ethernet1" || gnmiEvs[0].DstPort != "Gi0/3" || gnmiEvs[0].Metadata["sys_name"] != "SW-CORE1.lab.local" {
		t.Fatalf("unexpected module-prefixed gNMI LLDP evidence: %+v", gnmiEvs)
	}
}
