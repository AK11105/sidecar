// Package testutil has a scripted adapter for tests.
package testutil

import (
	"context"
	"sync"

	"github.com/AK11105/sidecar/internal/core"
)

// Fake answers with the next scripted reply each time Run is called.
type Fake struct {
	NameValue string
	Replies   []string
	Err       error

	mu       sync.Mutex
	Requests []*core.Request
}

func (f *Fake) Name() string    { return f.NameValue }
func (f *Fake) Harness() string { return "raw" }

func (f *Fake) Models(ctx context.Context) ([]core.ModelInfo, error) {
	return []core.ModelInfo{{ID: f.NameValue + "/m1", Harness: "raw"}}, nil
}

func (f *Fake) Run(ctx context.Context, req *core.Request, emit core.Emit) (*core.Result, error) {
	f.mu.Lock()
	f.Requests = append(f.Requests, req.Clone())
	n := len(f.Requests)
	f.mu.Unlock()
	if f.Err != nil {
		return nil, f.Err
	}
	text := f.Replies[len(f.Replies)-1]
	if n <= len(f.Replies) {
		text = f.Replies[n-1]
	}
	if emit != nil {
		for _, part := range []string{text[:len(text)/2], text[len(text)/2:]} {
			if part != "" {
				emit(part)
			}
		}
	}
	return &core.Result{Text: text, StopReason: "end_turn", Usage: core.Usage{InputTokens: 10, OutputTokens: 5}}, nil
}
