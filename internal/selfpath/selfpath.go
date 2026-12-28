// Package selfpath finds the path to run Sidecar again from: for starting it
// in the background, starting it at login and adding it to the app menu.
//
// That isn't always the running binary. An AppImage runs from a temporary
// mount, and Homebrew and Scoop keep each version in its own folder, which
// goes away on the next update. In those cases the stable path is returned.
package selfpath

import (
	"os"
	"path/filepath"
	"strings"
)

// Exe returns the path to start Sidecar from.
func Exe() (string, error) {
	if p := os.Getenv("APPIMAGE"); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return Stable(exe, exists), nil
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// Stable maps a versioned package-manager path to the one that survives
// updates, when that path exists:
//
//	/opt/homebrew/Cellar/sidecar/0.2.0/bin/sidecar -> /opt/homebrew/opt/sidecar/bin/sidecar
//	C:\Users\me\scoop\apps\sidecar\0.2.0\sidecar.exe -> C:\Users\me\scoop\apps\sidecar\current\sidecar.exe
func Stable(exe string, exists func(string) bool) string {
	slash := filepath.ToSlash(exe)
	if i := strings.Index(slash, "/Cellar/sidecar/"); i >= 0 {
		rest := slash[i+len("/Cellar/sidecar/"):]
		if j := strings.Index(rest, "/"); j >= 0 {
			cand := filepath.FromSlash(slash[:i] + "/opt/sidecar" + rest[j:])
			if exists(cand) {
				return cand
			}
		}
	}
	lower := strings.ToLower(slash)
	if i := strings.Index(lower, "/scoop/apps/sidecar/"); i >= 0 {
		head := slash[:i+len("/scoop/apps/sidecar/")]
		rest := slash[len(head):]
		if j := strings.Index(rest, "/"); j >= 0 && rest[:j] != "current" {
			cand := filepath.FromSlash(head + "current" + rest[j:])
			if exists(cand) {
				return cand
			}
		}
	}
	return exe
}
