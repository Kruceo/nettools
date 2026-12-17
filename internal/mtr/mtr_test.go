package mtr

import "testing"

// matchKey/isKey are the payload scan contract (fallback matching). The key
// encodes ttl&0xff, the same value the Seq field carries.
func TestMatchKey(t *testing.T) {
	for ttl := 1; ttl <= 255; ttl += 37 {
		key := matchKey(ttl)
		if len(key) != keyLen || !isKey(key) {
			t.Fatalf("matchKey(%d) = %q", ttl, key)
		}
		if keySeq(key) != ttl&0xff {
			t.Fatalf("keySeq(%q) = %d, want %d", key, keySeq(key), ttl&0xff)
		}
	}
	if isKey("nx0001") || isKey("nt0x01") || isKey("nt001") {
		t.Error("malformed keys must be rejected")
	}
	hay := []byte("\x45\x00\x00\x28garbage" + matchKey(42) + "\x00\x00")
	if got := scanKey(hay); got != matchKey(42) {
		t.Errorf("scanKey = %q, want %q", got, matchKey(42))
	}
	if scanKey([]byte("nothing here")) != "" {
		t.Error("scanKey should return empty for payload without keys")
	}
}

// fold orders the per-TTL answers and marks interior silence.
func TestFold(t *testing.T) {
	hops := map[int]*hopStat{
		1: {host: "192.168.1.1", rtt: 1.5},
		2: {host: "*", rtt: 0},
		4: {host: "1.1.1.1", rtt: 12},
	}
	got := fold(hops, 30)
	if len(got) != 3 {
		t.Fatalf("fold returned %d hops (%+v), want 3", len(got), got)
	}
	if got[0].Index != 1 || got[0].Host != "192.168.1.1" || got[0].Recv != 1 {
		t.Errorf("hop 1 = %+v", got[0])
	}
	if got[1].Host != "*" || got[1].Loss != 100 {
		t.Errorf("hop 2 should be a silent interior hop: %+v", got[1])
	}
	if got[2].Index != 4 {
		t.Errorf("hop 4 = %+v", got[2])
	}
	if got := fold(map[int]*hopStat{9: {host: "x", rtt: 1}}, 5); len(got) != 0 {
		t.Errorf("fold beyond maxHop should clip, got %+v", got)
	}
}

// Trace validates its input before touching the network.
func TestTraceValidatesTarget(t *testing.T) {
	if _, _, err := Trace(nil, Options{Target: "   "}, nil); err != errNoTarget {
		t.Errorf("blank target: err = %v, want errNoTarget", err)
	}
}
