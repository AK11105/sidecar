package router

import (
	"testing"

	"github.com/AK11105/sidecar/internal/core"
	"github.com/AK11105/sidecar/internal/testutil"
)

func TestResolve(t *testing.T) {
	cc := &testutil.Fake{NameValue: "claude-code"}
	loc := &testutil.Fake{NameValue: "local"}
	r := New(map[string]core.Adapter{"claude-code": cc, "local": loc},
		map[string]Preset{"p": {Model: "local/qwen3", System: "P"}}, "claude-code")

	cases := map[string]struct{ adapter, model string }{
		"claude-code/sonnet": {"claude-code", "sonnet"},
		"local/qwen3":        {"local", "qwen3"},
		"claude-sonnet-5":    {"claude-code", "claude-sonnet-5"},
		"preset/p":           {"local", "qwen3"},
	}
	for in, want := range cases {
		tg, err := r.Resolve(in)
		if err != nil || tg.Adapter.Name() != want.adapter || tg.Model != want.model {
			t.Errorf("Resolve(%q) = %v, %v", in, tg, err)
		}
	}
	tg, _ := r.Resolve("preset/p")
	req := &core.Request{System: "mine"}
	tg.Apply(req)
	if req.System != "P\n\nmine" || req.Model != "qwen3" {
		t.Errorf("Apply gave %+v", req)
	}
	if _, err := New(map[string]core.Adapter{"local": loc}, nil, "").Resolve("gpt-x"); err == nil {
		t.Error("bare name with no default adapter should fail")
	}
}
