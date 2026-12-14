package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()
	err := wails.Run(&options.App{
		Title:     "Net Tools — TCP Ping, Discovery ICMP & Diagnóstico",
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
}

// runToken tracks one cancellable job.
type runToken struct{ cancel context.CancelFunc }

// NewApp creates the bound app.
func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) shutdown(context.Context) {
	a.cancelAll()
}

func (a *App) cancelAll() {
	a.mu.Lock()
	tokens := []*runToken{a.discovery, a.tcp, a.diagRun}
	a.discovery, a.tcp, a.diagRun = nil, nil, nil
	a.mu.Unlock()
	for _, t := range tokens {
		if t != nil {
			t.cancel()
		}
	}
}

// setRun cancels any previous run in the slot and registers the new one. The
// returned release function clears the slot only while it still owns it.
func (a *App) setRun(slot **runToken) (context.Context, func()) {
	ctx, cancel := context.WithCancel(a.ctx)
	token := &runToken{cancel: cancel}

	a.mu.Lock()
	prev := *slot
	*slot = token
	a.mu.Unlock()
	if prev != nil {
		prev.cancel()
	}

	return ctx, func() {
		a.mu.Lock()
		if *slot == token {
			*slot = nil
		}
		a.mu.Unlock()
		cancel()
	}
}

func (a *App) emit(name string, data ...any) {
	wruntime.EventsEmit(a.ctx, name, data...)
}

// Cancel stops whichever job is running.
func (a *App) Cancel() {
	a.cancelAll()
	a.emit("app:cancelled")
}

// SaveCSV asks for a path and writes the given content there.
func (a *App) SaveCSV(defaultName, content string) (string, error) {
	if defaultName == "" {
		defaultName = "nettools.csv"
	}
	path, err := wruntime.SaveFileDialog(a.ctx, wruntime.SaveDialogOptions{
		Title:           "Salvar CSV",
		DefaultFilename: defaultName,
		Filters: []wruntime.FileFilter{
			{DisplayName: "CSV", Pattern: "*.csv"},
			{DisplayName: "Todos os arquivos", Pattern: "*.*"},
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
func (a *App) SaveText(defaultName, content string) (string, error) {
	if defaultName == "" {
		defaultName = "diagnostico.txt"
	}
	path, err := wruntime.SaveFileDialog(a.ctx, wruntime.SaveDialogOptions{
		Title:           "Salvar relatório",
		DefaultFilename: defaultName,
		Filters: []wruntime.FileFilter{
			{DisplayName: "Texto", Pattern: "*.txt"},
			{DisplayName: "Todos os arquivos", Pattern: "*.*"},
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

// HostInfo reports basic machine details for the header.
type HostInfo struct {
	CPU       string `json:"cpu"`
	OS        string `json:"os"`
	GoVersion string `json:"go"`
}

// Info returns static build/host information.
func (a *App) Info() HostInfo {
	return HostInfo{
		CPU:       runtime.GOARCH,
		OS:        osName(),
		GoVersion: runtime.Version(),
	}
}
