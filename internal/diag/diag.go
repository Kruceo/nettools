// Package diag implements the full network diagnostic report.
package diag

import (
	"context"
	"fmt"
	"net"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"nettools/internal/execx"
	"nettools/internal/netx"
)

// PingCount is the number of ICMP packets used by the diagnostic.
const PingCount = 20

// Target is a parsed host plus an optional custom port.
type Target struct {
	Host     string
	Port     int
	HasPort  bool
	Original string
}

// ParseTarget accepts example.com, 8.8.8.8, example.com:8080,
// https://example.com:443 and [::1]:443.
func ParseTarget(raw string) Target {
	t := Target{Original: strings.TrimSpace(raw)}
	cleaned := t.Original
	for _, scheme := range []string{"http://", "https://"} {
		cleaned = strings.TrimPrefix(cleaned, scheme)
	}
	cleaned = strings.TrimSuffix(cleaned, "/")

	// Bracketed IPv6, optionally with a port.
	if strings.HasPrefix(cleaned, "[") {
		if end := strings.Index(cleaned, "]"); end > 0 {
			t.Host = cleaned[1:end]
			rest := cleaned[end+1:]
			if strings.HasPrefix(rest, ":") {
				if p, err := strconv.Atoi(rest[1:]); err == nil {
					t.Port, t.HasPort = p, true
				}
			}
			return t
		}
	}

	// A single colon means host:port; more means bare IPv6.
	if strings.Count(cleaned, ":") == 1 {
		host, portTxt, _ := strings.Cut(cleaned, ":")
		if p, err := strconv.Atoi(portTxt); err == nil {
			return Target{Host: host, Port: p, HasPort: true, Original: t.Original}
		}
	}
	t.Host = cleaned
	return t
}

// Reporter receives report sections as they are produced.
type Reporter interface {
	Section(title string)
	Line(text string)
}

// Options tunes the diagnostic.
type Options struct {
	PingCount  int
	TCPCount   int
	PortChecks int
	Timeout    time.Duration
}

// DefaultOptions returns the original tool's parameters.
func DefaultOptions() Options {
	return Options{
		PingCount:  PingCount,
		TCPCount:   20,
		PortChecks: 10,
		Timeout:    5 * time.Second,
	}
}

// Run executes every diagnostic step for target, streaming into rep.
func Run(ctx context.Context, rep Reporter, target Target, opt Options) {
	now := time.Now()
	rep.Section("RELATÓRIO DE DIAGNÓSTICO DE REDE")
	rep.Line(fmt.Sprintf("Alvo: %s", target.Host))
	if target.HasPort {
		rep.Line(fmt.Sprintf("Porta customizada: %d", target.Port))
	}
	rep.Line("Data/Hora: " + now.Format("02/01/2006 15:04:05"))
	rep.Line(fmt.Sprintf("Sistema Operacional: %s (%s, %s)", osRelease(), runtime.GOARCH, runtime.Version()))

	rep.Section("CONFIGURAÇÕES DE REDE DA MÁQUINA")
	for _, line := range networkConfig(ctx) {
		rep.Line(line)
	}

	rep.Section("SERVIDORES DNS CONFIGURADOS")
	for _, line := range localDNS(ctx) {
		rep.Line(line)
	}

	rep.Section("RESOLUÇÃO DNS")
	resolved := resolveDNS(ctx, target.Host, rep)

	rep.Section("TESTE DE PING (ICMP)")
	testPing(ctx, target.Host, opt.PingCount, rep)

	if target.HasPort {
		rep.Section(fmt.Sprintf("TESTE DE CONECTIVIDADE TCP NA PORTA %d", target.Port))
		testTCPPort(ctx, target.Host, target.Port, resolved, opt, rep)
	}

	rep.Section("TRACEROUTE (MTR/TRACEPATH/TRACEROUTE)")
	traceroute(ctx, target.Host, resolved, rep)

	rep.Section("TESTE DE CONECTIVIDADE (PORTAS PADRÃO)")
	testDefaultPorts(ctx, target.Host, opt, rep)

	rep.Section("DIAGNÓSTICO CONCLUÍDO")
}

func osRelease() string {
	switch runtime.GOOS {
	case "windows":
		if r := execx.Run(context.Background(), 5*time.Second, "cmd", "/c", "ver"); r.Code == 0 {
			if s := strings.TrimSpace(r.Output()); s != "" {
				return "Windows " + strings.TrimPrefix(s, "Microsoft Windows ")
			}
		}
		return "Windows"
	case "darwin":
		if r := execx.Run(context.Background(), 5*time.Second, "sw_vers", "-productVersion"); r.Code == 0 {
			if s := strings.TrimSpace(r.Output()); s != "" {
				return "macOS " + s
			}
		}
		return "macOS"
	default:
		if data, err := os.ReadFile("/etc/os-release"); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(line, "PRETTY_NAME=") {
					return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
				}
			}
		}
		return "Linux"
	}
}

// networkConfig shells out to the platform's interface listing command.
func networkConfig(ctx context.Context) []string {
	var cmds [][]string
	switch runtime.GOOS {
	case "windows":
		cmds = [][]string{{"ipconfig", "/all"}}
	case "darwin":
		cmds = [][]string{{"ifconfig"}}
	default:
		cmds = [][]string{{"ip", "addr"}, {"ifconfig"}}
	}
	for _, c := range cmds {
		res := execx.Run(ctx, 10*time.Second, c[0], c[1:]...)
		if res.Code == 0 && strings.TrimSpace(res.Output()) != "" {
			return splitLines(res.Output())
		}
		if res.Err != nil {
			return []string{"❌ Erro ao obter configurações de rede: " + res.Err.Error()}
		}
	}
	return []string{"⚠ Não foi possível obter as configurações de rede"}
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	return lines
}

// localDNS lists the configured resolvers.
func localDNS(ctx context.Context) []string {
	var servers []string
	switch runtime.GOOS {
	case "windows":
		res := execx.Run(ctx, 10*time.Second, "ipconfig", "/all")
		inSection := false
		for _, line := range splitLines(res.Output()) {
			low := strings.ToLower(line)
			if strings.Contains(low, "dns servers") || strings.Contains(low, "servidores dns") {
				inSection = true
				servers = append(servers, ipTokens(line)...)
				continue
			}
			if inSection {
				if strings.HasPrefix(line, "\t") || len(line)-len(strings.TrimLeft(line, " ")) >= 10 {
					servers = append(servers, ipTokens(line)...)
				} else {
					inSection = false
				}
			}
		}
	case "darwin":
		res := execx.Run(ctx, 10*time.Second, "scutil", "--dns")
		for _, line := range splitLines(res.Output()) {
			if i := strings.Index(line, "nameserver["); i >= 0 {
				if _, val, ok := strings.Cut(line, ":"); ok {
					if ip := strings.TrimSpace(val); ip != "" {
						servers = append(servers, ip)
					}
				}
			}
		}
	default:
		if data, err := os.ReadFile("/etc/resolv.conf"); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				fields := strings.Fields(line)
				if len(fields) >= 2 && fields[0] == "nameserver" {
					servers = append(servers, fields[1])
				}
			}
		}
	}

	servers = unique(servers)
	if len(servers) == 0 {
		return []string{"⚠ Não foi possível detectar servidores DNS configurados"}
	}
	out := []string{"Servidores DNS configurados:"}
	for _, s := range servers {
		kind := "IPv4"
		if strings.Contains(s, ":") {
			kind = "IPv6"
		}
		out = append(out, fmt.Sprintf("  • %s (%s)", s, kind))
	}
	return out
}

func ipTokens(line string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(line, func(r rune) bool {
		return r == ' ' || r == '\t' || r == ',' || r == ':' || r == '(' || r == ')' || r == '.'
	}) {
		_ = f
	}
	// IPv4 addresses
	for _, f := range strings.Fields(line) {
		f = strings.Trim(f, ",.;()[]")
		if f == "" || f == ":" || f == "::" || f == "0.0.0.0" {
			continue
		}
		if net.ParseIP(f) != nil {
			out = append(out, f)
		}
	}
	return out
}

// resolveDNS resolves host through the system resolver and adds reverse lookups.
func resolveDNS(ctx context.Context, host string, rep Reporter) []string {
	ips, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil || len(ips) == 0 {
		rep.Line("❌ Nenhum IP encontrado para o domínio")
		return nil
	}
	ips = unique(ips)
	rep.Line("✓ Domínio resolvido com sucesso")
	rep.Line(fmt.Sprintf("IPs encontrados: %d", len(ips)))
	for _, ip := range ips {
		kind := "IPv4"
		if strings.Contains(ip, ":") {
			kind = "IPv6"
		}
		if names, err := net.LookupAddr(ip); err == nil && len(names) > 0 {
			rep.Line(fmt.Sprintf("  • %s (%s) → %s", ip, kind, strings.TrimSuffix(names[0], ".")))
		} else {
			rep.Line(fmt.Sprintf("  • %s (%s)", ip, kind))
		}
	}
	return ips
}

func testPing(ctx context.Context, host string, count int, rep Reporter) {
	res := netx.Ping(ctx, host, count, netx.DefaultPingTimeout)
	if !res.OK {
		rep.Line("❌ Ping falhou - Host pode estar inacessível ou bloqueando ICMP")
		if strings.TrimSpace(res.Output) != "" {
			rep.Line(res.Output)
		}
		return
	}
	rep.Line(fmt.Sprintf("✓ Ping bem-sucedido (%d pacotes)", count))
	if mn, avg, mx, ok := netx.ParsePingStats(res.Output); ok {
		rep.Line(fmt.Sprintf("Tempo mínimo: %.0fms", mn))
		rep.Line(fmt.Sprintf("Tempo médio: %.0fms", avg))
		rep.Line(fmt.Sprintf("Tempo máximo: %.0fms", mx))
	}
	if res.PacketLoss != "" {
		rep.Line("Perda de pacotes: " + res.PacketLoss)
	}
	rep.Line("")
	rep.Line("Saída completa do ping:")
	for _, line := range splitLines(res.Output) {
		rep.Line(line)
	}
}

// testTCPPort runs opt.TCPCount connects against host:port and, when the name
// resolved to several addresses, three more per individual IP.
func testTCPPort(ctx context.Context, host string, port int, resolved []string, opt Options, rep Reporter) {
	rep.Line(fmt.Sprintf("Executando TCP ping em %s:%d (%d tentativas)...", host, port, opt.TCPCount))
	var times []float64
	success := 0
	for i := 0; i < opt.TCPCount; i++ {
		if ctx.Err() != nil {
			return
		}
		a := netx.TCPPingOnce(ctx, host, port, opt.Timeout)
		if a.OK {
			success++
			times = append(times, a.RTTMs)
		}
		if (i+1)%5 == 0 {
			mark := "✓"
			if !a.OK {
				mark = "✗"
			}
			rep.Line(fmt.Sprintf("  Tentativa %d/%d: %s", i+1, opt.TCPCount, mark))
		}
	}
	rep.Line("")
	rep.Line(fmt.Sprintf("--- Estatísticas de TCP Ping para %s:%d ---", host, port))
	rep.Line(fmt.Sprintf("Tentativas: %d, Sucesso: %d, Falhas: %d", opt.TCPCount, success, opt.TCPCount-success))
	rep.Line(fmt.Sprintf("Taxa de sucesso: %.1f%%", 100*float64(success)/float64(opt.TCPCount)))
	if len(times) > 0 {
		mn, avg, mx := stats(times)
		rep.Line(fmt.Sprintf("Tempo mínimo: %.0fms", mn))
		rep.Line(fmt.Sprintf("Tempo médio: %.0fms", avg))
		rep.Line(fmt.Sprintf("Tempo máximo: %.0fms", mx))
	}
	if success > 0 {
		rep.Line(fmt.Sprintf("✓ Porta %d está ACESSÍVEL", port))
	} else {
		rep.Line(fmt.Sprintf("❌ Porta %d está INACESSÍVEL ou FILTRADA", port))
	}

	if len(resolved) > 1 {
		rep.Line("")
		rep.Line("Testando IPs resolvidos individualmente (3 tentativas cada):")
		for _, ip := range resolved {
			var ipTimes []float64
			okCount := 0
			for i := 0; i < 3; i++ {
				if ctx.Err() != nil {
					return
				}
				if a := netx.TCPPingOnce(ctx, ip, port, opt.Timeout); a.OK {
					okCount++
					ipTimes = append(ipTimes, a.RTTMs)
				}
			}
			if len(ipTimes) > 0 {
				_, avg, _ := stats(ipTimes)
				rep.Line(fmt.Sprintf("  ✓ %s:%d - %d/3 sucessos (média: %.0fms)", ip, port, okCount, avg))
			} else {
				rep.Line(fmt.Sprintf("  ✗ %s:%d - INACESSÍVEL", ip, port))
			}
		}
	}
}

// traceroute tries mtr, then tracepath, then traceroute (tracert on Windows).
func traceroute(ctx context.Context, host string, resolved []string, rep Reporter) {
	isIPv6 := strings.Contains(host, ":")
	for _, ip := range resolved {
		if strings.Contains(ip, ":") {
			isIPv6 = true
		}
	}

	if runtime.GOOS == "windows" {
		res := execx.Run(ctx, 40*time.Second, "tracert", "-d", "-h", "15", host)
		if strings.TrimSpace(res.Output()) != "" {
			rep.Line(strings.TrimSpace(res.Output()))
		} else if res.Err != nil {
			rep.Line("❌ Erro ao executar tracert: " + res.Err.Error())
		} else {
			rep.Line("Nenhuma saída do tracert")
		}
		return
	}

	type tool struct {
		name    string
		args    []string
		accepts int // which flag carries the IPv6 switch ("-6")
	}
	tools := []tool{
		{"mtr", []string{"-n", "-c", "1", "-r"}, -1},
		{"tracepath", []string{"-n"}, -1},
		{"traceroute", []string{"-n", "-m", "15"}, -1},
	}
	tried := false
	for _, t := range tools {
		if !execx.Available(t.name) {
			continue
		}
		tried = true
		args := append([]string{}, t.args...)
		if isIPv6 {
			args = append(args, "-6")
		}
		args = append(args, host)
		res := execx.Run(ctx, 40*time.Second, t.name, args...)
		out := strings.TrimSpace(res.Output())
		// A tool that could not even start (mtr needs privileges, for instance)
		// writes to stderr; try the next one instead of reporting garbage.
		if res.Code != 0 || out == "" || looksLikeFailure(out) {
			if t.name == tools[len(tools)-1].name {
				rep.Line(fmt.Sprintf("%s falhou ou não retornou saída.", t.name))
				if out != "" {
					rep.Line(out)
				}
			} else {
				rep.Line(fmt.Sprintf("%s não disponível/sucesso — tentando próximo método...", t.name))
			}
			continue
		}
		rep.Line(t.name + ":")
		rep.Line(out)
		return
	}
	if !tried {
		rep.Line("❌ Nenhuma ferramenta de traceroute encontrada (mtr/tracepath/traceroute).")
	}
}

// looksLikeFailure spots a tool that ran but could not do its job.
func looksLikeFailure(out string) bool {
	for _, marker := range []string{"Failure to", "Invalid argument", "command not found"} {
		if strings.Contains(out, marker) {
			return true
		}
	}
	return false
}

func testDefaultPorts(ctx context.Context, host string, opt Options, rep Reporter) {
	for _, p := range []struct {
		Port  int
		Proto string
	}{{80, "HTTP"}, {443, "HTTPS"}} {
		if ctx.Err() != nil {
			return
		}
		rep.Line("")
		rep.Line(fmt.Sprintf("Testando porta %d (%s) - %d tentativas:", p.Port, p.Proto, opt.PortChecks))
		success := 0
		var times []float64
		for i := 0; i < opt.PortChecks; i++ {
			if ctx.Err() != nil {
				return
			}
			if a := netx.TCPPingOnce(ctx, host, p.Port, opt.Timeout); a.OK {
				success++
				times = append(times, a.RTTMs)
			}
		}
		if success > 0 {
			mn, avg, mx := stats(times)
			rep.Line(fmt.Sprintf("✓ Porta %d (%s): ABERTA", p.Port, p.Proto))
			rep.Line(fmt.Sprintf("  Sucesso: %d/%d (%.0f%%)", success, opt.PortChecks, 100*float64(success)/float64(opt.PortChecks)))
			rep.Line(fmt.Sprintf("  Tempo: mín=%.0fms, méd=%.0fms, máx=%.0fms", mn, avg, mx))
		} else {
			rep.Line(fmt.Sprintf("❌ Porta %d (%s): FECHADA ou FILTRADA (0/%d sucessos)", p.Port, p.Proto, opt.PortChecks))
		}
	}
}

func stats(v []float64) (min, avg, max float64) {
	if len(v) == 0 {
		return 0, 0, 0
	}
	min, max = v[0], v[0]
	total := 0.0
	for _, x := range v {
		if x < min {
			min = x
		}
		if x > max {
			max = x
		}
		total += x
	}
	return min, total / float64(len(v)), max
}

func unique(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(strings.TrimSuffix(s, "."))
		if s == "" || s == "::" || s == "0.0.0.0" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
