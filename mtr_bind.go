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
	Rounds int    `json:"rounds"` // 0 means keep tracing until cancelled
	MaxHop int    `json:"maxHop"`
	Lang   string `json:"lang"`
}

// StartMTR traces the path to the target in a loop, WinMTR style: every round
// folds into accumulated per-hop statistics, emitted on "mtr:stats" so the table
// updates live. Raw tool output streams on "mtr:line"; "mtr:done" ends the run.
func (a *App) StartMTR(req MTRRequest) error {
	ui := i18n.UITexts(i18n.Parse(req.Lang))
	if strings.TrimSpace(req.Target) == "" {
		return fmt.Errorf("%s", ui.ErrNeedHost)
	}

	ctx, release := a.setRun(&a.mtr)
	go func() {
		rounds := 0
		var tool string
		defer func() {
			if !release() {
				return // superseded by a newer run: stay silent
			}
			if ctx.Err() != nil {
				a.emit("mtr:cancelled")
				return
			}
			a.emit("mtr:done", rounds, tool)
		}()

		opt := mtr.Options{
			Target: req.Target,
			Cycles: req.Rounds,
			MaxHop: req.MaxHop,
			IPv6:   strings.Count(req.Target, ":") > 1,
		}
		err := mtr.TraceLive(ctx, opt,
			func(st mtr.LiveStats) {
				rounds = st.Rounds
				tool = st.Tool
				a.emit("mtr:stats", st.Hops, st.Rounds)
			},
			func(line string) { a.emit("mtr:line", line) },
		)
		if err != nil && ctx.Err() == nil {
			a.emit("mtr:error", err.Error())
		}
	}()
	return nil
}
