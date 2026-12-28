// Package shortcut adds Sidecar to the system's app list, so the app opens
// with a click: a Start menu shortcut on Windows, an app in ~/Applications
// on macOS, and a desktop entry on Linux. Nothing needs administrator rights.
package shortcut

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed icons/sidecar.ico
var icoFile []byte

//go:embed icons/Sidecar.icns
var icnsFile []byte

//go:embed icons/sidecar.png
var pngFile []byte

// Paths returns the files Install writes on this OS.
func Paths() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	switch runtime.GOOS {
	case "windows":
		return []string{startMenuLink(), iconDir("sidecar.ico")}, nil
	case "darwin":
		return []string{filepath.Join(home, "Applications", "Sidecar.app")}, nil
	default:
		return []string{
			filepath.Join(dataHome(home), "applications", "sidecar.desktop"),
			filepath.Join(dataHome(home), "icons", "hicolor", "256x256", "apps", "sidecar.png"),
		}, nil
	}
}

// Install adds the shortcut for the sidecar binary at exe. It returns where.
func Install(exe string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		ico := iconDir("sidecar.ico")
		if err := write(ico, icoFile, 0o644); err != nil {
			return "", err
		}
		link := startMenuLink()
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			return "", err
		}
		q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
		script := fmt.Sprintf(`$s=(New-Object -ComObject WScript.Shell).CreateShortcut(%s);$s.TargetPath=%s;$s.Arguments='app';$s.IconLocation=%s;$s.WindowStyle=7;$s.Description='Open the Sidecar app';$s.Save()`,
			q(link), q(exe), q(ico))
		if out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput(); err != nil {
			return "", fmt.Errorf("couldn't make the Start menu shortcut: %v: %s", err, strings.TrimSpace(string(out)))
		}
		return "the Start menu", nil
	case "darwin":
		app := filepath.Join(home, "Applications", "Sidecar.app")
		launcher := "#!/bin/zsh -l\n# Opens the Sidecar app. A login shell, so Sidecar finds node and the CLIs on your PATH.\nexec " + shellQuote(exe) + " app\n"
		files := []struct {
			path string
			data []byte
			mode os.FileMode
		}{
			{filepath.Join(app, "Contents", "Info.plist"), []byte(infoPlist), 0o644},
			{filepath.Join(app, "Contents", "MacOS", "Sidecar"), []byte(launcher), 0o755},
			{filepath.Join(app, "Contents", "Resources", "Sidecar.icns"), icnsFile, 0o644},
		}
		for _, f := range files {
			if err := write(f.path, f.data, f.mode); err != nil {
				return "", err
			}
		}
		return app, nil
	default:
		icon := filepath.Join(dataHome(home), "icons", "hicolor", "256x256", "apps", "sidecar.png")
		if err := write(icon, pngFile, 0o644); err != nil {
			return "", err
		}
		desktop := "[Desktop Entry]\nType=Application\nName=Sidecar\nComment=Use your AI plans from your own code\nExec=" + desktopQuote(exe) + " app\nIcon=" + icon + "\nTerminal=false\nCategories=Development;Utility;\n"
		file := filepath.Join(dataHome(home), "applications", "sidecar.desktop")
		if err := write(file, []byte(desktop), 0o644); err != nil {
			return "", err
		}
		return "your apps menu", nil
	}
}

// Remove deletes what Install added.
func Remove() error {
	ps, err := Paths()
	if err != nil {
		return err
	}
	for _, p := range ps {
		if err := os.RemoveAll(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

const infoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Sidecar</string>
  <key>CFBundleDisplayName</key><string>Sidecar</string>
  <key>CFBundleIdentifier</key><string>dev.sidecar.app</string>
  <key>CFBundleExecutable</key><string>Sidecar</string>
  <key>CFBundleIconFile</key><string>Sidecar</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>1.0</string>
  <key>LSUIElement</key><true/>
</dict>
</plist>
`

func write(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, mode)
}

func startMenuLink() string {
	return filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", "Sidecar.lnk")
}

func iconDir(name string) string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	return filepath.Join(base, "Sidecar", name)
}

func dataHome(home string) string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return d
	}
	return filepath.Join(home, ".local", "share")
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func desktopQuote(s string) string {
	if !strings.ContainsAny(s, " \t\"'\\$`") {
		return s
	}
	r := strings.NewReplacer(`\`, `\\\\`, `"`, `\"`, "`", "\\`", "$", `\$`)
	return `"` + r.Replace(s) + `"`
}
