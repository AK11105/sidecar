package claudecode

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

// A fake claude that, with --input-format stream-json, waits for one JSON
// line on stdin and answers with the text it found there.
const warmScript = `#!/bin/sh
mode=cold
for a in "$@"; do [ "$a" = "stream-json" ] && [ "$prev" = "--input-format" ] && mode=warm; prev="$a"; done
echo "$mode" >> "$LOG"
input=$(cat)
if [ "$mode" = warm ]; then
  text=$(printf '%s' "$input" | sed 's/.*"content":"\([^"]*\)".*/\1/')
else
  text="$input"
fi
printf '{"type":"result","subtype":"success","is_error":false,"result":"%s via %s","usage":{"input_tokens":1,"output_tokens":1}}\n' "$text" "$mode"
`

func TestWarmProcesses(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI is a shell script")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "claude")
	os.WriteFile(bin, []byte(warmScript), 0o700)
	log := filepath.Join(dir, "log")
	t.Setenv("LOG", log)

	a := New("cc", bin)
	a.SetWarm(1)
	defer a.Close()
	req := func(text string) *core.Request {
		return &core.Request{Model: "sonnet", System: "S", Messages: []core.Message{core.TextMessage("user", text)}}
	}
	res, err := a.Run(context.Background(), req("one"), nil)
	if err != nil || res.Text != "one via cold" {
		t.Fatalf("first: %+v %v", res, err)
	}
	// Wait for the background process to be waiting.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		a.warm.mu.Lock()
		n := 0
		for _, p := range a.warm.pools {
			n += len(p.idle)
		}
		a.warm.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	res, err = a.Run(context.Background(), req("two"), nil)
	if err != nil || res.Text != "two via warm" {
		t.Fatalf("second: %+v %v", res, err)
	}
	// A different system prompt does not reuse that process.
	other := req("three")
	other.System = "different"
	res, err = a.Run(context.Background(), other, nil)
	if err != nil || !strings.HasSuffix(res.Text, "via cold") {
		t.Fatalf("other prompt: %+v %v", res, err)
	}
}
