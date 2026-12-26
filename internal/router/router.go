// Package router turns a model name into an adapter and a backend model.
// Names are "adapter/model", "preset/name", or a bare model name, which goes
// to the default adapter. There is no automatic switching between providers.
package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/AK11105/sidecar/internal/core"
)

// Preset is a saved model, system prompt and schema, called as preset/<name>.
type Preset struct {
	Model   string
	System  string
	Schema  json.RawMessage
	Retries int // < 0 means the default
}

// Router holds the configured adapters and presets.
type Router struct {
	adapters map[string]core.Adapter
	presets  map[string]Preset
	def      string
}

// New builds a router. def names the adapter for bare model names; it may be empty.
func New(adapters map[string]core.Adapter, presets map[string]Preset, def string) *Router {
	if presets == nil {
		presets = map[string]Preset{}
	}
	return &Router{adapters: adapters, presets: presets, def: def}
}

// Adapters lists adapter names in order.
func (r *Router) Adapters() []string {
	names := make([]string, 0, len(r.adapters))
	for n := range r.adapters {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Adapter returns the adapter with that name.
func (r *Router) Adapter(name string) core.Adapter { return r.adapters[name] }

// Presets lists preset names in order.
func (r *Router) Presets() []string {
	names := make([]string, 0, len(r.presets))
	for n := range r.presets {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Target is a resolved model name.
type Target struct {
	Adapter core.Adapter
	Model   string  // the backend's model name
	Preset  *Preset // set when the name was preset/<name>
}

// Resolve looks a model name up.
func (r *Router) Resolve(model string) (*Target, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, core.Errorf(http.StatusBadRequest, "invalid_request_error", "model is required")
	}
	if name, ok := strings.CutPrefix(model, "preset/"); ok {
		p, ok := r.presets[name]
		if !ok {
			return nil, core.Errorf(http.StatusNotFound, "not_found_error", "no preset named %q", name)
		}
		if strings.HasPrefix(p.Model, "preset/") {
			return nil, core.Errorf(http.StatusBadRequest, "invalid_request_error", "preset %q points at another preset", name)
		}
		t, err := r.Resolve(p.Model)
		if err != nil {
			return nil, fmt.Errorf("preset %q: %w", name, err)
		}
		pp := p
		t.Preset = &pp
		return t, nil
	}
	if prefix, rest, ok := strings.Cut(model, "/"); ok {
		if a, ok := r.adapters[prefix]; ok {
			return &Target{Adapter: a, Model: rest}, nil
		}
	}
	if r.def != "" {
		if a, ok := r.adapters[r.def]; ok {
			return &Target{Adapter: a, Model: model}, nil
		}
	}
	return nil, core.Errorf(http.StatusNotFound, "not_found_error",
		"no adapter for model %q; use adapter/model, for example %s", model, r.example())
}

func (r *Router) example() string {
	for _, n := range r.Adapters() {
		return n + "/<model>"
	}
	return "claude-code/sonnet"
}

// Apply merges a preset into a request: the preset's system prompt comes
// first, and the request's own schema wins over the preset's.
func (t *Target) Apply(req *core.Request) {
	req.Model = t.Model
	if t.Preset == nil {
		return
	}
	if t.Preset.System != "" {
		if req.System != "" {
			req.System = t.Preset.System + "\n\n" + req.System
		} else {
			req.System = t.Preset.System
		}
	}
	if len(req.Schema) == 0 && len(t.Preset.Schema) > 0 {
		req.Schema = t.Preset.Schema
	}
}
