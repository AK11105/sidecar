// Command Sidecar is the desktop window for Sidecar. It starts the Sidecar
// gateway in the background if it isn't running, then shows the app in a
// window of its own, using the system's web view: WebView2 on Windows,
// WKWebView on macOS and WebKitGTK on Linux. Nothing here talks to a
// provider; the window only shows the app that the gateway serves on
// 127.0.0.1.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// cli finds the sidecar command that came with this window: next to it,
// in Resources/bin inside Sidecar.app, then on PATH.
func cli() string {
	name := "sidecar"
	if runtime.GOOS == "windows" {
		name = "sidecar.exe"
	}
	if exe, err := os.Executable(); err == nil {
		exe, _ = filepath.EvalSymlinks(exe)
		dir := filepath.Dir(exe)
		for _, p := range []string{filepath.Join(dir, name), filepath.Join(dir, "..", "Resources", "bin", name)} {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return name
}

func appURL() (string, error) {
	cmd := exec.Command(cli(), "app", "--print-url")
	hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("couldn't start Sidecar: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func main() {
	url, err := appURL()
	if err != nil {
		fail(err)
		os.Exit(1)
	}
	if err := show(url); err != nil {
		fail(err)
		os.Exit(1)
	}
}
