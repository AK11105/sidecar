// Package setup builds Sidecar's adapters from the config, and runs the
// interactive setup and the doctor checks.
package setup

import (
	"fmt"
	"time"

	"github.com/AK11105/sidecar/internal/config"
	"github.com/AK11105/sidecar/internal/core"
	"github.com/AK11105/sidecar/internal/providers/claudecode"
	"github.com/AK11105/sidecar/internal/providers/codex"
	"github.com/AK11105/sidecar/internal/providers/openaicompat"
	"github.com/AK11105/sidecar/internal/router"
	"github.com/AK11105/sidecar/internal/sched"
)

// QueueTimeout is how long a request waits for a free slot on an adapter.
const QueueTimeout = 2 * time.Minute

// DefaultConcurrency is the cap per adapter type when the config sets none.
func DefaultConcurrency(typ string) int {
	switch typ {
	case "claude-code":
		return 2
	case "codex":
		return 1
	}
	return 8
}

// Build makes the router: every adapter wrapped with its cap and cooldown,
// and every preset loaded. Call the returned func on shutdown.
func Build(c *config.Config) (*router.Router, func(), error) {
	adapters := map[string]core.Adapter{}
	var closers []func()
	cleanup := func() {
		for _, f := range closers {
			f()
		}
	}
	for name, ac := range c.Adapters {
		var a core.Adapter
		switch ac.Type {
		case "claude-code":
			cc := claudecode.New(name, ac.Path)
			if ac.Warm > 0 {
				cc.SetWarm(ac.Warm)
				closers = append(closers, cc.Close)
			}
			a = cc
		case "codex":
			cx := codex.New(name, ac.Path)
			cx.IgnoreUserConfig = ac.IgnoreUserConfig
			a = cx
		case "openai-compatible":
			key, err := config.ResolveKey(name, ac.Key)
			if err != nil {
				cleanup()
				return nil, nil, err
			}
			oa := openaicompat.New(name, ac.BaseURL, key, nil)
			if ac.NativeSchema != nil {
				oa.NativeSchema = *ac.NativeSchema
			}
			a = oa
		default:
			cleanup()
			return nil, nil, fmt.Errorf("adapter %q: unknown type %q", name, ac.Type)
		}
		n := ac.Concurrency
		if n == 0 {
			n = DefaultConcurrency(ac.Type)
		}
		adapters[name] = sched.Wrap(a, n, QueueTimeout)
	}
	presets := map[string]router.Preset{}
	for name, pc := range c.Presets {
		s, err := config.PresetSchema(pc)
		if err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("preset %q: %w", name, err)
		}
		retries := -1
		if pc.Retries != nil {
			retries = *pc.Retries
		}
		presets[name] = router.Preset{Model: pc.Model, System: pc.System, Schema: s, Retries: retries}
	}
	return router.New(adapters, presets, c.DefaultAdapter), cleanup, nil
}
