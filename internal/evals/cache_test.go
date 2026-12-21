package evals

import (
	"context"
	"math"
	"testing"

	featureembeddings "openlore/internal/features/embeddings"
	infraembeddings "openlore/internal/infra/embeddings"
)

type modelFileEmbedder struct {
	*infraembeddings.FakeEmbedder
	file string
}

func (m modelFileEmbedder) ModelFile() string { return m.file }

func vectorsEqual(t *testing.T, name string, got, want []float32) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s length = %d, want %d", name, len(got), len(want))
	}
	for i := range got {
		if math.Abs(float64(got[i]-want[i])) > 1e-6 {
			t.Fatalf("%s[%d] = %v, want %v", name, i, got[i], want[i])
		}
	}
}

func TestCachedEmbedderMemoizesPassagesAndGroupsByLength(t *testing.T) {
	fake, err := infraembeddings.NewFakeEmbedder("fake-cache", 8)
	if err != nil {
		t.Fatalf("NewFakeEmbedder: %v", err)
	}
	inner := modelFileEmbedder{FakeEmbedder: fake, file: "onnx/model.onnx"}
	cached := newCachedEmbedder(inner)
	ctx := context.Background()
	if cached.Model() != "fake-cache" || cached.Dim() != 8 || cached.ModelFile() != "onnx/model.onnx" {
		t.Fatalf("cached metadata = %s/%d/%s", cached.Model(), cached.Dim(), cached.ModelFile())
	}

	texts := []string{
		"un texto bastante largo para el primer chunk de prueba",
		"corto",
		"otro corto distinto",
	}
	got, err := cached.EmbedPassages(ctx, texts)
	if err != nil {
		t.Fatalf("EmbedPassages first: %v", err)
	}
	if len(got) != len(texts) {
		t.Fatalf("vectors = %d, want %d", len(got), len(texts))
	}
	reference, err := infraembeddings.NewFakeEmbedder("fake-cache", 8)
	if err != nil {
		t.Fatalf("reference fake: %v", err)
	}
	for i, text := range texts {
		want, err := reference.EmbedPassages(ctx, []string{text})
		if err != nil {
			t.Fatalf("reference passage %d: %v", i, err)
		}
		vectorsEqual(t, "first passage", got[i], want[0])
	}

	pCallsBefore, qCallsBefore := fake.CallCounts()
	again, err := cached.EmbedPassages(ctx, []string{texts[2], texts[1]})
	if err != nil {
		t.Fatalf("EmbedPassages cached: %v", err)
	}
	vectorsEqual(t, "cached text2", again[0], got[2])
	vectorsEqual(t, "cached text1", again[1], got[1])
	pCallsAfter, qCallsAfter := fake.CallCounts()
	if pCallsAfter != pCallsBefore || qCallsAfter != qCallsBefore {
		t.Fatalf("cached call reached inner: passage calls %d->%d queries %d->%d", pCallsBefore, pCallsAfter, qCallsBefore, qCallsAfter)
	}

	newLong := "un nuevo texto muy largo con muchas palabras para forzar otro grupo"
	mixed, err := cached.EmbedPassages(ctx, []string{newLong, texts[0], "abc"})
	if err != nil {
		t.Fatalf("EmbedPassages mixed: %v", err)
	}
	for i, text := range []string{newLong, texts[0], "abc"} {
		want, err := reference.EmbedPassages(ctx, []string{text})
		if err != nil {
			t.Fatalf("reference mixed %d: %v", i, err)
		}
		vectorsEqual(t, "mixed vector", mixed[i], want[0])
	}
	vectorsEqual(t, "mixed reused cached", mixed[1], got[0])
	if _, qCalls := fake.CallCounts(); qCalls != qCallsBefore {
		t.Fatalf("passage embed changed query call count")
	}

	if _, err := cached.EmbedQuery(ctx, "q"); err != nil {
		t.Fatalf("EmbedQuery: %v", err)
	}
	if _, err := cached.EmbedQuery(ctx, "q"); err != nil {
		t.Fatalf("EmbedQuery repeat: %v", err)
	}
	_, qCallsAfterQueries := fake.CallCounts()
	if qCallsAfterQueries != qCallsAfter+2 {
		t.Fatalf("query calls = %d, want %d (queries must not be cached)", qCallsAfterQueries, qCallsAfter+2)
	}

	// Duplicate text in one batch is embedded once and returned in every slot.
	pBefore, _ := fake.CallCounts()
	dup, err := cached.EmbedPassages(ctx, []string{"texto duplicado nuevo", "texto duplicado nuevo"})
	if err != nil {
		t.Fatalf("EmbedPassages duplicates: %v", err)
	}
	vectorsEqual(t, "dup 0", dup[0], dup[1])
	if pAfter, _ := fake.CallCounts(); pAfter <= pBefore {
		t.Fatalf("new duplicate passage did not call inner")
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := cached.EmbedPassages(canceled, []string{"x"}); err == nil {
		t.Fatal("canceled EmbedPassages error = nil")
	}
}

var _ featureembeddings.Embedder = (*cachedEmbedder)(nil)
