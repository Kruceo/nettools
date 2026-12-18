package mtr

import (
	"context"
	"testing"
	"time"
)

func TestWindowsICMPLoopback(t *testing.T) {
	liveEnabled(t)
	for _, target := range []string{"127.0.0.1", "::1"} {
		t.Run(target, func(t *testing.T) {
			hops, err := traceRound(context.Background(), Options{Target: target, IPv6: target == "::1", MaxHop: 1, Timeout: time.Second})
			if err != nil {
				t.Fatal(err)
			}
			if len(hops) != 1 || hops[0].Host != target || hops[0].Recv != 1 {
				t.Fatalf("expected a reply from %s, got %+v", target, hops)
			}
		})
	}
}
