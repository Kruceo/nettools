//go:build !windows

package mtr

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// engineAvailable reports whether a raw ICMP socket can be opened with the
// current user's privileges (v4 is enough: discovery is v4-only).
func engineAvailable() bool {
	conn, err := net.ListenPacket("ip4:icmp", "")
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// traceRound probes one round on Unix: raw ICMP sockets send a full echo
// message per TTL (Seq carries the TTL) while one raw receive socket collects
// the answers — routers answer with Time Exceeded quoting the probe, whose
// ID/Seq map the reply back to its TTL, and the target's Echo Reply ends the
// round early.
func traceRound(ctx context.Context, opt Options) ([]Hop, error) {
	ip, err := resolveTarget(ctx, opt.Target, opt.IPv6)
	if err != nil {
		return nil, err
	}
	v6 := ip.To4() == nil

	// The receiver is a raw ICMP socket (icmp.ListenPacket only accepts the
	// datagram udp4/udp6 forms, which never see Time Exceeded). Raw needs
	// root/cap_net_raw on Linux; on macOS the admin user has it. Failures
	// surface as ErrNeedPrivileges.
	listenNet := "ip4:icmp"
	if v6 {
		listenNet = "ip6:ipv6-icmp"
	}
	rx, err := net.ListenPacket(listenNet, "")
	if err != nil {
		return nil, classifyPrivilege(err)
	}
	defer rx.Close()

	replies := make(chan probeReply, 64)
	go readReplies(ctx, rx, replies, v6)

	inFlight, err := sendAll(ctx, ip, maxHopOf(opt), v6)
	if err != nil {
		return nil, err
	}

	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return collect(ctx, replies, inFlight, ip, timeout)
}

// maxHopOf reads the already-normalized hop limit.
func maxHopOf(opt Options) int {
	if opt.MaxHop < 1 {
		return DefaultMaxHop
	}
	return opt.MaxHop
}

// setProbeID overrides the probe identifier (tests); it returns the old one.
func setProbeID(id int) int {
	old := probeID
	probeID = id
	return old
}

// probeID identifies this process's probes: Seq carries the TTL, so ID+Seq
// match a reply to its hop.
var probeID = os.Getpid() & 0x7fff

type pending struct {
	ttl  int
	when time.Time
}

// probeReply is one ICMP answer matched back to a probe.
type probeReply struct {
	seq   int
	from  net.Addr
	when  time.Time
	final bool // the reply came from the target itself
}

// sendAll launches every probe of the round. Each probe gets its own raw ICMP
// socket so the TTL is per-socket: build the echo message, set TTL, write,
// free the socket when the round is over.
func sendAll(ctx context.Context, ip net.IP, maxHop int, v6 bool) (map[int]*pending, error) {
	network := "ip4:icmp"
	if v6 {
		network = "ip6:ipv6-icmp"
	}
	inFlight := make(map[int]*pending, maxHop)
	for ttl := 1; ttl <= maxHop; ttl++ {
		if ctx.Err() != nil {
			break
		}
		msg := icmp.Message{
			Type: echoType(v6),
			Code: 0,
			Body: &icmp.Echo{
				ID:   probeID,
				Seq:  ttl,
				Data: echoPayload(matchKey(ttl)),
			},
		}
		wire, err := msg.Marshal(nil)
		if err != nil {
			return nil, err
		}

		conn, err := net.ListenPacket(network, "")
		if err != nil {
			return nil, classifyPrivilege(err)
		}
		inFlight[ttl] = &pending{ttl: ttl, when: time.Now()}

		// TTL is per-socket: set it before the write.
		if err := setTTL(conn, ttl, v6); err != nil {
			conn.Close()
			return nil, err
		}
		dst := &net.IPAddr{IP: ip}
		if _, err := conn.WriteTo(wire, dst); err != nil {
			conn.Close()
			return nil, err
		}
		go closeAfter(ctx, conn, 3*time.Second)
		time.Sleep(probeDelay)
	}
	return inFlight, nil
}

func echoType(v6 bool) icmp.Type {
	if v6 {
		return ipv6.ICMPTypeEchoRequest
	}
	return ipv4.ICMPTypeEcho
}

// setTTL sets the per-socket TTL: a raw IP listen socket is a *net.IPConn,
// which the x/net wrappers extend with TTL/HopLimit control.
func setTTL(conn net.PacketConn, ttl int, v6 bool) error {
	ipc, ok := conn.(*net.IPConn)
	if !ok {
		return errNoTTLControl
	}
	if v6 {
		return ipv6.NewConn(ipc).SetHopLimit(ttl)
	}
	return ipv4.NewConn(ipc).SetTTL(ttl)
}

// errNoTTLControl reports a socket that cannot set TTL (restricted environment).
var errNoTTLControl = errors.New("socket does not allow TTL control")

// echoPayload builds an ICMP echo payload whose first bytes are the match key.
func echoPayload(key string) []byte {
	body := make([]byte, 0, keyLen+24)
	body = append(body, key...)
	body = append(body, []byte("nettools-probe-0000000000")...)
	return body
}

// closeAfter frees the probe socket when the round's context ends or after d.
func closeAfter(ctx context.Context, conn net.PacketConn, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		conn.Close()
	case <-timer.C:
		conn.Close()
	}
}

// collect waits for replies until every probe is answered, the target answers,
// or the timeout hits; then folds the answers into hops.
func collect(ctx context.Context, replies <-chan probeReply, inFlight map[int]*pending, target net.IP, timeout time.Duration) ([]Hop, error) {
	deadline := time.Now().Add(timeout)
	seen := make(map[int]bool, len(inFlight))
	hops := make(map[int]*hopStat, len(inFlight))
	finalSeen := false
	finalSeq := 0

	for len(seen) < len(inFlight) && !finalSeen {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		select {
		case rep := <-replies:
			p, ok := inFlight[rep.seq]
			if !ok || seen[rep.seq] {
				continue
			}
			seen[rep.seq] = true
			hops[rep.seq] = &hopStat{host: addrString(rep.from), rtt: msSince(p.when, rep.when)}
			if rep.final {
				// The target answered: nothing past this hop matters, and
				// trailing silence must not become phantom hops.
				finalSeen = true
				finalSeq = rep.seq
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(remaining):
		}
	}

	// Unanswered probes become silent hops, but only up to the last answered
	// TTL (interior silence is a real hop; past it the path has ended).
	last := 0
	for ttl := range inFlight {
		if seen[ttl] && ttl > last {
			last = ttl
		}
	}
	if finalSeq > last {
		last = finalSeq
	}
	for ttl, p := range inFlight {
		if !seen[ttl] && ttl <= last {
			hops[ttl] = &hopStat{host: "*", rtt: 0}
		}
		_ = p
	}
	return fold(hops, inFlightMax(inFlight)), nil
}

func inFlightMax(inFlight map[int]*pending) int {
	max := 0
	for ttl := range inFlight {
		if ttl > max {
			max = ttl
		}
	}
	return max
}

func addrString(a net.Addr) string {
	if a == nil {
		return "*"
	}
	switch v := a.(type) {
	case *net.IPAddr:
		return v.IP.String()
	default:
		if host, _, err := net.SplitHostPort(a.String()); err == nil {
			return host
		}
		return a.String()
	}
}

func ianaProto(v6 bool) int {
	if v6 {
		return 58
	}
	return 1
}

// readReplies parses every ICMP message on rx into replies until the socket
// closes or the context ends. macOS/BSD raw ICMPv4 datagrams carry a 4-byte
// fake IP header (IP_STRIPHDR), Linux's do not; parseDatagram picks the right
// shape per datagram.
func readReplies(ctx context.Context, rx net.PacketConn, replies chan<- probeReply, v6 bool) {
	buf := make([]byte, 1500)
	proto := ianaProto(v6)
	for {
		if ctx.Err() != nil {
			return
		}
		n, from, err := rx.ReadFrom(buf)
		if err != nil {
			return // closed or cancelled
		}
		rep, ok := parseDatagram(proto, buf[:n], from)
		if !ok {
			continue
		}
		select {
		case replies <- rep:
		case <-ctx.Done():
			return
		}
	}
}

// parseDatagram extracts one reply from a raw datagram, trying the bare-ICMP
// shape first and then the 4-byte fake header of BSD/macOS.
func parseDatagram(proto int, datagram []byte, from net.Addr) (probeReply, bool) {
	rep := probeReply{from: from, when: time.Now()}
	for _, off := range headerOffsets(datagram) {
		m, err := icmp.ParseMessage(proto, datagram[off:])
		if err != nil {
			continue
		}
		switch m.Type {
		case ipv4.ICMPTypeTimeExceeded, ipv6.ICMPTypeTimeExceeded:
			rep.seq, rep.final = quotedSeq(m.Body, proto)
		case ipv4.ICMPTypeEchoReply, ipv6.ICMPTypeEchoReply:
			rep.seq, rep.final = echoSeq(m.Body)
		case ipv4.ICMPTypeDestinationUnreachable, ipv6.ICMPTypeDestinationUnreachable, ipv6.ICMPTypePacketTooBig:
			rep.seq, rep.final = quotedSeq(m.Body, proto)
		default:
			continue
		}
		if rep.seq > 0 && rep.seq <= 255 {
			return rep, true
		}
	}
	return probeReply{}, false
}

// headerOffsets lists the plausible start offsets of the ICMP header inside a
// received datagram: the 4-byte fake header of macOS shifts the type byte to
// a value no ICMP type can have.
func headerOffsets(datagram []byte) []int {
	if len(datagram) == 0 {
		return nil
	}
	if datagram[0] <= 43 {
		return []int{0}
	}
	if len(datagram) > 4 {
		return []int{4}
	}
	return nil
}

// quotedSeq reads the ID/Seq of the quoted probe from a Time Exceeded /
// Destination Unreachable body: v4 quotes "IP header + first 8 bytes", so the
// ICMP header starts at 20; v6 quotes the invoking packet without its IP
// header, so it starts at 0.
func quotedSeq(body icmp.MessageBody, proto int) (int, bool) {
	var data []byte
	if raw, ok := body.(*icmp.DstUnreach); ok {
		data = raw.Data
	} else if raw, ok := body.(*icmp.RawBody); ok {
		data = raw.Data
	}
	start := 0
	if proto == 1 { // ICMPv4: skip the quoted IP header
		start = 20
	}
	if len(data) < start+8 {
		// Short quote: fall back to scanning for our payload key.
		return keySeq(scanKey(data)), false
	}
	// The quoted ICMP header: type, code, cksum(2), id(2), seq(2).
	id := binary.BigEndian.Uint16(data[start+4 : start+6])
	seq := binary.BigEndian.Uint16(data[start+6 : start+8])
	if id != uint16(probeID) {
		// Not our probe (or an odd stack): try the payload key instead.
		return keySeq(scanKey(data)), false
	}
	return int(seq & 0xff), true
}

// echoSeq reads Seq from an Echo Reply body.
func echoSeq(body icmp.MessageBody) (int, bool) {
	echo, ok := body.(*icmp.Echo)
	if !ok {
		return 0, false
	}
	if echo.ID != probeID {
		return 0, false
	}
	return echo.Seq & 0xff, true
}
