package client

import (
	"math"
	"time"
)

func evaluateConnectionObservation(conn Connection, stats *connectionStats) ResolverEvaluationSnapshot {
	var sent, lost, rttSum, rttCount uint64
	if stats != nil {
		sent, _, lost, rttSum, rttCount = stats.snapshot()
	}
	var liveRTT time.Duration
	if rttCount > 0 {
		liveRTT = time.Duration(rttSum/rttCount) * time.Microsecond
	}
	liveLoss := 0.0
	if sent > 0 {
		liveLoss = float64(lost) / float64(sent)
	}
	burstLost := uint64(math.Round(float64(conn.BurstSampleCount) * conn.BurstLossRatio))
	return EvaluateCandidateObservation(CandidateObservationInput{
		UploadMTUBytes:      conn.UploadMTUBytes,
		DownloadMTUBytes:    conn.DownloadMTUBytes,
		MTUResolveTime:      conn.MTUResolveTime,
		BurstThroughputKBps: conn.BurstThroughputKBps,
		LiveRTT:             liveRTT,
		LiveLossRatio:       liveLoss,
		LiveSentCount:       sent,
		LiveLostCount:       lost,
		QualificationRTT:    conn.MTUResolveTime,
		QualificationSent:   conn.BurstSampleCount,
		QualificationLost:   burstLost,
	})
}

// CandidateObservationInput contains the qualification and live observations
// used by the shared resolver evaluator. Burst throughput is optional; when it
// is absent the evaluator reports an estimate derived from MTU and RTT.
type CandidateObservationInput struct {
	UploadMTUBytes      int
	DownloadMTUBytes    int
	MTUResolveTime      time.Duration
	BurstThroughputKBps float64
	LiveRTT             time.Duration
	LiveLossRatio       float64
	LiveSentCount       uint64
	LiveLostCount       uint64
	QualificationRTT    time.Duration
	QualificationSent   uint64
	QualificationLost   uint64
}

// ResolverEvaluationSnapshot is the canonical, unscaled evaluation of one
// resolver. CompositeScore is a throughput/loss/latency score, not a percent.
type ResolverEvaluationSnapshot struct {
	UploadMTUBytes       int
	DownloadMTUBytes     int
	RTT                  time.Duration
	LossRatio            float64
	ThroughputKBps       float64
	ThroughputIsMeasured bool
	CompositeScore       float64
	SampleCount          uint64
	LostCount            uint64
}

// EvaluateCandidateObservation applies the upstream shared scoring contract:
// effective throughput is loss-adjusted and penalized by round-trip latency.
func EvaluateCandidateObservation(obs CandidateObservationInput) ResolverEvaluationSnapshot {
	downloadMTU := obs.DownloadMTUBytes
	if downloadMTU <= 0 {
		downloadMTU = 500
	}

	rtt := obs.LiveRTT
	if obs.LiveSentCount == 0 || rtt <= 0 {
		rtt = obs.QualificationRTT
	}
	if rtt <= 0 {
		rtt = obs.MTUResolveTime
	}

	lossRatio := 0.0
	sampleCount, lostCount := obs.LiveSentCount, obs.LiveLostCount
	if obs.LiveSentCount > 0 && (obs.QualificationSent == 0 || obs.LiveSentCount >= obs.QualificationSent) {
		lossRatio = obs.LiveLossRatio
		if obs.LiveLostCount >= obs.LiveSentCount {
			lossRatio = 1
		}
	} else if obs.QualificationSent > 0 {
		sampleCount, lostCount = obs.QualificationSent, obs.QualificationLost
		lossRatio = float64(lostCount) / float64(sampleCount)
	}
	if math.IsNaN(lossRatio) || lossRatio > 1 {
		lossRatio = 1
	} else if lossRatio < 0 {
		lossRatio = 0
	}

	throughput := obs.BurstThroughputKBps
	measured := !math.IsNaN(throughput) && !math.IsInf(throughput, 0) && throughput > 0
	if !measured {
		throughput = 0
		if rtt > 0 {
			throughput = (float64(downloadMTU) / 1024) / rtt.Seconds()
		}
	}
	if math.IsNaN(throughput) || math.IsInf(throughput, 0) || throughput < 0 {
		throughput = 0
	}

	score := 0.0
	if rtt > 0 && lossRatio < 1 {
		latencyPenalty := 1 + float64(rtt.Milliseconds())/500
		score = throughput * (1 - lossRatio) / latencyPenalty
		if math.IsNaN(score) || math.IsInf(score, 0) || score < 0 {
			score = 0
		}
	}

	return ResolverEvaluationSnapshot{
		UploadMTUBytes:       obs.UploadMTUBytes,
		DownloadMTUBytes:     downloadMTU,
		RTT:                  rtt,
		LossRatio:            lossRatio,
		ThroughputKBps:       throughput,
		ThroughputIsMeasured: measured,
		CompositeScore:       score,
		SampleCount:          sampleCount,
		LostCount:            lostCount,
	}
}
