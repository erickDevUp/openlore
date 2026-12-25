package embeddings

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"openlore/internal/modelregistry"
)

const graniteID = "ibm-granite/granite-embedding-97m-multilingual-r2"

func TestResolveDescriptor(t *testing.T) {
	d, err := resolveDescriptor("")
	if err != nil {
		t.Fatalf("resolveDescriptor empty: %v", err)
	}
	if d.ID != modelregistry.Default().ID {
		t.Fatalf("default descriptor = %q, want %q", d.ID, modelregistry.Default().ID)
	}
	g, err := resolveDescriptor(graniteID)
	if err != nil {
		t.Fatalf("resolveDescriptor granite: %v", err)
	}
	if g.ID != graniteID || g.Pooling != modelregistry.PoolingCLS {
		t.Fatalf("granite descriptor = %+v", g)
	}
	_, err = resolveDescriptor("unknown/model")
	if !errors.Is(err, modelregistry.ErrUnknownModel) {
		t.Fatalf("resolveDescriptor unknown error = %v, want ErrUnknownModel", err)
	}
	for _, id := range modelregistry.IDs() {
		if !strings.Contains(err.Error(), id) {
			t.Errorf("unknown model error = %q, want registered id %q", err, id)
		}
	}
}

func TestModelCandidatesAndCachePath(t *testing.T) {
	e5, err := modelregistry.Lookup("intfloat/multilingual-e5-small")
	if err != nil {
		t.Fatalf("Lookup e5: %v", err)
	}
	if modelregistry.Default().ID != graniteID {
		t.Fatalf("default model = %q, want %q", modelregistry.Default().ID, graniteID)
	}
	if got := modelCandidates(e5, ""); len(got) != 2 || got[0] != "onnx/model.onnx" || got[1] != "onnx/model_qint8_avx512_vnni.onnx" {
		t.Fatalf("e5 candidates = %v", got)
	}
	if got := modelCandidates(e5, "onnx/custom.onnx"); len(got) != 1 || got[0] != "onnx/custom.onnx" {
		t.Fatalf("override candidates = %v", got)
	}
	granite, err := modelregistry.Lookup(graniteID)
	if err != nil {
		t.Fatalf("Lookup granite: %v", err)
	}
	if got := modelCandidates(granite, ""); len(got) != 2 || got[0] != "onnx/model.onnx" || got[1] != "onnx/model_quint8_avx2.onnx" {
		t.Fatalf("granite candidates = %v", got)
	}
	if got := modelCacheDir("/cache", e5.ID); got != filepath.Join("/cache", "intfloat_multilingual-e5-small") {
		t.Fatalf("e5 cache dir = %q", got)
	}
	if got := modelCacheDir("/cache", granite.ID); got != filepath.Join("/cache", "ibm-granite_granite-embedding-97m-multilingual-r2") {
		t.Fatalf("granite cache dir = %q", got)
	}
	if got := pipelineName(e5); got != "openlore-e5-small" {
		t.Fatalf("e5 pipeline name = %q", got)
	}
	if got := pipelineName(granite); got != "openlore-granite-embedding-97m-multilingual-r2" {
		t.Fatalf("granite pipeline name = %q", got)
	}
}

func TestNewHugotEmbedderUnknownModelFailsBeforeCache(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "cache-must-not-exist")
	_, err := NewHugotEmbedder(context.Background(), HugotConfig{Model: "unknown/model", CacheDir: cacheDir})
	if err == nil {
		t.Fatal("NewHugotEmbedder unknown model succeeded")
	}
	if !errors.Is(err, modelregistry.ErrUnknownModel) {
		t.Fatalf("error = %v, want ErrUnknownModel", err)
	}
	for _, id := range modelregistry.IDs() {
		if !strings.Contains(err.Error(), id) {
			t.Errorf("error = %q, want registered id %q", err, id)
		}
	}
	if _, statErr := os.Stat(cacheDir); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("unknown model touched cache dir: %v", statErr)
	}
}
