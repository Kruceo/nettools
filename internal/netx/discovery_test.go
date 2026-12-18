package netx

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestDiscoverScansEntireCIDR(t *testing.T) {
	const network = "10.0.0.9/22"
	answers := map[string]bool{"10.0.0.1": true, "10.0.0.20": true, "10.0.0.255": true, "10.0.1.0": true}
	found := map[string]bool{}
	completed := 0
	err := discover(context.Background(), DiscoveryConfig{Network: network, Workers: 8, PingCount: 2}, func(r DiscoveryResult) {
		completed++
		if r.Found {
			found[r.FoundIP] = true
		} else if r.Attempts != 2 {
			t.Errorf("silent host had %d attempts, want 2", r.Attempts)
		}
	}, func(_ context.Context, ip string, _ time.Duration) (bool, float64, error) {
		if ip == "10.0.0.0" || ip == "10.0.3.255" {
			t.Errorf("probed reserved address %s", ip)
		}
		return answers[ip], 0, nil
	})
	if err != nil || completed != 1022 || len(found) != len(answers) {
		t.Fatalf("completed=%d found=%v err=%v", completed, found, err)
	}
	for ip := range answers {
		if !found[ip] {
			t.Errorf("missing %s", ip)
		}
	}
}

func TestDiscoverLiveLoopback(t *testing.T) {
	if os.Getenv("NETTOOLS_LIVE") != "1" {
		t.Skip("set NETTOOLS_LIVE=1 to run the live discovery test")
	}
	target := os.Getenv("NETTOOLS_DISCOVERY_TEST_IP")
	if target == "" {
		target = "127.0.0.1"
	}
	found := false
	err := Discover(context.Background(), DiscoveryConfig{Network: target + "/32", PingCount: 1, TimeoutMs: 1000}, func(r DiscoveryResult) {
		found = r.FoundIP == target
	})
	if err != nil || !found {
		t.Fatalf("%s did not answer ICMP: %v", target, err)
	}
}

func TestDiscoveryHostCount(t *testing.T) {
	for cidr, want := range map[string]uint64{"10.0.0.9/22": 1022, "10.0.0.0/31": 2, "255.255.255.255/32": 1} {
		if got, err := DiscoveryHostCount(cidr); err != nil || got != want {
			t.Errorf("%s: got %d, %v; want %d", cidr, got, err, want)
		}
	}
}
