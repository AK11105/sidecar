//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// detach makes cmd outlive this process and the terminal it was started from.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// launchedFromDesktop is only detected on Windows, where a double-click opens
// a console window just for Sidecar.
func launchedFromDesktop() bool { return false }
