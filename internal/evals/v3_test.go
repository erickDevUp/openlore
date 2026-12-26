package evals

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	featureembeddings "openlore/internal/features/embeddings"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/modelregistry"
)

func TestV3SetAndDifficultyValidation(t *testing.T) {
	base := validV2Case()
	for _, set := range allSets() {
		c := base
		c.Set = set
		if err := validateCase(c); err != nil {
			t.Errorf("set %q rejected: %v", set, err)
		}
	}
	if len(Sets) != 5 || Sets[0] != SetRetrievalCore || Sets[2] != SetUpdatesLineage || Sets[4] != SetEfficiencyContext {
		t.Fatalf("Sets order = %v", Sets)
	}
	badSet := base
	badSet.Set = "unknown-set"
	if err := validateCase(badSet); err == nil || !strings.Contains(err.Error(), "set") {
		t.Fatalf("unknown set error = %v", err)
	}
	for _, difficulty := range []string{"easy", "medium", "hard"} {
		c := base
		c.Difficulty = difficulty
		if err := validateCase(c); err != nil {
			t.Errorf("difficulty %q rejected: %v", difficulty, err)
		}
	}
	for _, difficulty := range []string{" hard", "hard ", "   ", "expert", "EASY"} {
		c := base
		c.Difficulty = difficulty
		if err := validateCase(c); err == nil || !strings.Contains(err.Error(), "difficulty") {
			t.Errorf("difficulty %q error = %v", difficulty, err)
		}
	}
}

func TestNoiseAt10AndTokensP95(t *testing.T) {
	expected := [][]string{{"m1"}}
	returned := [][]string{{"m1", "evt1"}, {"d2"}, {"d3"}, {"m4"}}
	if got := NoiseAt10(expected, returned); got != 3 {
		t.Fatalf("NoiseAt10 = %d, want 3", got)
	}
	if got := NoiseAt10(nil, returned); got != 4 {
		t.Fatalf("NoiseAt10(empty expected) = %d, want 4", got)
	}
	twelve := make([][]string, 12)
	for i := range twelve {
		twelve[i] = []string{"noise"}
	}
	twelve[0] = []string{"m1"}
	if got := NoiseAt10(expected, twelve); got != 9 {
		t.Fatalf("NoiseAt10 top-10 cap = %d, want 9", got)
	}
	results := []CaseResult{
		{CaseID: "r1", Ranking: &RankingScore{RecallAt1: 1, RecallAt3: 1, RecallAt10: 1, MRR: 1, NDCGAt10: 1}, ContextTokens: 10, NoiseAt10: 1},
		{CaseID: "r2", Ranking: &RankingScore{RecallAt1: 0, RecallAt3: 1, RecallAt10: 1, MRR: 0.5, NDCGAt10: 1}, ContextTokens: 30, NoiseAt10: 3},
		{CaseID: "r3", ExpectEmpty: true, ContextTokens: 50},
	}
	m := Aggregate(results)
	if m.NoiseAt10Sum != 4 || m.NoiseAt10Mean != 2 {
		t.Fatalf("noise aggregate = sum %d mean %v, want 4 / 2", m.NoiseAt10Sum, m.NoiseAt10Mean)
	}
	if m.ContextTokensMean != 30 || m.ContextTokensP50 != 30 || m.ContextTokensP95 != 50 {
		t.Fatalf("context percentiles mean=%v p50=%v p95=%v, want 30/30/50", m.ContextTokensMean, m.ContextTokensP50, m.ContextTokensP95)
	}
}

func TestRunReferenceOracle(t *testing.T) {
	summary := RunReferenceOracle(fixtureDataset(t))
	if summary.Failed != 0 || summary.Passed != 4 || summary.RankingCases != 3 || summary.Leaks != 0 {
		t.Fatalf("oracle summary = %+v, want all 4 cases passed", summary)
	}
	if summary.MinRecallAt10 != 1 || summary.MinMRR != 1 || summary.MinNDCGAt10 != 1 {
		t.Fatalf("oracle min metrics = %+v, want 1.0", summary)
	}

	overlap := validV2Case()
	overlap.ForbidRefs = []string{"m2"} // expected_ids and forbid_refs must be disjoint
	summary = RunReferenceOracle([]Case{overlap})
	if summary.Failed != 1 || summary.Leaks != 0 || !strings.Contains(strings.Join(summary.Failures, ";"), "overlaps forbid_refs") {
		t.Fatalf("oracle overlap summary = %+v, want overlap failure", summary)
	}

	badAbstention := validV2Case()
	badAbstention.ExpectEmpty = true
	badAbstention.ExpectedIDs = []string{"m2"}
	summary = RunReferenceOracle([]Case{badAbstention})
	if summary.Failed != 1 || !strings.Contains(strings.Join(summary.Failures, ";"), "expected_ids") {
		t.Fatalf("oracle bad abstention summary = %+v, want failure", summary)
	}

	// The oracle asserts hard gates too: as_of, lineage and abstention.
	gateSummary := RunReferenceOracle(v2FixtureCases())
	if gateSummary.Failed != 0 || gateSummary.Passed != 4 {
		t.Fatalf("oracle v2 fixture summary = %+v, want 4 passed", gateSummary)
	}
	if gateSummary.AsOfCases != 1 || gateSummary.LineageCases != 1 || gateSummary.AbstentionCases != 1 {
		t.Fatalf("oracle gate counts = as_of %d lineage %d abstention %d, want 1/1/1",
			gateSummary.AsOfCases, gateSummary.LineageCases, gateSummary.AbstentionCases)
	}
	badLineage := v2FixtureCases()[1]
	badLineage.ExpectChain = []string{"m1"} // does not match declared m1,m2
	lineageSummary := RunReferenceOracle([]Case{badLineage})
	if lineageSummary.Failed != 1 || !strings.Contains(strings.Join(lineageSummary.Failures, ";"), "lineage gate") {
		t.Fatalf("oracle bad lineage summary = %+v, want lineage gate failure", lineageSummary)
	}
	badContextLineage := v2FixtureCases()[1]
	badContextLineage.ChainRef = ""
	badContextLineage.ExpectChain = nil
	badContextLineage.ExpectContextLineage = true
	ctxLineageSummary := RunReferenceOracle([]Case{badContextLineage})
	if ctxLineageSummary.Failed != 1 || !strings.Contains(strings.Join(ctxLineageSummary.Failures, ";"), "expect_context_lineage") {
		t.Fatalf("oracle missing context lineage summary = %+v, want failure", ctxLineageSummary)
	}
}

func TestValidateDatasetExistingSuites(t *testing.T) {
	for _, dir := range []string{filepath.Join("datasets", "v1.1"), filepath.Join("datasets", "v2")} {
		report, err := ValidateDataset(dir)
		if err != nil {
			t.Fatalf("ValidateDataset(%s): %v", dir, err)
		}
		if report.Cases == 0 || report.Oracle.Failed != 0 || report.Oracle.Passed != report.Cases || report.Oracle.MinRecallAt10 != 1 {
			t.Fatalf("ValidateDataset(%s) = %+v", dir, report)
		}
		if len(report.Files) == 0 || report.Files[0].SHA256 == "" {
			t.Fatalf("ValidateDataset(%s) missing file hashes: %+v", dir, report)
		}
		if strings.HasSuffix(dir, "v2") && (report.ManifestSHA256 == "" || report.Suite != "openlore-evals-v2@v2") {
			t.Fatalf("ValidateDataset(%s) missing manifest metadata: %+v", dir, report)
		}
	}
}

func writeManifestFixture(t *testing.T, extraCase func(*Case)) (dir, manifestPath, casePath string, caseCount int) {
	t.Helper()
	dir = t.TempDir()
	cases := fixtureDataset(t)
	if extraCase != nil {
		extraCase(&cases[0])
	}
	casePath = writeDatasetInDir(t, dir, "retrieval-core.jsonl", cases[:1])
	raw, err := os.ReadFile(casePath)
	if err != nil {
		t.Fatalf("read fixture case: %v", err)
	}
	sum := sha256.Sum256(raw)
	manifest := map[string]any{
		"dataset": "evals",
		"version": "v3",
		"files": []map[string]any{{
			"set":    SetRetrievalCore,
			"path":   "retrieval-core.jsonl",
			"cases":  1,
			"sha256": hex.EncodeToString(sum[:]),
		}},
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	manifestPath = filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(manifestPath, data, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return dir, manifestPath, casePath, 1
}

func writeDatasetInDir(t *testing.T, dir, name string, cases []Case) string {
	t.Helper()
	path := filepath.Join(dir, name)
	var b strings.Builder
	for _, c := range cases {
		data, err := json.Marshal(c)
		if err != nil {
			t.Fatalf("marshal case %q: %v", c.ID, err)
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func TestValidateDatasetManifestSHAAndCounts(t *testing.T) {
	dir, _, _, _ := writeManifestFixture(t, func(c *Case) { c.Set = SetEfficiencyContext; c.Difficulty = "hard" })
	report, err := ValidateDataset(dir)
	if err != nil {
		t.Fatalf("ValidateDataset(manifest dir): %v", err)
	}
	if report.Suite != "evals@v3" || report.Cases != 1 || report.Oracle.Failed != 0 || len(report.Files) != 1 {
		t.Fatalf("validation report = %+v", report)
	}
	// Directory fallback without manifest still resolves sorted JSONL files.
	noManifestDir := t.TempDir()
	writeDatasetInDir(t, noManifestDir, "b.jsonl", []Case{fixtureDataset(t)[0]})
	resolved, err := ResolveDatasetPaths(noManifestDir)
	if err != nil || len(resolved.Paths) != 1 || resolved.Manifest != nil {
		t.Fatalf("ResolveDatasetPaths(no manifest) = %+v, %v", resolved, err)
	}

	// Wrong declared sha256 must fail validation.
	mutateManifest(t, dir, func(m map[string]any) {
		m["files"].([]any)[0].(map[string]any)["sha256"] = strings.Repeat("0", 64)
	})
	if _, err := ValidateDataset(dir); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("ValidateDataset(bad sha) error = %v", err)
	}
}

func TestValidateDatasetManifestDeclaredCasesMismatch(t *testing.T) {
	dir, _, _, _ := writeManifestFixture(t, nil)
	mutateManifest(t, dir, func(m map[string]any) {
		m["files"].([]any)[0].(map[string]any)["cases"] = 5
	})
	if _, err := ValidateDataset(dir); err == nil || !strings.Contains(err.Error(), "declares 5 cases") {
		t.Fatalf("ValidateDataset(bad cases) error = %v", err)
	}
}

func mutateManifest(t *testing.T, dir string, mutate func(map[string]any)) {
	t.Helper()
	path := filepath.Join(dir, "manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	mutate(m)
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("encode manifest: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
}

func TestRunnerV3ManifestMetadataAndMetrics(t *testing.T) {
	dir, manifestPath, _, _ := writeManifestFixture(t, func(c *Case) {
		c.Set = SetEfficiencyContext
		c.Difficulty = "hard"
	})
	resolved, err := ResolveDatasetPaths(dir)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	report, err := Run(context.Background(), Config{
		CasesPaths:   resolved.Paths,
		ManifestPath: manifestPath,
		Systems:      []string{SystemB},
		Repeat:       2,
	})
	if err != nil {
		t.Fatalf("Run(v3 manifest): %v", err)
	}
	ds := report.Metadata.Dataset
	if ds.Suite != "evals@v3" || ds.Name != "evals" || ds.Version != "v3" || ds.ManifestPath == "" || ds.ManifestSHA256 == "" {
		t.Fatalf("dataset metadata = %+v", ds)
	}
	if len(ds.Files) != 1 || ds.Files[0].SHA256 == "" || ds.Files[0].Cases != 1 {
		t.Fatalf("dataset files = %+v", ds.Files)
	}
	if ds.BySet[SetEfficiencyContext] != 1 || ds.ByDifficulty["hard"] != 1 {
		t.Fatalf("dataset grouping = by_set %+v by_difficulty %+v", ds.BySet, ds.ByDifficulty)
	}
	meta := report.Metadata
	if meta.Ingest.Items == 0 || meta.Ingest.Seconds <= 0 || meta.Ingest.ItemsPerSecond <= 0 {
		t.Fatalf("ingest metadata = %+v, want positive throughput", meta.Ingest)
	}
	if meta.CostUSD != 0 {
		t.Fatalf("cost_usd = %v, want 0", meta.CostUSD)
	}
	if meta.PeakRSSBytes < 0 || meta.PeakRSSMiB < 0 {
		t.Fatalf("peak rss = %d bytes / %v mib", meta.PeakRSSBytes, meta.PeakRSSMiB)
	}
	if meta.Determinism == nil || !meta.Determinism.Identical || meta.Determinism.Repeats != 2 || len(meta.Determinism.MetricSHA256) != 2 {
		t.Fatalf("determinism = %+v", meta.Determinism)
	}
	if meta.Determinism.MetricSHA256[0] != meta.Determinism.MetricSHA256[1] {
		t.Fatalf("repeat digests differ: %v", meta.Determinism.MetricSHA256)
	}
	m := report.Systems[SystemB].Overall
	if m.ContextTokensP95 < m.ContextTokensP50 || m.ContextTokensP95 <= 0 {
		t.Fatalf("context tokens mean/p50/p95 = %v/%v/%v", m.ContextTokensMean, m.ContextTokensP50, m.ContextTokensP95)
	}
	if m.ContextBudgetCases != 1 || m.ContextBudgetViolations != 0 {
		t.Fatalf("context budget cases/violations = %d/%d, want 1/0", m.ContextBudgetCases, m.ContextBudgetViolations)
	}
	md := RenderMarkdown(report)
	for _, want := range []string{
		"# OpenLore evals@v3",
		"## Speed, tokens & cost",
		"Tokens/query mean",
		"Noise@10 mean",
		"Tokens/query convention: chars/4",
		"Cost: US$0.00",
		"## Determinism",
		"quality/gate metrics identical: true",
		"Dataset manifest:",
		"difficulty=hard=1",
		"noise@10 = mean number of top-10 returned items",
		"Context budget violations/checked",
		"memory_get_context keeps packed context tokens <= retrieval.context_tokens",
		"expected_fail is not used to hang a case off gate",
		"as_of_accuracy counts only cases with non-empty expected_ids",
		"expect_empty cases with as_of are covered by abstention",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("v3 markdown missing %q\n%s", want, md)
		}
	}
	for _, unwanted := range []string{
		"expect_empty as_of cases count only when no item returned",
		"- as_of_accuracy = fraction of as_of cases",
	} {
		if strings.Contains(md, unwanted) {
			t.Errorf("v3 markdown contains conflicting v2 legend %q\n%s", unwanted, md)
		}
	}
}

func TestRunnerRepeatSingleRunBackwardCompatible(t *testing.T) {
	path := writeDataset(t, fixtureDataset(t))
	report, err := Run(context.Background(), Config{CasesPath: path, Systems: []string{SystemB}})
	if err != nil {
		t.Fatalf("Run single: %v", err)
	}
	if report.Metadata.Determinism != nil {
		t.Fatalf("single run determinism = %+v, want nil", report.Metadata.Determinism)
	}
	raw, err := MarshalJSON(report)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	if strings.Contains(string(raw), `"determinism"`) {
		t.Fatalf("single-run JSON must omit determinism:\n%s", raw)
	}
	for _, want := range []string{`"ingest"`, `"peak_rss_bytes"`, `"peak_rss_mib"`, `"cost_usd": 0`, `"context_tokens_p95"`, `"noise_at_10_mean"`, `"context_budget_cases"`, `"context_budget_violations"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("report JSON missing %q", want)
		}
	}
}

func TestDeterminismDiffReportsMetricDifferences(t *testing.T) {
	a, _ := json.Marshal(map[string]any{"B/case-1": map[string]any{"ranking": map[string]any{"recall_at_1": 1.0}, "leaked": false}})
	b, _ := json.Marshal(map[string]any{"B/case-1": map[string]any{"ranking": map[string]any{"recall_at_1": 0.5}, "leaked": true}})
	det := buildDeterminism(2, []string{"a", "b"}, [][]byte{a, b})
	if det.Identical {
		t.Fatal("buildDeterminism identical = true, want false")
	}
	joined := strings.Join(det.Diffs, "\n")
	if !strings.Contains(joined, "B/case-1.ranking.recall_at_1") || !strings.Contains(joined, "B/case-1.leaked") {
		t.Fatalf("determinism diffs = %v", det.Diffs)
	}
	// Timing is excluded from caseQualityOutcome: latency differences cannot appear.
	r1 := CaseResult{CaseID: "c", LatencyMs: 1, Ranking: &RankingScore{RecallAt1: 1}}
	r2 := CaseResult{CaseID: "c", LatencyMs: 999, Ranking: &RankingScore{RecallAt1: 1}}
	o1, _ := json.Marshal(caseQualityOutcomeFromResult(r1))
	o2, _ := json.Marshal(caseQualityOutcomeFromResult(r2))
	if string(o1) != string(o2) {
		t.Fatalf("latency leaked into determinism outcome: %s vs %s", o1, o2)
	}
}

func TestFormatRunIDAndReportRunID(t *testing.T) {
	ts := time.Date(2026, 12, 25, 15, 4, 5, 0, time.UTC)
	got, err := FormatRunID("evals", "v3", "abcdef1234567890", ts)
	if err != nil {
		t.Fatalf("FormatRunID: %v", err)
	}
	if want := "evals@v3-20261225T1504Z-abcdef1"; got != want {
		t.Fatalf("FormatRunID = %q, want %q", got, want)
	}
	if _, err := FormatRunID("", "v3", "abcdef1", ts); err == nil {
		t.Fatal("FormatRunID missing dataset error = nil")
	}
	if _, err := FormatRunID("evals", "v3", "abcdef1", ts); err != nil {
		t.Fatalf("FormatRunID short commit: %v", err)
	}
	report := sampleReport()
	report.Metadata.Dataset.Name = "evals"
	report.Metadata.Dataset.Version = "v3"
	report.Metadata.GeneratedAt = "2026-12-25T15:04:05Z"
	report.Metadata.OpenLoreCommit = "abcdef1234567890"
	got, err = ReportRunID(report)
	if err != nil || got != "evals@v3-20261225T1504Z-abcdef1" {
		t.Fatalf("ReportRunID = %q, %v", got, err)
	}
	report.Metadata.Dataset.Name = ""
	if _, err := ReportRunID(report); err == nil {
		t.Fatal("ReportRunID without manifest name error = nil")
	}
}

type fileEmbedder struct {
	featureembeddings.Embedder
	file string
}

func (e fileEmbedder) ModelFile() string { return e.file }

func TestRunnerV3EmbedderMetadataAndE5Rejection(t *testing.T) {
	dir, manifestPath, _, _ := writeManifestFixture(t, nil)
	resolved, err := ResolveDatasetPaths(dir)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	report, err := Run(context.Background(), Config{
		CasesPaths:   resolved.Paths,
		ManifestPath: manifestPath,
		Systems:      []string{SystemC},
		LoadEmbedder: func(ctx context.Context, cacheDir string) (featureembeddings.Embedder, error) {
			fake, err := infraembeddings.NewFakeEmbedder(modelregistry.Default().ID, 8)
			if err != nil {
				return nil, err
			}
			return fileEmbedder{Embedder: fake, file: "onnx/model.onnx"}, nil
		},
	})
	if err != nil {
		t.Fatalf("Run(v3 C): %v", err)
	}
	model := report.Metadata.Model
	if model.Name != modelregistry.Default().ID || model.Dim != 8 || model.File != "onnx/model.onnx" {
		t.Fatalf("model metadata = %+v", model)
	}

	_, err = Run(context.Background(), Config{
		CasesPaths:   resolved.Paths,
		ManifestPath: manifestPath,
		Systems:      []string{SystemC},
		LoadEmbedder: func(ctx context.Context, cacheDir string) (featureembeddings.Embedder, error) {
			return infraembeddings.NewFakeEmbedder("intfloat/multilingual-e5-small", 8)
		},
	})
	if err == nil || !strings.Contains(err.Error(), "e5-small") || !strings.Contains(err.Error(), "granite") {
		t.Fatalf("Run(v3 e5) error = %v, want granite rejection", err)
	}
}
