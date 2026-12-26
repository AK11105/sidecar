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
)

// AnthropicRule is shown before the Claude Code adapter is turned on.
const AnthropicRule = `Claude Code uses your own Claude login. Anthropic's terms say that login is for
ordinary use of Claude Code by you. Do not share this Sidecar with other people or
route their requests through it. Sidecar runs the unmodified claude program and
never reads its login files.
Details: https://code.claude.com/docs/en/legal-and-compliance`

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

// Run is the interactive `sidecar setup`.
func Run(p *Prompter) error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	fmt.Fprintln(p.out, "Sidecar setup. Each provider uses your own account; Sidecar keeps keys in the system keychain.")

	// Claude Code
	if path, err := exec.LookPath("claude"); err == nil {
		fmt.Fprintf(p.out, "\nFound Claude Code at %s.\n", path)
		if p.yes("Add Claude Code as an adapter", true) {
			fmt.Fprintf(p.out, "\n%s\n\n", AnthropicRule)
			if p.yes("Do you accept this and want to continue", false) {
				c.Adapters["claude-code"] = config.AdapterConfig{Type: "claude-code"}
				if c.DefaultAdapter == "" {
					c.DefaultAdapter = "claude-code"
				}
				if p.yes("Sign in to Claude Code now (runs `claude auth login`)", false) {
					cmd := exec.Command(path, "auth", "login")
					cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
					if err := cmd.Run(); err != nil {
						fmt.Fprintf(p.out, "Sign-in did not finish: %v\n", err)
					}
				}
			}
		}
	} else {
		fmt.Fprintln(p.out, "\nClaude Code is not installed; skipping it. Install it and run setup again to add it.")
	}

	// Ollama
	if reachable("http://127.0.0.1:11434/v1/models") {
		fmt.Fprintln(p.out, "\nFound Ollama on this computer.")
		if p.yes("Add Ollama as the adapter named local", true) {
			c.Adapters["local"] = config.AdapterConfig{Type: "openai-compatible", BaseURL: "http://127.0.0.1:11434/v1"}
		}
	}

	// Gemini through its OpenAI-compatible endpoint
	if p.yes("\nAdd a Gemini API key (free from Google AI Studio)", false) {
		key := p.ask("Paste the key", "")
		if key != "" {
			if err := config.SaveKey("gemini", key); err != nil {
				fmt.Fprintf(p.out, "Could not save the key in the keychain: %v\n", err)
			} else {
				c.Adapters["gemini"] = config.AdapterConfig{Type: "openai-compatible",
					BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", Key: "keychain"}
			}
		}
	}

	// Any other OpenAI-compatible server
	for p.yes("\nAdd another OpenAI-compatible server (LM Studio, OpenAI, ...)", false) {
		name := p.ask("Short name for it, used as the model prefix", "")
		base := p.ask("Base URL, ending in /v1", "")
		if name == "" || base == "" {
			continue
		}
		ac := config.AdapterConfig{Type: "openai-compatible", BaseURL: base}
		if key := p.ask("API key (leave empty if none)", ""); key != "" {
			if err := config.SaveKey(name, key); err != nil {
				fmt.Fprintf(p.out, "Could not save the key in the keychain: %v\n", err)
				continue
			}
			ac.Key = "keychain"
		}
		c.Adapters[name] = ac
	}

	if err := c.Validate(); err != nil {
		return err
	}
	if err := c.Save(); err != nil {
		return err
	}
	tok, err := config.Token()
	if err != nil {
		return err
	}
	path, _ := config.Path()
	fmt.Fprintf(p.out, "\nSaved %s.\nStart Sidecar with `sidecar serve`, then use:\n  base URL: http://%s\n  token:    %s\n", path, c.Listen, tok)
	fmt.Fprintln(p.out, "Run `sidecar doctor` to check each adapter.")
	return nil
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
