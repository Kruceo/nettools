package mtr

import (
	"fmt"
	"testing"
	"time"
)

// Real Windows tracert output (English), with a silent hop in the middle.
func TestParseTracertEnglish(t *testing.T) {
	out := "Tracing route to 1.1.1.1 over a maximum of 30 hops\r\n" +
		"\r\n" +
		"  1     1 ms     1 ms     1 ms  192.168.1.1\r\n" +
		"  2     3 ms     2 ms     3 ms  100.70.0.1\r\n" +
		"  3     *        *        *     Request timed out.\r\n" +
		"  4    11 ms    10 ms    12 ms  1.1.1.1\r\n" +
		"\r\n" +
		"Trace complete.\r\n"

	hops := parseTracert(out)
	if len(hops) != 4 {
		t.Fatalf("got %d hops, want 4: %+v", len(hops), hops)
	}
	if hops[0].Index != 1 || hops[0].Host != "192.168.1.1" {
		t.Errorf("hop 1 = %+v", hops[0])
	}
	if hops[0].Best != 1 || hops[0].Worst != 1 || hops[0].Sent != 3 {
		t.Errorf("hop 1 stats = %+v", hops[0])
	}
	if hops[2].Host != "*" || hops[2].Sent != 0 {
		t.Errorf("hop 3 should be a timeout, got %+v", hops[2])
	}
	if hops[3].Host != "1.1.1.1" || hops[3].Avg < 10.9 || hops[3].Avg > 11.1 {
		t.Errorf("hop 4 = %+v", hops[3])
	}
}

// Portuguese Windows, "<1 ms" values and a timed-out hop in local language.
func TestParseTracertPortuguese(t *testing.T) {
	out := "Rastreando a rota para 1.1.1.1 com no máximo 30 saltos\r\n" +
		"\r\n" +
		"  1    <1 ms    <1 ms    <1 ms  192.168.1.1\r\n" +
		"  2     3 ms     3 ms     4 ms  100.70.0.1\r\n" +
		"  3     *        *        *     Esgotado o tempo limite do pedido.\r\n" +
		"  4    20 ms    21 ms    20 ms  1.1.1.1\r\n" +
		"\r\n" +
		"Rastreamento concluído.\r\n"

	hops := parseTracert(out)
	if len(hops) != 4 {
		t.Fatalf("got %d hops, want 4: %+v", len(hops), hops)
	}
	if hops[0].Best != 0 {
		t.Errorf("<1 ms should parse as 0, got %+v", hops[0])
	}
	if hops[2].Host != "*" {
		t.Errorf("timed-out hop = %+v, want *", hops[2])
	}
	if hops[3].Host != "1.1.1.1" {
		t.Errorf("hop 4 = %+v", hops[3])
	}
}

// Without -d, tracert prints "name [address]"; the address must win.
func TestParseTracertResolvesName(t *testing.T) {
	out := "  1     1 ms     1 ms     1 ms  router.lan [192.168.1.1]\r\n" +
		"  2    10 ms    10 ms    10 ms  one.one.one.one [1.1.1.1]\r\n"
	hops := parseTracert(out)
	if len(hops) != 2 {
		t.Fatalf("got %d hops, want 2", len(hops))
	}
	if hops[0].Host != "192.168.1.1" || hops[1].Host != "1.1.1.1" {
		t.Errorf("hosts = %q, %q", hops[0].Host, hops[1].Host)
	}
}

// The bug reported on Windows: pathping output in a non-English locale used to
// yield zero hops. It must now work regardless of the header language.
func TestParsePathpingLocalized(t *testing.T) {
	out := "Rastreando a rota para 1.1.1.1 com no máximo 30 saltos\r\n" +
		"\r\n" +
		"  0  DESKTOP [192.168.1.10]\r\n" +
		"  1  192.168.1.1\r\n" +
		"  2     *        *        *\r\n" +
		"  3  1.1.1.1\r\n" +
		"\r\n" +
		"Computando estatísticas por 75 segundos...\r\n" +
		"\r\n" +
		"            Origem para Aqui   Este Nó/Enlace\r\n" +
		"Salto  RTT    Perdido/Enviado = Pct  Endereço\r\n" +
		"  0                                           DESKTOP [192.168.1.10]\r\n" +
		"                                0/ 100 =  0%   |\r\n" +
		"  1    1ms     0/ 100 =  0%     0/ 100 =  0%  192.168.1.1\r\n"

	hops := parsePathping(out)
	if len(hops) != 4 {
		t.Fatalf("got %d hops, want 4: %+v", len(hops), hops)
	}
	if hops[0].Host != "192.168.1.10" {
		t.Errorf("hop 0 host = %q, want the bracketed address", hops[0].Host)
	}
	if hops[2].Host != "*" {
		t.Errorf("hop 2 = %+v, want a timeout", hops[2])
	}
	if hops[3].Host != "1.1.1.1" {
		t.Errorf("hop 3 = %+v", hops[3])
	}
}

// tracert must be preferred over pathping: it is installed everywhere and does
// not wait seconds per hop.
func TestWindowsToolsPreferTracert(t *testing.T) {
	var names []string
	for _, tool := range windowsTools() {
		names = append(names, tool.name)
	}
	if len(names) < 3 || names[0] != "mtr" || names[1] != "tracert" || names[2] != "pathping" {
		t.Fatalf("tool order = %v, want mtr, tracert, pathping", names)
	}
}

func TestTracertArgs(t *testing.T) {
	args := tracertArgs(Options{Target: "1.1.1.1", MaxHop: 15})
	joined := ""
	for _, a := range args {
		joined += a + " "
	}
	for _, want := range []string{"-d", "-h 15", "-w", "1.1.1.1"} {
		if !contains(joined, want) {
			t.Errorf("args %q missing %q", joined, want)
		}
	}
}

// tracert sends three probes per hop and cannot be told to send fewer, so the
// per-probe timeout must stay small: it is the only thing keeping a round fast.
func TestTracertTimeoutStaysShort(t *testing.T) {
	var o Options
	o.Target = "1.1.1.1"
	if err := o.normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if o.Timeout > time.Second {
		t.Errorf("default probe timeout = %v, want <= 1s", o.Timeout)
	}

	args := tracertArgs(o)
	for i, a := range args {
		if a == "-w" && i+1 < len(args) {
			var ms int
			if _, err := fmt.Sscanf(args[i+1], "%d", &ms); err != nil {
				t.Fatalf("bad -w value %q", args[i+1])
			}
			if ms > 1000 {
				t.Errorf("-w %dms is too slow with 3 probes per hop", ms)
			}
			return
		}
	}
	t.Fatal("tracertArgs did not set -w")
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
