package client

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"time"
)

// ResolverRuntimeStats is an immutable pool and evaluation summary.
type ResolverRuntimeStats struct {
	Total, Active, Standby, Checking, Untested, Rejected             int
	FirstPassComplete                                                bool
	MeanRTTms, MeanLossRatio, MeanThroughputKBps, MeanCompositeScore float64
}

func (c *Client) ResolverRuntimeStats() ResolverRuntimeStats {
	var out ResolverRuntimeStats
	if c == nil || c.pool == nil {
		return out
	}
	coverage := c.pool.CoverageStats()
	out.Total, out.Active, out.Standby, out.Checking, out.Untested, out.Rejected = coverage.Total, coverage.Active, coverage.Standby, coverage.Checking, coverage.RemainingUntested, coverage.Rejected
	out.FirstPassComplete = coverage.FirstPassComplete
	var count int
	for _, conn := range c.pool.ActiveResolvers() {
		evaluation, ok := c.pool.CandidateEvaluation(conn.Key)
		if !ok {
			continue
		}
		snapshot := evaluation
		out.MeanRTTms += float64(snapshot.RTT) / float64(time.Millisecond)
		out.MeanLossRatio += snapshot.LossRatio
		out.MeanThroughputKBps += snapshot.ThroughputKBps
		out.MeanCompositeScore += snapshot.CompositeScore
		count++
	}
	if count > 0 {
		out.MeanRTTms /= float64(count)
		out.MeanLossRatio /= float64(count)
		out.MeanThroughputKBps /= float64(count)
		out.MeanCompositeScore /= float64(count)
	}
	return out
}

func (c *Client) RuntimeStatsCSV() string {
	s := c.ResolverRuntimeStats()
	return fmt.Sprintf("%d,%d,%d,%d,%d,%d,%t,%.2f,%.4f,%.2f,%.4f", s.Total, s.Active, s.Standby, s.Checking, s.Untested, s.Rejected, s.FirstPassComplete, s.MeanRTTms, s.MeanLossRatio, s.MeanThroughputKBps, s.MeanCompositeScore)
}

func (c *Client) DumpRuntimeStats(reason string) {
	if c == nil || c.log == nil {
		return
	}
	s := c.ResolverRuntimeStats()
	if strings.TrimSpace(reason) == "" {
		reason = "periodic"
	}
	c.log.Infof("Resolver pool stats (%s): active=%d standby=%d checking=%d untested=%d rejected=%d total=%d | avg-rtt=%.1fms loss=%.3f throughput=%.1fKB/s score=%.3f", reason, s.Active, s.Standby, s.Checking, s.Untested, s.Rejected, s.Total, s.MeanRTTms, s.MeanLossRatio, s.MeanThroughputKBps, s.MeanCompositeScore)
}

func (c *Client) runRuntimeStatsLoop(ctx context.Context) {
	if c == nil {
		return
	}
	if c.cfg.InteractiveStatsEnabled { go c.startInteractiveConsoleListener(ctx) }
	if c.cfg.RuntimeStatsIntervalSeconds <= 0 { <-ctx.Done(); return }
	ticker := time.NewTicker(time.Duration(c.cfg.RuntimeStatsIntervalSeconds * float64(time.Second)))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.DumpRuntimeStats("periodic")
		}
	}
}

func (c *Client) startInteractiveConsoleListener(ctx context.Context) {
	if c==nil || !c.cfg.InteractiveStatsEnabled { return }
	lines:=make(chan string,1)
	go func(){ scanner:=bufio.NewScanner(os.Stdin);for scanner.Scan(){select{case lines<-scanner.Text():case <-ctx.Done():return}} }()
	for { select { case <-ctx.Done():return; case line:=<-lines: if strings.TrimSpace(line)==""||strings.EqualFold(strings.TrimSpace(line),"s"){c.DumpRuntimeStats("interactive")} } }
}
