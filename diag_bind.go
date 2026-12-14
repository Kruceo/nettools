package main

import (
	"fmt"
	"strings"
	"time"

	"nettools/internal/diag"
)

// DiagRequest configures a diagnostic run.
type DiagRequest struct {
	Target     string `json:"target"`
	PingCount  int    `json:"pingCount"`
	TCPCount   int    `json:"tcpCount"`
	PortChecks int    `json:"portChecks"`
	TimeoutMs  int    `json:"timeoutMs"`
}

// StartDiagnostic runs the full diagnostic for a target, streaming the report
// on "diag:line", section headers on "diag:section" and the end on "diag:done".
func (a *App) StartDiagnostic(req DiagRequest) error {
	if strings.TrimSpace(req.Target) == "" {
		return fmt.Errorf("informe um domínio, IP ou host:porta")
	}
	target := diag.ParseTarget(req.Target)
	if target.Host == "" {
		return fmt.Errorf("alvo inválido: %q", req.Target)
	}

	opt := diag.DefaultOptions()
	if req.PingCount > 0 {
		opt.PingCount = req.PingCount
	}
	if req.TCPCount > 0 {
		opt.TCPCount = req.TCPCount
	}
	if req.PortChecks > 0 {
		opt.PortChecks = req.PortChecks
	}
	if req.TimeoutMs > 0 {
		opt.Timeout = time.Duration(req.TimeoutMs) * time.Millisecond
	}

	ctx, release := a.setRun(&a.diagRun)
	go func() {
		defer func() {
			release()
			a.emit("diag:done")
		}()
		diag.Run(ctx, &eventReporter{app: a}, target, opt)
	}()
	return nil
}

// eventReporter forwards diagnostic output to the frontend.
type eventReporter struct{ app *App }

func (r *eventReporter) Section(title string) { r.app.emit("diag:section", title) }
func (r *eventReporter) Line(text string)     { r.app.emit("diag:line", text) }
