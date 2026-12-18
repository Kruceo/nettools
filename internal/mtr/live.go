package mtr

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"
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
	stats map[int]*hopStat2
}

type hopStat2 struct {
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
	return &Session{stats: map[int]*hopStat2{}}
}

// Observe folds one round of parsed hops into the session.
func (s *Session) Observe(round []Hop) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, h := range round {
		st, ok := s.stats[h.Index]
		if !ok {
			st = &hopStat2{host: h.Host, best: math.MaxFloat64}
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
		if h.Recv > 0 || rtt > 0 { // Windows reports sub-millisecond replies as 0 ms.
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

// TraceLive traces the path repeatedly with the builtin engine, folding each
// round into a Session and reporting the accumulated statistics, so the UI can
// behave like WinMTR. opt.Cycles is the number of rounds (0 keeps going until
// ctx is cancelled).
func TraceLive(ctx context.Context, opt Options, onStats func(LiveStats), onLine func(string)) error {
	if err := opt.normalize(); err != nil {
		return err
	}
	interval := opt.Interval
	if interval <= 0 {
		interval = DefaultInterval
	}

	session := NewSession()
	rounds := 0
	for opt.Cycles == 0 || rounds < opt.Cycles {
		if ctx.Err() != nil {
			return nil
		}
		roundStart := time.Now()
		hops, err := traceRound(ctx, opt)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if onLine != nil {
				onLine(err.Error())
			}
			return err
		}

		rounds++
		session.Observe(hops)
		if onStats != nil {
			onStats(LiveStats{Hops: session.Snapshot(), Rounds: rounds, Tool: "builtin"})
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
