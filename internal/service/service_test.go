package service

import (
	"strings"
	"testing"
)

func TestPlans(t *testing.T) {
	w := Build("windows", `C:\Users\a b\sidecar.exe`, `C:\Users\a b`, "/usr/local/bin:/usr/bin")
	if w.File != "" || !strings.Contains(strings.Join(w.Commands[0], " "), "ONLOGON") {
		t.Errorf("windows plan %+v", w)
	}
	m := Build("darwin", "/usr/local/bin/sidecar", "/Users/a", "/usr/local/bin:/usr/bin")
	if !strings.HasSuffix(m.File, "LaunchAgents/dev.sidecar.gateway.plist") || !strings.Contains(m.Content, "<string>serve</string>") {
		t.Errorf("mac plan %+v", m)
	}
	l := Build("linux", "/home/a/bin/sidecar", "/home/a", "/usr/local/bin:/usr/bin")
	if !strings.HasSuffix(l.File, ".config/systemd/user/sidecar.service") || !strings.Contains(l.Content, `ExecStart="/home/a/bin/sidecar" serve --as-service`) {
		t.Errorf("linux plan %+v", l)
	}
}

func TestPathCarriedOver(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		p := Build(goos, "/bin/sidecar", "/home/me", "/opt/homebrew/bin:/usr/bin")
		if !strings.Contains(p.Content, "/opt/homebrew/bin:/usr/bin") {
			t.Errorf("%s: PATH missing from %s", goos, p.Content)
		}
	}
}

func TestCleanExitStaysStopped(t *testing.T) {
	m := Build("darwin", "/usr/local/bin/sidecar", "/Users/a", "/usr/bin")
	if !strings.Contains(m.Content, "<key>SuccessfulExit</key><false/>") {
		t.Errorf("a clean stop would be restarted by launchd: %s", m.Content)
	}
}
