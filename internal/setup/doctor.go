package setup

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/AK11105/sidecar/internal/config"
	"github.com/AK11105/sidecar/internal/core"
)

// Doctor checks the config and each adapter. With live set it also sends one
// tiny request to each adapter, which uses a little of the plan or quota.
func Doctor(out io.Writer, live bool) error {
	c, err := config.Load()
	if err != nil {
		fmt.Fprintf(out, "config: %v\n", err)
		return err
	}
	path, _ := config.Path()
	fmt.Fprintf(out, "config: %s (%d adapters, %d presets)\n", path, len(c.Adapters), len(c.Presets))
	if !strings.HasPrefix(c.Listen, "127.0.0.1:") && !strings.HasPrefix(c.Listen, "localhost:") && !strings.HasPrefix(c.Listen, "[::1]:") {
		fmt.Fprintf(out, "warning: listen is %s, which is not localhost\n", c.Listen)
	}
	r, cleanup, err := Build(c)
	if err == nil {
		defer cleanup()
	}
	if err != nil {
		fmt.Fprintf(out, "adapters: %v\n", err)
		return err
	}
	failed := 0
	for _, name := range r.Adapters() {
		ac := c.Adapters[name]
		if ac.Type == "claude-code" {
			bin := ac.Path
			if bin == "" {
				bin = "claude"
			}
			v, err := exec.Command(bin, "--version").Output()
			if err != nil {
				fmt.Fprintf(out, "%s: claude not runnable: %v\n", name, err)
				failed++
				continue
			}
			fmt.Fprintf(out, "%s: Claude Code %s\n", name, strings.TrimSpace(string(v)))
		}
		if ac.Type == "codex" {
			bin := ac.Path
			if bin == "" {
				bin = "codex"
			}
			v, err := exec.Command(bin, "--version").Output()
			if err != nil {
				fmt.Fprintf(out, "%s: codex not runnable: %v\n", name, err)
				failed++
				continue
			}
			fmt.Fprintf(out, "%s: %s\n", name, strings.TrimSpace(string(v)))
			if err := exec.Command(bin, "login", "status").Run(); err != nil {
				fmt.Fprintf(out, "%s: Codex is not signed in; run `codex login`\n", name)
				failed++
				continue
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		ms, err := r.Adapter(name).Models(ctx)
		cancel()
		if err != nil {
			fmt.Fprintf(out, "%s: listing models failed: %v\n", name, err)
			failed++
			continue
		}
		fmt.Fprintf(out, "%s: %d models\n", name, len(ms))
		if live && len(ms) > 0 {
			model := ms[0].ID[len(name)+1:]
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			res, err := r.Adapter(name).Run(ctx, &core.Request{Model: model,
				Messages: []core.Message{core.TextMessage("user", "Reply with the single word OK.")}}, nil)
			cancel()
			if err != nil {
				fmt.Fprintf(out, "%s: test request failed: %v\n", name, err)
				failed++
				continue
			}
			fmt.Fprintf(out, "%s: test request answered %q (%d tokens in, %d out)\n", name,
				strings.TrimSpace(res.Text), res.Usage.InputTokens, res.Usage.OutputTokens)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d adapter checks failed", failed)
	}
	return nil
}
