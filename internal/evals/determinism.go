package evals

import (
	"encoding/json"
	"fmt"
	"math"
)

// caseQualityOutcome is the deterministic per-case snapshot compared across
// repeats: rankings, returned-ID digest, leaks and hard gates. Latency is
// intentionally excluded because it always varies.
type caseQualityOutcome struct {
	CaseID                 string        `json:"case_id"`
	Ranking                *RankingScore `json:"ranking,omitempty"`
	Leaked                 bool          `json:"leaked"`
	NoiseAt10              int           `json:"noise_at_10"`
	ContextTokens          int           `json:"context_tokens"`
	ReturnedDigest         string        `json:"returned_digest"`
	ExpectEmpty            bool          `json:"expect_empty,omitempty"`
	AsOf                   bool          `json:"as_of,omitempty"`
	AsOfHit                bool          `json:"as_of_hit,omitempty"`
	ExpiredOrFutureLeaks   int           `json:"expired_or_future_leaks,omitempty"`
	SupersededLeaks        int           `json:"superseded_leaks,omitempty"`
	IsolationViolation     bool          `json:"isolation_violation,omitempty"`
	AbstentionLeak         bool          `json:"abstention_leak,omitempty"`
	Lineage                bool          `json:"lineage,omitempty"`
	LineageCorrect         bool          `json:"lineage_correct,omitempty"`
	ExpectedFail           bool          `json:"expected_fail,omitempty"`
	ExpectedFailObserved   bool          `json:"expected_fail_observed,omitempty"`
	ContextBudgetChecked   bool          `json:"context_budget_checked,omitempty"`
	ContextBudgetTokens    int           `json:"context_budget_tokens,omitempty"`
	ContextBudgetViolation bool          `json:"context_budget_violation,omitempty"`
}

func caseQualityOutcomeFromResult(r CaseResult) caseQualityOutcome {
	return caseQualityOutcome{
		CaseID:                 r.CaseID,
		Ranking:                r.Ranking,
		Leaked:                 r.Leaked,
		NoiseAt10:              r.NoiseAt10,
		ContextTokens:          r.ContextTokens,
		ReturnedDigest:         r.ReturnedDigest,
		ExpectEmpty:            r.ExpectEmpty,
		AsOf:                   r.AsOf,
		AsOfHit:                r.AsOfHit,
		ExpiredOrFutureLeaks:   r.ExpiredOrFutureLeaks,
		SupersededLeaks:        r.SupersededLeaks,
		IsolationViolation:     r.IsolationViolation,
		AbstentionLeak:         r.AbstentionLeak,
		Lineage:                r.Lineage,
		LineageCorrect:         r.LineageCorrect,
		ExpectedFail:           r.ExpectedFail,
		ExpectedFailObserved:   r.ExpectedFailObserved,
		ContextBudgetChecked:   r.ContextBudgetChecked,
		ContextBudgetTokens:    r.ContextBudgetTokens,
		ContextBudgetViolation: r.ContextBudgetViolation,
	}
}

// normalizedSystemReports returns a copy of systems with timing metrics
// zeroed, leaving deterministic quality/gate/context metrics.
func normalizedSystemReports(systems map[string]SystemReport) map[string]SystemReport {
	out := make(map[string]SystemReport, len(systems))
	for sys, sr := range systems {
		out[sys] = normalizeSystemReport(sr)
	}
	return out
}

func normalizeMetrics(m Metrics) Metrics {
	m.LatencyMsP50 = 0
	m.LatencyMsP95 = 0
	return m
}

func normalizeSystemReport(sr SystemReport) SystemReport {
	out := SystemReport{
		Overall:                normalizeMetrics(sr.Overall),
		CrossLingual:           normalizeMetrics(sr.CrossLingual),
		ByCategory:             make(map[string]Metrics, len(sr.ByCategory)),
		ByLanguage:             make(map[string]Metrics, len(sr.ByLanguage)),
		ByLanguageCategory:     make(map[string]map[string]Metrics, len(sr.ByLanguageCategory)),
		CrossLingualByCategory: make(map[string]Metrics, len(sr.CrossLingualByCategory)),
	}
	for k, v := range sr.ByCategory {
		out.ByCategory[k] = normalizeMetrics(v)
	}
	for k, v := range sr.ByLanguage {
		out.ByLanguage[k] = normalizeMetrics(v)
	}
	for lang, cats := range sr.ByLanguageCategory {
		m := make(map[string]Metrics, len(cats))
		for k, v := range cats {
			m[k] = normalizeMetrics(v)
		}
		out.ByLanguageCategory[lang] = m
	}
	for k, v := range sr.CrossLingualByCategory {
		out.CrossLingualByCategory[k] = normalizeMetrics(v)
	}
	if len(sr.BySet) > 0 {
		out.BySet = make(map[string]Metrics, len(sr.BySet))
		for k, v := range sr.BySet {
			out.BySet[k] = normalizeMetrics(v)
		}
	}
	return out
}

func buildDeterminism(repeats int, digests []string, normalized [][]byte) *DeterminismReport {
	report := &DeterminismReport{
		Repeats:      repeats,
		Identical:    true,
		MetricSHA256: append([]string(nil), digests...),
	}
	if len(normalized) < 2 {
		return report
	}
	var diffs []string
	for i := 1; i < len(normalized); i++ {
		if string(normalized[i]) == string(normalized[0]) {
			continue
		}
		report.Identical = false
		var base, other any
		if err := json.Unmarshal(normalized[0], &base); err != nil {
			diffs = append(diffs, fmt.Sprintf("repeat %d: compare failed: %v", i+1, err))
			continue
		}
		if err := json.Unmarshal(normalized[i], &other); err != nil {
			diffs = append(diffs, fmt.Sprintf("repeat %d: compare failed: %v", i+1, err))
			continue
		}
		collectDiffs(fmt.Sprintf("repeat %d vs repeat 1", i+1), base, other, &diffs)
	}
	if len(diffs) > 20 {
		diffs = append(diffs[:20], "... diff truncated")
	}
	report.Diffs = diffs
	return report
}

func collectDiffs(prefix string, a, b any, out *[]string) {
	if len(*out) >= 21 {
		return
	}
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok {
			*out = append(*out, fmt.Sprintf("%s: %v != %v", prefix, a, b))
			return
		}
		for key, val := range av {
			collectDiffs(prefix+"."+key, val, bv[key], out)
		}
		for key, val := range bv {
			if _, seen := av[key]; !seen {
				collectDiffs(prefix+"."+key, nil, val, out)
			}
		}
	case float64:
		bv, ok := b.(float64)
		if !ok || math.Abs(av-bv) > 1e-12 {
			*out = append(*out, fmt.Sprintf("%s: %v != %v", prefix, a, b))
		}
	default:
		if fmt.Sprintf("%v", a) != fmt.Sprintf("%v", b) {
			*out = append(*out, fmt.Sprintf("%s: %v != %v", prefix, a, b))
		}
	}
}
