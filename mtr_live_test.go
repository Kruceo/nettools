package main

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"nettools/internal/mtr"
)

// TestTraceLive exercises the real path trace against the host's own network
// stack. It is opt-in (NETTOOLS_LIVE=1) because CI runners ship no traceroute.
func TestTraceLive(t *testing.T) {
	if testing.Short() {
		t.Skip("live trace skipped in -short mode")
	}
	if os.Getenv("NETTOOLS_LIVE") != "1" {
		t.Skip("set NETTOOLS_LIVE=1 to run the live trace test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	lines := 0
	hops, tool, err := mtr.Trace(ctx, mtr.Options{Target: "127.0.0.1", Cycles: 2, MaxHop: 5},
		func(string) { lines++ })
	if err != nil {
		t.Skipf("no trace tool available on this host: %v", err)
	}
	if lines == 0 {
		t.Error("expected raw output lines to stream")
	}
	if len(hops) == 0 {
		t.Fatal("expected at least one hop for 127.0.0.1")
	}
	fmt.Printf("tool=%s hops=%d first=%+v\n", tool, len(hops), hops[0])
	if hops[0].Host != "127.0.0.1" && hops[0].Host != "localhost" && hops[0].Host != "*" {
		t.Errorf("unexpected first hop: %+v", hops[0])
	}
}
