package diag

import "testing"

func TestParseTarget(t *testing.T) {
	tests := []struct {
		raw     string
		host    string
		port    int
		hasPort bool
	}{
		{"exemplo.com", "exemplo.com", 0, false},
		{"8.8.8.8", "8.8.8.8", 0, false},
		{"exemplo.com:8080", "exemplo.com", 8080, true},
		{"https://exemplo.com:443", "exemplo.com", 443, true},
		{"http://exemplo.com/", "exemplo.com", 0, false},
		{"https://exemplo.com:443/", "exemplo.com", 443, true},
		{"[::1]:443", "::1", 443, true},
		{"2001:db8::1", "2001:db8::1", 0, false},
		{"exemplo.com:naoNumero", "exemplo.com:naoNumero", 0, false},
		{"  8.8.8.8  ", "8.8.8.8", 0, false},
	}
	for _, tt := range tests {
		got := ParseTarget(tt.raw)
		if got.Host != tt.host || got.Port != tt.port || got.HasPort != tt.hasPort {
			t.Errorf("ParseTarget(%q) = {%q %d %v}, quer {%q %d %v}",
				tt.raw, got.Host, got.Port, got.HasPort, tt.host, tt.port, tt.hasPort)
		}
	}
}

func TestStats(t *testing.T) {
	mn, avg, mx := stats([]float64{10, 20, 30})
	if mn != 10 || avg != 20 || mx != 30 {
		t.Errorf("stats = %v %v %v", mn, avg, mx)
	}
	if mn, avg, mx := stats(nil); mn != 0 || avg != 0 || mx != 0 {
		t.Errorf("stats(nil) = %v %v %v", mn, avg, mx)
	}
}

func TestUnique(t *testing.T) {
	got := unique([]string{"b", "a", "b", "", "::", "0.0.0.0", "c."})
	want := []string{"a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("unique = %v, quer %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unique = %v, quer %v", got, want)
		}
	}
}

func TestIpTokens(t *testing.T) {
	got := ipTokens("   DNS Servers . . . . . . . . . . . : 8.8.8.8")
	if len(got) != 1 || got[0] != "8.8.8.8" {
		t.Errorf("ipTokens = %v", got)
	}
	if out := ipTokens("   Servidores DNS . . . . . . . . . . : 1.1.1.1"); len(out) != 1 || out[0] != "1.1.1.1" {
		t.Errorf("ipTokens pt = %v", out)
	}
}
