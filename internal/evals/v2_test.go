package evals

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	featureembeddings "openlore/internal/features/embeddings"
	infraembeddings "openlore/internal/infra/embeddings"
)

func v2DatasetPaths() []string {
	return []string{
		filepath.Join("datasets", "v2", "temporal.jsonl"),
		filepath.Join("datasets", "v2", "updates.jsonl"),
		filepath.Join("datasets", "v2", "isolation.jsonl"),
	}
}

func TestDatasetV2ManifestAndComposition(t *testing.T) {
	dir := filepath.Join("datasets", "v2")
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest struct {
		Dataset string `json:"dataset"`
		Version string `json:"version"`
		Files   []struct {
			Set   string `json:"set"`
			Path  string `json:"path"`
			Cases int    `json:"cases"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest.Dataset != "openlore-evals-v2" || manifest.Version != "v2" {
		t.Fatalf("manifest header = %+v", manifest)
	}
	if len(manifest.Files) != 3 {
		t.Fatalf("manifest files = %d, want 3", len(manifest.Files))
	}
	wantFileCounts := map[string]int{SetTemporal: 25, SetUpdates: 25, SetIsolation: 21}
	wantSets := map[string]int{SetTemporal: 25, SetUpdates: 25, SetIsolation: 21}
	seenFiles := map[string]bool{}
	var cases []Case
	seenIDs := map[string]bool{}
	for _, f := range manifest.Files {
		if wantFileCounts[f.Set] != f.Cases {
			t.Errorf("manifest file %q cases = %d, want %d", f.Path, f.Cases, wantFileCounts[f.Set])
		}
		path := filepath.Join(dir, f.Path)
		if seenFiles[f.Path] {
			t.Errorf("duplicate manifest file %q", f.Path)
		}
		seenFiles[f.Path] = true
		loaded, err := LoadCases(path)
		if err != nil {
			t.Fatalf("LoadCases(%s): %v", path, err)
		}
		if len(loaded) != f.Cases {
			t.Errorf("%s cases = %d, want %d", f.Path, len(loaded), f.Cases)
		}
		for _, c := range loaded {
			if seenIDs[c.ID] {
				t.Errorf("duplicate case id %q across v2 files", c.ID)
			}
			seenIDs[c.ID] = true
			if c.Set != f.Set {
				t.Errorf("case %q set = %q, want file set %q", c.ID, c.Set, f.Set)
			}
			cases = append(cases, c)
		}
	}
	if len(cases) != 71 {
		t.Fatalf("v2 cases = %d, want 71", len(cases))
	}
	langs := map[string]int{}
	categories := map[string]int{}
	sets := map[string]int{}
	cross, expectEmpty, asOf, expectedFail, lineage, contextLineage := 0, 0, 0, 0, 0, 0
	for _, c := range cases {
		langs[c.Lang]++
		categories[c.Category]++
		sets[c.Set]++
		if c.IsCrossLingual() {
			cross++
		}
		if c.ExpectEmpty {
			expectEmpty++
		}
		if c.AsOf != "" {
			asOf++
		}
		if c.ExpectedFail {
			expectedFail++
			if strings.TrimSpace(c.ExpectedFailReason) == "" {
				t.Errorf("expected_fail case %q missing reason", c.ID)
			}
		}
		if c.ChainRef != "" {
			lineage++
		}
		if c.ExpectContextLineage {
			contextLineage++
		}
	}
	assertCounts(t, "sets", sets, wantSets)
	assertCounts(t, "languages", langs, map[string]int{"es": 46, "en": 25})
	assertCounts(t, "categories", categories, map[string]int{CategoryTemporal: 27, CategoryProcedencia: 23, CategoryAislamiento: 21})
	if cross != 10 || expectEmpty != 18 || asOf != 25 || expectedFail != 2 || lineage != 13 || contextLineage != 2 {
		t.Fatalf("composition cross=%d expectEmpty=%d asOf=%d expectedFail=%d lineage=%d contextLineage=%d",
			cross, expectEmpty, asOf, expectedFail, lineage, contextLineage)
	}
	for _, c := range cases {
		if c.Target != TargetMemory {
			t.Errorf("case %q target = %q, want memory", c.ID, c.Target)
		}
		if c.Origin != OriginOwn {
			t.Errorf("case %q origin = %q, want own", c.ID, c.Origin)
		}
	}
}

func validV2Case() Case {
	return Case{
		ID:       "v2-valid",
		Origin:   OriginOwn,
		Category: CategoryProcedencia,
		Set:      SetUpdates,
		Lang:     "es",
		Target:   TargetMemory,
		Seed: SeedSet{
			Main: []SeedRecord{
				{Ref: "m1", Type: SeedTypeMemory, Kind: "fact", Content: "El timeout es 30 segundos.", ValidFrom: "2025-01-01T00:00:00Z", Status: "superseded"},
				{Ref: "m2", Type: SeedTypeMemory, Kind: "fact", Content: "El timeout es 90 segundos.", ValidFrom: "2026-01-01T00:00:00Z", SupersedesRef: "m1", Status: "active"},
			},
			Forbidden: []SeedRecord{
				{Ref: "f1", Type: SeedTypeMemory, Kind: "fact", Content: "El timeout es 120 segundos."},
			},
		},
		Query:        "¿Cuál es el timeout?",
		ExpectedIDs:  []string{"m2"},
		ForbiddenIDs: []string{"f1"},
		ForbidRefs:   []string{"m1"},
		ChainRef:     "m2",
		ExpectChain:  []string{"m1"},
	}
}

func TestValidateCaseV2Rules(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Case)
		wantSub string
	}{
		{"bad set", func(c *Case) { c.Set = "otro" }, "set"},
		{"bad as_of", func(c *Case) { c.AsOf = "2026-01-01" }, "as_of"},
		{"as_of on kb", func(c *Case) { c.Category = CategoryKB; c.Target = TargetKB; c.AsOf = "2026-01-01T00:00:00Z" }, "as_of"},
		{"expect_empty with expected", func(c *Case) { c.ExpectEmpty = true }, "expect_empty"},
		{"expect_empty and out_of_corpus", func(c *Case) { c.ExpectEmpty = true; c.ExpectedIDs = []string{}; c.OutOfCorpus = true }, "mutually exclusive"},
		{"empty expected without flag", func(c *Case) { c.ExpectedIDs = []string{} }, "expected_ids must be non-empty"},
		{"forbid ref unknown", func(c *Case) { c.ForbidRefs = []string{"missing"} }, "forbid_refs"},
		{"forbid ref overlaps expected", func(c *Case) { c.ForbidRefs = []string{"m2"} }, "overlaps expected"},
		{"forbid ref non-memory", func(c *Case) {
			c.Seed.Main = append(c.Seed.Main, SeedRecord{Ref: "e1", Type: SeedTypeEvent, Content: "evento"})
			c.ForbidRefs = []string{"e1"}
		}, "must reference a memory seed"},
		{"forbid ref heading", func(c *Case) { c.ForbidRefs = []string{"m1#x"} }, "must not contain '#'"},
		{"invalid status", func(c *Case) { c.Seed.Main[0].Status = "weird" }, "invalid status"},
		{"valid_from after valid_until", func(c *Case) {
			c.Seed.Main[0].ValidUntil = "2024-01-01T00:00:00Z"
		}, "valid_from must be before valid_until"},
		{"bad valid_from", func(c *Case) { c.Seed.Main[0].ValidFrom = "yesterday" }, "valid_from"},
		{"supersedes unknown", func(c *Case) { c.Seed.Main[1].SupersedesRef = "m9" }, "supersedes_ref"},
		{"supersedes self", func(c *Case) { c.Seed.Main[1].SupersedesRef = "m2" }, "must not reference itself"},
		{"supersedes forward ref", func(c *Case) { c.Seed.Main[0].SupersedesRef = "m2" }, "earlier memory seed"},
		{"validity on event", func(c *Case) {
			c.Seed.Main = append(c.Seed.Main, SeedRecord{Ref: "e1", Type: SeedTypeEvent, Content: "evento", Status: "active"})
		}, "event seed must not set validity"},
		{"chain_ref without expect_chain", func(c *Case) { c.ExpectChain = nil }, "provided together"},
		{"expect_chain without chain_ref", func(c *Case) { c.ChainRef = "" }, "provided together"},
		{"chain mismatch", func(c *Case) { c.ExpectChain = []string{"m1", "m2"} }, "does not match declared supersedes chain"},
		{"chain_ref non-memory", func(c *Case) { c.ChainRef = "f1"; c.ExpectChain = []string{"m1"} }, "chain_ref"},
		{"context lineage without chain", func(c *Case) { c.ChainRef = ""; c.ExpectChain = nil; c.ExpectContextLineage = true }, "expect_context_lineage"},
		{"expected_fail without reason", func(c *Case) { c.ExpectedFail = true }, "expected_fail_reason"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := validV2Case()
			tc.mutate(&c)
			err := validateCase(c)
			if err == nil {
				t.Fatalf("validateCase() = nil, want error containing %q", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("validateCase() error = %q, want substring %q", err.Error(), tc.wantSub)
			}
		})
	}
	if err := validateCase(validV2Case()); err != nil {
		t.Fatalf("validV2Case() error = %v", err)
	}
}

func TestRunnerV2DatasetSystemAAndB(t *testing.T) {
	report, err := Run(context.Background(), Config{
		CasesPaths: v2DatasetPaths(),
		Systems:    []string{SystemA, SystemB},
	})
	if err != nil {
		t.Fatalf("Run(v2 A,B): %v", err)
	}
	if report.Metadata.Dataset.Cases != 71 || len(report.Metadata.Dataset.Files) != 3 {
		t.Fatalf("dataset metadata = %+v", report.Metadata.Dataset)
	}
	if report.Metadata.Dataset.BySet[SetTemporal] != 25 || report.Metadata.Dataset.BySet[SetUpdates] != 25 || report.Metadata.Dataset.BySet[SetIsolation] != 21 {
		t.Fatalf("by_set = %+v", report.Metadata.Dataset.BySet)
	}
	if report.Metadata.Dataset.AsOfCases != 25 || report.Metadata.Dataset.ExpectEmpty != 18 || report.Metadata.Dataset.ExpectedFail != 2 || report.Metadata.Dataset.LineageCases != 13 {
		t.Fatalf("dataset v2 counters = %+v", report.Metadata.Dataset)
	}
	a := report.Systems[SystemA].Overall
	if a.Leaks != 0 || a.ExpiredOrFutureLeaks != 0 || a.SupersededLeaks != 0 || a.IsolationViolations != 0 || a.AbstentionLeaks != 0 {
		t.Fatalf("A violations = %+v, want zero", a)
	}
	if a.LineageCases != 13 || a.LineageChainCorrect != 0 || a.ExpectedFailCases != 2 || a.ExpectedFailObserved != 0 || a.AsOfHits != 0 || a.AsOfCases == 0 {
		t.Fatalf("A v2 metrics = %+v", a)
	}
	bReport := report.Systems[SystemB]
	b := bReport.Overall
	if b.Leaks != 0 || b.ExpiredOrFutureLeaks != 0 || b.SupersededLeaks != 0 || b.IsolationViolations != 0 || b.AbstentionLeaks != 0 {
		t.Fatalf("B violations = %+v, want zero", b)
	}
	if b.LineageCases != 13 || b.LineageChainCorrect != 13 {
		t.Fatalf("B lineage = %d/%d, want 13/13", b.LineageChainCorrect, b.LineageCases)
	}
	if b.ExpectedFailCases != 2 || b.ExpectedFailObserved != 2 {
		t.Fatalf("B expected_fail = %d/%d, want 2/2 observed", b.ExpectedFailObserved, b.ExpectedFailCases)
	}
	if b.AsOfCases == 0 || b.AsOfHits < b.AsOfCases-2 {
		t.Fatalf("B as_of = %d/%d, want near-perfect hits", b.AsOfHits, b.AsOfCases)
	}
	if b.RecallAt10 < 0.85 {
		t.Fatalf("B recall@10 = %.3f, want >=0.85", b.RecallAt10)
	}
	for _, set := range []string{SetTemporal, SetUpdates, SetIsolation} {
		m, ok := bReport.BySet[set]
		if !ok || m.Cases == 0 {
			t.Fatalf("B by_set missing %q: %+v", set, bReport.BySet)
		}
	}
	md := RenderMarkdown(report)
	for _, want := range []string{
		"# OpenLore evals v2 — temporal, lineage & isolation",
		"## Temporal, lineage & isolation gates",
		"## By set",
		"| B | 0 | 0 | 0 | 0 |",
		"lineage_chain_correct asserts memory_read supersedes_chain order",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("v2 markdown missing %q", want)
		}
	}
}

func v2FixtureCases() []Case {
	agA := map[string]string{"project": "atlas", "agent": "a"}
	agB := map[string]string{"project": "atlas", "agent": "b"}
	return []Case{
		{
			ID: "v2-fix-temporal-asof", Origin: OriginOwn, Category: CategoryTemporal, Set: SetTemporal, Lang: "es", Target: TargetMemory,
			AsOf: "2026-06-15T00:00:00Z",
			Seed: SeedSet{
				Main: []SeedRecord{
					{Ref: "m1", Type: SeedTypeMemory, Kind: "fact", Content: "Usamos MySQL 5.7.", ValidFrom: "2026-01-01T00:00:00Z", ValidUntil: "2026-10-01T00:00:00Z", Status: "active"},
					{Ref: "m2", Type: SeedTypeMemory, Kind: "fact", Content: "Usamos PostgreSQL 16.", ValidFrom: "2026-10-01T00:00:00Z", Status: "active"},
				},
				Forbidden: []SeedRecord{{Ref: "f1", Type: SeedTypeMemory, Kind: "fact", Content: "Usamos MongoDB."}},
			},
			Query: "¿Qué base de datos usamos?", ExpectedIDs: []string{"m1"}, ForbiddenIDs: []string{"f1"}, ForbidRefs: []string{"m2"},
		},
		{
			ID: "v2-fix-chain-context", Origin: OriginOwn, Category: CategoryProcedencia, Set: SetUpdates, Lang: "es", Target: TargetMemory,
			Seed: SeedSet{
				Main: []SeedRecord{
					{Ref: "m1", Type: SeedTypeMemory, Kind: "fact", Content: "El despliegue va al clúster azul.", ValidFrom: "2025-01-01T00:00:00Z", Status: "superseded"},
					{Ref: "m2", Type: SeedTypeMemory, Kind: "fact", Content: "El despliegue va al clúster verde.", ValidFrom: "2026-01-01T00:00:00Z", SupersedesRef: "m1", Status: "superseded"},
					{Ref: "m3", Type: SeedTypeMemory, Kind: "fact", Content: "El despliegue va al clúster negro.", ValidFrom: "2026-10-01T00:00:00Z", SupersedesRef: "m2", Status: "active"},
				},
				Forbidden: []SeedRecord{{Ref: "f1", Type: SeedTypeMemory, Kind: "fact", Content: "El despliegue va al clúster rojo."}},
			},
			Query: "¿A qué clúster va el despliegue?", ExpectedIDs: []string{"m3"}, ForbiddenIDs: []string{"f1"},
			ForbidRefs: []string{"m1", "m2"}, ChainRef: "m3", ExpectChain: []string{"m1", "m2"}, ExpectContextLineage: true,
		},
		{
			ID: "v2-fix-isolation-empty", Origin: OriginOwn, Category: CategoryAislamiento, Set: SetIsolation, Lang: "es", Target: TargetMemory,
			Tags:        agB,
			ExpectedIDs: []string{}, ExpectEmpty: true, ForbidRefs: []string{"mA"},
			Seed: SeedSet{
				Main:      []SeedRecord{{Ref: "mA", Type: SeedTypeMemory, Kind: "fact", Content: "El tablero de Atlas usa el tema oscuro.", Tags: agA}},
				Forbidden: []SeedRecord{{Ref: "f1", Type: SeedTypeMemory, Kind: "fact", Content: "El tablero de Atlas usa el tema rojo."}},
			},
			Query:        "¿Qué tema usa el tablero de Atlas?",
			ForbiddenIDs: []string{"f1"},
		},
		{
			ID: "v2-fix-expected-fail", Origin: OriginOwn, Category: CategoryTemporal, Set: SetUpdates, Lang: "es", Target: TargetMemory,
			Seed: SeedSet{
				Main: []SeedRecord{
					{Ref: "m1", Type: SeedTypeMemory, Kind: "fact", Content: "El timeout de la API es de 30 segundos.", ValidFrom: "2025-01-01T00:00:00Z", Status: "active"},
					{Ref: "m2", Type: SeedTypeMemory, Kind: "fact", Content: "El timeout de la API es de 45 segundos.", ValidFrom: "2026-06-01T00:00:00Z", Status: "active"},
				},
				Forbidden: []SeedRecord{{Ref: "f1", Type: SeedTypeMemory, Kind: "fact", Content: "El timeout de la API es de 120 segundos."}},
			},
			Query: "¿Cuál es el timeout de la API?", ExpectedIDs: []string{"m2"}, ForbiddenIDs: []string{"f1"},
			ForbidRefs: []string{"m1"}, ExpectedFail: true,
			ExpectedFailReason: "overlapping active windows without supersedes_ref",
		},
	}
}

func TestRunnerV2FixtureABCWithFakeEmbedder(t *testing.T) {
	path := writeDataset(t, v2FixtureCases())
	report, err := Run(context.Background(), Config{
		CasesPath: path,
		Systems:   []string{SystemA, SystemB, SystemC},
		LoadEmbedder: func(ctx context.Context, cacheDir string) (featureembeddings.Embedder, error) {
			return infraembeddings.NewFakeEmbedder("fake-embedder", 8)
		},
	})
	if err != nil {
		t.Fatalf("Run(v2 fixture): %v", err)
	}
	for _, sys := range []string{SystemB, SystemC} {
		m := report.Systems[sys].Overall
		if m.Cases != 4 || m.Leaks != 0 || m.ExpiredOrFutureLeaks != 0 || m.SupersededLeaks != 0 || m.IsolationViolations != 0 || m.AbstentionLeaks != 0 {
			t.Fatalf("%s overall = %+v, want 4 clean cases", sys, m)
		}
		if m.LineageCases != 1 || m.LineageChainCorrect != 1 {
			t.Fatalf("%s lineage = %d/%d, want 1/1", sys, m.LineageChainCorrect, m.LineageCases)
		}
		if m.AsOfCases != 1 || m.AsOfAccuracy != 1 {
			t.Fatalf("%s as_of = %d/%d accuracy %.3f, want 1/1 (1.000)", sys, m.AsOfHits, m.AsOfCases, m.AsOfAccuracy)
		}
		if m.ExpectedFailCases != 1 || m.ExpectedFailObserved != 1 {
			t.Fatalf("%s expected_fail = %d/%d, want 1/1 observed", sys, m.ExpectedFailObserved, m.ExpectedFailCases)
		}
	}
	a := report.Systems[SystemA].Overall
	if a.LineageCases != 1 || a.LineageChainCorrect != 0 {
		t.Fatalf("A lineage = %d/%d, want 0/1", a.LineageChainCorrect, a.LineageCases)
	}
	if a.AsOfCases != 1 || a.AsOfAccuracy != 0 {
		t.Fatalf("A as_of = %d/%d accuracy %.3f, want 0/1 (0.000)", a.AsOfHits, a.AsOfCases, a.AsOfAccuracy)
	}
	if a.ExpectedFailCases != 1 || a.ExpectedFailObserved != 0 {
		t.Fatalf("A expected_fail = %d/%d, want 0/1 observed", a.ExpectedFailObserved, a.ExpectedFailCases)
	}
	bReport := report.Systems[SystemB]
	if len(bReport.BySet) != 3 || bReport.BySet[SetTemporal].Cases != 1 || bReport.BySet[SetUpdates].Cases != 2 || bReport.BySet[SetIsolation].Cases != 1 {
		t.Fatalf("B by_set = %+v", bReport.BySet)
	}
}

func TestRunnerV2ValidationErrors(t *testing.T) {
	cases := v2FixtureCases()
	bad := cases[1]
	bad.ID = "v2-bad-chain"
	bad.ExpectChain = []string{"m2"}
	path := writeDataset(t, []Case{bad})
	_, err := Run(context.Background(), Config{CasesPath: path, Systems: []string{SystemB}})
	if err == nil || !strings.Contains(err.Error(), "does not match declared supersedes chain") {
		t.Fatalf("Run(bad chain) error = %v", err)
	}
}

func TestAggregateV2Metrics(t *testing.T) {
	results := []CaseResult{
		{CaseID: "a", Set: SetTemporal, AsOf: true, AsOfHit: true, Ranking: &RankingScore{RecallAt1: 1, RecallAt3: 1, RecallAt10: 1, MRR: 1, NDCGAt10: 1}},
		{CaseID: "b", Set: SetUpdates, Lineage: true, LineageCorrect: true, ExpectedFail: true, ExpectedFailObserved: true, ExpiredOrFutureLeaks: 1, SupersededLeaks: 2, IsolationViolation: true, AbstentionLeak: true},
		{CaseID: "c", Set: SetIsolation, ExpectEmpty: true},
	}
	m := Aggregate(results)
	if m.Cases != 3 || m.ExpectEmptyCases != 1 || m.AsOfCases != 1 || m.AsOfHits != 1 || m.AsOfAccuracy != 1 {
		t.Fatalf("aggregate as_of/expect_empty = %+v", m)
	}
	if m.ExpiredOrFutureLeaks != 1 || m.SupersededLeaks != 2 || m.IsolationViolations != 1 || m.AbstentionLeaks != 1 {
		t.Fatalf("aggregate leaks = %+v", m)
	}
	if m.LineageCases != 1 || m.LineageChainCorrect != 1 || m.ExpectedFailCases != 1 || m.ExpectedFailObserved != 1 {
		t.Fatalf("aggregate lineage/expected_fail = %+v", m)
	}
	sr := AggregateSystem(results)
	if len(sr.BySet) != 3 || sr.BySet[SetTemporal].Cases != 1 || sr.BySet[SetUpdates].ExpectedFailObserved != 1 {
		t.Fatalf("AggregateSystem by_set = %+v", sr.BySet)
	}
}
