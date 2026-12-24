package embeddings_test

import (
	"context"
	"errors"
	"math"
	"testing"

	featureembeddings "openlore/internal/features/embeddings"
	infraembeddings "openlore/internal/infra/embeddings"
)

func norm(v []float32) float64 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum)
}

func TestFakeEmbedderDeterministicNormalizedAndPrefixed(t *testing.T) {
	fake, err := infraembeddings.NewFakeEmbedder("fake-embedder", 8)
	if err != nil {
		t.Fatalf("NewFakeEmbedder: %v", err)
	}
	if fake.Model() != "fake-embedder" || fake.Dim() != 8 {
		t.Fatalf("metadata = %s/%d, want fake-embedder/8", fake.Model(), fake.Dim())
	}
	ctx := context.Background()

	passages, err := fake.EmbedPassages(ctx, []string{"hola mundo", "hola mundo", "otra frase"})
	if err != nil {
		t.Fatalf("EmbedPassages: %v", err)
	}
	if len(passages) != 3 {
		t.Fatalf("got %d vectors, want 3", len(passages))
	}
	for i, v := range passages {
		if len(v) != 8 {
			t.Fatalf("vector %d len = %d, want 8", i, len(v))
		}
		if n := norm(v); math.Abs(n-1) > 1e-5 {
			t.Fatalf("vector %d norm = %v, want 1", i, n)
		}
	}
	for i := range passages[0] {
		if passages[0][i] != passages[1][i] {
			t.Fatalf("same text gave different vectors: %v vs %v", passages[0], passages[1])
		}
	}
	diff := false
	for i := range passages[0] {
		if passages[0][i] != passages[2][i] {
			diff = true
			break
		}
	}
	if !diff {
		t.Fatalf("different text gave identical vectors: %v", passages[0])
	}

	passageSingle, err := fake.EmbedPassages(ctx, []string{"mismo texto"})
	if err != nil {
		t.Fatalf("EmbedPassages single: %v", err)
	}
	queryVec, err := fake.EmbedQuery(ctx, "mismo texto")
	if err != nil {
		t.Fatalf("EmbedQuery: %v", err)
	}
	if len(queryVec) != 8 || math.Abs(norm(queryVec)-1) > 1e-5 {
		t.Fatalf("query vector = %v (norm %v), want dim 8 norm 1", queryVec, norm(queryVec))
	}
	same := true
	for i := range queryVec {
		if queryVec[i] != passageSingle[0][i] {
			same = false
			break
		}
	}
	if same {
		t.Fatalf("query and passage vectors for same raw text should differ via query/passage distinction: %v", passageSingle[0])
	}
	pCalls, qCalls := fake.CallCounts()
	if pCalls != 2 || qCalls != 1 {
		t.Fatalf("call counts = passages:%d queries:%d, want 2/1", pCalls, qCalls)
	}
}

func TestFakeEmbedderOverridesNormalizeAndValidate(t *testing.T) {
	fake, err := infraembeddings.NewFakeEmbedder("fake-embedder", 3)
	if err != nil {
		t.Fatalf("NewFakeEmbedder: %v", err)
	}
	if _, err := infraembeddings.NewFakeEmbedder("", 0); err == nil {
		t.Fatal("expected error for zero dim")
	}
	if err := fake.SetPassageVector("doc", []float32{3, 4, 0}); err != nil {
		t.Fatalf("SetPassageVector: %v", err)
	}
	if err := fake.SetQueryVector("query", []float32{0, 0, 5}); err != nil {
		t.Fatalf("SetQueryVector: %v", err)
	}
	passages, err := fake.EmbedPassages(context.Background(), []string{"doc"})
	if err != nil {
		t.Fatalf("EmbedPassages: %v", err)
	}
	want := []float32{0.6, 0.8, 0}
	for i := range want {
		if math.Abs(float64(passages[0][i]-want[i])) > 1e-5 {
			t.Fatalf("passage vector = %v, want %v", passages[0], want)
		}
	}
	q, err := fake.EmbedQuery(context.Background(), "query")
	if err != nil {
		t.Fatalf("EmbedQuery: %v", err)
	}
	if math.Abs(float64(q[2]-1)) > 1e-5 {
		t.Fatalf("query vector = %v, want [0 0 1]", q)
	}
	if err := fake.SetPassageVector("bad", []float32{1, 2}); !errors.Is(err, featureembeddings.ErrInvalidVector) {
		t.Fatalf("bad vector length error = %v, want ErrInvalidVector", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := fake.EmbedQuery(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled EmbedQuery error = %v, want context.Canceled", err)
	}
}

func TestVectorHelpers(t *testing.T) {
	v := featureembeddings.Normalize([]float32{3, 4})
	if math.Abs(float64(v[0]-0.6)) > 1e-5 || math.Abs(float64(v[1]-0.8)) > 1e-5 {
		t.Fatalf("Normalize([3,4]) = %v, want [0.6,0.8]", v)
	}
	if n := featureembeddings.Dot([]float32{1, 0}, []float32{1, 0}); math.Abs(n-1) > 1e-9 {
		t.Fatalf("Dot = %v, want 1", n)
	}
	if err := featureembeddings.ValidateVector([]float32{1, 2}, 2); err != nil {
		t.Fatalf("ValidateVector valid: %v", err)
	}
	if err := featureembeddings.ValidateVector([]float32{1}, 2); !errors.Is(err, featureembeddings.ErrInvalidVector) {
		t.Fatalf("ValidateVector wrong dim error = %v, want ErrInvalidVector", err)
	}
}
