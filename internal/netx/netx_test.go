package netx

import (
	"testing"
)

func TestSplit24(t *testing.T) {
	tests := []struct {
		cidr string
		want int
		ok   bool
	}{
		{"10.0.0.0/22", 4, true},
		{"10.0.0.0/24", 1, true},
		{"10.0.0.0/25", 1, true},
		{"10.0.0.0/16", 256, true},
		{"10.0.0.1/24", 1, true},
		{"10.0.0.0", 0, false},
		{"", 0, false},
		{"2001:db8::/32", 0, false},
	}
	for _, tt := range tests {
		got, err := Split24(tt.cidr)
		if tt.ok && err != nil {
			t.Errorf("Split24(%q) erro inesperado: %v", tt.cidr, err)
			continue
		}
		if !tt.ok {
			if err == nil {
				t.Errorf("Split24(%q) deveria falhar", tt.cidr)
			}
			continue
		}
		if len(got) != tt.want {
			t.Errorf("Split24(%q) = %d sub-redes, quer %d", tt.cidr, len(got), tt.want)
		}
	}
}

func TestSplit24Boundaries(t *testing.T) {
	got, err := Split24("192.168.0.0/22")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"192.168.0.0/24", "192.168.1.0/24", "192.168.2.0/24", "192.168.3.0/24"}
	for i, w := range want {
		if got[i].String() != w {
			t.Errorf("sub-rede %d = %s, quer %s", i, got[i].String(), w)
		}
	}
}

func TestHosts4(t *testing.T) {
	got := hosts4(mustPrefix(t, "10.0.0.0/24"))
	if len(got) != 254 {
		t.Fatalf("esperava 254 hosts, veio %d", len(got))
	}
	if got[0] != "10.0.0.1" || got[len(got)-1] != "10.0.0.254" {
		t.Errorf("primeiro/último host errados: %s .. %s", got[0], got[len(got)-1])
	}
}

func TestParsePacketLoss(t *testing.T) {
	tests := []struct {
		name       string
		sent, recv int
		want       string
	}{
		{"all received", 5, 5, "0.0% packet loss"},
		{"partial", 4, 3, "25.0% packet loss"},
		{"none", 5, 0, "100.0% packet loss"},
		{"nothing sent", 0, 0, ""},
	}
	for _, tt := range tests {
		if got := parsePacketLoss(tt.sent, tt.recv); got != tt.want {
			t.Errorf("%s: parsePacketLoss() = %q, quer %q", tt.name, got, tt.want)
		}
	}
}

func TestParsePingStats(t *testing.T) {
	mn, avg, mx, ok := ParsePingStats("min/avg/max/stddev = 1.234/2.345/3.456/0.500 ms")
	if !ok || mn != 1.234 || avg != 2.345 || mx != 3.456 {
		t.Errorf("unix stats = %v %v %v %v", mn, avg, mx, ok)
	}

	if _, _, _, ok := ParsePingStats("sem estatísticas"); ok {
		t.Error("deveria falhar sem estatísticas")
	}
}

func TestParsePorts(t *testing.T) {
	got, err := ParsePorts("443, 80;8080|22,80-82")
	if err != nil {
		t.Fatal(err)
	}
	want := []int{22, 80, 81, 82, 443, 8080}
	if len(got) != len(want) {
		t.Fatalf("ParsePorts = %v, quer %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ParsePorts = %v, quer %v", got, want)
		}
	}
	for _, invalid := range []string{"0", "65536", "abc", "2000-1000", "1-", "1-2-3"} {
		out, err := ParsePorts("443," + invalid)
		if target, ok := err.(*TCPTargetError); out != nil || !ok || target.Item != invalid {
			t.Errorf("invalid %q: got %v, %v", invalid, out, err)
		}
	}
}

func TestParseHosts(t *testing.T) {
	got, _, err := ParseTCPTargets("1.1.1.1, 192.0.2.1/30 192.0.2.2/31; exemplo.com,2001:db8::2/127,2001:0db8::3", "443")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1.1.1.1", "192.0.2.0", "192.0.2.1", "192.0.2.2", "192.0.2.3", "exemplo.com", "2001:db8::2", "2001:db8::3"}
	if len(got) != len(want) {
		t.Fatalf("ParseHosts = %v, quer %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ParseHosts = %v, quer %v", got, want)
		}
	}
}

func TestFinalize(t *testing.T) {
	s := finalize(Summary{Sent: 4, Recv: 3}, []float64{10, 20, 30})
	if s.LossPct != 25 {
		t.Errorf("LossPct = %v, quer 25", s.LossPct)
	}
	if s.MinMs != 10 || s.MaxMs != 30 || s.AvgMs != 20 {
		t.Errorf("rtt = %v/%v/%v, quer 10/20/30", s.MinMs, s.AvgMs, s.MaxMs)
	}

	empty := finalize(Summary{Sent: 2}, nil)
	if empty.MinMs != 0 || empty.MaxMs != 0 || empty.LossPct != 100 {
		t.Errorf("sem RTT: %+v", empty)
	}
}
