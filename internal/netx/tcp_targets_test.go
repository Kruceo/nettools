package netx

import "testing"

func TestTCPTargetPairLimit(t *testing.T) {
	hosts, ports, err := ParseTCPTargets("192.0.2.1,192.0.2.1/32", "1-50000,443")
	if err != nil || len(hosts)*len(ports) != MaxTCPPairs {
		t.Fatalf("expected exact limit: %d hosts, %d ports, %v", len(hosts), len(ports), err)
	}
	for _, tt := range []struct{ hosts, ports, kind string }{
		{"192.0.2.1", "1-50001", "tooManyPairs"},
		{"192.0.2.0/31", "1-25001", "tooManyPairs"},
		{"::/0", "443", "tooManyPairs"},
		{"192.0.2.1,192.0.2.0/33", "443", "badCIDR"},
		{"", "443", "noHosts"},
		{"localhost", "", "noPorts"},
	} {
		hosts, ports, err := ParseTCPTargets(tt.hosts, tt.ports)
		if target, ok := err.(*TCPTargetError); !ok || target.Kind != tt.kind || hosts != nil || ports != nil {
			t.Errorf("%q / %q: expected %s, got %v", tt.hosts, tt.ports, tt.kind, err)
		}
	}
}
