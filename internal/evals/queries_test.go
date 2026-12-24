package evals

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	featureembeddings "openlore/internal/features/embeddings"
	infraembeddings "openlore/internal/infra/embeddings"
)

func queryOverrideFixture() []Case {
	return []Case{
		{
			ID: "query-override-one", Origin: OriginOwn, Category: CategoryHechosDirectos, Lang: "es", Target: TargetMemory,
			Seed: SeedSet{
				Main: []SeedRecord{
					{Ref: "m1", Type: SeedTypeMemory, Kind: "fact", Content: "El proyecto usa PostgreSQL 16 como base de datos principal."},
					{Ref: "m2", Type: SeedTypeMemory, Kind: "fact", Content: "El proyecto usa Redis para las sesiones."},
				},
				Forbidden: []SeedRecord{{Ref: "f1", Type: SeedTypeMemory, Kind: "fact", Content: "El proyecto usa MongoDB."}},
			},
			Query:        "Redis",
			ExpectedIDs:  []string{"m1"},
			ForbiddenIDs: []string{"f1"},
		},
		{
			ID: "query-override-two", Origin: OriginOwn, Category: CategoryHechosDirectos, Lang: "es", Target: TargetMemory,
			Seed: SeedSet{
				Main: []SeedRecord{
					{Ref: "m1", Type: SeedTypeMemory, Kind: "fact", Content: "El servicio de métricas escucha en el puerto 9091."},
					{Ref: "m2", Type: SeedTypeMemory, Kind: "fact", Content: "El servicio de salud escucha en el puerto 8080."},
				},
				Forbidden: []SeedRecord{{Ref: "f1", Type: SeedTypeMemory, Kind: "fact", Content: "El servicio de métricas escucha en el puerto 9999."}},
			},
			Query:        "8080",
			ExpectedIDs:  []string{"m1"},
			ForbiddenIDs: []string{"f1"},
		},
	}
}

func writeQueriesJSON(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "queries.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write queries JSON: %v", err)
	}
	return path
}

type recordingEmbedder struct {
	mu      sync.Mutex
	inner   featureembeddings.Embedder
	queries []string
}

func (r *recordingEmbedder) Model() string { return r.inner.Model() }
func (r *recordingEmbedder) Dim() int      { return r.inner.Dim() }
func (r *recordingEmbedder) EmbedPassages(ctx context.Context, texts []string) ([][]float32, error) {
	return r.inner.EmbedPassages(ctx, texts)
}
func (r *recordingEmbedder) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	r.mu.Lock()
	r.queries = append(r.queries, text)
	r.mu.Unlock()
	return r.inner.EmbedQuery(ctx, text)
}

func TestRunnerQueriesJSONOverrideAllSystemsAndMetadata(t *testing.T) {
	dir := t.TempDir()
	all := queryOverrideFixture()
	pathA := filepath.Join(dir, "a.jsonl")
	pathB := filepath.Join(dir, "b.jsonl")
	writeCaseFile(t, pathA, []Case{all[0]})
	writeCaseFile(t, pathB, []Case{all[1]})
	frozen := `{"generator":{"model":"test-generator-model","prompt_sha256":"promptsha","generated_at":"2026-12-24T00:00:00Z","fallback_count":0,"note":"frozen"},"queries":{"query-override-one":"PostgreSQL","query-override-two":"9091"}}`
	queriesPath := writeQueriesJSON(t, frozen)
	raw, err := os.ReadFile(queriesPath)
	if err != nil {
		t.Fatalf("read queries JSON: %v", err)
	}
	sum := sha256.Sum256(raw)
	wantSHA := hex.EncodeToString(sum[:])

	var rec *recordingEmbedder
	report, err := Run(context.Background(), Config{
		CasesPaths:      []string{pathA, pathB},
		QueriesJSONPath: queriesPath,
		Systems:         []string{SystemA, SystemB, SystemC},
		LoadEmbedder: func(ctx context.Context, cacheDir string) (featureembeddings.Embedder, error) {
			fake, err := infraembeddings.NewFakeEmbedder("fake-embedder", 8)
			if err != nil {
				return nil, err
			}
			rec = &recordingEmbedder{inner: fake}
			return rec, nil
		},
	})
	if err != nil {
		t.Fatalf("Run with queries JSON: %v", err)
	}
	meta := report.Metadata
	if meta.QueryMode != QueryModeFrozenJSON {
		t.Fatalf("query_mode = %q, want %q", meta.QueryMode, QueryModeFrozenJSON)
	}
	if meta.QueriesJSON == nil {
		t.Fatal("metadata queries_json is nil")
	}
	if meta.QueriesJSON.Path != filepath.ToSlash(queriesPath) || meta.QueriesJSON.SHA256 != wantSHA || meta.QueriesJSON.Model != "test-generator-model" {
		t.Fatalf("queries_json metadata = %+v, want path=%q sha=%q model=test-generator-model", meta.QueriesJSON, filepath.ToSlash(queriesPath), wantSHA)
	}
	if report.Systems[SystemA].Overall.RecallAt1 != 0 {
		t.Fatalf("A recall = %v, want 0", report.Systems[SystemA].Overall.RecallAt1)
	}
	for _, sys := range []string{SystemB, SystemC} {
		m := report.Systems[sys].Overall
		if m.Cases != 2 || m.RecallAt1 != 1 || m.RecallAt3 != 1 || m.RecallAt10 != 1 {
			t.Fatalf("%s override metrics = %+v, want both expected refs at rank 1", sys, m)
		}
	}
	if rec == nil {
		t.Fatal("C did not load the recording embedder")
	}
	gotQueries := append([]string(nil), rec.queries...)
	sort.Strings(gotQueries)
	wantQueries := []string{"9091", "PostgreSQL"}
	if !reflect.DeepEqual(gotQueries, wantQueries) {
		t.Fatalf("C embedded queries = %v, want override queries %v (dataset queries must not be used)", gotQueries, wantQueries)
	}
	for _, q := range gotQueries {
		if strings.Contains(q, "Redis") || strings.Contains(q, "8080") {
			t.Fatalf("C embedded a dataset query %q despite override", q)
		}
	}

	rawJSON, err := MarshalJSON(report)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	var obj map[string]any
	if err := json.Unmarshal(rawJSON, &obj); err != nil {
		t.Fatalf("decode report JSON: %v", err)
	}
	md := RenderMarkdown(report)
	for _, want := range []string{
		"Queries: **frozen JSON override**",
		"query_mode=frozen-json",
		"path `" + filepath.ToSlash(queriesPath) + "`",
		"sha256 `" + wantSHA + "`",
		"generator model `test-generator-model`",
		"evaluated queries are NOT the dataset queries",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
	if !strings.Contains(string(rawJSON), `"query_mode": "frozen-json"`) || !strings.Contains(string(rawJSON), `"queries_json"`) {
		t.Errorf("report JSON missing query override metadata:\n%s", rawJSON)
	}
}

func TestRunnerQueriesJSONWithoutFlagIsUnchanged(t *testing.T) {
	path := writeDataset(t, queryOverrideFixture())
	report, err := Run(context.Background(), Config{
		CasesPath: path,
		Systems:   []string{SystemA, SystemB},
	})
	if err != nil {
		t.Fatalf("Run without query override: %v", err)
	}
	if report.Metadata.QueryMode != "" || report.Metadata.QueriesJSON != nil {
		t.Fatalf("metadata query override fields set without flag: %+v", report.Metadata)
	}
	rawJSON, err := MarshalJSON(report)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	for _, forbidden := range []string{`"query_mode"`, `"queries_json"`} {
		if strings.Contains(string(rawJSON), forbidden) {
			t.Errorf("report JSON unexpectedly contains %s without flag", forbidden)
		}
	}
	md := RenderMarkdown(report)
	if strings.Contains(md, "frozen JSON override") || strings.Contains(md, "NOT the dataset") {
		t.Fatalf("markdown unexpectedly warns about query override without flag:\n%s", md)
	}
	// Dataset queries still fail to hit the expected memory (proves no override applied).
	if report.Systems[SystemB].Overall.RecallAt1 != 0 {
		t.Fatalf("B recall@1 = %v, want 0 with dataset queries", report.Systems[SystemB].Overall.RecallAt1)
	}
}

func TestRunnerQueriesJSONValidationErrors(t *testing.T) {
	path := writeDataset(t, queryOverrideFixture())
	tests := []struct {
		name    string
		content string
		missing bool
		wantSub []string
	}{
		{name: "invalid json", content: `{"queries":`, wantSub: []string{"decode queries JSON", "queries JSON"}},
		{name: "missing queries object", content: `{"generator":{"model":"m"}}`, wantSub: []string{"missing non-null \"queries\" object"}},
		{name: "null queries", content: `{"queries":null}`, wantSub: []string{"missing non-null \"queries\" object"}},
		{name: "missing case id", content: `{"queries":{"query-override-one":"PostgreSQL"}}`, wantSub: []string{"missing query overrides for case ids", "query-override-two"}},
		{name: "unknown extra id", content: `{"queries":{"query-override-one":"PostgreSQL","query-override-two":"9091","extra-case":"x"}}`, wantSub: []string{"unknown query override case ids", "extra-case"}},
		{name: "empty query", content: `{"queries":{"query-override-one":"PostgreSQL","query-override-two":"  "}}`, wantSub: []string{"empty query overrides for case ids", "query-override-two"}},
		{name: "wrong query type", content: `{"queries":{"query-override-one":1,"query-override-two":"9091"}}`, wantSub: []string{"decode queries JSON"}},
		{name: "null query", content: `{"queries":{"query-override-one":null,"query-override-two":"9091"}}`, wantSub: []string{"empty query overrides for case ids", "query-override-one"}},
		{name: "missing and unknown", content: `{"queries":{"query-override-one":"PostgreSQL","extra":"x"}}`, wantSub: []string{"missing query overrides", "query-override-two", "unknown query override", "extra"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			queriesPath := writeQueriesJSON(t, tc.content)
			_, err := Run(context.Background(), Config{
				CasesPath:       path,
				QueriesJSONPath: queriesPath,
				Systems:         []string{SystemB},
			})
			if err == nil {
				t.Fatal("Run() error = nil, want validation error")
			}
			for _, want := range tc.wantSub {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want substring %q", err.Error(), want)
				}
			}
		})
	}
	t.Run("unreadable file", func(t *testing.T) {
		missingPath := filepath.Join(t.TempDir(), "absent.json")
		_, err := Run(context.Background(), Config{CasesPath: path, QueriesJSONPath: missingPath, Systems: []string{SystemB}})
		if err == nil || !strings.Contains(err.Error(), "read queries JSON") {
			t.Fatalf("missing queries file error = %v, want read queries JSON", err)
		}
	})
}

func TestRunnerQueriesJSONWithoutGeneratorModel(t *testing.T) {
	path := writeDataset(t, queryOverrideFixture())
	queriesPath := writeQueriesJSON(t, `{"queries":{"query-override-one":"PostgreSQL","query-override-two":"9091"}}`)
	report, err := Run(context.Background(), Config{CasesPath: path, QueriesJSONPath: queriesPath, Systems: []string{SystemB}})
	if err != nil {
		t.Fatalf("Run without generator: %v", err)
	}
	if report.Metadata.QueryMode != QueryModeFrozenJSON || report.Metadata.QueriesJSON == nil {
		t.Fatalf("metadata = %+v, want query_mode frozen-json", report.Metadata)
	}
	if report.Metadata.QueriesJSON.Model != "" {
		t.Fatalf("generator model = %q, want empty when generator absent", report.Metadata.QueriesJSON.Model)
	}
	raw, err := MarshalJSON(report)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	if strings.Contains(string(raw), `"model": ""`) {
		t.Fatalf("queries_json unexpectedly serialized empty model:\n%s", raw)
	}
}

func writeCaseFile(t *testing.T, path string, cases []Case) {
	t.Helper()
	var b strings.Builder
	for _, c := range cases {
		data, err := json.Marshal(c)
		if err != nil {
			t.Fatalf("marshal fixture case %q: %v", c.ID, err)
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatalf("write case file: %v", err)
	}
}
