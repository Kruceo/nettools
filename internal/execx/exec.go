// Package execx wraps os/exec with timeouts and a hidden window on Windows.
package execx

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

// Result is the outcome of a command.
type Result struct {
	Stdout string
	Stderr string
	Code   int   // exit code, -1 when the process could not run
	Err    error // error starting/waiting the process (nil for a non-zero exit)
}

// Output returns stdout, falling back to stderr.
func (r Result) Output() string {
	if r.Stdout != "" {
		return r.Stdout
	}
	return r.Stderr
}

// Run executes name with args, limited by timeout (0 means no extra limit).
// A non-zero exit status is reported through Code, not Err.
func Run(ctx context.Context, timeout time.Duration, name string, args ...string) Result {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, name, args...)
	hide(cmd)

	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb

	err := cmd.Run()
	res := Result{Stdout: out.String(), Stderr: errb.String(), Code: 0}
	if err != nil {
		res.Code = -1
		var exitErr *exec.ExitError
		switch {
		case errors.As(err, &exitErr):
			res.Code = exitErr.ExitCode()
		case ctx.Err() != nil:
			res.Err = ctx.Err()
		default:
			res.Err = err
		}
	}
	return res
}

// Available reports whether name is found in PATH.
func Available(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
