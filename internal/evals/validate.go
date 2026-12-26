package evals

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// OracleSummary is the result of running the reference oracle over a dataset.
type OracleSummary struct {
	Cases         int      `json:"cases"`
	RankingCases  int      `json:"ranking_cases"`
	Passed        int      `json:"passed"`
	Failed        int      `json:"failed"`
	Leaks         int      `json:"leaks"`
	MinRecallAt10 float64  `json:"min_recall_at_10"`
	MinMRR        float64  `json:"min_mrr"`
	MinNDCGAt10   float64  `json:"min_ndcg_at_10"`
	Failures      []string `json:"failures,omitempty"`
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
// Recall@1 and Recall@3 = 1.000) with 0 leaks; abstention and out-of-corpus
// cases must return nothing.
func RunReferenceOracle(cases []Case) OracleSummary {
	summary := OracleSummary{
		Cases:         len(cases),
		MinRecallAt10: 1,
		MinMRR:        1,
		MinNDCGAt10:   1,
	}
	for _, c := range cases {
		ranking, score, leaked, err := oracleCase(c)
		if ranking {
			summary.RankingCases++
		}
		if leaked {
			summary.Leaks++
		}
		if err == nil {
			summary.Passed++
			continue
		}
		summary.Failed++
		summary.Failures = append(summary.Failures, fmt.Sprintf("%s: %v", c.ID, err))
		if ranking {
			if score.RecallAt10 < summary.MinRecallAt10 {
				summary.MinRecallAt10 = score.RecallAt10
			}
			if score.MRR < summary.MinMRR {
				summary.MinMRR = score.MRR
			}
			if score.NDCGAt10 < summary.MinNDCGAt10 {
				summary.MinNDCGAt10 = score.NDCGAt10
			}
		}
	}
	return summary
}

func oracleCase(c Case) (ranking bool, score RankingScore, leaked bool, err error) {
	forbidBase := map[string]bool{}
	for _, ref := range c.ForbidRefs {
		base, _, _, splitErr := splitRef(ref)
		if splitErr != nil {
			return false, score, false, fmt.Errorf("forbid_refs ref %q: %w", ref, splitErr)
		}
		forbidBase[base] = true
	}
	forbiddenIDs := make(map[string]struct{}, len(c.ForbiddenIDs))
	for _, ref := range c.ForbiddenIDs {
		forbiddenIDs["forbidden:"+ref] = struct{}{}
	}
	if c.ExpectEmpty || c.OutOfCorpus {
		if len(c.ExpectedIDs) != 0 {
			return false, score, false, fmt.Errorf("abstention case declares expected_ids %v", c.ExpectedIDs)
		}
		return false, score, false, nil
	}
	if len(c.ExpectedIDs) == 0 {
		return false, score, false, errors.New("ranking case has no expected_ids")
	}
	expectedSets := make([][]string, 0, len(c.ExpectedIDs))
	returned := make([][]string, 0, len(c.ExpectedIDs))
	for _, ref := range c.ExpectedIDs {
		base, _, _, splitErr := splitRef(ref)
		if splitErr != nil {
			return true, score, false, fmt.Errorf("expected ref %q: %w", ref, splitErr)
		}
		id := "main:" + ref
		expectedSets = append(expectedSets, []string{id})
		if forbidBase[base] {
			continue // oracle subtracts forbid_refs
		}
		returned = append(returned, []string{id})
	}
	score = ComputeRanking(expectedSets, returned)
	leaked = detectLeak(returned, forbiddenIDs)
	perfect := !leaked && score.RecallAt10 == 1 && score.MRR == 1 && score.NDCGAt10 == 1
	if len(expectedSets) == 1 {
		perfect = perfect && score.RecallAt1 == 1 && score.RecallAt3 == 1
	}
	if !perfect {
		return true, score, leaked, fmt.Errorf("oracle score recall@1=%.3f recall@3=%.3f recall@10=%.3f mrr=%.3f ndcg@10=%.3f leaked=%t",
			score.RecallAt1, score.RecallAt3, score.RecallAt10, score.MRR, score.NDCGAt10, leaked)
	}
	return true, score, leaked, nil
}
