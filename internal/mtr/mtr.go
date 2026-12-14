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
	DefaultCycles  = 10
	DefaultMaxHop  = 30
	DefaultTimeout = 5 * time.Second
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
		return []toolDef{
			{"mtr", mtrArgs, parseMtrReport},
			{"pathping", func(o Options) []string {
				return []string{"-h", strconv.Itoa(o.MaxHop), "-q", "5", o.Target}
			}, parsePathping},
		}
	}
	return []toolDef{
		{"mtr", mtrArgs, parseMtrReport},
		{"traceroute", tracerouteArgs, parseTraceroute},
		{"tracepath", func(o Options) []string { return []string{o.Target} }, parseTracepath},
	}
}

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
	pathpingIPRE = regexp.MustCompile(`\[([^\]]+)\]`)
)

// parsePathping reads the hop list pathping prints before its loss table. The
// table itself repeats "index address percentage..." lines, so only the block
// between "Tracing route" and "Computing statistics" is considered.
func parsePathping(out string) []Hop {
	var hops []Hop
	inBlock := false
	for _, line := range splitLines(out) {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "Tracing route"):
			inBlock = true
			continue
		case strings.HasPrefix(trimmed, "Computing statistics"):
			return hops
		}
		if !inBlock || trimmed == "" {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 2 {
			continue
		}
		idx, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		host := "*"
		if m := pathpingIPRE.FindStringSubmatch(trimmed); m != nil {
			host = m[1]
		} else if ip := net.ParseIP(fields[1]); ip != nil {
			host = fields[1]
		}
		hops = append(hops, Hop{Index: idx, Host: host})
	}
	return hops
}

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
