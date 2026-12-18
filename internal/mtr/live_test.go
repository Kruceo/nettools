package mtr

import "testing"

func TestSessionAccumulates(t *testing.T) {
	s := NewSession()

	// Round 1: every hop answers.
	s.Observe([]Hop{
		{Index: 1, Host: "192.168.1.1", Last: 1.0},
		{Index: 2, Host: "10.0.0.1", Last: 8.0},
	})
	// Round 2: hop 2 timed out, hop 1 slower.
	s.Observe([]Hop{
		{Index: 1, Host: "192.168.1.1", Last: 3.0},
		{Index: 2, Host: "*"},
	})

	hops := s.Snapshot()
	if len(hops) != 2 {
		t.Fatalf("got %d hops, want 2", len(hops))
	}

	h1 := hops[0]
	if h1.Sent != 2 || h1.Recv != 2 {
		t.Errorf("hop 1 counters = sent:%d recv:%d, want 2/2", h1.Sent, h1.Recv)
	}
	if h1.Best != 1.0 || h1.Worst != 3.0 || h1.Avg != 2.0 {
		t.Errorf("hop 1 stats = %+v", h1)
	}
	if h1.Last != 3.0 {
		t.Errorf("hop 1 last = %v, want 3", h1.Last)
	}
	if h1.Loss != 0 {
		t.Errorf("hop 1 loss = %v, want 0", h1.Loss)
	}
	if h1.StDev <= 0 {
		t.Errorf("hop 1 stdev should be positive, got %v", h1.StDev)
	}

	h2 := hops[1]
	if h2.Sent != 2 || h2.Recv != 1 {
		t.Errorf("hop 2 counters = sent:%d recv:%d, want 2/1", h2.Sent, h2.Recv)
	}
	if h2.Loss != 50 {
		t.Errorf("hop 2 loss = %v, want 50", h2.Loss)
	}

	// Round 3: hop 2 never answers again — the address is kept, loss grows.
	s.Observe([]Hop{{Index: 1, Host: "192.168.1.1", Last: 2.0}, {Index: 2, Host: "*"}})
	hops = s.Snapshot()
	if hops[1].Host != "10.0.0.1" {
		t.Errorf("a timeout must not erase the known host, got %q", hops[1].Host)
	}
	if hops[1].Loss < 60 {
		t.Errorf("hop 2 loss = %v, want >= 66.6", hops[1].Loss)
	}
}

func TestSessionCountsZeroRTTReply(t *testing.T) {
	s := NewSession()
	s.Observe(fold(map[int]*hopStat{1: {host: "127.0.0.1"}}, 1))
	s.Observe([]Hop{{Index: 1, Host: "*"}})
	h := s.Snapshot()[0]
	if h.Sent != 2 || h.Recv != 1 || h.Loss != 50 || h.Best != 0 {
		t.Fatalf("expected one 0 ms reply and one timeout, got %+v", h)
	}
}

func TestSessionNeverAnswered(t *testing.T) {
	s := NewSession()
	s.Observe([]Hop{{Index: 1, Host: "*"}, {Index: 2, Host: "*"}})
	hops := s.Snapshot()
	if len(hops) != 2 {
		t.Fatalf("got %d hops, want 2", len(hops))
	}
	for _, h := range hops {
		if h.Host != "*" {
			t.Errorf("hop %d host = %q, want *", h.Index, h.Host)
		}
		if h.Loss != 100 {
			t.Errorf("hop %d loss = %v, want 100", h.Index, h.Loss)
		}
	}
}
