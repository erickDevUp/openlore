package embeddings

import (
	"fmt"

	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/modelregistry"
)

// poolTokens reduces a token hidden-state sequence to one vector using the
// descriptor's pooling strategy. length is the number of real (non-padding)
// tokens at the start of tokens.
func poolTokens(tokens [][]float32, length int, pooling modelregistry.Pooling) ([]float32, error) {
	if length <= 0 || length > len(tokens) {
		return nil, fmt.Errorf("%w: invalid token span %d of %d", featureembeddings.ErrInvalidVector, length, len(tokens))
	}
	dim := len(tokens[0])
	if dim == 0 {
		return nil, fmt.Errorf("%w: empty hidden dimension", featureembeddings.ErrInvalidVector)
	}
	for i := 0; i < length; i++ {
		if len(tokens[i]) != dim {
			return nil, fmt.Errorf("%w: token %d hidden length %d, want %d", featureembeddings.ErrInvalidVector, i, len(tokens[i]), dim)
		}
	}
	switch pooling {
	case modelregistry.PoolingCLS:
		return append([]float32(nil), tokens[0]...), nil
	case modelregistry.PoolingLastToken:
		return append([]float32(nil), tokens[length-1]...), nil
	case modelregistry.PoolingMean:
		out := make([]float32, dim)
		for j := 0; j < length; j++ {
			for k, v := range tokens[j] {
				out[k] += v
			}
		}
		scale := float32(length)
		for k := range out {
			out[k] /= scale
		}
		return out, nil
	default:
		return nil, fmt.Errorf("embeddings: unsupported pooling %q", pooling)
	}
}
