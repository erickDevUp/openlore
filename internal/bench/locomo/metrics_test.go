package locomo

import (
	"math"
	"testing"

	"openlore/internal/evals"
)

func assertNear(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s = %.12f, want %.12f", name, got, want)
	}
}

func TestScoreQuestionMultipleEvidencePartialRecall(t *testing.T) {
	// Expected refs D1:1 and D1:2; first returned item matches nothing, second
	// matches only D1:2. Recall@3 = 1/2, MRR = 1/2.
	score := scoreQuestion([]string{"D1:1", "D1:2"}, [][]string{{"D9:9"}, {"D1:2"}})
	assertNear(t, "recall_at_1", score.RecallAt1, 0)
	assertNear(t, "recall_at_3", score.RecallAt3, 0.5)
	assertNear(t, "recall_at_10", score.RecallAt10, 0.5)
	assertNear(t, "mrr", score.MRR, 0.5)
	ideal := 1 + 1/math.Log2(3)
	assertNear(t, "ndcg_at_10", score.NDCGAt10, (1/math.Log2(3))/ideal)
}

func TestScoreQuestionRankThree(t *testing.T) {
	// Single expected ref matched at rank 3: Recall@1=0, Recall@3=1,
	// MRR=1/3, nDCG@10 = 1/log2(4) = 0.5.
	score := scoreQuestion([]string{"D2:1"}, [][]string{{"D1:1"}, {"D2:2"}, {"D2:1"}})
	assertNear(t, "recall_at_1", score.RecallAt1, 0)
	assertNear(t, "recall_at_3", score.RecallAt3, 1)
	assertNear(t, "recall_at_10", score.RecallAt10, 1)
	assertNear(t, "mrr", score.MRR, 1.0/3.0)
	assertNear(t, "ndcg_at_10", score.NDCGAt10, 0.5)
}

func TestScoreQuestionNoMatch(t *testing.T) {
	score := scoreQuestion([]string{"D1:1"}, [][]string{{"D2:2"}, {"X"}})
	if score.RecallAt1 != 0 || score.RecallAt3 != 0 || score.RecallAt10 != 0 || score.MRR != 0 || score.NDCGAt10 != 0 {
		t.Fatalf("no-match score = %+v, want zeros", score)
	}
}

func TestAggregateScores(t *testing.T) {
	scores := []questionScore{
		{Category: 1, Score: evals.RankingScore{RecallAt1: 1, RecallAt3: 1, RecallAt10: 1, MRR: 1, NDCGAt10: 1}},
		{Category: 1, Score: scoreQuestion([]string{"D1:1", "D1:2"}, [][]string{{"D9:9"}, {"D1:2"}})},
	}
	got := aggregateScores(scores)
	if got.Questions != 2 {
		t.Fatalf("questions = %d, want 2", got.Questions)
	}
	assertNear(t, "recall_at_1", got.RecallAt1, 0.5)
	assertNear(t, "recall_at_3", got.RecallAt3, 0.75)
	assertNear(t, "recall_at_10", got.RecallAt10, 0.75)
	assertNear(t, "mrr", got.MRR, 0.75)
	ideal := 1 + 1/math.Log2(3)
	assertNear(t, "ndcg_at_10", got.NDCGAt10, (1+(1/math.Log2(3))/ideal)/2)

	empty := aggregateScores(nil)
	if empty.Questions != 0 || empty.RecallAt1 != 0 || empty.MRR != 0 || empty.NDCGAt10 != 0 {
		t.Fatalf("empty aggregate = %+v, want zeros", empty)
	}
}

func TestComputeLatency(t *testing.T) {
	stats := computeLatency([]float64{10, 20, 30, 40})
	if stats.Queries != 4 {
		t.Fatalf("queries = %d, want 4", stats.Queries)
	}
	assertNear(t, "mean", stats.MeanMs, 25)
	// Nearest-rank: p50 -> ceil(0.50*4)=2nd -> 20; p95 -> ceil(0.95*4)=4th -> 40.
	assertNear(t, "p50", stats.P50Ms, 20)
	assertNear(t, "p95", stats.P95Ms, 40)

	empty := computeLatency(nil)
	if empty.Queries != 0 || empty.MeanMs != 0 || empty.P50Ms != 0 || empty.P95Ms != 0 {
		t.Fatalf("empty latency = %+v, want zeros", empty)
	}
}
