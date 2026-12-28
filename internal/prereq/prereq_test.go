package prereq

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFindLooksInInstallerFolders(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix layout")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "/nonexistent")
	t.Setenv("SHELL", "/bin/sh")
	bin := filepath.Join(home, ".local", "bin", "sidecar-test-tool")
	os.MkdirAll(filepath.Dir(bin), 0o755)
	os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755)
	if p, ok := Find("sidecar-test-tool"); !ok || p != bin {
		t.Fatalf("Find = %q %v, want %q", p, ok, bin)
	}
	if _, ok := Find("sidecar-no-such-tool"); ok {
		t.Fatal("found a tool that doesn't exist")
	}
}

func TestCommandsAreTheOfficialOnes(t *testing.T) {
	c, _ := Get("claude")
	x, _ := Get("codex")
	for _, cmd := range []string{c.install["unix"], c.install["windows"], x.install["unix"], x.install["windows"]} {
		if !strings.Contains(cmd, "https://claude.ai/") && !strings.Contains(cmd, "https://chatgpt.com/codex/") {
			t.Errorf("unexpected install command %q", cmd)
		}
	}
	if c.SignInCommand() != "claude auth login" || x.SignInCommand() != "codex login" {
		t.Errorf("sign-in: %q %q", c.SignInCommand(), x.SignInCommand())
	}
}

func TestShellScriptRunsAndQuotes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "ran it's")
	s := shScript("intro", "shown", "touch "+shQuote(out), "outro")
	p, err := writeScript(s)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", p)
	cmd.Stdin = strings.NewReader("\n")
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal("the command didn't run")
	}
	if _, err := os.Stat(p); err == nil {
		t.Fatal("the script should delete itself")
	}
	for _, w := range []string{"intro", "shown", "outro"} {
		if !strings.Contains(string(b), w) {
			t.Errorf("output lacks %q: %s", w, b)
		}
	}
}

func TestPowerShellScriptQuotes(t *testing.T) {
	s := psScript("it's", "x", "& 'C:\\a b\\claude.exe' auth login", "done")
	if !strings.Contains(s.body, "'it''s'") || !strings.HasPrefix(s.body, "Remove-Item -LiteralPath $PSCommandPath") {
		t.Fatalf("bad script:\n%s", s.body)
	}
}
