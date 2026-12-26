package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExampleConfigLoads(t *testing.T) {
	b, err := os.ReadFile("../../docs/config.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SIDECAR_HOME", dir)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.DefaultAdapter != "claude-code" || len(c.Adapters) < 3 || len(c.Presets) != 1 {
		t.Fatalf("example config read as %+v", c)
	}
}
