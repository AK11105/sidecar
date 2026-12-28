// Package prereq helps people get the programs Sidecar runs: Claude Code and
// Codex. It finds them even when they were installed after Sidecar started,
// and it opens a terminal window that runs the program's own official
// installer or its own sign-in, so the person can watch and answer it.
//
// Sidecar never handles the sign-in itself: the CLI does it, in a window the
// person can see, and keeps the login wherever it normally does.
package prereq

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Tool is a program Sidecar can use.
type Tool struct {
	Name    string // "claude" or "codex"
	Title   string
	Docs    string
	install map[string]string // by "unix" or "windows": the official install command
	signIn  []string          // arguments for the program's own sign-in
}

var tools = map[string]Tool{
	"claude": {
		Name: "claude", Title: "Claude Code", Docs: "https://code.claude.com/docs/en/setup",
		install: map[string]string{
			"unix":    "curl -fsSL https://claude.ai/install.sh | bash",
			"windows": "irm https://claude.ai/install.ps1 | iex",
		},
		signIn: []string{"auth", "login"},
	},
	"codex": {
		Name: "codex", Title: "Codex", Docs: "https://github.com/openai/codex",
		install: map[string]string{
			"unix":    "curl -fsSL https://chatgpt.com/codex/install.sh | sh",
			"windows": "irm https://chatgpt.com/codex/install.ps1 | iex",
		},
		signIn: []string{"login"},
	},
}

// Get returns the tool called name.
func Get(name string) (Tool, bool) { t, ok := tools[name]; return t, ok }

func family() string {
	if runtime.GOOS == "windows" {
		return "windows"
	}
	return "unix"
}

// InstallCommand is the official install command for this system.
func (t Tool) InstallCommand() string { return t.install[family()] }

// SignInCommand is what to type to sign in, for showing to people.
func (t Tool) SignInCommand() string { return t.Name + " " + strings.Join(t.signIn, " ") }

// Find looks for the tool's program. Beyond Sidecar's own PATH it checks the
// PATH a new terminal would get, and the folders the official installers and
// package managers use, so a program installed a minute ago is found too.
func Find(name string) (string, bool) {
	if p, err := exec.LookPath(name); err == nil {
		return abs(p), true
	}
	if p := freshLookup(name); p != "" {
		return p, true
	}
	for _, dir := range knownDirs() {
		for _, n := range exeNames(name) {
			p := filepath.Join(dir, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, true
			}
		}
	}
	return "", false
}

func abs(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

func exeNames(name string) []string {
	if runtime.GOOS == "windows" {
		return []string{name + ".exe", name + ".cmd"}
	}
	return []string{name}
}

func knownDirs() []string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		return []string{
			filepath.Join(home, ".local", "bin"),
			filepath.Join(os.Getenv("APPDATA"), "npm"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links"),
			filepath.Join(home, "scoop", "shims"),
		}
	}
	return []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".codex", "bin"),
		filepath.Join(home, ".npm-global", "bin"),
		filepath.Join(home, "bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
		"/usr/bin",
	}
}

// freshLookup asks a new shell where the program is, so changes to PATH made
// by an installer after Sidecar started are seen.
func freshLookup(name string) string {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		ps := "$env:Path=[Environment]::GetEnvironmentVariable('Path','Machine')+';'+[Environment]::GetEnvironmentVariable('Path','User');" +
			"(Get-Command " + name + " -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source"
		cmd = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)
		hide(cmd)
	} else {
		sh := os.Getenv("SHELL")
		if sh == "" {
			sh = "/bin/sh"
		}
		cmd = exec.Command(sh, "-lc", "command -v "+name)
	}
	cmd.Stdin = nil
	out, err := outputWithin(cmd, 4*time.Second)
	if err != nil {
		return ""
	}
	p := strings.TrimSpace(lastLine(string(out)))
	if p == "" || !filepath.IsAbs(p) {
		return ""
	}
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return ""
	}
	return p
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		return s[i+1:]
	}
	return s
}

// ErrNoTerminal means no terminal window could be opened here. Show the
// command so the person can run it themselves.
var ErrNoTerminal = errors.New("couldn't open a terminal window on this computer")

// OpenInstall opens a terminal window running the tool's official installer.
func OpenInstall(t Tool) error {
	cmd := t.InstallCommand()
	intro := fmt.Sprintf("Sidecar is running %s's official installer:", t.Title)
	outro := "When it finishes, go back to Sidecar and press Check again. If it failed, " + t.Title + "'s install guide is at " + t.Docs
	if family() == "windows" {
		return openTerminal(psScript(intro, cmd, cmd, outro))
	}
	return openTerminal(shScript(intro, cmd, cmd, outro))
}

// OpenSignIn opens a terminal window running the program's own sign-in.
func OpenSignIn(t Tool, path string) error {
	if path == "" {
		var ok bool
		if path, ok = Find(t.Name); !ok {
			return fmt.Errorf("%s isn't installed yet", t.Title)
		}
	}
	show := t.SignInCommand()
	if family() == "windows" {
		run := "& " + psQuote(path) + " " + strings.Join(t.signIn, " ")
		return openTerminal(psScript(fmt.Sprintf("%s will sign you in. Follow its steps in your browser.", t.Title), show, run,
			"When it says you're signed in, go back to Sidecar and press Check again."))
	}
	run := shQuote(path) + " " + strings.Join(t.signIn, " ")
	return openTerminal(shScript(fmt.Sprintf("%s will sign you in. Follow its steps in your browser.", t.Title), show, run,
		"When it says you're signed in, go back to Sidecar and press Check again."))
}

type script struct {
	ext, body string
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func shScript(intro, show, run, outro string) script {
	return script{".command", "#!/bin/sh\nrm -f \"$0\"\nclear\n" +
		"echo " + shQuote(intro) + "\necho\necho " + shQuote("  "+show) + "\necho\n" +
		run + "\necho\necho " + shQuote(outro) + "\nprintf 'Press Enter to close this window. '\nread _\n"}
}

func psScript(intro, show, run, outro string) script {
	return script{".ps1", "Remove-Item -LiteralPath $PSCommandPath -ErrorAction SilentlyContinue\n" +
		"$Host.UI.RawUI.WindowTitle = 'Sidecar'\n" +
		"Write-Host " + psQuote(intro) + "\nWrite-Host ''\nWrite-Host " + psQuote("  "+show) + "\nWrite-Host ''\n" +
		run + "\nWrite-Host ''\nWrite-Host " + psQuote(outro) + "\n"}
}

func writeScript(s script) (string, error) {
	f, err := os.CreateTemp("", "sidecar-*"+s.ext)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.WriteString(s.body); err != nil {
		return "", err
	}
	if err := f.Chmod(0o700); err != nil && runtime.GOOS != "windows" {
		return "", err
	}
	return f.Name(), nil
}
