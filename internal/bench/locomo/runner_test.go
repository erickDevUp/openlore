package locomo

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func buildStubTo(t *testing.T, bin string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatalf("create stub dir: %v", err)
	}
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if _, err := os.Stat(goBin); err != nil {
		goBin = "go"
	}
	cmd := exec.Command(goBin, "build", "-o", bin, "./testdata/stub")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build stub MCP server: %v\n%s", err, out)
	}
}

func buildStub(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "openlore")
	buildStubTo(t, bin)
	return bin
}

func copyExecutable(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %q: %v", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("create dir for %q: %v", dst, err)
	}
	if err := os.WriteFile(dst, data, 0o755); err != nil {
		t.Fatalf("write %q: %v", dst, err)
	}
}

func TestStubEndToEnd(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	fixtureSHA := testFileSHA(t, fixture)
	workDir := t.TempDir()
	fixedNow := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

	report, err := Run(Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  fixtureSHA,
		WorkDir:        workDir,
		Now:            func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	// Per-conversation temp dirs are removed and no DB remains.
	entries, err := os.ReadDir(workDir)
	if err != nil {
		t.Fatalf("read work dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("work dir not empty after run: %v", entries)
	}

	if report.SchemaVersion != SchemaVersion {
		t.Fatalf("schema_version = %d, want %d", report.SchemaVersion, SchemaVersion)
	}
	meta := report.Metadata
	if meta.GeneratedAt != "2026-12-21T12:00:00Z" {
		t.Fatalf("generated_at = %q", meta.GeneratedAt)
	}
	if meta.Dataset.Name != DatasetName || meta.Dataset.Source != DatasetSource ||
		meta.Dataset.URL != DatasetURL || meta.Dataset.Commit != DatasetCommit ||
		meta.Dataset.SHA256 != fixtureSHA {
		t.Fatalf("dataset metadata = %+v", meta.Dataset)
	}
	if info, err := os.Stat(fixture); err != nil || meta.Dataset.Bytes != info.Size() {
		t.Fatalf("dataset bytes = %d (err %v), want %d", meta.Dataset.Bytes, err, info.Size())
	}
	if meta.OpenLoreVersion != "openlore stub-0.1" {
		t.Fatalf("openlore_version = %q", meta.OpenLoreVersion)
	}
	if meta.OpenLoreBinarySHA256 != testFileSHA(t, stub) {
		t.Fatalf("openlore_binary_sha256 = %q", meta.OpenLoreBinarySHA256)
	}
	if meta.Model.Name != ModelName || meta.Model.BankMode != ModelBankMode {
		t.Fatalf("model metadata = %+v", meta.Model)
	}
	if meta.TopK != 10 || meta.Limit != 10 {
		t.Fatalf("top_k=%d limit=%d, want 10/10", meta.TopK, meta.Limit)
	}
	if len(meta.ExcludedCategories) != 1 || meta.ExcludedCategories[0] != 5 {
		t.Fatalf("excluded_categories = %v, want [5]", meta.ExcludedCategories)
	}
	if meta.Host.GOOS != runtime.GOOS || meta.Host.GOARCH != runtime.GOARCH {
		t.Fatalf("host = %+v, want %s/%s", meta.Host, runtime.GOOS, runtime.GOARCH)
	}
	if meta.RuntimeSeconds < 0 {
		t.Fatalf("runtime_seconds = %f, want >= 0", meta.RuntimeSeconds)
	}

	wantCounts := Counts{
		Conversations:               1,
		Sessions:                    2,
		TurnsIngested:               4,
		QuestionsTotal:              7,
		ExcludedCategory5:           1,
		QuestionsConsidered:         6,
		QuestionsScored:             5,
		QuestionsExcluded:           1,
		UnresolvedEvidenceTokens:    1,
		UnresolvedEvidenceQuestions: 1,
	}
	if meta.Counts != wantCounts {
		t.Fatalf("counts = %+v, want %+v", meta.Counts, wantCounts)
	}

	// Expected scores from the stub rankings:
	// cat1 D1:2,D1:1 of [D1:2,D1:1] -> R@1=.5,R@3=1,R@10=1,MRR=1,nDCG=1
	// cat4 D2:1 of [D2:1] (deduped) -> all 1
	// cat2 D2:1 of [D2:2,D2:1] -> R@1=0,R@3=1,R@10=1,MRR=.5,nDCG=1/log2(3)
	// cat3 D1:1 of [D1:1] -> all 1
	// cat4 D2:2 of [D2:2] (duplicate text, tag mapping) -> all 1
	ndcgTemporal := 1 / math.Log2(3)
	overall := report.Overall
	if overall.Questions != 5 {
		t.Fatalf("overall questions = %d, want 5", overall.Questions)
	}
	assertNear(t, "overall recall_at_1", overall.RecallAt1, 0.7)
	assertNear(t, "overall recall_at_3", overall.RecallAt3, 1.0)
	assertNear(t, "overall recall_at_10", overall.RecallAt10, 1.0)
	assertNear(t, "overall mrr", overall.MRR, 0.9)
	assertNear(t, "overall ndcg_at_10", overall.NDCGAt10, (4+ndcgTemporal)/5)

	wantCategories := map[string]struct {
		name string
		n    int
		r1   float64
		mrr  float64
		ndcg float64
	}{
		"1": {name: "multi-hop", n: 1, r1: 0.5, mrr: 1, ndcg: 1},
		"2": {name: "temporal", n: 1, r1: 0, mrr: 0.5, ndcg: ndcgTemporal},
		"3": {name: "open-domain", n: 1, r1: 1, mrr: 1, ndcg: 1},
		"4": {name: "single-hop", n: 2, r1: 1, mrr: 1, ndcg: 1},
	}
	if len(report.ByCategory) != len(wantCategories) {
		t.Fatalf("by_category keys = %v, want 4 categories", report.ByCategory)
	}
	for key, want := range wantCategories {
		got, ok := report.ByCategory[key]
		if !ok {
			t.Fatalf("missing category %q", key)
		}
		if got.Name != want.name || got.Questions != want.n {
			t.Fatalf("category %s = %+v, want name %q questions %d", key, got, want.name, want.n)
		}
		assertNear(t, "category "+key+" recall_at_1", got.RecallAt1, want.r1)
		assertNear(t, "category "+key+" recall_at_3", got.RecallAt3, 1)
		assertNear(t, "category "+key+" recall_at_10", got.RecallAt10, 1)
		assertNear(t, "category "+key+" mrr", got.MRR, want.mrr)
		assertNear(t, "category "+key+" ndcg_at_10", got.NDCGAt10, want.ndcg)
	}

	conv, ok := report.ByConversation["conv-test"]
	if !ok {
		t.Fatalf("by_conversation = %v, missing conv-test", report.ByConversation)
	}
	if len(report.ByConversation) != 1 || conv.Questions != 5 {
		t.Fatalf("by_conversation = %+v", report.ByConversation)
	}
	assertNear(t, "conv recall_at_1", conv.RecallAt1, 0.7)
	assertNear(t, "conv mrr", conv.MRR, 0.9)
	assertNear(t, "conv ndcg_at_10", conv.NDCGAt10, (4+ndcgTemporal)/5)

	if report.Latency.Queries != 5 {
		t.Fatalf("latency queries = %d, want 5", report.Latency.Queries)
	}
	if report.Latency.MeanMs < 0 || report.Latency.P50Ms < 0 || report.Latency.P95Ms < report.Latency.P50Ms {
		t.Fatalf("latency stats = %+v", report.Latency)
	}

	if len(report.ExcludedQuestions) != 1 {
		t.Fatalf("excluded questions = %+v, want 1", report.ExcludedQuestions)
	}
	excluded := report.ExcludedQuestions[0]
	if excluded.SampleID != "conv-test" || excluded.Category != 3 ||
		excluded.Question != "What is Bob's favorite color?" ||
		len(excluded.RawEvidence) != 0 || excluded.Reason != "evidence is empty" {
		t.Fatalf("excluded question = %+v", excluded)
	}

	if len(report.UnresolvedEvidence) != 1 {
		t.Fatalf("unresolved evidence = %+v, want 1", report.UnresolvedEvidence)
	}
	unresolved := report.UnresolvedEvidence[0]
	if unresolved.SampleID != "conv-test" || unresolved.Category != 3 ||
		unresolved.Question != "What is Alice's cat called?" ||
		unresolved.Token != "D9:9" || unresolved.Reason != "not found in conversation turns" {
		t.Fatalf("unresolved evidence = %+v", unresolved)
	}

	// WriteReports produces JSON and Markdown with the same data.
	outDir := t.TempDir()
	jsonPath := filepath.Join(outDir, "nested", "report.json")
	mdPath := filepath.Join(outDir, "nested", "report.md")
	if err := WriteReports(report, jsonPath, mdPath); err != nil {
		t.Fatalf("WriteReports: %v", err)
	}
	jsonData, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json report: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(jsonData, &decoded); err != nil {
		t.Fatalf("json report not valid JSON: %v", err)
	}
	for _, key := range []string{"schema_version", "metadata", "overall", "by_category", "by_conversation", "latency", "excluded_questions", "unresolved_evidence"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("json report missing key %q", key)
		}
	}
	mdData, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read md report: %v", err)
	}
	md := string(mdData)
	for _, want := range []string{
		"# OpenLore LoCoMo retrieval-only benchmark",
		"openlore stub-0.1",
		"## Overall", "## By category", "## Latency", "## By conversation",
		"multi-hop", "temporal", "open-domain", "single-hop",
		"conv-test", "What is Bob's favorite color?", "D9:9",
		"internal/bench/locomo/README.md",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown report missing %q", want)
		}
	}
}

func TestRunRelativeOpenLoreBinary(t *testing.T) {
	stub := buildStub(t)
	fixture, err := filepath.Abs(filepath.Join("testdata", "synthetic.json"))
	if err != nil {
		t.Fatalf("abs fixture: %v", err)
	}
	fixtureSHA := testFileSHA(t, fixture)
	workspace := t.TempDir()
	copyExecutable(t, stub, filepath.Join(workspace, "bin", "stub"))
	t.Chdir(workspace)

	for _, binary := range []string{"bin/stub", "./bin/stub"} {
		t.Run(binary, func(t *testing.T) {
			report, err := Run(Config{
				OpenLoreBinary: binary,
				DatasetPath:    fixture,
				DatasetSHA256:  fixtureSHA,
				WorkDir:        "relwork",
			})
			if err != nil {
				t.Fatalf("Run with relative --openlore %q: %v", binary, err)
			}
			if report.Metadata.OpenLoreVersion != "openlore stub-0.1" {
				t.Fatalf("openlore_version = %q", report.Metadata.OpenLoreVersion)
			}
			if report.Overall.Questions != 5 || report.Metadata.Counts.TurnsIngested != 4 {
				t.Fatalf("unexpected counts/questions: %+v overall=%+v", report.Metadata.Counts, report.Overall)
			}
		})
	}
}

func TestRunWorkDirPathsAreAbsoluteAndCleaned(t *testing.T) {
	stub := buildStub(t)
	fixture, err := filepath.Abs(filepath.Join("testdata", "synthetic.json"))
	if err != nil {
		t.Fatalf("abs fixture: %v", err)
	}
	fixtureSHA := testFileSHA(t, fixture)

	cases := []struct {
		name    string
		workDir string
		base    func(workspace string) string
	}{
		{name: "relative", workDir: "relwork", base: func(ws string) string { return filepath.Join(ws, "relwork") }},
		{name: "dot-relative-nested", workDir: "./nested/relwork", base: func(ws string) string { return filepath.Join(ws, "nested", "relwork") }},
		{name: "default", workDir: "", base: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			t.Chdir(workspace)
			logPath := filepath.Join(t.TempDir(), "db.log")
			t.Setenv("STUB_DB_LOG", logPath)

			report, err := Run(Config{
				OpenLoreBinary: stub,
				DatasetPath:    fixture,
				DatasetSHA256:  fixtureSHA,
				WorkDir:        tc.workDir,
			})
			if err != nil {
				t.Fatalf("Run with --work-dir %q: %v", tc.workDir, err)
			}
			if report.Overall.Questions != 5 {
				t.Fatalf("overall questions = %d, want 5", report.Overall.Questions)
			}

			data, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatalf("read stub db log: %v", err)
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(lines) != 1 {
				t.Fatalf("stub opened %d db paths (%q), want 1", len(lines), string(data))
			}
			dbPath := strings.TrimSpace(lines[0])
			if !filepath.IsAbs(dbPath) {
				t.Fatalf("stub --db path %q is not absolute", dbPath)
			}
			if filepath.Base(dbPath) != "openlore.db" {
				t.Fatalf("stub --db path = %q, want .../openlore.db", dbPath)
			}
			convDir := filepath.Dir(dbPath)
			if _, err := os.Stat(convDir); !os.IsNotExist(err) {
				t.Fatalf("conversation temp dir %q not cleaned (err=%v)", convDir, err)
			}
			if tc.base != nil {
				base := tc.base(workspace)
				if !strings.HasPrefix(dbPath, base+string(filepath.Separator)) {
					t.Fatalf("db path %q not under work dir base %q", dbPath, base)
				}
				entries, err := os.ReadDir(base)
				if err != nil {
					t.Fatalf("read work dir base %q: %v", base, err)
				}
				if len(entries) != 0 {
					t.Fatalf("work dir base %q not empty after cleanup: %v", base, entries)
				}
			} else if !strings.HasPrefix(filepath.Base(convDir), "openlore-bench-locomo-") {
				t.Fatalf("default temp dir %q does not look like os.MkdirTemp default", convDir)
			}
		})
	}
}

func TestRunRejectsMismatchedDatasetSHA(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	_, err := Run(Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
	})
	if err == nil || !strings.Contains(err.Error(), "sha256 mismatch") || !strings.Contains(err.Error(), DatasetSHA256) {
		t.Fatalf("Run error = %v, want sha256 mismatch against pinned constant", err)
	}
}

func TestRunReportsServerStderrTail(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	t.Setenv("STUB_MCP_FAIL", "model cache missing: boom")
	_, err := Run(Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  testFileSHA(t, fixture),
	})
	if err == nil {
		t.Fatal("Run succeeded, want server failure error")
	}
	for _, want := range []string{"initialize MCP server", "stderr tail", "model cache missing: boom"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("Run error = %q, want substring %q", err.Error(), want)
		}
	}
}

// Gated real smoke: OPENLORE_BENCH_LOCOMO=1 with OPENLORE_BENCH_DATASET pointing
// at locomo10.json and OPENLORE_BENCH_OPENLORE (default "openlore") plus a
// pre-populated OPENLORE_MODEL_CACHE. Skipped by default (slow, real model).
func TestRealOpenLoreSmoke(t *testing.T) {
	if os.Getenv("OPENLORE_BENCH_LOCOMO") != "1" {
		t.Skip("set OPENLORE_BENCH_LOCOMO=1 to run the real LoCoMo smoke test")
	}
	dataset := os.Getenv("OPENLORE_BENCH_DATASET")
	if strings.TrimSpace(dataset) == "" {
		t.Skip("set OPENLORE_BENCH_DATASET to the locomo10.json path")
	}
	binary := os.Getenv("OPENLORE_BENCH_OPENLORE")
	if strings.TrimSpace(binary) == "" {
		binary = "openlore"
	}
	report, err := Run(Config{OpenLoreBinary: binary, DatasetPath: dataset})
	if err != nil {
		t.Fatalf("real LoCoMo run: %v", err)
	}
	counts := report.Metadata.Counts
	if counts.Conversations != 10 || counts.Sessions != 272 || counts.TurnsIngested != 5882 {
		t.Fatalf("unexpected dataset counts: %+v", counts)
	}
	if counts.QuestionsTotal != 1986 || counts.ExcludedCategory5 != 446 || counts.QuestionsScored != 1536 {
		t.Fatalf("unexpected question counts: %+v", counts)
	}
	if counts.QuestionsExcluded != 4 || counts.UnresolvedEvidenceTokens != 4 || counts.UnresolvedEvidenceQuestions != 4 {
		t.Fatalf("unexpected excluded/unresolved counts: %+v", counts)
	}
	if report.Overall.Questions != 1536 {
		t.Fatalf("overall questions = %d, want 1536", report.Overall.Questions)
	}
}
