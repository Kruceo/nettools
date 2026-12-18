// Package netx implements the ICMP discovery scan and the TCP ping.
package netx

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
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

// Ping sends count ICMP echo requests to host through the builtin prober and
// reports structured statistics. Output carries a compact human-readable echo
// of the run for logs; PacketLoss keeps the legacy "N% packet loss" text.
func Ping(ctx context.Context, ip string, count int, timeout time.Duration) PingResult {
	if count < 1 {
		count = DefaultPingCount
	}
	if timeout <= 0 {
		timeout = DefaultPingTimeout
	}

	res := ICMP(ctx, ip, ICMPConfig{Count: count, Timeout: timeout})

	out := &strings.Builder{}
	fmt.Fprintf(out, "PING %s (%s) %d packets\n", ip, res.IP, res.Sent)
	for range res.Sent {
		fmt.Fprint(out, ".") // one mark per probe, successes and losses alike
	}
	fmt.Fprintf(out, "\n%d sent, %d received", res.Sent, res.Recv)
	if res.HasRTT {
		fmt.Fprintf(out, ", min/avg/max/stddev = %.2f/%.2f/%.2f/%.2f ms",
			res.MinMs, res.AvgMs, res.MaxMs, res.StdDevMs)
	}
	if res.LastError != "" && res.Recv == 0 {
		fmt.Fprintf(out, "\n%s", res.LastError)
	}

	loss := ""
	if res.Sent > 0 {
		loss = fmt.Sprintf("%.1f%% packet loss", res.LossPct)
	}
	return PingResult{
		IP:         ip,
		OK:         res.Recv > 0,
		ReturnCode: map[bool]int{true: 0, false: 1}[res.Recv == 0],
		PacketLoss: loss,
		Output:     out.String(),
	}
}

// parsePacketLoss formats the loss figure from an ICMP run the way the old
// ping output did ("25% packet loss"), keeping report text stable.
func parsePacketLoss(sent, recv int) string {
	if sent <= 0 {
		return ""
	}
	return fmt.Sprintf("%.1f%% packet loss", 100*float64(sent-recv)/float64(sent))
}

// ParsePingStats reports min/avg/max from an ICMP run. It used to parse ping
// output; with the builtin prober the numbers come from the result directly.
func ParsePingStats(out string) (minMs, avgMs, maxMs float64, ok bool) {
	// Legacy format kept for report compatibility:
	// min/avg/max/stddev = 1.23/2.34/3.45/0.50 ms
	unixRE := regexp.MustCompile(`=\s*([\d.]+)/([\d.]+)/([\d.]+)/`)
	if m := unixRE.FindStringSubmatch(out); m != nil {
		minMs, _ = strconv.ParseFloat(m[1], 64)
		avgMs, _ = strconv.ParseFloat(m[2], 64)
		maxMs, _ = strconv.ParseFloat(m[3], 64)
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

// DiscoveryResult is the outcome for one scanned address.
type DiscoveryResult struct {
	Subnet     string `json:"subnet"`
	Found      bool   `json:"found"`
	FoundIP    string `json:"found_ip"`
	Attempts   int    `json:"attempts"`
	PacketLoss string `json:"packet_loss"`
	Cancelled  bool   `json:"cancelled"`
	Err        error  `json:"-"`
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

// Discover probes every usable IPv4 address in the CIDR and reports each completed host.
func Discover(ctx context.Context, cfg DiscoveryConfig, onResult func(DiscoveryResult)) error {
	return discover(ctx, cfg, onResult, ICMPOnce)
}

func discoveryRange(cidr string) (netip.Prefix, uint64, uint64, error) {
	p, err := netip.ParsePrefix(strings.TrimSpace(cidr))
	if err != nil {
		return p, 0, 0, fmt.Errorf("rede inválida: %w", err)
	}
	if !p.Addr().Is4() {
		return p, 0, 0, fmt.Errorf("apenas IPv4 é suportado")
	}
	p = p.Masked()
	first := uint64(addrToUint32(p.Addr()))
	end := first + (uint64(1) << (32 - p.Bits()))
	if p.Bits() < 31 {
		first++
		end--
	}
	return p, first, end, nil
}

func DiscoveryHostCount(cidr string) (uint64, error) {
	_, first, end, err := discoveryRange(cidr)
	return end - first, err
}

func discover(ctx context.Context, cfg DiscoveryConfig, onResult func(DiscoveryResult), probe func(context.Context, string, time.Duration) (bool, float64, error)) error {
	prefix, first, end, err := discoveryRange(cfg.Network)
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

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	workers = min(workers, 256, int(min(end-first, 256)))
	results := make(chan DiscoveryResult)
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(start uint64) {
			defer wg.Done()
			for n := start; n < end && ctx.Err() == nil; n += uint64(workers) {
				ip := uint32ToAddr(uint32(n)).String()
				r := DiscoveryResult{Subnet: prefix.String()}
				for r.Attempts < count && ctx.Err() == nil {
					r.Attempts++
					ok, _, err := probe(ctx, ip, timeout)
					if err != nil {
						if isPrivilege(err) {
							r.Err = err
						}
						break
					}
					if ok {
						r.Found, r.FoundIP = true, ip
						break
					}
				}
				select {
				case results <- r:
				case <-ctx.Done():
					return
				}
			}
		}(first + uint64(worker))
	}
	go func() {
		wg.Wait()
		close(results)
	}()
	for r := range results {
		if r.Err != nil {
			return r.Err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		onResult(r)
	}
	return ctx.Err()
}
