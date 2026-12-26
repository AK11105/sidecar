package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndValidate(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SIDECAR_HOME", dir)
	write := func(s string) string {
		p := filepath.Join(dir, "config.toml")
		os.WriteFile(p, []byte(s), 0o600)
		return p
	}
	c, err := LoadFile(write(`
default_adapter = "claude-code"
[adapters.claude-code]
type = "claude-code"
[adapters.gemini]
type = "openai-compatible"
base_url = "https://example.invalid/v1"
key = "env:GEMINI_API_KEY"
[presets.todo]
model = "claude-code/sonnet"
schema = '{"type":"array"}'
`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != DefaultListen || len(c.Adapters) != 2 {
		t.Errorf("config %+v", c)
	}
	if _, err := LoadFile(write("[adapters.x]\ntype = \"openai-compatible\"\nbase_url = \"http://a\"\nkey = \"sk-123\"\n")); err == nil {
		t.Error("a literal key in the config file must be refused")
	}
	if _, err := LoadFile(write("[adapters.preset]\ntype = \"claude-code\"\n")); err == nil {
		t.Error("the adapter name preset must be refused")
	}
}

func TestToken(t *testing.T) {
	t.Setenv("SIDECAR_HOME", t.TempDir())
	a, err := Token()
	if err != nil || len(a) < 20 {
		t.Fatalf("token %q, %v", a, err)
	}
	b, _ := Token()
	if a != b {
		t.Error("token changed between reads")
	}
	c, _ := RotateToken()
	if c == a || !TokenMatches(c, c) || TokenMatches(a, c) {
		t.Error("rotate did not replace the token")
	}
}
