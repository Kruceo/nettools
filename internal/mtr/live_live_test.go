package mtr

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"
)

// liveEnabled gates the tests that probe the real network stack: CI runners
// ship no ICMP privileges for the test user, so this is an opt-in check.
func liveEnabled(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("live trace skipped in -short mode")
	}
	if os.Getenv("NETTOOLS_LIVE") != "1" {
		t.Skip("set NETTOOLS_LIVE=1 to run the live trace tests")
	}
	if !engineAvailable() {
		t.Skipf("no ICMP privileges on this host (%s): %s", runtime.GOOS, privilegeHint())
	}
}

// TestTraceLiveLive runs a few short rounds against the host itself, so the
// session accumulation is exercised against the builtin engine.
func TestTraceLiveLive(t *testing.T) {
	liveEnabled(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var (
		updates int
		last    LiveStats
	)
	err := TraceLive(ctx, Options{Target: "127.0.0.1", Cycles: 3, MaxHop: 5, Interval: 100 * time.Millisecond},
		func(st LiveStats) { updates++; last = st },
		nil,
	)
	if err != nil {
		t.Fatalf("TraceLive: %v", err)
	}
	if updates != 3 {
		t.Errorf("got %d updates, want 3", updates)
	}
	if last.Rounds != 3 {
		t.Errorf("rounds = %d, want 3", last.Rounds)
	}
	if len(last.Hops) == 0 {
		t.Fatal("expected hops")
	}
	h := last.Hops[0]
	if h.Sent != 3 {
		t.Errorf("hop 1 sent = %d, want 3", h.Sent)
	}
	if h.Recv == 0 {
		t.Errorf("hop 1 should have answered at least once: %+v", h)
	}
	t.Logf("tool=%s hop1=%+v", last.Tool, h)
}

// TestTraceLiveCancellable checks that a stopped session returns promptly and
// reports the rounds it managed to complete.
func TestTraceLiveCancellable(t *testing.T) {
	liveEnabled(t)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	rounds := 0
	go func() {
		done <- TraceLive(ctx, Options{Target: "127.0.0.1", Cycles: 0, MaxHop: 3, Interval: 50 * time.Millisecond},
			func(st LiveStats) { rounds = st.Rounds },
			nil,
		)
	}()

	time.Sleep(700 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("cancelled run returned %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("TraceLive did not return after cancellation")
	}
	if rounds < 1 {
		t.Errorf("expected at least one round before cancelling, got %d", rounds)
	}
	t.Logf("rounds before cancel: %d", rounds)
}
