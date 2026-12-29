package sqlite

import (
	"fmt"
	"math"
	"testing"
)

// TestFuseKBRanksUsesRRFK20 pins the RRF rank constant at k=20 and the
// ordering it produces, which differs from the previous k=60 at these ranks.
func TestFuseKBRanksUsesRRFK20(t *testing.T) {
	const (
		rankOne  = 1
		rankLast = 23
	)
	lexical := make([]kbScored, 0, rankLast)
	semantic := make([]kbScored, 0, rankLast)
	for i := 0; i < rankLast; i++ {
		id := fmt.Sprintf("l%d", i)
		if i == 0 {
			id = "a"
		} else if i == rankLast-1 {
			id = "b"
		}
		lexical = append(lexical, kbScored{id: id, score: float64(rankLast - i)})
	}
	for i := 0; i < rankLast; i++ {
		id := fmt.Sprintf("s%d", i)
		if i == rankLast-1 {
			id = "b"
		}
		semantic = append(semantic, kbScored{id: id, score: float64(rankLast - i)})
	}
	scores := make(map[string]float64)
	details := make(map[string]kbDetail)
	fuseKBRanks(lexical, scores, details)
	fuseKBRanks(semantic, scores, details)

	wantA := 1.0 / (20.0 + rankOne)
	wantB := 2.0 / (20.0 + rankLast)
	if math.Abs(scores["a"]-wantA) > 1e-12 {
		t.Fatalf("score(a) = %v, want %v", scores["a"], wantA)
	}
	if math.Abs(scores["b"]-wantB) > 1e-12 {
		t.Fatalf("score(b) = %v, want %v", scores["b"], wantB)
	}
	if scores["a"] <= scores["b"] {
		t.Fatalf("score(a) = %v, want > score(b) = %v at k=20", scores["a"], scores["b"])
	}
	if 1.0/(60.0+rankOne) >= 2.0/(60.0+rankLast) {
		t.Fatalf("test ranks must distinguish k=20 from k=60")
	}
}
