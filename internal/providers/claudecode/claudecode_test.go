package claudecode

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

// fakeClaude writes a shell script that records its arguments and stdin and
// prints the stream-json lines in out.
func fakeClaude(t *testing.T, out string) (bin, argsFile, stdinFile string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI is a shell script")
	}
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args")
	stdinFile = filepath.Join(dir, "stdin")
	outFile := filepath.Join(dir, "out")
	os.WriteFile(outFile, []byte(out), 0o600)
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > '" + argsFile + "'\ncat > '" + stdinFile +
		"'\npwd >> '" + argsFile + "'\ncat '" + outFile + "'\n"
	bin = filepath.Join(dir, "claude")
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin, argsFile, stdinFile
}

const streamOut = `{"type":"system","subtype":"init","model":"sonnet"}
{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hel"}}}
{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"lo"}}}
{"type":"result","subtype":"success","is_error":false,"result":"Hello","usage":{"input_tokens":12,"output_tokens":3}}
`

func TestRunStreams(t *testing.T) {
	bin, argsFile, stdinFile := fakeClaude(t, streamOut)
	a := New("claude-code", bin)
	var got []string
	temp := 0.2
	res, err := a.Run(context.Background(), &core.Request{Model: "sonnet", System: "Be brief.", Temperature: &temp,
		Messages: []core.Message{core.TextMessage("user", "hi")}}, func(s string) { got = append(got, s) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Hello" || strings.Join(got, "") != "Hello" || res.Usage.InputTokens != 12 {
		t.Fatalf("result %+v, streamed %q", res, got)
	}
	if !slices.Equal(res.Ignored, []string{"temperature"}) {
		t.Errorf("ignored = %v", res.Ignored)
	}
	args, _ := os.ReadFile(argsFile)
	lines := strings.Split(strings.TrimSpace(string(args)), "\n")
	for _, want := range []string{"-p", "--tools", "--strict-mcp-config", "--no-session-persistence", "--system-prompt-file", "sonnet", "--max-turns"} {
		if !slices.Contains(lines, want) {
			t.Errorf("args missing %q: %v", want, lines)
		}
	}
	if slices.Contains(lines, "--bare") {
		t.Error("must never pass --bare, which ignores the subscription login")
	}
	// The working folder is an empty temporary one, not ours.
	wd, _ := os.Getwd()
	if lines[len(lines)-1] == wd {
		t.Error("claude ran in the caller's folder")
	}
	stdin, _ := os.ReadFile(stdinFile)
	if string(stdin) != "hi" {
		t.Errorf("stdin = %q", stdin)
	}
}

func TestRunStructuredOutput(t *testing.T) {
	out := `{"type":"result","subtype":"success","is_error":false,"result":"","structured_output":{"items":["a"]},"usage":{"input_tokens":1,"output_tokens":1}}` + "\n"
	bin, argsFile, _ := fakeClaude(t, out)
	res, err := New("cc", bin).Run(context.Background(), &core.Request{
		Messages: []core.Message{core.TextMessage("user", "x")}, Schema: json.RawMessage(`{"type":"object"}`)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != `{"items":["a"]}` {
		t.Fatalf("text = %q", res.Text)
	}
	args, _ := os.ReadFile(argsFile)
	if !strings.Contains(string(args), "--json-schema\n{\"type\":\"object\"}") {
		t.Errorf("schema not passed: %s", args)
	}
	if strings.Contains(string(args), "--max-turns") {
		t.Error("--max-turns should be left off with a schema")
	}
}

func TestRunRateLimit(t *testing.T) {
	out := `{"type":"system","subtype":"api_retry","error":"rate_limit","usage_limit":{"resets_at":4102444800}}
{"type":"result","subtype":"success","is_error":true,"result":"You've hit your session limit"}
`
	bin, _, _ := fakeClaude(t, out)
	_, err := New("cc", bin).Run(context.Background(), &core.Request{Messages: []core.Message{core.TextMessage("user", "x")}}, nil)
	e, ok := err.(*core.Error)
	if !ok || e.Status != 429 || e.RetryAfter <= 0 {
		t.Fatalf("want 429 with a retry time, got %#v", err)
	}
}

func TestRunNoResult(t *testing.T) {
	bin, _, _ := fakeClaude(t, "not json\n")
	_, err := New("cc", bin).Run(context.Background(), &core.Request{Messages: []core.Message{core.TextMessage("user", "x")}}, nil)
	if e, ok := err.(*core.Error); !ok || e.Status != 502 {
		t.Fatalf("want 502, got %v", err)
	}
}

func TestMissingBinary(t *testing.T) {
	_, err := New("cc", "/no/such/claude").Run(context.Background(), &core.Request{Messages: []core.Message{core.TextMessage("user", "x")}}, nil)
	if err == nil {
		t.Fatal("want an error")
	}
}

func TestPromptTranscript(t *testing.T) {
	p := Prompt([]core.Message{core.TextMessage("user", "a"), core.TextMessage("assistant", "b"), core.TextMessage("user", "c")})
	for _, want := range []string{"<user>\na\n</user>", "<assistant>\nb\n</assistant>", "<user>\nc\n</user>"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q:\n%s", want, p)
		}
	}
}

func TestRunResume(t *testing.T) {
	out := `{"type":"result","subtype":"success","is_error":false,"result":"again","session_id":"abc-123","usage":{"input_tokens":1,"output_tokens":1}}` + "\n"
	bin, argsFile, stdinFile := fakeClaude(t, out)
	work := t.TempDir()
	a := New("cc", bin)
	msgs := []core.Message{core.TextMessage("user", "q1"), core.TextMessage("assistant", "bad"), core.TextMessage("user", "q2")}

	_, id, err := a.RunResume(context.Background(), &core.Request{Messages: msgs[:1]}, "", work, nil)
	if err != nil || id != "abc-123" {
		t.Fatalf("first run: id %q, %v", id, err)
	}
	args, _ := os.ReadFile(argsFile)
	if strings.Contains(string(args), "--no-session-persistence") || strings.Contains(string(args), "--resume") {
		t.Errorf("first session run args: %s", args)
	}

	_, _, err = a.RunResume(context.Background(), &core.Request{Messages: msgs}, id, work, nil)
	if err != nil {
		t.Fatal(err)
	}
	args, _ = os.ReadFile(argsFile)
	lines := strings.Split(strings.TrimSpace(string(args)), "\n")
	if !slices.Contains(lines, "--resume") || !slices.Contains(lines, "abc-123") {
		t.Errorf("resume args: %v", lines)
	}
	if real, _ := filepath.EvalSymlinks(work); lines[len(lines)-1] != real && lines[len(lines)-1] != work {
		t.Errorf("ran in %q, want the session folder %q", lines[len(lines)-1], work)
	}
	stdin, _ := os.ReadFile(stdinFile)
	if string(stdin) != "q2" {
		t.Errorf("resumed run should send only the new turn, sent %q", stdin)
	}
}

func TestExplainSignIn(t *testing.T) {
	err := explain("Invalid API key · Please run /login")
	e := core.AsError(err)
	if e == nil || e.Type != "authentication_error" || !strings.Contains(e.Message, "sign in") {
		t.Fatalf("got %v", err)
	}
}
