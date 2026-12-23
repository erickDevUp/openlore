package locomo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func syntheticFrozenQueries(t *testing.T, dataset *Dataset) FrozenQueriesFile {
	t.Helper()
	file := FrozenQueriesFile{
		SchemaVersion: FrozenQueriesSchemaVersion,
		DatasetSHA256: dataset.SHA256,
		Generator: FrozenQueryGenerator{
			Tool:         "kilo run",
			KiloVersion:  "7.4.20",
			Model:        "openrouter/test-model:free",
			PromptSHA256: strings.Repeat("a", 64),
			GeneratedAt:  "2026-12-23T22:00:00Z",
		},
	}
	for _, conv := range dataset.Conversations {
		for i, qa := range conv.QA {
			if qa.Category == CategoryAdversarial {
				continue
			}
			file.Queries = append(file.Queries, FrozenQueryEntry{
				SampleID:       conv.SampleID,
				QAIndex:        i,
				QuestionSHA256: questionSHA256(qa.Question),
				Query:          "frozen " + qa.Question,
			})
		}
	}
	return file
}

func writeFrozenQueries(t *testing.T, file FrozenQueriesFile) string {
	t.Helper()
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		t.Fatalf("marshal frozen queries: %v", err)
	}
	path := filepath.Join(t.TempDir(), "queries.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write frozen queries: %v", err)
	}
	return path
}

func TestLoadFrozenQueriesValidation(t *testing.T) {
	fixture := filepath.Join("testdata", "synthetic.json")
	dataset, err := LoadDataset(fixture, testFileSHA(t, fixture))
	if err != nil {
		t.Fatalf("LoadDataset: %v", err)
	}
	valid := syntheticFrozenQueries(t, dataset)
	path := writeFrozenQueries(t, valid)
	queries, err := LoadFrozenQueries(path, dataset.SHA256, dataset)
	if err != nil {
		t.Fatalf("LoadFrozenQueries valid: %v", err)
	}
	meta := queries.Meta()
	if meta.Entries != 6 || meta.Model != valid.Generator.Model || meta.PromptSHA256 != valid.Generator.PromptSHA256 ||
		meta.Tool != valid.Generator.Tool || meta.KiloVersion != valid.Generator.KiloVersion ||
		meta.FallbackCount != 0 || meta.SHA256 == "" {
		t.Fatalf("frozen meta = %+v", meta)
	}
	conv := dataset.Conversations[0]
	got, err := queries.Query(conv.SampleID, 0, conv.QA[0].Question)
	if err != nil || got != "frozen "+conv.QA[0].Question {
		t.Fatalf("Query = %q, %v", got, err)
	}
	if _, err := queries.Query("missing", 0, "q"); err == nil {
		t.Fatal("missing query succeeded")
	}
	if _, err := queries.Query(conv.SampleID, 0, "different question"); err == nil {
		t.Fatal("question hash mismatch succeeded")
	}

	cases := []struct {
		name string
		mut  func(*FrozenQueriesFile)
		want string
	}{
		{"schema version", func(f *FrozenQueriesFile) { f.SchemaVersion = 2 }, "schema_version"},
		{"dataset sha", func(f *FrozenQueriesFile) { f.DatasetSHA256 = strings.Repeat("0", 64) }, "dataset_sha256"},
		{"missing entry", func(f *FrozenQueriesFile) { f.Queries = f.Queries[1:] }, "missing entry"},
		{"duplicate entry", func(f *FrozenQueriesFile) { f.Queries = append(f.Queries, f.Queries[0]) }, "duplicate entry"},
		{"wrong question hash", func(f *FrozenQueriesFile) { f.Queries[0].QuestionSHA256 = strings.Repeat("0", 64) }, "question_sha256 mismatch"},
		{"empty query", func(f *FrozenQueriesFile) { f.Queries[0].Query = " " }, "query must be non-empty"},
		{"fallback count", func(f *FrozenQueriesFile) { f.Generator.FallbackCount = 1 }, "fallback_count"},
		{"fallback reason", func(f *FrozenQueriesFile) { f.Queries[0].Fallback = true }, "fallback_reason"},
		{"generator incomplete", func(f *FrozenQueriesFile) { f.Generator.Model = "" }, "generator metadata incomplete"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file := syntheticFrozenQueries(t, dataset)
			tc.mut(&file)
			_, err := LoadFrozenQueries(writeFrozenQueries(t, file), dataset.SHA256, dataset)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestV2FrozenQueriesStubEndToEnd(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	fixtureSHA := testFileSHA(t, fixture)
	tokenizerPath := filepath.Join("testdata", "tiny-qwen-tokenizer.json")
	dataset, err := LoadDataset(fixture, fixtureSHA)
	if err != nil {
		t.Fatalf("LoadDataset: %v", err)
	}
	file := syntheticFrozenQueries(t, dataset)
	// Prove the harness sends the frozen query instead of the raw question:
	// replace one queried question with another known stub query.
	replacedRaw := "When did Alice buy the bicycle?"
	replacedFrozen := "What did Alice buy?"
	found := false
	for i := range file.Queries {
		if dataset.Conversations[0].QA[file.Queries[i].QAIndex].Question == replacedRaw {
			file.Queries[i].Query = replacedFrozen
			found = true
		}
	}
	if !found {
		t.Fatalf("synthetic fixture missing %q", replacedRaw)
	}
	queryPath := writeFrozenQueries(t, file)
	queryLog := filepath.Join(t.TempDir(), "queries.log")
	t.Setenv("STUB_QUERY_LOG", queryLog)
	fixedNow := time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC)

	report, err := RunV2(V2Config{
		OpenLoreBinary:  stub,
		DatasetPath:     fixture,
		DatasetSHA256:   fixtureSHA,
		TokenizerPath:   tokenizerPath,
		QueriesJSONPath: queryPath,
		WorkDir:         t.TempDir(),
		Now:             func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("RunV2 frozen: %v", err)
	}
	meta := report.Metadata
	if meta.QueryMode != "frozen-json" || meta.QueriesJSON == nil {
		t.Fatalf("query metadata = %+v", meta)
	}
	q := meta.QueriesJSON
	if q.Entries != 6 || q.Path != queryPath || q.Model != file.Generator.Model ||
		q.PromptSHA256 != file.Generator.PromptSHA256 || q.SHA256 == "" || q.FallbackCount != 0 {
		t.Fatalf("queries_json meta = %+v", q)
	}
	logData, err := os.ReadFile(queryLog)
	if err != nil {
		t.Fatalf("read query log: %v", err)
	}
	logLines := strings.Split(strings.TrimSpace(string(logData)), "\n")
	if len(logLines) != 5 {
		t.Fatalf("query log lines = %d, want 5: %q", len(logLines), string(logData))
	}
	counts := map[string]int{}
	for _, line := range logLines {
		counts[line]++
	}
	if counts[replacedFrozen] != 1 {
		t.Fatalf("frozen query %q count = %d, want 1 (log=%q)", replacedFrozen, counts[replacedFrozen], string(logData))
	}
	if _, ok := counts["frozen "+replacedRaw]; ok {
		t.Fatalf("replaced question %q used the original query: %q", replacedRaw, string(logData))
	}
	for _, expectedPrefix := range []string{"frozen "} {
		if !strings.Contains(string(logData), expectedPrefix) {
			t.Fatalf("query log missing %q: %q", expectedPrefix, string(logData))
		}
	}
	md := RenderMarkdownV2(report)
	for _, want := range []string{
		"- Query mode: `frozen-json`",
		"frozen query-writer JSON",
		file.Generator.Model,
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q", want)
		}
	}
}
