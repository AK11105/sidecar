// Package sched limits how many requests run at once on each adapter and
// pauses an adapter after it reports a usage limit.
package sched

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

// DefaultCooldown is used when a limit error gives no reset time.
const DefaultCooldown = 60 * time.Second

// Limited wraps an adapter with a concurrency cap, a queue timeout and a cooldown.
type Limited struct {
	core.Adapter
	sem          chan struct{}
	queueTimeout time.Duration
	now          func() time.Time

	mu    sync.Mutex
	until time.Time
}

// Wrap caps a at n requests at once (1 when n < 1). A request waits at most
// queueTimeout for a free slot.
func Wrap(a core.Adapter, n int, queueTimeout time.Duration) *Limited {
	if n < 1 {
		n = 1
	}
	return &Limited{Adapter: a, sem: make(chan struct{}, n), queueTimeout: queueTimeout, now: time.Now}
}

// CoolingUntil reports when a running cooldown ends, or the zero time.
func (l *Limited) CoolingUntil() time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.now().Before(l.until) {
		return l.until
	}
	return time.Time{}
}

func (l *Limited) Run(ctx context.Context, req *core.Request, emit core.Emit) (*core.Result, error) {
	if err := l.acquire(ctx); err != nil {
		return nil, err
	}
	defer l.release()
	res, err := l.Adapter.Run(ctx, req, emit)
	l.noteLimit(err)
	return res, err
}

// CanResume reports whether the wrapped adapter can continue its own conversations.
func (l *Limited) CanResume() bool {
	r, ok := l.Adapter.(core.Resumer)
	return ok && r.CanResume()
}

// RunResume runs a session turn on the wrapped adapter, under the same cap and cooldown.
func (l *Limited) RunResume(ctx context.Context, req *core.Request, id, workDir string, emit core.Emit) (*core.Result, string, error) {
	r, ok := l.Adapter.(core.Resumer)
	if !ok {
		return nil, "", core.Errorf(http.StatusInternalServerError, "api_error", "%s cannot resume sessions", l.Name())
	}
	if err := l.acquire(ctx); err != nil {
		return nil, "", err
	}
	defer l.release()
	res, newID, err := r.RunResume(ctx, req, id, workDir, emit)
	l.noteLimit(err)
	return res, newID, err
}

func (l *Limited) acquire(ctx context.Context) error {
	if until := l.CoolingUntil(); !until.IsZero() {
		return &core.Error{Status: http.StatusTooManyRequests, Type: "rate_limit_error",
			Message:    l.Name() + " is paused after a usage limit until " + until.Format(time.RFC3339),
			RetryAfter: until.Sub(l.now())}
	}
	timer := time.NewTimer(l.queueTimeout)
	defer timer.Stop()
	select {
	case l.sem <- struct{}{}:
		return nil
	case <-timer.C:
		return &core.Error{Status: http.StatusTooManyRequests, Type: "rate_limit_error",
			Message: l.Name() + " is busy; no slot came free in time", RetryAfter: 5 * time.Second}
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *Limited) release() { <-l.sem }

// noteLimit starts a cooldown when err is a usage-limit error.
func (l *Limited) noteLimit(err error) {
	e, ok := err.(*core.Error)
	if !ok || e.Status != http.StatusTooManyRequests {
		return
	}
	d := e.RetryAfter
	if d <= 0 {
		d = DefaultCooldown
	}
	l.mu.Lock()
	l.until = l.now().Add(d)
	l.mu.Unlock()
}
