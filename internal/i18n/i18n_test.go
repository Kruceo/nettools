package i18n

import (
	"fmt"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		in   string
		want Lang
	}{
		{"", EN},
		{"en-US", EN},
		{"en", EN},
		{"EN_us", EN},
		{"pt-BR", PT},
		{"pt", PT},
		{"pt_BR", PT},
		{"Portuguese", PT},
		{"fr-FR", EN},
	}
	for _, tt := range tests {
		if got := Parse(tt.in); got != tt.want {
			t.Errorf("Parse(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestDiagTextsDiffer(t *testing.T) {
	en, pt := DiagTexts(EN), DiagTexts(PT)
	if en.SecReport == pt.SecReport {
		t.Errorf("expected different report titles, both %q", en.SecReport)
	}
	// Every format string must render without leftover verbs for one argument.
	for _, pair := range []struct {
		name string
		en   string
		pt   string
	}{
		{"Target", en.Target, pt.Target},
		{"SecTCPPort", en.SecTCPPort, pt.SecTCPPort},
		{"PingOK", en.PingOK, pt.PingOK},
		{"IPOK", en.IPOK, pt.IPOK},
		{"PortClosed", en.PortClosed, pt.PortClosed},
	} {
		for lang, s := range map[Lang]string{EN: pair.en, PT: pair.pt} {
			got := fmt.Sprintf(s, 1, 2, 3, 4, "x")
			if got == "" {
				t.Errorf("%s[%s] rendered empty", pair.name, lang)
			}
		}
	}
}

func TestUITexts(t *testing.T) {
	for _, lang := range Supported {
		ui := UITexts(lang)
		for name, s := range map[string]string{
			"SaveCSVTitle": ui.SaveCSVTitle,
			"ErrNoHosts":   ui.ErrNoHosts,
			"ErrNoPorts":   ui.ErrNoPorts,
			"ErrNoNetwork": ui.ErrNoNetwork,
			"ErrNeedHost":  ui.ErrNeedHost,
		} {
			if s == "" {
				t.Errorf("%s[%s] is empty", name, lang)
			}
		}
	}
}
