// Command sidecar-app is Sidecar's desktop window. It starts the Sidecar
// gateway in the background if it isn't running, then shows the app in a
// window of its own, using the system's web view: WebView2 on Windows,
// WKWebView on macOS and WebKitGTK on Linux. A tray icon (the menu bar on
// macOS) keeps Sidecar a click away after the window is closed.
//
// Nothing here talks to a provider. The window shows the app that the
// gateway serves on 127.0.0.1, and the same app stays reachable in a browser
// and through the sidecar command.
package main

import (
	"embed"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

//go:embed icons
var icons embed.FS

func icon(name string) []byte {
	b, _ := icons.ReadFile("icons/" + name)
	return b
}

// appAddress is the app's address with the token in its fragment, set once
// the gateway is running.
var appAddress string

func main() {
	// A second launch, from the Start menu or the dock, shows the window that
	// is already open rather than opening another.
	if askRunningToShow() {
		return
	}
	setLoginPath()
	addr, err := startGateway()
	if err != nil {
		fail(err)
		os.Exit(1)
	}
	appAddress = addr
	stop := listenForLaunches(func() { showWindow() })
	defer stop()
	if err := runWindow(addr); err != nil {
		// No web view to show a window with: the browser still works.
		fail(err)
		openInBrowser()
	}
}

// cli finds the sidecar command that came with this window: next to it, in
// Resources/bin inside Sidecar.app, then on PATH.
func cli() string {
	name := "sidecar"
	if runtime.GOOS == "windows" {
		name = "sidecar.exe"
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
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

func runCLI(args ...string) ([]byte, error) {
	cmd := exec.Command(cli(), args...)
	hideConsole(cmd)
	out, err := cmd.Output()
	if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
		return out, fmt.Errorf("%s", strings.TrimSpace(string(ee.Stderr)))
	}
	return out, err
}

func startGateway() (string, error) {
	out, err := runCLI("app", "--print-url")
	if err != nil {
		return "", fmt.Errorf("Sidecar couldn't start: %w", err)
	}
	addr := strings.TrimSpace(string(out))
	if u, err := url.Parse(addr); err != nil || !isLocal(u) {
		return "", fmt.Errorf("Sidecar gave an unexpected address: %q", addr)
	}
	return addr, nil
}

// isLocal says whether an address is the app's own, served on this computer.
func isLocal(u *url.URL) bool {
	h := u.Hostname()
	return u.Scheme == "http" && (h == "127.0.0.1" || h == "localhost" || h == "::1")
}

// openExternal opens a web link from the app, like the docs, in the browser.
func openExternal(link string) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return
	}
	openURL(u.String())
}

func openInBrowser() {
	if appAddress != "" {
		openURL(appAddress)
	}
}

var quitOnce sync.Once

// quitAll stops Sidecar in the background and closes the window, so that
// Quit means quit, as in any other app.
func quitAll() {
	quitOnce.Do(func() {
		runCLI("stop")
		forgetLaunches()
		quitWindow()
	})
}
