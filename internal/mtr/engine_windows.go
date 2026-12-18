//go:build windows

package mtr

import (
	"context"
	"encoding/binary"
	"net"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows round: IcmpSendEcho2/Icmp6SendEcho2 send one echo per TTL with the
// reply carrying the responder's address and RTT — the same API tracert uses,
// no administrator required, TTL per probe.
//
// Signatures (iphlpapi):
//
//	DWORD IcmpSendEcho2(HANDLE, HANDLE Event, PIO_APC_ROUTINE, PVOID ApcCtx,
//	    IPAddr DestinationAddress /* value! */, LPVOID RequestData, WORD RequestSize,
//	    PIP_OPTION_INFORMATION RequestOptions,
//	    LPVOID ReplyBuffer, DWORD ReplySize, DWORD Timeout);              // 11 args
//	DWORD Icmp6SendEcho2(HANDLE, HANDLE Event, PIO_APC_ROUTINE, PVOID ApcCtx,
//	    SOCKADDR_IN6 *Source, SOCKADDR_IN6 *Dest,
//	    LPVOID RequestData, WORD RequestSize, PIP_OPTION_INFORMATION RequestOptions,
//	    LPVOID ReplyBuffer, DWORD ReplySize, DWORD Timeout);              // 12 args

var (
	modiphlpapi         = windows.NewLazySystemDLL("iphlpapi.dll")
	procIcmpCreateFile  = modiphlpapi.NewProc("IcmpCreateFile")
	procIcmp6CreateFile = modiphlpapi.NewProc("Icmp6CreateFile")
	procIcmpCloseHandle = modiphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho2   = modiphlpapi.NewProc("IcmpSendEcho2")
	procIcmp6SendEcho2  = modiphlpapi.NewProc("Icmp6SendEcho2")
)

// ipOptionInformation mirrors IP_OPTION_INFORMATION (x64: 4 control bytes,
// 4 padding, 8-byte OptionsData pointer = 16; x86: 8).
type ipOptionInformation struct {
	TTL         uint8
	Tos         uint8
	Flags       uint8
	OptionsSize uint8
	_           [4]byte // pointer alignment
	OptionsData *byte
}

// icmpEchoReply mirrors ICMP_ECHO_REPLY.
type icmpEchoReply struct {
	Address  uint32
	Status   uint32
	RTT      uint32
	DataSize uint16
	Reserved uint16
	Data     *byte
	Options  ipOptionInformation
}

// icmpv6EchoReply mirrors ICMPV6_ECHO_REPLY. The packed IPV6_ADDRESS_EX
// stores port, flow info, address and scope ID, without a family field.
type icmpv6EchoReply struct {
	Address [26]byte
	_       [2]byte // align Status
	Status  uint32
	RTT     uint32
}

const (
	ipSuccess = 0
	// IP status codes from ipexport.h that mean "a router answered": TTL
	// expired in transit/at reassembly is the Time Exceeded every interior
	// hop sends; the destination-unreachable family and packet-too-big come
	// from the last router on the path (or the target's firewall). Anything
	// else (IP_REQ_TIMED_OUT 11010 and friends) is a no-answer.
	ipDestNetUnreachable   = 11002
	ipDestHostUnreachable  = 11003
	ipDestProtoUnreachable = 11004
	ipDestPortUnreachable  = 11005
	ipPacketTooBig         = 11009
	ipTtlExpiredTransit    = 11013
	ipTtlExpiredReassem    = 11014
	ipSourceQuench         = 11016
)

// maxHopOf reads the already-normalized hop limit.
func maxHopOf(opt Options) int {
	if opt.MaxHop < 1 {
		return DefaultMaxHop
	}
	return opt.MaxHop
}

// traceRound probes one round on Windows: one echo per TTL, sequential, each
// bounded by the probe timeout. Cancellation interrupts the wait between
// probes; the blocking syscall itself is bounded by timeoutMs.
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

	handle, err := icmpOpen(v6)
	if err != nil {
		return nil, err
	}
	defer icmpClose(handle)

	hops := make(map[int]*hopStat, opt.MaxHop)
	payload := []byte("nettools-probe-0000000000")
	last := 0
	reached := false

	for ttl := 1; ttl <= maxHopOf(opt) && !reached; ttl++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		rtt, addr, answered := probeAsync(ctx, handle, ip, v6, uint8(ttl), payload, timeoutMs)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if answered {
			hops[ttl] = &hopStat{host: addr, rtt: rtt}
			last = ttl
			reached = sameHost(addr, ip) // target reached: stop here
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(probeDelay):
		}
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

// probeAsync runs the blocking echo call on its own goroutine so a context
// cancellation does not wait for the full timeout.
func probeAsync(ctx context.Context, handle uintptr, ip net.IP, v6 bool, ttl uint8, payload []byte, timeoutMs uint32) (float64, string, bool) {
	type outcome struct {
		rtt      float64
		addr     string
		answered bool
	}
	ch := make(chan outcome, 1)
	go func() {
		rtt, addr, ok := icmpSend(handle, ip, v6, ttl, payload, timeoutMs)
		ch <- outcome{rtt, addr, ok}
	}()
	select {
	case o := <-ch:
		return o.rtt, o.addr, o.answered
	case <-ctx.Done():
		return 0, "", false
	}
}

func sameHost(host string, ip net.IP) bool {
	parsed := net.ParseIP(host)
	return parsed != nil && parsed.Equal(ip)
}

// engineAvailable reports whether an ICMP handle can be opened: on Windows
// IcmpCreateFile works for ordinary users, so this rarely fails.
func engineAvailable() bool {
	h, err := icmpOpen(false)
	if err != nil {
		return false
	}
	icmpClose(h)
	return true
}

// icmpOpen creates the ICMP handle.
func icmpOpen(v6 bool) (uintptr, error) {
	proc := procIcmpCreateFile
	if v6 {
		proc = procIcmp6CreateFile
	}
	h, _, callErr := proc.Call()
	if h == 0 || h == ^uintptr(0) {
		return 0, classifyPrivilege(callErr)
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
	var reply [2048]byte // sizeof(ICMP_ECHO_REPLY) + payload, with room to spare

	// DestinationAddress is a plain IPAddr value (network byte order).
	var dst [4]byte
	copy(dst[:], ip.To4())

	n, _, _ := procIcmpSendEcho2.Call(
		handle,
		0, 0, 0, // event, APC routine, and APC context: synchronous call
		uintptr(binary.LittleEndian.Uint32(dst[:])),
		uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)),
		uintptr(unsafe.Pointer(&opts)),
		uintptr(unsafe.Pointer(&reply[0])), unsafe.Sizeof(reply),
		uintptr(timeoutMs),
	)
	if n == 0 {
		return 0, "", false // timeout or send failure
	}
	r := (*icmpEchoReply)(unsafe.Pointer(&reply[0]))
	if !answeredStatus(r.Status) {
		return 0, "", false
	}
	// IPAddr is in network order: a little-endian load yields the octets in order.
	addr := net.IPv4(byte(r.Address), byte(r.Address>>8), byte(r.Address>>16), byte(r.Address>>24)).String()
	return float64(r.RTT), addr, true
}

// answeredStatus reports whether a reply status means "someone on the path
// answered" — TTL expiry from an interior hop, unreachables from a router or
// the target's firewall, and the target's own echo reply.
func answeredStatus(status uint32) bool {
	switch status {
	case ipSuccess,
		ipDestNetUnreachable, ipDestHostUnreachable, ipDestProtoUnreachable,
		ipDestPortUnreachable, ipPacketTooBig,
		ipTtlExpiredTransit, ipTtlExpiredReassem, ipSourceQuench:
		return true
	}
	return false
}

func icmp6Send(handle uintptr, ip net.IP, ttl uint8, payload []byte, timeoutMs uint32) (float64, string, bool) {
	var src, dst [28]byte // sockaddr_in6
	putIPv6Sockaddr(&dst, ip)
	opts := ipOptionInformation{TTL: ttl}
	var reply [2048]byte

	n, _, _ := procIcmp6SendEcho2.Call(
		handle,
		0, 0, 0, // event, APC routine, and APC context: synchronous call
		uintptr(unsafe.Pointer(&src[0])),
		uintptr(unsafe.Pointer(&dst[0])),
		uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)),
		uintptr(unsafe.Pointer(&opts)),
		uintptr(unsafe.Pointer(&reply[0])), unsafe.Sizeof(reply),
		uintptr(timeoutMs),
	)
	if n == 0 {
		return 0, "", false
	}
	r := (*icmpv6EchoReply)(unsafe.Pointer(&reply[0]))
	if !answeredStatus(r.Status) {
		return 0, "", false
	}
	addr := net.IP(r.Address[6:22]).String()
	return float64(r.RTT), addr, true
}

func putIPv6Sockaddr(sa *[28]byte, ip net.IP) {
	// sockaddr_in6: family (2), port (2), flowinfo (4), addr (16), scope (4).
	sa[0] = 23 // AF_INET6 (Winsock), little-endian low byte
	copy(sa[8:24], ip.To16())
}
