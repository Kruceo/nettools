//go:build !windows

package mtr

import (
	"encoding/binary"
	"testing"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

// quotedSeq reads ID/Seq from the quoted probe inside a Time Exceeded /
// Destination Unreachable body. Windows answers come from IcmpSendEcho2, which
// resolves the responder directly, so this matcher is Unix-only.
func TestQuotedSeq(t *testing.T) {
	old := setProbeID(0x1234)
	defer setProbeID(old)

	header := make([]byte, 8)
	header[0] = byte(ipv4.ICMPTypeEcho) // type
	header[1] = 0                       // code
	binary.BigEndian.PutUint16(header[4:6], uint16(probeID))
	binary.BigEndian.PutUint16(header[6:8], 42)

	body := make([]byte, 20) // quoted IP header
	body = append(body, header...)
	seq, ok := quotedSeq(&icmp.DstUnreach{Data: body}, 1)
	if !ok || seq != 42 {
		t.Errorf("quotedSeq = %d, %v; want 42, true", seq, ok)
	}

	// A quote from someone else's probe does not match.
	foreign := make([]byte, 20)
	foreignHeader := append([]byte{}, header...)
	binary.BigEndian.PutUint16(foreignHeader[4:6], uint16(probeID+1))
	foreign = append(foreign, foreignHeader...)
	if s, ok := quotedSeq(&icmp.DstUnreach{Data: foreign}, 1); ok && s > 0 {
		t.Errorf("foreign probe matched: %d %v", s, ok)
	}

	// v6 quoting has no IP header before the ICMP one.
	seq, ok = quotedSeq(&icmp.DstUnreach{Data: header}, 58)
	if !ok || seq != 42 {
		t.Errorf("v6 quotedSeq = %d, %v; want 42, true", seq, ok)
	}

	// A short quote falls back to the payload key scan.
	short := append([]byte{}, header[4:]...) // only id+seq, no type
	if s := keySeq(scanKey(short)); s != 0 {
		t.Errorf("scanKey on a bare header should find nothing, got %d", s)
	}
}

// echoSeq reads Seq from an Echo Reply of our own probes.
func TestEchoSeq(t *testing.T) {
	old := setProbeID(0x1234)
	defer setProbeID(old)
	seq, ok := echoSeq(&icmp.Echo{ID: probeID, Seq: 9})
	if !ok || seq != 9 {
		t.Errorf("echoSeq = %d, %v; want 9", seq, ok)
	}
	if s, ok := echoSeq(&icmp.Echo{ID: probeID + 1, Seq: 9}); ok || s != 0 {
		t.Errorf("foreign echo matched: %d %v", s, ok)
	}
}
