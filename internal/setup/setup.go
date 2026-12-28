package setup

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/AK11105/sidecar/internal/config"
	"github.com/AK11105/sidecar/internal/core"
)

// AnthropicRule is shown before the Claude Code adapter is turned on.
const AnthropicRule = `  Claude Code will use your own Claude login. Anthropic's terms say that login
  is for your own ordinary use of Claude Code: don't share this Sidecar with
  other people or route their requests through it. Sidecar runs the unmodified
  claude program and never reads its login files.
  https://code.claude.com/docs/en/legal-and-compliance`

// OpenAIRule is shown before the Codex adapter is turned on.
const OpenAIRule = `  Codex will use your own ChatGPT login. OpenAI lists the Codex CLI for Plus
  and higher plans; on Free and Go it may refuse. Keep this Sidecar to your
  own use. Sidecar runs the unmodified codex program and never reads its
  login files.`

// Prompter asks questions on a terminal.
type Prompter struct {
	in  *bufio.Reader
	out io.Writer
}

// NewPrompter reads from in and writes to out.
func NewPrompter(in io.Reader, out io.Writer) *Prompter {
	return &Prompter{in: bufio.NewReader(in), out: out}
}

func (p *Prompter) ask(q, def string) string {
	if def != "" {
		fmt.Fprintf(p.out, "%s [%s]: ", q, def)
	} else {
		fmt.Fprintf(p.out, "%s: ", q)
	}
	line, _ := p.in.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func (p *Prompter) yes(q string, def bool) bool {
	d := "y/N"
	if def {
		d = "Y/n"
	}
	a := strings.ToLower(p.ask(q+" ("+d+")", ""))
	if a == "" {
		return def
	}
	return a == "y" || a == "yes"
}

func (p *Prompter) step(n int, title string) {
	fmt.Fprintf(p.out, "\n── %d. %s\n", n, title)
}

// Result says what setup did, for the caller to offer next steps.
type Result struct {
	Config *config.Config
	Token  string
}

// Run is the interactive `sidecar setup`. Running it again keeps what is
// already set up and asks only about what is missing.
func Run(p *Prompter) (*Result, error) {
	c, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("%w\nFix or delete that file, then run `sidecar setup` again", err)
	}
	fmt.Fprintln(p.out, "Sidecar setup")
	fmt.Fprintln(p.out, "Each provider uses your own account. Keys go in your system keychain, never in a file.")
	if len(c.Adapters) > 0 {
		fmt.Fprintf(p.out, "Already set up: %s\n", strings.Join(sortedKeys(c.Adapters), ", "))
	}

	p.step(1, "Claude Code (your Claude plan)")
	if _, ok := c.Adapters["claude-code"]; ok {
		fmt.Fprintln(p.out, "  Already added.")
	} else if path, err := exec.LookPath("claude"); err != nil {
		fmt.Fprintln(p.out, "  Not installed. To add it later: install Claude Code (https://code.claude.com),")
		fmt.Fprintln(p.out, "  then run `sidecar setup` again.")
	} else {
		fmt.Fprintf(p.out, "  Found %s\n", path)
		if p.yes("  Add Claude Code", true) {
			fmt.Fprintf(p.out, "\n%s\n\n", AnthropicRule)
			if p.yes("  Accept and continue", false) {
				c.Adapters["claude-code"] = config.AdapterConfig{Type: "claude-code", Path: path}
				if !cliSignedIn(path, "claude") && p.yes("  Claude Code doesn't look signed in. Sign in now (opens your browser)", true) {
					runInteractive(p.out, path, "auth", "login")
				}
			}
		}
	}

	p.step(2, "Codex (your ChatGPT plan)")
	if _, ok := c.Adapters["codex"]; ok {
		fmt.Fprintln(p.out, "  Already added.")
	} else if path, err := exec.LookPath("codex"); err != nil {
		fmt.Fprintln(p.out, "  Not installed. Skipping. (npm install -g @openai/codex, then `sidecar setup` again)")
	} else {
		fmt.Fprintf(p.out, "  Found %s\n", path)
		if p.yes("  Add Codex", false) {
			fmt.Fprintf(p.out, "\n%s\n\n", OpenAIRule)
			if p.yes("  Accept and continue", false) {
				c.Adapters["codex"] = config.AdapterConfig{Type: "codex", Path: path}
				if exec.Command(path, "login", "status").Run() != nil && p.yes("  Codex isn't signed in. Sign in now", true) {
					runInteractive(p.out, path, "login")
				}
			}
		}
	}

	p.step(3, "Models on this computer")
	if _, ok := c.Adapters["local"]; ok {
		fmt.Fprintln(p.out, "  Already added.")
	} else if reachable("http://127.0.0.1:11434/v1/models") {
		fmt.Fprintln(p.out, "  Found Ollama.")
		if p.yes("  Add it as `local`", true) {
			c.Adapters["local"] = config.AdapterConfig{Type: "openai-compatible", BaseURL: "http://127.0.0.1:11434/v1"}
		}
	} else if reachable("http://127.0.0.1:1234/v1/models") {
		fmt.Fprintln(p.out, "  Found LM Studio.")
		if p.yes("  Add it as `local`", true) {
			c.Adapters["local"] = config.AdapterConfig{Type: "openai-compatible", BaseURL: "http://127.0.0.1:1234/v1"}
		}
	} else {
		fmt.Fprintln(p.out, "  No Ollama or LM Studio running. Skipping.")
	}

	p.step(4, "Gemini (free API key from Google AI Studio)")
	if _, ok := c.Adapters["gemini"]; ok {
		fmt.Fprintln(p.out, "  Already added.")
	} else if p.yes("  Add a Gemini API key", false) {
		fmt.Fprintln(p.out, "  Get one at https://aistudio.google.com/apikey")
		if key := p.ask("  Paste the key", ""); key != "" {
			if err := config.SaveKey("gemini", key); err != nil {
				fmt.Fprintf(p.out, "  Couldn't save it in the keychain (%v). Skipping; you can set key = \"env:GEMINI_API_KEY\" by hand.\n", err)
			} else {
				c.Adapters["gemini"] = config.AdapterConfig{Type: "openai-compatible",
					BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", Key: "keychain"}
			}
		}
	}

	p.step(5, "Anything else that speaks the OpenAI API")
	for p.yes("  Add another server (OpenAI, Groq, OpenRouter, vLLM...)", false) {
		name := p.ask("  Short name, used as the model prefix", "")
		base := p.ask("  Base URL (usually ends in /v1)", "")
		if name == "" || base == "" || strings.ContainsAny(name, "/ ") || name == "preset" {
			fmt.Fprintln(p.out, "  Needs a name without spaces or slashes, and a base URL. Skipped.")
			continue
		}
		ac := config.AdapterConfig{Type: "openai-compatible", BaseURL: base}
		if key := p.ask("  API key (leave empty if none)", ""); key != "" {
			if err := config.SaveKey(name, key); err != nil {
				fmt.Fprintf(p.out, "  Couldn't save the key in the keychain: %v. Skipped.\n", err)
				continue
			}
			ac.Key = "keychain"
		}
		c.Adapters[name] = ac
	}

	if len(c.Adapters) == 0 {
		return nil, fmt.Errorf("no providers were added. Install Claude Code, Codex or Ollama, or have an API key ready, then run `sidecar setup` again")
	}
	if c.DefaultAdapter == "" {
		for _, pick := range []string{"claude-code", "codex", "local", "gemini"} {
			if _, ok := c.Adapters[pick]; ok {
				c.DefaultAdapter = pick
				break
			}
		}
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if err := c.Save(); err != nil {
		return nil, err
	}
	tok, err := config.Token()
	if err != nil {
		return nil, err
	}

	p.step(6, "Check")
	if p.yes("  Send one short test request to each provider (uses a little of each plan)", true) {
		r, cleanup, err := Build(c)
		if err != nil {
			fmt.Fprintf(p.out, "  %v\n", err)
		} else {
			for _, name := range r.Adapters() {
				fmt.Fprintf(p.out, "  %s: ", name)
				fmt.Fprintln(p.out, quickTest(r.Adapter(name), c.Adapters[name].Type))
			}
			cleanup()
		}
	}
	path, _ := config.Path()
	fmt.Fprintf(p.out, "\nSaved %s\n", path)
	return &Result{Config: c, Token: tok}, nil
}

// quickTest sends one tiny request and describes the outcome in a line.
func quickTest(a core.Adapter, typ string) string {
	model := "sonnet"
	switch typ {
	case "codex":
		model = "default"
	case "openai-compatible":
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		ms, err := a.Models(ctx)
		cancel()
		if err != nil {
			return "can't list models: " + err.Error()
		}
		if len(ms) == 0 {
			return "reachable, but it lists no models"
		}
		model = strings.TrimPrefix(ms[0].ID, a.Name()+"/")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	start := time.Now()
	res, err := a.Run(ctx, &core.Request{Model: model, Messages: []core.Message{core.TextMessage("user", "Reply with the single word OK.")}}, nil)
	if err != nil {
		return "FAILED: " + err.Error()
	}
	return fmt.Sprintf("OK (%s answered %q in %s)", model, strings.TrimSpace(res.Text), time.Since(start).Round(100*time.Millisecond))
}

// cliSignedIn guesses whether a CLI is signed in without using any plan.
func cliSignedIn(path, kind string) bool {
	if kind == "claude" {
		out, err := exec.Command(path, "auth", "status").CombinedOutput()
		return err == nil && !strings.Contains(strings.ToLower(string(out)), "not logged in")
	}
	return exec.Command(path, "login", "status").Run() == nil
}

func runInteractive(out io.Writer, path string, args ...string) {
	cmd := exec.Command(path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(out, "  Sign-in didn't finish (%v). You can run `%s %s` yourself later.\n", err, path, strings.Join(args, " "))
	}
}

func reachable(url string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func sortedKeys(m map[string]config.AdapterConfig) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// Yes asks a yes-or-no question.
func (p *Prompter) Yes(q string, def bool) bool { return p.yes(q, def) }

// QuickTest sends one tiny request to a and describes the outcome in a line.
func QuickTest(a core.Adapter, typ string) string { return quickTest(a, typ) }

// SignedIn guesses whether the claude or codex CLI at path is signed in.
func SignedIn(path, kind string) bool { return cliSignedIn(path, kind) }

// Reachable reports whether a GET to url answers 200 within a moment.
func Reachable(url string) bool { return reachable(url) }
