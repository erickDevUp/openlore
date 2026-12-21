package evals

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"openlore/internal/features/knowledge"
)

func TestDatasetV1ValidatesAndCounts(t *testing.T) {
	path := filepath.Join("..", "..", "evals", "datasets", "v1", "cases.jsonl")
	cases, err := LoadCases(path)
	if err != nil {
		t.Fatalf("LoadCases(%s): %v", path, err)
	}
	if len(cases) != 70 {
		t.Fatalf("cases = %d, want 70", len(cases))
	}
	origins := map[string]int{}
	langs := map[string]int{}
	categories := map[string]int{}
	targets := map[string]int{}
	cross, outOfCorpus := 0, 0
	for _, c := range cases {
		origins[c.Origin]++
		langs[c.Lang]++
		categories[c.Category]++
		targets[c.Target]++
		if c.IsCrossLingual() {
			cross++
		}
		if c.OutOfCorpus {
			outOfCorpus++
			if len(c.ExpectedIDs) != 0 {
				t.Errorf("case %q: out_of_corpus with expected_ids %v", c.ID, c.ExpectedIDs)
			}
		} else if len(c.ExpectedIDs) == 0 {
			t.Errorf("case %q: expected_ids must be non-empty", c.ID)
		}
		if len(c.ForbiddenIDs) == 0 {
			t.Errorf("case %q: forbidden_ids must be non-empty", c.ID)
		}
		if c.IsCrossLingual() && c.QueryLang == c.EvidenceLang {
			t.Errorf("case %q: query_lang equals evidence_lang %q", c.ID, c.QueryLang)
		}
	}
	wantOrigins := map[string]int{OriginOwn: 50, OriginBeauty: 20}
	wantLangs := map[string]int{"es": 48, "en": 22}
	wantCategories := map[string]int{
		CategoryHechosDirectos:  8,
		CategoryDetallesExactos: 8,
		CategoryDecisiones:      7,
		CategoryTemporal:        6,
		CategoryContinuidad:     6,
		CategoryProcedencia:     5,
		CategoryAislamiento:     5,
		CategoryKB:              25,
	}
	wantTargets := map[string]int{TargetMemory: 44, TargetKB: 26}
	assertCounts(t, "origins", origins, wantOrigins)
	assertCounts(t, "langs", langs, wantLangs)
	assertCounts(t, "categories", categories, wantCategories)
	assertCounts(t, "targets", targets, wantTargets)
	if cross != 15 {
		t.Fatalf("cross-lingual cases = %d, want 15", cross)
	}
	if outOfCorpus != 4 {
		t.Fatalf("out-of-corpus cases = %d, want 4", outOfCorpus)
	}
	for _, category := range Categories {
		if categories[category] == 0 {
			t.Errorf("category %q has no cases", category)
		}
	}
}

func TestDatasetV1ExpectedDocRefsResolveToChunks(t *testing.T) {
	path := filepath.Join("..", "..", "evals", "datasets", "v1", "cases.jsonl")
	cases, err := LoadCases(path)
	if err != nil {
		t.Fatalf("LoadCases: %v", err)
	}
	for _, c := range cases {
		main := map[string]SeedRecord{}
		for _, rec := range c.Seed.Main {
			main[rec.Ref] = rec
		}
		for ref, rec := range main {
			if rec.Type != SeedTypeDocument {
				continue
			}
			if len(knowledge.ChunkContent(rec.Source, rec.Content)) == 0 {
				t.Errorf("case %q seed %q: document has no chunks", c.ID, ref)
			}
		}
		for _, ref := range c.ExpectedIDs {
			base, heading, hasHeading, err := splitRef(ref)
			if err != nil {
				t.Fatalf("case %q expected ref %q: %v", c.ID, ref, err)
			}
			if !hasHeading {
				continue
			}
			rec := main[base]
			if rec.Type != SeedTypeDocument {
				t.Fatalf("case %q expected ref %q: base type %q is not document", c.ID, ref, rec.Type)
			}
			chunks := knowledge.ChunkContent(rec.Source, rec.Content)
			found := false
			for _, ch := range chunks {
				if ch.HeadingPath == heading {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("case %q expected ref %q: heading %q not found in chunks of %q", c.ID, ref, heading, rec.Source)
			}
		}
	}
}

func TestBeautyDatasetHasCopiedDocsAttribution(t *testing.T) {
	root := filepath.Join("..", "..", "evals", "datasets", "beauty-kb")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", root, err)
	}
	mdCount := 0
	hasAttribution := false
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasSuffix(entry.Name(), ".md") {
			mdCount++
		}
		if entry.Name() == "ATTRIBUTION.md" {
			hasAttribution = true
			data, err := os.ReadFile(filepath.Join(root, entry.Name()))
			if err != nil {
				t.Fatalf("read attribution: %v", err)
			}
			if !strings.Contains(string(data), "beauty-chat-agent") {
				t.Errorf("ATTRIBUTION.md does not mention beauty-chat-agent")
			}
		}
	}
	if mdCount != 11 { // 10 Beauty docs + ATTRIBUTION.md
		t.Fatalf("markdown files in beauty-kb = %d, want 11", mdCount)
	}
	if !hasAttribution {
		t.Fatal("ATTRIBUTION.md missing")
	}
}

func assertCounts(t *testing.T, name string, got, want map[string]int) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s map length = %d (%v), want %d (%v)", name, len(got), got, len(want), want)
	}
	for key, wantN := range want {
		if got[key] != wantN {
			t.Errorf("%s[%q] = %d, want %d", name, key, got[key], wantN)
		}
	}
}

func validCase() Case {
	return Case{
		ID:       "case-1",
		Origin:   OriginOwn,
		Category: CategoryHechosDirectos,
		Lang:     "es",
		Target:   TargetMemory,
		Seed: SeedSet{
			Main: []SeedRecord{
				{Ref: "m1", Type: SeedTypeMemory, Kind: "fact", Content: "El proyecto usa PostgreSQL."},
			},
			Forbidden: []SeedRecord{
				{Ref: "f1", Type: SeedTypeMemory, Kind: "fact", Content: "Otro banco usa MongoDB."},
			},
		},
		Query:        "¿Qué usa el proyecto?",
		ExpectedIDs:  []string{"m1"},
		ForbiddenIDs: []string{"f1"},
	}
}

func TestValidateCaseRejectsInvalidCases(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Case)
		wantSub string
	}{
		{"empty id", func(c *Case) { c.ID = " " }, "id must be non-empty"},
		{"bad origin", func(c *Case) { c.Origin = "other" }, "origin"},
		{"bad category", func(c *Case) { c.Category = "otro" }, "category"},
		{"empty lang", func(c *Case) { c.Lang = "" }, "lang must be non-empty"},
		{"query_lang only", func(c *Case) { c.QueryLang = "es" }, "provided together"},
		{"evidence_lang only", func(c *Case) { c.EvidenceLang = "en" }, "provided together"},
		{"same cross langs", func(c *Case) { c.QueryLang, c.EvidenceLang = "es", "es" }, "must differ"},
		{"bad target", func(c *Case) { c.Target = "http" }, "target"},
		{"empty query", func(c *Case) { c.Query = "   " }, "query must be non-empty"},
		{"empty main seed", func(c *Case) { c.Seed.Main = nil }, "seed.main must not be empty"},
		{"empty forbidden seed", func(c *Case) { c.Seed.Forbidden = nil }, "seed.forbidden must not be empty"},
		{"bad seed type", func(c *Case) { c.Seed.Main[0].Type = "table" }, "type"},
		{"memory missing kind", func(c *Case) { c.Seed.Main[0].Kind = "" }, "memory seed requires non-empty kind"},
		{"event with kind", func(c *Case) {
			c.Seed.Main = []SeedRecord{{Ref: "e1", Type: SeedTypeEvent, Kind: "fact", Content: "Evento."}}
			c.ExpectedIDs = []string{"e1"}
		}, "event seed must not set kind"},
		{"event seed valid", func(c *Case) {
			c.Seed.Main = []SeedRecord{{Ref: "e1", Type: SeedTypeEvent, Content: "Evento."}}
			c.ExpectedIDs = []string{"e1"}
		}, ""},
		{"document missing source", func(c *Case) {
			c.Seed.Main = []SeedRecord{{Ref: "d1", Type: SeedTypeDocument, Content: "# Doc\nTexto."}}
			c.ExpectedIDs = []string{"d1"}
		}, "document seed requires non-empty source"},
		{"duplicate seed ref", func(c *Case) {
			c.Seed.Main = append(c.Seed.Main, SeedRecord{Ref: "m1", Type: SeedTypeEvent, Content: "Otro."})
		}, "duplicate ref"},
		{"duplicate document source", func(c *Case) {
			c.Seed.Main = []SeedRecord{
				{Ref: "d1", Type: SeedTypeDocument, Source: "a.md", Content: "# A\nUno."},
				{Ref: "d2", Type: SeedTypeDocument, Source: "a.md", Content: "# B\nDos."},
			}
			c.ExpectedIDs = []string{"d1"}
		}, "duplicate document source"},
		{"bad expected ref", func(c *Case) { c.ExpectedIDs = []string{"missing"} }, "not found in seed"},
		{"duplicate expected ref", func(c *Case) { c.ExpectedIDs = []string{"m1", "m1"} }, "duplicate ref"},
		{"expected heading on memory", func(c *Case) { c.ExpectedIDs = []string{"m1#Heading"} }, "only document refs"},
		{"empty expected without flag", func(c *Case) { c.ExpectedIDs = nil }, "expected_ids must be non-empty"},
		{"out_of_corpus with expected", func(c *Case) { c.OutOfCorpus = true }, "must have empty expected_ids"},
		{"out_of_corpus valid", func(c *Case) { c.OutOfCorpus = true; c.ExpectedIDs = []string{} }, ""},
		{"missing forbidden ref", func(c *Case) { c.ForbiddenIDs = []string{"missing"} }, "forbidden_ids ref"},
		{"empty forbidden ids", func(c *Case) { c.ForbiddenIDs = nil }, "forbidden_ids must be non-empty"},
		{"duplicate forbidden ref", func(c *Case) { c.ForbiddenIDs = []string{"f1", "f1"} }, "duplicate ref"},
		{"invalid tag", func(c *Case) { c.Tags = map[string]string{" ": "x"} }, "tag"},
		{"empty contains", func(c *Case) { c.Contains = []string{" "} }, "contains"},
		{"empty equals", func(c *Case) { c.Equals = []string{""} }, "equals"},
		{"multiple hash", func(c *Case) {
			c.Seed.Main = []SeedRecord{{Ref: "d1", Type: SeedTypeDocument, Source: "a.md", Content: "# A\nTexto."}}
			c.ExpectedIDs = []string{"d1#A#B"}
		}, "more than one '#'"},
		{"empty heading", func(c *Case) {
			c.Seed.Main = []SeedRecord{{Ref: "d1", Type: SeedTypeDocument, Source: "a.md", Content: "# A\nTexto."}}
			c.ExpectedIDs = []string{"d1# "}
		}, "heading"},
		{"bad seed ref whitespace", func(c *Case) {
			c.Seed.Main = []SeedRecord{{Ref: "m 1", Type: SeedTypeMemory, Kind: "fact", Content: "Dato."}}
			c.ExpectedIDs = []string{"m 1"}
		}, "invalid base ref"},
		{"cross-lingual valid", func(c *Case) { c.QueryLang, c.EvidenceLang = "es", "en" }, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := validCase()
			tc.mutate(&c)
			err := validateCase(c)
			if tc.wantSub == "" {
				if err != nil {
					t.Fatalf("validateCase() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("validateCase() error = nil, want substring %q", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("validateCase() error = %q, want substring %q", err.Error(), tc.wantSub)
			}
		})
	}
}

func TestLoadCasesErrors(t *testing.T) {
	dir := t.TempDir()
	writeLines := func(name string, lines ...string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return path
	}
	c := validCase()
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	good := string(data)

	if got, err := LoadCases(writeLines("good.jsonl", good, "")); err != nil || len(got) != 1 {
		t.Fatalf("LoadCases(good) = %d cases, %v; want 1, nil", len(got), err)
	}
	if _, err := LoadCases(writeLines("dupe.jsonl", good, good)); err == nil || !strings.Contains(err.Error(), "duplicate id") {
		t.Fatalf("LoadCases(dupe) error = %v, want duplicate id", err)
	}
	if _, err := LoadCases(writeLines("malformed.jsonl", good, "{")); err == nil || !strings.Contains(err.Error(), "decode") {
		t.Fatalf("LoadCases(malformed) error = %v, want decode error", err)
	}
	if _, err := LoadCases(writeLines("empty.jsonl")); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("LoadCases(empty) error = %v, want empty error", err)
	}
	if _, err := LoadCases(filepath.Join(dir, "nope.jsonl")); err == nil {
		t.Fatal("LoadCases(missing file) error = nil")
	}
	invalid := validCase()
	invalid.Category = "otro"
	badData, _ := json.Marshal(invalid)
	if _, err := LoadCases(writeLines("bad.jsonl", good, string(badData))); err == nil ||
		!strings.Contains(err.Error(), "line 2") || !strings.Contains(err.Error(), "category") {
		t.Fatalf("LoadCases(bad) error = %v, want line 2 category error", err)
	}
}

func TestDatasetV11CompositionAndPools(t *testing.T) {
	v1Path := filepath.Join("..", "..", "evals", "datasets", "v1", "cases.jsonl")
	v11Path := filepath.Join("..", "..", "evals", "datasets", "v1.1", "cases.jsonl")
	v1, err := LoadCases(v1Path)
	if err != nil {
		t.Fatalf("LoadCases(v1): %v", err)
	}
	v11, err := LoadCases(v11Path)
	if err != nil {
		t.Fatalf("LoadCases(v1.1): %v", err)
	}
	if len(v11) != 70 || len(v1) != len(v11) {
		t.Fatalf("v1.1 cases = %d (v1 %d), want 70", len(v11), len(v1))
	}
	for i := range v1 {
		a, b := v1[i], v11[i]
		if a.ID != b.ID || a.Origin != b.Origin || a.Category != b.Category ||
			a.Lang != b.Lang || a.QueryLang != b.QueryLang || a.EvidenceLang != b.EvidenceLang ||
			a.Target != b.Target || a.Query != b.Query || a.OutOfCorpus != b.OutOfCorpus {
			t.Fatalf("case %d metadata changed: v1=%+v v1.1=%+v", i, a, b)
		}
		if !reflect.DeepEqual(a.Tags, b.Tags) || !reflect.DeepEqual(a.ExpectedIDs, b.ExpectedIDs) ||
			!reflect.DeepEqual(a.ForbiddenIDs, b.ForbiddenIDs) || !reflect.DeepEqual(a.Contains, b.Contains) ||
			!reflect.DeepEqual(a.Equals, b.Equals) {
			t.Fatalf("case %q non-seed fields changed", a.ID)
		}
	}
	origins := map[string]int{}
	langs := map[string]int{}
	categories := map[string]int{}
	targets := map[string]int{}
	cross, outOfCorpus := 0, 0
	seenIDs := map[string]bool{}
	memoryRanking, kbRanking := 0, 0
	for _, c := range v11 {
		if seenIDs[c.ID] {
			t.Errorf("duplicate case id %q", c.ID)
		}
		seenIDs[c.ID] = true
		origins[c.Origin]++
		langs[c.Lang]++
		categories[c.Category]++
		targets[c.Target]++
		if c.IsCrossLingual() {
			cross++
		}
		if c.OutOfCorpus {
			outOfCorpus++
		}
		mainRefs := map[string]bool{}
		for _, rec := range c.Seed.Main {
			if mainRefs[rec.Ref] {
				t.Errorf("case %q duplicate main ref %q", c.ID, rec.Ref)
			}
			mainRefs[rec.Ref] = true
		}
		forbiddenRefs := map[string]bool{}
		for _, rec := range c.Seed.Forbidden {
			if forbiddenRefs[rec.Ref] {
				t.Errorf("case %q duplicate forbidden ref %q", c.ID, rec.Ref)
			}
			forbiddenRefs[rec.Ref] = true
		}
		for _, ref := range c.ExpectedIDs {
			base, _, _, err := splitRef(ref)
			if err != nil || !mainRefs[base] {
				t.Errorf("case %q expected ref %q does not resolve", c.ID, ref)
			}
		}
		for _, ref := range c.ForbiddenIDs {
			base, _, _, err := splitRef(ref)
			if err != nil || !forbiddenRefs[base] {
				t.Errorf("case %q forbidden ref %q does not resolve", c.ID, ref)
			}
		}
		if c.OutOfCorpus {
			continue
		}
		pool := 0
		switch c.Target {
		case TargetMemory:
			for _, rec := range c.Seed.Main {
				if rec.Type == SeedTypeMemory && seedMatchesFilter(rec, c.Tags) {
					pool++
				}
			}
			if pool < 11 {
				t.Errorf("case %q memory ranking pool = %d, want >= 11", c.ID, pool)
			}
			memoryRanking++
		case TargetKB:
			for _, rec := range c.Seed.Main {
				if rec.Type == SeedTypeDocument && seedMatchesFilter(rec, c.Tags) {
					pool += len(knowledge.ChunkContent(rec.Source, rec.Content))
				}
			}
			if pool <= 10 {
				t.Errorf("case %q KB ranking chunk pool = %d, want > 10", c.ID, pool)
			}
			kbRanking++
		}
	}
	wantOrigins := map[string]int{OriginOwn: 50, OriginBeauty: 20}
	wantLangs := map[string]int{"es": 48, "en": 22}
	wantCategories := map[string]int{
		CategoryHechosDirectos:  8,
		CategoryDetallesExactos: 8,
		CategoryDecisiones:      7,
		CategoryTemporal:        6,
		CategoryContinuidad:     6,
		CategoryProcedencia:     5,
		CategoryAislamiento:     5,
		CategoryKB:              25,
	}
	wantTargets := map[string]int{TargetMemory: 44, TargetKB: 26}
	assertCounts(t, "origins", origins, wantOrigins)
	assertCounts(t, "langs", langs, wantLangs)
	assertCounts(t, "categories", categories, wantCategories)
	assertCounts(t, "targets", targets, wantTargets)
	if cross != 15 || outOfCorpus != 4 {
		t.Fatalf("cross-lingual = %d, out-of-corpus = %d; want 15/4", cross, outOfCorpus)
	}
	if memoryRanking != 44 || kbRanking != 22 {
		t.Fatalf("ranking cases memory = %d, kb = %d; want 44/22", memoryRanking, kbRanking)
	}
}

func seedMatchesFilter(rec SeedRecord, filter map[string]string) bool {
	for k, want := range filter {
		if rec.Tags[k] != want {
			return false
		}
	}
	return true
}

func TestDatasetV11ExpectedHeadingsResolve(t *testing.T) {
	path := filepath.Join("..", "..", "evals", "datasets", "v1.1", "cases.jsonl")
	cases, err := LoadCases(path)
	if err != nil {
		t.Fatalf("LoadCases: %v", err)
	}
	for _, c := range cases {
		main := map[string]SeedRecord{}
		for _, rec := range c.Seed.Main {
			main[rec.Ref] = rec
		}
		for _, ref := range c.ExpectedIDs {
			base, heading, hasHeading, err := splitRef(ref)
			if err != nil {
				t.Fatalf("case %q expected ref %q: %v", c.ID, ref, err)
			}
			if !hasHeading {
				continue
			}
			rec := main[base]
			found := false
			for _, ch := range knowledge.ChunkContent(rec.Source, rec.Content) {
				if ch.HeadingPath == heading {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("case %q expected ref %q: heading %q not found", c.ID, ref, heading)
			}
		}
	}
}
