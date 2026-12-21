package main

import (
	"errors"
	"fmt"
	"strings"

	"nettools/internal/i18n"
	"nettools/internal/netx"
)

// DiscoveryRequest is what the frontend sends for a scan.
type DiscoveryRequest struct {
	Network   string `json:"network"`
	Workers   int    `json:"workers"`
	PingCount int    `json:"pingCount"`
	TimeoutMs int    `json:"timeoutMs"`
	Lang      string `json:"lang"`
}

// DiscoveryHostCount returns the total number of addresses to probe.
func (a *App) DiscoveryHostCount(cidr string) (uint64, error) {
	return netx.DiscoveryHostCount(cidr)
}

// StartDiscovery launches the ICMP scan. Results stream on "discovery:result",
// progress on "discovery:progress" and completion on "discovery:done".
func (a *App) StartDiscovery(req DiscoveryRequest) error {
	ui := i18n.UITexts(i18n.Parse(req.Lang))
	if strings.TrimSpace(req.Network) == "" {
		return fmt.Errorf("%s", ui.ErrNoNetwork)
	}
	total, err := a.DiscoveryHostCount(req.Network)
	if err != nil {
		return err
	}
	ctx, release := a.setRun(&a.discovery)

	go func() {
		var done uint64
		err := netx.Discover(ctx, netx.DiscoveryConfig{
			Network:   req.Network,
			Workers:   req.Workers,
			PingCount: req.PingCount,
			TimeoutMs: req.TimeoutMs,
		}, func(r netx.DiscoveryResult) {
			done++
			a.emit("discovery:result", r, done, total)
		})
		// Outcome before release(): release() cancels the context and would
		// turn a natural end into a fake cancellation.
		outcome := "done"
		switch {
		case err != nil && errors.Is(err, netx.ErrNeedPrivileges):
			outcome = "privileges"
		case ctx.Err() != nil:
			outcome = "cancelled"
		case err != nil:
			outcome = "error"
		}
		msg := ""
		if err != nil {
			msg = err.Error()
		}

		defer func() {
			if !release() {
				return
			}
			switch outcome {
			case "privileges":
				a.emit("discovery:privileges", msg)
			case "cancelled":
				a.emit("discovery:cancelled")
			case "error":
				a.emit("discovery:error", msg)
			default:
				a.emit("discovery:done")
			}
		}()
	}()
	return nil
}

// TCPRequest is what the frontend sends for a TCP ping run.
type TCPRequest struct {
	Hosts      string `json:"hosts"`
	Ports      string `json:"ports"`
	Count      int    `json:"count"`
	IntervalMs int    `json:"intervalMs"`
	TimeoutMs  int    `json:"timeoutMs"`
	Workers    int    `json:"workers"`
	Lang       string `json:"lang"`
}

// StartTCPPing launches the TCP ping. Attempts stream on "tcp:attempt",
// live per-pair totals on "tcp:update", final per-pair summaries on
// "tcp:summary", progress on "tcp:progress" and completion on "tcp:done".
func (a *App) StartTCPPing(req TCPRequest) error {
	ui := i18n.UITexts(i18n.Parse(req.Lang))
	hosts, ports, err := netx.ParseTCPTargets(req.Hosts, req.Ports)
	if err != nil {
		if target, ok := err.(*netx.TCPTargetError); ok {
			switch target.Kind {
			case "noHosts":
				return fmt.Errorf("%s", ui.ErrNoHosts)
			case "noPorts":
				return fmt.Errorf("%s", ui.ErrNoPorts)
			case "badCIDR":
				return fmt.Errorf(ui.ErrBadCIDR, target.Item)
			case "badPort":
				return fmt.Errorf(ui.ErrBadPort, target.Item)
			case "tooManyPairs":
				return fmt.Errorf(ui.ErrTooManyPairs, netx.MaxTCPPairs)
			}
		}
		return err
	}
	ctx, release := a.setRun(&a.tcp)

	go func() {
		defer func() {
			release()
			a.emit("tcp:done")
		}()
		total := len(hosts) * len(ports)
		a.emit("tcp:started")
		err := netx.TCPPing(ctx, netx.TCPConfig{
			Hosts:    hosts,
			Ports:    ports,
			Count:    req.Count,
			Interval: req.IntervalMs,
			Timeout:  req.TimeoutMs,
			Workers:  req.Workers,
		}, func(at netx.Attempt) {
			a.emit("tcp:attempt", at)
		}, func(s netx.Summary) {
			a.emit("tcp:update", s)
		}, func(s netx.Summary) {
			a.emit("tcp:summary", s)
		}, func(done int) {
			a.emit("tcp:progress", done, total)
		})
		if err != nil && ctx.Err() == nil {
			a.emit("tcp:error", err.Error())
		}
	}()
	return nil
}
