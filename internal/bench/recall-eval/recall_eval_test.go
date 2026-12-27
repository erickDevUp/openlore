package recalleval

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	infraembeddings "openlore/internal/infra/embeddings"
)

func TestRunSystemLexicalHitsMappingAndChars(t *testing.T) {
	work := t.TempDir()
	hitsPath := filepath.Join(t.TempDir(), "hits.jsonl")
	set := SetSpec{Name: "test-set"}
	questions := []Question{
		{ID: "q1", Kind: "verdict", Question: "alpha", Gold: []Gold{{SessionID: "s1", Message: 0}}},
		{ID: "q2", Kind: "verdict", Question: "epsilon", Gold: []Gold{{SessionID: "s2", Message: 0}}},
		{ID: "q3", Kind: "verdict", Question: "zzznotfound", Gold: []Gold{{SessionID: "s1", Message: 1}}},
	}
	messages := []MessageRecord{
		{SessionID: "s1", Harness: "claude_code", Message: 0, Text: "alpha beta"},
		{SessionID: "s1", Harness: "claude_code", Message: 1, Text: "gamma delta"},
		{SessionID: "s2", Harness: "codex", Message: 0, Text: "epsilon zeta 日本語 café"},
	}
	result, err := RunSystem(context.Background(), SystemRunConfig{
		System:    SystemB,
		Set:       set,
		Questions: questions,
		Messages:  messages,
		Repeat:    1,
		WorkDir:   work,
		HitsPath:  hitsPath,
	})
	if err != nil {
		t.Fatalf("RunSystem: %v", err)
	}
	if result.MessagesIngested != 3 || result.Questions != 3 {
		t.Fatalf("unexpected counts: %+v", result)
	}
	if result.IngestPerSecond <= 0 || result.RuntimeSeconds <= 0 {
		t.Fatalf("expected positive timing: %+v", result)
	}
	hits, err := LoadHits(hitsPath)
	if err != nil {
		t.Fatalf("LoadHits: %v", err)
	}
	if len(hits) != 3 {
		t.Fatalf("hits lines = %d, want 3", len(hits))
	}
	byID := map[string]HitLine{}
	for _, h := range hits {
		byID[h.ID] = h
	}
	// q1 must map via record metadata to s1 message 0 and chars must be the rune count.
	if len(byID["q1"].Hits) == 0 || byID["q1"].Hits[0][0] != (MessageRef{SessionID: "s1", Message: 0}) {
		t.Fatalf("q1 hits = %+v, want s1:0", byID["q1"].Hits)
	}
	if byID["q1"].Chars != utf8.RuneCountInString("alpha beta") {
		t.Fatalf("q1 chars = %d, want %d", byID["q1"].Chars, utf8.RuneCountInString("alpha beta"))
	}
	// q2 exercises multibyte rune counting (not bytes).
	wantChars := utf8.RuneCountInString("epsilon zeta 日本語 café")
	if byID["q2"].Chars != wantChars {
		t.Fatalf("q2 chars = %d, want %d", byID["q2"].Chars, wantChars)
	}
	if len(byID["q3"].Hits) != 0 || byID["q3"].Chars != 0 {
		t.Fatalf("q3 should have no hits, got %+v", byID["q3"])
	}
	listed := map[string]bool{"s1": true, "s2": true}
	score, err := ComputeMetrics(questions, hits, listed)
	if err != nil {
		t.Fatalf("ComputeMetrics: %v", err)
	}
	if score.Hit1 != 2 || score.Hit5 != 2 || score.Found8 != 2 {
		t.Fatalf("score = %+v, want hit1/hit5/found8 = 2", score)
	}
	if want := 2.0 / 3.0; score.MRR < want-1e-9 || score.MRR > want+1e-9 {
		t.Fatalf("MRR = %v, want %v", score.MRR, want)
	}
	// Empty hits must serialize as [] (not null) for score.py.
	data, err := os.ReadFile(hitsPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"hits":null`) {
		t.Fatalf("hits JSONL contains null hits: %s", data)
	}
	var raw []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("bad hits json line: %v", err)
		}
		raw = append(raw, m)
	}
	if _, ok := raw[2]["hits"].([]any); !ok {
		t.Fatalf("empty hits is not a JSON array: %#v", raw[2]["hits"])
	}
}

func TestRunSystemHybridWithFakeEmbedder(t *testing.T) {
	embedder, err := infraembeddings.NewFakeEmbedder("fake/model", 8)
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	hitsPath := filepath.Join(t.TempDir(), "hits.jsonl")
	set := SetSpec{Name: "test-hybrid"}
	questions := []Question{
		{ID: "q1", Question: "alpha", Gold: []Gold{{SessionID: "s1", Message: 0}}},
	}
	messages := []MessageRecord{
		{SessionID: "s1", Harness: "claude_code", Message: 0, Text: "alpha beta"},
		{SessionID: "s1", Harness: "claude_code", Message: 1, Text: "gamma delta"},
	}
	result, err := RunSystem(context.Background(), SystemRunConfig{
		System:    SystemC,
		Hybrid:    true,
		Embedder:  embedder,
		Set:       set,
		Questions: questions,
		Messages:  messages,
		Repeat:    1,
		WorkDir:   work,
		HitsPath:  hitsPath,
	})
	if err != nil {
		t.Fatalf("RunSystem hybrid: %v", err)
	}
	if result.System != SystemC || result.MessagesIngested != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
	hits, err := LoadHits(hitsPath)
	if err != nil {
		t.Fatal(err)
	}
	score, err := ComputeMetrics(questions, hits, map[string]bool{"s1": true})
	if err != nil {
		t.Fatalf("ComputeMetrics: %v", err)
	}
	if score.Questions != 1 {
		t.Fatalf("questions = %d", score.Questions)
	}
	for _, line := range hits {
		for _, hit := range line.Hits {
			for _, ref := range hit {
				if ref.SessionID != "s1" || (ref.Message != 0 && ref.Message != 1) {
					t.Fatalf("unexpected hybrid hit ref %+v", ref)
				}
			}
		}
	}
}

func TestParseScorePyOutput(t *testing.T) {
	out := `funes-memory/questions.jsonl: 240 questions, scored on their first 8 hits. 0 got no hits.

                   hit@1 hit@5 found@8     MRR  questions
all                   42    89     112   0.261        240
  decision            14    22      30   0.232         77

reply size: median 16,317 chars
`
	m, err := parseScorePyOutput(out)
	if err != nil {
		t.Fatalf("parseScorePyOutput: %v", err)
	}
	if m.Questions != 240 || m.Hit1 != 42 || m.Hit5 != 89 || m.Found8 != 112 || m.MRR != 0.261 {
		t.Fatalf("parsed metrics = %+v", m)
	}
	if m.ReplyMedian != 16317 || m.NoHits != 0 {
		t.Fatalf("parsed reply/no-hits = %+v", m)
	}
	if _, err := parseScorePyOutput("garbage\n"); err == nil {
		t.Fatal("expected error for malformed output")
	}
}

func TestComparePublished(t *testing.T) {
	expected := PublishedBM25{Questions: 240, Hit1: 42, Hit5: 89, Found8: 112, MRR: 0.261, ReplyMedianChars: 16317}
	observed := ScoreMetrics{Questions: 240, Hit1: 42, Hit5: 89, Found8: 112, MRR: 0.261, ReplyMedian: 16317}
	match, mismatches := ComparePublished(observed, expected)
	if !match || len(mismatches) != 0 {
		t.Fatalf("expected match, got %v %v", match, mismatches)
	}
	observed.Found8 = 111
	observed.ReplyMedian = 17000
	match, mismatches = ComparePublished(observed, expected)
	if match || len(mismatches) < 2 {
		t.Fatalf("expected mismatches, got match=%v mismatches=%v", match, mismatches)
	}
}

func TestSampleMessagesUniform(t *testing.T) {
	messages := make([]MessageRecord, 6738)
	for i := range messages {
		messages[i] = MessageRecord{SessionID: "s", Message: i, Text: strings.Repeat("x", i)}
	}
	sample := sampleMessagesUniform(messages, 200)
	if len(sample) != 200 {
		t.Fatalf("sample len = %d, want 200", len(sample))
	}
	for i, m := range sample {
		if want := i * len(messages) / 200; m.Message != want {
			t.Fatalf("sample index %d = %d, want %d", i, m.Message, want)
		}
	}
	seen := map[int]bool{}
	for _, m := range sample {
		if seen[m.Message] {
			t.Fatalf("duplicate sample index %d", m.Message)
		}
		seen[m.Message] = true
	}
	if got := sampleMessagesUniform(messages[:3], 10); len(got) != 3 {
		t.Fatalf("clamped sample len = %d, want 3", len(got))
	}
}

func TestCheckScoreMatch(t *testing.T) {
	py := ScoreMetrics{Questions: 2, Hit1: 1, Hit5: 2, Found8: 2, MRR: 0.75, ReplyMedian: 10}
	goScore := &GoScore{Questions: 2, Hit1: 1, Hit5: 2, Found8: 2, MRR: 0.75, CharStats: CharStats{P50: 10}}
	if err := CheckScoreMatch(py, goScore); err != nil {
		t.Fatalf("CheckScoreMatch: %v", err)
	}
	py.Found8 = 1
	if err := CheckScoreMatch(py, goScore); err == nil {
		t.Fatal("expected mismatch error")
	}
}

func TestComputeMetricsValidation(t *testing.T) {
	questions := []Question{{ID: "q1", Gold: []Gold{{SessionID: "s1", Message: 0}}}}
	// Unknown session in hits must fail.
	_, err := ComputeMetrics(questions, []HitLine{{ID: "q1", Hits: [][]MessageRef{{{SessionID: "other", Message: 0}}}}}, map[string]bool{"s1": true})
	if err == nil {
		t.Fatal("expected unknown-session error")
	}
	// Missing question line must fail.
	if _, err := ComputeMetrics(questions, nil, map[string]bool{"s1": true}); err == nil {
		t.Fatal("expected missing-question error")
	}
	// Duplicate line must fail.
	dup := []HitLine{{ID: "q1"}, {ID: "q1"}}
	if _, err := ComputeMetrics(questions, dup, map[string]bool{"s1": true}); err == nil {
		t.Fatal("expected duplicate-line error")
	}
}

func TestHitsEqual(t *testing.T) {
	a := []HitLine{{ID: "q1", Chars: 5, Hits: [][]MessageRef{{{SessionID: "s1", Message: 1}}}}}
	b := []HitLine{{ID: "q1", Chars: 5, Hits: [][]MessageRef{{{SessionID: "s1", Message: 1}}}}}
	if !HitsEqual(a, b) {
		t.Fatal("expected equal hits")
	}
	b[0].Hits[0][0].Message = 2
	if HitsEqual(a, b) {
		t.Fatal("expected different hits")
	}
}

func TestVerifyPins(t *testing.T) {
	root := t.TempDir()
	paths := Paths{
		CacheDir:         root,
		RepoDir:          filepath.Join(root, "repo"),
		ParquetDir:       filepath.Join(root, "parquet"),
		PublishedHitsDir: filepath.Join(root, "published"),
		ExtractedDir:     filepath.Join(root, "extracted"),
		WorkDir:          filepath.Join(root, "work"),
	}
	repoFile := filepath.Join(paths.RepoDir, "a.txt")
	if err := os.MkdirAll(filepath.Dir(repoFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(repoFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, set := range Sets {
		p := filepath.Join(paths.RepoDir, filepath.FromSlash(set.Sessions))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pubFile := filepath.Join(paths.PublishedHitsDir, "x.jsonl")
	if err := os.MkdirAll(filepath.Dir(pubFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pubFile, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	shaHello, _, _ := FileSHA256(repoFile)
	shaPub, _, _ := FileSHA256(pubFile)
	pins := &Pins{
		DatasetRepo:           "test/repo",
		DatasetCommit:         "abc",
		PublishedHitsRepo:     "test/hits",
		PublishedHitsRevision: "rev",
		RepoFiles:             map[string]string{"a.txt": shaHello},
		ParquetFiles:          map[string]string{},
		ExternalParquetFiles:  map[string]string{},
		PublishedHitsFiles:    map[string]string{"x.jsonl": shaPub},
		PublishedBM25:         map[string]PublishedBM25{},
		ExtractedCounts:       map[string]ExtractedCount{},
	}
	report, err := VerifyPins(paths, pins)
	if err != nil {
		t.Fatalf("VerifyPins: %v", err)
	}
	if len(report.Verified) != 2 {
		t.Fatalf("verified = %d, want 2", len(report.Verified))
	}
	if err := os.WriteFile(repoFile, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyPins(paths, pins); err == nil {
		t.Fatal("expected sha mismatch error")
	}
}

func TestWriteImmutable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.json")
	if err := writeImmutable(path, []byte("one"), false); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if err := writeImmutable(path, []byte("two"), false); err == nil {
		t.Fatal("expected immutable write to fail when file exists")
	}
	if err := writeImmutable(path, []byte("two"), true); err != nil {
		t.Fatalf("force write: %v", err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "two" {
		t.Fatalf("content = %q", data)
	}
}

func TestStats(t *testing.T) {
	cs := CharStatsFromValues([]int{1, 2, 3, 4})
	if cs.P50 != 2.5 {
		t.Fatalf("p50 = %v, want 2.5 (Python median)", cs.P50)
	}
	if cs.P95 != 4 {
		t.Fatalf("p95 = %v, want 4 (nearest rank)", cs.P95)
	}
	if cs.Mean != 2.5 || cs.TokensPerQueryP50 != 0.625 {
		t.Fatalf("stats = %+v", cs)
	}
}

func TestReportsIncludeContractLegendAndGates(t *testing.T) {
	dir := t.TempDir()
	phase1 := &Phase1Report{SchemaVersion: 1, Kind: "recall-eval-phase1", GeneratedAt: "2026-01-01T00:00:00Z", CostUSD: 0}
	p1JSON := filepath.Join(dir, "phase1.json")
	p1MD := filepath.Join(dir, "phase1.md")
	if err := WritePhase1Report(phase1, p1JSON, p1MD, false); err != nil {
		t.Fatalf("WritePhase1Report: %v", err)
	}
	probe := &ProbeReport{SchemaVersion: 1, Kind: "recall-eval-probe", GeneratedAt: "2026-01-01T00:00:00Z", System: SystemC,
		Model: ModelInfo{ID: "ibm-granite/granite-embedding-97m-multilingual-r2", Dim: 384, ONNXFile: "onnx/model.onnx", ONNXBytes: 390004608, ONNXSHA256: "68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70"}}
	prJSON := filepath.Join(dir, "probe.json")
	prMD := filepath.Join(dir, "probe.md")
	if err := WriteProbeReport(probe, prJSON, prMD, false); err != nil {
		t.Fatalf("WriteProbeReport: %v", err)
	}
	for _, tc := range []struct {
		name string
		json string
		md   string
		emb  string
	}{
		{"phase1", p1JSON, p1MD, "no embedding model loaded"},
		{"probe", prJSON, prMD, "granite-embedding-97m-multilingual-r2"},
	} {
		data, err := os.ReadFile(tc.json)
		if err != nil {
			t.Fatal(err)
		}
		var decoded struct {
			Legend LegendMeta `json:"legend"`
			Gates  GatesMeta  `json:"gates"`
		}
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("%s JSON: %v", tc.name, err)
		}
		if decoded.Legend.Protocol != LegendProtocol || decoded.Legend.TokensPerQuery != LegendTokensPerQuery || decoded.Legend.SharedBank != LegendSharedBank {
			t.Fatalf("%s legend = %+v", tc.name, decoded.Legend)
		}
		if !strings.Contains(decoded.Legend.Embedder, tc.emb) {
			t.Fatalf("%s embedder = %q, want %q", tc.name, decoded.Legend.Embedder, tc.emb)
		}
		for gate, status := range map[string]string{
			"leaks": decoded.Gates.Leaks.Status, "abstention": decoded.Gates.Abstention.Status,
			"as_of": decoded.Gates.AsOf.Status, "lineage": decoded.Gates.Lineage.Status,
		} {
			if status != "n/a" {
				t.Fatalf("%s gate %s status = %q, want n/a", tc.name, gate, status)
			}
		}
		md, err := os.ReadFile(tc.md)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"- Legend: protocol=`" + LegendProtocol + "`", "- Gates: leaks=n/a (", "abstention=n/a (", "as_of=n/a (", "lineage=n/a ("} {
			if !strings.Contains(string(md), want) {
				t.Fatalf("%s Markdown missing %q", tc.name, want)
			}
		}
	}
}

func TestAddendumReportMarkdownIncludesRuntimeAndTokenStats(t *testing.T) {
	dir := t.TempDir()
	report := &Phase1Report{
		SchemaVersion: 1,
		Kind:          "recall-eval-addendum",
		GeneratedAt:   "2026-01-01T00:00:00Z",
		Runs: []SystemRunResult{{
			System: SystemB, Set: "funes-memory", Repeat: 1, Questions: 240,
			MessagesIngested: 38703, IngestSeconds: 60, IngestPerSecond: 645,
			QuerySeconds: 10, RuntimeSeconds: 70, PeakRSSBytes: 1 << 20, DBSizeBytes: 1 << 20,
			ScorePyOK: true,
			CharStats: CharStats{Mean: 100, P50: 90, P95: 200, TokensPerQueryMean: 25, TokensPerQueryP50: 22.5, TokensPerQueryP95: 50},
		}},
	}
	jsonPath := filepath.Join(dir, "addendum.json")
	mdPath := filepath.Join(dir, "addendum.md")
	if err := WritePhase1Report(report, jsonPath, mdPath, false); err != nil {
		t.Fatalf("WritePhase1Report: %v", err)
	}
	md, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# recall-eval addendum report", "| query s | runtime s |", "## Reply chars and tokens per query (chars/4)", "| 90.00 | 200.00 | 25.00 | 22.50 | 50.00 |"} {
		if !strings.Contains(string(md), want) {
			t.Fatalf("addendum Markdown missing %q", want)
		}
	}
}
