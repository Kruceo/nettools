package main

import (
	"fmt"
	"strings"
	"time"

	"nettools/internal/diag"
	"nettools/internal/i18n"
)

// DiagRequest configures a diagnostic run.
type DiagRequest struct {
	Target     string `json:"target"`
	PingCount  int    `json:"pingCount"`
	TCPCount   int    `json:"tcpCount"`
	PortChecks int    `json:"portChecks"`
	TimeoutMs  int    `json:"timeoutMs"`
	Lang       string `json:"lang"`
}

// StartDiagnostic runs the full diagnostic for a target, streaming the report
// on "diag:line", section headers on "diag:section" and the end on "diag:done".
func (a *App) StartDiagnostic(req DiagRequest) error {
	lang := i18n.Parse(req.Lang)
	ui := i18n.UITexts(lang)
	if strings.TrimSpace(req.Target) == "" {
		return fmt.Errorf("%s", ui.ErrNeedTarget)
	}
	target := diag.ParseTarget(req.Target)
	if target.Host == "" {
		return fmt.Errorf(ui.ErrBadTarget, req.Target)
	}

	opt := diag.DefaultOptions()
	opt.Lang = lang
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
