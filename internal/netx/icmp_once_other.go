//go:build !windows

package netx

import (
	"context"
	"time"
)

func ICMPOnce(ctx context.Context, host string, timeout time.Duration) (bool, float64, error) {
	return icmpOnceProBing(ctx, host, timeout)
}
