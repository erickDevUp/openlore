package embeddings

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"

	featureembeddings "openlore/internal/features/embeddings"
)

// FakeEmbedder is a deterministic, offline Embedder for tests. It hashes
// query/passage prefixed tokens into dim buckets, supports explicit vector
// overrides and counts EmbedPassages/EmbedQuery invocations.
type FakeEmbedder struct {
	mu               sync.Mutex
	model            string
	dim              int
	passageOverrides map[string][]float32
	queryOverrides   map[string][]float32
	passageCalls     int
	queryCalls       int
}

func NewFakeEmbedder(model string, dim int) (*FakeEmbedder, error) {
	if strings.TrimSpace(model) == "" {
		return nil, fmt.Errorf("fake embedder: model must be non-empty")
	}
	if dim <= 0 {
		return nil, fmt.Errorf("fake embedder: dim must be positive")
	}
	return &FakeEmbedder{
		model:            model,
		dim:              dim,
		passageOverrides: make(map[string][]float32),
		queryOverrides:   make(map[string][]float32),
	}, nil
}

func (f *FakeEmbedder) Model() string { return f.model }
func (f *FakeEmbedder) Dim() int      { return f.dim }

// SetPassageVector sets the normalized vector returned for a raw passage text
// (without the model's passage prefix).
func (f *FakeEmbedder) SetPassageVector(text string, vector []float32) error {
	return f.setOverride(f.passageOverrides, text, vector)
}

// SetQueryVector sets the normalized vector returned for a raw query text
// (without the model's query prefix).
func (f *FakeEmbedder) SetQueryVector(text string, vector []float32) error {
	return f.setOverride(f.queryOverrides, text, vector)
}

func (f *FakeEmbedder) setOverride(target map[string][]float32, text string, vector []float32) error {
	if err := featureembeddings.ValidateVector(vector, f.dim); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	target[text] = featureembeddings.Normalize(vector)
	return nil
}

// CallCounts returns the number of EmbedPassages and EmbedQuery invocations.
func (f *FakeEmbedder) CallCounts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.passageCalls, f.queryCalls
}

func (f *FakeEmbedder) EmbedPassages(ctx context.Context, texts []string) ([][]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.passageCalls++
	out := make([][]float32, len(texts))
	for i, text := range texts {
		if v, ok := f.passageOverrides[text]; ok {
			out[i] = append([]float32(nil), v...)
			continue
		}
		out[i] = f.hashVector("p", text)
	}
	return out, nil
}

func (f *FakeEmbedder) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queryCalls++
	if v, ok := f.queryOverrides[text]; ok {
		return append([]float32(nil), v...), nil
	}
	return f.hashVector("q", text), nil
}

func (f *FakeEmbedder) hashVector(prefix, text string) []float32 {
	vec := make([]float32, f.dim)
	addHash := func(seed string, delta float32) {
		h := fnv.New64a()
		_, _ = h.Write([]byte(seed))
		sum := h.Sum64()
		bucket := sum % uint64(f.dim)
		if sum>>63 == 1 {
			vec[bucket] -= delta
		} else {
			vec[bucket] += delta
		}
	}
	addHash(prefix+":"+text, 1)
	for _, token := range strings.Fields(strings.ToLower(text)) {
		addHash(prefix+":"+token, 1)
	}
	if err := featureembeddings.ValidateVector(vec, f.dim); err != nil {
		vec[0] = 1
	}
	return featureembeddings.Normalize(vec)
}
