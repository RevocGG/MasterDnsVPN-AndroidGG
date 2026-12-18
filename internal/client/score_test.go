package client

import (
	"math"
	"testing"
	"time"
)

func TestEvaluateCandidateObservationUsesCanonicalThroughputLossAndRTT(t *testing.T) {
	got := EvaluateCandidateObservation(CandidateObservationInput{
		DownloadMTUBytes: 1024,
		LiveRTT:          500 * time.Millisecond,
		LiveLossRatio:    0.2,
		LiveSentCount:    10,
		LiveLostCount:    2,
	})
	// Estimated throughput = 1 KiB / 0.5 s = 2 KB/s; score = 2 * .8 / 2.
	if math.Abs(got.CompositeScore-0.8) > 0.0001 {
		t.Fatalf("CompositeScore = %v, want 0.8", got.CompositeScore)
	}
	if got.ThroughputIsMeasured {
		t.Fatal("fallback throughput must be identified as estimated")
	}
}

func TestEvaluateCandidateObservationUsesMeasuredBurstAndRejectsBadLoss(t *testing.T) {
	got := EvaluateCandidateObservation(CandidateObservationInput{
		DownloadMTUBytes:     500,
		QualificationRTT:    time.Second,
		BurstThroughputKBps: 20,
		LiveLossRatio:       math.NaN(),
		LiveSentCount:       4,
	})
	if !got.ThroughputIsMeasured || got.ThroughputKBps != 20 {
		t.Fatalf("measured burst not used: %+v", got)
	}
	if got.LossRatio != 1 || got.CompositeScore != 0 {
		t.Fatalf("invalid loss should be bounded to 100%%: %+v", got)
	}
}