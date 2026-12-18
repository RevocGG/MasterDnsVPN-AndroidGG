package mobile

import "testing"

func TestScoreResolverQualityUsesCanonicalEngineScore(t *testing.T) {
	quality := MobileResolverQuality{
		IsValid: true,
		Score:   12.345,
	}
	if got := ScoreResolverQuality(quality); got != quality.Score {
		t.Fatalf("ScoreResolverQuality() = %v, want the canonical score %v", got, quality.Score)
	}

	quality.IsValid = false
	if got := ScoreResolverQuality(quality); got >= 0 {
		t.Fatalf("invalid resolver score = %v, want an ineligible result", got)
	}

	quality.IsValid = true
	quality.Score = 0
	if got := ScoreResolverQuality(quality); got >= 0 {
		t.Fatalf("zero evaluator score = %v, want an ineligible result", got)
	}
}
