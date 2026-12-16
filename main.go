package main

import (
	"context"
	"embed"
	"fmt"
	"os"

	"strings"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"nettools/internal/i18n"
	"nettools/internal/update"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()
	err := wails.Run(&options.App{
		Title:     "Net Tools — TCP Ping, MTR, ICMP Discovery & Diagnostics",
		Width:     1120,
		Height:    780,
		MinWidth:  940,
		MinHeight: 620,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind: []any{
			app,
		},
		Mac: &mac.Options{
			TitleBar: mac.TitleBarHiddenInset(),
		},
		Windows: &windows.Options{
			Theme: windows.SystemDefault,
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro ao iniciar a interface:", err)
		os.Exit(1)
	}
}

// App is the Wails backend bound to the frontend.
type App struct {
	ctx context.Context

	mu        sync.Mutex
	discovery *runToken
	tcp       *runToken
	diagRun   *runToken
	mtr       *runToken

	// emitFn broadcasts an event; tests swap it for a recorder.
	emitFn func(name string, data ...any)

	// checker backs the version label; created on first use.
	checker *update.Checker
}

// runToken tracks one cancellable job.
type runToken struct {
	cancel context.CancelFunc
	// superseded is set when another run takes over the slot. A cancelled run
	// still reports its own end; only a replaced one must stay quiet.
	superseded atomic.Bool
}

// NewApp creates the bound app.
func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	setDevelopmentDockIcon()
	a.ctx = ctx
	a.startUpdateWatch()
}

func (a *App) shutdown(context.Context) {
	a.cancelAll()
}

func (a *App) cancelAll() {
	a.mu.Lock()
	tokens := []*runToken{a.discovery, a.tcp, a.diagRun, a.mtr}
	a.discovery, a.tcp, a.diagRun, a.mtr = nil, nil, nil, nil
	a.mu.Unlock()
	for _, t := range tokens {
		if t != nil {
			t.cancel()
		}
	}
}

// setRun cancels any previous run in the slot and registers the new one. The
// returned release function reports whether this run still owns its slot: a run
// replaced by a newer one reports false and stays quiet, while a cancelled run
// (whose slot was cleared) still reports true so it can emit its terminal event.
func (a *App) setRun(slot **runToken) (context.Context, func() bool) {
	ctx, cancel := context.WithCancel(a.ctx)
	token := &runToken{cancel: cancel}

	a.mu.Lock()
	prev := *slot
	*slot = token
	a.mu.Unlock()
	if prev != nil {
		prev.superseded.Store(true)
		prev.cancel()
	}

	return ctx, func() bool {
		a.mu.Lock()
		if *slot == token {
			*slot = nil
		}
		a.mu.Unlock()
		cancel()
		return !token.superseded.Load()
	}
}

func (a *App) emit(name string, data ...any) {
	if a.emitFn != nil {
		a.emitFn(name, data...)
		return
	}
	wruntime.EventsEmit(a.ctx, name, data...)
}

// Cancel stops whichever job is running.
func (a *App) Cancel() {
	a.cancelAll()
	a.emit("app:cancelled")
}

// SaveCSV asks for a path and writes the given content there. lang picks the
// dialog language; an unknown tag falls back to English.
func (a *App) SaveCSV(defaultName, content, lang string) (string, error) {
	ui := i18n.UITexts(i18n.Parse(lang))
	if defaultName == "" {
		defaultName = "nettools.csv"
	}
	path, err := wruntime.SaveFileDialog(a.ctx, wruntime.SaveDialogOptions{
		Title:           ui.SaveCSVTitle,
		DefaultFilename: defaultName,
		Filters: []wruntime.FileFilter{
			{DisplayName: "CSV", Pattern: "*.csv"},
			{DisplayName: "All files", Pattern: "*.*"},
		},
	})
	if err != nil || path == "" {
		return "", err
	}
	if !strings.HasSuffix(strings.ToLower(path), ".csv") {
		path += ".csv"
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// SaveText asks for a path and writes a plain text report there.
func (a *App) SaveText(defaultName, content, lang string) (string, error) {
	ui := i18n.UITexts(i18n.Parse(lang))
	if defaultName == "" {
		defaultName = "diagnostic.txt"
	}
	path, err := wruntime.SaveFileDialog(a.ctx, wruntime.SaveDialogOptions{
		Title:           ui.SaveTextTitle,
		DefaultFilename: defaultName,
		Filters: []wruntime.FileFilter{
			{DisplayName: "Text", Pattern: "*.txt"},
			{DisplayName: "All files", Pattern: "*.*"},
		},
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// HostInfo reports host details for the UI.
type HostInfo struct {
	OS      string `json:"os"`
	Version string `json:"version"`
	AppName string `json:"app"`
}

// Info returns static host information.
func (a *App) Info() HostInfo {
	return HostInfo{OS: osName(), Version: version, AppName: appName}
}
