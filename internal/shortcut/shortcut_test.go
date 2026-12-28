package shortcut

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLinuxDesktopEntry(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("desktop entries are Linux only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	where, err := Install("/opt/my tools/sidecar")
	if err != nil {
		t.Fatal(err)
	}
	if where == "" {
		t.Fatal("no location")
	}
	b, err := os.ReadFile(filepath.Join(home, ".local", "share", "applications", "sidecar.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `Exec="/opt/my tools/sidecar" app`) || !strings.Contains(string(b), "Terminal=false") {
		t.Fatalf("desktop entry:\n%s", b)
	}
	if err := Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "applications", "sidecar.desktop")); !os.IsNotExist(err) {
		t.Fatal("not removed")
	}
}

func TestIconsEmbedded(t *testing.T) {
	if len(icoFile) == 0 || len(icnsFile) == 0 || len(pngFile) == 0 || string(icnsFile[:4]) != "icns" {
		t.Fatal("icons missing")
	}
}
