package locomo

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fakeEngramBackend struct {
	sessions     map[string]string
	observations map[int]engramSearchItem
	searches     map[string][]engramSearchItem
	queries      []string
	limits       []int
	nextID       int
}

func newFakeEngramBackend(searches map[string][]engramSearchItem) *fakeEngramBackend {
	return &fakeEngramBackend{
		sessions:     make(map[string]string),
		observations: make(map[int]engramSearchItem),
		searches:     searches,
	}
}

func (f *fakeEngramBackend) createSession(id, project, directory string) error {
	f.sessions[id] = project
	return nil
}

func (f *fakeEngramBackend) saveObservation(sessionID string, in engramObservationInput) (engramSearchItem, error) {
	f.nextID++
	item := engramSearchItem{
		ID:      f.nextID,
		Title:   in.Title,
		Content: in.Content,
		Type:    in.Type,
		Project: in.Project,
		Scope:   in.Scope,
	}
	f.observations[item.ID] = item
	return item, nil
}

func (f *fakeEngramBackend) search(query, project string, limit int) ([]engramSearchItem, error) {
	f.queries = append(f.queries, query)
	f.limits = append(f.limits, limit)
	items := f.searches[query]
	if len(items) > EngramEffectiveMaxResults {
		items = items[:EngramEffectiveMaxResults]
	}
	out := make([]engramSearchItem, len(items))
	copy(out, items)
	return out, nil
}

func TestEngramHTTPClientFakeServer(t *testing.T) {
	var gotSearchQuery, gotSearchProject, gotSearchLimit, gotSearchMatchMode string
	var savedPayload map[string]string
	var sessionPayload map[string]string
	const id = 7
	stored := engramSearchItem{ID: id, Title: "D1:1", Content: "Take care, bye!", Type: EngramObservationType, Project: "conv-1", Scope: "project"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/health":
			_, _ = w.Write([]byte(`{"status":"ok","version":"3.9.0"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/sessions":
			_ = json.NewDecoder(r.Body).Decode(&sessionPayload)
			_, _ = w.Write([]byte(`{"id":"locomo-conv-1","status":"created"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/observations":
			_ = json.NewDecoder(r.Body).Decode(&savedPayload)
			_, _ = w.Write([]byte(`{"id":7,"status":"saved"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/observations/7":
			_ = json.NewEncoder(w).Encode(stored)
		case r.Method == http.MethodGet && r.URL.Path == "/search":
			q := r.URL.Query()
			gotSearchQuery = q.Get("q")
			gotSearchProject = q.Get("project")
			gotSearchLimit = q.Get("limit")
			gotSearchMatchMode = q.Get("match_mode")
			_ = json.NewEncoder(w).Encode([]engramSearchItem{stored})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := newEngramHTTPClient(server.URL)
	if err := client.health(); err != nil {
		t.Fatalf("health: %v", err)
	}
	if err := client.createSession("locomo-conv-1", "conv-1", "/tmp/isolated"); err != nil {
		t.Fatalf("createSession: %v", err)
	}
	if !reflect.DeepEqual(sessionPayload, map[string]string{"id": "locomo-conv-1", "project": "conv-1", "directory": "/tmp/isolated"}) {
		t.Fatalf("session payload = %v", sessionPayload)
	}
	item, err := client.saveObservation("locomo-conv-1", engramObservationInput{
		SessionID: "locomo-conv-1",
		Title:     "D1:1",
		Content:   "Take care, bye!",
		Type:      EngramObservationType,
		Project:   "conv-1",
		Scope:     "project",
	})
	if err != nil {
		t.Fatalf("saveObservation: %v", err)
	}
	if item != stored {
		t.Fatalf("stored item = %+v, want %+v", item, stored)
	}
	if savedPayload["session_id"] != "locomo-conv-1" || savedPayload["title"] != "D1:1" ||
		savedPayload["content"] != "Take care, bye!" || savedPayload["type"] != EngramObservationType ||
		savedPayload["project"] != "conv-1" || savedPayload["scope"] != "project" {
		t.Fatalf("saved payload = %v", savedPayload)
	}
	items, err := client.search("what & why?", "conv-1", EngramSearchRequestedLimit)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(items) != 1 || items[0] != stored {
		t.Fatalf("search items = %+v, want [%+v]", items, stored)
	}
	if gotSearchQuery != "what & why?" || gotSearchProject != "conv-1" || gotSearchLimit != "100" {
		t.Fatalf("search params = q:%q project:%q limit:%q", gotSearchQuery, gotSearchProject, gotSearchLimit)
	}
	if gotSearchMatchMode != "" {
		t.Fatalf("search sent match_mode = %q, want omitted (Engram default)", gotSearchMatchMode)
	}
}

func TestIsolatedEngramEnv(t *testing.T) {
	t.Setenv("ENGRAM_DATA_DIR", "/home/user/.engram")
	t.Setenv("ENGRAM_NO_UPDATE_CHECK", "0")
	t.Setenv("ENGRAM_PORT", "7437")
	t.Setenv("ENGRAM_URL", "http://127.0.0.1:7437")
	t.Setenv("ENGRAM_PROJECT", "live-project")
	env := isolatedEngramEnv("/tmp/opencode/isolated-engram")
	want := map[string]string{
		"ENGRAM_DATA_DIR":        "/tmp/opencode/isolated-engram",
		"ENGRAM_NO_UPDATE_CHECK": "1",
	}
	got := make(map[string]string)
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		got[key] = value
	}
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("%s = %q, want %q", key, got[key], value)
		}
	}
	for _, key := range []string{"ENGRAM_PORT", "ENGRAM_URL", "ENGRAM_PROJECT"} {
		if _, ok := got[key]; ok {
			t.Fatalf("isolated env kept %s=%q, want stripped", key, got[key])
		}
	}
}

func TestEngramSyntheticEndToEnd(t *testing.T) {
	fixture := filepath.Join("testdata", "synthetic.json")
	dataset, err := LoadDataset(fixture, testFileSHA(t, fixture))
	if err != nil {
		t.Fatalf("LoadDataset: %v", err)
	}
	tokenizerPath := filepath.Join("testdata", "tiny-qwen-tokenizer.json")
	tokenizer, err := LoadQwenTokenizer(tokenizerPath)
	if err != nil {
		t.Fatalf("LoadQwenTokenizer: %v", err)
	}
	searches := map[string][]engramSearchItem{
		"Where did Alice meet Bob?": {
			{Title: "D1:2", Content: "Let's meet at the library."},
			{Title: "D1:1", Content: "Take care, bye!"},
		},
		"What did Alice buy?":                                {{Title: "D2:1", Content: "I bought a red bicycle."}},
		"When did Alice buy the bicycle?":                    {{Title: "D2:2", Content: "Take care, bye!"}, {Title: "D2:1", Content: "I bought a red bicycle."}},
		"What is Alice's cat called?":                        {{Title: "D1:1", Content: "Take care, bye!"}},
		"Who said goodbye at the end of the second session?": {{Title: "D2:2", Content: "Take care, bye!"}},
	}
	backend := newFakeEngramBackend(searches)
	fixedNow := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	cfg := EngramConfig{DatasetPath: fixture, Now: func() time.Time { return fixedNow }}
	report, err := runEngramBenchmark(cfg, fixedNow, dataset, tokenizer, backend, "/tmp/isolated", "v3.9.0", "binary-sha", testFileSHA(t, tokenizerPath))
	if err != nil {
		t.Fatalf("runEngramBenchmark: %v", err)
	}
	if backend.sessions["locomo-conv-test"] != "conv-test" {
		t.Fatalf("sessions = %v", backend.sessions)
	}
	if len(backend.limits) != 5 {
		t.Fatalf("search calls = %d, want 5", len(backend.limits))
	}
	for _, limit := range backend.limits {
		if limit != EngramSearchRequestedLimit {
			t.Fatalf("search limit = %d, want %d", limit, EngramSearchRequestedLimit)
		}
	}

	if report.SchemaVersion != EngramSchemaVersion {
		t.Fatalf("schema_version = %d, want %d", report.SchemaVersion, EngramSchemaVersion)
	}
	meta := report.Metadata
	if meta.GeneratedAt != "2026-12-22T12:00:00Z" || meta.EngramVersion != "v3.9.0" ||
		meta.EngramBinarySHA256 != "binary-sha" || meta.Harness != "openlore-bench locomo-engram" {
		t.Fatalf("metadata = %+v", meta)
	}
	ad := meta.Adapter
	if ad.RequestedLimit != 100 || ad.EffectiveMaxResults != 20 || ad.ObservedMaxResultsReturned != 2 {
		t.Fatalf("adapter limit metadata = %+v", ad)
	}
	if ad.LiveDataTouched || ad.VerifiedObservations != 4 || ad.ObservationType != EngramObservationType {
		t.Fatalf("adapter verification metadata = %+v", ad)
	}
	if !strings.Contains(ad.MatchMode, "relevance") || strings.Contains(ad.MatchMode, "FTS5 AND") || !strings.Contains(ad.EmbeddingPath, "none") || !strings.Contains(ad.EmbeddingPath, "v3.9.0") {
		t.Fatalf("adapter search metadata = %+v", ad)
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
		t.Fatalf("complete evidence overall = %+v", ce.Overall)
	}
	if ce.ByConversation["conv-test"].Questions != 3 || ce.ByConversation["conv-test"].Long.Hits != 3 {
		t.Fatalf("complete evidence by conversation = %+v", ce.ByConversation)
	}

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
	if report.Latency.Queries != 5 {
		t.Fatalf("latency queries = %d, want 5", report.Latency.Queries)
	}
	if len(report.ExcludedQuestions) != 1 || report.ExcludedQuestions[0].Reason != "evidence is empty" {
		t.Fatalf("excluded questions = %+v", report.ExcludedQuestions)
	}
	if len(report.UnresolvedEvidence) != 2 || report.UnresolvedEvidence[0].Token != "D02:01" || report.UnresolvedEvidence[1].Token != "D9:9" {
		t.Fatalf("unresolved evidence = %+v", report.UnresolvedEvidence)
	}

	ref := report.OpenLoreV2Reference
	if ref.Questions != 1531 || ref.Overall.Five != 457 || ref.Overall.Short != 662 || ref.Overall.Long != 877 {
		t.Fatalf("openlore v2 reference = %+v", ref)
	}
	snap := report.ExternalSnapshot
	if snap.Questions != 1531 || len(snap.Systems) != 5 || len(snap.ByCategory) != 4 {
		t.Fatalf("external snapshot = %+v", snap)
	}
	if snap.Systems[0].Name != "Mem0" || snap.Systems[1].Name != "LangGraph InMemoryStore" ||
		snap.Systems[4].Name != "SQLite FTS5 (keyword baseline)" {
		t.Fatalf("external system labels = %+v", snap.Systems)
	}
	for _, sys := range snap.Systems {
		if strings.Contains(sys.Name, "AgentMemory") {
			t.Fatalf("presentation snapshot includes AgentMemory row: %+v", sys)
		}
	}

	outDir := t.TempDir()
	jsonPath := filepath.Join(outDir, "nested", "engram.json")
	mdPath := filepath.Join(outDir, "nested", "engram.md")
	if err := WriteReportsEngram(report, jsonPath, mdPath); err != nil {
		t.Fatalf("WriteReportsEngram: %v", err)
	}
	jsonData, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(jsonData, &decoded); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	for _, key := range []string{"schema_version", "metadata", "complete_evidence", "ranking", "latency", "excluded_questions", "unresolved_evidence", "openlore_v2_reference", "external_snapshot"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("json report missing key %q", key)
		}
	}
	mdData, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read md: %v", err)
	}
	md := string(mdData)
	for _, want := range []string{
		"# Engram LoCoMo retrieval-only benchmark — v2",
		"## Complete evidence — overall",
		"## Complete evidence — by category",
		"## Complete evidence — by conversation",
		"## Comparison with OpenLore v2 and external published snapshot",
		"OpenLore (v2 committed report)",
		"877 (57.28%)",
		"Mem0",
		"LangGraph InMemoryStore",
		"SQLite FTS5 (keyword baseline)",
		"external published snapshot",
		"not re-run by this harness",
		"AgentMemory hybrid row",
		"## Ranking metrics (v1-compatible)",
		"## Excluded questions",
		"## Unresolved evidence",
		"D02:01",
		"D9:9",
		"max 20",
		"FTS5",
		"relevance-ranked",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q", want)
		}
	}
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "| AgentMemory") {
			t.Errorf("markdown presentation table has AgentMemory row: %q", line)
		}
	}
	if RenderMarkdownEngram(report) != md {
		t.Fatal("Markdown rendering is not deterministic")
	}
}

// Gated real smoke: OPENLORE_BENCH_LOCOMO=1 with OPENLORE_BENCH_DATASET,
// OPENLORE_BENCH_TOKENIZER and OPENLORE_BENCH_ENGRAM (default "engram").
// Skipped by default; isolated data dir under OPENLORE_BENCH_WORKDIR or OS temp.
func TestRealEngramSmoke(t *testing.T) {
	if os.Getenv("OPENLORE_BENCH_LOCOMO") != "1" {
		t.Skip("set OPENLORE_BENCH_LOCOMO=1 to run the real Engram smoke test")
	}
	dataset := os.Getenv("OPENLORE_BENCH_DATASET")
	if strings.TrimSpace(dataset) == "" {
		t.Skip("set OPENLORE_BENCH_DATASET to the locomo10.json path")
	}
	tokenizer := os.Getenv("OPENLORE_BENCH_TOKENIZER")
	if strings.TrimSpace(tokenizer) == "" {
		t.Skip("set OPENLORE_BENCH_TOKENIZER to the Qwen3-0.6B tokenizer.json path")
	}
	binary := os.Getenv("OPENLORE_BENCH_ENGRAM")
	if strings.TrimSpace(binary) == "" {
		binary = "engram"
	}
	report, err := RunEngram(EngramConfig{
		EngramBinary:  binary,
		DatasetPath:   dataset,
		TokenizerPath: tokenizer,
		WorkDir:       os.Getenv("OPENLORE_BENCH_WORKDIR"),
	})
	if err != nil {
		t.Fatalf("real Engram run: %v", err)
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
		t.Fatalf("unexpected complete-evidence counts: %+v", counts)
	}
	wantCategory := map[string]int{"1": 279, "2": 320, "3": 92, "4": 840}
	for key, want := range wantCategory {
		if got := report.CompleteEvidence.ByCategory[key].Questions; got != want {
			t.Fatalf("category %s questions = %d, want %d", key, got, want)
		}
	}
	wantTokens := []string{"D10:19", "D", "D:11:26", "D4:36", "D30:05"}
	gotTokens := make([]string, 0, len(report.UnresolvedEvidence))
	for _, u := range report.UnresolvedEvidence {
		gotTokens = append(gotTokens, u.Token)
	}
	if !reflect.DeepEqual(gotTokens, wantTokens) {
		t.Fatalf("unresolved tokens = %v, want %v", gotTokens, wantTokens)
	}
}
