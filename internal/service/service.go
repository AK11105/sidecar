// Package service makes Sidecar start when the user logs in: a Task
// Scheduler task on Windows, a launchd agent on macOS and a systemd user
// service on Linux. Nothing needs administrator rights.
package service

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Name is the task, agent or unit name.
const Name = "sidecar"

// Label is the macOS launchd label.
const Label = "dev.sidecar.gateway"

// Plan describes what Install will do on this OS.
type Plan struct {
	// File is written with Content; empty on Windows.
	File    string
	Content string
	// Commands run after the file is written, in order.
	Commands [][]string
}

// Build returns the install plan for goos, for the binary at exe. The
// service runs `sidecar serve --as-service`, which logs to the config folder
// and waits for the port if another copy is handing over. pathEnv is the PATH
// to run with, so CLIs that need node or other tools on PATH still work when
// the login service starts with a bare environment.
func Build(goos, exe, home, pathEnv string) Plan {
	switch goos {
	case "windows":
		// PowerShell hides the console window the task would otherwise open.
		action := fmt.Sprintf(`powershell.exe -NoProfile -WindowStyle Hidden -Command "& '%s' serve --as-service"`,
			strings.ReplaceAll(exe, "'", "''"))
		return Plan{Commands: [][]string{
			{"schtasks", "/Create", "/TN", Name, "/TR", action, "/SC", "ONLOGON", "/RL", "LIMITED", "/F"},
			{"schtasks", "/Run", "/TN", Name},
		}}
	case "darwin":
		file := path.Join(home, "Library", "LaunchAgents", Label+".plist")
		content := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>` + Label + `</string>
  <key>ProgramArguments</key>
  <array><string>` + xmlEscape(exe) + `</string><string>serve</string><string>--as-service</string></array>
  <key>EnvironmentVariables</key>
  <dict><key>PATH</key><string>` + xmlEscape(pathEnv) + `</string></dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
</dict>
</plist>
`
		return Plan{File: file, Content: content, Commands: [][]string{
			{"launchctl", "unload", file},
			{"launchctl", "load", "-w", file},
		}}
	default:
		file := path.Join(home, ".config", "systemd", "user", Name+".service")
		content := `[Unit]
Description=Sidecar local AI gateway

[Service]
Environment="PATH=` + strings.ReplaceAll(pathEnv, `"`, ``) + `"
ExecStart="` + exe + `" serve --as-service
Restart=on-failure

[Install]
WantedBy=default.target
`
		return Plan{File: file, Content: content, Commands: [][]string{
			{"systemctl", "--user", "daemon-reload"},
			{"systemctl", "--user", "enable", "--now", Name + ".service"},
		}}
	}
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// Install sets Sidecar to start at login and starts it now.
func Install() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	p := Build(runtime.GOOS, exe, home, os.Getenv("PATH"))
	if p.File != "" {
		if err := os.MkdirAll(filepath.Dir(p.File), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p.File, []byte(p.Content), 0o644); err != nil {
			return err
		}
	}
	if runtime.GOOS == "windows" && len(p.Commands[0][5]) > 261 {
		return fmt.Errorf("the folder paths are too long for a Windows scheduled task; move sidecar.exe to a shorter folder and try again")
	}
	for i, c := range p.Commands {
		out, err := exec.Command(c[0], c[1:]...).CombinedOutput()
		// "launchctl unload" fails harmlessly when nothing was loaded.
		if err != nil && !(runtime.GOOS == "darwin" && i == 0) {
			if p.File != "" {
				os.Remove(p.File)
			}
			msg := strings.TrimSpace(string(out))
			if runtime.GOOS == "linux" && (strings.Contains(msg, "bus") || strings.Contains(msg, "systemd")) {
				return fmt.Errorf("this system has no systemd user session, so Sidecar can't set itself to start at login. Add `sidecar start` to your desktop's startup applications instead (%s)", msg)
			}
			return fmt.Errorf("%s: %v: %s", strings.Join(c[:2], " "), err, msg)
		}
	}
	return nil
}

// Uninstall stops Sidecar starting at login. It does not stop a running copy on Windows.
func Uninstall() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	var cmds [][]string
	var file string
	switch runtime.GOOS {
	case "windows":
		cmds = [][]string{{"schtasks", "/End", "/TN", Name}, {"schtasks", "/Delete", "/TN", Name, "/F"}}
	case "darwin":
		file = filepath.Join(home, "Library", "LaunchAgents", Label+".plist")
		cmds = [][]string{{"launchctl", "unload", "-w", file}}
	default:
		file = filepath.Join(home, ".config", "systemd", "user", Name+".service")
		cmds = [][]string{{"systemctl", "--user", "disable", "--now", Name + ".service"}}
	}
	var firstErr error
	for _, c := range cmds {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil && firstErr == nil && c[1] != "/End" {
			firstErr = fmt.Errorf("%s: %v: %s", strings.Join(c[:2], " "), err, strings.TrimSpace(string(out)))
		}
	}
	if file != "" {
		os.Remove(file)
	}
	return firstErr
}

// Installed reports whether Sidecar is set to start at login.
func Installed() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("schtasks", "/Query", "/TN", Name).Run() == nil
	case "darwin":
		_, err = os.Stat(filepath.Join(home, "Library", "LaunchAgents", Label+".plist"))
	default:
		_, err = os.Stat(filepath.Join(home, ".config", "systemd", "user", Name+".service"))
	}
	return err == nil
}
