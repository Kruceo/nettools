// icmp.go implements ICMP echo on top of pro-bing, so ping and discovery work
// the same way on every OS without shelling out to the system ping binary.
package netx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"time"

	probing "github.com/prometheus-community/pro-bing"
)

// ErrNeedPrivileges reports that ICMP is not available to this user. The text
// carries the per-OS fix so the UI can show it directly.
var ErrNeedPrivileges = errors.New(PrivilegeHelp())

// PrivilegeHelp explains how to grant ICMP access on this platform.
func PrivilegeHelp() string {
	switch runtime.GOOS {
	case "windows":
		return "ICMP unavailable on Windows; close VPN/security software that blocks raw sockets and try again"
	case "darwin":
		return "ICMP unavailable: allow the app to send ICMP or run it once as root to confirm the network allows it"
	default:
		return "ICMP unavailable for this user on Linux: either run " +
			`sysctl -w net.ipv4.ping_group_range="0 2147483647" ` +
			"or give the binary raw-socket access with " +
			"setcap cap_net_raw=+ep <binary>"
	}
}

// classifyICMPError maps a probe setup failure to the privilege error when the
// cause is a missing permission; anything else comes back untouched.
func classifyICMPError(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	for _, marker := range []string{
		"permission denied", "operation not permitted",
		"requested protocol has not been configured",
		"access is denied", "access denied",
		"an attempt was made to access a socket",
	} {
		if containsFold(msg, marker) {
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

// ICMPConfig tunes a probing run.
type ICMPConfig struct {
	Count    int           // packets per host
	Interval time.Duration // between packets of the same host
	Timeout  time.Duration // per-packet wait (maps to pinger.Timeout as count*timeout)
	IPv6     bool          // force the AAAA/v6 socket; false auto-detects
}

// ICMPResult is what one ICMP run against a host reports.
type ICMPResult struct {
	Host      string        `json:"host"`
	IP        string        `json:"ip"`
	Sent      int           `json:"sent"`
	Recv      int           `json:"recv"`
	LossPct   float64       `json:"loss_pct"`
	MinMs     float64       `json:"min_ms"`
	AvgMs     float64       `json:"avg_ms"`
	MaxMs     float64       `json:"max_ms"`
	StdDevMs  float64       `json:"stddev_ms"`
	HasRTT    bool          `json:"has_rtt"`
	LastError string        `json:"last_error,omitempty"`
	Err       error         `json:"-"`
	Elapsed   time.Duration `json:"-"`
}

// newProber builds a pro-bing pinger for host with cfg applied.
func newProber(host string, cfg ICMPConfig) (*probing.Pinger, error) {
	pinger := probing.New(host)
	if cfg.IPv6 {
		pinger.SetNetwork("ip6")
	}
	pinger.SetPrivileged(runtime.GOOS == "windows")
	pinger.RecordRtts = true

	if cfg.Count < 1 {
		cfg.Count = 1
	}
	pinger.Count = cfg.Count
	if cfg.Interval > 0 {
		pinger.Interval = cfg.Interval
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultPingTimeout
	}
	// pro-bing's Timeout bounds the whole run; the legacy ping semantics were
	// per packet, so scale it by the number of packets plus slack.
	pinger.Timeout = time.Duration(cfg.Count)*timeout + 2*time.Second
	return pinger, nil
}

// ICMP echoes cfg.Count packets to host and reports structured statistics.
// It replaces the old system-ping based probe: same call shape, no parsing.
func ICMP(ctx context.Context, host string, cfg ICMPConfig) ICMPResult {
	if cfg.Count < 1 {
		cfg.Count = DefaultPingCount
	}
	res := ICMPResult{Host: host}

	pinger, err := newProber(host, cfg)
	if err != nil {
		res.Err = classifyICMPError(err)
		res.LastError = res.Err.Error()
		return res
	}
	res.IP = pinger.IPAddr().String()

	// The pinger blocks; run it under the caller's context so Stop also fires
	// when the whole job is cancelled.
	runErr := make(chan error, 1)
	go func() { runErr <- pinger.RunWithContext(ctx) }()
	err = <-runErr

	stats := pinger.Statistics()
	res.Sent = stats.PacketsSent
	res.Recv = stats.PacketsRecv
	if stats.PacketsSent > 0 {
		res.LossPct = stats.PacketLoss
	}
	if len(stats.Rtts) > 0 {
		res.HasRTT = true
		res.MinMs = ms(stats.MinRtt)
		res.AvgMs = ms(stats.AvgRtt)
		res.MaxMs = ms(stats.MaxRtt)
		res.StdDevMs = ms(stats.StdDevRtt)
	}

	switch {
	case ctx.Err() != nil:
		res.Err = ctx.Err()
	case err != nil && res.Recv == 0:
		res.Err = classifyICMPError(err)
	}
	if res.Err != nil {
		res.LastError = res.Err.Error()
	}
	return res
}

// ICMPOnce sends a single echo request. It backs discovery, where thousands of
// hosts get one packet each and full statistics would be waste.
func icmpOnceProBing(ctx context.Context, host string, timeout time.Duration) (bool, float64, error) {
	if timeout <= 0 {
		timeout = DefaultPingTimeout
	}
	pinger, err := newProber(host, ICMPConfig{Count: 1, Timeout: timeout})
	if err != nil {
		return false, 0, classifyICMPError(err)
	}
	pinger.Timeout = timeout
	err = pinger.RunWithContext(ctx)
	stats := pinger.Statistics()
	if ctx.Err() != nil {
		return false, 0, ctx.Err()
	}
	if stats.PacketsRecv > 0 && len(stats.Rtts) > 0 {
		return true, ms(stats.Rtts[0]), nil
	}
	if err != nil {
		// A host that simply did not answer is not an error, but a socket the
		// user cannot open is.
		if classified := classifyICMPError(err); isPrivilege(classified) {
			return false, 0, classified
		}
		return false, 0, nil
	}
	return false, 0, nil
}

func isPrivilege(err error) bool {
	return errors.Is(err, ErrNeedPrivileges)
}

func ms(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}

// ResolveFirst returns the first address host resolves to, preferring the
// requested family when force6 is set.
func ResolveFirst(ctx context.Context, host string, force6 bool) (net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return ip, nil
	}
	family := "ip"
	if force6 {
		family = "ip6"
	}
	addrs, err := net.DefaultResolver.LookupIP(ctx, family, host)
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("no address for %s", host)
	}
	return addrs[0], nil
}
