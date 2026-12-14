package mtr

import "testing"

func TestParseMtrReport(t *testing.T) {
	out := `Start: 2024-01-01T00:00:00+0000
HOST: host                Loss%   Snt   Last   Avg  Best  Wrst StDev
  1.|-- 192.168.1.1         0.0%    10    1.2   1.4   1.0   2.1   0.3
  2.|-- ???               100.0    10    0.0   0.0   0.0   0.0   0.0
  3.|-- 1.1.1.1             0.0%    10    9.8  10.2   9.1  12.4   0.9
`
	hops := parseMtrReport(out)
	if len(hops) != 3 {
		t.Fatalf("got %d hops, want 3: %+v", len(hops), hops)
	}
	if hops[0].Index != 1 || hops[0].Host != "192.168.1.1" || hops[0].Avg != 1.4 || hops[0].Sent != 10 {
		t.Errorf("hop 1 = %+v", hops[0])
	}
	if hops[1].Index != 2 || hops[1].Host != "*" {
		t.Errorf("hop 2 should be a timeout, got %+v", hops[1])
	}
	if hops[2].Host != "1.1.1.1" || hops[2].Worst != 12.4 {
		t.Errorf("hop 3 = %+v", hops[2])
	}
}

func TestParseTraceroute(t *testing.T) {
	out := `traceroute to 1.1.1.1 (1.1.1.1), 30 hops max, 60 byte packets
 1  192.168.1.1  1.234 ms  1.111 ms  1.000 ms
 2  * * *
 3  10.0.0.1  8.500 ms  9.100 ms  22.400 ms
 4  1.1.1.1  10.200 ms  10.500 ms  11.000 ms
`
	hops := parseTraceroute(out)
	if len(hops) != 4 {
		t.Fatalf("got %d hops, want 4: %+v", len(hops), hops)
	}
	if hops[0].Index != 1 || hops[0].Host != "192.168.1.1" {
		t.Errorf("hop 1 = %+v", hops[0])
	}
	if hops[1].Host != "*" {
		t.Errorf("hop 2 should be '*', got %q", hops[1].Host)
	}
	if hops[3].Host != "1.1.1.1" || hops[3].Best != 10.2 || hops[3].Worst != 11.0 {
		t.Errorf("hop 4 = %+v", hops[3])
	}
}

// A single timeout probe (traceroute -q 1) prints just "N  *", with no trailing
// columns; those hops must still show up so the live table keeps its rows.
func TestParseTracerouteSingleTimeout(t *testing.T) {
	out := `traceroute to 1.1.1.1 (1.1.1.1), 20 hops max, 40 byte packets
 1  192.168.1.1  2.369 ms
 2  *
 3  1.1.1.1  20.229 ms
`
	hops := parseTraceroute(out)
	if len(hops) != 3 {
		t.Fatalf("got %d hops, want 3: %+v", len(hops), hops)
	}
	if hops[1].Index != 2 || hops[1].Host != "*" {
		t.Errorf("hop 2 = %+v, want a timeout", hops[1])
	}
	if hops[2].Host != "1.1.1.1" || hops[2].Last != 20.229 {
		t.Errorf("hop 3 = %+v", hops[2])
	}
}

func TestParseTracepath(t *testing.T) {
	out := ` 1?: [LOCALHOST]                      pmtu 1500
 1:  192.168.1.1                                           1.234ms
 2:  10.0.0.1                                              8.500ms
 3:  1.1.1.1                                              10.200ms reached
`
	hops := parseTracepath(out)
	if len(hops) != 3 {
		t.Fatalf("got %d hops, want 3: %+v", len(hops), hops)
	}
	if hops[2].Host != "1.1.1.1" {
		t.Errorf("last hop = %+v", hops[2])
	}
}

func TestParsePathping(t *testing.T) {
	out := `Tracing route to 1.1.1.1 over a maximum of 30 hops
  0  host.lan [192.168.1.10]
  1  192.168.1.1
  2      *        *        *
  3  1.1.1.1

Computing statistics for 75 seconds...
            Source to Here   This Node/Link
Hop  RTT    Lost/Sent = Pct  Lost/Sent = Pct  Address
  0                                           host.lan [192.168.1.10]
                                0/ 100 =  0%   |
  1    1ms     0/ 100 =  0%     0/ 100 =  0%  192.168.1.1
`
	hops := parsePathping(out)
	if len(hops) != 4 {
		t.Fatalf("got %d hops, want 4: %+v", len(hops), hops)
	}
	if hops[0].Host != "192.168.1.10" {
		t.Errorf("hop 0 host = %q, want the bracketed IP", hops[0].Host)
	}
	if hops[2].Host != "*" {
		t.Errorf("hop 2 should be '*', got %q", hops[2].Host)
	}
	if hops[3].Host != "1.1.1.1" {
		t.Errorf("hop 3 = %+v", hops[3])
	}
}

func TestTraceRejectsEmptyTarget(t *testing.T) {
	if _, _, err := Trace(t.Context(), Options{Target: "  "}, nil); err == nil {
		t.Fatal("expected an error for an empty target")
	}
}
