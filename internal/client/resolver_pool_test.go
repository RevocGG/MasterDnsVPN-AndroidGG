package client

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func poolTestConnections() []*Connection {
	return []*Connection{
		{Key: "1@t.example", Resolver: "1.1.1.1", ResolverPort: 53, ResolverLabel: "1.1.1.1:53", Domain: "t.example"},
		{Key: "2@t.example", Resolver: "8.8.8.8", ResolverPort: 53, ResolverLabel: "8.8.8.8:53", Domain: "t.example"},
		{Key: "3@t.example", Resolver: "9.9.9.9", ResolverPort: 53, ResolverLabel: "9.9.9.9:53", Domain: "t.example"},
	}
}

func TestResolverPoolTransitionsAndActiveCap(t *testing.T) {
	p := NewResolverPool(1, nil)
	p.SetConnections(poolTestConnections())
	first, ok := p.AcquireCandidateForChecking("1@t.example")
	if !ok {
		t.Fatal("first candidate should lease")
	}
	if state, _ := p.CandidateState(first.Key); state != StateChecking {
		t.Fatalf("state=%v", state)
	}
	if !p.CommitCandidateOutcomeWithMetrics(first, true, 80, 80, 400, 40*time.Millisecond, 8, .0, 6, true) {
		t.Fatal("commit failed")
	}
	second, ok := p.AcquireCandidateForChecking("2@t.example")
	if !ok {
		t.Fatal("second candidate should lease")
	}
	p.CommitCandidateOutcome(second, true, 70, 70, 350, 50*time.Millisecond)
	if state, _ := p.CandidateState(second.Key); state != StateStandby {
		t.Fatalf("over-cap candidate state=%v, want Standby", state)
	}
	if got := p.ActiveCount(); got != 1 {
		t.Fatalf("active=%d, want 1", got)
	}
	if !p.SetConnectionValidity(first.Key, false) {
		t.Fatal("disable failed")
	}
	if state, _ := p.CandidateState(second.Key); state != StateActive {
		t.Fatalf("standby was not promoted: %v", state)
	}
	if got := p.ActiveCount(); got != 1 {
		t.Fatalf("active after promotion=%d, want 1", got)
	}
}

func TestResolverPoolRejectAndRecoveryLease(t *testing.T) {
	p := NewResolverPool(0, nil)
	p.SetConnections(poolTestConnections()[:1])
	lease, ok := p.AcquireCandidateForChecking("1@t.example")
	if !ok {
		t.Fatal("lease failed")
	}
	if !p.CommitCandidateOutcome(lease, false, 0, 0, 0, 0) {
		t.Fatal("reject commit failed")
	}
	if state, _ := p.CandidateState(lease.Key); state != StateRejected {
		t.Fatalf("state=%v", state)
	}
	recovery, ok := p.AcquireNextInactiveForRecheck(time.Now(), 0)
	if !ok {
		t.Fatal("rejected resolver should be eligible for recovery")
	}
	if recovery.Key != lease.Key {
		t.Fatalf("recovery lease=%q, want %q", recovery.Key, lease.Key)
	}
	if state, _ := p.CandidateState(recovery.Key); state != StateChecking {
		t.Fatalf("recovery state=%v", state)
	}
	p.ReleaseRecheck(recovery)
	if state, _ := p.CandidateState(recovery.Key); state != StateRejected {
		t.Fatalf("cancelled recheck should preserve rejected state, got %v", state)
	}
	if _, ok := p.AcquireNextInactiveForRecheck(time.Now(), time.Hour); ok {
		t.Fatal("released failed recheck should observe its retry interval")
	}
}

func TestResolverPoolResetInitialScanStartsFreshPass(t *testing.T) {
	connections := poolTestConnections()
	pool := NewResolverPool(0, nil)
	pool.SetConnections(connections)
	balancer := NewBalancer(BalancingCommonScore, nil)
	balancer.SetConnections(connections)
	pool.SetOnChange(balancer.setConnectionFromPool)
	balancer.SetResolverPool(pool)

	for _, conn := range pool.AllConnections() {
		lease, ok := pool.AcquireCandidateForChecking(conn.Key)
		if !ok {
			t.Fatalf("initial lease for %q failed", conn.Key)
		}
		if !pool.CommitCandidateOutcome(lease, false, 0, 0, 0, 0) {
			t.Fatalf("rejecting %q failed", conn.Key)
		}
	}
	if got := pool.CheckedCount(); got != len(connections) {
		t.Fatalf("checked before reset=%d, want %d", got, len(connections))
	}
	if got := balancer.CheckedCount(); got != len(connections) {
		t.Fatalf("balancer checked before reset=%d, want %d", got, len(connections))
	}

	pool.ResetInitialScan()

	if got := pool.CheckedCount(); got != 0 {
		t.Fatalf("checked after reset=%d, want 0", got)
	}
	if got := balancer.CheckedCount(); got != 0 {
		t.Fatalf("balancer checked after reset=%d, want 0", got)
	}
	coverage := pool.CoverageStats()
	if coverage.FirstPassComplete || coverage.RemainingUntested != len(connections) || coverage.Rejected != 0 {
		t.Fatalf("coverage after reset=%+v, want fresh untested pass", coverage)
	}
	for _, conn := range pool.AllConnections() {
		if state, _ := pool.CandidateState(conn.Key); state != StateUntested {
			t.Fatalf("candidate %q state=%v after reset, want Untested", conn.Key, state)
		}
		if conn.Probed || conn.IsValid {
			t.Fatalf("candidate %q retained old probe result: %+v", conn.Key, conn)
		}
	}
}

type discoveryFakeProber struct{ calls atomic.Int32 }

func (p *discoveryFakeProber) ProbeMTU(_ context.Context, c Connection, _ int) (MTUProbeResult, error) {
	p.calls.Add(1)
	return MTUProbeResult{Success: true, UploadBytes: 80, UploadChars: 80, DownloadBytes: 400, ResolveTime: 40 * time.Millisecond}, nil
}
func (p *discoveryFakeProber) ProbeBurst(_ context.Context, _ Connection, count, _, _ int, _ time.Duration) BurstProbeResult {
	return BurstProbeResult{SentCount: count, ReceivedCount: count, ThroughputKBps: 10}
}

type burstPanicOnceProber struct {
	calls atomic.Int32
}

func (p *burstPanicOnceProber) ProbeMTU(_ context.Context, _ Connection, _ int) (MTUProbeResult, error) {
	return MTUProbeResult{Success: true, UploadBytes: 80, UploadChars: 80, DownloadBytes: 400, ResolveTime: 40 * time.Millisecond}, nil
}

func (p *burstPanicOnceProber) ProbeBurst(_ context.Context, _ Connection, count, _, _ int, _ time.Duration) BurstProbeResult {
	if p.calls.Add(1) == 1 {
		panic("synthetic burst failure")
	}
	return BurstProbeResult{SentCount: count, ReceivedCount: count, ThroughputKBps: 10}
}

func TestDiscoveryFastStartStopsAtQualifiedTarget(t *testing.T) {
	p := NewResolverPool(0, nil)
	p.SetConnections(poolTestConnections())
	prober := &discoveryFakeProber{}
	e := NewDiscoveryEngine(DiscoveryConfig{FastStart: true, TargetResolvers: 1, Parallelism: 1, MicroBurstEnabled: true, MicroBurstPacketCount: 4, MaxBurstLossRatio: .2, MinBurstThroughputKBps: 1}, prober, p)
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := p.ActiveCount(); got != 1 {
		t.Fatalf("active=%d, want initial FastStart target 1", got)
	}
	if got := prober.calls.Load(); got != 1 {
		t.Fatalf("probes=%d, want FastStart to stop after one qualified resolver", got)
	}
	if got := p.CoverageStats().RemainingUntested; got != 2 {
		t.Fatalf("untested=%d, want 2 remaining for background discovery", got)
	}
}

func TestDiscoveryReleasesBurstSlotAfterProberPanic(t *testing.T) {
	p := NewResolverPool(0, nil)
	p.SetConnections(poolTestConnections()[:2])
	e := NewDiscoveryEngine(DiscoveryConfig{
		MicroBurstEnabled: true, MicroBurstPacketCount: 4, MicroBurstParallelism: 1,
		MaxBurstLossRatio: .2, MinBurstThroughputKBps: 1,
	}, &burstPanicOnceProber{}, p)

	err := e.probe(context.Background(), p.AllConnections()[0], 0)
	if err == nil || !strings.Contains(err.Error(), "synthetic burst failure") {
		t.Fatalf("first probe error=%v, want recovered synthetic panic", err)
	}
	err = e.probe(context.Background(), p.AllConnections()[1], 0)
	if err != nil {
		t.Fatalf("second probe failed after panic: %v", err)
	}
	if p.ActiveCount() != 1 {
		t.Fatalf("active=%d after second probe; burst slot may be stranded", p.ActiveCount())
	}
}

func TestPoolAndBalancerCommonScoreUseBurstMeasurements(t *testing.T) {
	p := NewResolverPool(0, nil)
	p.SetConnections(poolTestConnections())
	for i, conn := range p.AllConnections() {
		lease, ok := p.AcquireCandidateForChecking(conn.Key)
		if !ok {
			t.Fatal("lease failed")
		}
		throughput := float64((i + 1) * 5)
		p.CommitCandidateOutcomeWithMetrics(lease, true, 80, 80, 400, time.Duration(40+i*20)*time.Millisecond, throughput, 0, 8, true)
	}
	best, ok := p.BestConnection("")
	if !ok {
		t.Fatal("no pool choice")
	}
	if best.Key != "3@t.example" {
		t.Fatalf("best=%s, want highest measured throughput", best.Key)
	}
}

func TestResolverPoolOptimizeUsesLiveCommonScore(t *testing.T) {
	p := NewResolverPool(1, nil)
	p.SetConnections(poolTestConnections())
	for i, conn := range p.AllConnections() {
		lease, ok := p.AcquireCandidateForChecking(conn.Key)
		if !ok {
			t.Fatalf("lease %q failed", conn.Key)
		}
		p.CommitCandidateOutcomeWithMetrics(lease, true, 80, 80, 400, 40*time.Millisecond, float64(10-i), 0, 10, true)
	}

	best := p.AllConnections()[0]
	worst := p.AllConnections()[2]
	bestStats := &connectionStats{}
	bestStats.sent.Store(10)
	bestStats.lost.Store(10)
	middleStats := &connectionStats{}
	middleStats.sent.Store(10)
	middleStats.lost.Store(10)
	worstStats := &connectionStats{}
	worstStats.sent.Store(10)
	worstStats.acked.Store(10)
	worstStats.rttMicrosSum.Store(uint64(time.Millisecond / time.Microsecond))
	worstStats.rttCount.Store(10)
	p.SetStatsForKey(best.Key, bestStats)
	p.SetStatsForKey(p.AllConnections()[1].Key, middleStats)
	p.SetStatsForKey(worst.Key, worstStats)

	if !p.Optimize() {
		t.Fatal("expected live score to change pool admission")
	}
	active := p.ActiveResolvers()
	if len(active) != 1 || active[0].Key != worst.Key {
		t.Fatalf("active=%v, want the best live-scored resolver %q", active, worst.Key)
	}
}

func TestBalancerCommonScoreRoutesThroughResolverPool(t *testing.T) {
	p := NewResolverPool(0, nil)
	connections := poolTestConnections()[:2]
	p.SetConnections(connections)
	b := NewBalancer(BalancingCommonScore, nil)
	b.SetConnections(connections)
	b.SetResolverPool(p)
	p.SetOnChange(b.setConnectionFromPool)
	for i, conn := range p.AllConnections() {
		lease, ok := p.AcquireCandidateForChecking(conn.Key)
		if !ok {
			t.Fatalf("lease %q failed", conn.Key)
		}
		p.CommitCandidateOutcomeWithMetrics(lease, true, 80, 80, 400, time.Duration(80-i*60)*time.Millisecond, float64(5+i*15), 0, 8, true)
	}
	best, ok := b.GetBestConnection()
	if !ok || best.Key != connections[1].Key {
		t.Fatalf("GetBestConnection() = %q (ok=%t), want pool's highest CommonScore candidate %q", best.Key, ok, connections[1].Key)
	}
	targets, err := b.SelectTargets(0, 0, 1)
	if err != nil || len(targets) != 1 || targets[0].Key != best.Key {
		t.Fatalf("SelectTargets() = %v, %v; want CommonScore candidate %q", targets, err, best.Key)
	}
}
