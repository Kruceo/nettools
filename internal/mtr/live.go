package mtr

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"nettools/internal/execx"
)

// Defaults for a live session.
const (
	DefaultInterval = time.Second
	// maxSamples bounds the per-hop RTT history kept for the deviation.
	maxSamples = 2000
)

// Session accumulates per-hop statistics across trace rounds, the way WinMTR
// does: each round contributes one probe per hop to its sent/received counters.
type Session struct {
	mu    sync.Mutex
	stats map[int]*hopStat
}

type hopStat struct {
	host    string
	sent    int
	recv    int
	last    float64
	sum     float64
	best    float64
	worst   float64
	samples []float64
}

// NewSession returns an empty session.
func NewSession() *Session {
	return &Session{stats: map[int]*hopStat{}}
}

// Observe folds one round of parsed hops into the session.
func (s *Session) Observe(round []Hop) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, h := range round {
		st, ok := s.stats[h.Index]
		if !ok {
			st = &hopStat{host: h.Host, best: math.MaxFloat64}
			s.stats[h.Index] = st
		}
		// Keep the last address actually seen; "*" never overwrites a name.
		if h.Host != "" && h.Host != "*" {
			st.host = h.Host
		}
		st.sent++
		rtt := h.Last
		if rtt <= 0 {
			rtt = h.Avg
		}
		if rtt > 0 {
			st.recv++
			st.last = rtt
			st.sum += rtt
			if rtt < st.best {
				st.best = rtt
			}
			if rtt > st.worst {
				st.worst = rtt
			}
			if len(st.samples) < maxSamples {
				st.samples = append(st.samples, rtt)
			}
		}
	}
}

// Snapshot renders the current statistics as an ordered hop list.
func (s *Session) Snapshot() []Hop {
	s.mu.Lock()
	defer s.mu.Unlock()

	indexes := make([]int, 0, len(s.stats))
	for i := range s.stats {
		indexes = append(indexes, i)
	}
	sort.Ints(indexes)

	hops := make([]Hop, 0, len(indexes))
	for _, i := range indexes {
		st := s.stats[i]
		hop := Hop{Index: i, Host: st.host, Sent: st.sent, Recv: st.recv, Last: st.last}
		if st.recv > 0 {
			hop.Avg = st.sum / float64(st.recv)
			hop.Best = st.best
			hop.Worst = st.worst
			hop.StDev = stdev(st.samples, hop.Avg)
		} else {
			hop.Host = "*"
		}
		if st.sent > 0 {
			hop.Loss = 100 * float64(st.sent-st.recv) / float64(st.sent)
		}
		hops = append(hops, hop)
	}
	return hops
}

func stdev(samples []float64, avg float64) float64 {
	if len(samples) < 2 {
		return 0
	}
	var sum float64
	for _, v := range samples {
		d := v - avg
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(samples)-1))
}

// LiveStats is what TraceLive reports after every round.
type LiveStats struct {
	Hops   []Hop
	Rounds int
	Tool   string
}

// TraceLive traces the path repeatedly, folding each round into a Session and
// reporting the accumulated statistics, so the UI can behave like WinMTR.
// opt.Cycles is the number of rounds (0 keeps going until ctx is cancelled).
func TraceLive(ctx context.Context, opt Options, onStats func(LiveStats), onLine func(string)) error {
	if err := opt.normalize(); err != nil {
		return err
	}
	interval := opt.Interval
	if interval <= 0 {
		interval = DefaultInterval
	}

	// Fall through the tool list: mtr may be installed yet unusable (it needs
	// raw-socket privileges), in which case it yields no hops at all.
	tools := availableTools()
	if len(tools) == 0 {
		return errNoTool
	}

	session := NewSession()
	rounds := 0
	idx := 0
	var lastErr error
	for opt.Cycles == 0 || rounds < opt.Cycles {
		if ctx.Err() != nil {
			return nil
		}
		tool := tools[idx]
		roundStart := time.Now()
		hops, err := traceRound(ctx, opt, tool, onLine)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil || len(hops) == 0 {
			if err != nil {
				lastErr = err
			} else {
				lastErr = fmt.Errorf("%s produced no hops", tool.name)
			}
			if onLine != nil {
				onLine(fmt.Sprintf("%s: %v", tool.name, lastErr))
			}
			if idx+1 < len(tools) {
				idx++
				continue // try the next tool without burning a round
			}
			return lastErr
		}

		rounds++
		session.Observe(hops)
		if onStats != nil {
			onStats(LiveStats{Hops: session.Snapshot(), Rounds: rounds, Tool: tool.name})
		}

		// Wait only for the remainder of the interval: the round itself already
		// took time, and adding both would make the refresh rate drift.
		wait := interval - time.Since(roundStart)
		if wait < 0 {
			wait = 0
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
	return nil
}

// availableTools lists the trace tools present on this machine, in order.
func availableTools() []toolDef {
	var out []toolDef
	for _, t := range allTools() {
		if execx.Available(t.name) {
			out = append(out, t)
		}
	}
	return out
}

// traceRound runs one trace, asking for a single probe per hop so a round is
// quick enough to repeat every second. Tools that cannot be tuned that way
// still work; their extra probes are folded in one at a time.
func traceRound(ctx context.Context, opt Options, tool toolDef, onLine func(string)) ([]Hop, error) {
	res := execx.Stream(ctx, 0, onLine, tool.name, tool.roundArgs(opt)...)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if res.Err != nil {
		return nil, res.Err
	}
	return tool.parse(res.Output()), nil
}

// roundArgs is the per-round variant of a tool's arguments.
func (t toolDef) roundArgs(o Options) []string {
	switch t.name {
	case "traceroute":
		return traceRoundArgs(o)
	case "tracert":
		return tracertRoundArgs(o)
	}
	return t.args(o)
}

func (o *Options) normalize() error {
	if strings.TrimSpace(o.Target) == "" {
		return errNoTarget
	}
	if o.MaxHop < 1 {
		o.MaxHop = DefaultMaxHop
	}
	if o.Cycles < 0 {
		o.Cycles = 0
	}
	if o.Timeout <= 0 {
		o.Timeout = DefaultTimeout
	}
	return nil
}
