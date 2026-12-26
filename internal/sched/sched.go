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
	if until := l.CoolingUntil(); !until.IsZero() {
		return nil, &core.Error{Status: http.StatusTooManyRequests, Type: "rate_limit_error",
			Message:    l.Name() + " is paused after a usage limit until " + until.Format(time.RFC3339),
			RetryAfter: until.Sub(l.now())}
	}
	timer := time.NewTimer(l.queueTimeout)
	defer timer.Stop()
	select {
	case l.sem <- struct{}{}:
	case <-timer.C:
		return nil, &core.Error{Status: http.StatusTooManyRequests, Type: "rate_limit_error",
			Message: l.Name() + " is busy; no slot came free in time", RetryAfter: 5 * time.Second}
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-l.sem }()

	res, err := l.Adapter.Run(ctx, req, emit)
	if e, ok := err.(*core.Error); ok && e.Status == http.StatusTooManyRequests {
		d := e.RetryAfter
		if d <= 0 {
			d = DefaultCooldown
		}
		l.mu.Lock()
		l.until = l.now().Add(d)
		l.mu.Unlock()
	}
	return res, err
}
