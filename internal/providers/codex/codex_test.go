package codex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/AK11105/sidecar/internal/core"
)

func fakeCodex(t *testing.T, out string) (bin, argsFile, stdinFile string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI is a shell script")
	}
	dir := t.TempDir()
	argsFile, stdinFile = filepath.Join(dir, "args"), filepath.Join(dir, "stdin")
	outFile := filepath.Join(dir, "out")
	os.WriteFile(outFile, []byte(out), 0o600)
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > '" + argsFile + "'\ncat > '" + stdinFile + "'\ncat '" + outFile + "'\n"
	bin = filepath.Join(dir, "codex")
	os.WriteFile(bin, []byte(script), 0o700)
	return
}

func TestRun(t *testing.T) {
	out := `{"type":"thread.started","thread_id":"t1"}
{"type":"turn.started"}
{"type":"item.completed","item":{"id":"i0","type":"reasoning","text":"thinking"}}
{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":"Hello from Codex"}}
{"type":"turn.completed","usage":{"input_tokens":30,"cached_input_tokens":0,"output_tokens":5}}
`
	bin, argsFile, stdinFile := fakeCodex(t, out)
	var streamed []string
	res, err := New("codex", bin).Run(context.Background(), &core.Request{Model: "gpt-x", System: `Say "hi"` + "\nplease",
		Messages: []core.Message{core.TextMessage("user", "hello")}, Schema: json.RawMessage(`{"type":"object"}`)},
		func(s string) { streamed = append(streamed, s) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Hello from Codex" || res.Usage.InputTokens != 30 || strings.Join(streamed, "") != "Hello from Codex" {
		t.Fatalf("result %+v, streamed %v", res, streamed)
	}
	b, _ := os.ReadFile(argsFile)
	args := strings.Split(strings.TrimSpace(string(b)), "\n")
	for _, want := range []string{"exec", "--json", "--ephemeral", "--skip-git-repo-check", "read-only", "--model", "gpt-x", "--output-schema", "-"} {
		if !slices.Contains(args, want) {
			t.Errorf("args missing %q: %v", want, args)
		}
	}
	if !strings.Contains(string(b), `developer_instructions="Say \"hi\"\nplease"`) {
		t.Errorf("developer instructions not quoted as TOML: %s", b)
	}
	stdin, _ := os.ReadFile(stdinFile)
	if string(stdin) != "hello" {
		t.Errorf("stdin %q", stdin)
	}
}

func TestFailures(t *testing.T) {
	cases := map[string]int{
		`{"type":"turn.failed","error":{"message":"You've hit your usage limit"}}`: 429,
		`{"type":"error","message":"Not logged in"}`:                               502,
		"garbage": 502,
	}
	for out, status := range cases {
		bin, _, _ := fakeCodex(t, out+"\n")
		_, err := New("codex", bin).Run(context.Background(), &core.Request{Messages: []core.Message{core.TextMessage("user", "x")}}, nil)
		if e, ok := err.(*core.Error); !ok || e.Status != status {
			t.Errorf("%s: got %v, want status %d", out, err, status)
		}
	}
}

func TestDefaultModelOmitsFlag(t *testing.T) {
	args := New("codex", "codex").Args(&core.Request{Model: DefaultModel}, "")
	if slices.Contains(args, "--model") {
		t.Errorf("default model should not pass --model: %v", args)
	}
}
