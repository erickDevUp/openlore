package locomoconv

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"openlore/internal/bench/locomo"
	"openlore/internal/evals"
)

func assertNear(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s = %.12f, want %.12f", name, got, want)
	}
}

func TestScoreQuestionMatchesRanking(t *testing.T) {
	got := scoreQuestion([]string{"D1:1", "D1:2"}, [][]string{{"D9:9"}, {"D1:2"}, {"D1:1"}})
	assertNear(t, "recall_at_1", got.RecallAt1, 0)
	assertNear(t, "recall_at_3", got.RecallAt3, 1)
	assertNear(t, "recall_at_10", got.RecallAt10, 1)
	assertNear(t, "mrr", got.MRR, 0.5)
}

func TestAggregateStyleAndCounts(t *testing.T) {
	outcomes := []queryOutcome{
		{SampleID: "c1", Style: StyleDialog, Scored: true, Score: evals.RankingScore{RecallAt1: 1, RecallAt3: 1, RecallAt10: 1, MRR: 1, NDCGAt10: 1}, Complete: locomo.CompleteEvidenceResult{Five: true, Short: true, Long: true}, LatencyMs: 10, TokensReturned: 100},
		{SampleID: "c1", Style: StyleDialog, Scored: true, Score: evals.RankingScore{RecallAt10: 1, MRR: 0.5}, Complete: locomo.CompleteEvidenceResult{Short: true}, LatencyMs: 20, TokensReturned: 200, UnresolvedTokens: 1},
		{SampleID: "c1", Style: StyleDialog, Scored: false, TokensReturned: 999}, // excluded question
		{SampleID: "c1", Style: StyleImplicit, Scored: true, Score: evals.RankingScore{RecallAt10: 0.5, MRR: 0.25}, Complete: locomo.CompleteEvidenceResult{Long: true}, LatencyMs: 30, TokensReturned: 300, UnresolvedTokens: 2},
	}
	dm := aggregateStyle(filterStyle(outcomes, StyleDialog))
	if dm.Questions != 2 {
		t.Fatalf("dialog questions = %d, want 2", dm.Questions)
	}
	assertNear(t, "dialog r10", dm.RecallAt10, 1)
	assertNear(t, "dialog mrr", dm.MRR, 0.75)
	assertNear(t, "dialog five", dm.CompleteEvidence.FivePercent, 50)
	assertNear(t, "dialog short", dm.CompleteEvidence.ShortPercent, 100)
	assertNear(t, "dialog long", dm.CompleteEvidence.LongPercent, 50)
	// Nearest-rank p50 over [10, 20] = 10; p95 = 20.
	assertNear(t, "dialog p50", dm.Latency.P50Ms, 10)
	assertNear(t, "dialog p95", dm.Latency.P95Ms, 20)
	assertNear(t, "dialog tokens mean", dm.TokensPerQuery.Mean, 150)
	assertNear(t, "dialog tokens p50", dm.TokensPerQuery.P50, 100)
	assertNear(t, "dialog tokens p95", dm.TokensPerQuery.P95, 200)

	ds := &Dataset{Conversations: []Conversation{{SampleID: "c1", QA: []QA{{SupportiveMemory: []SupportiveRef{{DiaID: "D1:1"}}}}}}}
	counts := buildCounts(ds, outcomes, 3, 1)
	if counts.QueriesTotal != 4 || counts.QueriesScored != 3 || counts.QueriesExcluded != 1 {
		t.Fatalf("counts = %+v", counts)
	}
	if counts.UnresolvedEvidenceTokens != 3 || counts.UnresolvedEvidenceQuestions != 2 {
		t.Fatalf("unresolved counts = %+v", counts)
	}
	if counts.ByStyle[StyleDialog].QuestionsTotal != 3 || counts.ByStyle[StyleDialog].QuestionsScored != 2 {
		t.Fatalf("dialog counts = %+v", counts.ByStyle[StyleDialog])
	}
	if counts.ByStyle[StyleImplicit].QuestionsTotal != 1 || counts.SupportiveMemoryEntries != 1 {
		t.Fatalf("implicit/supportive counts = %+v", counts)
	}
}

func TestSummarySpreadAndMarkdown(t *testing.T) {
	run1 := RepeatResult{
		Repeat: 1,
		Overall: StyleMetrics{
			Questions: 2, RankingScore: evals.RankingScore{RecallAt1: 0.5, RecallAt3: 0.5, RecallAt10: 0.5, MRR: 0.5, NDCGAt10: 0.5},
			CompleteEvidence: CompleteMetrics{Questions: 2, FiveHits: 1, FivePercent: 50, ShortHits: 1, ShortPercent: 50, LongHits: 2, LongPercent: 100},
			Latency:          LatencyStats{Queries: 2, MeanMs: 10, P50Ms: 10, P95Ms: 20},
			TokensPerQuery:   TokenStats{Queries: 2, Mean: 120, P50: 100, P95: 140},
		},
		ByStyle:        map[string]StyleMetrics{StyleDialog: {Questions: 2, RankingScore: evals.RankingScore{RecallAt10: 0.5, MRR: 0.5}, CompleteEvidence: CompleteMetrics{Questions: 2, FivePercent: 50, ShortPercent: 50, LongPercent: 100}, Latency: LatencyStats{Queries: 2, P50Ms: 10, P95Ms: 20}, TokensPerQuery: TokenStats{Queries: 2, Mean: 120, P50: 100, P95: 140}}},
		ByConversation: map[string]RankingMetrics{"conv-1": {Questions: 2, RankingScore: evals.RankingScore{RecallAt10: 0.5, MRR: 0.5}}},
		Resources:      ResourcesMeta{PeakRSSMiB: 12.5, IngestTurnsPerSecond: 3.0, RuntimeSeconds: 4.5, DiskPeakConversationBytes: 100},
	}
	run2 := run1
	run2.Repeat = 2
	run2.Overall.RecallAt10 = 0.75
	run2.Overall.MRR = 0.7
	run2.ByStyle = map[string]StyleMetrics{StyleDialog: {Questions: 2, RankingScore: evals.RankingScore{RecallAt10: 0.75, MRR: 0.7}, CompleteEvidence: CompleteMetrics{Questions: 2, FivePercent: 50, ShortPercent: 100, LongPercent: 100}, Latency: LatencyStats{Queries: 2, P50Ms: 12, P95Ms: 24}, TokensPerQuery: TokenStats{Queries: 2, Mean: 180, P50: 200, P95: 240}}}
	summary := summarizeRuns([]RepeatResult{run1, run2})
	assertNear(t, "summary r10 mean", summary.Overall.RecallAt10.Mean, 0.625)
	assertNear(t, "summary r10 spread", summary.Overall.RecallAt10.Spread, 0.25)
	assertNear(t, "dialog short mean", summary.ByStyle[StyleDialog].Short.Mean, 75)
	assertNear(t, "dialog short spread", summary.ByStyle[StyleDialog].Short.Spread, 50)
	assertNear(t, "overall tokens mean", summary.Overall.TokensMean.Mean, 120)
	assertNear(t, "dialog tokens p50", summary.ByStyle[StyleDialog].TokensP50.Mean, 150)

	report := &Report{
		SchemaVersion: SchemaVersion,
		Metadata: Metadata{
			GeneratedAt: "2026-12-26T00:00:00Z",
			RunID:       "locomoconv@v1-20261226T0000Z-abc1234",
			System:      "test", OpenLoreVersion: "openlore dev",
			Legend:    LegendMeta{Protocol: LegendProtocol, Embedder: "test-embedder", TokensPerQuery: TokensPerQueryLegend, SharedBank: SharedBankLegend},
			Gates:     benchmarkGates(),
			Model:     ModelMeta{Name: "m", RetrievalMode: RetrievalModeHybrid},
			Dataset:   DatasetMeta{Name: DatasetName, Source: DatasetSource, URL: DatasetURL, Commit: DatasetCommit, SHA256: DatasetSHA256, MultimemName: MultimemName, MultimemURL: MultimemURL, MultimemSHA256: MultimemSHA256, License: LicenseNote},
			Tokenizer: TokenizerMeta{Name: locomo.QwenTokenizerName, Revision: locomo.QwenTokenizerRevision, SHA256: "x", Mode: "exact", Separator: "newline"},
			TopK:      TopK, Limit: SearchLimit, Cost: CostNote,
			Counts: Counts{Conversations: 1, QueriesTotal: 2, QueriesScored: 2},
		},
		Runs: []RepeatResult{run1, run2}, Summary: summary,
	}
	md := RenderMarkdown(report)
	for _, want := range []string{"# OpenLore LoCoMo-Conv", "Run id: `locomoconv@v1-20261226T0000Z-abc1234`", "Legend: protocol=`retrieval-only (adapted)`", "Gates: leaks=n/a", "Tokens returned per query", "Summary across repeats", "style dialog", "Repeat 2", "By conversation (last repeat)", "counterfactual"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q\n%s", want, md)
		}
	}
	data, err := MarshalJSON(report)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	if !strings.Contains(string(data), `"schema_version": 2`) || !strings.Contains(string(data), `"summary"`) ||
		!strings.Contains(string(data), `"tokens_per_query"`) || !strings.Contains(string(data), `"shared_bank"`) {
		t.Fatalf("unexpected json: %s", string(data))
	}
}

func TestValidateRunID(t *testing.T) {
	if err := ValidateRunID("locomoconv-main@v1-20261227T0145Z-e9b0c63"); err != nil {
		t.Fatalf("valid run-id rejected: %v", err)
	}
	for _, bad := range []string{"", "locomoconv-main", "locomoconv-main@v1-20261227T0145Z", "locomoconv-main@v1-20261227T0145Z-XYZ"} {
		if err := ValidateRunID(bad); err == nil {
			t.Fatalf("invalid run-id %q accepted", bad)
		}
	}
}

func TestWriteReportsNoOverwrite(t *testing.T) {
	report := &Report{
		SchemaVersion: SchemaVersion,
		Metadata: Metadata{
			GeneratedAt: "2026-12-26T00:00:00Z",
			RunID:       "locomoconv@v1-20261226T0000Z-abc1234",
			System:      "test",
			Legend:      LegendMeta{Protocol: LegendProtocol, Embedder: "m", TokensPerQuery: TokensPerQueryLegend, SharedBank: SharedBankLegend},
			Gates:       benchmarkGates(),
		},
	}
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "run.json")
	mdPath := filepath.Join(dir, "run.md")
	if err := WriteReports(report, jsonPath, mdPath); err != nil {
		t.Fatalf("first WriteReports: %v", err)
	}
	before, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if err := WriteReports(report, jsonPath, mdPath); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second WriteReports error = %v, want already exists", err)
	}
	after, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read report after overwrite attempt: %v", err)
	}
	if string(before) != string(after) {
		t.Fatalf("existing report was modified")
	}
}

func TestMetricRangeEmpty(t *testing.T) {
	if got := metricRange(nil); got != (MetricRange{}) {
		t.Fatalf("metricRange(nil) = %+v, want zero", got)
	}
	if got := metricsRangeFromStyles(nil); got != (MetricsRange{}) {
		t.Fatalf("metricsRangeFromStyles(nil) = %+v, want zero", got)
	}
}
