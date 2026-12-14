//go:build windows

package execx

import (
	"os/exec"
	"syscall"
)

// hide keeps helper processes (ping, tracert, ipconfig) from flashing a console.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
