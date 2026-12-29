package topology

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
	"github.com/twsnmp/twsnmpneo/backend/internal/sshops"
)

func TestTopologyScheduler_ConcurrencyBackoffAndPause(t *testing.T) {
	ctx := context.Background()
	store, err := bbolt.New(t.TempDir() + "/sched.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	for _, id := range []string{"sw1", "sw2", "sw3", "sw4"} {
		_ = store.SaveNetwork(ctx, &datastore.NetworkEnt{
			ID: id, Name: id, IP: "10.0.0." + id[2:], Community: "public",
		})
	}

	var active int32
	var maxActive int32
	failSw2 := true

	exec := func(ctx context.Context, kind TopologyJobKind, nw *datastore.NetworkEnt) error {
		cur := atomic.AddInt32(&active, 1)
		for {
			prev := atomic.LoadInt32(&maxActive)
			if cur <= prev || atomic.CompareAndSwapInt32(&maxActive, prev, cur) {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		if nw.ID == "sw2" && failSw2 {
			return errors.New("snmp timeout")
		}
		return nil
	}

	sched := NewTopologyScheduler(store, SchedulerConfig{
		MaxConcurrency: 2,
		BaseBackoff:    1 * time.Hour,
		MaxBackoff:     2 * time.Hour,
		MaxJitter:      0,
	}, exec)

	// Run 1: sw2 fails and enters backoff; max concurrency must stay <= 2
	stat1, err := sched.RunJob(ctx, JobMacsuck)
	if err != nil {
		t.Fatalf("RunJob error: %v", err)
	}
	if stat1.LastSuccess != 3 || stat1.LastFailed != 1 || stat1.LastSkipped != 0 {
		t.Fatalf("unexpected Run 1 stats: %+v", stat1)
	}
	if atomic.LoadInt32(&maxActive) > 2 {
		t.Errorf("expected max concurrency <= 2, got %d", maxActive)
	}

	// Run 2: sw2 must be skipped due to exponential backoff
	stat2, err := sched.RunJob(ctx, JobMacsuck)
	if err != nil {
		t.Fatalf("RunJob 2 error: %v", err)
	}
	if stat2.LastSuccess != 3 || stat2.LastFailed != 0 || stat2.LastSkipped != 1 {
		t.Fatalf("expected sw2 skipped in backoff, got %+v", stat2)
	}

	// Run 3: HA Standby pause skips execution entirely
	SetPaused(true)
	defer SetPaused(false)
	stat3, err := sched.RunJob(ctx, JobArpnip)
	if err != nil {
		t.Fatalf("paused RunJob error: %v", err)
	}
	if stat3.LastSuccess != 0 || stat3.LastRunStart != 0 {
		t.Errorf("expected paused job not to run, got %+v", stat3)
	}
}

type mockGNMIGetter struct {
	responses map[string][]byte
}

func (m *mockGNMIGetter) GetJSON(_ context.Context, path string) ([]byte, error) {
	if raw, ok := m.responses[path]; ok {
		return raw, nil
	}
	return nil, errors.New("not found")
}

func TestGNMICollector_OpenConfigLLDPInterfacesNetworkInstances(t *testing.T) {
	mock := &mockGNMIGetter{
		responses: map[string][]byte{
			ocPathLLDP: []byte(`{
				"openconfig-lldp:lldp": {
					"interfaces": {
						"interface": [
							{
								"name": "Ethernet1",
								"neighbors": {
									"neighbor": [
										{
											"id": "1",
											"state": {
												"chassis-id": "AA:BB:CC:DD:EE:02",
												"system-name": "spine-02",
												"port-id": "Ethernet1",
												"management-address": "10.0.0.2"
											}
										}
									]
								}
							}
						]
					}
				}
			}`),
			ocPathInterfaces: []byte(`{
				"openconfig-interfaces:interfaces": {
					"interface": [
						{
							"name": "Ethernet1",
							"openconfig-if-ethernet:ethernet": {
								"state": {
									"mac-address": "aa:bb:cc:dd:ee:01",
									"openconfig-if-aggregate:aggregate-id": "Port-Channel1"
								},
								"openconfig-vlan:switched-vlan": {
									"state": {
										"access-vlan": 10,
										"trunk-vlans": [20, 30]
									}
								}
							},
							"subinterfaces": {
								"subinterface": [
									{
										"index": 0,
										"openconfig-if-ip:ipv4": {
											"addresses": {
												"address": [{"ip": "10.0.0.1"}]
											}
										},
										"openconfig-if-ip:ipv6": {
											"addresses": {
												"address": [{"ip": "2001:db8::1"}, {"ip": "fe80::1"}]
											}
										}
									}
								]
							}
						}
					]
				}
			}`),
			ocPathNetworkInstances: []byte(`{
				"openconfig-network-instance:network-instances": {
					"network-instance": [
						{
							"name": "VRF-PROD",
							"protocols": {
								"protocol": [
									{
										"bgp": {
											"neighbors": {
												"neighbor": [
													{"neighbor-address": "10.0.0.2", "state": {"session-state": "ESTABLISHED", "peer-as": 65002}},
													{"neighbor-address": "10.0.0.9", "state": {"session-state": "IDLE", "peer-as": 65009}}
												]
											}
										}
									},
									{
										"ospfv2": {
											"areas": {
												"area": [
													{
														"identifier": "0.0.0.0",
														"neighbors": {
															"neighbor": [
																{"router-id": "3.3.3.3", "state": {"address": "10.0.0.3", "adjacency-state": "FULL"}}
															]
														}
													}
												]
											}
										}
									}
								]
							}
						}
					]
				}
			}`),
		},
	}

	node := &datastore.NodeEnt{ID: "leaf-01", Name: "leaf-01", IP: "10.0.0.1"}
	res, err := CollectGNMITopology(context.Background(), mock, node, time.Now().UnixNano())
	if err != nil {
		t.Fatalf("CollectGNMITopology error: %v", err)
	}
	if len(res.Identities) != 1 || len(res.Identities[0].MACs) != 1 || len(res.Identities[0].IPs) < 2 {
		t.Fatalf("unexpected gNMI identity: %+v", res.Identities)
	}
	if len(res.LAGs) != 1 || res.LAGs[0].AggPortName != "Port-Channel1" {
		t.Fatalf("expected 1 LAG bundle Port-Channel1, got %+v", res.LAGs)
	}
	if len(res.VLANs) != 3 {
		t.Fatalf("expected 3 VLAN memberships (10, 20, 30), got %d", len(res.VLANs))
	}

	sources := map[EvidenceSource]int{}
	for _, ev := range res.Evidences {
		sources[ev.Source]++
	}
	if sources[SourceGNMILLDP] != 1 || sources[SourceBGP] != 1 || sources[SourceOSPF] != 1 {
		t.Fatalf("expected 1 gNMI LLDP + 1 established BGP + 1 full OSPF evidence, got %+v", sources)
	}
}

type mockSSHRunner struct {
	outputs map[string]string
}

func (m *mockSSHRunner) Run(_ context.Context, _ *datastore.NodeEnt, cmd string) (string, error) {
	// Verify every command issued by SSHCollector passes the read-only allowlist!
	if err := sshops.ValidateAllowedCommand("", cmd); err != nil {
		return "", err
	}
	if out, ok := m.outputs[cmd]; ok {
		return out, nil
	}
	return "", errors.New("no output")
}

func TestSSHCollector_CiscoAndLinuxParsers(t *testing.T) {
	// 1. Verify shell injection is still strictly rejected by allowlist
	if err := sshops.ValidateAllowedCommand("", "show lldp neighbors detail; rm -rf /"); err == nil {
		t.Fatalf("expected shell metacharacter command to be rejected")
	}

	// 2. Cisco profile
	ciscoRunner := &mockSSHRunner{
		outputs: map[string]string{
			"show lldp neighbors detail": `
------------------------------------------------
Local Intf: Gi1/0/1
Chassis id: aabb.ccdd.ee02
Port id: Gi0/1
System Name: dist-sw-02
Management Addresses:
    IP: 10.0.0.2
`,
			"show etherchannel summary": `
1      Po1(SU)         LACP      Gi1/0/23(P) Gi1/0/24(P)
`,
			"show ip ospf neighbor": `
Neighbor ID     Pri   State           Dead Time   Address         Interface
2.2.2.2           1   FULL/DR         00:00:35    10.0.0.2        Vlan10
`,
			"show ip bgp summary": `
Neighbor        V           AS MsgRcvd MsgSent   TblVer  InQ OutQ Up/Down  State/PfxRcd
10.0.0.3        4        65003     120     118       10    0    0 01:23:45        5
10.0.0.4        4        65004       0       0        1    0    0 never    Idle
`,
		},
	}

	ciscoNode := &datastore.NodeEnt{ID: "rtr-1", Name: "rtr-1", IP: "10.0.0.1", Icon: "router"}
	cRes, err := CollectSSHTopology(context.Background(), nil, ciscoRunner, ciscoNode, "cisco", time.Now().UnixNano())
	if err != nil {
		t.Fatalf("Cisco CollectSSHTopology error: %v", err)
	}
	if len(cRes.LAGs) != 1 || cRes.LAGs[0].AggPortName != "Po1" || len(cRes.LAGs[0].MemberPorts) != 2 {
		t.Fatalf("expected Po1 LAG with 2 members, got %+v", cRes.LAGs)
	}
	cSources := map[EvidenceSource]int{}
	for _, ev := range cRes.Evidences {
		cSources[ev.Source]++
	}
	if cSources[SourceSSHCLI] != 1 || cSources[SourceOSPF] != 1 || cSources[SourceBGP] != 1 {
		t.Fatalf("unexpected Cisco SSH evidences: %+v", cSources)
	}

	// 3. Linux profile
	linuxRunner := &mockSSHRunner{
		outputs: map[string]string{
			"lldpctl -f json": `{"lldp":{"interface":[{"eth0":{"chassis":{"access-sw-01":{"id":{"value":"aa:bb:cc:00:00:10"},"mgmt-ip":"10.0.1.1"}},"port":{"id":{"value":"Gi1/0/5"}}}}]}}`,
			"ip -j neigh":     `[{"dst":"10.0.1.1","dev":"eth0","lladdr":"aa:bb:cc:00:00:10","state":["REACHABLE"]},{"dst":"2001:db8::1","dev":"eth0","lladdr":"aa:bb:cc:00:00:10","state":["STALE"]}]`,
		},
	}
	linuxNode := &datastore.NodeEnt{ID: "lin-1", Name: "app-01", IP: "10.0.1.50", Icon: "linux"}
	lRes, err := CollectSSHTopology(context.Background(), nil, linuxRunner, linuxNode, "linux", time.Now().UnixNano())
	if err != nil {
		t.Fatalf("Linux CollectSSHTopology error: %v", err)
	}
	lSources := map[EvidenceSource]int{}
	for _, ev := range lRes.Evidences {
		lSources[ev.Source]++
	}
	if lSources[SourceSSHCLI] != 1 || lSources[SourceARP] != 1 || lSources[SourceNDP] != 1 {
		t.Fatalf("unexpected Linux SSH evidences: %+v", lSources)
	}
}

func TestAnalyzeFDBTopology_UplinkAndVirtualUnmanagedSwitch(t *testing.T) {
	resolver := NewEntityResolver()
	sw1 := &datastore.NetworkEnt{
		ID: "sw1", Name: "CoreSW", IP: "10.0.0.1", SystemID: "AA:00:00:00:00:01",
		Ports: []datastore.PortEnt{{ID: "24", Index: "24", Name: "Gi1/0/24"}},
	}
	sw2 := &datastore.NetworkEnt{
		ID: "sw2", Name: "EdgeSW", IP: "10.0.0.2", SystemID: "AA:00:00:00:00:02",
		Ports: []datastore.PortEnt{
			{ID: "1", Index: "1", Name: "Gi1/0/1"},
			{ID: "10", Index: "10", Name: "Gi1/0/10"},
		},
	}
	nodes := []*datastore.NodeEnt{
		{ID: "h1", Name: "PC-1", IP: "10.0.1.11", MAC: "10:11:11:00:00:01"},
		{ID: "h2", Name: "PC-2", IP: "10.0.1.12", MAC: "10:11:11:00:00:02"},
		{ID: "h3", Name: "PC-3", IP: "10.0.1.13", MAC: "10:11:11:00:00:03"},
		{ID: "srv1", Name: "Srv-1", IP: "10.0.0.10", MAC: "22:22:22:00:00:01"},
	}
	resolver.SeedFromDatastore(nodes, []*datastore.NetworkEnt{sw1, sw2})
	resolver.Resolve()

	// LLDP is disabled between sw1(p24) and sw2(p1):
	// sw1 learns sw2's MAC + h1,h2,h3 on p24; sw2 learns sw1's MAC + srv1 on p1 (disjoint sets!).
	// On sw2 port 10 (access port), h1, h2, h3 are all learned -> virtual unmanaged switch should be synthesized!
	snapshots := []SwitchFDBSnapshot{
		{
			Network: sw1,
			FDBEntries: []*FDBTableEnt{
				{MAC: "AA:00:00:00:00:02", IfIndex: 24},
				{MAC: "10:11:11:00:00:01", IfIndex: 24},
				{MAC: "10:11:11:00:00:02", IfIndex: 24},
				{MAC: "10:11:11:00:00:03", IfIndex: 24},
				{MAC: "22:22:22:00:00:01", IfIndex: 5},
			},
			IfNames: map[int]string{24: "Gi1/0/24", 5: "Gi1/0/5"},
		},
		{
			Network: sw2,
			FDBEntries: []*FDBTableEnt{
				{MAC: "AA:00:00:00:00:01", IfIndex: 1},
				{MAC: "22:22:22:00:00:01", IfIndex: 1},
				{MAC: "10:11:11:00:00:01", IfIndex: 10},
				{MAC: "10:11:11:00:00:02", IfIndex: 10},
				{MAC: "10:11:11:00:00:03", IfIndex: 10},
			},
			IfNames: map[int]string{1: "Gi1/0/1", 10: "Gi1/0/10"},
		},
	}

	res := AnalyzeFDBTopology(resolver, snapshots, 2, time.Now().UnixNano())
	if len(res.UplinkEvidences) != 1 {
		t.Fatalf("expected 1 FDB set-intersection uplink between sw1 and sw2, got %d", len(res.UplinkEvidences))
	}
	if len(res.VirtualNetworks) != 1 || !res.VirtualNetworks[0].Unmanaged {
		t.Fatalf("expected 1 synthesized virtual unmanaged switch on sw2:Gi1/0/10, got %+v", res.VirtualNetworks)
	}
	// 1 uplink (sw2 -> virtual SW) + 3 host lines (virtual SW -> h1, h2, h3) = 4 lines
	if len(res.VirtualLines) != 4 {
		t.Fatalf("expected 4 virtual switch lines (1 uplink + 3 hosts), got %d", len(res.VirtualLines))
	}
}
