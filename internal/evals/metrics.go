package evals

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"sort"
	"strings"
	"unicode/utf8"
)

// RankingScore holds per-case ranking metrics within the top 10 results.
type RankingScore struct {
	RecallAt1  float64 `json:"recall_at_1"`
	RecallAt3  float64 `json:"recall_at_3"`
	RecallAt10 float64 `json:"recall_at_10"`
	MRR        float64 `json:"mrr"`
	NDCGAt10   float64 `json:"ndcg_at_10"`
}

// ComputeRanking evaluates ordered returned items against expected refs.
// expected holds one identity set per expected ref; returned holds one
// identity set per returned item in rank order (only the first 10 are used).
// Recall@k is the fraction of expected refs matched by identity within the
// first k returned items (k = 1, 3, 10); MRR uses the first returned item
// matching any expected ref; nDCG@10 uses binary gains (1 per returned item
// that newly matches at least one not-yet-matched expected ref, so each
// expected ref contributes at most one relevant item) against the ideal
// ordering of min(len(expected), 10) relevant items.
func ComputeRanking(expected [][]string, returned [][]string) RankingScore {
	if len(expected) == 0 {
		return RankingScore{}
	}
	matched := make([]bool, len(expected))
	limit := len(returned)
	if limit > TopK {
		limit = TopK
	}
	var dcg float64
	firstRelevantRank := 0
	matchedAt1, matchedAt3 := 0, 0
	for i := 0; i < limit; i++ {
		item := returned[i]
		newlyRelevant := false
		for j, exp := range expected {
			if matched[j] {
				continue
			}
			if intersects(exp, item) {
				matched[j] = true
				newlyRelevant = true
			}
		}
		if newlyRelevant {
			if firstRelevantRank == 0 {
				firstRelevantRank = i + 1
			}
			dcg += 1.0 / math.Log2(float64(i+2))
		}
		if i == 0 {
			matchedAt1 = countMatched(matched)
		}
		if i == 2 {
			matchedAt3 = countMatched(matched)
		}
	}
	matchedCount := countMatched(matched)
	if limit <= 3 {
		matchedAt3 = matchedCount
	}
	if matchedAt3 < matchedAt1 {
		matchedAt3 = matchedAt1
	}
	idealCount := len(expected)
	if idealCount > TopK {
		idealCount = TopK
	}
	var idcg float64
	for i := 1; i <= idealCount; i++ {
		idcg += 1.0 / math.Log2(float64(i+1))
	}
	score := RankingScore{
		RecallAt1:  float64(matchedAt1) / float64(len(expected)),
		RecallAt3:  float64(matchedAt3) / float64(len(expected)),
		RecallAt10: float64(matchedCount) / float64(len(expected)),
	}
	if firstRelevantRank > 0 {
		score.MRR = 1.0 / float64(firstRelevantRank)
	}
	if idcg > 0 {
		score.NDCGAt10 = dcg / idcg
	}
	return score
}

func countMatched(matched []bool) int {
	count := 0
	for _, ok := range matched {
		if ok {
			count++
		}
	}
	return count
}

func intersects(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

// ContextTokens estimates the delivered tokens as chars/4, i.e.
// ceil(total runes / 4), across the returned top-k texts.
func ContextTokens(texts []string) int {
	runes := 0
	for _, text := range texts {
		runes += utf8.RuneCountInString(text)
	}
	if runes == 0 {
		return 0
	}
	return (runes + 3) / 4
}

// PercentileNearestRank returns the nearest-rank percentile for p in (0, 100].
func PercentileNearestRank(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	rank := int(math.Ceil(p / 100.0 * float64(len(sorted))))
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

// CaseResult is the measured outcome of one case for one system.
type CaseResult struct {
	CaseID        string
	Category      string
	Lang          string
	Origin        string
	QueryLang     string
	EvidenceLang  string
	CrossLingual  bool
	OutOfCorpus   bool
	Ranking       *RankingScore
	LatencyMs     float64
	ContextTokens int
	// NoiseAt10 counts top-10 returned items that match no expected ref (ranking cases only).
	NoiseAt10 int
	// ReturnedDigest hashes the ordered returned identity sets for determinism checks.
	ReturnedDigest string
	// memory_get_context budget assertion (efficiency-context cases).
	ContextBudgetChecked   bool
	ContextBudgetTokens    int
	ContextBudgetViolation bool
	Leaked                 bool
	// V2 additive per-case outcomes.
	Set                  string
	ExpectEmpty          bool
	AsOf                 bool
	AsOfHit              bool
	ExpiredOrFutureLeaks int
	SupersededLeaks      int
	IsolationViolation   bool
	AbstentionLeak       bool
	Lineage              bool
	LineageCorrect       bool
	ExpectedFail         bool
	ExpectedFailObserved bool
}

// Metrics is the aggregate payload for a group of cases.
type Metrics struct {
	Cases                   int     `json:"cases"`
	RankingCases            int     `json:"ranking_cases"`
	OutOfCorpusCases        int     `json:"out_of_corpus_cases"`
	RecallAt1               float64 `json:"recall_at_1"`
	RecallAt3               float64 `json:"recall_at_3"`
	RecallAt10              float64 `json:"recall_at_10"`
	MRR                     float64 `json:"mrr"`
	NDCGAt10                float64 `json:"ndcg_at_10"`
	Leaks                   int     `json:"leaks"`
	LatencyMsP50            float64 `json:"latency_ms_p50"`
	LatencyMsP95            float64 `json:"latency_ms_p95"`
	ContextTokensMean       float64 `json:"context_tokens_mean"`
	ContextTokensP50        float64 `json:"context_tokens_p50"`
	ContextTokensP95        float64 `json:"context_tokens_p95"`
	NoiseAt10Sum            int     `json:"noise_at_10_sum"`
	NoiseAt10Mean           float64 `json:"noise_at_10_mean"`
	ContextBudgetCases      int     `json:"context_budget_cases"`
	ContextBudgetViolations int     `json:"context_budget_violations"`
	// V2 additive counters and accuracy metrics.
	ExpectEmptyCases     int     `json:"expect_empty_cases"`
	ExpiredOrFutureLeaks int     `json:"expired_or_future_leaks"`
	SupersededLeaks      int     `json:"superseded_leaks"`
	IsolationViolations  int     `json:"isolation_violations"`
	AbstentionLeaks      int     `json:"abstention_leaks"`
	AsOfCases            int     `json:"as_of_cases"`
	AsOfHits             int     `json:"as_of_hits"`
	AsOfAccuracy         float64 `json:"as_of_accuracy"`
	LineageCases         int     `json:"lineage_cases"`
	LineageChainCorrect  int     `json:"lineage_chain_correct"`
	ExpectedFailCases    int     `json:"expected_fail_cases"`
	ExpectedFailObserved int     `json:"expected_fail_observed"`
}

// Aggregate computes overall metrics. Out-of-corpus cases (Ranking == nil) are
// excluded from ranking averages but included in leaks, latency and context.
func Aggregate(results []CaseResult) Metrics {
	m := Metrics{Cases: len(results)}
	var recall1Sum, recall3Sum, recall10Sum, mrrSum, ndcgSum float64
	latencies := make([]float64, 0, len(results))
	contexts := make([]float64, 0, len(results))
	var contextSum float64
	noiseCases := 0
	for _, r := range results {
		if r.OutOfCorpus {
			m.OutOfCorpusCases++
		} else if r.ExpectEmpty {
			m.ExpectEmptyCases++
		} else if r.Ranking != nil {
			m.RankingCases++
			recall1Sum += r.Ranking.RecallAt1
			recall3Sum += r.Ranking.RecallAt3
			recall10Sum += r.Ranking.RecallAt10
			mrrSum += r.Ranking.MRR
			ndcgSum += r.Ranking.NDCGAt10
		}
		if r.Leaked {
			m.Leaks++
		}
		m.ExpiredOrFutureLeaks += r.ExpiredOrFutureLeaks
		m.SupersededLeaks += r.SupersededLeaks
		if r.IsolationViolation {
			m.IsolationViolations++
		}
		if r.AbstentionLeak {
			m.AbstentionLeaks++
		}
		if r.AsOf {
			m.AsOfCases++
			if r.AsOfHit {
				m.AsOfHits++
			}
		}
		if r.Lineage {
			m.LineageCases++
			if r.LineageCorrect {
				m.LineageChainCorrect++
			}
		}
		if r.ExpectedFail {
			m.ExpectedFailCases++
			if r.ExpectedFailObserved {
				m.ExpectedFailObserved++
			}
		}
		if r.Ranking != nil {
			noiseCases++
			m.NoiseAt10Sum += r.NoiseAt10
		}
		if r.ContextBudgetChecked {
			m.ContextBudgetCases++
			if r.ContextBudgetViolation {
				m.ContextBudgetViolations++
			}
		}
		latencies = append(latencies, r.LatencyMs)
		contexts = append(contexts, float64(r.ContextTokens))
		contextSum += float64(r.ContextTokens)
	}
	if m.RankingCases > 0 {
		m.RecallAt1 = recall1Sum / float64(m.RankingCases)
		m.RecallAt3 = recall3Sum / float64(m.RankingCases)
		m.RecallAt10 = recall10Sum / float64(m.RankingCases)
		m.MRR = mrrSum / float64(m.RankingCases)
		m.NDCGAt10 = ndcgSum / float64(m.RankingCases)
	}
	m.LatencyMsP50 = PercentileNearestRank(latencies, 50)
	m.LatencyMsP95 = PercentileNearestRank(latencies, 95)
	if m.AsOfCases > 0 {
		m.AsOfAccuracy = float64(m.AsOfHits) / float64(m.AsOfCases)
	}
	if m.Cases > 0 {
		m.ContextTokensMean = contextSum / float64(m.Cases)
	}
	m.ContextTokensP50 = PercentileNearestRank(contexts, 50)
	m.ContextTokensP95 = PercentileNearestRank(contexts, 95)
	if noiseCases > 0 {
		m.NoiseAt10Mean = float64(m.NoiseAt10Sum) / float64(noiseCases)
	}
	return m
}

// SystemReport splits one system's metrics overall, by category, by primary
// language, by language x category, and for cross-lingual cases (overall and
// by category).
type SystemReport struct {
	Overall                Metrics                       `json:"overall"`
	ByCategory             map[string]Metrics            `json:"by_category"`
	ByLanguage             map[string]Metrics            `json:"by_language"`
	ByLanguageCategory     map[string]map[string]Metrics `json:"by_language_category"`
	CrossLingual           Metrics                       `json:"cross_lingual"`
	CrossLingualByCategory map[string]Metrics            `json:"cross_lingual_by_category"`
	BySet                  map[string]Metrics            `json:"by_set,omitempty"`
}

// AggregateSystem builds a full SystemReport from per-case results.
func AggregateSystem(results []CaseResult) SystemReport {
	report := SystemReport{
		Overall:                Aggregate(results),
		ByCategory:             make(map[string]Metrics),
		ByLanguage:             make(map[string]Metrics),
		ByLanguageCategory:     make(map[string]map[string]Metrics),
		CrossLingualByCategory: make(map[string]Metrics),
	}
	byCategory := make(map[string][]CaseResult)
	byLanguage := make(map[string][]CaseResult)
	byLanguageCategory := make(map[string]map[string][]CaseResult)
	crossByCategory := make(map[string][]CaseResult)
	bySet := make(map[string][]CaseResult)
	var cross []CaseResult
	for _, r := range results {
		byCategory[r.Category] = append(byCategory[r.Category], r)
		byLanguage[r.Lang] = append(byLanguage[r.Lang], r)
		if byLanguageCategory[r.Lang] == nil {
			byLanguageCategory[r.Lang] = make(map[string][]CaseResult)
		}
		byLanguageCategory[r.Lang][r.Category] = append(byLanguageCategory[r.Lang][r.Category], r)
		if r.Set != "" {
			bySet[r.Set] = append(bySet[r.Set], r)
		}
		if r.CrossLingual {
			cross = append(cross, r)
			crossByCategory[r.Category] = append(crossByCategory[r.Category], r)
		}
	}
	if len(bySet) > 0 {
		report.BySet = make(map[string]Metrics, len(bySet))
		for set, group := range bySet {
			report.BySet[set] = Aggregate(group)
		}
	}
	for category, group := range byCategory {
		report.ByCategory[category] = Aggregate(group)
	}
	for lang, group := range byLanguage {
		report.ByLanguage[lang] = Aggregate(group)
	}
	for lang, categories := range byLanguageCategory {
		report.ByLanguageCategory[lang] = make(map[string]Metrics, len(categories))
		for category, group := range categories {
			report.ByLanguageCategory[lang][category] = Aggregate(group)
		}
	}
	for category, group := range crossByCategory {
		report.CrossLingualByCategory[category] = Aggregate(group)
	}
	report.CrossLingual = Aggregate(cross)
	return report
}

// returnedDigest hashes ordered returned identity sets so repeat runs can
// compare exact returned IDs without storing full payloads.
func returnedDigest(returned [][]string) string {
	return returnedDigestWithLabels(returned, nil)
}

// returnedDigestWithLabels hashes returned identity sets using stable symbolic
// labels instead of runtime ULIDs (which are regenerated every repeat).
func returnedDigestWithLabels(returned [][]string, labels map[string]string) string {
	if len(returned) == 0 {
		return ""
	}
	var b strings.Builder
	for i, ids := range returned {
		if i > 0 {
			b.WriteByte(0x1e)
		}
		for j, id := range ids {
			if j > 0 {
				b.WriteByte(0x1f)
			}
			if label, ok := labels[id]; ok {
				b.WriteString(label)
			} else {
				b.WriteString(id)
			}
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func seedIDLabels(banks ...map[string]*resolvedSeed) map[string]string {
	labels := make(map[string]string)
	for i, refs := range banks {
		prefix := ""
		if i > 0 {
			prefix = "forbidden:"
		}
		for ref, resolved := range refs {
			if resolved == nil {
				continue
			}
			if resolved.primaryID != "" {
				labels[resolved.primaryID] = prefix + ref
			}
			if resolved.sourceEventID != "" {
				labels[resolved.sourceEventID] = prefix + ref + "#event"
			}
			for heading, ids := range resolved.headingIDs {
				for _, id := range ids {
					labels[id] = prefix + ref + "#" + heading
				}
			}
		}
	}
	return labels
}

// NoiseAt10 counts returned items within top-k that match no expected ref.
func NoiseAt10(expected, returned [][]string) int {
	limit := len(returned)
	if limit > TopK {
		limit = TopK
	}
	noise := 0
	for i := 0; i < limit; i++ {
		relevant := false
		for _, exp := range expected {
			if intersects(exp, returned[i]) {
				relevant = true
				break
			}
		}
		if !relevant {
			noise++
		}
	}
	return noise
}

// detectLeak reports whether any returned identity belongs to the forbidden
// bank identity set.
func detectLeak(returnedIdentities [][]string, forbidden map[string]struct{}) bool {
	for _, identities := range returnedIdentities {
		for _, id := range identities {
			if _, bad := forbidden[id]; bad {
				return true
			}
		}
	}
	return false
}
