package v3

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

type manifestFile struct {
	Set    string `json:"set"`
	Path   string `json:"path"`
	Cases  int    `json:"cases"`
	SHA256 string `json:"sha256"`
}

type manifestDoc struct {
	Dataset string         `json:"dataset"`
	Version string         `json:"version"`
	Files   []manifestFile `json:"files"`
}

type seedRecord struct {
	Ref           string            `json:"ref"`
	Type          string            `json:"type"`
	Content       string            `json:"content"`
	Kind          string            `json:"kind"`
	Source        string            `json:"source"`
	Title         string            `json:"title"`
	Tags          map[string]string `json:"tags"`
	ValidFrom     string            `json:"valid_from"`
	ValidUntil    string            `json:"valid_until"`
	SupersedesRef string            `json:"supersedes_ref"`
	Status        string            `json:"status"`
}

type seedSet struct {
	Main      []seedRecord `json:"main"`
	Forbidden []seedRecord `json:"forbidden"`
}

type caseDoc struct {
	ID                   string            `json:"id"`
	Origin               string            `json:"origin"`
	Category             string            `json:"category"`
	Set                  string            `json:"set"`
	Lang                 string            `json:"lang"`
	QueryLang            string            `json:"query_lang"`
	EvidenceLang         string            `json:"evidence_lang"`
	Target               string            `json:"target"`
	Query                string            `json:"query"`
	Tags                 map[string]string `json:"tags"`
	AsOf                 string            `json:"as_of"`
	Seed                 seedSet           `json:"seed"`
	ExpectedIDs          []string          `json:"expected_ids"`
	ForbiddenIDs         []string          `json:"forbidden_ids"`
	ForbidRefs           []string          `json:"forbid_refs"`
	ExpectEmpty          bool              `json:"expect_empty"`
	OutOfCorpus          bool              `json:"out_of_corpus"`
	ChainRef             string            `json:"chain_ref"`
	ExpectChain          []string          `json:"expect_chain"`
	ExpectContextLineage bool              `json:"expect_context_lineage"`
	ExpectedFail         bool              `json:"expected_fail"`
	ExpectedFailReason   string            `json:"expected_fail_reason"`
	Difficulty           string            `json:"difficulty"`
}

var categories = map[string]bool{
	"hechos_directos": true, "detalles_exactos": true, "decisiones": true,
	"temporal_contradiccion": true, "continuidad": true, "procedencia": true,
	"aislamiento": true, "kb": true,
}

var setCounts = map[string]int{
	"retrieval-core": 45, "temporal": 40, "updates-lineage": 40,
	"isolation-scope": 35, "efficiency-context": 20,
}

var difficulties = map[string]bool{"easy": true, "medium": true, "hard": true}

func baseRef(ref string) (string, string, bool, bool) {
	if strings.TrimSpace(ref) == "" {
		return "", "", false, false
	}
	parts := strings.Split(ref, "#")
	if len(parts) > 2 {
		return "", "", false, false
	}
	base := parts[0]
	if base == "" || strings.ContainsAny(base, " \t\r\n") {
		return "", "", false, false
	}
	if len(parts) == 2 {
		if strings.TrimSpace(parts[1]) == "" || parts[1] != strings.TrimSpace(parts[1]) {
			return "", "", false, false
		}
		return base, parts[1], true, true
	}
	return base, "", false, true
}

func parseTime(raw string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil || t.IsZero() {
		return time.Time{}, false
	}
	return t.UTC(), true
}

func documentHasHeading(content, ref string) bool {
	heading := ref[strings.Index(ref, "#")+1:]
	// Heading paths can be nested ("Parent > Child"); the leaf appears as an ATX heading.
	leaf := heading
	if i := strings.LastIndex(heading, ">"); i >= 0 {
		leaf = strings.TrimSpace(heading[i+1:])
	}
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		if strings.HasPrefix(trimmed, "#") {
			text := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			if text == leaf {
				return true
			}
		}
	}
	return false
}

func declaredChain(records []seedRecord, chainRef string) ([]string, bool) {
	byRef := make(map[string]seedRecord, len(records))
	for _, r := range records {
		byRef[r.Ref] = r
	}
	current, ok := byRef[chainRef]
	if !ok {
		return nil, false
	}
	chain := []string{}
	seen := map[string]bool{chainRef: true}
	for current.SupersedesRef != "" {
		next, ok := byRef[current.SupersedesRef]
		if !ok || seen[next.Ref] {
			return nil, false
		}
		seen[next.Ref] = true
		chain = append([]string{next.Ref}, chain...)
		current = next
	}
	return chain, true
}

func validateRecord(t *testing.T, where string, rec seedRecord, sources map[string]string) {
	if _, _, _, ok := baseRef(rec.Ref); !ok || strings.Contains(rec.Ref, "#") {
		t.Errorf("%s: invalid ref %q", where, rec.Ref)
	}
	if strings.TrimSpace(rec.Content) == "" {
		t.Errorf("%s: empty content", where)
	}
	if rec.Type != "memory" && rec.Type != "event" && rec.Type != "document" {
		t.Errorf("%s: bad type %q", where, rec.Type)
	}
	if rec.Type == "memory" && strings.TrimSpace(rec.Kind) == "" {
		t.Errorf("%s: memory requires kind", where)
	}
	if rec.Type == "event" && rec.Kind != "" {
		t.Errorf("%s: event must not set kind", where)
	}
	if rec.Type == "document" {
		if strings.TrimSpace(rec.Source) == "" || rec.Kind != "" {
			t.Errorf("%s: document requires source and no kind", where)
		}
		if prev, dup := sources[rec.Source]; dup {
			t.Errorf("%s: duplicate document source %q with %q", where, rec.Source, prev)
		}
		sources[rec.Source] = rec.Ref
	}
	if rec.ValidFrom != "" && rec.Type != "memory" {
		t.Errorf("%s: non-memory must not set valid_from", where)
	}
	if rec.ValidUntil != "" && rec.Type != "memory" {
		t.Errorf("%s: non-memory must not set valid_until", where)
	}
	if rec.SupersedesRef != "" && rec.Type != "memory" {
		t.Errorf("%s: non-memory must not set supersedes_ref", where)
	}
	if rec.Status != "" {
		if rec.Type != "memory" {
			t.Errorf("%s: non-memory must not set status", where)
		}
		switch rec.Status {
		case "active", "superseded", "retracted", "expired":
		default:
			t.Errorf("%s: invalid status %q", where, rec.Status)
		}
	}
	fromOK, untilOK := true, true
	var from, until time.Time
	if rec.ValidFrom != "" {
		from, fromOK = parseTime(rec.ValidFrom)
		if !fromOK {
			t.Errorf("%s: bad valid_from %q", where, rec.ValidFrom)
		}
	}
	if rec.ValidUntil != "" {
		until, untilOK = parseTime(rec.ValidUntil)
		if !untilOK {
			t.Errorf("%s: bad valid_until %q", where, rec.ValidUntil)
		}
	}
	if rec.ValidFrom != "" && rec.ValidUntil != "" && fromOK && untilOK && !from.Before(until) {
		t.Errorf("%s: valid_from must be before valid_until", where)
	}
}

func TestV3DatasetInvariants(t *testing.T) {
	rawManifest, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest manifestDoc
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest.Dataset != "evals" || manifest.Version != "v3" {
		t.Fatalf("manifest header = %+v, want dataset=evals version=v3", manifest)
	}
	if len(manifest.Files) != len(setCounts) {
		t.Fatalf("manifest files = %d, want %d", len(manifest.Files), len(setCounts))
	}

	total := 0
	expectEmptyTotal := 0
	outOfCorpusTotal := 0
	langs := map[string]int{}
	cats := map[string]int{}
	difficultyCounts := map[string]int{}
	seenIDs := map[string]bool{}
	seenFiles := map[string]bool{}

	for _, mf := range manifest.Files {
		if want, ok := setCounts[mf.Set]; !ok || want != mf.Cases {
			t.Errorf("manifest file %q set=%q cases=%d, want %d", mf.Path, mf.Set, mf.Cases, setCounts[mf.Set])
		}
		if seenFiles[mf.Path] {
			t.Errorf("duplicate manifest path %q", mf.Path)
		}
		seenFiles[mf.Path] = true
		raw, err := os.ReadFile(mf.Path)
		if err != nil {
			t.Fatalf("read %s: %v", mf.Path, err)
		}
		sum := sha256.Sum256(raw)
		if got := hex.EncodeToString(sum[:]); got != mf.SHA256 {
			t.Errorf("manifest sha256 for %s = %s, want %s", mf.Path, mf.SHA256, got)
		}
		scanner := bufio.NewScanner(bytes.NewReader(raw))
		scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
		fileCases := 0
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var c caseDoc
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				t.Fatalf("%s: decode line: %v", mf.Path, err)
			}
			fileCases++
			total++
			if seenIDs[c.ID] {
				t.Errorf("duplicate case id %q", c.ID)
			}
			seenIDs[c.ID] = true
			if c.Set != mf.Set {
				t.Errorf("case %q set=%q, want %q", c.ID, c.Set, mf.Set)
			}
			if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Query) == "" {
				t.Errorf("case %q missing id/query", c.ID)
			}
			if c.Origin != "" && c.Origin != "own" && c.Origin != "beauty" {
				t.Errorf("case %q bad origin %q", c.ID, c.Origin)
			}
			if !categories[c.Category] {
				t.Errorf("case %q bad category %q", c.ID, c.Category)
			}
			if c.Lang != "es" && c.Lang != "en" {
				t.Errorf("case %q bad lang %q", c.ID, c.Lang)
			}
			if (c.QueryLang == "") != (c.EvidenceLang == "") || (c.QueryLang != "" && c.QueryLang == c.EvidenceLang) {
				t.Errorf("case %q invalid cross-lingual pair %q/%q", c.ID, c.QueryLang, c.EvidenceLang)
			}
			if c.Target != "memory" && c.Target != "kb" {
				t.Errorf("case %q bad target %q", c.ID, c.Target)
			}
			if c.Difficulty != "" && !difficulties[c.Difficulty] {
				t.Errorf("case %q bad difficulty %q", c.ID, c.Difficulty)
			}
			difficultyCounts[c.Difficulty]++
			langs[c.Lang]++
			cats[c.Category]++
			if c.ExpectEmpty {
				expectEmptyTotal++
			}
			if c.OutOfCorpus {
				outOfCorpusTotal++
			}
			if c.AsOf != "" {
				if _, ok := parseTime(c.AsOf); !ok {
					t.Errorf("case %q bad as_of %q", c.ID, c.AsOf)
				}
				if c.Target != "memory" {
					t.Errorf("case %q as_of requires memory target", c.ID)
				}
			}
			if len(c.Seed.Main) == 0 || len(c.Seed.Forbidden) == 0 {
				t.Errorf("case %q empty seed bank", c.ID)
			}
			mainRefs := map[string]seedRecord{}
			mainSources := map[string]string{}
			for i, rec := range c.Seed.Main {
				if _, dup := mainRefs[rec.Ref]; dup {
					t.Errorf("case %q duplicate main ref %q", c.ID, rec.Ref)
				}
				validateRecord(t, c.ID+" main["+string(rune('0'+i%10))+"]", rec, mainSources)
				mainRefs[rec.Ref] = rec
			}
			forbRefs := map[string]seedRecord{}
			forbSources := map[string]string{}
			for _, rec := range c.Seed.Forbidden {
				if _, dup := forbRefs[rec.Ref]; dup {
					t.Errorf("case %q duplicate forbidden ref %q", c.ID, rec.Ref)
				}
				validateRecord(t, c.ID+" forbidden", rec, forbSources)
				forbRefs[rec.Ref] = rec
			}
			for _, rec := range c.Seed.Main {
				if rec.SupersedesRef != "" {
					target, ok := mainRefs[rec.SupersedesRef]
					if !ok || target.Type != "memory" {
						t.Errorf("case %q ref %q supersedes_ref %q unresolved", c.ID, rec.Ref, rec.SupersedesRef)
					}
				}
			}
			if c.OutOfCorpus && c.ExpectEmpty {
				t.Errorf("case %q out_of_corpus and expect_empty are exclusive", c.ID)
			}
			if c.OutOfCorpus || c.ExpectEmpty {
				if len(c.ExpectedIDs) != 0 {
					t.Errorf("case %q negative must have empty expected_ids", c.ID)
				}
			} else if len(c.ExpectedIDs) == 0 {
				t.Errorf("case %q ranking case requires expected_ids", c.ID)
			}
			expectedBases := map[string]bool{}
			for _, ref := range c.ExpectedIDs {
				base, _, hasHeading, ok := baseRef(ref)
				if !ok {
					t.Errorf("case %q bad expected ref %q", c.ID, ref)
					continue
				}
				rec, exists := mainRefs[base]
				if !exists {
					t.Errorf("case %q expected ref %q base not in seed.main", c.ID, ref)
					continue
				}
				if hasHeading && rec.Type != "document" {
					t.Errorf("case %q expected heading ref on non-document %q", c.ID, ref)
				}
				if hasHeading && !documentHasHeading(rec.Content, ref) {
					t.Errorf("case %q expected heading ref %q not found in document", c.ID, ref)
				}
				expectedBases[base] = true
				if strings.Contains(strings.ToLower(c.Query), strings.ToLower(rec.Content)) {
					t.Errorf("case %q query leaks expected answer content for %q", c.ID, ref)
				}
			}
			if len(c.ForbiddenIDs) == 0 {
				t.Errorf("case %q requires non-empty forbidden_ids", c.ID)
			}
			for _, ref := range c.ForbiddenIDs {
				base, _, hasHeading, ok := baseRef(ref)
				if !ok {
					t.Errorf("case %q bad forbidden ref %q", c.ID, ref)
					continue
				}
				rec, exists := forbRefs[base]
				if !exists {
					t.Errorf("case %q forbidden ref %q base not in seed.forbidden", c.ID, ref)
				} else if hasHeading && rec.Type != "document" {
					t.Errorf("case %q forbidden heading ref on non-document %q", c.ID, ref)
				}
			}
			for _, ref := range c.ForbidRefs {
				base, _, hasHeading, ok := baseRef(ref)
				if !ok || hasHeading {
					t.Errorf("case %q bad forbid_refs ref %q", c.ID, ref)
					continue
				}
				rec, exists := mainRefs[base]
				if !exists || rec.Type != "memory" {
					t.Errorf("case %q forbid_refs ref %q must resolve to memory in seed.main", c.ID, ref)
				}
				if expectedBases[base] {
					t.Errorf("case %q forbid_refs %q overlaps expected_ids", c.ID, ref)
				}
			}
			if c.ChainRef != "" || len(c.ExpectChain) > 0 {
				if c.ChainRef == "" || len(c.ExpectChain) == 0 {
					t.Errorf("case %q chain_ref/expect_chain must be provided together", c.ID)
				} else {
					base, _, hasHeading, ok := baseRef(c.ChainRef)
					if !ok || hasHeading {
						t.Errorf("case %q bad chain_ref %q", c.ID, c.ChainRef)
					} else if rec, exists := mainRefs[base]; !exists || rec.Type != "memory" {
						t.Errorf("case %q chain_ref %q must be a memory", c.ID, c.ChainRef)
					} else if declared, ok := declaredChain(c.Seed.Main, base); !ok || strings.Join(declared, "\x00") != strings.Join(c.ExpectChain, "\x00") {
						t.Errorf("case %q expect_chain %v does not match declared chain %v", c.ID, c.ExpectChain, declared)
					}
				}
			}
			if c.ExpectContextLineage && c.ChainRef == "" {
				t.Errorf("case %q expect_context_lineage requires chain_ref", c.ID)
			}
			if c.ExpectedFail && strings.TrimSpace(c.ExpectedFailReason) == "" {
				t.Errorf("case %q expected_fail requires reason", c.ID)
			}
			if c.Category == "kb" && c.Target != "kb" {
				t.Errorf("case %q kb category must target kb", c.ID)
			}
			if c.Target == "kb" && c.Category != "kb" {
				t.Errorf("case %q kb target must use kb category", c.ID)
			}
			if c.ExpectEmpty || c.OutOfCorpus {
				continue
			}
			// Candidate pool requirement for ranking cases.
			if c.Target == "memory" {
				pool := 0
				for _, rec := range c.Seed.Main {
					if rec.Type != "memory" {
						continue
					}
					ok := true
					for k, v := range c.Tags {
						if rec.Tags == nil || rec.Tags[k] != v {
							ok = false
							break
						}
					}
					if ok {
						pool++
					}
				}
				if pool < 40 {
					t.Errorf("case %q memory candidate pool after tags = %d, want >= 40", c.ID, pool)
				}
			} else {
				pool := 0
				for _, rec := range c.Seed.Main {
					if rec.Type != "document" {
						continue
					}
					ok := true
					for k, v := range c.Tags {
						if rec.Tags == nil || rec.Tags[k] != v {
							ok = false
							break
						}
					}
					if ok {
						for _, line := range strings.Split(rec.Content, "\n") {
							if strings.HasPrefix(line, "## ") {
								pool++
							}
						}
					}
				}
				if pool < 40 {
					t.Errorf("case %q kb candidate pool after tags = %d, want >= 40", c.ID, pool)
				}
			}
		}
		if err := scanner.Err(); err != nil {
			t.Fatalf("%s: scan: %v", mf.Path, err)
		}
		if fileCases != mf.Cases {
			t.Errorf("%s cases = %d, manifest says %d", mf.Path, fileCases, mf.Cases)
		}
	}
	if total != 180 {
		t.Errorf("total cases = %d, want 180", total)
	}
	for lang := range map[string]bool{"es": true, "en": true} {
		if langs[lang] == 0 {
			t.Errorf("language %q missing", lang)
		}
	}
	for cat := range categories {
		if cats[cat] == 0 {
			t.Errorf("category %q missing", cat)
		}
	}
	minExpectEmpty := (180*15 + 99) / 100
	if expectEmptyTotal < minExpectEmpty {
		t.Errorf("expect_empty cases = %d, want >= %d (15%%)", expectEmptyTotal, minExpectEmpty)
	}
	if outOfCorpusTotal == 0 {
		t.Errorf("out_of_corpus cases missing")
	}
	if difficultyCounts[""] != 0 {
		t.Errorf("cases without optional difficulty: %d", difficultyCounts[""])
	}
}
