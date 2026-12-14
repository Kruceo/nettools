// Package mtr probes the path to a host hop by hop.
package mtr

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"nettools/internal/execx"
)

// Defaults for a run.
const (
	DefaultCycles = 10
	DefaultMaxHop = 30
	// DefaultTimeout bounds a single probe. tracert sends three probes per hop
	// and has no way to ask for fewer, so this stays short: a mute hop then
	// costs ~3x this instead of minutes.
	DefaultTimeout = 1 * time.Second
	DefaultRounds  = 20
)

// errNoTarget is returned when the target is blank.
var errNoTarget = fmt.Errorf("informe o host")

// errNoTool is returned when no trace tool is installed.
var errNoTool = fmt.Errorf("nenhuma ferramenta de MTR/traceroute disponível (mtr, traceroute, tracepath, pathping)")

// Hop is one entry in the path.
type Hop struct {
	Index int     `json:"index"`
	Host  string  `json:"host"`  // address, or "*" when every probe timed out
	Loss  float64 `json:"loss"`  // percentage
	Sent  int     `json:"sent"`  // probes sent to this hop; 0 when unknown
	Recv  int     `json:"recv"`  // probes answered by this hop; 0 when unknown
	Last  float64 `json:"last"`  // ms
	Avg   float64 `json:"avg"`   // ms
	Best  float64 `json:"best"`  // ms
	Worst float64 `json:"worst"` // ms
	StDev float64 `json:"stdev"` // ms
}

// Options configures a trace.
type Options struct {
	Target   string
	Cycles   int
	MaxHop   int
	IPv6     bool
	Timeout  time.Duration
	Interval time.Duration
}

// toolDef is one external traceroute-family tool.
type toolDef struct {
	name  string
	args  func(Options) []string
	parse func(string) []Hop
}

// allTools lists the tools by preference for the current OS.
func allTools() []toolDef {
	if runtime.GOOS == "windows" {
		return windowsTools()
	}
	return []toolDef{
		{"mtr", mtrArgs, parseMtrReport},
		{"traceroute", tracerouteArgs, parseTraceroute},
		{"tracepath", func(o Options) []string { return []string{o.Target} }, parseTracepath},
	}
}

// windowsTools is the Windows preference order. tracert is the built-in: it is
// fast (one probe per hop) and always present, so pathping — which waits
// seconds per hop — stays as a last resort.
func windowsTools() []toolDef {
	return []toolDef{
		{"mtr", mtrArgs, parseMtrReport},
		{"tracert", tracertArgs, parseTracert},
		{"pathping", func(o Options) []string {
			return []string{"-h", strconv.Itoa(o.MaxHop), "-q", "5", o.Target}
		}, parsePathping},
	}
}

// tracertArgs: -d skips reverse DNS, -h sets the hop limit, -w the per-probe
// timeout in milliseconds. tracert always sends three probes per hop, so a
// short -w matters: it is the only lever for keeping a round fast.
func tracertArgs(o Options) []string {
	ms := "1000"
	if o.Timeout > 0 {
		ms = strconv.Itoa(int(o.Timeout / time.Millisecond))
	}
	args := []string{"-d", "-h", strconv.Itoa(o.MaxHop), "-w", ms}
	if o.IPv6 {
		args = append(args, "-6")
	}
	return append(args, o.Target)
}

// tracertRoundArgs is the live-session variant: tracert already sends one probe
// per hop by default, so the arguments are the same.
func tracertRoundArgs(o Options) []string { return tracertArgs(o) }

// Trace streams raw output through onLine (may be nil) and resolves the hops
// visible in it. It tries mtr first, then traceroute, then pathping on Windows.
func Trace(ctx context.Context, opt Options, onLine func(string)) ([]Hop, string, error) {
	if err := opt.normalize(); err != nil {
		return nil, "", err
	}
	if opt.Cycles < 1 {
		opt.Cycles = DefaultCycles
	}

	for _, at := range allTools() {
		if !execx.Available(at.name) {
			continue
		}
		res := execx.Stream(ctx, 0, onLine, at.name, at.args(opt)...)
		if ctx.Err() != nil {
			return nil, at.name, ctx.Err()
		}
		hops := at.parse(res.Output())
		if len(hops) > 0 {
			return hops, at.name, nil
		}
		if res.Err != nil && onLine != nil {
			onLine(fmt.Sprintf("%s: %v", at.name, res.Err))
		}
	}
	return nil, "", fmt.Errorf("nenhuma ferramenta de MTR/traceroute disponível (mtr, traceroute, tracepath, pathping)")
}

type attempt struct {
	name  string
	args  []string
	parse func(string) []Hop
}

func mtrArgs(opt Options) []string {
	// -r report, -w wide, -n no DNS, -c cycles per hop, -m max hops.
	args := []string{"-r", "-w", "-n", "-c", strconv.Itoa(opt.Cycles), "-m", strconv.Itoa(opt.MaxHop)}
	if opt.IPv6 {
		args = append(args, "-6")
	}
	return append(args, opt.Target)
}

func tracerouteArgs(opt Options) []string {
	args := []string{"-n", "-q", "3", "-m", strconv.Itoa(opt.MaxHop)}
	if opt.IPv6 {
		args = append(args, "-6")
	}
	return append(args, opt.Target)
}

// traceRoundArgs asks traceroute for a single probe per hop, so a round is
// quick enough to repeat every second like WinMTR does.
func traceRoundArgs(o Options) []string {
	args := []string{"-n", "-q", "1", "-m", strconv.Itoa(o.MaxHop), "-w", "2"}
	if o.IPv6 {
		args = append(args, "-6")
	}
	return append(args, o.Target)
}

var (
	mtrHopRE   = regexp.MustCompile(`^\s*(\d+)\.\|--\s+(\S+)\s+([\d.]+%)\s+(\d+)\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)`)
	traceHopRE = regexp.MustCompile(`^\s*(\d+)\s+(\S+)(?:\s+(.*))?$`)
	traceMsRE  = regexp.MustCompile(`([\d.]+)\s*ms`)
)

// parseMtrReport reads mtr's report mode (`mtr -r`), including hops that
// timed out ("*" rows, which carry no statistics).
func parseMtrReport(out string) []Hop {
	var hops []Hop
	for _, line := range strings.Split(out, "\n") {
		m := mtrHopRE.FindStringSubmatch(line)
		if m == nil {
			// Timed-out hop: "  3.|-- ???".
			if i := strings.Index(line, "|--"); i >= 0 {
				left := strings.TrimSpace(line[:i])
				right := strings.TrimSpace(line[i+3:])
				if idx, err := strconv.Atoi(strings.TrimSuffix(left, ".")); err == nil &&
					(strings.HasPrefix(right, "???") || strings.HasPrefix(right, "*")) {
					hops = append(hops, Hop{Index: idx, Host: "*"})
				}
			}
			continue
		}
		idx, _ := strconv.Atoi(m[1])
		pct, _ := strconv.ParseFloat(strings.TrimSuffix(m[3], "%"), 64)
		sent, _ := strconv.Atoi(m[4])
		last, _ := strconv.ParseFloat(m[5], 64)
		avg, _ := strconv.ParseFloat(m[6], 64)
		best, _ := strconv.ParseFloat(m[7], 64)
		worst, _ := strconv.ParseFloat(m[8], 64)
		hops = append(hops, Hop{
			Index: idx, Host: m[2], Loss: pct, Sent: sent,
			Last: last, Avg: avg, Best: best, Worst: worst,
		})
	}
	return hops
}

// parseTraceroute reads classic traceroute/tracert output (-n). A hop that
// answers with nothing but timeouts is kept as "*".
func parseTraceroute(out string) []Hop {
	var hops []Hop
	for _, line := range splitLines(out) {
		m := traceHopRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		idx, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		hop := Hop{Index: idx, Host: m[2]}
		var times []float64
		for _, t := range traceMsRE.FindAllStringSubmatch(m[3], -1) {
			if v, err := strconv.ParseFloat(t[1], 64); err == nil {
				times = append(times, v)
			}
		}
		if len(times) > 0 {
			min, max, sum := times[0], times[0], 0.0
			for _, v := range times {
				if v < min {
					min = v
				}
				if v > max {
					max = v
				}
				sum += v
			}
			hop.Sent = len(times)
			hop.Best, hop.Worst = min, max
			hop.Avg = sum / float64(len(times))
			hop.Last = times[len(times)-1]
		}
		hops = append(hops, hop)
	}
	return hops
}

var tracepathRE = regexp.MustCompile(`^\s*(\d+):\s+(\S+)`)

// parseTracepath reads tracepath output, which has no per-hop statistics.
func parseTracepath(out string) []Hop {
	var hops []Hop
	for _, line := range splitLines(out) {
		if m := tracepathRE.FindStringSubmatch(line); m != nil {
			idx, _ := strconv.Atoi(m[1])
			host := m[2]
			if i := strings.Index(host, "?"); i > 0 {
				host = host[:i]
			}
			hops = append(hops, Hop{Index: idx, Host: host})
		}
	}
	return hops
}

var (
	// One tracert hop line: index, up to three probes, then the host.
	tracertHopRE = regexp.MustCompile(`^\s*(\d+)\.?\s+(.*)$`)
	// A probe: "<1 ms", "12 ms" or "*".
	tracertProbeRE = regexp.MustCompile(`<\s*1\s*ms|(\d+)\s*ms|\*`)
	tracertAddrRE  = regexp.MustCompile(`\[([^\]]+)\]`)
)

// parseTracert reads Windows tracert output. A hop is "index, probes, host";
// probes are "12 ms", "<1 ms" or "*", and a hop that never answered carries no
// times at all. Parsing stops at "Trace complete." (any language) once hops have
// been read.
func parseTracert(out string) []Hop {
	var hops []Hop
	for _, line := range splitLines(out) {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		m := tracertHopRE.FindStringSubmatch(trimmed)
		if m == nil {
			if len(hops) > 0 {
				break // "Trace complete." and friends
			}
			continue
		}
		idx, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		body := m[2]

		// Consume the leading probes; the first non-probe token starts the host.
		var times []float64
		rest := strings.TrimSpace(body)
		for {
			if rest == "" {
				break
			}
			loc := tracertProbeRE.FindStringIndex(rest)
			if loc == nil || loc[0] != 0 {
				break // host (or "Request timed out.") begins here
			}
			probe := rest[:loc[1]]
			rest = strings.TrimSpace(rest[loc[1]:])
			if probe == "*" {
				continue
			}
			// "<1 ms" means under a millisecond: report it as 0.
			lessThan := strings.HasPrefix(strings.ReplaceAll(probe, " ", ""), "<")
			num := strings.TrimSuffix(strings.TrimPrefix(strings.ReplaceAll(probe, " ", ""), "<"), "ms")
			v, err := strconv.ParseFloat(num, 64)
			if err != nil {
				continue
			}
			if lessThan {
				v = 0
			}
			times = append(times, v)
		}

		hop := Hop{Index: idx, Host: "*"}
		if rest != "" && !strings.HasPrefix(rest, "*") {
			if am := tracertAddrRE.FindStringSubmatch(rest); am != nil {
				hop.Host = am[1]
			} else if ip := net.ParseIP(strings.Fields(rest)[0]); ip != nil {
				hop.Host = ip.String()
			} else if len(times) > 0 {
				hop.Host = strings.Fields(rest)[0]
			}
			// Otherwise it is a localized timeout text: keep the "*".
		}

		if len(times) > 0 {
			min, max, sum := times[0], times[0], 0.0
			for _, v := range times {
				if v < min {
					min = v
				}
				if v > max {
					max = v
				}
				sum += v
			}
			hop.Sent, hop.Recv = len(times), len(times)
			hop.Best, hop.Worst = min, max
			hop.Avg = sum / float64(len(times))
			hop.Last = times[len(times)-1]
		}
		hops = append(hops, hop)
	}
	return hops
}

// tracertMs reads a "12 ms", "12ms" or "<1 ms" field.
func tracertMs(field string) (float64, bool) {
	f := strings.TrimPrefix(strings.ToLower(field), "<")
	f = strings.TrimSuffix(f, "ms")
	f = strings.TrimSpace(f)
	if f == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(f, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func startsWithDigit(s string) bool {
	return s != "" && s[0] >= '0' && s[0] <= '9'
}

// atoiOrdinal parses "3" or a leading "3" from a dotted ordinal ("3.").
func atoiOrdinal(s string) (int, error) {
	return strconv.Atoi(strings.TrimSuffix(s, "."))
}

// parsePathping reads the hop list pathping prints before its loss table. The
// table below repeats "index address percentage..." rows, so parsing stops at
// the first blank line after the route, or when the statistics header shows up.
// Neither the header nor the language is relied on: Windows ships pathping in
// pt-BR, de-DE, ...
func parsePathping(out string) []Hop {
	var hops []Hop
	started := false
	for _, line := range splitLines(out) {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if started {
				return hops
			}
			continue
		}
		if !startsWithDigit(trimmed) {
			continue // banner ("Tracing route..."), or the statistics header
		}

		fields := strings.Fields(trimmed)
		idx, err := atoiOrdinal(fields[0])
		if err != nil {
			continue
		}
		started = true

		hop := Hop{Index: idx, Host: "*"}
		for _, f := range fields[1:] {
			if f == "*" {
				continue
			}
			if ip := net.ParseIP(strings.Trim(f, "[]")); ip != nil {
				hop.Host = ip.String()
				break
			}
			if m := pathpingIPRE.FindStringSubmatch(trimmed); m != nil {
				hop.Host = m[1]
				break
			}
		}
		hops = append(hops, hop)
	}
	return hops
}

var pathpingIPRE = regexp.MustCompile(`\[([^\]]+)\]`)

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(s, "\n")
}

// Resolve returns the addresses the target resolves to.
func Resolve(ctx context.Context, host string) []string {
	ips, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil {
		return nil
	}
	return ips
}
