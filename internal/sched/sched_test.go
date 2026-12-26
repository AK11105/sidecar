package sched

import (
	"context"
	"testing"
	"time"

	"github.com/AK11105/sidecar/internal/core"
	"github.com/AK11105/sidecar/internal/testutil"
)

func TestCooldownAfterLimit(t *testing.T) {
	f := &testutil.Fake{NameValue: "x", Err: &core.Error{Status: 429, Type: "rate_limit_error", Message: "limit", RetryAfter: time.Hour}}
	l := Wrap(f, 1, time.Second)
	req := &core.Request{Messages: []core.Message{core.TextMessage("user", "x")}}
	if _, err := l.Run(context.Background(), req, nil); err == nil {
		t.Fatal("want the limit error")
	}
	f.Err = nil
	f.Replies = []string{"ok"}
	_, err := l.Run(context.Background(), req, nil)
	e, ok := err.(*core.Error)
	if !ok || e.Status != 429 || e.RetryAfter <= 0 {
		t.Fatalf("want a cooldown 429, got %v", err)
	}
	if len(f.Requests) != 1 {
		t.Errorf("adapter was called during the cooldown")
	}
}
