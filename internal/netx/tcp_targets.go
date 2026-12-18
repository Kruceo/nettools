package netx

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
)

// MaxTCPPairs bounds expansion before the frontend starts collecting results.
const MaxTCPPairs = 50000

type TCPTargetError struct {
	Kind string
	Item string
}

func (e *TCPTargetError) Error() string {
	return fmt.Sprintf("TCP target validation: %s %q", e.Kind, e.Item)
}

// ParseTCPTargets accepts address lists and inclusive port ranges. Overlaps
// count only once toward the pair limit.
func ParseTCPTargets(hostText, portText string) ([]string, []int, error) {
	ports, err := ParsePorts(portText)
	if err != nil {
		return nil, nil, err
	}
	if len(ports) == 0 {
		return nil, nil, &TCPTargetError{Kind: "noPorts"}
	}
	hosts, err := parseHosts(hostText, MaxTCPPairs/len(ports))
	if err != nil {
		return nil, nil, err
	}
	if len(hosts) == 0 {
		return nil, nil, &TCPTargetError{Kind: "noHosts"}
	}
	return hosts, ports, nil
}

// ParsePorts returns sorted unique ports, rejecting any invalid item.
func ParsePorts(text string) ([]int, error) {
	var seen [65536]bool
	for _, item := range strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == ';' || r == '|' || unicode.IsSpace(r)
	}) {
		first, last, ranged := strings.Cut(item, "-")
		if !ranged {
			last = first
		}
		lo, loErr := strconv.ParseUint(first, 10, 16)
		hi, hiErr := strconv.ParseUint(last, 10, 16)
		if loErr != nil || hiErr != nil || lo == 0 || lo > hi {
			return nil, &TCPTargetError{Kind: "badPort", Item: item}
		}
		for port := lo; port <= hi; port++ {
			seen[port] = true
		}
	}
	var ports []int
	for port, present := range seen {
		if present {
			ports = append(ports, port)
		}
	}
	return ports, nil
}

func parseHosts(text string, limit int) ([]string, error) {
	items := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == ';' || unicode.IsSpace(r)
	})
	var hosts []string
	seen := make(map[string]bool)
	add := func(host string) bool {
		if seen[host] {
			return true
		}
		if len(hosts) == limit {
			return false
		}
		seen[host] = true
		hosts = append(hosts, host)
		return true
	}
	tooMany := &TCPTargetError{Kind: "tooManyPairs"}
	prefixes := make(map[netip.Prefix]bool)
	for _, item := range items {
		if !strings.Contains(item, "/") {
			host := strings.TrimSuffix(strings.TrimPrefix(item, "["), "]")
			if addr, err := netip.ParseAddr(host); err == nil {
				item = addr.String()
			}
			if !add(item) {
				return nil, tooMany
			}
			continue
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			return nil, &TCPTargetError{Kind: "badCIDR", Item: item}
		}
		prefix = prefix.Masked()
		if prefixes[prefix] {
			continue
		}
		prefixes[prefix] = true
		hostBits := prefix.Addr().BitLen() - prefix.Bits()
		if hostBits >= 16 || 1<<hostBits > limit {
			return nil, tooMany
		}
		for addr := prefix.Addr(); prefix.Contains(addr); addr = addr.Next() {
			if !add(addr.String()) {
				return nil, tooMany
			}
		}
	}
	return hosts, nil
}
