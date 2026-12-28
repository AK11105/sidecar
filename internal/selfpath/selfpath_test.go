package selfpath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStable(t *testing.T) {
	yes := func(string) bool { return true }
	no := func(string) bool { return false }
	cases := []struct {
		in, want string
		ex       func(string) bool
	}{
		{"/opt/homebrew/Cellar/sidecar/0.2.0/bin/sidecar", "/opt/homebrew/opt/sidecar/bin/sidecar", yes},
		{"/opt/homebrew/Cellar/sidecar/0.2.0/bin/sidecar", "/opt/homebrew/Cellar/sidecar/0.2.0/bin/sidecar", no},
		{"/home/me/scoop/apps/sidecar/0.2.0/sidecar.exe", "/home/me/scoop/apps/sidecar/current/sidecar.exe", yes},
		{"/home/me/scoop/apps/sidecar/current/sidecar.exe", "/home/me/scoop/apps/sidecar/current/sidecar.exe", yes},
		{"/usr/local/bin/sidecar", "/usr/local/bin/sidecar", yes},
	}
	for _, c := range cases {
		if got := filepath.ToSlash(Stable(filepath.FromSlash(c.in), c.ex)); got != c.want {
			t.Errorf("Stable(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestExeAppImage(t *testing.T) {
	f := filepath.Join(t.TempDir(), "Sidecar.AppImage")
	if err := writeFile(f); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPIMAGE", f)
	if got, _ := Exe(); got != f {
		t.Errorf("Exe() = %q, want the AppImage %q", got, f)
	}
}

func writeFile(p string) error { return os.WriteFile(p, []byte("x"), 0o755) }
