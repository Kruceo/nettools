// Package i18n holds the interface and report translations.
package i18n

import (
	"os"
	"strings"
)

// Lang is a supported language tag.
type Lang string

// Supported languages.
const (
	EN Lang = "en-US"
	PT Lang = "pt-BR"
)

// Supported lists every language in display order.
var Supported = []Lang{EN, PT}

// Parse maps a loose tag ("en", "en-us", "pt", "pt_BR", "Portuguese") to a
// supported language, defaulting to English.
func Parse(tag string) Lang {
	t := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(tag), "_", "-"))
	switch {
	case t == "":
		return EN
	case strings.HasPrefix(t, "pt"), strings.HasPrefix(t, "portugu"):
		return PT
	default:
		return EN
	}
}

// Detect guesses the language from the environment.
func Detect() Lang {
	for _, key := range []string{"NETTOOLS_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(key); v != "" {
			return Parse(v)
		}
	}
	return EN
}

// UI holds the frontend-facing strings the backend needs (dialogs and errors).
type UI struct {
	SaveCSVTitle  string
	SaveTextTitle string
	ErrNoHosts    string
	ErrNoPorts    string
	ErrNoNetwork  string
	ErrNeedTarget string
	ErrBadTarget  string
	ErrNeedHost   string

	ErrBadCIDR      string
	ErrBadPort      string
	ErrTooManyPairs string
}

// UITexts returns the dialog/error strings for lang.
func UITexts(lang Lang) UI {
	if lang == PT {
		return UI{
			SaveCSVTitle:  "Salvar CSV",
			SaveTextTitle: "Salvar relatório",
			ErrNoHosts:    "informe ao menos um host",
			ErrNoPorts:    "informe ao menos uma porta",
			ErrNoNetwork:  "informe a rede em CIDR (ex.: 10.0.0.0/22)",
			ErrNeedTarget: "informe um domínio, IP ou host:porta",
			ErrBadTarget:  "alvo inválido: %q",
			ErrNeedHost:   "informe o host (domínio ou IP)",

			ErrBadCIDR:      "rede CIDR inválida: %q",
			ErrBadPort:      "porta ou intervalo inválido: %q (use portas de 1 a 65535)",
			ErrTooManyPairs: "o limite é de %d pares únicos de host e porta; reduza a lista de hosts ou portas",
		}
	}
	return UI{
		SaveCSVTitle:  "Save CSV",
		SaveTextTitle: "Save report",
		ErrNoHosts:    "enter at least one host",
		ErrNoPorts:    "enter at least one port",
		ErrNoNetwork:  "enter the network in CIDR form (e.g. 10.0.0.0/22)",
		ErrNeedTarget: "enter a domain, IP or host:port",
		ErrBadTarget:  "invalid target: %q",
		ErrNeedHost:   "enter the host (domain or IP)",

		ErrBadCIDR:      "invalid CIDR network: %q",
		ErrBadPort:      "invalid port or range: %q (use ports 1 through 65535)",
		ErrTooManyPairs: "the limit is %d unique host and port pairs; shorten the host or port list",
	}
}
