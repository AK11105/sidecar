// Package codex runs requests through OpenAI's official Codex CLI in
// non-interactive mode (`codex exec`), signed in with the user's own
// ChatGPT login or a key the CLI already holds.
//
// Sidecar never reads Codex's credential files: it only starts the
// unmodified `codex` binary. Each run is ephemeral, read-only and happens in
// an empty temporary folder.
package codex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

// DefaultModel means "let Codex pick": no --model flag is passed.
const DefaultModel = "default"

// Adapter runs `codex exec`.
type Adapter struct {
	name string
	bin  string
	// IgnoreUserConfig passes --ignore-user-config, so the user's own Codex
	// settings (MCP servers, profiles) don't leak into Sidecar's runs.
	IgnoreUserConfig bool
}

// New returns an adapter named name that runs bin ("codex" when empty).
func New(name, bin string) *Adapter {
	if bin == "" {
		bin = "codex"
	}
	return &Adapter{name: name, bin: bin}
}

func (a *Adapter) Name() string    { return a.name }
func (a *Adapter) Harness() string { return "cli" }

func (a *Adapter) Models(ctx context.Context) ([]core.ModelInfo, error) {
	return []core.ModelInfo{{ID: a.name + "/" + DefaultModel, Harness: "cli"}}, nil
}

// tomlString quotes s as a TOML basic string, for -c key=value.
func tomlString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s) // JSON string escapes are valid in TOML basic strings
	return strings.TrimSpace(b.String())
}

// Args builds the command line. schemaFile is empty when no schema is set.
func (a *Adapter) Args(req *core.Request, schemaFile string) []string {
	args := []string{"exec", "--json", "--ephemeral", "--skip-git-repo-check", "--sandbox", "read-only"}
	if a.IgnoreUserConfig {
		args = append(args, "--ignore-user-config")
	}
	if req.Model != "" && req.Model != DefaultModel {
		args = append(args, "--model", req.Model)
	}
	if strings.TrimSpace(req.System) != "" {
		args = append(args, "-c", "developer_instructions="+tomlString(req.System))
	}
	if schemaFile != "" {
		args = append(args, "--output-schema", schemaFile)
	}
	return append(args, "-") // read the prompt from stdin
}

// Prompt renders the conversation as one prompt.
func Prompt(msgs []core.Message) string {
	if len(msgs) == 1 && msgs[0].Role == "user" {
		return msgs[0].Text()
	}
	var b strings.Builder
	b.WriteString("Here is the conversation so far. Write the assistant's next reply to the last user message.\n\n")
	for _, m := range msgs {
		role := "user"
		if m.Role == "assistant" {
			role = "assistant"
		}
		b.WriteString("<" + role + ">\n" + m.Text() + "\n</" + role + ">\n\n")
	}
	return b.String()
}

func ignored(req *core.Request) []string {
	var out []string
	if req.Temperature != nil {
		out = append(out, "temperature")
	}
	if req.TopP != nil {
		out = append(out, "top_p")
	}
	if len(req.Stop) > 0 {
		out = append(out, "stop")
	}
	if req.MaxTokens > 0 {
		out = append(out, "max_tokens")
	}
	return out
}

func (a *Adapter) Run(ctx context.Context, req *core.Request, emit core.Emit) (*core.Result, error) {
	if len(req.Messages) == 0 {
		return nil, core.Errorf(http.StatusBadRequest, "invalid_request_error", "messages is empty")
	}
	work, err := os.MkdirTemp("", "sidecar-codex-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	var schemaFile string
	if len(req.Schema) > 0 {
		sdir, err := os.MkdirTemp("", "sidecar-schema-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(sdir)
		schemaFile = filepath.Join(sdir, "schema.json")
		if err := os.WriteFile(schemaFile, req.Schema, 0o600); err != nil {
			return nil, err
		}
	}

	cmd := exec.CommandContext(ctx, a.bin, a.Args(req, schemaFile)...)
	cmd.Dir = work
	cmd.Stdin = strings.NewReader(Prompt(req.Messages))
	cmd.WaitDelay = 5 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, core.Errorf(http.StatusServiceUnavailable, "api_error",
				"Codex (%s) was not found; install it (npm install -g @openai/codex), sign in with `codex login`, then run `sidecar setup`", a.bin)
		}
		return nil, err
	}
	p := &parser{emit: emit}
	p.read(stdout)
	werr := cmd.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if p.failure != "" {
		return nil, failureError(p.failure)
	}
	if !p.completed {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 2000 {
			msg = msg[len(msg)-2000:]
		}
		if msg == "" && werr != nil {
			msg = werr.Error()
		}
		return nil, failureError("Codex returned no answer: " + msg)
	}
	return &core.Result{Text: p.text, StopReason: "end_turn", Usage: p.usage, Ignored: ignored(req)}, nil
}

func failureError(msg string) error {
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "rate limit") || strings.Contains(low, "usage limit") || strings.Contains(low, "429"):
		return &core.Error{Status: http.StatusTooManyRequests, Type: "rate_limit_error", Message: "Codex reports a usage limit: " + msg}
	case strings.Contains(low, "not logged in") || strings.Contains(low, "login") || strings.Contains(low, "unauthorized") || strings.Contains(low, "401"):
		return &core.Error{Status: http.StatusBadGateway, Type: "authentication_error",
			Message: "Codex is not signed in (run `codex login`): " + msg}
	}
	return core.Errorf(http.StatusBadGateway, "api_error", "%s", msg)
}

// event is the subset of `codex exec --json` events Sidecar reads.
type event struct {
	Type string `json:"type"`
	Item *struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"item"`
	Usage *struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
	Error   json.RawMessage `json:"error"`
	Message string          `json:"message"`
}

type parser struct {
	emit      core.Emit
	text      string
	usage     core.Usage
	completed bool
	failure   string
}

func (p *parser) read(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var e event
		if json.Unmarshal(line, &e) != nil {
			continue
		}
		switch e.Type {
		case "item.completed":
			if e.Item != nil && e.Item.Type == "agent_message" {
				if p.text != "" {
					p.text += "\n\n"
					if p.emit != nil {
						p.emit("\n\n")
					}
				}
				p.text += e.Item.Text
				if p.emit != nil && e.Item.Text != "" {
					p.emit(e.Item.Text)
				}
			}
		case "turn.completed":
			p.completed = true
			if e.Usage != nil {
				p.usage = core.Usage{InputTokens: e.Usage.InputTokens, OutputTokens: e.Usage.OutputTokens}
			}
		case "turn.failed", "error":
			p.failure = errorText(e)
		}
	}
}

func errorText(e event) string {
	if e.Message != "" {
		return e.Message
	}
	var obj struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(e.Error, &obj) == nil && obj.Message != "" {
		return obj.Message
	}
	var s string
	if json.Unmarshal(e.Error, &s) == nil && s != "" {
		return s
	}
	return "Codex failed: " + string(e.Error)
}
