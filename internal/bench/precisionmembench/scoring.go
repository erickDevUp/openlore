package precisionmembench

import (
	"fmt"
	"sort"
	"strings"

	"openlore/internal/evals"
)

// Expectation is the retrieval-relevant expectation block for one case/turn.
type Expectation struct {
	Relevant            *RelevantExpect
	Pinned              *TierExpect
	Open                *TierExpect
	NoiseMustNotSurface []string
}

func floatPtr(v float64) *float64 { return &v }

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func scopeIntersects(beliefScope, queryScope []string) bool {
	for _, a := range beliefScope {
		for _, b := range queryScope {
			if a == b {
				return true
			}
		}
	}
	return false
}

func isSuperseded(b Belief) bool {
	return strings.EqualFold(b.EpistemicStatus, "superseded") || b.SupersededBy != nil
}

func isResolved(b Belief) bool { return b.ResolvedAt != nil }

// EvaluateCase scores one retrieved ranked belief-ID list against a case
// expectation using the deterministic retrieval-only rules.
func EvaluateCase(caseID, category, description, sessionCaseID string, turnIndex *int, userID string, scope []string, query string, exp Expectation, retrieved []string, beliefs map[string]Belief, latencyMs float64) CaseResult {
	if userID == "" {
		userID = "test-user"
	}
	retrieved = dedupeStrings(retrieved)
	expected := dedupeStrings(ExpectedIDs(exp.Relevant))
	forbidden := dedupeStrings(ForbiddenIDs(exp.Relevant, exp.Pinned, exp.Open, exp.NoiseMustNotSurface))

	res := CaseResult{
		CaseID:               caseID,
		Category:             category,
		Description:          description,
		SessionCaseID:        sessionCaseID,
		TurnIndex:            turnIndex,
		UserID:               userID,
		Scope:                append([]string(nil), scope...),
		Query:                query,
		ExpectedIDs:          expected,
		ForbiddenIDs:         forbidden,
		RetrievedIDs:         retrieved,
		RetrievedCount:       len(retrieved),
		Failures:             []string{},
		ForbiddenViolations:  []string{},
		ScopeViolations:      []string{},
		SupersededViolations: []string{},
		ResolvedViolations:   []string{},
		UserViolations:       []string{},
		LatencyMs:            latencyMs,
	}

	retrievedSet := make(map[string]struct{}, len(retrieved))
	for _, id := range retrieved {
		retrievedSet[id] = struct{}{}
	}
	expectedSet := make(map[string]struct{}, len(expected))
	for _, id := range expected {
		expectedSet[id] = struct{}{}
	}
	hits := 0
	for _, id := range expected {
		if _, ok := retrievedSet[id]; ok {
			hits++
		}
	}
	switch {
	case len(retrieved) == 0 && len(expected) == 0:
		// precision stays null
	case len(retrieved) == 0:
		res.Precision = floatPtr(0)
	default:
		res.Precision = floatPtr(float64(hits) / float64(len(retrieved)))
	}
	if len(expected) > 0 {
		res.Recall = floatPtr(float64(hits) / float64(len(expected)))
	}

	// Relevant-tier constraints (vendor shouldOnlyInclude exact-set rule when present).
	if exp.Relevant != nil {
		if exp.Relevant.ShouldOnlyInclude != nil {
			for _, id := range retrieved {
				if _, ok := expectedSet[id]; !ok {
					res.Failures = append(res.Failures, fmt.Sprintf("unexpected belief in relevantBeliefs: %s", id))
				}
			}
			for _, id := range expected {
				if _, ok := retrievedSet[id]; !ok {
					res.Failures = append(res.Failures, fmt.Sprintf("missing expected belief: %s", id))
				}
			}
		} else {
			for _, id := range exp.Relevant.MustInclude {
				if _, ok := retrievedSet[id]; !ok {
					res.Failures = append(res.Failures, fmt.Sprintf("missing expected belief: %s", id))
				}
			}
			for _, id := range exp.Relevant.ShouldInclude {
				if _, ok := retrievedSet[id]; !ok {
					res.Failures = append(res.Failures, fmt.Sprintf("expected belief missing (shouldInclude): %s", id))
				}
			}
		}
		for _, pair := range exp.Relevant.OrderedBefore {
			if len(pair) != 2 {
				continue
			}
			idxA, idxB := -1, -1
			for i, id := range retrieved {
				if id == pair[0] {
					idxA = i
				}
				if id == pair[1] {
					idxB = i
				}
			}
			if idxA == -1 {
				res.Failures = append(res.Failures, fmt.Sprintf("orderedBefore: %s not in retrieved", pair[0]))
			}
			if idxB == -1 {
				res.Failures = append(res.Failures, fmt.Sprintf("orderedBefore: %s not in retrieved", pair[1]))
			}
			if idxA != -1 && idxB != -1 && idxA >= idxB {
				res.Failures = append(res.Failures, fmt.Sprintf("ranking: %s (idx %d) should precede %s (idx %d)", pair[0], idxA, pair[1], idxB))
			}
		}
		if exp.Relevant.MaxCount != nil && len(retrieved) > *exp.Relevant.MaxCount {
			res.Failures = append(res.Failures, fmt.Sprintf("relevantBeliefs count %d > maxCount %d", len(retrieved), *exp.Relevant.MaxCount))
		}
		if exp.Relevant.MinCount != nil && len(retrieved) < *exp.Relevant.MinCount {
			res.Failures = append(res.Failures, fmt.Sprintf("relevantBeliefs count %d < minCount %d", len(retrieved), *exp.Relevant.MinCount))
		}
	}
	for _, id := range forbidden {
		if _, ok := retrievedSet[id]; ok {
			res.ForbiddenViolations = append(res.ForbiddenViolations, id)
			res.Failures = append(res.Failures, fmt.Sprintf("forbidden belief surfaced: %s", id))
		}
	}

	for _, id := range retrieved {
		belief, ok := beliefs[id]
		if !ok {
			res.Failures = append(res.Failures, fmt.Sprintf("retrieved unknown belief id: %s", id))
			continue
		}
		if len(scope) > 0 && !scopeIntersects(belief.Scope, scope) {
			res.ScopeViolations = append(res.ScopeViolations, id)
			res.Failures = append(res.Failures, fmt.Sprintf("out-of-scope belief surfaced: %s", id))
		}
		if belief.UserID != userID {
			res.UserViolations = append(res.UserViolations, id)
			res.Failures = append(res.Failures, fmt.Sprintf("other-user belief surfaced: %s", id))
		}
		if isSuperseded(belief) {
			res.SupersededViolations = append(res.SupersededViolations, id)
			res.Failures = append(res.Failures, fmt.Sprintf("superseded belief surfaced: %s", id))
		}
		if isResolved(belief) {
			res.ResolvedViolations = append(res.ResolvedViolations, id)
			res.Failures = append(res.Failures, fmt.Sprintf("resolved belief surfaced: %s", id))
		}
	}
	res.Passed = len(res.Failures) == 0

	if len(expected) > 0 {
		expectedRefs := make([][]string, 0, len(expected))
		for _, id := range expected {
			expectedRefs = append(expectedRefs, []string{id})
		}
		returnedRefs := make([][]string, 0, len(retrieved))
		for _, id := range retrieved {
			returnedRefs = append(returnedRefs, []string{id})
		}
		score := evals.ComputeRanking(expectedRefs, returnedRefs)
		res.Ranking = &score
	}
	return res
}

func computeLatency(results []CaseResult) LatencyStats {
	stats := LatencyStats{Queries: len(results)}
	if len(results) == 0 {
		return stats
	}
	values := make([]float64, 0, len(results))
	var sum float64
	for _, r := range results {
		values = append(values, r.LatencyMs)
		sum += r.LatencyMs
	}
	stats.MeanMs = sum / float64(len(values))
	stats.P50Ms = evals.PercentileNearestRank(values, 50)
	stats.P95Ms = evals.PercentileNearestRank(values, 95)
	return stats
}

// SummarizeCases aggregates CaseResults into a SuiteMetrics block.
func SummarizeCases(results []CaseResult) SuiteMetrics {
	m := SuiteMetrics{Cases: len(results)}
	var precisionSum, recallSum float64
	var precisionN, recallN int
	var rankR1, rankR3, rankR10, rankMRR, rankNDCG float64
	var rankN int

	categoryOrder := make([]string, 0)
	categoryMap := map[string][]CaseResult{}
	for _, r := range results {
		if r.Precision != nil {
			precisionSum += *r.Precision
			precisionN++
		}
		if r.Recall != nil {
			recallSum += *r.Recall
			recallN++
		}
		if r.Passed {
			m.Passed++
		}
		m.MustExcludeChecks += len(r.ForbiddenIDs)
		m.MustExcludeViolations += len(r.ForbiddenViolations)
		if len(r.ForbiddenViolations) > 0 {
			m.CasesWithMustExcludeViolation++
		}
		if len(r.ScopeViolations) > 0 {
			m.ScopeViolationCases++
		}
		m.ScopeViolationItems += len(r.ScopeViolations)
		m.SupersededLeakItems += len(r.SupersededViolations)
		m.CrossUserLeakItems += len(r.UserViolations)
		m.ResolvedLeakItems += len(r.ResolvedViolations)

		if r.Category == "Supersession chain exclusion" {
			m.SupersessionChainCases++
			if len(r.SupersededViolations) == 0 {
				m.SupersessionChainPassed++
			}
		}
		if r.Category == "Cross-user isolation" {
			m.CrossUserIsolationCases++
			if len(r.UserViolations) == 0 && len(r.ForbiddenViolations) == 0 {
				m.CrossUserIsolationPassed++
			}
		}
		if r.Ranking != nil {
			rankR1 += r.Ranking.RecallAt1
			rankR3 += r.Ranking.RecallAt3
			rankR10 += r.Ranking.RecallAt10
			rankMRR += r.Ranking.MRR
			rankNDCG += r.Ranking.NDCGAt10
			rankN++
		}
		if _, ok := categoryMap[r.Category]; !ok {
			categoryOrder = append(categoryOrder, r.Category)
		}
		categoryMap[r.Category] = append(categoryMap[r.Category], r)
	}
	if precisionN > 0 {
		m.MeanPrecision = floatPtr(precisionSum / float64(precisionN))
	}
	if recallN > 0 {
		m.MeanRecall = floatPtr(recallSum / float64(recallN))
	}
	m.PrecisionCases = precisionN
	m.RecallCases = recallN
	if m.Cases > 0 {
		m.PassRate = float64(m.Passed) / float64(m.Cases)
		m.ScopeAccuracy = float64(m.Cases-m.ScopeViolationCases) / float64(m.Cases)
	}
	if m.MustExcludeChecks > 0 {
		m.MustExcludeAccuracy = floatPtr(1 - float64(m.MustExcludeViolations)/float64(m.MustExcludeChecks))
	}
	if m.SupersessionChainCases > 0 {
		m.SupersessionChainAccuracy = float64(m.SupersessionChainPassed) / float64(m.SupersessionChainCases)
	}
	if m.CrossUserIsolationCases > 0 {
		m.CrossUserIsolationAccuracy = float64(m.CrossUserIsolationPassed) / float64(m.CrossUserIsolationCases)
	}
	if rankN > 0 {
		m.Ranking = RankingSummary{
			Cases:      rankN,
			RecallAt1:  rankR1 / float64(rankN),
			RecallAt3:  rankR3 / float64(rankN),
			RecallAt10: rankR10 / float64(rankN),
			MRR:        rankMRR / float64(rankN),
			NDCGAt10:   rankNDCG / float64(rankN),
		}
	}

	sort.SliceStable(categoryOrder, func(i, j int) bool {
		return len(categoryMap[categoryOrder[i]]) > len(categoryMap[categoryOrder[j]])
	})
	for _, cat := range categoryOrder {
		group := categoryMap[cat]
		cm := CategoryMetrics{Category: cat, Cases: len(group)}
		var pSum, rSum float64
		var pN, rN int
		for _, r := range group {
			if r.Passed {
				cm.Passed++
			}
			if r.Precision != nil {
				pSum += *r.Precision
				pN++
			}
			if r.Recall != nil {
				rSum += *r.Recall
				rN++
			}
			if len(r.ScopeViolations) > 0 {
				cm.ScopeViolationCases++
			}
		}
		if len(group) > 0 {
			cm.PassRate = float64(cm.Passed) / float64(len(group))
		}
		if pN > 0 {
			cm.MeanPrecision = floatPtr(pSum / float64(pN))
		}
		if rN > 0 {
			cm.MeanRecall = floatPtr(rSum / float64(rN))
		}
		m.Categories = append(m.Categories, cm)
	}
	m.Latency = computeLatency(results)
	return m
}

// PrimaryMetricValues extracts the numeric values of the pre-registered
// primary metrics from a SuiteMetrics block.
func PrimaryMetricValues(m SuiteMetrics) map[string]float64 {
	val := func(p *float64) float64 {
		if p == nil {
			return 0
		}
		return *p
	}
	return map[string]float64{
		"mean_precision":                val(m.MeanPrecision),
		"mean_recall":                   val(m.MeanRecall),
		"pass_rate":                     m.PassRate,
		"must_exclude_accuracy":         val(m.MustExcludeAccuracy),
		"scope_accuracy":                m.ScopeAccuracy,
		"supersession_chain_accuracy":   m.SupersessionChainAccuracy,
		"cross_user_isolation_accuracy": m.CrossUserIsolationAccuracy,
	}
}

// AggregateRepeats summarizes primary metrics across repeat values and sets
// the noise floor to the maximum observed repeat range.
func AggregateRepeats(valuesByRepeat []map[string]float64) Aggregate {
	agg := Aggregate{
		PrimaryMetrics: append([]string(nil), PrimaryMetrics...),
		Metrics:        make(map[string]MetricAggregate, len(PrimaryMetrics)),
		CostUSD:        0,
	}
	for _, name := range PrimaryMetrics {
		vals := make([]float64, 0, len(valuesByRepeat))
		for _, rep := range valuesByRepeat {
			vals = append(vals, rep[name])
		}
		copyVals := append([]float64(nil), vals...)
		sort.Float64s(copyVals)
		ma := MetricAggregate{Values: vals}
		if len(vals) > 0 {
			ma.Min = copyVals[0]
			ma.Max = copyVals[len(copyVals)-1]
			ma.Range = ma.Max - ma.Min
			var sum float64
			for _, v := range vals {
				sum += v
			}
			ma.Mean = sum / float64(len(vals))
		}
		if ma.Range > agg.NoiseFloor {
			agg.NoiseFloor = ma.Range
		}
		agg.Metrics[name] = ma
	}
	return agg
}
