//go:build windows

package mtr

import (
	"context"
	"net"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// maxHopOf reads the already-normalized hop limit.
func maxHopOf(opt Options) int {
	if opt.MaxHop < 1 {
		return DefaultMaxHop
	}
	return opt.MaxHop
}

// Windows round: IcmpSendEcho2/Icmp6SendEcho2 send one echo per TTL with the
// reply carrying the responder's address and RTT — the same API tracert uses,
// no administrator required, TTL per probe.

var (
	modiphlpapi         = windows.NewLazySystemDLL("iphlpapi.dll")
	procIcmpCreateFile  = modiphlpapi.NewProc("IcmpCreateFile")
	procIcmpCloseHandle = modiphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho2   = modiphlpapi.NewProc("IcmpSendEcho2")
	procIcmp6SendEcho2  = modiphlpapi.NewProc("Icmp6SendEcho2")
)

// ipOptionInformation mirrors IP_OPTION_INFORMATION (32-bit fields).
type ipOptionInformation struct {
	TTL         uint8
	Tos         uint8
	Flags       uint8
	OptionsSize uint8
	OptionsData *byte
}

// icmpEchoReply mirrors ICMP_ECHO_REPLY; Data/Options are pointers, so the
// struct follows the platform pointer size.
type icmpEchoReply struct {
	Address   uint32
	Status    uint32
	RTT       uint32
	DataSize  uint16
	Reserved  uint16
	Data      *byte
	Options   ipOptionInformation
	Error     uint32
}

// icmpv6EchoReply mirrors ICMPV6_ECHO_REPLY.
type icmpv6EchoReply struct {
	Address   [16]byte
	Status    uint32
	RTT       uint32
	Reserved  [8]byte
	Data      *byte
	DataSize  uint32
	Reserved2 [4]byte
}

const (
	ipSuccess     = 0
	ipReqTimedOut = 11010
)

// traceRound probes one round on Windows: one blocking IcmpSendEcho2 call per
// TTL. The responder of a Time Exceeded comes back as the reply's source.
func traceRound(ctx context.Context, opt Options) ([]Hop, error) {
	ip, err := resolveTarget(ctx, opt.Target, opt.IPv6)
	if err != nil {
		return nil, err
	}
	v6 := ip.To4() == nil

	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	timeoutMs := uint32(timeout / time.Millisecond)
	if timeoutMs < 100 {
		timeoutMs = 100
	}

	handle, err := icmpOpen()
	if err != nil {
		return nil, err
	}
	defer icmpClose(handle)

	hops := make(map[int]*hopStat, opt.MaxHop)
	payload := []byte("nettools-probe-0000000000")
	last := 0

	for ttl := 1; ttl <= maxHopOf(opt); ttl++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		rtt, addr, answered := icmpSend(handle, ip, v6, uint8(ttl), payload, timeoutMs)
		if answered {
			hops[ttl] = &hopStat{host: addr, rtt: rtt}
			last = ttl
		} else if ttl <= last+0 {
			// Cannot happen: last only grows after an answer.
		}
		if sameHost(addr, ip) {
			break // target reached; nothing past it matters
		}
		time.Sleep(probeDelay)
	}

	// Silent interior hops (between answers) become "*"; trailing silence
	// past the last answer is not part of the path.
	for ttl := 1; ttl <= last; ttl++ {
		if _, ok := hops[ttl]; !ok {
			hops[ttl] = &hopStat{host: "*", rtt: 0}
		}
	}
	return fold(hops, maxHopOf(opt)), nil
}

func sameHost(host string, ip net.IP) bool {
	parsed := net.ParseIP(host)
	return parsed != nil && parsed.Equal(ip)
}

// engineAvailable reports whether an ICMP handle can be opened: on Windows
// IcmpCreateFile works for ordinary users, so this rarely fails.
func engineAvailable() bool {
	h, err := icmpOpen()
	if err != nil {
		return false
	}
	icmpClose(h)
	return true
}

// icmpOpen creates the ICMP handle (one family-agnostic handle per process is
// the documented usage; v4 and v6 probes share it).
func icmpOpen() (uintptr, error) {
	h, _, callErr := procIcmpCreateFile.Call()
	if h == 0 || h == ^uintptr(0) {
		return 0, classifyPrivilege(wrapSyscall("IcmpCreateFile", callErr))
	}
	return h, nil
}

func icmpClose(handle uintptr) {
	procIcmpCloseHandle.Call(handle)
}

// icmpSend sends one echo with ttl and waits timeoutMs, returning the RTT in
// ms, the responder's address and whether the probe was answered.
func icmpSend(handle uintptr, ip net.IP, v6 bool, ttl uint8, payload []byte, timeoutMs uint32) (float64, string, bool) {
	if v6 {
		return icmp6Send(handle, ip, ttl, payload, timeoutMs)
	}
	return icmp4Send(handle, ip, ttl, payload, timeoutMs)
}

func icmp4Send(handle uintptr, ip net.IP, ttl uint8, payload []byte, timeoutMs uint32) (float64, string, bool) {
	opts := ipOptionInformation{TTL: ttl}
	var reply [2048]byte // larger than sizeof(ICMP_ECHO_REPLY) + payload

	var dst [4]byte
	copy(dst[:], ip.To4())

	n, _, callErr := procIcmpSendEcho2.Call(
		handle,
		0, // event: 0 = blocking mode
		0, // APC routine
		uintptr(unsafe.Pointer(&dst[0])),
		uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)),
		uintptr(unsafe.Pointer(&opts)), unsafe.Sizeof(opts),
		uintptr(unsafe.Pointer(&reply[0])), unsafe.Sizeof(reply),
		uintptr(timeoutMs),
	)
	if n == 0 {
		_ = callErr // timeout and unreachable both mean "no answer" here
		return 0, "", false
	}
	// The reply buffer starts with an IP_ECHO_REPLY header; read it in place.
	r := (*icmpEchoReply)(unsafe.Pointer(&reply[0]))
	if r.Status != ipSuccess {
		return 0, "", false
	}
	addr := net.IPv4(byte(r.Address), byte(r.Address>>8), byte(r.Address>>16), byte(r.Address>>24)).String()
	return float64(r.RTT), addr, true
}

func icmp6Send(handle uintptr, ip net.IP, ttl uint8, payload []byte, timeoutMs uint32) (float64, string, bool) {
	var src, dst [28]byte // sockaddr_in6
	putIPv6Sockaddr(&dst, ip)
	opts := ipOptionInformation{TTL: ttl}
	var reply [2048]byte

	n, _, _ := procIcmp6SendEcho2.Call(
		handle,
		0, 0, // event, APC
		uintptr(unsafe.Pointer(&src[0])),
		uintptr(unsafe.Pointer(&dst[0])),
		uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)),
		uintptr(unsafe.Pointer(&opts)), unsafe.Sizeof(opts),
		uintptr(unsafe.Pointer(&reply[0])), unsafe.Sizeof(reply),
		uintptr(timeoutMs),
	)
	if n == 0 {
		return 0, "", false
	}
	r := (*icmpv6EchoReply)(unsafe.Pointer(&reply[0]))
	if r.Status != ipSuccess {
		return 0, "", false
	}
	addr := net.IP(r.Address[:]).String()
	return float64(r.RTT), addr, true
}

func putIPv6Sockaddr(sa *[28]byte, ip net.IP) {
	// sockaddr_in6: family (2), port (2), flowinfo (4), addr (16), scope (4).
	sa[0] = 0x17 // AF_INET6 (23) little-endian low byte
	sa[1] = 0
	copy(sa[8:24], ip.To16())
}

// wrapSyscall turns a LazyProc error into a plain error.
func wrapSyscall(name string, err error) error {
	if err == nil {
		return &net.OpError{Op: name, Err: errUnknown}
	}
	return &net.OpError{Op: name, Err: err}
}

var errUnknown = errorString("unknown error")

type errorString string

func (e errorString) Error() string { return string(e) }
