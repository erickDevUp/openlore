// Package evals implements the OpenLore V1 retrieval-only evaluation runner.
package evals

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"openlore/internal/features/banks"
	"openlore/internal/features/memory"
	"openlore/internal/features/tags"
)

const (
	CategoryHechosDirectos  = "hechos_directos"
	CategoryDetallesExactos = "detalles_exactos"
	CategoryDecisiones      = "decisiones"
	CategoryTemporal        = "temporal_contradiccion"
	CategoryContinuidad     = "continuidad"
	CategoryProcedencia     = "procedencia"
	CategoryAislamiento     = "aislamiento"
	CategoryKB              = "kb"
	SetRetrievalCore        = "retrieval-core"
	SetTemporal             = "temporal"
	SetUpdatesLineage       = "updates-lineage"
	SetIsolationScope       = "isolation-scope"
	SetEfficiencyContext    = "efficiency-context"
	// Legacy v2 set names remain valid for v2 datasets and reports.
	SetUpdates                = "updates"
	SetIsolation              = "isolation"
	TargetMemory              = "memory"
	TargetKB                  = "kb"
	DifficultyEasy            = "easy"
	DifficultyMedium          = "medium"
	DifficultyHard            = "hard"
	SeedTypeMemory            = "memory"
	SeedTypeEvent             = "event"
	SeedTypeDocument          = "document"
	OriginOwn                 = "own"
	OriginBeauty              = "beauty"
	TopK                      = banks.DefaultTopK
	defaultScannerBufferBytes = 16 * 1024 * 1024
)

// Categories is the fixed V1 category order used by reports.
var Categories = []string{
	CategoryHechosDirectos,
	CategoryDetallesExactos,
	CategoryDecisiones,
	CategoryTemporal,
	CategoryContinuidad,
	CategoryProcedencia,
	CategoryAislamiento,
	CategoryKB,
}

// Sets is the fixed v3 grouping order used by reports. Legacy v2 set names
// remain accepted by validation and are appended after this order.
var Sets = []string{SetRetrievalCore, SetTemporal, SetUpdatesLineage, SetIsolationScope, SetEfficiencyContext}

var legacySets = []string{SetUpdates, SetIsolation}

// Difficulties is the fixed v3 difficulty enum order.
var Difficulties = []string{DifficultyEasy, DifficultyMedium, DifficultyHard}

// Case is one measurable JSONL evaluation case.
type Case struct {
	ID           string            `json:"id"`
	Origin       string            `json:"origin,omitempty"`
	Category     string            `json:"category"`
	Lang         string            `json:"lang"`
	QueryLang    string            `json:"query_lang,omitempty"`
	EvidenceLang string            `json:"evidence_lang,omitempty"`
	Target       string            `json:"target"`
	Seed         SeedSet           `json:"seed"`
	Query        string            `json:"query"`
	Tags         map[string]string `json:"tags,omitempty"`
	ExpectedIDs  []string          `json:"expected_ids"`
	ForbiddenIDs []string          `json:"forbidden_ids"`
	Contains     []string          `json:"contains,omitempty"`
	Equals       []string          `json:"equals,omitempty"`
	OutOfCorpus  bool              `json:"out_of_corpus,omitempty"`
	// V2 additive fields: set grouping, historical query instant, and
	// structured expectations for validity, supersession, scope and abstention.
	// Difficulty is the only v3 additive case field (optional non-empty label).
	Difficulty           string   `json:"difficulty,omitempty"`
	Set                  string   `json:"set,omitempty"`
	AsOf                 string   `json:"as_of,omitempty"`
	ForbidRefs           []string `json:"forbid_refs,omitempty"`
	ExpectEmpty          bool     `json:"expect_empty,omitempty"`
	ChainRef             string   `json:"chain_ref,omitempty"`
	ExpectChain          []string `json:"expect_chain,omitempty"`
	ExpectContextLineage bool     `json:"expect_context_lineage,omitempty"`
	ExpectedFail         bool     `json:"expected_fail,omitempty"`
	ExpectedFailReason   string   `json:"expected_fail_reason,omitempty"`
}

// SeedSet holds the main records seeded into the case bank and the records
// seeded into the isolated forbidden bank.
type SeedSet struct {
	Main      []SeedRecord `json:"main"`
	Forbidden []SeedRecord `json:"forbidden"`
}

// SeedRecord is one record created through the public memory or KB service.
type SeedRecord struct {
	Ref     string            `json:"ref"`
	Type    string            `json:"type"`
	Content string            `json:"content"`
	Kind    string            `json:"kind,omitempty"`
	Source  string            `json:"source,omitempty"`
	Title   string            `json:"title,omitempty"`
	Tags    map[string]string `json:"tags,omitempty"`
	// V2 additive validity/provenance fields (memory seeds only).
	ValidFrom     string `json:"valid_from,omitempty"`
	ValidUntil    string `json:"valid_until,omitempty"`
	SupersedesRef string `json:"supersedes_ref,omitempty"`
	Status        string `json:"status,omitempty"`
}

// IsCrossLingual reports whether the case declares different query and
// evidence languages.
func (c Case) IsCrossLingual() bool {
	return c.QueryLang != "" && c.EvidenceLang != "" && c.QueryLang != c.EvidenceLang
}

// OriginValue returns the metadata origin key for a case.
func (c Case) OriginValue() string {
	if c.Origin == "" {
		return "unspecified"
	}
	return c.Origin
}

// LoadCases reads and validates a JSONL dataset.
func LoadCases(path string) ([]Case, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("evals: open cases %q: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), defaultScannerBufferBytes)
	var cases []Case
	seenIDs := map[string]int{}
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var c Case
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return nil, fmt.Errorf("evals: cases %q line %d: decode: %w", path, lineNo, err)
		}
		if err := validateCase(c); err != nil {
			return nil, fmt.Errorf("evals: cases %q line %d case %q: %w", path, lineNo, c.ID, err)
		}
		if prev, dup := seenIDs[c.ID]; dup {
			return nil, fmt.Errorf("evals: cases %q line %d case %q: duplicate id (first at line %d)", path, lineNo, c.ID, prev)
		}
		seenIDs[c.ID] = lineNo
		cases = append(cases, c)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("evals: read cases %q: %w", path, err)
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("evals: cases %q: dataset is empty", path)
	}
	return cases, nil
}

func validateCase(c Case) error {
	if strings.TrimSpace(c.ID) == "" {
		return errors.New("id must be non-empty")
	}
	if c.Origin != "" && c.Origin != OriginOwn && c.Origin != OriginBeauty {
		return fmt.Errorf("origin %q must be %q or %q", c.Origin, OriginOwn, OriginBeauty)
	}
	if !isCategory(c.Category) {
		return fmt.Errorf("category %q is not one of %v", c.Category, Categories)
	}
	if c.Set != "" && !isSet(c.Set) {
		return fmt.Errorf("set %q is not one of %v", c.Set, allSets())
	}
	if c.Difficulty != "" && !isDifficulty(c.Difficulty) {
		return fmt.Errorf("difficulty %q must be one of %v", c.Difficulty, Difficulties)
	}
	if strings.TrimSpace(c.Lang) == "" {
		return errors.New("lang must be non-empty")
	}
	if (c.QueryLang == "") != (c.EvidenceLang == "") {
		return errors.New("query_lang and evidence_lang must be provided together")
	}
	if c.QueryLang != "" && c.QueryLang == c.EvidenceLang {
		return fmt.Errorf("cross-lingual query_lang and evidence_lang must differ (both %q)", c.QueryLang)
	}
	if c.Target != TargetMemory && c.Target != TargetKB {
		return fmt.Errorf("target %q must be %q or %q", c.Target, TargetMemory, TargetKB)
	}
	if strings.TrimSpace(c.Query) == "" {
		return errors.New("query must be non-empty")
	}
	if c.AsOf != "" {
		if c.Target != TargetMemory {
			return errors.New("as_of is only supported for target memory")
		}
		t, err := time.Parse(time.RFC3339, c.AsOf)
		if err != nil || t.IsZero() {
			return fmt.Errorf("as_of %q must be a non-zero RFC3339 timestamp", c.AsOf)
		}
	}
	if len(c.Seed.Main) == 0 {
		return errors.New("seed.main must not be empty")
	}
	if len(c.Seed.Forbidden) == 0 {
		return errors.New("seed.forbidden must not be empty")
	}
	mainRefs, err := validateSeedBank("seed.main", c.Seed.Main)
	if err != nil {
		return err
	}
	forbidRefs, err := validateSeedBank("seed.forbidden", c.Seed.Forbidden)
	if err != nil {
		return err
	}
	if c.OutOfCorpus && c.ExpectEmpty {
		return errors.New("out_of_corpus and expect_empty are mutually exclusive")
	}
	if c.OutOfCorpus {
		if len(c.ExpectedIDs) != 0 {
			return errors.New("out_of_corpus case must have empty expected_ids")
		}
	} else if c.ExpectEmpty {
		if len(c.ExpectedIDs) != 0 {
			return errors.New("expect_empty case must have empty expected_ids")
		}
	} else if len(c.ExpectedIDs) == 0 {
		return errors.New("expected_ids must be non-empty unless out_of_corpus or expect_empty is true")
	}
	seenExpected := map[string]bool{}
	expectedBases := map[string]bool{}
	for _, ref := range c.ExpectedIDs {
		if seenExpected[ref] {
			return fmt.Errorf("expected_ids contains duplicate ref %q", ref)
		}
		seenExpected[ref] = true
		if err := validateRefAgainstBank(ref, mainRefs); err != nil {
			return fmt.Errorf("expected_ids ref %q: %w", ref, err)
		}
		if base, _, _, err := splitRef(ref); err == nil {
			expectedBases[base] = true
		}
	}
	if len(c.ForbiddenIDs) == 0 {
		return errors.New("forbidden_ids must be non-empty")
	}
	seenForbidden := map[string]bool{}
	for _, ref := range c.ForbiddenIDs {
		if seenForbidden[ref] {
			return fmt.Errorf("forbidden_ids contains duplicate ref %q", ref)
		}
		seenForbidden[ref] = true
		if err := validateRefAgainstBank(ref, forbidRefs); err != nil {
			return fmt.Errorf("forbidden_ids ref %q: %w", ref, err)
		}
	}
	seenForbidRef := map[string]bool{}
	for _, ref := range c.ForbidRefs {
		if seenForbidRef[ref] {
			return fmt.Errorf("forbid_refs contains duplicate ref %q", ref)
		}
		seenForbidRef[ref] = true
		base, _, hasHeading, err := splitRef(ref)
		if err != nil {
			return fmt.Errorf("forbid_refs ref %q: %w", ref, err)
		}
		if hasHeading {
			return fmt.Errorf("forbid_refs ref %q must not contain '#'", ref)
		}
		rec, ok := mainRefs[base]
		if !ok {
			return fmt.Errorf("forbid_refs ref %q: base ref %q not found in seed.main", ref, base)
		}
		if rec.Type != SeedTypeMemory {
			return fmt.Errorf("forbid_refs ref %q must reference a memory seed (type %q)", ref, rec.Type)
		}
		if expectedBases[base] {
			return fmt.Errorf("forbid_refs ref %q overlaps expected_ids", ref)
		}
	}
	if c.ChainRef != "" || len(c.ExpectChain) > 0 {
		if c.ChainRef == "" || len(c.ExpectChain) == 0 {
			return errors.New("chain_ref and expect_chain must be provided together and non-empty")
		}
		if c.Target != TargetMemory {
			return errors.New("chain_ref/expect_chain are only supported for target memory")
		}
		base, _, hasHeading, err := splitRef(c.ChainRef)
		if err != nil {
			return fmt.Errorf("chain_ref %q: %w", c.ChainRef, err)
		}
		if hasHeading {
			return fmt.Errorf("chain_ref %q must not contain '#'", c.ChainRef)
		}
		rec, ok := mainRefs[base]
		if !ok {
			return fmt.Errorf("chain_ref %q: base ref not found in seed.main", c.ChainRef)
		}
		if rec.Type != SeedTypeMemory {
			return fmt.Errorf("chain_ref %q must reference a memory seed (type %q)", c.ChainRef, rec.Type)
		}
		declared, err := declaredSupersedesChain(c.Seed.Main, base)
		if err != nil {
			return fmt.Errorf("chain_ref %q: %w", c.ChainRef, err)
		}
		seenChain := map[string]bool{}
		for _, ref := range c.ExpectChain {
			if seenChain[ref] {
				return fmt.Errorf("expect_chain contains duplicate ref %q", ref)
			}
			seenChain[ref] = true
			rbase, _, rheading, err := splitRef(ref)
			if err != nil {
				return fmt.Errorf("expect_chain ref %q: %w", ref, err)
			}
			if rheading {
				return fmt.Errorf("expect_chain ref %q must not contain '#'", ref)
			}
			rrec, ok := mainRefs[rbase]
			if !ok {
				return fmt.Errorf("expect_chain ref %q: base ref not found in seed.main", ref)
			}
			if rrec.Type != SeedTypeMemory {
				return fmt.Errorf("expect_chain ref %q must reference a memory seed (type %q)", ref, rrec.Type)
			}
		}
		if strings.Join(c.ExpectChain, "\x00") != strings.Join(declared, "\x00") {
			return fmt.Errorf("expect_chain %v does not match declared supersedes chain %v for ref %q", c.ExpectChain, declared, c.ChainRef)
		}
	}
	if c.ExpectContextLineage && c.ChainRef == "" {
		return errors.New("expect_context_lineage requires chain_ref and expect_chain")
	}
	if c.ExpectedFail && strings.TrimSpace(c.ExpectedFailReason) == "" {
		return errors.New("expected_fail requires a non-empty expected_fail_reason")
	}
	if err := validateTags("tags", c.Tags); err != nil {
		return err
	}
	for _, s := range c.Contains {
		if strings.TrimSpace(s) == "" {
			return errors.New("contains entries must be non-empty")
		}
	}
	for _, s := range c.Equals {
		if strings.TrimSpace(s) == "" {
			return errors.New("equals entries must be non-empty")
		}
	}
	return nil
}

func isSet(set string) bool {
	for _, s := range allSets() {
		if s == set {
			return true
		}
	}
	return false
}

func allSets() []string {
	out := make([]string, 0, len(Sets)+len(legacySets))
	out = append(out, Sets...)
	out = append(out, legacySets...)
	return out
}

func isDifficulty(difficulty string) bool {
	for _, d := range Difficulties {
		if d == difficulty {
			return true
		}
	}
	return false
}

// declaredSupersedesChain returns the ancestor refs of chainRef reached through
// supersedes_ref links, oldest to newest (excluding chainRef itself).
func declaredSupersedesChain(records []SeedRecord, chainRef string) ([]string, error) {
	byRef := make(map[string]SeedRecord, len(records))
	for _, rec := range records {
		byRef[rec.Ref] = rec
	}
	chain := make([]string, 0)
	seen := map[string]bool{chainRef: true}
	current := byRef[chainRef]
	for current.SupersedesRef != "" {
		next, ok := byRef[current.SupersedesRef]
		if !ok {
			return nil, fmt.Errorf("supersedes_ref %q not found", current.SupersedesRef)
		}
		if seen[next.Ref] {
			return nil, fmt.Errorf("supersedes_ref cycle at %q", next.Ref)
		}
		seen[next.Ref] = true
		chain = append(chain, next.Ref)
		current = next
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain, nil
}
func isCategory(category string) bool {
	for _, c := range Categories {
		if c == category {
			return true
		}
	}
	return false
}

func validateSeedBank(name string, records []SeedRecord) (map[string]SeedRecord, error) {
	refs := make(map[string]SeedRecord, len(records))
	sources := make(map[string]string)
	for i, rec := range records {
		where := fmt.Sprintf("%s[%d]", name, i)
		base, _, hasHeading, err := splitRef(rec.Ref)
		if err != nil {
			return nil, fmt.Errorf("%s ref: %w", where, err)
		}
		if hasHeading {
			return nil, fmt.Errorf("%s ref %q must not contain '#'", where, rec.Ref)
		}
		if _, dup := refs[base]; dup {
			return nil, fmt.Errorf("%s duplicate ref %q", name, base)
		}
		if strings.TrimSpace(rec.Content) == "" {
			return nil, fmt.Errorf("%s ref %q: content must be non-empty", where, rec.Ref)
		}
		if err := validateTags(fmt.Sprintf("%s ref %q tags", where, rec.Ref), rec.Tags); err != nil {
			return nil, err
		}
		hasValidity := rec.ValidFrom != "" || rec.ValidUntil != "" || rec.SupersedesRef != "" || rec.Status != ""
		switch rec.Type {
		case SeedTypeMemory:
			if strings.TrimSpace(rec.Kind) == "" {
				return nil, fmt.Errorf("%s ref %q: memory seed requires non-empty kind", where, rec.Ref)
			}
			if rec.ValidFrom != "" {
				if _, err := parseSeedTime(rec.ValidFrom); err != nil {
					return nil, fmt.Errorf("%s ref %q: valid_from %q: %w", where, rec.Ref, rec.ValidFrom, err)
				}
			}
			if rec.ValidUntil != "" {
				if _, err := parseSeedTime(rec.ValidUntil); err != nil {
					return nil, fmt.Errorf("%s ref %q: valid_until %q: %w", where, rec.Ref, rec.ValidUntil, err)
				}
			}
			if rec.ValidFrom != "" && rec.ValidUntil != "" {
				from, _ := parseSeedTime(rec.ValidFrom)
				until, _ := parseSeedTime(rec.ValidUntil)
				if !from.Before(until) {
					return nil, fmt.Errorf("%s ref %q: valid_from must be before valid_until", where, rec.Ref)
				}
			}
			if rec.Status != "" && !memory.ValidStatus(rec.Status) {
				return nil, fmt.Errorf("%s ref %q: invalid status %q", where, rec.Ref, rec.Status)
			}
			if rec.SupersedesRef != "" {
				sbase, _, sheading, err := splitRef(rec.SupersedesRef)
				if err != nil {
					return nil, fmt.Errorf("%s ref %q: supersedes_ref %q: %w", where, rec.Ref, rec.SupersedesRef, err)
				}
				if sheading {
					return nil, fmt.Errorf("%s ref %q: supersedes_ref %q must not contain '#'", where, rec.Ref, rec.SupersedesRef)
				}
				if sbase == base {
					return nil, fmt.Errorf("%s ref %q: supersedes_ref must not reference itself", where, rec.Ref)
				}
				target, ok := refs[sbase]
				if !ok {
					return nil, fmt.Errorf("%s ref %q: supersedes_ref %q must reference an earlier memory seed in %s", where, rec.Ref, rec.SupersedesRef, name)
				}
				if target.Type != SeedTypeMemory {
					return nil, fmt.Errorf("%s ref %q: supersedes_ref %q must reference a memory seed (type %q)", where, rec.Ref, rec.SupersedesRef, target.Type)
				}
			}
		case SeedTypeEvent:
			if rec.Kind != "" {
				return nil, fmt.Errorf("%s ref %q: event seed must not set kind", where, rec.Ref)
			}
			if hasValidity {
				return nil, fmt.Errorf("%s ref %q: event seed must not set validity or status fields", where, rec.Ref)
			}
		case SeedTypeDocument:
			if strings.TrimSpace(rec.Source) == "" {
				return nil, fmt.Errorf("%s ref %q: document seed requires non-empty source", where, rec.Ref)
			}
			if rec.Kind != "" {
				return nil, fmt.Errorf("%s ref %q: document seed must not set kind", where, rec.Ref)
			}
			if hasValidity {
				return nil, fmt.Errorf("%s ref %q: document seed must not set validity or status fields", where, rec.Ref)
			}
			if strings.TrimSpace(rec.Title) != rec.Title {
				return nil, fmt.Errorf("%s ref %q: title has surrounding whitespace", where, rec.Ref)
			}
			if prev, dup := sources[rec.Source]; dup {
				return nil, fmt.Errorf("%s ref %q: duplicate document source %q (also ref %q)", where, rec.Ref, rec.Source, prev)
			}
			sources[rec.Source] = rec.Ref
		default:
			return nil, fmt.Errorf("%s ref %q: type %q must be %q, %q or %q",
				where, rec.Ref, rec.Type, SeedTypeMemory, SeedTypeEvent, SeedTypeDocument)
		}
		refs[base] = rec
	}
	return refs, nil
}

func parseSeedTime(raw string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil || t.IsZero() {
		return time.Time{}, errors.New("must be a non-zero RFC3339 timestamp")
	}
	return t.UTC(), nil
}

func validateTags(where string, values map[string]string) error {
	for k, v := range values {
		if err := tags.ValidateKeyValue(k, v); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
	}
	return nil
}

// splitRef splits a seed reference into its base ref and optional document
// heading path ("d1#Heading > Subheading").
func splitRef(ref string) (base, heading string, hasHeading bool, err error) {
	if strings.TrimSpace(ref) == "" {
		return "", "", false, errors.New("ref must be non-empty")
	}
	parts := strings.Split(ref, "#")
	if len(parts) > 2 {
		return "", "", false, fmt.Errorf("ref %q contains more than one '#'", ref)
	}
	base = parts[0]
	if base == "" || strings.ContainsAny(base, " \t\r\n") {
		return "", "", false, fmt.Errorf("ref %q has an invalid base ref", ref)
	}
	if len(parts) == 2 {
		heading = parts[1]
		if strings.TrimSpace(heading) == "" || heading != strings.TrimSpace(heading) {
			return "", "", false, fmt.Errorf("ref %q has an empty or padded heading path", ref)
		}
		return base, heading, true, nil
	}
	return base, "", false, nil
}

func validateRefAgainstBank(ref string, bank map[string]SeedRecord) error {
	base, _, hasHeading, err := splitRef(ref)
	if err != nil {
		return err
	}
	rec, ok := bank[base]
	if !ok {
		return fmt.Errorf("base ref %q not found in seed", base)
	}
	if hasHeading && rec.Type != SeedTypeDocument {
		return fmt.Errorf("base ref %q has type %q; only document refs may include '#heading'", base, rec.Type)
	}
	return nil
}
