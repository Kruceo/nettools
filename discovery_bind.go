package main

import (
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

// Subnets reports how many /24 networks the given CIDR expands to, so the UI
// can show progress before starting.
func (a *App) Subnets(cidr string) (int, error) {
	subnets, err := netx.Split24(cidr)
	if err != nil {
		return 0, err
	}
	return len(subnets), nil
}

// StartDiscovery launches the ICMP scan. Results stream on "discovery:result",
// progress on "discovery:progress" and completion on "discovery:done".
func (a *App) StartDiscovery(req DiscoveryRequest) error {
	ui := i18n.UITexts(i18n.Parse(req.Lang))
	if strings.TrimSpace(req.Network) == "" {
		return fmt.Errorf("%s", ui.ErrNoNetwork)
	}
	subnets, err := netx.Split24(req.Network)
	if err != nil {
		return err
	}
	ctx, release := a.setRun(&a.discovery)

	go func() {
		defer func() {
			release()
			a.emit("discovery:done")
		}()
		done := 0
		total := len(subnets)
		err := netx.Discover(ctx, netx.DiscoveryConfig{
			Network:   req.Network,
			Workers:   req.Workers,
			PingCount: req.PingCount,
			TimeoutMs: req.TimeoutMs,
		}, func(r netx.DiscoveryResult) {
			done++
			a.emit("discovery:result", r, done, total)
		})
		if err != nil && ctx.Err() == nil {
			a.emit("discovery:error", err.Error())
		}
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
// per-pair summaries on "tcp:summary", progress on "tcp:progress" and
// completion on "tcp:done".
func (a *App) StartTCPPing(req TCPRequest) error {
	ui := i18n.UITexts(i18n.Parse(req.Lang))
	hosts := netx.ParseHosts(req.Hosts)
	if len(hosts) == 0 {
		return fmt.Errorf("%s", ui.ErrNoHosts)
	}
	ports := netx.ParsePorts(req.Ports)
	if len(ports) == 0 {
		return fmt.Errorf("%s", ui.ErrNoPorts)
	}
	ctx, release := a.setRun(&a.tcp)

	go func() {
		defer func() {
			release()
			a.emit("tcp:done")
		}()
		total := len(hosts) * len(ports)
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
