package main

import (
	"context"
	"strconv"
	"strings"
	"time"

	"nettools/internal/update"
)

// newUpdateChecker builds the checker from the build-time configuration.
func newUpdateChecker() *update.Checker {
	return update.NewChecker(updatesAPI, version, newVersionURL)
}

// VersionStatus reports the running version and whether a newer release exists.
// The UI polls this; answers are cached, so polling is cheap.
func (a *App) VersionStatus(force bool) update.Status {
	if a.checker == nil {
		a.checker = newUpdateChecker()
	}
	return a.checker.Check(a.ctx, force)
}

// OpenRelease opens the given URL in the user's browser. Only release-style URLs
// from the configured template (or the API's own pages) are accepted.
func (a *App) OpenRelease(url string) error {
	if !allowedReleaseURL(url) {
		return errBlockedURL
	}
	return openBrowser(url)
}

var errBlockedURL = errBlockedURLType("blocked URL")

type errBlockedURLType string

func (e errBlockedURLType) Error() string {
	return "blocked URL: only http(s) links from the configured release source are opened"
}

// allowedReleaseURL keeps the shell/browser handoff limited to http(s) and to
// hosts that plausibly belong to the release source, so a tampered UI cannot
// make the app open arbitrary handlers.
func allowedReleaseURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "https://") && !strings.HasPrefix(raw, "http://") {
		return false
	}
	host := hostOf(raw)
	if host == "" {
		return false
	}
	// Derive allowed hosts from the configured links: anything they point at.
	allowed := map[string]bool{}
	for _, u := range []string{updatesAPI, newVersionURL, "https://github.com/"} {
		if h := hostOf(u); h != "" {
			allowed[h] = true
		}
	}
	// The GitHub API host differs from the web host; both are legitimate.
	if allowed["api.github.com"] {
		allowed["github.com"] = true
	}
	return allowed[host]
}

func hostOf(raw string) string {
	s := strings.TrimPrefix(strings.TrimPrefix(raw, "https://"), "http://")
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	return strings.ToLower(s)
}

// checkInterval reads updateCheckMinutes, tolerating a bad value.
func checkInterval() time.Duration {
	mins, err := strconv.Atoi(strings.TrimSpace(updateCheckMinutes))
	if err != nil || mins <= 0 {
		return 0
	}
	return time.Duration(mins) * time.Minute
}

// startUpdateWatch re-checks for a new version periodically and pushes the
// result on "update:status", so the title-bar label lights up without polling
// from the frontend.
func (a *App) startUpdateWatch() {
	interval := checkInterval()
	if interval <= 0 {
		return
	}
	go func() {
		for {
			st := a.VersionStatus(false)
			a.emit("update:status", st)
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(interval):
			}
		}
	}()
}

// stopUpdateWatch is a reminder: the watcher exits with the app's context.
func stopUpdateWatch(context.Context) {}
