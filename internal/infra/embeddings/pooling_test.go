package embeddings

import (
	"errors"
	"math"
	"testing"

	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/modelregistry"
)

func TestPoolTokensMeanCLSLastToken(t *testing.T) {
	tokens := [][]float32{
		{1, 0, 0},
		{3, 4, 0},
		{5, 2, 10},
		{100, 200, 300}, // padding position beyond length
	}
	length := 3

	cls, err := poolTokens(tokens, length, modelregistry.PoolingCLS)
	if err != nil {
		t.Fatalf("cls: %v", err)
	}
	assertVector(t, "cls", cls, []float32{1, 0, 0})

	last, err := poolTokens(tokens, length, modelregistry.PoolingLastToken)
	if err != nil {
		t.Fatalf("last-token: %v", err)
	}
	assertVector(t, "last-token", last, []float32{5, 2, 10})

	mean, err := poolTokens(tokens, length, modelregistry.PoolingMean)
	if err != nil {
		t.Fatalf("mean: %v", err)
	}
	assertVector(t, "mean", mean, []float32{3, 2, 10.0 / 3.0})
}

func TestPoolTokensErrors(t *testing.T) {
	tokens := [][]float32{{1, 2}, {3, 4}}
	cases := []struct {
		name    string
		tokens  [][]float32
		length  int
		pooling modelregistry.Pooling
	}{
		{"zero length", tokens, 0, modelregistry.PoolingMean},
		{"length exceeds tokens", tokens, 3, modelregistry.PoolingMean},
		{"empty tokens", nil, 1, modelregistry.PoolingMean},
		{"empty hidden dim", [][]float32{{}, {}}, 1, modelregistry.PoolingCLS},
		{"inconsistent dim", [][]float32{{1, 2}, {3}}, 2, modelregistry.PoolingMean},
		{"unknown pooling", tokens, 2, modelregistry.Pooling("max")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := poolTokens(tc.tokens, tc.length, tc.pooling); err == nil {
				t.Fatalf("poolTokens(%s) succeeded, want error", tc.name)
			} else if tc.name != "unknown pooling" && !errors.Is(err, featureembeddings.ErrInvalidVector) {
				t.Fatalf("poolTokens(%s) error = %v, want ErrInvalidVector", tc.name, err)
			}
		})
	}
}

func assertVector(t *testing.T, name string, got, want []float32) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s length = %d, want %d", name, len(got), len(want))
	}
	for i := range want {
		if math.Abs(float64(got[i]-want[i])) > 1e-6 {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
	}
}
