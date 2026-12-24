package evals

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"openlore/internal/modelregistry"
)

func sampleReport() *Report {
	m := func(recall, mrr, ndcg float64, leaks int, latency, context float64) Metrics {
		return Metrics{
			Cases:             2,
			RankingCases:      1,
			OutOfCorpusCases:  1,
			RecallAt1:         recall,
			RecallAt3:         recall,
			RecallAt10:        recall,
			MRR:               mrr,
			NDCGAt10:          ndcg,
			Leaks:             leaks,
			LatencyMsP50:      latency,
			LatencyMsP95:      latency + 1,
			ContextTokensMean: context,
			ContextTokensP50:  context,
		}
	}
	byCategory := func(v Metrics) map[string]Metrics {
		return map[string]Metrics{
			CategoryHechosDirectos: v,
			CategoryKB:             v,
		}
	}
	byLanguage := func(v Metrics) map[string]Metrics {
		return map[string]Metrics{
			"es": v,
			"en": v,
		}
	}
	sys := func(recall, mrr, ndcg float64, latency, context float64) SystemReport {
		overall := m(recall, mrr, ndcg, 0, latency, context)
		return SystemReport{
			Overall:    overall,
			ByCategory: byCategory(overall),
			ByLanguage: byLanguage(overall),
			ByLanguageCategory: map[string]map[string]Metrics{
				"es": {CategoryHechosDirectos: overall, CategoryKB: overall},
				"en": {CategoryHechosDirectos: overall},
			},
			CrossLingual:           overall,
			CrossLingualByCategory: map[string]Metrics{CategoryHechosDirectos: overall},
		}
	}
	return &Report{
		SchemaVersion: 1,
		Metadata: ReportMetadata{
			GeneratedAt:    "2026-12-21T15:00:00Z",
			OpenLoreCommit: "abc123def",
			OpenLoreDirty:  false,
			Model: ModelInfo{
				Name: modelregistry.Default().ID,
				Dim:  modelregistry.Default().Dim,
				File: "onnx/model.onnx",
			},
			Dataset: DatasetInfo{
				Path:         "internal/evals/datasets/v1.1/cases.jsonl",
				SHA256:       "deadbeef",
				Cases:        2,
				ByOrigin:     map[string]int{"own": 2},
				ByLanguage:   map[string]int{"es": 1, "en": 1},
				ByCategory:   map[string]int{CategoryHechosDirectos: 1, CategoryKB: 1},
				CrossLingual: 1,
				OutOfCorpus:  1,
			},
			Systems:        []string{SystemA, SystemB, SystemC},
			Retrieval:      RetrievalConfig{TopK: 10, ContextTokens: 800},
			RuntimeSeconds: 12.345,
		},
		Systems: map[string]SystemReport{
			SystemA: sys(0, 0, 0, 0, 0),
			SystemB: sys(0.5, 0.5, 0.5, 2, 50),
			SystemC: sys(1, 1, 1, 4, 80),
		},
	}
}

func TestRenderMarkdownSectionsAndTables(t *testing.T) {
	md := RenderMarkdown(sampleReport())
	wants := []string{
		"# OpenLore V1 evals — retrieval-only",
		"`2026-12-21T15:00:00Z`",
		"`abc123def` (dirty: false)",
		fmt.Sprintf("`%s` (dim %d, file `onnx/model.onnx`)", modelregistry.Default().ID, modelregistry.Default().Dim),
		"`internal/evals/datasets/v1.1/cases.jsonl` sha256 `deadbeef` — 2 cases",
		"origin: own=2",
		"language: en=1, es=1",
		"cross-lingual: 1; out-of-corpus: 1",
		"Runtime: 12.35 s",
		"- Retrieval config (B/C main banks): top_k=10, context_tokens=800 (identical for B and C; only C configures embeddings)",
		"Isolation leaks (must be 0): A=0, B=0, C=0.",
		"## Overall",
		"| System | Cases | Ranking cases | Out-of-corpus | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50 (ms) | Latency p95 (ms) | Context tokens mean | Context tokens p50 |",
		"| A | 2 | 1 | 1 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 | 1.000 | 0.0 | 0.0 |",
		"| C | 2 | 1 | 1 | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 4.000 | 5.000 | 80.0 | 80.0 |",
		"## B vs C by category",
		"| hechos_directos | 2 (1) | 0.500 | 1.000 |",
		"## B vs C by language",
		"| en | 2 (1) | 0.500 | 1.000 |",
		"| es | 2 (1) | 0.500 | 1.000 |",
		"## Cross-lingual (B vs C)",
		"| cross-lingual | 2 (1) | 0.500 | 1.000 |",
		"## Per-system language x category",
		"### System A",
		"### System B",
		"### System C",
		"| Language | Category | Cases (ranking) | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50/p95 (ms) | Context mean/p50 |",
		"| es | hechos_directos | 2 (1) | 0.500 | 0.500 | 0.500 | 0.500 | 0.500 | 0 | 2.000 / 3.000 | 50.0 / 50.0 |",
		"| en | hechos_directos | 2 (1) | 0.500 | 0.500 | 0.500 | 0.500 | 0.500 | 0 | 2.000 / 3.000 | 50.0 / 50.0 |",
		"| cross-lingual | hechos_directos | 2 (1) | 0.500 | 0.500 | 0.500 | 0.500 | 0.500 | 0 | 2.000 / 3.000 | 50.0 / 50.0 |",
		"Out-of-corpus cases (`expected_ids` empty) are excluded from Recall@1, Recall@3, Recall@10, MRR and nDCG@10",
		"B and C use identical bank retrieval config",
		"Latency measures only the retrieval call",
		"Context tokens estimate delivered top-k text as ceil(total runes / 4), not the bank retrieval.context_tokens cap.",
	}
	for _, want := range wants {
		if !strings.Contains(md, want) {
			t.Errorf("RenderMarkdown missing %q\n----\n%s", want, md)
		}
	}
}

func TestRenderMarkdownWithoutBCNotes(t *testing.T) {
	report := sampleReport()
	report.Metadata.Systems = []string{SystemA}
	report.Systems = map[string]SystemReport{SystemA: report.Systems[SystemA]}
	md := RenderMarkdown(report)
	if !strings.Contains(md, "B vs C comparison tables require systems B and C") {
		t.Fatalf("markdown missing missing-BC note:\n%s", md)
	}
	if strings.Contains(md, "## B vs C by category") {
		t.Fatalf("markdown should skip B vs C category table:\n%s", md)
	}
}

func TestWriteReportsJSONAndMarkdown(t *testing.T) {
	report := sampleReport()
	outDir := filepath.Join(t.TempDir(), "nested", "reports")
	paths, err := WriteReports(report, outDir, "v1-baseline", []string{"json", "md", "json"})
	if err != nil {
		t.Fatalf("WriteReports: %v", err)
	}
	if len(paths) != 2 {
		t.Fatalf("written paths = %v, want 2", paths)
	}
	jsonPath := filepath.Join(outDir, "v1-baseline.json")
	mdPath := filepath.Join(outDir, "v1-baseline.md")
	if paths[0] != jsonPath || paths[1] != mdPath {
		t.Fatalf("paths = %v, want [%s %s]", paths, jsonPath, mdPath)
	}
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json report: %v", err)
	}
	if len(data) == 0 || data[len(data)-1] != '\n' || !strings.Contains(string(data), "\"recall_at_1\"") || !strings.Contains(string(data), "\"recall_at_3\"") {
		t.Fatalf("json report must be non-empty and end with newline")
	}
	var decoded Report
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal report: %v\n%s", err, data)
	}
	if decoded.SchemaVersion != 1 {
		t.Fatalf("schema_version = %d, want 1", decoded.SchemaVersion)
	}
	if decoded.Metadata.OpenLoreCommit != "abc123def" ||
		decoded.Metadata.GeneratedAt != "2026-12-21T15:00:00Z" ||
		decoded.Metadata.Model.Name != modelregistry.Default().ID ||
		decoded.Metadata.Model.Dim != modelregistry.Default().Dim ||
		decoded.Metadata.Model.File != "onnx/model.onnx" ||
		decoded.Metadata.Dataset.Path != "internal/evals/datasets/v1.1/cases.jsonl" ||
		decoded.Metadata.Dataset.SHA256 != "deadbeef" ||
		decoded.Metadata.Dataset.Cases != 2 ||
		decoded.Metadata.Dataset.CrossLingual != 1 ||
		decoded.Metadata.Dataset.OutOfCorpus != 1 ||
		decoded.Metadata.Retrieval.TopK != 10 ||
		decoded.Metadata.Retrieval.ContextTokens != 800 ||
		decoded.Metadata.RuntimeSeconds != 12.345 {
		t.Fatalf("decoded metadata mismatch: %+v", decoded.Metadata)
	}
	c := decoded.Systems[SystemC].Overall
	if c.RecallAt1 != 1 || c.RecallAt3 != 1 || c.RecallAt10 != 1 || c.MRR != 1 || c.NDCGAt10 != 1 || c.Leaks != 0 ||
		c.LatencyMsP50 != 4 || c.LatencyMsP95 != 5 || c.ContextTokensMean != 80 {
		t.Fatalf("decoded C overall = %+v", c)
	}
	if decoded.Systems[SystemB].ByLanguage["en"].RecallAt1 != 0.5 || decoded.Systems[SystemB].ByLanguage["en"].RecallAt3 != 0.5 || decoded.Systems[SystemB].ByLanguage["en"].RecallAt10 != 0.5 {
		t.Fatalf("decoded B by_language mismatch: %+v", decoded.Systems[SystemB].ByLanguage)
	}
	if decoded.Systems[SystemB].ByLanguageCategory["en"][CategoryHechosDirectos].RecallAt10 != 0.5 {
		t.Fatalf("decoded B by_language_category mismatch: %+v", decoded.Systems[SystemB].ByLanguageCategory)
	}
	if decoded.Systems[SystemB].CrossLingualByCategory[CategoryHechosDirectos].Cases != 2 {
		t.Fatalf("decoded B cross_lingual_by_category mismatch: %+v", decoded.Systems[SystemB].CrossLingualByCategory)
	}
	mdData, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read md report: %v", err)
	}
	if string(mdData) != RenderMarkdown(report) {
		t.Fatal("markdown file differs from RenderMarkdown output")
	}
}

func TestWriteReportsOnlySelectedFormatAndErrors(t *testing.T) {
	dir := t.TempDir()
	paths, err := WriteReports(sampleReport(), dir, "only-json", []string{"json"})
	if err != nil {
		t.Fatalf("WriteReports json only: %v", err)
	}
	if len(paths) != 1 || paths[0] != filepath.Join(dir, "only-json.json") {
		t.Fatalf("paths = %v", paths)
	}
	if _, err := os.Stat(filepath.Join(dir, "only-json.md")); !os.IsNotExist(err) {
		t.Fatalf("unexpected md output err=%v", err)
	}
	if _, err := WriteReports(sampleReport(), dir, "x", []string{"xml"}); err == nil || !strings.Contains(err.Error(), "unsupported format") {
		t.Fatalf("unsupported format error = %v", err)
	}
	if _, err := WriteReports(sampleReport(), dir, "x", nil); err == nil {
		t.Fatal("empty formats error = nil")
	}
	if _, err := WriteReports(sampleReport(), dir, "../x", []string{"json"}); err == nil {
		t.Fatal("invalid name error = nil")
	}
	if _, err := WriteReports(sampleReport(), "", "x", []string{"json"}); err == nil {
		t.Fatal("empty output dir error = nil")
	}
}
