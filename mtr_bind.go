package main

import (
	"fmt"
	"strings"

	"nettools/internal/i18n"
	"nettools/internal/mtr"
)

// MTRRequest configures a trace from the UI.
type MTRRequest struct {
	Target string `json:"target"`
	Cycles int    `json:"cycles"`
	MaxHop int    `json:"maxHop"`
	Lang   string `json:"lang"`
}

// StartMTR traces the path to the target. Raw output streams on "mtr:line",
// the parsed hop table on "mtr:done" and failures on "mtr:error".
func (a *App) StartMTR(req MTRRequest) error {
	ui := i18n.UITexts(i18n.Parse(req.Lang))
	if strings.TrimSpace(req.Target) == "" {
		return fmt.Errorf("%s", ui.ErrNeedHost)
	}

	ctx, release := a.setRun(&a.mtr)
	go func() {
		var hops []mtr.Hop
		var tool string
		defer func() {
			release()
			a.emit("mtr:done", hops, tool)
		}()

		opt := mtr.Options{
			Target: req.Target,
			Cycles: req.Cycles,
			MaxHop: req.MaxHop,
			IPv6:   strings.Count(req.Target, ":") > 1,
		}
		var err error
		hops, tool, err = mtr.Trace(ctx, opt, func(line string) {
			a.emit("mtr:line", line)
		})
		if err != nil && ctx.Err() == nil {
			a.emit("mtr:error", err.Error())
			hops = nil
		}
	}()
	return nil
}
