package evals

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// OracleSummary is the result of running the reference oracle over a dataset.
type OracleSummary struct {
	Cases           int      `json:"cases"`
	RankingCases    int      `json:"ranking_cases"`
	Passed          int      `json:"passed"`
	Failed          int      `json:"failed"`
	Leaks           int      `json:"leaks"`
	MinRecallAt10   float64  `json:"min_recall_at_10"`
	MinMRR          float64  `json:"min_mrr"`
	MinNDCGAt10     float64  `json:"min_ndcg_at_10"`
	AsOfCases       int      `json:"as_of_cases"`
	LineageCases    int      `json:"lineage_cases"`
	AbstentionCases int      `json:"abstention_cases"`
	Failures        []string `json:"failures,omitempty"`
}

// ValidationReport summarizes a -validate run.
type ValidationReport struct {
	Paths          []string          `json:"paths"`
	Cases          int               `json:"cases"`
	Files          []DatasetFileInfo `json:"files,omitempty"`
	ManifestPath   string            `json:"manifest_path,omitempty"`
	ManifestSHA256 string            `json:"manifest_sha256,omitempty"`
	Suite          string            `json:"suite,omitempty"`
	Oracle         OracleSummary     `json:"oracle"`
}

// ValidateDataset resolves, loads and validates a dataset argument and runs
// the reference oracle over every case.
func ValidateDataset(raw string) (*ValidationReport, error) {
	resolved, err := ResolveDatasetPaths(raw)
	if err != nil {
		return nil, err
	}
	return ValidateResolvedDataset(resolved)
}

// ValidateResolvedDataset validates already-resolved dataset paths.
func ValidateResolvedDataset(resolved *ResolvedDataset) (*ValidationReport, error) {
	if resolved == nil || len(resolved.Paths) == 0 {
		return nil, errors.New("evals: no dataset files to validate")
	}
	report := &ValidationReport{
		Paths:          append([]string(nil), resolved.Paths...),
		ManifestPath:   resolved.ManifestPath,
		ManifestSHA256: resolved.ManifestSHA256,
	}
	if resolved.Manifest != nil {
		report.Suite = resolved.Manifest.Suite()
		if len(resolved.Manifest.Files) != len(resolved.Paths) {
			return nil, fmt.Errorf("evals: manifest lists %d files but %d were resolved",
				len(resolved.Manifest.Files), len(resolved.Paths))
		}
	}
	var cases []Case
	seen := map[string]string{}
	for i, path := range resolved.Paths {
		loaded, err := LoadCases(path)
		if err != nil {
			return nil, err
		}
		if resolved.Manifest != nil {
			mf := resolved.Manifest.Files[i]
			if mf.Cases > 0 && mf.Cases != len(loaded) {
				return nil, fmt.Errorf("evals: manifest file %q declares %d cases, found %d", mf.Path, mf.Cases, len(loaded))
			}
			if strings.TrimSpace(mf.SHA256) != "" {
				got, err := fileSHA256(path)
				if err != nil {
					return nil, fmt.Errorf("evals: hash %q: %w", path, err)
				}
				if !strings.EqualFold(got, mf.SHA256) {
					return nil, fmt.Errorf("evals: manifest file %q sha256 mismatch: got %s, want %s", mf.Path, got, mf.SHA256)
				}
			}
		}
		sha, err := fileSHA256(path)
		if err != nil {
			return nil, fmt.Errorf("evals: hash %q: %w", path, err)
		}
		report.Files = append(report.Files, DatasetFileInfo{
			Path:   filepath.ToSlash(path),
			SHA256: sha,
			Cases:  len(loaded),
		})
		for _, c := range loaded {
			if prev, dup := seen[c.ID]; dup {
				return nil, fmt.Errorf("evals: duplicate case id %q in %q and %q", c.ID, prev, path)
			}
			seen[c.ID] = path
			cases = append(cases, c)
		}
	}
	report.Cases = len(cases)
	report.Oracle = RunReferenceOracle(cases)
	if report.Oracle.Failed > 0 {
		return report, fmt.Errorf("evals: reference oracle failed for %d case(s): %s",
			report.Oracle.Failed, strings.Join(report.Oracle.Failures, "; "))
	}
	return report, nil
}

// RunReferenceOracle runs an ideal retriever that returns exactly each case's
// expected_ids minus forbid_refs. Every ranking case must achieve perfect
// ranking (Recall@10 = MRR = nDCG@10 = 1.000; single-expected cases also
// Recall@1 and Recall@3 = 1.000) with 0 leaks. It also asserts the hard gates:
// as_of accuracy (cases with non-empty expected_ids), lineage chain integrity
// and expect_empty abstention.
func RunReferenceOracle(cases []Case) OracleSummary {
	summary := OracleSummary{
		Cases:         len(cases),
		MinRecallAt10: 1,
		MinMRR:        1,
		MinNDCGAt10:   1,
	}
	for _, c := range cases {
		outcome := oracleCase(c)
		if outcome.ranking {
			summary.RankingCases++
		}
		if outcome.leaked {
			summary.Leaks++
		}
		if outcome.asOf {
			summary.AsOfCases++
		}
		if outcome.lineage {
			summary.LineageCases++
		}
		if outcome.abstention {
			summary.AbstentionCases++
		}
		if outcome.err == nil {
			summary.Passed++
			continue
		}
		summary.Failed++
		summary.Failures = append(summary.Failures, fmt.Sprintf("%s: %v", c.ID, outcome.err))
		if outcome.ranking {
			if outcome.score.RecallAt10 < summary.MinRecallAt10 {
				summary.MinRecallAt10 = outcome.score.RecallAt10
			}
			if outcome.score.MRR < summary.MinMRR {
				summary.MinMRR = outcome.score.MRR
			}
			if outcome.score.NDCGAt10 < summary.MinNDCGAt10 {
				summary.MinNDCGAt10 = outcome.score.NDCGAt10
			}
		}
	}
	return summary
}

type oracleOutcome struct {
	ranking    bool
	score      RankingScore
	leaked     bool
	asOf       bool
	lineage    bool
	abstention bool
	err        error
}

func oracleCase(c Case) oracleOutcome {
	var out oracleOutcome
	forbidBase := map[string]bool{}
	for _, ref := range c.ForbidRefs {
		base, _, _, splitErr := splitRef(ref)
		if splitErr != nil {
			out.err = fmt.Errorf("forbid_refs ref %q: %w", ref, splitErr)
			return out
		}
		forbidBase[base] = true
	}
	forbiddenIDs := make(map[string]struct{}, len(c.ForbiddenIDs))
	for _, ref := range c.ForbiddenIDs {
		forbiddenIDs["forbidden:"+ref] = struct{}{}
	}
	if c.ExpectEmpty || c.OutOfCorpus {
		if c.ExpectEmpty {
			out.abstention = true
		}
		if len(c.ExpectedIDs) != 0 {
			out.err = fmt.Errorf("abstention case declares expected_ids %v", c.ExpectedIDs)
			return out
		}
		return out
	}
	if len(c.ExpectedIDs) == 0 {
		out.err = errors.New("ranking case has no expected_ids")
		return out
	}
	if c.AsOf != "" {
		if c.Target != TargetMemory {
			out.err = errors.New("as_of is only supported for target memory")
			return out
		}
		out.asOf = true
	}
	if c.ExpectContextLineage && (c.ChainRef == "" || len(c.ExpectChain) == 0) {
		out.lineage = true
		out.err = errors.New("expect_context_lineage requires chain_ref and expect_chain")
		return out
	}
	if c.ChainRef != "" || len(c.ExpectChain) > 0 {
		out.lineage = true
		if c.ChainRef == "" || len(c.ExpectChain) == 0 {
			out.err = errors.New("chain_ref and expect_chain must be provided together and non-empty")
			return out
		}
		if c.Target != TargetMemory {
			out.err = errors.New("chain_ref/expect_chain are only supported for target memory")
			return out
		}
		base, _, hasHeading, splitErr := splitRef(c.ChainRef)
		if splitErr != nil || hasHeading {
			out.err = fmt.Errorf("chain_ref %q is invalid", c.ChainRef)
			return out
		}
		mainRefs := make(map[string]SeedRecord, len(c.Seed.Main))
		for _, rec := range c.Seed.Main {
			mainRefs[rec.Ref] = rec
		}
		rec, ok := mainRefs[base]
		if !ok || rec.Type != SeedTypeMemory {
			out.err = fmt.Errorf("chain_ref %q must reference a memory seed in seed.main", c.ChainRef)
			return out
		}
		declared, chainErr := declaredSupersedesChain(c.Seed.Main, base)
		if chainErr != nil {
			out.err = fmt.Errorf("lineage gate: %w", chainErr)
			return out
		}
		if strings.Join(c.ExpectChain, "\x00") != strings.Join(declared, "\x00") {
			out.err = fmt.Errorf("lineage gate: expect_chain %v does not match declared chain %v", c.ExpectChain, declared)
			return out
		}
	}
	expectedSets := make([][]string, 0, len(c.ExpectedIDs))
	returned := make([][]string, 0, len(c.ExpectedIDs))
	for _, ref := range c.ExpectedIDs {
		base, _, _, splitErr := splitRef(ref)
		if splitErr != nil {
			out.ranking = true
			out.err = fmt.Errorf("expected ref %q: %w", ref, splitErr)
			return out
		}
		if forbidBase[base] {
			out.ranking = true
			out.err = fmt.Errorf("expected_ids ref %q overlaps forbid_refs", ref)
			return out
		}
		id := "main:" + ref
		expectedSets = append(expectedSets, []string{id})
		returned = append(returned, []string{id})
	}
	out.ranking = true
	out.score = ComputeRanking(expectedSets, returned)
	out.leaked = detectLeak(returned, forbiddenIDs)
	perfect := !out.leaked && out.score.RecallAt10 == 1 && out.score.MRR == 1 && out.score.NDCGAt10 == 1
	if len(expectedSets) == 1 {
		perfect = perfect && out.score.RecallAt1 == 1 && out.score.RecallAt3 == 1
	}
	if !perfect {
		out.err = fmt.Errorf("oracle score recall@1=%.3f recall@3=%.3f recall@10=%.3f mrr=%.3f ndcg@10=%.3f leaked=%t",
			out.score.RecallAt1, out.score.RecallAt3, out.score.RecallAt10, out.score.MRR, out.score.NDCGAt10, out.leaked)
		return out
	}
	if out.asOf {
		hit := allExpectedMatched(expectedSets, returned) && !out.leaked
		if !hit {
			out.err = errors.New("as_of gate failed on oracle")
			return out
		}
	}
	if out.lineage {
		// Structure was asserted above; the ideal retriever preserves the chain.
		for _, ref := range c.ExpectChain {
			base, _, hasHeading, splitErr := splitRef(ref)
			if splitErr != nil || hasHeading {
				out.err = fmt.Errorf("lineage gate: invalid expect_chain ref %q", ref)
				return out
			}
			if rec, ok := seedRef(c.Seed.Main, base); !ok || rec.Type != SeedTypeMemory {
				out.err = fmt.Errorf("lineage gate: expect_chain ref %q must reference a memory seed in seed.main", ref)
				return out
			}
		}
	}
	return out
}

func seedRef(records []SeedRecord, ref string) (SeedRecord, bool) {
	for _, rec := range records {
		if rec.Ref == ref {
			return rec, true
		}
	}
	return SeedRecord{}, false
}
