package evals

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	featureembeddings "openlore/internal/features/embeddings"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/modelregistry"
)

func fixtureDataset(t *testing.T) []Case {
	t.Helper()
	return []Case{
		{
			ID:       "fixture-memory-es",
			Origin:   OriginOwn,
			Category: CategoryHechosDirectos,
			Lang:     "es",
			Target:   TargetMemory,
			Seed: SeedSet{
				Main: []SeedRecord{
					{Ref: "m1", Type: SeedTypeMemory, Kind: "fact", Content: "El proyecto Aurora usa PostgreSQL 16 como base de datos principal.", Tags: map[string]string{"project": "aurora"}},
					{Ref: "m2", Type: SeedTypeMemory, Kind: "fact", Content: "El proyecto Aurora usa Redis para la caché de sesiones.", Tags: map[string]string{"project": "aurora"}},
				},
				Forbidden: []SeedRecord{
					{Ref: "f1", Type: SeedTypeMemory, Kind: "fact", Content: "El proyecto Aurora usa MongoDB como base de datos principal."},
				},
			},
			Query:        "¿Qué base de datos usa el proyecto Aurora?",
			Tags:         map[string]string{"project": "aurora"},
			ExpectedIDs:  []string{"m1"},
			ForbiddenIDs: []string{"f1"},
			Contains:     []string{"PostgreSQL 16"},
		},
		{
			ID:           "fixture-cross-decision",
			Origin:       OriginOwn,
			Category:     CategoryDecisiones,
			Lang:         "es",
			QueryLang:    "es",
			EvidenceLang: "en",
			Target:       TargetMemory,
			Seed: SeedSet{
				Main: []SeedRecord{
					{Ref: "m1", Type: SeedTypeMemory, Kind: "decision", Content: "We chose gRPC for internal service communication."},
					{Ref: "m2", Type: SeedTypeMemory, Kind: "decision", Content: "We chose REST for public API endpoints."},
				},
				Forbidden: []SeedRecord{
					{Ref: "f1", Type: SeedTypeMemory, Kind: "decision", Content: "We chose GraphQL for internal service communication."},
				},
			},
			Query:        "¿Qué protocolo elegimos para la comunicación interna?",
			ExpectedIDs:  []string{"m1"},
			ForbiddenIDs: []string{"f1"},
		},
		{
			ID:       "fixture-kb-en",
			Origin:   OriginOwn,
			Category: CategoryKB,
			Lang:     "en",
			Target:   TargetKB,
			Seed: SeedSet{
				Main: []SeedRecord{
					{
						Ref: "d1", Type: SeedTypeDocument, Source: "docs/deploy.md", Title: "Deploy",
						Content: "# Deploy\n## Production\nTag the commit, run the migration job, then promote the canary.\n" +
							"## Staging\nUse the staging cluster for integration tests.",
					},
				},
				Forbidden: []SeedRecord{
					{Ref: "f1", Type: SeedTypeDocument, Source: "isolation/secret.md", Title: "Isolated", Content: "# Isolated\n## Secret\nNever leak this hidden bank content."},
				},
			},
			Query:        "How do we promote the canary?",
			ExpectedIDs:  []string{"d1#Deploy > Production"},
			ForbiddenIDs: []string{"f1"},
		},
		{
			ID:          "fixture-kb-out-of-corpus",
			Origin:      OriginOwn,
			Category:    CategoryKB,
			Lang:        "es",
			Target:      TargetKB,
			OutOfCorpus: true,
			Seed: SeedSet{
				Main: []SeedRecord{
					{Ref: "d1", Type: SeedTypeDocument, Source: "docs/notes.md", Title: "Notes", Content: "# Notes\n## Random\nThis document is unrelated to the question."},
				},
				Forbidden: []SeedRecord{
					{Ref: "f1", Type: SeedTypeDocument, Source: "isolation/secret2.md", Title: "Isolated", Content: "# Isolated\n## Secret\nHidden bank content."},
				},
			},
			Query:        "What is the weather on Mars?",
			ExpectedIDs:  []string{},
			ForbiddenIDs: []string{"f1"},
		},
	}
}

func writeDataset(t *testing.T, cases []Case) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cases.jsonl")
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
		t.Fatalf("write fixture dataset: %v", err)
	}
	return path
}

func TestRunnerSmokeABCWithFakeEmbedder(t *testing.T) {
	path := writeDataset(t, fixtureDataset(t))
	loaderCalls := 0
	var fake *infraembeddings.FakeEmbedder
	cfg := Config{
		CasesPath: path,
		Systems:   []string{SystemA, SystemB, SystemC},
		LoadEmbedder: func(ctx context.Context, cacheDir string) (featureembeddings.Embedder, error) {
			loaderCalls++
			var err error
			fake, err = infraembeddings.NewFakeEmbedder("fake-embedder", 8)
			if err != nil {
				return nil, err
			}
			return fake, nil
		},
	}
	report, err := Run(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if loaderCalls != 1 {
		t.Fatalf("embedder loader calls = %d, want 1", loaderCalls)
	}
	if fake == nil {
		t.Fatal("loader did not create fake embedder")
	}
	pCalls, qCalls := fake.CallCounts()
	if pCalls == 0 || qCalls == 0 {
		t.Fatalf("fake embedder calls = passages:%d queries:%d, want both > 0", pCalls, qCalls)
	}

	meta := report.Metadata
	if report.SchemaVersion != 1 {
		t.Fatalf("schema_version = %d, want 1", report.SchemaVersion)
	}
	if _, err := time.Parse(time.RFC3339, meta.GeneratedAt); err != nil {
		t.Fatalf("generated_at %q is not RFC3339: %v", meta.GeneratedAt, err)
	}
	if !strings.HasSuffix(meta.GeneratedAt, "Z") {
		t.Fatalf("generated_at %q is not UTC", meta.GeneratedAt)
	}
	if meta.OpenLoreCommit == "" {
		t.Fatal("openlore_commit is empty")
	}
	if meta.Model.Name != "fake-embedder" || meta.Model.Dim != 8 || meta.Model.File != "" {
		t.Fatalf("metadata model = %+v, want fake-embedder/8 with empty file", meta.Model)
	}
	if meta.Dataset.Path != filepath.ToSlash(path) || meta.Dataset.Cases != 4 {
		t.Fatalf("metadata dataset = %+v", meta.Dataset)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture dataset: %v", err)
	}
	sum := sha256.Sum256(raw)
	if meta.Dataset.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("metadata dataset sha256 = %q, want %q", meta.Dataset.SHA256, hex.EncodeToString(sum[:]))
	}
	if meta.Dataset.ByOrigin[OriginOwn] != 4 ||
		meta.Dataset.ByLanguage["es"] != 3 || meta.Dataset.ByLanguage["en"] != 1 ||
		meta.Dataset.ByCategory[CategoryHechosDirectos] != 1 ||
		meta.Dataset.ByCategory[CategoryDecisiones] != 1 ||
		meta.Dataset.ByCategory[CategoryKB] != 2 ||
		meta.Dataset.CrossLingual != 1 || meta.Dataset.OutOfCorpus != 1 {
		t.Fatalf("metadata dataset counts = %+v", meta.Dataset)
	}
	if len(meta.Systems) != 3 || meta.Systems[0] != SystemA || meta.Systems[1] != SystemB || meta.Systems[2] != SystemC {
		t.Fatalf("metadata systems = %v, want [A B C]", meta.Systems)
	}
	if meta.Retrieval.TopK != 10 || meta.Retrieval.ContextTokens != 800 {
		t.Fatalf("metadata retrieval config = %+v, want top_k 10 context_tokens 800", meta.Retrieval)
	}
	if meta.RuntimeSeconds < 0 {
		t.Fatalf("runtime_seconds = %v", meta.RuntimeSeconds)
	}
	if len(report.Systems) != 3 {
		t.Fatalf("systems count = %d, want 3", len(report.Systems))
	}

	a := report.Systems[SystemA].Overall
	if a.Cases != 4 || a.RankingCases != 3 || a.OutOfCorpusCases != 1 {
		t.Fatalf("A counts = %+v", a)
	}
	if a.RecallAt1 != 0 || a.RecallAt3 != 0 || a.RecallAt10 != 0 || a.MRR != 0 || a.NDCGAt10 != 0 || a.Leaks != 0 ||
		a.LatencyMsP50 != 0 || a.LatencyMsP95 != 0 || a.ContextTokensMean != 0 || a.ContextTokensP50 != 0 {
		t.Fatalf("A overall metrics = %+v, want zeros", a)
	}

	b := report.Systems[SystemB]
	if b.Overall.Cases != 4 || b.Overall.RankingCases != 3 || b.Overall.OutOfCorpusCases != 1 {
		t.Fatalf("B counts = %+v", b.Overall)
	}
	if b.Overall.Leaks != 0 || report.Systems[SystemC].Overall.Leaks != 0 {
		t.Fatalf("leaks B=%d C=%d, want 0", b.Overall.Leaks, report.Systems[SystemC].Overall.Leaks)
	}
	if b.Overall.RecallAt10 <= 0 || b.Overall.NDCGAt10 <= 0 || b.Overall.RecallAt1 > b.Overall.RecallAt3 || b.Overall.RecallAt3 > b.Overall.RecallAt10 {
		t.Fatalf("B ranking metrics = recall %.3f ndcg %.3f, want positive", b.Overall.RecallAt10, b.Overall.NDCGAt10)
	}
	if b.Overall.ContextTokensMean <= 0 {
		t.Fatalf("B context mean = %v, want > 0", b.Overall.ContextTokensMean)
	}
	kbB, ok := b.ByCategory[CategoryKB]
	if !ok || kbB.Cases != 2 || kbB.RankingCases != 1 || kbB.OutOfCorpusCases != 1 {
		t.Fatalf("B by_category kb = %+v, ok=%t", kbB, ok)
	}
	if kbB.RecallAt10 != 1 {
		t.Fatalf("B kb recall = %v, want 1 (out-of-corpus excluded)", kbB.RecallAt10)
	}
	if _, ok := b.ByLanguage["es"]; !ok {
		t.Fatalf("B by_language missing es: %+v", b.ByLanguage)
	}
	if _, ok := b.ByLanguage["en"]; !ok {
		t.Fatalf("B by_language missing en: %+v", b.ByLanguage)
	}
	if b.CrossLingual.Cases != 1 || b.CrossLingual.RankingCases != 1 {
		t.Fatalf("B cross_lingual = %+v, want 1 case", b.CrossLingual)
	}

	c := report.Systems[SystemC]
	if c.Overall.Cases != 4 || c.Overall.RankingCases != 3 || c.Overall.OutOfCorpusCases != 1 {
		t.Fatalf("C counts = %+v", c.Overall)
	}
	if c.Overall.RecallAt10 <= 0 || c.Overall.Leaks != 0 || c.Overall.ContextTokensMean <= 0 {
		t.Fatalf("C overall metrics = %+v, want recall/context > 0 and leaks 0", c.Overall)
	}
	if c.Overall.RecallAt10 < b.Overall.RecallAt10 {
		t.Fatalf("C recall %.3f < B recall %.3f, unexpected with fixture", c.Overall.RecallAt10, b.Overall.RecallAt10)
	}

	outDir := filepath.Join(t.TempDir(), "reports")
	written, err := WriteReports(report, outDir, "fixture-report", []string{"json", "md"})
	if err != nil {
		t.Fatalf("WriteReports: %v", err)
	}
	if len(written) != 2 {
		t.Fatalf("written files = %v, want 2", written)
	}
	jsonReport, err := os.ReadFile(filepath.Join(outDir, "fixture-report.json"))
	if err != nil {
		t.Fatalf("read json report: %v", err)
	}
	var decoded Report
	if err := json.Unmarshal(jsonReport, &decoded); err != nil {
		t.Fatalf("decode json report: %v", err)
	}
	if decoded.Systems[SystemC].Overall.Cases != 4 {
		t.Fatalf("decoded report C cases = %d, want 4", decoded.Systems[SystemC].Overall.Cases)
	}
	mdBytes, err := os.ReadFile(filepath.Join(outDir, "fixture-report.md"))
	if err != nil {
		t.Fatalf("read md report: %v", err)
	}
	md := string(mdBytes)
	for _, want := range []string{
		"# OpenLore V1 evals — retrieval-only",
		"Isolation leaks (must be 0): A=0, B=0, C=0.",
		"## Overall",
		"## B vs C by category",
		"| hechos_directos |",
		"| kb |",
		"## B vs C by language",
		"| en |",
		"| es |",
		"## Cross-lingual (B vs C)",
		"`fake-embedder` (dim 8",
		"## Per-system language x category",
		"### System C",
		"| cross-lingual | decisiones |",
		"top_k=10, context_tokens=800",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestRunnerSystemBNeverLoadsModel(t *testing.T) {
	path := writeDataset(t, fixtureDataset(t))
	loaderCalls := 0
	report, err := Run(context.Background(), Config{
		CasesPath: path,
		Systems:   []string{SystemB},
		LoadEmbedder: func(ctx context.Context, cacheDir string) (featureembeddings.Embedder, error) {
			loaderCalls++
			return nil, errors.New("model loader must not be called for system B")
		},
	})
	if err != nil {
		t.Fatalf("Run(B only): %v", err)
	}
	if loaderCalls != 0 {
		t.Fatalf("embedder loader calls = %d, want 0", loaderCalls)
	}
	if len(report.Systems) != 1 {
		t.Fatalf("systems in report = %d, want 1", len(report.Systems))
	}
	if _, ok := report.Systems[SystemB]; !ok {
		t.Fatalf("report missing system B: %+v", report.Systems)
	}
	if _, ok := report.Systems[SystemC]; ok {
		t.Fatal("report unexpectedly contains system C")
	}
	defaultModel := modelregistry.Default()
	if report.Metadata.Model.Name != defaultModel.ID || report.Metadata.Model.Dim != defaultModel.Dim || report.Metadata.Model.File != "" {
		t.Fatalf("metadata model without C = %+v, want default name/dim and empty file", report.Metadata.Model)
	}
	if report.Systems[SystemB].Overall.Leaks != 0 || report.Systems[SystemB].Overall.RecallAt10 <= 0 {
		t.Fatalf("B overall = %+v, want leaks 0 and recall > 0", report.Systems[SystemB].Overall)
	}
}

func TestRunnerSystemANeverLoadsModelOrStores(t *testing.T) {
	path := writeDataset(t, fixtureDataset(t))
	loaderCalls := 0
	report, err := Run(context.Background(), Config{
		CasesPath: path,
		Systems:   []string{SystemA},
		LoadEmbedder: func(ctx context.Context, cacheDir string) (featureembeddings.Embedder, error) {
			loaderCalls++
			return nil, errors.New("must not load")
		},
	})
	if err != nil {
		t.Fatalf("Run(A only): %v", err)
	}
	if loaderCalls != 0 {
		t.Fatalf("embedder loader calls = %d, want 0", loaderCalls)
	}
	a := report.Systems[SystemA].Overall
	if a.Cases != 4 || a.RankingCases != 3 || a.OutOfCorpusCases != 1 || a.Leaks != 0 || a.RecallAt10 != 0 {
		t.Fatalf("A overall = %+v", a)
	}
}

func TestRunnerMissingHeadingAndRefErrors(t *testing.T) {
	cases := fixtureDataset(t)
	badHeading := cases[2]
	badHeading.ID = "fixture-missing-heading"
	badHeading.ExpectedIDs = []string{"d1#Deploy > Missing"}
	path := writeDataset(t, []Case{badHeading})
	loaderCalls := 0
	_, err := Run(context.Background(), Config{
		CasesPath: path,
		Systems:   []string{SystemB},
		LoadEmbedder: func(ctx context.Context, cacheDir string) (featureembeddings.Embedder, error) {
			loaderCalls++
			return nil, errors.New("must not load")
		},
	})
	if err == nil {
		t.Fatal("Run(missing heading) error = nil")
	}
	for _, want := range []string{"fixture-missing-heading", "expected ref", "Deploy > Missing", "heading"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing heading error = %q, want substring %q", err.Error(), want)
		}
	}
	if loaderCalls != 0 {
		t.Fatalf("loader calls = %d, want 0", loaderCalls)
	}

	missingRef := cases[0]
	missingRef.ID = "fixture-missing-ref"
	missingRef.ExpectedIDs = []string{"nope"}
	path = writeDataset(t, []Case{missingRef})
	_, err = Run(context.Background(), Config{CasesPath: path, Systems: []string{SystemB}})
	if err == nil {
		t.Fatal("Run(missing expected ref) error = nil")
	}
	for _, want := range []string{"fixture-missing-ref", "expected_ids", "nope", "not found in seed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing ref error = %q, want substring %q", err.Error(), want)
		}
	}
}

func TestRunnerConfigValidation(t *testing.T) {
	path := writeDataset(t, fixtureDataset(t))
	if _, err := Run(context.Background(), Config{CasesPath: "", Systems: []string{SystemB}}); err == nil {
		t.Fatal("Run(empty cases path) error = nil")
	}
	if _, err := Run(context.Background(), Config{CasesPath: path, Systems: []string{"D"}}); err == nil || !strings.Contains(err.Error(), "unknown system") {
		t.Fatalf("Run(unknown system) error = %v", err)
	}
	if _, err := Run(context.Background(), Config{CasesPath: path, Systems: []string{SystemB, SystemB}}); err == nil || !strings.Contains(err.Error(), "duplicate system") {
		t.Fatalf("Run(duplicate system) error = %v", err)
	}
	if _, err := Run(context.Background(), Config{CasesPath: path, Systems: []string{SystemC}}); err == nil || !strings.Contains(err.Error(), "no embedder loader") {
		t.Fatalf("Run(C without loader) error = %v", err)
	}
}
