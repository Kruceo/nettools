//go:build windows

package main

import (
	"context"
	"syscall"
	"time"
	"unsafe"

	"nettools/internal/execx"
)

// openBrowser uses ShellExecuteW so any registered handler works, falling back
// to `cmd /c start` if the shell call fails.
func openBrowser(url string) error {
	if err := shellExecute(url); err == nil {
		return nil
	}
	// The empty title argument matters: start treats the first quoted argument
	// as the window title.
	res := execx.Run(context.Background(), 10*time.Second, "cmd", "/c", "start", "", url)
	if res.Err != nil {
		return res.Err
	}
	return nil
}

// shellExecute calls ShellExecuteW(NULL, "open", url, NULL, NULL, SW_SHOWNORMAL).
func shellExecute(url string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	target, _ := syscall.UTF16PtrFromString(url)

	shell32 := syscall.NewLazyDLL("shell32.dll")
	proc := shell32.NewProc("ShellExecuteW")

	// A return value <= 32 means failure.
	ret, _, callErr := proc.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(target)),
		0,
		0,
		uintptr(1), // SW_SHOWNORMAL
	)
	if ret <= 32 {
		return callErr
	}
	return nil
}
