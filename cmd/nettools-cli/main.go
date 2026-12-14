// Command nettools-cli is the terminal counterpart of the GUI: the full
// diagnostic plus the discovery and TCP ping scans, no windowing required.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"nettools/internal/diag"
	"nettools/internal/netx"
)

// version is overridden at build time (-ldflags "-X main.version=...").
var version = "dev"

const usageText = `nettools — diagnóstico e ferramentas de rede

USO
  nettools-cli diag <alvo> [flags]     Relatório completo (DNS, ping, traceroute, portas)
  nettools-cli tcp <hosts> <portas>    TCP ping em hosts x portas
  nettools-cli discovery <cidr>        Varre /24 e acha o 1º IP que responde ICMP

EXEMPLOS
  nettools-cli diag exemplo.com:443
  nettools-cli diag 8.8.8.8 --save relatorio.txt
  nettools-cli tcp 8.8.8.8,1.1.1.1 443,80 --count 5
  nettools-cli discovery 192.168.0.0/22 --workers 50

Execute "nettools-cli <comando> -h" para as flags de cada comando.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usageText)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch os.Args[1] {
	case "diag":
		err = runDiag(ctx, os.Args[2:])
	case "tcp":
		err = runTCP(ctx, os.Args[2:])
	case "discovery":
		err = runDiscovery(ctx, os.Args[2:])
	case "version", "-v", "--version":
		fmt.Println("nettools", version)
	case "help", "-h", "--help":
		fmt.Print(usageText)
	default:
		fmt.Fprintf(os.Stderr, "comando desconhecido: %s\n\n%s", os.Args[1], usageText)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

// ---------- diag ----------

// teeReporter prints to stdout and optionally accumulates a report to save.
type teeReporter struct {
	mu     sync.Mutex
	saveTo string
	lines  []string
}

func (r *teeReporter) Section(title string) {
	r.Line(strings.Repeat("=", 70))
	r.Line(title)
	r.Line(strings.Repeat("=", 70))
}

func (r *teeReporter) Line(text string) {
	fmt.Println(text)
	if r.saveTo != "" {
		r.mu.Lock()
		r.lines = append(r.lines, text)
		r.mu.Unlock()
	}
}

func (r *teeReporter) flush() error {
	if r.saveTo == "" {
		return nil
	}
	content := strings.Join(r.lines, "\n") + "\n"
	return os.WriteFile(r.saveTo, []byte(content), 0o644)
}

func runDiag(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("diag", flag.ExitOnError)
	ping := fs.Int("ping", diag.PingCount, "pacotes ICMP")
	tcpCount := fs.Int("tcp", 20, "tentativas TCP na porta customizada")
	portChecks := fs.Int("ports", 10, "tentativas por porta padrão (80/443)")
	timeout := fs.Duration("timeout", 5*time.Second, "timeout de cada conexão TCP")
	save := fs.String("save", "", "salva o relatório no arquivo indicado")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "uso: nettools-cli diag <alvo> [flags]")
		fs.PrintDefaults()
	}
	rest := reorderFlags(args)
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		fs.Usage()
		return fmt.Errorf("informe o alvo (domínio, IP ou host:porta)")
	}
	target := diag.ParseTarget(fs.Arg(0))
	if target.Host == "" {
		return fmt.Errorf("alvo inválido: %q", fs.Arg(0))
	}

	opt := diag.DefaultOptions()
	opt.PingCount, opt.TCPCount, opt.PortChecks, opt.Timeout = *ping, *tcpCount, *portChecks, *timeout

	rep := &teeReporter{saveTo: *save}
	diag.Run(ctx, rep, target, opt)
	if err := rep.flush(); err != nil {
		return fmt.Errorf("salvar relatório: %w", err)
	}
	if *save != "" {
		fmt.Printf("\n✓ Relatório salvo em %s\n", *save)
	}
	return nil
}

// reorderFlags lets flags come after positional arguments (Go's flag package
// stops at the first non-flag). Only flags that take no separate value are
// kept simple; "-flag=value" always works.
func reorderFlags(args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			positional = append(positional, a)
			continue
		}
		name := strings.TrimLeft(a, "-")
		if strings.Contains(name, "=") {
			flags = append(flags, a)
			continue
		}
		// Known value-taking flags: keep the next argument attached.
		if takesValue(name) && i+1 < len(args) {
			flags = append(flags, a, args[i+1])
			i++
			continue
		}
		flags = append(flags, a)
	}
	return append(flags, positional...)
}

func takesValue(name string) bool {
	switch name {
	case "ping", "tcp", "ports", "timeout", "save", "count", "interval", "workers",
		"attempts", "timeout-ms":
		return true
	}
	return false
}

// ---------- tcp ----------

func runTCP(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("tcp", flag.ExitOnError)
	count := fs.Int("count", netx.DefaultTCPCount, "tentativas por host:porta")
	interval := fs.Duration("interval", netx.DefaultTCPInterval, "intervalo entre tentativas")
	timeout := fs.Duration("timeout", netx.DefaultTCPTimeout, "timeout de cada conexão")
	workers := fs.Int("workers", netx.DefaultWorkersTCP, "concorrência")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "uso: nettools-cli tcp <hosts> <portas> [flags]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return err
	}
	if fs.NArg() < 2 {
		fs.Usage()
		return fmt.Errorf("informe hosts e portas")
	}

	cfg := netx.TCPConfig{
		Hosts:    netx.ParseHosts(fs.Arg(0)),
		Ports:    netx.ParsePorts(fs.Arg(1)),
		Count:    *count,
		Interval: int(interval.Milliseconds()),
		Timeout:  int(timeout.Milliseconds()),
		Workers:  *workers,
	}

	var mu sync.Mutex
	var summaries []netx.Summary
	err := netx.TCPPing(ctx, cfg,
		func(a netx.Attempt) {
			if a.OK {
				fmt.Printf("%s:%d  OK    %.2f ms\n", a.Host, a.Port, a.RTTMs)
			} else {
				fmt.Printf("%s:%d  FAIL  %s\n", a.Host, a.Port, a.Error)
			}
		},
		func(s netx.Summary) {
			mu.Lock()
			summaries = append(summaries, s)
			mu.Unlock()
			fmt.Printf("SUM %s:%d  env:%d recv:%d perda:%.1f%%  rtt(min/med/max): %.2f / %.2f / %.2f\n",
				s.Host, s.Port, s.Sent, s.Recv, s.LossPct, s.MinMs, s.AvgMs, s.MaxMs)
		},
		func(done int) {},
	)
	if err != nil {
		return err
	}
	return nil
}

// ---------- discovery ----------

func runDiscovery(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("discovery", flag.ExitOnError)
	workers := fs.Int("workers", netx.DefaultWorkersICMP, "quantos /24 em paralelo")
	pingCount := fs.Int("count", netx.DefaultPingCount, "pacotes ICMP por IP")
	timeoutMs := fs.Int("timeout-ms", int(netx.DefaultPingTimeout/time.Millisecond), "timeout por pacote (ms)")
	csvPath := fs.String("csv", "", "salva os resultados em CSV")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "uso: nettools-cli discovery <cidr> [flags]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		fs.Usage()
		return fmt.Errorf("informe a rede em CIDR")
	}

	subnets, err := netx.Split24(fs.Arg(0))
	if err != nil {
		return err
	}
	fmt.Printf("Varrendo %d sub-rede(s) /24 de %s\n\n", len(subnets), fs.Arg(0))

	var (
		mu      sync.Mutex
		results []netx.DiscoveryResult
	)
	err = netx.Discover(ctx, netx.DiscoveryConfig{
		Network:   fs.Arg(0),
		Workers:   *workers,
		PingCount: *pingCount,
		TimeoutMs: *timeoutMs,
	}, func(r netx.DiscoveryResult) {
		mu.Lock()
		results = append(results, r)
		mu.Unlock()

		status := "NONE"
		switch {
		case r.Cancelled:
			status = "CANCELADO"
		case r.Found:
			status = "FOUND"
		}
		fmt.Printf("%-16s %-9s %-15s tries:%d\n", r.Subnet, status, r.FoundIP, r.Attempts)
	})
	if err != nil && ctx.Err() == nil {
		return err
	}

	if *csvPath != "" {
		var b strings.Builder
		b.WriteString("subnet,found,found_ip,attempts,packet_loss\n")
		for _, r := range results {
			fmt.Fprintf(&b, "%s,%t,%s,%d,%s\n", r.Subnet, r.Found, r.FoundIP, r.Attempts,
				csvSafe(r.PacketLoss))
		}
		if err := os.MkdirAll(filepath.Dir(absOrDot(*csvPath)), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*csvPath, []byte(b.String()), 0o644); err != nil {
			return err
		}
		fmt.Printf("\n✓ CSV salvo em %s\n", *csvPath)
	}
	return nil
}

func csvSafe(s string) string {
	if strings.ContainsAny(s, ",\"\n") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func absOrDot(p string) string {
	if d := filepath.Dir(p); d != "" {
		return d
	}
	return "."
}
