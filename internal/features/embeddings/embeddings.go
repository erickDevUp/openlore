package embeddings

import (
	"context"
	"errors"
	"fmt"
	"math"
)

var (
	ErrNotConfigured = errors.New("embeddings not configured")
	ErrModelMismatch = errors.New("embedding model mismatch")
	ErrInvalidVector = errors.New("invalid embedding vector")
)

const (
	// E5SmallModel is the V1 default embeddings model (384 dimensions).
	E5SmallModel = "intfloat/multilingual-e5-small"
	E5SmallDim   = 384
)

// Embedder turns text into L2-normalized float32 vectors. EmbedPassages
// prefixes documents/chunks/memories with the E5 passage prefix and EmbedQuery
// prefixes queries with the E5 query prefix.
type Embedder interface {
	Model() string
	Dim() int
	EmbedPassages(ctx context.Context, texts []string) ([][]float32, error)
	EmbedQuery(ctx context.Context, text string) ([]float32, error)
}

// ReindexResult reports how many current rows were embedded for a bank.
type ReindexResult struct {
	Memories int `json:"memories"`
	Chunks   int `json:"chunks"`
}

// Reindexer rebuilds all active-model embeddings of a bank.
type Reindexer interface {
	ReindexBank(ctx context.Context, bankID string) (ReindexResult, error)
}

// Normalize returns an L2-normalized copy of v. A zero vector stays zero.
func Normalize(v []float32) []float32 {
	out := make([]float32, len(v))
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	norm := math.Sqrt(sum)
	if norm == 0 {
		copy(out, v)
		return out
	}
	for i, x := range v {
		out[i] = float32(float64(x) / norm)
	}
	return out
}

// Dot returns the dot product of two equal-length vectors.
func Dot(a, b []float32) float64 {
	var sum float64
	for i := 0; i < len(a) && i < len(b); i++ {
		sum += float64(a[i]) * float64(b[i])
	}
	return sum
}

// ValidateVector checks dimension, finiteness and non-zero norm.
func ValidateVector(v []float32, dim int) error {
	if dim <= 0 || len(v) != dim {
		return fmt.Errorf("%w: vector length %d, want %d", ErrInvalidVector, len(v), dim)
	}
	var sum float64
	for i, x := range v {
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return fmt.Errorf("%w: component %d is not finite", ErrInvalidVector, i)
		}
		sum += f * f
	}
	if sum == 0 {
		return fmt.Errorf("%w: vector is zero", ErrInvalidVector)
	}
	return nil
}
