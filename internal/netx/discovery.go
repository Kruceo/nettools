// Package netx implements the ICMP discovery scan and the TCP ping.
package netx

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"nettools/internal/execx"
)

// Defaults mirror the original Python tool.
const (
	DefaultPingCount   = 5
	DefaultPingTimeout = 1000 * time.Millisecond
	DefaultWorkersICMP = 50
	DefaultWorkersTCP  = 200
	DefaultTCPTimeout  = 3 * time.Second
	DefaultTCPInterval = 1 * time.Second
	DefaultTCPCount    = 10
)

// PingResult is one ICMP round against a single address.
type PingResult struct {
	IP         string `json:"ip"`
	OK         bool   `json:"ok"`
	ReturnCode int    `json:"returncode"`
	PacketLoss string `json:"packet_loss"`
	Output     string `json:"output"`
}

// Ping sends count ICMP echo requests to ip using the OS ping utility.
func Ping(ctx context.Context, ip string, count int, timeout time.Duration) PingResult {
	if count < 1 {
		count = DefaultPingCount
	}
	if timeout <= 0 {
		timeout = DefaultPingTimeout
	}
	args := pingArgs(ip, count, timeout)

	res := execx.Run(ctx, time.Duration(count)*timeout+5*time.Second, "ping", args...)
	out := res.Output()
	if res.Err != nil && out == "" {
		out = res.Err.Error()
	}
	return PingResult{
		IP:         ip,
		OK:         res.Code == 0,
		ReturnCode: res.Code,
		PacketLoss: parsePacketLoss(out),
		Output:     out,
	}
}

// pingArgs builds OS specific ping flags. timeout is per packet.
func pingArgs(ip string, count int, timeout time.Duration) []string {
	ms := int(timeout / time.Millisecond)
	if ms < 1 {
		ms = 1
	}
	switch runtime.GOOS {
	case "windows":
		return []string{"-n", strconv.Itoa(count), "-w", strconv.Itoa(ms), ip}
	case "darwin":
		// macOS ping: -W is per-packet in ms, -t an overall limit in seconds.
		return []string{"-c", strconv.Itoa(count), "-W", strconv.Itoa(ms), "-t", strconv.Itoa(count + 5), ip}
	default:
		// iputils ping: -W per packet in seconds, -w an overall deadline in seconds.
		secs := (ms + 999) / 1000
		return []string{"-c", strconv.Itoa(count), "-W", strconv.Itoa(secs),
			"-w", strconv.Itoa(count*secs + 5), ip}
	}
}

// parsePacketLoss extracts the loss figure from ping output, matching the
// original tool's English and Portuguese patterns.
func parsePacketLoss(out string) string {
	for _, line := range strings.Split(out, "\n") {
		low := strings.ToLower(line)
		switch {
		case strings.Contains(low, "packet loss"):
			// "5 packets transmitted, 4 received, 25% packet loss, time 4s"
			for _, seg := range strings.Split(line, ",") {
				if strings.Contains(strings.ToLower(seg), "packet loss") {
					return strings.TrimSpace(seg)
				}
			}
			return strings.TrimSpace(line)
		case strings.Contains(low, "lost ="), strings.Contains(low, "perdidos"):
			// "Lost = 0 (0% loss)" / "Perdidos = 0 (0% perdidos)"
			return strings.TrimSpace(line)
		}
	}
	return ""
}

// ParsePingStats extracts min/avg/max (milliseconds) from ping output.
func ParsePingStats(out string) (minMs, avgMs, maxMs float64, ok bool) {
	// Unix: rtt min/avg/max/mdev = 1.234/2.345/3.456/0.500 ms
	unixRE := regexp.MustCompile(`=\s*([\d.]+)/([\d.]+)/([\d.]+)/`)
	// Windows: Minimum = 1ms, Maximum = 2ms, Average = 1ms (EN and PT-BR)
	winRE := regexp.MustCompile(`(?i)(?:minimum|m[íi]nimo)\s*=\s*(\d+)ms.*?(?:maximum|m[áa]ximo)\s*=\s*(\d+)ms.*?(?:average|m[ée]dia)\s*=\s*(\d+)ms`)

	if m := unixRE.FindStringSubmatch(out); m != nil {
		minMs, _ = strconv.ParseFloat(m[1], 64)
		avgMs, _ = strconv.ParseFloat(m[2], 64)
		maxMs, _ = strconv.ParseFloat(m[3], 64)
		return minMs, avgMs, maxMs, true
	}
	if m := winRE.FindStringSubmatch(out); m != nil {
		minMs, _ = strconv.ParseFloat(m[1], 64)
		maxMs, _ = strconv.ParseFloat(m[2], 64)
		avgMs, _ = strconv.ParseFloat(m[3], 64)
		return minMs, avgMs, maxMs, true
	}
	return 0, 0, 0, false
}

// DiscoveryConfig configures a discovery scan.
type DiscoveryConfig struct {
	Network   string `json:"network"`
	Workers   int    `json:"workers"`
	PingCount int    `json:"pingCount"`
	TimeoutMs int    `json:"timeoutMs"`
}

// DiscoveryResult is the outcome for one /24.
type DiscoveryResult struct {
	Subnet     string `json:"subnet"`
	Found      bool   `json:"found"`
	FoundIP    string `json:"found_ip"`
	Attempts   int    `json:"attempts"`
	PacketLoss string `json:"packet_loss"`
	Cancelled  bool   `json:"cancelled"`
}

// Split24 breaks a CIDR into /24 networks (a /24 or smaller is returned as is).
func Split24(cidr string) ([]netip.Prefix, error) {
	p, err := netip.ParsePrefix(strings.TrimSpace(cidr))
	if err != nil {
		return nil, fmt.Errorf("rede inválida: %w", err)
	}
	p = p.Masked()
	if !p.Addr().Is4() {
		return nil, fmt.Errorf("apenas IPv4 é suportado")
	}
	shift := 24 - p.Bits()
	if shift <= 0 {
		return []netip.Prefix{p}, nil
	}
	size := 1 << shift
	start := addrToUint32(p.Addr())
	out := make([]netip.Prefix, 0, size)
	for i := 0; i < size; i++ {
		out = append(out, netip.PrefixFrom(uint32ToAddr(start+uint32(i)<<8), 24))
	}
	return out, nil
}

func addrToUint32(a netip.Addr) uint32 {
	b := a.As4()
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

func uint32ToAddr(v uint32) netip.Addr {
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
}

// hosts4 returns the usable host addresses of a prefix no larger than a /24.
func hosts4(p netip.Prefix) []string {
	if p.Bits() < 24 {
		p = netip.PrefixFrom(p.Masked().Addr(), 24)
	}
	total := 1 << (32 - p.Bits())
	start := addrToUint32(p.Masked().Addr())
	out := make([]string, 0, total)
	for i := 1; i < total-1; i++ {
		out = append(out, uint32ToAddr(start+uint32(i)).String())
	}
	return out
}

// Discover scans every /24 concurrently (bounded by cfg.Workers) and reports the
// first host that answers ICMP in each one. Results stream through onResult.
func Discover(ctx context.Context, cfg DiscoveryConfig, onResult func(DiscoveryResult)) error {
	subnets, err := Split24(cfg.Network)
	if err != nil {
		return err
	}
	workers := cfg.Workers
	if workers < 1 {
		workers = DefaultWorkersICMP
	}
	count := cfg.PingCount
	if count < 1 {
		count = DefaultPingCount
	}
	timeout := time.Duration(cfg.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = DefaultPingTimeout
	}

	sem := make(chan struct{}, workers)
	results := make(chan DiscoveryResult, len(subnets))
	for _, prefix := range subnets {
		prefix := prefix
		go func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			results <- scanSubnet(ctx, prefix, count, timeout)
		}()
	}

	for range subnets {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case r := <-results:
			onResult(r)
		}
	}
	return nil
}

func scanSubnet(ctx context.Context, p netip.Prefix, count int, timeout time.Duration) DiscoveryResult {
	res := DiscoveryResult{Subnet: p.String()}
	for _, ip := range hosts4(p) {
		if ctx.Err() != nil {
			res.Cancelled = true
			return res
		}
		res.Attempts++
		r := Ping(ctx, ip, count, timeout)
		res.PacketLoss = r.PacketLoss
		if r.OK {
			res.Found = true
			res.FoundIP = ip
			return res
		}
	}
	return res
}
