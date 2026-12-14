package netx

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Attempt is a single TCP connect attempt.
type Attempt struct {
	Host      string  `json:"host"`
	Port      int     `json:"port"`
	OK        bool    `json:"ok"`
	RTTMs     float64 `json:"rtt_ms"`
	ElapsedMs float64 `json:"elapsed_ms"`
	Error     string  `json:"error"`
}

// Summary aggregates the attempts for one host:port pair.
type Summary struct {
	Host      string  `json:"host"`
	Port      int     `json:"port"`
	Sent      int     `json:"sent"`
	Recv      int     `json:"recv"`
	LossPct   float64 `json:"loss_pct"`
	MinMs     float64 `json:"min_ms"`
	AvgMs     float64 `json:"avg_ms"`
	MaxMs     float64 `json:"max_ms"`
	LastError string  `json:"last_error"`
	hasRTT    bool
}

// TCPConfig configures a TCP ping run.
type TCPConfig struct {
	Hosts    []string `json:"hosts"`
	Ports    []int    `json:"ports"`
	Count    int      `json:"count"`
	Interval int      `json:"intervalMs"`
	Timeout  int      `json:"timeoutMs"`
	Workers  int      `json:"workers"`
}

// TCPPing runs count connect attempts against every host:port pair
// concurrently. Each attempt and the final per-pair summary stream out through
// the callbacks; progress reports completed pairs.
func TCPPing(ctx context.Context, cfg TCPConfig, onAttempt func(Attempt), onSummary func(Summary), onProgress func(done int)) error {
	hosts := dedup(cfg.Hosts)
	ports := cfg.Ports
	if len(hosts) == 0 {
		return fmt.Errorf("informe ao menos um host")
	}
	if len(ports) == 0 {
		return fmt.Errorf("informe ao menos uma porta")
	}

	count := cfg.Count
	if count < 1 {
		count = DefaultTCPCount
	}
	timeout := time.Duration(cfg.Timeout) * time.Millisecond
	if timeout <= 0 {
		timeout = DefaultTCPTimeout
	}
	interval := time.Duration(cfg.Interval) * time.Millisecond
	workers := cfg.Workers
	if workers < 1 {
		workers = DefaultWorkersTCP
	}

	type pair struct {
		host string
		port int
	}
	pairs := make([]pair, 0, len(hosts)*len(ports))
	for _, h := range hosts {
		for _, p := range ports {
			pairs = append(pairs, pair{h, p})
		}
	}

	var (
		wg   sync.WaitGroup
		done int
		mu   sync.Mutex
	)
	sem := make(chan struct{}, workers)
	for _, pr := range pairs {
		if ctx.Err() != nil {
			break
		}
		pr := pr
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			sum := pingPair(ctx, pr.host, pr.port, count, interval, timeout, onAttempt)
			onSummary(sum)
			mu.Lock()
			done++
			d := done
			mu.Unlock()
			onProgress(d)
		}()
	}
	wg.Wait()
	return ctx.Err()
}

func pingPair(ctx context.Context, host string, port, count int, interval, timeout time.Duration, onAttempt func(Attempt)) Summary {
	sum := Summary{Host: host, Port: port}
	var rtts []float64
	for i := 0; i < count; i++ {
		if ctx.Err() != nil {
			break
		}
		a := TCPPingOnce(ctx, host, port, timeout)
		sum.Sent++
		if a.OK {
			sum.Recv++
			rtts = append(rtts, a.RTTMs)
		} else {
			sum.LastError = a.Error
		}
		onAttempt(a)
		if i < count-1 && interval > 0 {
			select {
			case <-ctx.Done():
				return finalize(sum, rtts)
			case <-time.After(interval):
			}
		}
	}
	return finalize(sum, rtts)
}

func finalize(sum Summary, rtts []float64) Summary {
	if sum.Sent > 0 {
		sum.LossPct = round1(100 * (1 - float64(sum.Recv)/float64(sum.Sent)))
	}
	if len(rtts) > 0 {
		mn, mx, total := rtts[0], rtts[0], 0.0
		for _, v := range rtts {
			if v < mn {
				mn = v
			}
			if v > mx {
				mx = v
			}
			total += v
		}
		sum.MinMs, sum.MaxMs = round2(mn), round2(mx)
		sum.AvgMs = round2(total / float64(len(rtts)))
		sum.hasRTT = true
	}
	return sum
}

// TCPPingOnce dials host:port and measures the connect latency.
func TCPPingOnce(ctx context.Context, host string, port int, timeout time.Duration) Attempt {
	addr := fmt.Sprintf("%s:%d", host, port)
	start := time.Now()
	d := netDialer(timeout)
	conn, err := d.DialContext(ctx, "tcp", addr)
	elapsed := time.Since(start)
	a := Attempt{Host: host, Port: port}
	if err != nil {
		a.ElapsedMs = round2(float64(elapsed.Microseconds()) / 1000)
		a.Error = err.Error()
		return a
	}
	conn.Close()
	a.OK = true
	a.RTTMs = round2(float64(elapsed.Microseconds()) / 1000)
	a.ElapsedMs = a.RTTMs
	return a
}

// ParsePorts parses "80,443;8080|22" into sorted unique ports.
func ParsePorts(txt string) []int {
	seen := map[int]bool{}
	for _, part := range strings.FieldsFunc(txt, func(r rune) bool {
		return r == ',' || r == ';' || r == '|' || r == ' '
	}) {
		p, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || p < 1 || p > 65535 {
			continue
		}
		seen[p] = true
	}
	out := make([]int, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}

// ParseHosts parses a comma/space separated host list, removing duplicates.
func ParseHosts(txt string) []string {
	return dedup(strings.FieldsFunc(txt, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
	}))
}

func dedup(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func round1(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }
func round2(v float64) float64 { return float64(int64(v*100+0.5)) / 100 }
