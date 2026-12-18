package client

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type MTUProbeResult struct {
	Success       bool
	UploadBytes   int
	UploadChars   int
	DownloadBytes int
	ResolveTime   time.Duration
	RejectReason  string
}

type ResolverProber interface {
	ProbeMTU(context.Context, Connection, int) (MTUProbeResult, error)
	ProbeBurst(context.Context, Connection, int, int, int, time.Duration) BurstProbeResult
}

type DiscoveryConfig struct {
	FastStart              bool
	TargetResolvers        int
	Parallelism            int
	MaxActiveResolvers     int
	MicroBurstEnabled      bool
	MicroBurstPacketCount  int
	MicroBurstParallelism  int
	MicroBurstTimeout      time.Duration
	MaxBurstLossRatio      float64
	MinBurstThroughputKBps float64
	Domains                []string
	UploadCaps             map[string]int
	OnMTUSuccess           func(Connection)
}

type DiscoveryEngine struct {
	cfg        DiscoveryConfig
	prober     ResolverProber
	pool       *ResolverPool
	burstSlots chan struct{}
}

func NewDiscoveryEngine(cfg DiscoveryConfig, prober ResolverProber, pool *ResolverPool) *DiscoveryEngine {
	if cfg.TargetResolvers < 1 {
		cfg.TargetResolvers = 1
	}
	if cfg.Parallelism < 1 {
		cfg.Parallelism = 1
	}
	if cfg.MicroBurstPacketCount < 2 {
		cfg.MicroBurstPacketCount = 6
	}
	if cfg.MicroBurstParallelism < 1 {
		cfg.MicroBurstParallelism = 1
	}
	if cfg.MicroBurstTimeout <= 0 {
		cfg.MicroBurstTimeout = 3 * time.Second
	}
	if cfg.MaxBurstLossRatio < 0 || cfg.MaxBurstLossRatio > 1 {
		cfg.MaxBurstLossRatio = .2
	}
	return &DiscoveryEngine{cfg: cfg, prober: prober, pool: pool, burstSlots: make(chan struct{}, cfg.MicroBurstParallelism)}
}

// Run performs MTU discovery, optional burst qualification, and FastStart.
// Probes acquire generation-bound pool leases, so cancelled or stale workers
// cannot overwrite newer lifecycle decisions.
func (e *DiscoveryEngine) Run(ctx context.Context, candidates ...[]Connection) error {
	if e == nil || e.pool == nil || e.prober == nil {
		return ErrNoValidConnections
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	list := e.pool.AllConnections()
	if len(candidates) > 0 && len(candidates[0]) > 0 {
		list = candidates[0]
	}
	if len(list) == 0 {
		return ErrNoValidConnections
	}
	unique := make(map[string]struct{}, len(list))
	for _, c := range list {
		unique[c.ResolverLabel] = struct{}{}
	}
	target := min(len(unique), e.cfg.TargetResolvers)
	if e.cfg.MaxActiveResolvers > 0 {
		e.pool.SetMaxActive(e.cfg.MaxActiveResolvers)
		target = min(target, e.cfg.MaxActiveResolvers)
	}
	if target < 1 {
		target = 1
	}
	e.pool.SetTargetEndpoints(target)
	workers := min(e.cfg.Parallelism, len(list))
	jobs := make(chan Connection)
	stop := make(chan struct{})
	batchCtx, cancelBatch := context.WithCancel(ctx)
	defer cancelBatch()
	var stopOnce sync.Once
	requestStop := func() { stopOnce.Do(func() { close(stop); cancelBatch() }) }
	var wg sync.WaitGroup
	var firstErr error
	var errMu sync.Mutex
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for conn := range jobs {
				select {
				case <-batchCtx.Done():
					return
				default:
				}
				if e.cfg.FastStart && activeEndpointCount(e.pool.ActiveResolvers()) >= target {
					requestStop()
					continue
				}
				endpointLimit := 0
				if e.cfg.FastStart {
					endpointLimit = target
				}
				if err := e.probe(batchCtx, conn, endpointLimit); err != nil && !errors.Is(err, context.Canceled) {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
				}
				if e.cfg.FastStart && activeEndpointCount(e.pool.ActiveResolvers()) >= target {
					requestStop()
				}
			}
		}()
	}
dispatch:
	for _, conn := range list {
		select {
		case <-ctx.Done():
			break dispatch
		case <-stop:
			break dispatch
		case jobs <- conn:
		}
	}
	close(jobs)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("resolver discovery cancelled: %w", err)
	}
	if !e.cfg.FastStart { e.pool.Optimize() }
	if e.pool.ActiveCount() == 0 {
		if firstErr != nil {
			return firstErr
		}
		return ErrNoValidConnections
	}
	return nil
}

func (e *DiscoveryEngine) probe(ctx context.Context, conn Connection, endpointLimit int) (probeErr error) {
	lease, ok := e.pool.AcquireCandidateForChecking(conn.Key)
	if !ok {
		return nil
	}
	completed := false
	defer func() {
		if !completed {
			e.pool.CancelChecking(lease)
		}
	}()
	defer func() {
		if recovered := recover(); recovered != nil {
			completed = e.pool.CommitCandidateOutcome(lease, false, 0, 0, 0, 0)
			probeErr = fmt.Errorf("resolver probe panicked: %v", recovered)
		}
	}()
	cap := e.cfg.UploadCaps[conn.Domain]
	mtu, err := e.prober.ProbeMTU(ctx, lease, cap)
	if err != nil || !mtu.Success {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		completed = e.pool.CommitCandidateOutcome(lease, false, mtu.UploadBytes, mtu.UploadChars, mtu.DownloadBytes, mtu.ResolveTime)
		return nil
	}
	var burst BurstProbeResult
	qualified := true
	if e.cfg.MicroBurstEnabled {
		select {
		case e.burstSlots <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		defer func() { <-e.burstSlots }()
		burst = e.prober.ProbeBurst(ctx, lease, e.cfg.MicroBurstPacketCount, mtu.DownloadBytes, mtu.UploadBytes, e.cfg.MicroBurstTimeout)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		qualified = burst.ReceivedCount > 0 && burst.LossRatio <= e.cfg.MaxBurstLossRatio && burst.ThroughputKBps >= e.cfg.MinBurstThroughputKBps
		burst.Qualified = qualified
		if !qualified && burst.RejectReason == "" {
			burst.RejectReason = "burst qualification threshold"
		}
	}
	completed = e.pool.CommitCandidateOutcomeWithAdmissionLimit(lease, qualified, mtu.UploadBytes, mtu.UploadChars, mtu.DownloadBytes, mtu.ResolveTime, burst.ThroughputKBps, burst.LossRatio, uint64(burst.SentCount), e.cfg.MicroBurstEnabled && burst.ReceivedCount > 0, endpointLimit)
	if qualified && e.cfg.OnMTUSuccess != nil {
		if accepted, ok := e.pool.GetConnectionByKey(conn.Key); ok {
			e.cfg.OnMTUSuccess(accepted)
		}
	}
	return nil
}

func activeEndpointCount(conns []Connection) int {
	seen := make(map[string]struct{}, len(conns))
	for _, c := range conns {
		seen[c.ResolverLabel] = struct{}{}
	}
	return len(seen)
}

type clientResolverProber struct{ client *Client }

func (p clientResolverProber) ProbeMTU(ctx context.Context, conn Connection, maxPayload int) (MTUProbeResult, error) {
	if p.client == nil {
		return MTUProbeResult{}, fmt.Errorf("client unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return MTUProbeResult{}, fmt.Errorf("probe MTU for %s: %w", conn.Key, err)
	}
	result, reason := p.client.probeConnectionMTU(ctx, conn, maxPayload)
	if err := ctx.Err(); err != nil {
		return MTUProbeResult{}, fmt.Errorf("probe MTU for %s: %w", conn.Key, err)
	}
	reject := ""
	if reason == mtuRejectUpload {
		reject = "upload mtu probe rejected"
	} else if reason == mtuRejectDownload {
		reject = "download mtu probe rejected"
	}
	return MTUProbeResult{Success: reason == mtuRejectNone, UploadBytes: result.UploadBytes, UploadChars: result.UploadChars, DownloadBytes: result.DownloadBytes, ResolveTime: result.ResolveTime, RejectReason: reject}, nil
}

func (p clientResolverProber) ProbeBurst(ctx context.Context, conn Connection, count, downloadMTU, uploadMTU int, timeout time.Duration) BurstProbeResult {
	if p.client == nil {
		return BurstProbeResult{RejectReason: "client unavailable"}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return BurstProbeResult{SentCount: count, RejectReason: err.Error()}
	}
	transport, err := newUDPQueryTransport(conn.ResolverLabel)
	if err != nil {
		return BurstProbeResult{RejectReason: err.Error()}
	}
	defer transport.conn.Close()
	return p.client.sendPipelinedMicroBurst(ctx, conn, transport, count, downloadMTU, uploadMTU, timeout)
}
