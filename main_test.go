package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"nettools/internal/mtr"
)

// recorder collects the events a run emits.
type recorder struct {
	mu     sync.Mutex
	events []string
}

func (r *recorder) emit(name string, _ ...any) {
	r.mu.Lock()
	r.events = append(r.events, name)
	r.mu.Unlock()
}

// has reports whether the run emitted name, waiting up to d for it.
func (r *recorder) has(name string, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		for _, e := range r.events {
			if e == name {
				r.mu.Unlock()
				return true
			}
		}
		r.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func (r *recorder) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.events...)
}

func newTestApp() (*App, *recorder) {
	rec := &recorder{}
	app := &App{emitFn: rec.emit}
	app.startup(context.Background())
	return app, rec
}

// icmpAllowed reports whether this host can open the raw ICMP socket the MTR
// engine needs; the emit-contract tests only make sense when it can.
func icmpAllowed() bool {
	return mtr.EngineAvailable()
}

// Stop after Start must end the run with "mtr:cancelled"; otherwise the UI
// sits on "Stopping…" forever.
func TestMTRStopEmitsCancelled(t *testing.T) {
	if !icmpAllowed() {
		t.Skipf("no ICMP privileges on this host: %s", mtr.PrivilegeHint())
	}
	app, rec := newTestApp()

	if err := app.StartMTR(MTRRequest{Target: "127.0.0.1", Rounds: 0, MaxHop: 3}); err != nil {
		t.Fatalf("StartMTR: %v", err)
	}
	// Let it get going, then hit Stop.
	time.Sleep(150 * time.Millisecond)
	app.Cancel()

	if !rec.has("mtr:cancelled", 10*time.Second) {
		t.Fatalf("expected mtr:cancelled after Cancel, got %v", rec.list())
	}
}

// Starting a new session must silence the previous one: the old run may not
// emit a terminal event that would stop the new one's UI.
func TestMTRRestartSilencesPrevious(t *testing.T) {
	if !icmpAllowed() {
		t.Skipf("no ICMP privileges on this host: %s", mtr.PrivilegeHint())
	}
	app, rec := newTestApp()

	if err := app.StartMTR(MTRRequest{Target: "127.0.0.1", Rounds: 0, MaxHop: 3}); err != nil {
		t.Fatalf("first StartMTR: %v", err)
	}
	time.Sleep(100 * time.Millisecond)

	if err := app.StartMTR(MTRRequest{Target: "127.0.0.1", Rounds: 0, MaxHop: 3}); err != nil {
		t.Fatalf("second StartMTR: %v", err)
	}
	time.Sleep(300 * time.Millisecond)

	if rec.has("mtr:cancelled", 0) || rec.has("mtr:done", 0) {
		t.Errorf("superseded run must stay silent, got %v", rec.list())
	}

	rec.mu.Lock()
	rec.events = nil
	rec.mu.Unlock()

	app.Cancel()
	if !rec.has("mtr:cancelled", 10*time.Second) {
		t.Errorf("the current run must still report cancellation, got %v", rec.list())
	}
}

// Without ICMP privileges the run must end with mtr:privileges (never a hang
// or a silent stop), so the UI can show the fix.
func TestMTRWithoutPrivilegesEmitsHint(t *testing.T) {
	if icmpAllowed() {
		t.Skip("host has ICMP privileges; the hint path is not reachable here")
	}
	app, rec := newTestApp()

	if err := app.StartMTR(MTRRequest{Target: "127.0.0.1", Rounds: 1, MaxHop: 3}); err != nil {
		t.Fatalf("StartMTR: %v", err)
	}
	if !rec.has("mtr:privileges", 10*time.Second) {
		t.Fatalf("expected mtr:privileges, got %v", rec.list())
	}
}

// Cancel with nothing running is harmless and still acks.
func TestCancelIdle(t *testing.T) {
	app, rec := newTestApp()
	app.Cancel()
	if !rec.has("app:cancelled", time.Second) {
		t.Errorf("Cancel should emit app:cancelled, got %v", rec.list())
	}
}
