// Package execx wraps os/exec with timeouts and a hidden window on Windows.
package execx

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"sync"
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

// Stream runs name with args and calls onLine for every output line as it
// arrives (stdout and stderr merged). The returned Result carries the exit
// code and the accumulated output. onLine may be nil.
func Stream(ctx context.Context, timeout time.Duration, onLine func(string), name string, args ...string) Result {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, name, args...)
	hide(cmd)

	// stdout and stderr both go to the pipe: some tools (BSD traceroute, for
	// instance) write their entire report to stderr.
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	var (
		mu  sync.Mutex
		buf bytes.Buffer
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			line := sc.Text()
			mu.Lock()
			buf.WriteString(line)
			buf.WriteByte('\n')
			mu.Unlock()
			if onLine != nil {
				onLine(line)
			}
		}
	}()

	err := cmd.Run()
	_ = pw.Close()
	<-done

	mu.Lock()
	out := buf.String()
	mu.Unlock()

	res := Result{Stdout: out, Code: 0}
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
