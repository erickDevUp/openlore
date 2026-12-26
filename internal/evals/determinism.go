package evals

import (
	"encoding/json"
	"fmt"
	"math"
)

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
