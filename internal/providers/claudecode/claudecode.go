// Package claudecode runs requests through the official Claude Code CLI in
// print mode, signed in with the user's own Claude login.
//
// Sidecar never reads Claude Code's credential files: it only starts the
// unmodified `claude` binary, which uses its own login. Bare mode is never
// used, because it ignores the subscription login.
package claudecode

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

// DefaultSystemPrompt replaces Claude Code's own prompt when the caller
// sends none.
const DefaultSystemPrompt = "You are a helpful assistant."

// Models are the aliases Claude Code accepts; a full model name also works.
var Models = []string{"sonnet", "opus", "haiku", "fable"}

// Adapter runs `claude -p`.
type Adapter struct {
	name string
	bin  string
	warm *warmPools
}

// New returns an adapter named name that runs the binary bin ("claude" when empty).
func New(name, bin string) *Adapter {
	if bin == "" {
		bin = "claude"
	}
	return &Adapter{name: name, bin: bin}
}

func (a *Adapter) Name() string    { return a.name }
func (a *Adapter) Harness() string { return "cli" }

func (a *Adapter) Models(ctx context.Context) ([]core.ModelInfo, error) {
	out := make([]core.ModelInfo, 0, len(Models))
	for _, m := range Models {
		out = append(out, core.ModelInfo{ID: a.name + "/" + m, Harness: "cli"})
	}
	return out, nil
}

// Options change how one run starts.
type Options struct {
	// Persist keeps Claude Code's own record of the conversation, so a later
	// run can resume it. Off for stateless requests.
	Persist bool
	// Resume is a Claude Code session id to continue.
	Resume string
	// WorkDir is the folder to run in; empty means a fresh temporary one.
	WorkDir string
}

// Args builds the command line for one request. sysFile is the path of the
// file holding the system prompt.
func Args(req *core.Request, sysFile string, o Options) []string {
	args := []string{
		"-p",
		"--output-format", "stream-json",
		"--verbose",
		"--include-partial-messages",
		"--system-prompt-file", sysFile,
		"--tools", "",
		"--strict-mcp-config",
	}
	if !o.Persist {
		args = append(args, "--no-session-persistence")
	}
	if o.Resume != "" {
		args = append(args, "--resume", o.Resume)
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if len(req.Schema) > 0 {
		args = append(args, "--json-schema", string(req.Schema))
	} else {
		args = append(args, "--max-turns", "1")
	}
	return args
}

// Prompt renders the conversation as the single prompt Claude Code reads on stdin.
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
		fmt.Fprintf(&b, "<%s>\n%s\n</%s>\n\n", role, m.Text(), role)
	}
	return b.String()
}

// Ignored names request settings that Claude Code's print mode can't take.
func Ignored(req *core.Request) []string {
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
	if a.warm != nil && len(req.Messages) > 0 {
		if w := a.warm.take(req); w != nil {
			if res, ok, err := a.runWarm(ctx, w, req, emit); ok {
				return res, err
			}
		}
	}
	res, _, err := a.run(ctx, req, Options{}, emit)
	return res, err
}

// CanResume reports that Claude Code can continue its own conversations.
func (a *Adapter) CanResume() bool { return true }

// RunResume runs the new turns of a session. With an id it resumes that
// Claude Code conversation and sends only the turns after the last answer.
func (a *Adapter) RunResume(ctx context.Context, req *core.Request, id, workDir string, emit core.Emit) (*core.Result, string, error) {
	r := req
	if id != "" {
		r = req.Clone()
		r.Messages = afterLastAnswer(req.Messages)
	}
	return a.run(ctx, r, Options{Persist: true, Resume: id, WorkDir: workDir}, emit)
}

// afterLastAnswer keeps the messages after the last assistant turn: those
// are what Claude Code has not seen yet in a resumed conversation.
func afterLastAnswer(msgs []core.Message) []core.Message {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "assistant" {
			return msgs[i+1:]
		}
	}
	return msgs
}

func (a *Adapter) run(ctx context.Context, req *core.Request, o Options, emit core.Emit) (*core.Result, string, error) {
	if len(req.Messages) == 0 {
		return nil, "", core.Errorf(http.StatusBadRequest, "invalid_request_error", "messages is empty")
	}
	dir := o.WorkDir
	if dir == "" {
		tmp, err := os.MkdirTemp("", "sidecar-claude-")
		if err != nil {
			return nil, "", err
		}
		defer os.RemoveAll(tmp)
		dir = tmp
	}

	sys := req.System
	if strings.TrimSpace(sys) == "" {
		sys = DefaultSystemPrompt
	}
	// Keep the prompt file outside the working folder, so the empty folder stays empty.
	sysDir, err := os.MkdirTemp("", "sidecar-sys-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(sysDir)
	sysFile := filepath.Join(sysDir, "system.txt")
	if err := os.WriteFile(sysFile, []byte(sys), 0o600); err != nil {
		return nil, "", err
	}

	cmd := exec.CommandContext(ctx, a.bin, Args(req, sysFile, o)...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(Prompt(req.Messages))
	cmd.WaitDelay = 5 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &limitedWriter{w: &stderr, n: 16 << 10}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, "", core.Errorf(http.StatusServiceUnavailable, "api_error",
				"Claude Code (%s) was not found; install it and run `sidecar setup`", a.bin)
		}
		return nil, "", err
	}

	p := &parser{emit: emit, streaming: len(req.Schema) == 0}
	perr := p.read(stdout)
	werr := cmd.Wait()

	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	if p.result == nil {
		msg := strings.TrimSpace(stderr.String())
		if perr != nil {
			msg = perr.Error() + ": " + msg
		}
		if werr != nil && msg == "" {
			msg = werr.Error()
		}
		return nil, "", explain("Claude Code returned no result: " + msg)
	}
	res, err := p.finish()
	if err != nil {
		return nil, "", err
	}
	res.Ignored = Ignored(req)
	return res, p.result.SessionID, nil
}

// event is the subset of Claude Code's stream-json lines that Sidecar reads.
type event struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Event   *struct {
		Type  string `json:"type"`
		Delta *struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`

	// result fields
	SessionID        string          `json:"session_id"`
	IsError          bool            `json:"is_error"`
	Result           string          `json:"result"`
	StructuredOutput json.RawMessage `json:"structured_output"`
	StopReason       string          `json:"stop_reason"`
	Usage            *core.Usage     `json:"usage"`

	// system/api_retry fields
	Error      string `json:"error"`
	UsageLimit *struct {
		ResetsAt int64 `json:"resets_at"`
	} `json:"usage_limit"`
}

type parser struct {
	emit      core.Emit
	streaming bool
	result    *event
	rateLimit bool
	resetsAt  int64
	streamed  strings.Builder
}

func (p *parser) read(r io.Reader) error {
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
		switch {
		case e.Type == "stream_event" && e.Event != nil && e.Event.Delta != nil &&
			e.Event.Type == "content_block_delta" && e.Event.Delta.Type == "text_delta":
			p.streamed.WriteString(e.Event.Delta.Text)
			if p.streaming && p.emit != nil {
				p.emit(e.Event.Delta.Text)
			}
		case e.Type == "system" && e.Subtype == "api_retry":
			if e.Error == "rate_limit" {
				p.rateLimit = true
				if e.UsageLimit != nil && e.UsageLimit.ResetsAt > 0 {
					p.resetsAt = e.UsageLimit.ResetsAt
				}
			}
		case e.Type == "result":
			ev := e
			p.result = &ev
		}
	}
	return sc.Err()
}

func (p *parser) finish() (*core.Result, error) {
	r := p.result
	if r.IsError || (r.Subtype != "" && r.Subtype != "success") {
		msg := strings.TrimSpace(r.Result)
		if msg == "" {
			msg = r.Subtype
		}
		if p.rateLimit || strings.Contains(strings.ToLower(msg), "limit") {
			e := &core.Error{Status: http.StatusTooManyRequests, Type: "rate_limit_error",
				Message: "Claude Code reports a usage limit: " + msg + ". Sidecar will pause this provider until the limit resets; other providers keep working."}
			if p.resetsAt > 0 {
				if d := time.Until(time.Unix(p.resetsAt, 0)); d > 0 {
					e.RetryAfter = d
				}
			}
			return nil, e
		}
		return nil, explain("Claude Code: " + msg)
	}
	res := &core.Result{StopReason: "end_turn"}
	switch {
	case len(r.StructuredOutput) > 0 && string(r.StructuredOutput) != "null":
		res.Text = string(r.StructuredOutput)
	case r.Result != "":
		res.Text = r.Result
	default:
		res.Text = p.streamed.String()
	}
	if r.StopReason == "max_tokens" {
		res.StopReason = "max_tokens"
	}
	if r.Usage != nil {
		res.Usage = *r.Usage
	}
	return res, nil
}

type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(b []byte) (int, error) {
	n := len(b)
	if l.n <= 0 {
		return n, nil
	}
	if len(b) > l.n {
		b = b[:l.n]
	}
	l.n -= len(b)
	_, err := l.w.Write(b)
	return n, err
}

// explain turns a Claude Code failure into an error that says how to fix it.
func explain(msg string) error {
	low := strings.ToLower(msg)
	if strings.Contains(low, "not logged in") || strings.Contains(low, "please run /login") ||
		strings.Contains(low, "invalid api key") || strings.Contains(low, "authentication") || strings.Contains(low, "oauth") {
		return &core.Error{Status: http.StatusBadGateway, Type: "authentication_error",
			Message: "Claude Code isn't signed in. Run `claude` once and sign in with your Claude account, then try again. (" + msg + ")"}
	}
	return core.Errorf(http.StatusBadGateway, "api_error", "%s", msg)
}
