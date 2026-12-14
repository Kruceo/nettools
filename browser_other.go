//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

// openBrowser hands url to the desktop's default handler.
func openBrowser(url string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}
