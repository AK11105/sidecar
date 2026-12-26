package service

import (
	"strings"
	"testing"
)

func TestPlans(t *testing.T) {
	w := Build("windows", `C:\Users\a b\sidecar.exe`, `C:\log.txt`, `C:\Users\a b`)
	if w.File != "" || !strings.Contains(strings.Join(w.Commands[0], " "), "ONLOGON") {
		t.Errorf("windows plan %+v", w)
	}
	m := Build("darwin", "/usr/local/bin/sidecar", "/tmp/s.log", "/Users/a")
	if !strings.HasSuffix(m.File, "LaunchAgents/dev.sidecar.gateway.plist") || !strings.Contains(m.Content, "<string>serve</string>") {
		t.Errorf("mac plan %+v", m)
	}
	l := Build("linux", "/home/a/bin/sidecar", "/home/a/s.log", "/home/a")
	if !strings.HasSuffix(l.File, ".config/systemd/user/sidecar.service") || !strings.Contains(l.Content, `ExecStart="/home/a/bin/sidecar" serve`) {
		t.Errorf("linux plan %+v", l)
	}
}
