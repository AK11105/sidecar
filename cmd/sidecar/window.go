package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// windowApp finds Sidecar's desktop window, which the installers put next to
// this command: sidecar-app beside it on Windows and Linux, and Sidecar.app
// on macOS, whether this command is inside it or in Applications. It returns "" when there is none, as with the plain archives.
func windowApp() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	dir := filepath.Dir(exe)
	if runtime.GOOS == "darwin" {
		// Inside Sidecar.app the command is Contents/Resources/bin/sidecar.
		if app := filepath.Clean(filepath.Join(dir, "..", "..", "..")); strings.HasSuffix(app, ".app") {
			if hasWindow(app) {
				return app
			}
		}
		home, _ := os.UserHomeDir()
		for _, app := range []string{"/Applications/Sidecar.app", filepath.Join(home, "Applications", "Sidecar.app")} {
			if hasWindow(app) {
				return app
			}
		}
		return ""
	}
	name := "sidecar-app"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if p := filepath.Join(dir, name); isFile(p) {
		return p
	}
	return ""
}

// hasWindow says whether a Sidecar.app opens the window. Older ones held a
// script that opened the browser instead.
func hasWindow(app string) bool {
	f, err := os.Open(filepath.Join(app, "Contents", "MacOS", "Sidecar"))
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 2)
	if _, err := f.Read(head); err != nil {
		return false
	}
	return string(head) != "#!"
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// openWindow opens Sidecar's window, or shows the one already open.
func openWindow(app string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", app).Run()
	}
	cmd := exec.Command(app)
	if ai := os.Getenv("APPIMAGE"); ai != "" {
		// Started through the AppImage, so the window keeps it mounted
		// after this command ends.
		cmd = exec.Command(ai, "window")
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	// The window keeps running. One that ends at once couldn't open, as
	// with no display, or no WebKitGTK on Linux.
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			return nil // it showed a window that was already open
		}
		return errors.New("the Sidecar window couldn't open")
	case <-time.After(3 * time.Second):
		cmd.Process.Release()
		return nil
	}
}
