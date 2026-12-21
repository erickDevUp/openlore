package evals

import (
	"math"
	"testing"
)

func approx(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s = %.12f, want %.12f", name, got, want)
	}
}

func TestComputeRanking(t *testing.T) {
	t.Run("perfect two expected", func(t *testing.T) {
		score := ComputeRanking(
			[][]string{{"e1"}, {"e2"}},
			[][]string{{"e1"}, {"e2"}, {"other"}},
		)
		approx(t, "recall@1", score.RecallAt1, 0.5)
		approx(t, "recall@3", score.RecallAt3, 1)
		approx(t, "recall@10", score.RecallAt10, 1)
		approx(t, "mrr", score.MRR, 1)
		approx(t, "ndcg", score.NDCGAt10, 1)
	})
	t.Run("partial with ideal ordering", func(t *testing.T) {
		score := ComputeRanking(
			[][]string{{"e1"}, {"e2"}},
			[][]string{{"x"}, {"e1"}, {"e2"}},
		)
		approx(t, "recall@1", score.RecallAt1, 0)
		approx(t, "recall@3", score.RecallAt3, 1)
		approx(t, "recall@10", score.RecallAt10, 1)
		approx(t, "mrr", score.MRR, 0.5)
		dcg := 1/math.Log2(3) + 1/math.Log2(4)
		idcg := 1 + 1/math.Log2(3)
		approx(t, "ndcg", score.NDCGAt10, dcg/idcg)
	})
	t.Run("single expected at rank two", func(t *testing.T) {
		score := ComputeRanking([][]string{{"e1"}}, [][]string{{"x"}, {"e1"}})
		approx(t, "recall@1", score.RecallAt1, 0)
		approx(t, "recall@3", score.RecallAt3, 1)
		approx(t, "recall@10", score.RecallAt10, 1)
		approx(t, "mrr", score.MRR, 0.5)
		approx(t, "ndcg", score.NDCGAt10, 1/math.Log2(3))
	})
	t.Run("duplicate coverage of one expected does not exceed one", func(t *testing.T) {
		score := ComputeRanking(
			[][]string{{"m1", "evt1"}},
			[][]string{{"m1"}, {"evt1"}},
		)
		approx(t, "recall@1", score.RecallAt1, 1)
		approx(t, "recall@3", score.RecallAt3, 1)
		approx(t, "recall@10", score.RecallAt10, 1)
		approx(t, "mrr", score.MRR, 1)
		approx(t, "ndcg", score.NDCGAt10, 1)
	})
	t.Run("one item covering two expected uses binary gain", func(t *testing.T) {
		score := ComputeRanking(
			[][]string{{"e1"}, {"e2"}},
			[][]string{{"e1", "e2"}},
		)
		approx(t, "recall@1", score.RecallAt1, 1)
		approx(t, "recall@3", score.RecallAt3, 1)
		approx(t, "recall@10", score.RecallAt10, 1)
		approx(t, "mrr", score.MRR, 1)
		approx(t, "ndcg", score.NDCGAt10, 1/(1+1/math.Log2(3)))
	})
	t.Run("stops at top ten", func(t *testing.T) {
		returned := make([][]string, 11)
		for i := range returned {
			returned[i] = []string{"missing"}
		}
		returned[10] = []string{"e1"}
		score := ComputeRanking([][]string{{"e1"}}, returned)
		approx(t, "recall@1", score.RecallAt1, 0)
		approx(t, "recall@3", score.RecallAt3, 0)
		approx(t, "recall@10", score.RecallAt10, 0)
		approx(t, "mrr", score.MRR, 0)
		approx(t, "ndcg", score.NDCGAt10, 0)
	})
	t.Run("no matches", func(t *testing.T) {
		score := ComputeRanking([][]string{{"e1"}, {"e2"}}, [][]string{{"x"}, {"y"}})
		approx(t, "recall@1", score.RecallAt1, 0)
		approx(t, "recall@3", score.RecallAt3, 0)
		approx(t, "recall@10", score.RecallAt10, 0)
		approx(t, "mrr", score.MRR, 0)
		approx(t, "ndcg", score.NDCGAt10, 0)
	})
	t.Run("empty expected", func(t *testing.T) {
		score := ComputeRanking(nil, [][]string{{"e1"}})
		approx(t, "recall@1", score.RecallAt1, 0)
		approx(t, "recall@3", score.RecallAt3, 0)
		approx(t, "recall@10", score.RecallAt10, 0)
		approx(t, "mrr", score.MRR, 0)
		approx(t, "ndcg", score.NDCGAt10, 0)
	})
	t.Run("recall cutoffs at rank boundaries", func(t *testing.T) {
		score := ComputeRanking(
			[][]string{{"e1"}, {"e2"}},
			[][]string{{"e1"}, {"x"}, {"y"}, {"e2"}},
		)
		approx(t, "recall@1", score.RecallAt1, 0.5)
		approx(t, "recall@3", score.RecallAt3, 0.5)
		approx(t, "recall@10", score.RecallAt10, 1)
		approx(t, "mrr", score.MRR, 1)
	})
}

func TestPercentileNearestRank(t *testing.T) {
	values := []float64{5, 1, 4, 2, 3}
	approx(t, "p50 odd", PercentileNearestRank(values, 50), 3)
	approx(t, "p95 odd", PercentileNearestRank(values, 95), 5)
	approx(t, "p10 odd", PercentileNearestRank(values, 10), 1)
	even := []float64{10, 20, 30, 40}
	approx(t, "p50 even", PercentileNearestRank(even, 50), 20)
	approx(t, "p95 even", PercentileNearestRank(even, 95), 40)
	approx(t, "p50 single", PercentileNearestRank([]float64{7}, 50), 7)
	approx(t, "p95 single", PercentileNearestRank([]float64{7}, 95), 7)
	approx(t, "empty", PercentileNearestRank(nil, 95), 0)
	// Input order must not be mutated.
	if values[0] != 5 || values[1] != 1 || values[4] != 3 {
		t.Fatalf("PercentileNearestRank mutated input: %v", values)
	}
}

func TestContextTokens(t *testing.T) {
	if got := ContextTokens(nil); got != 0 {
		t.Fatalf("ContextTokens(nil) = %d, want 0", got)
	}
	if got := ContextTokens([]string{""}); got != 0 {
		t.Fatalf("ContextTokens(empty) = %d, want 0", got)
	}
	if got := ContextTokens([]string{"abcd"}); got != 1 {
		t.Fatalf("ContextTokens(4 runes) = %d, want 1", got)
	}
	if got := ContextTokens([]string{"abcde"}); got != 2 {
		t.Fatalf("ContextTokens(5 runes) = %d, want 2", got)
	}
	if got := ContextTokens([]string{"abcd", "abcd"}); got != 2 {
		t.Fatalf("ContextTokens(8 runes) = %d, want 2", got)
	}
	if got := ContextTokens([]string{"ñandú"}); got != 2 {
		t.Fatalf("ContextTokens(5 unicode runes) = %d, want 2", got)
	}
}

func TestDetectLeak(t *testing.T) {
	forbidden := map[string]struct{}{
		"fmem":   {},
		"fevent": {},
		"fdoc":   {},
		"fchunk": {},
	}
	if detectLeak([][]string{{"m1"}, {"m1", "evt1"}}, forbidden) {
		t.Fatal("detectLeak(main ids) = true, want false")
	}
	if !detectLeak([][]string{{"m1"}, {"chunk1", "fchunk"}}, forbidden) {
		t.Fatal("detectLeak(forbidden chunk) = false, want true")
	}
	if !detectLeak([][]string{{"fevent"}}, forbidden) {
		t.Fatal("detectLeak(forbidden event) = false, want true")
	}
	if !detectLeak([][]string{{"fdoc", "chunk"}}, forbidden) {
		t.Fatal("detectLeak(forbidden doc) = false, want true")
	}
	if detectLeak([][]string{{"m1"}}, map[string]struct{}{}) {
		t.Fatal("detectLeak(empty forbidden) = true, want false")
	}
}

func TestAggregateSystem(t *testing.T) {
	results := []CaseResult{
		{
			CaseID: "c1", Category: CategoryHechosDirectos, Lang: "es", Origin: OriginOwn,
			QueryLang: "es", EvidenceLang: "en", CrossLingual: true,
			Ranking:   &RankingScore{RecallAt1: 1, RecallAt3: 1, RecallAt10: 1, MRR: 1, NDCGAt10: 1},
			LatencyMs: 10, ContextTokens: 100,
		},
		{
			CaseID: "c2", Category: CategoryHechosDirectos, Lang: "en", Origin: OriginBeauty,
			Ranking:   &RankingScore{RecallAt1: 0, RecallAt3: 0.5, RecallAt10: 0.5, MRR: 0.5, NDCGAt10: 0.5},
			LatencyMs: 20, ContextTokens: 200, Leaked: true,
		},
		{
			CaseID: "c3", Category: CategoryKB, Lang: "es", Origin: OriginOwn,
			OutOfCorpus: true,
			LatencyMs:   30, ContextTokens: 300, Leaked: true,
		},
	}
	report := AggregateSystem(results)
	overall := report.Overall
	if overall.Cases != 3 || overall.RankingCases != 2 || overall.OutOfCorpusCases != 1 {
		t.Fatalf("overall counts = cases:%d ranking:%d ooc:%d, want 3/2/1",
			overall.Cases, overall.RankingCases, overall.OutOfCorpusCases)
	}
	approx(t, "overall recall@1", overall.RecallAt1, 0.5)
	approx(t, "overall recall@3", overall.RecallAt3, 0.75)
	approx(t, "overall recall", overall.RecallAt10, 0.75)
	approx(t, "overall mrr", overall.MRR, 0.75)
	approx(t, "overall ndcg", overall.NDCGAt10, 0.75)
	if overall.Leaks != 2 {
		t.Fatalf("overall leaks = %d, want 2 (ranking and out-of-corpus leaks counted)", overall.Leaks)
	}
	approx(t, "overall latency p50", overall.LatencyMsP50, 20)
	approx(t, "overall latency p95", overall.LatencyMsP95, 30)
	approx(t, "overall context mean", overall.ContextTokensMean, 200)
	approx(t, "overall context p50", overall.ContextTokensP50, 200)

	catA, ok := report.ByCategory[CategoryHechosDirectos]
	if !ok {
		t.Fatal("by_category missing hechos_directos")
	}
	if catA.Cases != 2 || catA.RankingCases != 2 || catA.OutOfCorpusCases != 0 {
		t.Fatalf("catA counts = %+v", catA)
	}
	approx(t, "catA recall@1", catA.RecallAt1, 0.5)
	approx(t, "catA recall@3", catA.RecallAt3, 0.75)
	approx(t, "catA recall", catA.RecallAt10, 0.75)
	approx(t, "catA mrr", catA.MRR, 0.75)
	approx(t, "catA ndcg", catA.NDCGAt10, 0.75)
	if catA.Leaks != 1 {
		t.Fatalf("catA leaks = %d, want 1", catA.Leaks)
	}
	approx(t, "catA latency p50", catA.LatencyMsP50, 10)
	approx(t, "catA latency p95", catA.LatencyMsP95, 20)
	approx(t, "catA context mean", catA.ContextTokensMean, 150)
	approx(t, "catA context p50", catA.ContextTokensP50, 100)

	catB, ok := report.ByCategory[CategoryKB]
	if !ok {
		t.Fatal("by_category missing kb")
	}
	if catB.Cases != 1 || catB.RankingCases != 0 || catB.OutOfCorpusCases != 1 {
		t.Fatalf("catB counts = %+v", catB)
	}
	approx(t, "catB recall", catB.RecallAt10, 0)
	if catB.Leaks != 1 {
		t.Fatalf("catB leaks = %d, want 1", catB.Leaks)
	}
	approx(t, "catB latency p50", catB.LatencyMsP50, 30)
	approx(t, "catB latency p95", catB.LatencyMsP95, 30)
	approx(t, "catB context mean", catB.ContextTokensMean, 300)

	es := report.ByLanguage["es"]
	if es.Cases != 2 || es.RankingCases != 1 || es.OutOfCorpusCases != 1 {
		t.Fatalf("es counts = %+v", es)
	}
	approx(t, "es recall@1", es.RecallAt1, 1)
	approx(t, "es recall@3", es.RecallAt3, 1)
	approx(t, "es recall", es.RecallAt10, 1)
	approx(t, "es mrr", es.MRR, 1)
	approx(t, "es ndcg", es.NDCGAt10, 1)
	if es.Leaks != 1 {
		t.Fatalf("es leaks = %d, want 1", es.Leaks)
	}
	approx(t, "es latency p50", es.LatencyMsP50, 10)
	approx(t, "es latency p95", es.LatencyMsP95, 30)
	approx(t, "es context mean", es.ContextTokensMean, 200)
	approx(t, "es context p50", es.ContextTokensP50, 100)

	en := report.ByLanguage["en"]
	if en.Cases != 1 || en.RankingCases != 1 {
		t.Fatalf("en counts = %+v", en)
	}
	approx(t, "en recall@1", en.RecallAt1, 0)
	approx(t, "en recall@3", en.RecallAt3, 0.5)
	approx(t, "en recall", en.RecallAt10, 0.5)
	if en.Leaks != 1 {
		t.Fatalf("en leaks = %d, want 1", en.Leaks)
	}
	approx(t, "en latency p50", en.LatencyMsP50, 20)
	approx(t, "en context mean", en.ContextTokensMean, 200)

	esHechos := report.ByLanguageCategory["es"][CategoryHechosDirectos]
	if esHechos.Cases != 1 || esHechos.RankingCases != 1 || esHechos.OutOfCorpusCases != 0 ||
		esHechos.Leaks != 0 || esHechos.ContextTokensMean != 100 {
		t.Fatalf("es/hechos_directos metrics = %+v", esHechos)
	}
	approx(t, "es/hechos recall@1", esHechos.RecallAt1, 1)
	approx(t, "es/hechos recall@3", esHechos.RecallAt3, 1)
	approx(t, "es/hechos recall", esHechos.RecallAt10, 1)
	esKB := report.ByLanguageCategory["es"][CategoryKB]
	if esKB.Cases != 1 || esKB.RankingCases != 0 || esKB.OutOfCorpusCases != 1 || esKB.Leaks != 1 {
		t.Fatalf("es/kb metrics = %+v", esKB)
	}
	enHechos := report.ByLanguageCategory["en"][CategoryHechosDirectos]
	if enHechos.Cases != 1 || enHechos.RankingCases != 1 || enHechos.Leaks != 1 {
		t.Fatalf("en/hechos_directos metrics = %+v", enHechos)
	}
	approx(t, "en/hechos recall@1", enHechos.RecallAt1, 0)
	approx(t, "en/hechos recall@3", enHechos.RecallAt3, 0.5)
	approx(t, "en/hechos recall", enHechos.RecallAt10, 0.5)
	crossHechos := report.CrossLingualByCategory[CategoryHechosDirectos]
	if crossHechos.Cases != 1 || crossHechos.RankingCases != 1 || crossHechos.Leaks != 0 {
		t.Fatalf("cross_lingual_by_category hechos = %+v", crossHechos)
	}
	approx(t, "cross/hechos recall@1", crossHechos.RecallAt1, 1)
	approx(t, "cross/hechos recall@3", crossHechos.RecallAt3, 1)
	approx(t, "cross/hechos recall", crossHechos.RecallAt10, 1)
	if _, ok := report.CrossLingualByCategory[CategoryKB]; ok {
		t.Fatalf("cross_lingual_by_category unexpectedly has kb: %+v", report.CrossLingualByCategory)
	}
	if len(report.ByCategory) != 2 || len(report.ByLanguage) != 2 {
		t.Fatalf("group map sizes = category:%d language:%d, want 2/2", len(report.ByCategory), len(report.ByLanguage))
	}

	cross := report.CrossLingual
	if cross.Cases != 1 || cross.RankingCases != 1 {
		t.Fatalf("cross counts = %+v", cross)
	}
	approx(t, "cross recall@1", cross.RecallAt1, 1)
	approx(t, "cross recall@3", cross.RecallAt3, 1)
	approx(t, "cross recall", cross.RecallAt10, 1)
	if cross.Leaks != 0 {
		t.Fatalf("cross leaks = %d, want 0", cross.Leaks)
	}
	approx(t, "cross latency p50", cross.LatencyMsP50, 10)
	approx(t, "cross context mean", cross.ContextTokensMean, 100)
}

func TestAggregateEmpty(t *testing.T) {
	m := Aggregate(nil)
	if m.Cases != 0 || m.RankingCases != 0 || m.Leaks != 0 ||
		m.RecallAt1 != 0 || m.RecallAt3 != 0 || m.RecallAt10 != 0 || m.MRR != 0 || m.NDCGAt10 != 0 ||
		m.LatencyMsP50 != 0 || m.LatencyMsP95 != 0 ||
		m.ContextTokensMean != 0 || m.ContextTokensP50 != 0 {
		t.Fatalf("Aggregate(nil) = %+v, want zero", m)
	}
	report := AggregateSystem(nil)
	if report.Overall.Cases != 0 || len(report.ByCategory) != 0 || len(report.ByLanguage) != 0 || report.CrossLingual.Cases != 0 {
		t.Fatalf("AggregateSystem(nil) = %+v, want empty", report)
	}
}
