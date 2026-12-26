// Package setup builds Sidecar's adapters from the config, and runs the
// interactive setup and the doctor checks.
package setup

import (
	"fmt"
	"time"

	"github.com/AK11105/sidecar/internal/config"
	"github.com/AK11105/sidecar/internal/core"
	"github.com/AK11105/sidecar/internal/providers/claudecode"
	"github.com/AK11105/sidecar/internal/providers/openaicompat"
	"github.com/AK11105/sidecar/internal/router"
	"github.com/AK11105/sidecar/internal/sched"
)

// QueueTimeout is how long a request waits for a free slot on an adapter.
const QueueTimeout = 2 * time.Minute

// DefaultConcurrency is the cap per adapter type when the config sets none.
func DefaultConcurrency(typ string) int {
	if typ == "claude-code" {
		return 2
	}
	return 8
}

// Build makes the router: every adapter wrapped with its cap and cooldown,
// and every preset loaded.
func Build(c *config.Config) (*router.Router, error) {
	adapters := map[string]core.Adapter{}
	for name, ac := range c.Adapters {
		var a core.Adapter
		switch ac.Type {
		case "claude-code":
			a = claudecode.New(name, ac.Path)
		case "openai-compatible":
			key, err := config.ResolveKey(name, ac.Key)
			if err != nil {
				return nil, err
			}
			oa := openaicompat.New(name, ac.BaseURL, key, nil)
			if ac.NativeSchema != nil {
				oa.NativeSchema = *ac.NativeSchema
			}
			a = oa
		default:
			return nil, fmt.Errorf("adapter %q: unknown type %q", name, ac.Type)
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
			return nil, fmt.Errorf("preset %q: %w", name, err)
		}
		retries := -1
		if pc.Retries != nil {
			retries = *pc.Retries
		}
		presets[name] = router.Preset{Model: pc.Model, System: pc.System, Schema: s, Retries: retries}
	}
	return router.New(adapters, presets, c.DefaultAdapter), nil
}
