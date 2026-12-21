package evals

import (
	"context"
	"fmt"
	"sort"
	"unicode/utf8"

	featureembeddings "openlore/internal/features/embeddings"
)

// cachedEmbedder memoizes passage embeddings by exact text for the duration
// of one eval run. Queries always call the underlying model so retrieval
// latency still includes real query embedding. Underlying calls are grouped
// by similar length to avoid padding short chunks to the longest chunk.
type cachedEmbedder struct {
	inner     featureembeddings.Embedder
	model     string
	dim       int
	modelFile string
	passages  map[string][]float32
}

func newCachedEmbedder(inner featureembeddings.Embedder) *cachedEmbedder {
	c := &cachedEmbedder{
		inner:    inner,
		model:    inner.Model(),
		dim:      inner.Dim(),
		passages: make(map[string][]float32),
	}
	if reporter, ok := inner.(interface{ ModelFile() string }); ok {
		c.modelFile = reporter.ModelFile()
	}
	return c
}

func (c *cachedEmbedder) Model() string     { return c.model }
func (c *cachedEmbedder) Dim() int          { return c.dim }
func (c *cachedEmbedder) ModelFile() string { return c.modelFile }

func (c *cachedEmbedder) EmbedPassages(ctx context.Context, texts []string) ([][]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := make([][]float32, len(texts))
	var missing []string
	missingIndex := make(map[string]int)
	for i, text := range texts {
		if cached, ok := c.passages[text]; ok {
			out[i] = append([]float32(nil), cached...)
			continue
		}
		if _, ok := missingIndex[text]; !ok {
			missingIndex[text] = len(missing)
			missing = append(missing, text)
		}
	}
	if len(missing) > 0 {
		vectors, err := c.embedMissing(ctx, missing)
		if err != nil {
			return nil, err
		}
		for text, idx := range missingIndex {
			c.passages[text] = append([]float32(nil), vectors[idx]...)
		}
		for i, text := range texts {
			if out[i] != nil {
				continue
			}
			out[i] = append([]float32(nil), c.passages[text]...)
		}
	}
	return out, nil
}

func (c *cachedEmbedder) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	return c.inner.EmbedQuery(ctx, text)
}

type lengthText struct {
	index int
	text  string
	runes int
}

func (c *cachedEmbedder) embedMissing(ctx context.Context, missing []string) ([][]float32, error) {
	items := make([]lengthText, len(missing))
	for i, text := range missing {
		items[i] = lengthText{index: i, text: text, runes: utf8.RuneCountInString(text)}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].runes != items[j].runes {
			return items[i].runes < items[j].runes
		}
		return items[i].index < items[j].index
	})
	out := make([][]float32, len(missing))
	for start := 0; start < len(items); {
		end := start + 1
		limit := items[start].runes + items[start].runes/2 + 8 // <= ~1.5x length
		for end < len(items) && end-start < 8 && items[end].runes <= limit {
			end++
		}
		batch := make([]string, end-start)
		for i := start; i < end; i++ {
			batch[i-start] = items[i].text
		}
		vectors, err := c.inner.EmbedPassages(ctx, batch)
		if err != nil {
			return nil, err
		}
		if len(vectors) != len(batch) {
			return nil, fmt.Errorf("evals: cached embedder got %d vectors for %d passages", len(vectors), len(batch))
		}
		for i := start; i < end; i++ {
			vec := vectors[i-start]
			if err := featureembeddings.ValidateVector(vec, c.dim); err != nil {
				return nil, fmt.Errorf("evals: cached embedder vector for passage %d: %w", items[i].index, err)
			}
			out[items[i].index] = append([]float32(nil), vec...)
		}
		start = end
	}
	return out, nil
}
