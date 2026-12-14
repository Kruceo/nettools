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
		name, in, want string
	}{
		{
			"linux",
			"5 packets transmitted, 5 received, 0% packet loss, time 4001ms",
			"0% packet loss",
		},
		{
			"linux partial",
			"5 packets transmitted, 4 received, 25% packet loss",
			"25% packet loss",
		},
		{"windows", "Packets: Sent = 5, Received = 5, Lost = 0 (0% loss),", "Packets: Sent = 5, Received = 5, Lost = 0 (0% loss),"},
		{"windows pt", "Pacotes: Enviados = 5, Perdidos = 1 (25% perdidos),", "Pacotes: Enviados = 5, Perdidos = 1 (25% perdidos),"},
		{"macos", "5 packets transmitted, 5 packets received, 0.0% packet loss", "0.0% packet loss"},
		{"nothing", "foo bar", ""},
	}
	for _, tt := range tests {
		if got := parsePacketLoss(tt.in); got != tt.want {
			t.Errorf("%s: parsePacketLoss() = %q, quer %q", tt.name, got, tt.want)
		}
	}
}

func TestParsePingStats(t *testing.T) {
	mn, avg, mx, ok := ParsePingStats("rtt min/avg/max/mdev = 1.234/2.345/3.456/0.500 ms")
	if !ok || mn != 1.234 || avg != 2.345 || mx != 3.456 {
		t.Errorf("unix stats = %v %v %v %v", mn, avg, mx, ok)
	}

	mn, avg, mx, ok = ParsePingStats("    Minimum = 10ms, Maximum = 20ms, Average = 15ms")
	if !ok || mn != 10 || avg != 15 || mx != 20 {
		t.Errorf("windows stats = %v %v %v %v", mn, avg, mx, ok)
	}

	mn, avg, mx, ok = ParsePingStats("    Mínimo = 10ms, Máximo = 20ms, Média = 15ms")
	if !ok || mn != 10 || avg != 15 || mx != 20 {
		t.Errorf("windows pt stats = %v %v %v %v", mn, avg, mx, ok)
	}

	if _, _, _, ok := ParsePingStats("sem estatísticas"); ok {
		t.Error("deveria falhar sem estatísticas")
	}
}

func TestParsePorts(t *testing.T) {
	got := ParsePorts("443, 80;8080|22")
	want := []int{22, 80, 443, 8080}
	if len(got) != len(want) {
		t.Fatalf("ParsePorts = %v, quer %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ParsePorts = %v, quer %v", got, want)
		}
	}
	if out := ParsePorts("0,70000,abc,"); len(out) != 0 {
		t.Errorf("portas inválidas deveriam ser descartadas, veio %v", out)
	}
}

func TestParseHosts(t *testing.T) {
	got := ParseHosts(" 8.8.8.8, 1.1.1.1 8.8.8.8 ; exemplo.com ")
	want := []string{"8.8.8.8", "1.1.1.1", "exemplo.com"}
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
