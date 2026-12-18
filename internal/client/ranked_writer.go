package client

import (
	"context"
	"fmt"
	"sync"
	"time"

	"masterdnsvpn-go/internal/config"
	"masterdnsvpn-go/internal/logger"
)

// RankedPersistenceConfig controls coalescing and retry behavior for resolver rankings.
type RankedPersistenceConfig struct {
	Enabled          bool
	ResolversPath    string
	MaxRanked        int
	CoalesceDelay    time.Duration
	MaxDirtyWait     time.Duration
	MinWriteInterval time.Duration
	RetryBackoff     time.Duration
	MaxRetryBackoff  time.Duration
}

// RankedPersistenceWriter serializes ranking snapshots and file updates.
type RankedPersistenceWriter struct {
	cfg        RankedPersistenceConfig
	log        *logger.Logger
	snapshotFn func(int) []config.ResolverAddress
	saveFn     func(string, []config.ResolverAddress) error
	notifyCh   chan struct{}
	flushCh    chan chan error
	closeCh    chan struct{}
	doneCh     chan struct{}
	mu         sync.Mutex
	revision   uint64
	closed     bool
	closeOnce  sync.Once
}

func newRankedPersistenceWriter(cfg RankedPersistenceConfig, log *logger.Logger, snapshotFn func(int) []config.ResolverAddress, saveFn func(string, []config.ResolverAddress) error) *RankedPersistenceWriter {
	if cfg.CoalesceDelay <= 0 {
		cfg.CoalesceDelay = 200 * time.Millisecond
	}
	if cfg.MaxDirtyWait <= 0 {
		cfg.MaxDirtyWait = 2 * time.Second
	}
	if cfg.MinWriteInterval < 0 {
		cfg.MinWriteInterval = 0
	} else if cfg.MinWriteInterval == 0 {
		cfg.MinWriteInterval = 30 * time.Second
	}
	if cfg.RetryBackoff <= 0 {
		cfg.RetryBackoff = 500 * time.Millisecond
	}
	if cfg.MaxRetryBackoff <= 0 {
		cfg.MaxRetryBackoff = 4 * time.Second
	}
	if saveFn == nil {
		saveFn = config.UpdateResolversFileWithRanked
	}
	w := &RankedPersistenceWriter{
		cfg: cfg, log: log, snapshotFn: snapshotFn, saveFn: saveFn,
		notifyCh: make(chan struct{}, 1), flushCh: make(chan chan error),
		closeCh: make(chan struct{}), doneCh: make(chan struct{}),
	}
	if !cfg.Enabled || cfg.ResolversPath == "" || snapshotFn == nil {
		close(w.doneCh)
	} else {
		go w.run()
	}
	return w
}

func (w *RankedPersistenceWriter) NotifyDirty() {
	if w == nil || !w.cfg.Enabled {
		return
	}
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.revision++
	w.mu.Unlock()
	select {
	case w.notifyCh <- struct{}{}:
	default:
	}
}

func (w *RankedPersistenceWriter) run() {
	defer close(w.doneCh)
	var timer *time.Timer
	var timerCh <-chan time.Time
	var firstDirty time.Time
	var lastWrite time.Time
	var lastWritten []config.ResolverAddress
	var writtenRevision uint64
	dirty := false
	backoff := w.cfg.RetryBackoff
	var retryAt time.Time

	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		}
		timerCh = nil
	}
	schedule := func() {
		if !dirty {
			stopTimer()
			return
		}
		due := time.Now().Add(w.cfg.CoalesceDelay)
		if maxDue := firstDirty.Add(w.cfg.MaxDirtyWait); maxDue.Before(due) {
			due = maxDue
		}
		if w.cfg.MinWriteInterval > 0 && !lastWrite.IsZero() {
			if minDue := lastWrite.Add(w.cfg.MinWriteInterval); minDue.After(due) {
				due = minDue
			}
		}
		if retryAt.After(due) {
			due = retryAt
		}
		wait := time.Until(due)
		if wait < 0 {
			wait = 0
		}
		if timer == nil {
			timer = time.NewTimer(wait)
		} else {
			stopTimer()
			timer.Reset(wait)
		}
		timerCh = timer.C
	}
	save := func() error {
		w.mu.Lock()
		revision := w.revision
		w.mu.Unlock()
		if revision <= writtenRevision {
			dirty = false
			return nil
		}
		ranked := w.snapshotFn(max(32, w.cfg.MaxRanked))
		if len(ranked) == 0 {
			writtenRevision = revision
			w.mu.Lock()
			dirty = w.revision > writtenRevision
			w.mu.Unlock()
			if !dirty {
				firstDirty = time.Time{}
			}
			return nil
		}
		if endpointOrdersEqual(ranked, lastWritten) {
			writtenRevision = revision
			w.mu.Lock()
			dirty = w.revision > writtenRevision
			w.mu.Unlock()
			if !dirty {
				firstDirty = time.Time{}
			}
			retryAt = time.Time{}
			return nil
		}
		if err := w.saveFn(w.cfg.ResolversPath, ranked); err != nil {
			if w.log != nil {
				w.log.Warnf("Could not save ranked resolvers: %v", err)
			}
			retryAt = time.Now().Add(backoff)
			backoff *= 2
			if backoff > w.cfg.MaxRetryBackoff {
				backoff = w.cfg.MaxRetryBackoff
			}
			return err
		}
		lastWritten = append(lastWritten[:0], ranked...)
		lastWrite = time.Now()
		writtenRevision = revision
		w.mu.Lock()
		dirty = w.revision > writtenRevision
		w.mu.Unlock()
		if !dirty {
			firstDirty = time.Time{}
		}
		retryAt = time.Time{}
		backoff = w.cfg.RetryBackoff
		return nil
	}

	for {
		select {
		case <-w.notifyCh:
			if !dirty {
				firstDirty = time.Now()
			}
			dirty = true
			schedule()
		case waiter := <-w.flushCh:
			stopTimer()
			waiter <- save()
			if dirty {
				schedule()
			}
		case <-timerCh:
			timerCh = nil
			_ = save()
			if dirty {
				schedule()
			}
		case <-w.closeCh:
			stopTimer()
			for {
				select {
				case <-w.notifyCh:
					if !dirty {
						firstDirty = time.Now()
					}
					dirty = true
				default:
					_ = save()
					return
				}
			}
		}
	}
}

// Flush persists the latest dirty snapshot or returns when the writer is idle.
func (w *RankedPersistenceWriter) Flush(ctx context.Context) error {
	if w == nil || !w.cfg.Enabled || w.cfg.ResolversPath == "" {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	w.mu.Lock()
	closed := w.closed
	w.mu.Unlock()
	if closed {
		return fmt.Errorf("ranked writer is closed")
	}
	result := make(chan error, 1)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-w.doneCh:
		return nil
	case w.flushCh <- result:
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-result:
		return err
	}
}

// Close stops the writer after one final best-effort save and waits for it to exit.
func (w *RankedPersistenceWriter) Close() {
	if w == nil {
		return
	}
	w.closeOnce.Do(func() {
		w.mu.Lock()
		w.closed = true
		w.mu.Unlock()
		select {
		case <-w.doneCh:
			return
		default:
		}
		close(w.closeCh)
		select {
		case <-w.doneCh:
		case <-time.After(2 * time.Second):
			if w.log != nil {
				w.log.Warnf("Ranked resolver shutdown flush exceeded 2 seconds")
			}
		}
	})
}

func endpointOrdersEqual(a, b []config.ResolverAddress) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
