// mtr_bind.go wires the MTR tab to the builtin engine.
package main

import (
	"errors"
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
// folds into accumulated per-hop statistics, emitted on "mtr:stats" so the
// table updates live. "mtr:privileges" carries the per-OS permission hint when
// ICMP is not available to the user; "mtr:done" ends the run.
func (a *App) StartMTR(req MTRRequest) error {
	ui := i18n.UITexts(i18n.Parse(req.Lang))
	if strings.TrimSpace(req.Target) == "" {
		return fmt.Errorf("%s", ui.ErrNeedHost)
	}

	ctx, release := a.setRun(&a.mtr)
	go func() {
		rounds := 0
		var runErr error

		opt := mtr.Options{
			Target: req.Target,
			Cycles: req.Rounds,
			MaxHop: req.MaxHop,
			IPv6:   strings.Count(req.Target, ":") > 1,
		}
		err := mtr.TraceLive(ctx, opt,
			func(st mtr.LiveStats) {
				rounds = st.Rounds
				a.emit("mtr:stats", st.Hops, st.Rounds)
			},
			func(line string) { a.emit("mtr:line", line) },
		)
		runErr = err

		// The outcome must be decided before release(): it cancels the context,
		// which would otherwise make every natural completion look cancelled.
		outcome := "done"
		switch {
		case err != nil && errors.Is(err, mtr.ErrNeedPrivileges):
			outcome = "privileges"
		case ctx.Err() != nil:
			outcome = "cancelled"
		}

		defer func() {
			if !release() {
				return // superseded by a newer run: stay silent
			}
			switch outcome {
			case "privileges":
				a.emit("mtr:privileges", runErr.Error())
			case "cancelled":
				a.emit("mtr:cancelled")
			default:
				a.emit("mtr:done", rounds)
			}
		}()
	}()
	return nil
}
