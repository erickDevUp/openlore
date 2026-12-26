package recalleval

import (
	"math"
	"sort"
)

// CharStats summarizes reply sizes (sum of returned message text characters).
type CharStats struct {
	Mean               float64 `json:"mean"`
	P50                float64 `json:"p50"`
	P95                float64 `json:"p95"`
	Min                int     `json:"min"`
	Max                int     `json:"max"`
	TokensPerQueryMean float64 `json:"tokens_per_query_mean"`
	TokensPerQueryP50  float64 `json:"tokens_per_query_p50"`
	TokensPerQueryP95  float64 `json:"tokens_per_query_p95"`
}

// CharStatsFromValues computes reply-size statistics. p50 uses Python
// statistics.median (average of the two middle values for even n) to match
// score.py; p95 is nearest-rank.
func CharStatsFromValues(values []int) CharStats {
	if len(values) == 0 {
		return CharStats{}
	}
	sorted := append([]int(nil), values...)
	sort.Ints(sorted)
	n := len(sorted)
	floats := make([]float64, n)
	sum := 0.0
	for i, v := range sorted {
		floats[i] = float64(v)
		sum += float64(v)
	}
	var p50 float64
	if n%2 == 1 {
		p50 = floats[n/2]
	} else {
		p50 = (floats[n/2-1] + floats[n/2]) / 2
	}
	p95 := nearestRank(floats, 95)
	mean := sum / float64(n)
	return CharStats{
		Mean:               mean,
		P50:                p50,
		P95:                p95,
		Min:                sorted[0],
		Max:                sorted[n-1],
		TokensPerQueryMean: mean / 4,
		TokensPerQueryP50:  p50 / 4,
		TokensPerQueryP95:  p95 / 4,
	}
}

func meanFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// nearestRank returns the nearest-rank p-th percentile (p in 0..100) of a
// sorted slice.
func nearestRank(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	idx := int(math.Ceil(p/100*float64(n))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= n {
		idx = n - 1
	}
	return sorted[idx]
}
