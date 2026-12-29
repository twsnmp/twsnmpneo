package discover

import (
	"context"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

func TestRunSeedBFS_HopLimitAndCIDRBoundary(t *testing.T) {
	// Graph:
	// 10.0.0.1 (seed, hop 0) -> 10.0.0.2 (hop 1), 8.8.8.8 (outside CIDR -> blocked), 127.0.0.1 (loopback -> blocked)
	// 10.0.0.2 (hop 1)       -> 10.0.1.1 (hop 2), 10.0.0.1 (cycle -> ignored)
	// 10.0.1.1 (hop 2)       -> 10.0.2.1 (hop 3 -> pruned when maxHops=2)
	graph := map[string][]string{
		"10.0.0.1": {"10.0.0.2", "8.8.8.8", "127.0.0.1"},
		"10.0.0.2": {"10.0.1.1", "10.0.0.1"},
		"10.0.1.1": {"10.0.2.1"},
		"10.0.2.1": {"10.0.3.1"},
	}
	fetcher := func(_ context.Context, ip string) []string {
		return graph[ip]
	}

	allowed := ParseAllowedCIDRs([]string{"10.0.0.0/16"}, []string{"10.0.0.1"})
	hops := RunSeedBFS(context.Background(), []string{"10.0.0.1"}, 2, allowed, 100, fetcher)

	got := make(map[string]int, len(hops))
	for _, h := range hops {
		got[h.IP] = h.Hop
	}

	if len(got) != 3 {
		t.Fatalf("expected 3 discovered IPs within maxHops=2 and 10.0.0.0/16, got %+v", got)
	}
	if got["10.0.0.1"] != 0 || got["10.0.0.2"] != 1 || got["10.0.1.1"] != 2 {
		t.Errorf("unexpected hop distances: %+v", got)
	}
	if _, leaked := got["8.8.8.8"]; leaked {
		t.Errorf("public IP 8.8.8.8 should have been blocked by AllowedCIDRs")
	}
	if _, tooDeep := got["10.0.2.1"]; tooDeep {
		t.Errorf("hop 3 IP 10.0.2.1 should have been pruned by maxHops=2")
	}
}

func TestStartDiscover_SeedBFSStreamsProgressAndStopsCleanly(t *testing.T) {
	store, err := bbolt.New(t.TempDir() + "/seed.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	eng := &Engine{}
	conf := &datastore.DiscoverConfEnt{
		Mode:         "seed_bfs",
		SeedIPs:      []string{"192.0.2.1"},
		MaxHops:      2,
		AllowedCIDRs: []string{"192.0.2.0/24"},
		Timeout:      1,
		Retry:        0,
	}
	if err := eng.StartDiscover(context.Background(), store, conf); err != nil {
		t.Fatalf("StartDiscover(seed_bfs) error: %v", err)
	}

	// Wait briefly for streaming BFS to advance Sent >= 1 without hanging
	deadline := time.Now().Add(4 * time.Second)
	var st DiscoverStat
	for time.Now().Before(deadline) {
		st = eng.GetDiscoverStats()
		if st.Sent >= 1 || !st.Running {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	eng.StopDiscover()

	if st.Sent < 1 {
		t.Errorf("expected streaming seed_bfs to advance Sent >= 1 promptly, got %+v", st)
	}
}

func TestFindInvalidCIDRs(t *testing.T) {
	invalid := FindInvalidCIDRs([]string{"10.100.0.0./16", "192.168.1.241/32", "10.0.0.1", "bad-cidr"})
	if len(invalid) != 2 || invalid[0] != "10.100.0.0./16" || invalid[1] != "bad-cidr" {
		t.Fatalf("unexpected invalid CIDRs: %v", invalid)
	}
}

func TestMibToString_NilReturnsEmpty(t *testing.T) {
	if got := mibToString(nil); got != "" {
		t.Fatalf("expected mibToString(nil) == \"\", got %q", got)
	}
	if got := mibToString([]byte("  R-CORE  ")); got != "R-CORE" {
		t.Fatalf("expected trimmed string R-CORE, got %q", got)
	}
}
