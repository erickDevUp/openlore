package embeddings_test

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	featureembeddings "openlore/internal/features/embeddings"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/modelregistry"
)

func TestDefaultModelCacheDirEnvOverride(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "model-cache")
	t.Setenv("OPENLORE_MODEL_CACHE", dir)
	got, err := infraembeddings.DefaultModelCacheDir()
	if err != nil {
		t.Fatalf("DefaultModelCacheDir: %v", err)
	}
	if got != dir {
		t.Fatalf("DefaultModelCacheDir = %q, want %q", got, dir)
	}
}

func TestHugotEmbedderRejectsUnknownModelFile(t *testing.T) {
	defaultModel := modelregistry.Default()
	_, err := infraembeddings.NewHugotEmbedder(context.Background(), infraembeddings.HugotConfig{
		Model:     defaultModel.ID,
		CacheDir:  t.TempDir(),
		ModelFile: "onnx/not-a-candidate.onnx",
	})
	if err == nil {
		t.Fatal("unknown ModelFile loaded successfully, want error")
	}
	for _, want := range []string{"unknown ONNX candidate", "onnx/not-a-candidate.onnx", defaultModel.ID, "onnx/model.onnx", "onnx/model_quint8_avx2.onnx"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want substring %q", err.Error(), want)
		}
	}
}

func TestHugotEmbedderRealModel(t *testing.T) {
	if os.Getenv("OPENLORE_TEST_EMBEDDINGS") != "1" {
		t.Skip("set OPENLORE_TEST_EMBEDDINGS=1 to run the real-model embeddings test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	cacheDir, err := infraembeddings.DefaultModelCacheDir()
	if err != nil {
		t.Fatalf("DefaultModelCacheDir: %v", err)
	}
	start := time.Now()
	embedder, err := infraembeddings.NewHugotEmbedder(ctx, infraembeddings.HugotConfig{})
	if err != nil {
		t.Fatalf("NewHugotEmbedder: %v", err)
	}
	firstLoad := time.Since(start)
	defaultModel := modelregistry.Default()
	if embedder.Model() != defaultModel.ID || embedder.Dim() != defaultModel.Dim {
		t.Fatalf("embedder = %s/%d, want %s/%d", embedder.Model(), embedder.Dim(), defaultModel.ID, defaultModel.Dim)
	}

	passages := []string{
		"The cat is sleeping on the sofa.",
		"El gato está durmiendo en el sofá.",
		"Quantum chromodynamics describes the strong interaction between quarks.",
	}
	queryText := "Where is the cat resting?"
	passageStart := time.Now()
	vectors, err := embedder.EmbedPassages(ctx, passages)
	if err != nil {
		_ = embedder.Close()
		t.Fatalf("EmbedPassages: %v", err)
	}
	passageLatency := time.Since(passageStart)
	if len(vectors) != len(passages) {
		t.Fatalf("got %d passage vectors, want %d", len(vectors), len(passages))
	}
	for i, vec := range vectors {
		if len(vec) != defaultModel.Dim {
			t.Fatalf("passage vector %d dim = %d, want %d", i, len(vec), defaultModel.Dim)
		}
		n := norm(vec)
		if math.Abs(n-1) > 1e-4 {
			t.Fatalf("passage vector %d norm = %v, want 1", i, n)
		}
		if n := norm(featureembeddings.Normalize(vec)); math.Abs(n-1) > 1e-5 {
			t.Fatalf("re-normalized passage vector %d norm = %v", i, n)
		}
	}
	queryStart := time.Now()
	queryVec, err := embedder.EmbedQuery(ctx, queryText)
	if err != nil {
		_ = embedder.Close()
		t.Fatalf("EmbedQuery: %v", err)
	}
	queryLatency := time.Since(queryStart)
	if len(queryVec) != defaultModel.Dim {
		t.Fatalf("query vector dim = %d, want %d", len(queryVec), defaultModel.Dim)
	}
	if n := norm(queryVec); math.Abs(n-1) > 1e-4 {
		t.Fatalf("query vector norm = %v, want 1", n)
	}

	qEN := featureembeddings.Dot(queryVec, vectors[0])
	qES := featureembeddings.Dot(queryVec, vectors[1])
	qUnrelated := featureembeddings.Dot(queryVec, vectors[2])
	enES := featureembeddings.Dot(vectors[0], vectors[1])
	enUnrelated := featureembeddings.Dot(vectors[0], vectors[2])
	esUnrelated := featureembeddings.Dot(vectors[1], vectors[2])

	t.Logf("model=%s file=%s cache=%s load=%v", embedder.Model(), embedder.ModelFile(), cacheDir, firstLoad)
	t.Logf("dim=%d norms=%.6f/%.6f/%.6f queryNorm=%.6f",
		len(queryVec), norm(vectors[0]), norm(vectors[1]), norm(vectors[2]), norm(queryVec))
	t.Logf("latency: passages(batch=3)=%v (%.1f ms/text) query=%v", passageLatency, float64(passageLatency.Milliseconds())/3, queryLatency)
	t.Logf("cosine: q-en=%.4f q-es=%.4f q-unrelated=%.4f en-es=%.4f en-unrelated=%.4f es-unrelated=%.4f",
		qEN, qES, qUnrelated, enES, enUnrelated, esUnrelated)

	if !(qEN > qUnrelated+0.05 && qES > qUnrelated+0.05) {
		t.Fatalf("semantic query alignment failed: q-en=%.4f q-es=%.4f q-unrelated=%.4f", qEN, qES, qUnrelated)
	}
	if !(enES > enUnrelated+0.05 && enES > esUnrelated+0.05) {
		t.Fatalf("cross-lingual passage alignment failed: en-es=%.4f en-unrelated=%.4f es-unrelated=%.4f", enES, enUnrelated, esUnrelated)
	}

	if err := embedder.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := embedder.EmbedQuery(ctx, "after close"); err == nil {
		t.Fatal("EmbedQuery after Close succeeded, want error")
	}

	// Local cache reuse: reopening must load from the on-disk cache and produce
	// the same vector without re-downloading.
	cacheModelDir := strings.ReplaceAll(defaultModel.ID, "/", "_")
	required := []string{
		filepath.Join(cacheDir, cacheModelDir, filepath.FromSlash(embedder.ModelFile())),
		filepath.Join(cacheDir, cacheModelDir, "config.json"),
		filepath.Join(cacheDir, cacheModelDir, "tokenizer.json"),
	}
	for _, path := range required {
		if info, err := os.Stat(path); err != nil || info.IsDir() || info.Size() == 0 {
			t.Fatalf("cached model file missing/empty: %s (%v)", path, err)
		}
	}
	reopenStart := time.Now()
	reused, err := infraembeddings.NewHugotEmbedder(ctx, infraembeddings.HugotConfig{ModelFile: embedder.ModelFile()})
	if err != nil {
		t.Fatalf("reopen NewHugotEmbedder: %v", err)
	}
	reopenLoad := time.Since(reopenStart)
	reusedVec, err := reused.EmbedQuery(ctx, queryText)
	if err != nil {
		_ = reused.Close()
		t.Fatalf("reused EmbedQuery: %v", err)
	}
	if err := reused.Close(); err != nil {
		t.Fatalf("reused Close: %v", err)
	}
	reuseDot := featureembeddings.Dot(queryVec, reusedVec)
	if math.Abs(reuseDot-1) > 1e-5 {
		t.Fatalf("cache-reused query dot = %v, want 1", reuseDot)
	}
	t.Logf("offline cache reuse: files present, reopen load=%v reused query dot=%.6f", reopenLoad, reuseDot)
}
