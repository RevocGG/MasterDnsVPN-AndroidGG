package client

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"masterdnsvpn-go/internal/config"
)

func TestRankedPersistenceWriterFlushesOnceAndSkipsUnchangedSnapshot(t *testing.T) {
	var saves atomic.Int32
	ranked := []config.ResolverAddress{{IP: "1.1.1.1", Port: 53}}
	writer := newRankedPersistenceWriter(RankedPersistenceConfig{
		Enabled: true, ResolversPath: "resolvers.txt", CoalesceDelay: time.Hour,
		MaxDirtyWait: time.Hour,
	}, nil, func(int) []config.ResolverAddress { return ranked }, func(string, []config.ResolverAddress) error {
		saves.Add(1)
		return nil
	})
	defer writer.Close()

	writer.NotifyDirty()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := writer.Flush(ctx); err != nil {
		t.Fatalf("first flush failed: %v", err)
	}
	if got := saves.Load(); got != 1 {
		t.Fatalf("save calls=%d, want 1", got)
	}

	writer.NotifyDirty()
	if err := writer.Flush(ctx); err != nil {
		t.Fatalf("unchanged flush failed: %v", err)
	}
	if got := saves.Load(); got != 1 {
		t.Fatalf("unchanged snapshot was written again: saves=%d", got)
	}
}

func TestRankedPersistenceWriterDoesNotEraseRankingsBeforeQualification(t *testing.T) {
	var saves atomic.Int32
	writer := newRankedPersistenceWriter(RankedPersistenceConfig{
		Enabled: true, ResolversPath: "resolvers.txt", CoalesceDelay: time.Hour,
		MaxDirtyWait: time.Hour,
	}, nil, func(int) []config.ResolverAddress { return nil }, func(string, []config.ResolverAddress) error {
		saves.Add(1)
		return nil
	})
	defer writer.Close()

	writer.NotifyDirty()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := writer.Flush(ctx); err != nil {
		t.Fatalf("flush failed: %v", err)
	}
	if got := saves.Load(); got != 0 {
		t.Fatalf("empty ranking should preserve the existing resolver file; save calls=%d", got)
	}
}
