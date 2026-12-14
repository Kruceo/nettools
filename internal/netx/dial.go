package netx

import (
	"net"
	"time"
)

// netDialer returns a dialer with the given connect timeout.
func netDialer(timeout time.Duration) *net.Dialer {
	return &net.Dialer{Timeout: timeout}
}
