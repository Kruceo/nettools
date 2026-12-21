// Package mtr probes the path to a host hop by hop with a builtin engine:
// ICMP echo probes with a rising TTL, one probe per hop, the same protocol on
// every OS. It replaces the old chain of external tools (mtr, traceroute,
// tracepath, tracert, pathping).
package mtr

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"strings"
	"time"
)

// Defaults for a run.
const (
	DefaultCycles = 10
	DefaultMaxHop = 30
	// DefaultTimeout bounds a single probe's wait for its reply.
	DefaultTimeout = 1 * time.Second
	DefaultRounds  = 20
)

// probeDelay staggers the per-TTL probes so routers do not see a burst.
const probeDelay = 10 * time.Millisecond

// keyLen is the length of the payload match key ("nt" + 4 digits).
const keyLen = 6

// errNoTarget is returned when the target is blank.
var errNoTarget = fmt.Errorf("informe o host")

// ErrNeedPrivileges reports that the ICMP socket needed for probing is not
// available to this user; the text carries the per-OS fix.
var ErrNeedPrivileges = errors.New(privilegeHint())

func privilegeHint() string {
	switch runtime.GOOS {
	case "windows":
		return "ICMP unavailable on Windows: close VPN or security software that blocks raw sockets and try again"
	case "darwin":
		return "tracing needs ICMP: run the app once with sudo to confirm, or grant it full disk/network access"
	default:
		return "tracing needs a raw ICMP socket: run " +
			`sudo setcap cap_net_raw=+ep <binary> ` +
			"(or run the app with sudo)"
	}
}

// EngineAvailable reports whether the host can open the ICMP socket the
// engine needs; the UI uses it to decide between running and showing the hint.
func EngineAvailable() bool {
	return engineAvailable()
}

// PrivilegeHint exposes the per-OS ICMP hint (tests and future UI).
func PrivilegeHint() string { return privilegeHint() }

// Hop is one entry in the path.
type Hop struct {
	Index int     `json:"index"`
	Host  string  `json:"host"`  // address, or "*" when the probe timed out
	Loss  float64 `json:"loss"`  // percentage
	Sent  int     `json:"sent"`  // probes sent to this hop
	Recv  int     `json:"recv"`  // probes answered by this hop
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

func (o *Options) normalize() error {
	// Trim: the UI sends raw form values, and " " is not a target.
	o.Target = strings.TrimSpace(o.Target)
	if len(o.Target) == 0 {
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

// Trace resolves the path to opt.Target with the builtin engine and returns
// the hops of a single round: one probe per TTL, quick enough to repeat every
// interval. The tool name is always "builtin".
func Trace(ctx context.Context, opt Options, onLine func(string)) ([]Hop, string, error) {
	if err := opt.normalize(); err != nil {
		return nil, "", err
	}
	hops, err := traceRound(ctx, opt)
	if err != nil {
		return nil, "", err
	}
	if onLine != nil {
		for _, h := range hops {
			if h.Recv > 0 {
				onLine(fmt.Sprintf("%2d  %-15s  %.2f ms", h.Index, h.Host, h.Last))
			} else {
				onLine(fmt.Sprintf("%2d  *", h.Index))
			}
		}
	}
	return hops, "builtin", nil
}

// hopStat is the engine's per-TTL answer before the Session folds it in.
type hopStat struct {
	host string
	rtt  float64 // ms; 0 when the probe timed out
}

// fold turns per-TTL answers into ordered hops. A silent TTL only becomes a
// hop when an earlier one answered (interior silence); trailing silence past
// the last answered hop is just the end of the path.
func fold(hops map[int]*hopStat, maxHop int) []Hop {
	out := make([]Hop, 0, len(hops))
	last := 0
	for ttl := range hops {
		if ttl > last {
			last = ttl
		}
	}
	for ttl := 1; ttl <= last && ttl <= maxHop; ttl++ {
		h, ok := hops[ttl]
		if !ok {
			continue
		}
		hop := Hop{Index: ttl, Sent: 1, Last: h.rtt}
		if h.host != "" && h.host != "*" {
			hop.Host = h.host
			hop.Recv = 1
			hop.Avg, hop.Best, hop.Worst = h.rtt, h.rtt, h.rtt
		} else {
			hop.Host = "*"
			hop.Loss = 100
		}
		out = append(out, hop)
	}
	return out
}

// matchKey is the payload prefix that identifies a probe's TTL: error replies
// quote the original datagram, which carries the key back to us.
func matchKey(ttl int) string {
	return fmt.Sprintf("nt%04d", ttl)
}

// keySeq maps a payload match key back to its TTL (fallback matching when the
// quoted header is unreadable).
func keySeq(key string) int {
	if len(key) != keyLen {
		return 0
	}
	v := 0
	for i := 2; i < keyLen; i++ {
		v = v*10 + int(key[i]-'0')
	}
	return v
}

// isKey reports whether s looks like one of our match keys.
func isKey(s string) bool {
	if len(s) != keyLen || s[0] != 'n' || s[1] != 't' {
		return false
	}
	for i := 2; i < keyLen; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// scanKey finds the match key anywhere in a quoted packet.
func scanKey(data []byte) string {
	for i := 0; i+keyLen <= len(data); i++ {
		if isKey(string(data[i : i+keyLen])) {
			return string(data[i : i+keyLen])
		}
	}
	return ""
}

// msSince converts a measured interval to milliseconds with sub-ms precision.
func msSince(start, end time.Time) float64 {
	return float64(end.Sub(start).Microseconds()) / 1000
}

// resolveTarget resolves the target to one IP, honoring the v6 preference.
func resolveTarget(ctx context.Context, host string, force6 bool) (net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return ip, nil
	}
	family := "ip"
	if force6 {
		family = "ip6"
	}
	addrs, err := net.DefaultResolver.LookupIP(ctx, family, host)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", host, err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("no address for %s", host)
	}
	return addrs[0], nil
}

// classifyPrivilege turns socket setup failures into ErrNeedPrivileges when
// the cause is a missing permission; anything else comes back untouched.
func classifyPrivilege(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	for _, marker := range []string{
		"permission denied", "operation not permitted",
		"access is denied", "access denied",
		"requested protocol has not been configured",
	} {
		if len(msg) >= len(marker) && containsFold(msg, marker) {
			return fmt.Errorf("%w (%v)", ErrNeedPrivileges, err)
		}
	}
	return err
}

func containsFold(s, sub string) bool {
	n := len(sub)
	if n == 0 {
		return true
	}
	for i := 0; i+n <= len(s); i++ {
		if equalFold(s[i:i+n], sub) {
			return true
		}
	}
	return false
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
