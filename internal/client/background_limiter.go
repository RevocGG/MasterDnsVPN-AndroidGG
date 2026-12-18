package client

import (
	"context"
	"sync"
	"time"
)

// BackgroundQueryLimiter spaces non-interactive probes so resolver recovery
// cannot create a burst of network work on mobile links.
type BackgroundQueryLimiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

func NewBackgroundQueryLimiter(interval time.Duration) *BackgroundQueryLimiter {
	if interval < 0 {
		interval = 0
	}
	return &BackgroundQueryLimiter{interval: interval}
}

func (l *BackgroundQueryLimiter) Acquire(ctx context.Context) error {
	if l == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	l.mu.Lock()
	interval := l.interval
	now := time.Now()
	due := now
	if l.next.After(now) {
		due = l.next
	}
	l.next = due.Add(interval)
	l.mu.Unlock()
	if wait := time.Until(due); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	return ctx.Err()
}
