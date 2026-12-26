package service

import (
	"strings"
	"testing"
)

func TestPlans(t *testing.T) {
	w := Build("windows", `C:\Users\a b\sidecar.exe`, `C:\log.txt`, `C:\Users\a b`, "/usr/local/bin:/usr/bin")
	if w.File != "" || !strings.Contains(strings.Join(w.Commands[0], " "), "ONLOGON") {
		t.Errorf("windows plan %+v", w)
	}
	m := Build("darwin", "/usr/local/bin/sidecar", "/tmp/s.log", "/Users/a", "/usr/local/bin:/usr/bin")
	if !strings.HasSuffix(m.File, "LaunchAgents/dev.sidecar.gateway.plist") || !strings.Contains(m.Content, "<string>serve</string>") {
		t.Errorf("mac plan %+v", m)
	}
	l := Build("linux", "/home/a/bin/sidecar", "/home/a/s.log", "/home/a", "/usr/local/bin:/usr/bin")
	if !strings.HasSuffix(l.File, ".config/systemd/user/sidecar.service") || !strings.Contains(l.Content, `ExecStart="/home/a/bin/sidecar" serve`) {
		t.Errorf("linux plan %+v", l)
	}
}

func TestPathCarriedOver(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		p := Build(goos, "/bin/sidecar", "/tmp/s.log", "/home/me", "/opt/homebrew/bin:/usr/bin")
		if !strings.Contains(p.Content, "/opt/homebrew/bin:/usr/bin") {
			t.Errorf("%s: PATH missing from %s", goos, p.Content)
		}
	}
}
