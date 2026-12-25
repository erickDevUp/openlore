package locomo

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestResolveEvidenceStrict(t *testing.T) {
	diaIDs := map[string]struct{}{
		"D1:1": {}, "D1:2": {}, "D2:1": {}, "D30:5": {},
	}
	res := ResolveEvidenceStrict(
		[]string{"D1:2; D1:1", "D30:05", "D", "D02:01", "D1:1"},
		diaIDs,
	)
	wantRefs := []string{"D1:2", "D1:1"}
	if !reflect.DeepEqual(res.Refs, wantRefs) {
		t.Fatalf("refs = %v, want %v", res.Refs, wantRefs)
	}
	wantUnresolved := []UnresolvedToken{
		{Token: "D30:05", Reason: "not found in conversation turns"},
		{Token: "D", Reason: "malformed token"},
		{Token: "D02:01", Reason: "not found in conversation turns"},
	}
	if !reflect.DeepEqual(res.Unresolved, wantUnresolved) {
		t.Fatalf("unresolved = %+v, want %+v", res.Unresolved, wantUnresolved)
	}

	empty := ResolveEvidenceStrict([]string{";", "  "}, diaIDs)
	if len(empty.Refs) != 0 || len(empty.Unresolved) != 0 {
		t.Fatalf("empty tokens = %+v, want none", empty)
	}
}

func TestClassifyV2Question(t *testing.T) {
	diaIDs := map[string]struct{}{"D1:1": {}, "D1:2": {}, "D30:5": {}}
	cases := []struct {
		name     string
		evidence []string
		want     V2QuestionClass
	}{
		{"all resolved", []string{"D1:1", "D1:2"}, V2ClassScored},
		{"some unresolved excludes whole question", []string{"D1:1", "D9:9"}, V2ClassUnresolvedEvidence},
		{"zero padded token is unresolved", []string{"D30:05"}, V2ClassUnresolvedEvidence},
		{"nil evidence", nil, V2ClassEmptyEvidence},
		{"only separators", []string{";", " "}, V2ClassEmptyEvidence},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, strict := ClassifyV2Question(QA{Question: "q?", Category: 1, Evidence: tc.evidence}, diaIDs)
			if got != tc.want {
				t.Fatalf("class = %v, want %v (strict=%+v)", got, tc.want, strict)
			}
		})
	}
}

func TestV2SyntheticQuestionSetRule(t *testing.T) {
	ds, err := LoadDataset(filepath.Join("testdata", "synthetic.json"), testFileSHA(t, filepath.Join("testdata", "synthetic.json")))
	if err != nil {
		t.Fatalf("LoadDataset: %v", err)
	}
	conv := ds.Conversations[0]
	diaIDs := conv.DiaIDSet()
	var considered, scored, empty, unresolved int
	for _, qa := range conv.QA {
		if qa.Category == CategoryAdversarial {
			continue
		}
		considered++
		class, _ := ClassifyV2Question(qa, diaIDs)
		switch class {
		case V2ClassScored:
			scored++
		case V2ClassEmptyEvidence:
			empty++
		case V2ClassUnresolvedEvidence:
			unresolved++
		}
	}
	if considered != 6 || scored != 3 || empty != 1 || unresolved != 2 {
		t.Fatalf("considered=%d scored=%d empty=%d unresolved=%d, want 6/3/1/2", considered, scored, empty, unresolved)
	}
	if scored+empty+unresolved != considered {
		t.Fatalf("scored+empty+unresolved = %d, want considered %d", scored+empty+unresolved, considered)
	}
}

func TestCompleteEvidenceScoring(t *testing.T) {
	tok := loadTinyTokenizer(t)
	scorer := NewCompleteEvidenceScorer(tok)

	// Identical text can satisfy multiple citations.
	res := scorer.Score([]string{"Take care, bye!"}, []string{"Take care, bye!", "Take care, bye!"})
	if !res.Five || !res.Short || !res.Long {
		t.Fatalf("duplicate citation result = %+v, want all true", res)
	}

	// Whitespace normalization applies to both returned text and evidence.
	res = scorer.Score([]string{"hello\n   world\t!"}, []string{"  hello world !  "})
	if !res.Five || !res.Short || !res.Long {
		t.Fatalf("whitespace result = %+v, want all true", res)
	}

	// An evidence turn split across two results is not contained in full.
	res = scorer.Score([]string{"hello wor", "ld"}, []string{"hello world"})
	if res.Five || res.Short || res.Long {
		t.Fatalf("split evidence result = %+v, want all false", res)
	}

	// Evidence appearing only in the sixth result misses `five` but hits token cutoffs.
	contents := []string{"one", "two", "three", "four", "five", "UNIQUE TARGET"}
	res = scorer.Score(contents, []string{"UNIQUE TARGET"})
	if res.Five {
		t.Fatalf("five = true, want false (evidence only in sixth result)")
	}
	if !res.Short || !res.Long {
		t.Fatalf("short=%t long=%t, want both true", res.Short, res.Long)
	}

	// Evidence past token 400 misses `short` but hits `long`.
	contents = []string{strings.Repeat("a", CutoffShortTokens+100), "UNIQUE TARGET"}
	res = scorer.Score(contents, []string{"UNIQUE TARGET"})
	if !res.Five {
		t.Fatalf("five = false, want true (two results)")
	}
	if res.Short {
		t.Fatalf("short = true, want false (evidence starts after token %d)", CutoffShortTokens)
	}
	if !res.Long {
		t.Fatalf("long = false, want true")
	}

	// Evidence truncated mid-turn by the token cutoff is not contained in full.
	contents = []string{strings.Repeat("a", CutoffShortTokens-2) + "UNIQUE TARGET"}
	res = scorer.Score(contents, []string{"UNIQUE TARGET"})
	if res.Short {
		t.Fatalf("short = true, want false (evidence truncated at %d tokens)", CutoffShortTokens)
	}
	if !res.Long {
		t.Fatalf("long = false, want true")
	}

	// No results can never be a hit.
	res = scorer.Score(nil, []string{"anything"})
	if res.Five || res.Short || res.Long {
		t.Fatalf("empty contents result = %+v, want all false", res)
	}
}

func TestV2StubEndToEnd(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	fixtureSHA := testFileSHA(t, fixture)
	tokenizerPath := filepath.Join("testdata", "tiny-qwen-tokenizer.json")
	tokenizerSHA := testFileSHA(t, tokenizerPath)
	workDir := t.TempDir()
	fixedNow := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	report, err := RunV2(V2Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  fixtureSHA,
		TokenizerPath:  tokenizerPath,
		WorkDir:        workDir,
		Now:            func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("RunV2: %v", err)
	}
	entries, err := os.ReadDir(workDir)
	if err != nil {
		t.Fatalf("read work dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("work dir not empty after run: %v", entries)
	}

	if report.SchemaVersion != V2SchemaVersion {
		t.Fatalf("schema_version = %d, want %d", report.SchemaVersion, V2SchemaVersion)
	}
	meta := report.Metadata
	if meta.GeneratedAt != "2026-12-22T12:00:00Z" {
		t.Fatalf("generated_at = %q", meta.GeneratedAt)
	}
	if meta.Limit != 100 || meta.TopK != 10 {
		t.Fatalf("limit=%d top_k=%d, want 100/10", meta.Limit, meta.TopK)
	}
	if meta.QueryMode != "raw-question" || meta.QueriesJSON != nil {
		t.Fatalf("query metadata = mode %q queries %+v, want raw-question/nil", meta.QueryMode, meta.QueriesJSON)
	}
	if meta.Tokenizer.Name != QwenTokenizerName || meta.Tokenizer.Revision != QwenTokenizerRevision ||
		meta.Tokenizer.SHA256 != tokenizerSHA || meta.Tokenizer.Mode != "exact" ||
		meta.Tokenizer.SpecialTokens || meta.Tokenizer.Separator != "newline" {
		t.Fatalf("tokenizer metadata = %+v", meta.Tokenizer)
	}
	wantCounts := V2Counts{
		Conversations:               1,
		Sessions:                    2,
		TurnsIngested:               4,
		QuestionsTotal:              7,
		ExcludedCategory5:           1,
		QuestionsConsidered:         6,
		QuestionsScored:             3,
		QuestionsExcluded:           3,
		ExcludedEmptyEvidence:       1,
		ExcludedUnresolvedEvidence:  2,
		UnresolvedEvidenceTokens:    2,
		UnresolvedEvidenceQuestions: 2,
		RankingQuestionsScored:      5,
	}
	if meta.Counts != wantCounts {
		t.Fatalf("counts = %+v, want %+v", meta.Counts, wantCounts)
	}

	ce := report.CompleteEvidence
	if ce.Overall.Questions != 3 || ce.Overall.Five.Hits != 3 || ce.Overall.Short.Hits != 3 || ce.Overall.Long.Hits != 3 {
		t.Fatalf("complete evidence overall = %+v, want 3/3 at all cutoffs", ce.Overall)
	}
	for _, c := range []CutoffCount{ce.Overall.Five, ce.Overall.Short, ce.Overall.Long} {
		assertNear(t, "complete evidence percent", c.Percent, 100)
	}
	wantCategoryQuestions := map[string]int{"1": 1, "2": 0, "3": 0, "4": 2}
	for key, wantQ := range wantCategoryQuestions {
		cr, ok := ce.ByCategory[key]
		if !ok {
			t.Fatalf("missing category %q", key)
		}
		if cr.Questions != wantQ || cr.Five.Hits != wantQ || cr.Short.Hits != wantQ || cr.Long.Hits != wantQ {
			t.Fatalf("category %s = %+v, want questions=%d and all hits", key, cr, wantQ)
		}
	}

	// Ranking metrics match the v1 synthetic expectations (1,536-style set).
	ndcgTemporal := 1 / math.Log2(3)
	ranking := report.Ranking
	if ranking.Overall.Questions != 5 {
		t.Fatalf("ranking questions = %d, want 5", ranking.Overall.Questions)
	}
	assertNear(t, "ranking recall_at_1", ranking.Overall.RecallAt1, 0.7)
	assertNear(t, "ranking recall_at_3", ranking.Overall.RecallAt3, 1.0)
	assertNear(t, "ranking recall_at_10", ranking.Overall.RecallAt10, 1.0)
	assertNear(t, "ranking mrr", ranking.Overall.MRR, 0.9)
	assertNear(t, "ranking ndcg_at_10", ranking.Overall.NDCGAt10, (4+ndcgTemporal)/5)
	if ranking.ByCategory["2"].Questions != 1 {
		t.Fatalf("ranking category 2 = %+v", ranking.ByCategory["2"])
	}
	if report.Latency.Queries != 5 {
		t.Fatalf("latency queries = %d, want 5", report.Latency.Queries)
	}

	if len(report.ExcludedQuestions) != 1 {
		t.Fatalf("excluded questions = %+v, want 1", report.ExcludedQuestions)
	}
	excluded := report.ExcludedQuestions[0]
	if excluded.Question != "What is Bob's favorite color?" || excluded.Reason != "evidence is empty" {
		t.Fatalf("excluded question = %+v", excluded)
	}
	if len(report.UnresolvedEvidence) != 2 {
		t.Fatalf("unresolved evidence = %+v, want 2", report.UnresolvedEvidence)
	}
	if report.UnresolvedEvidence[0].Token != "D02:01" || report.UnresolvedEvidence[0].Category != 2 ||
		report.UnresolvedEvidence[0].Reason != "not found in conversation turns" {
		t.Fatalf("unresolved[0] = %+v", report.UnresolvedEvidence[0])
	}
	if report.UnresolvedEvidence[1].Token != "D9:9" || report.UnresolvedEvidence[1].Category != 3 {
		t.Fatalf("unresolved[1] = %+v", report.UnresolvedEvidence[1])
	}

	snap := report.ExternalSnapshot
	if !strings.Contains(snap.Label, "not re-run") || snap.Questions != 1531 || len(snap.Systems) != 6 {
		t.Fatalf("external snapshot = %+v", snap)
	}
	if snap.Systems[0].Name != "AgentMemory (hybrid)" || snap.Systems[0].Five != 770 ||
		snap.Systems[0].Short != 917 || snap.Systems[0].Long != 1111 {
		t.Fatalf("external snapshot agentmemory = %+v", snap.Systems[0])
	}
	categorySum := 0
	for _, n := range snap.CategoryQuestions {
		categorySum += n
	}
	if categorySum != 1531 {
		t.Fatalf("external category counts sum = %d, want 1531", categorySum)
	}

	outDir := t.TempDir()
	jsonPath := filepath.Join(outDir, "nested", "v2.json")
	mdPath := filepath.Join(outDir, "nested", "v2.md")
	if err := WriteReportsV2(report, jsonPath, mdPath); err != nil {
		t.Fatalf("WriteReportsV2: %v", err)
	}
	jsonData, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json report: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(jsonData, &decoded); err != nil {
		t.Fatalf("json report not valid JSON: %v", err)
	}
	for _, key := range []string{"schema_version", "metadata", "complete_evidence", "ranking", "latency", "excluded_questions", "unresolved_evidence", "external_snapshot"} {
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
		"# OpenLore LoCoMo retrieval-only benchmark — v2",
		"## Complete evidence — overall",
		"## Complete evidence — by category",
		"## Comparison with external published snapshot",
		"external published snapshot",
		"not re-run by this harness",
		"AgentMemory (hybrid)",
		"1111 (72.57%)",
		"3 (100.00%)",
		"## Ranking metrics (v1-compatible)",
		"## Excluded questions",
		"## Unresolved evidence",
		"D02:01",
		"D9:9",
		"internal/bench/locomo/README.md",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown report missing %q", want)
		}
	}
}

func TestV2NoNeighborsAblationStub(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	fixtureSHA := testFileSHA(t, fixture)
	tokenizerPath := filepath.Join("testdata", "tiny-qwen-tokenizer.json")
	workDir := t.TempDir()
	t.Setenv("STUB_ALLOW_NO_TURN_ID", "1")
	t.Setenv("STUB_REQUIRE_NO_TURN_ID", "1")

	report, err := RunV2(V2Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  fixtureSHA,
		TokenizerPath:  tokenizerPath,
		WorkDir:        workDir,
		NoNeighbors:    true,
	})
	if err != nil {
		t.Fatalf("RunV2 no-neighbors: %v", err)
	}
	meta := report.Metadata
	if meta.RetrievalMode != RetrievalModeHybrid || meta.LexicalOnly || !meta.NoNeighbors || meta.Ablation != AblationNoNeighbors || meta.ModeNote != V2NoNeighborsModeNote {
		t.Fatalf("ablation metadata = mode %q lexical %t no_neighbors %t ablation %q note %q", meta.RetrievalMode, meta.LexicalOnly, meta.NoNeighbors, meta.Ablation, meta.ModeNote)
	}
	ce := report.CompleteEvidence.Overall
	if ce.Questions != 3 || ce.Five.Hits != 3 || ce.Short.Hits != 3 || ce.Long.Hits != 3 {
		t.Fatalf("ablation complete evidence = %+v, want 3/3/3", ce)
	}
	ndcgTemporal := 1 / math.Log2(3)
	if report.Ranking.Overall.Questions != 5 {
		t.Fatalf("ablation ranking questions = %d, want 5", report.Ranking.Overall.Questions)
	}
	assertNear(t, "ablation ranking recall_at_1", report.Ranking.Overall.RecallAt1, 0.7)
	assertNear(t, "ablation ranking mrr", report.Ranking.Overall.MRR, 0.9)
	assertNear(t, "ablation ranking ndcg_at_10", report.Ranking.Overall.NDCGAt10, (4+ndcgTemporal)/5)

	outDir := t.TempDir()
	jsonPath := filepath.Join(outDir, "ablation.json")
	mdPath := filepath.Join(outDir, "ablation.md")
	if err := WriteReportsV2(report, jsonPath, mdPath); err != nil {
		t.Fatalf("WriteReportsV2 ablation: %v", err)
	}
	mdData, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read ablation md: %v", err)
	}
	md := string(mdData)
	for _, want := range []string{
		"# OpenLore LoCoMo retrieval-only benchmark — v2 (complete-evidence rules) — no-neighbors ablation",
		"Ablation: `no-neighbors`",
		"turn_id tag omitted at ingest",
		"tags.dia_id",
		"not the normal configuration",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("ablation markdown missing %q", want)
		}
	}
}

func TestV2LexicalOnlyStubEndToEnd(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	fixtureSHA := testFileSHA(t, fixture)
	tokenizerPath := filepath.Join("testdata", "tiny-qwen-tokenizer.json")
	workDir := t.TempDir()
	dbLog := filepath.Join(t.TempDir(), "dbs.log")
	clearLog := filepath.Join(t.TempDir(), "clears.log")
	t.Setenv("STUB_DB_LOG", dbLog)
	t.Setenv("STUB_CLEAR_LOG", clearLog)

	report, err := RunV2(V2Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  fixtureSHA,
		TokenizerPath:  tokenizerPath,
		WorkDir:        workDir,
		LexicalOnly:    true,
	})
	if err != nil {
		t.Fatalf("RunV2 lexical-only: %v", err)
	}
	meta := report.Metadata
	if !meta.LexicalOnly || meta.RetrievalMode != RetrievalModeLexicalOnly || meta.ModeNote != V2LexicalOnlyModeNote {
		t.Fatalf("lexical mode metadata = lexical %t mode %q note %q", meta.LexicalOnly, meta.RetrievalMode, meta.ModeNote)
	}
	if meta.Model.Name != "none (lexical-only; no embedding model loaded)" ||
		meta.Model.BankMode != "lexical-only (fresh bank embedding config cleared via openlore bank set-embedding --clear before ingest)" {
		t.Fatalf("lexical model metadata = %+v", meta.Model)
	}
	ce := report.CompleteEvidence.Overall
	if ce.Questions != 3 || ce.Five.Hits != 3 || ce.Short.Hits != 3 || ce.Long.Hits != 3 || report.Ranking.Overall.Questions != 5 {
		t.Fatalf("lexical metrics = complete %+v ranking %+v", ce, report.Ranking.Overall)
	}
	clearData, err := os.ReadFile(clearLog)
	if err != nil {
		t.Fatalf("read clear log: %v", err)
	}
	dbData, err := os.ReadFile(dbLog)
	if err != nil {
		t.Fatalf("read db log: %v", err)
	}
	clearLines := strings.Fields(strings.TrimSpace(string(clearData)))
	dbLines := strings.Fields(strings.TrimSpace(string(dbData)))
	if len(clearLines) != 1 || len(dbLines) != 1 {
		t.Fatalf("clear log lines = %d, db log lines = %d, want 1/1", len(clearLines), len(dbLines))
	}
	if !reflect.DeepEqual(clearLines, dbLines) {
		t.Fatalf("clear paths != mcp db paths:\nclear=%v\ndb=%v", clearLines, dbLines)
	}
	mdPath := filepath.Join(t.TempDir(), "lexical.md")
	if err := WriteReportsV2(report, filepath.Join(t.TempDir(), "lexical.json"), mdPath); err != nil {
		t.Fatalf("WriteReportsV2 lexical: %v", err)
	}
	mdData, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read lexical md: %v", err)
	}
	md := string(mdData)
	for _, want := range []string{
		"> **Mode:** " + V2LexicalOnlyModeNote,
		"- Retrieval mode: `lexical-only`;",
		"each fresh per-conversation bank has its embedding config cleared",
		"not the hybrid benchmark",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("lexical markdown missing %q", want)
		}
	}
}

func TestV2LexicalNoNeighborsStub(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	fixtureSHA := testFileSHA(t, fixture)
	tokenizerPath := filepath.Join("testdata", "tiny-qwen-tokenizer.json")
	t.Setenv("STUB_ALLOW_NO_TURN_ID", "1")
	t.Setenv("STUB_REQUIRE_NO_TURN_ID", "1")

	report, err := RunV2(V2Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  fixtureSHA,
		TokenizerPath:  tokenizerPath,
		WorkDir:        t.TempDir(),
		LexicalOnly:    true,
		NoNeighbors:    true,
	})
	if err != nil {
		t.Fatalf("RunV2 lexical no-neighbors: %v", err)
	}
	meta := report.Metadata
	if !meta.LexicalOnly || meta.RetrievalMode != RetrievalModeLexicalOnly ||
		!meta.NoNeighbors || meta.Ablation != AblationNoNeighbors || meta.ModeNote != V2LexicalNoNeighborsModeNote {
		t.Fatalf("lexical no-neighbors metadata = lexical %t mode %q no_neighbors %t ablation %q note %q",
			meta.LexicalOnly, meta.RetrievalMode, meta.NoNeighbors, meta.Ablation, meta.ModeNote)
	}
	mdPath := filepath.Join(t.TempDir(), "lexical-no-neighbors.md")
	if err := WriteReportsV2(report, filepath.Join(t.TempDir(), "lexical-no-neighbors.json"), mdPath); err != nil {
		t.Fatalf("WriteReportsV2 lexical no-neighbors: %v", err)
	}
	mdData, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read lexical no-neighbors md: %v", err)
	}
	md := string(mdData)
	for _, want := range []string{
		"> **Mode:** " + V2LexicalNoNeighborsModeNote,
		"- Ablation: `no-neighbors` (turn_id omitted at ingest; not a normal configuration)",
		"not the normal configuration",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("lexical no-neighbors markdown missing %q", want)
		}
	}
}

// Gated real smoke for v2: OPENLORE_BENCH_LOCOMO=1 with OPENLORE_BENCH_DATASET,
// OPENLORE_BENCH_TOKENIZER and OPENLORE_BENCH_OPENLORE plus a pre-populated
// OPENLORE_MODEL_CACHE. Skipped by default (slow, real model).
func TestRealOpenLoreV2Smoke(t *testing.T) {
	if os.Getenv("OPENLORE_BENCH_LOCOMO") != "1" {
		t.Skip("set OPENLORE_BENCH_LOCOMO=1 to run the real LoCoMo v2 smoke test")
	}
	dataset := os.Getenv("OPENLORE_BENCH_DATASET")
	if strings.TrimSpace(dataset) == "" {
		t.Skip("set OPENLORE_BENCH_DATASET to the locomo10.json path")
	}
	tokenizer := os.Getenv("OPENLORE_BENCH_TOKENIZER")
	if strings.TrimSpace(tokenizer) == "" {
		t.Skip("set OPENLORE_BENCH_TOKENIZER to the Qwen3-0.6B tokenizer.json path")
	}
	binary := os.Getenv("OPENLORE_BENCH_OPENLORE")
	if strings.TrimSpace(binary) == "" {
		binary = "openlore"
	}
	report, err := RunV2(V2Config{
		OpenLoreBinary: binary,
		DatasetPath:    dataset,
		TokenizerPath:  tokenizer,
	})
	if err != nil {
		t.Fatalf("real LoCoMo v2 run: %v", err)
	}
	counts := report.Metadata.Counts
	if counts.Conversations != 10 || counts.Sessions != 272 || counts.TurnsIngested != 5882 {
		t.Fatalf("unexpected dataset counts: %+v", counts)
	}
	if counts.QuestionsTotal != 1986 || counts.ExcludedCategory5 != 446 || counts.QuestionsConsidered != 1540 {
		t.Fatalf("unexpected question counts: %+v", counts)
	}
	if counts.QuestionsScored != 1531 || counts.QuestionsExcluded != 9 ||
		counts.ExcludedEmptyEvidence != 4 || counts.ExcludedUnresolvedEvidence != 5 ||
		counts.UnresolvedEvidenceTokens != 5 || counts.UnresolvedEvidenceQuestions != 5 ||
		counts.RankingQuestionsScored != 1536 {
		t.Fatalf("unexpected v2 counts: %+v", counts)
	}
	wantCategory := map[string]int{"1": 279, "2": 320, "3": 92, "4": 840}
	sum := 0
	for key, want := range wantCategory {
		if got := report.CompleteEvidence.ByCategory[key].Questions; got != want {
			t.Fatalf("category %s questions = %d, want %d", key, got, want)
		}
		sum += want
	}
	if sum != 1531 {
		t.Fatalf("category sum = %d, want 1531", sum)
	}
	gotTokens := make([]string, 0, len(report.UnresolvedEvidence))
	for _, u := range report.UnresolvedEvidence {
		gotTokens = append(gotTokens, u.Token)
	}
	wantTokens := []string{"D10:19", "D", "D:11:26", "D4:36", "D30:05"}
	if !reflect.DeepEqual(gotTokens, wantTokens) {
		t.Fatalf("unresolved tokens = %v, want %v", gotTokens, wantTokens)
	}
}
