package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/modelregistry"
)

const graniteModelID = "ibm-granite/granite-embedding-97m-multilingual-r2"

func TestResolveBankEmbeddingGuard(t *testing.T) {
	defaultModel := modelregistry.Default()

	desc, err := resolveBankEmbedding(&banks.EmbeddingConfig{Model: defaultModel.ID, Dim: defaultModel.Dim}, "b")
	if err != nil || desc.ID != defaultModel.ID {
		t.Fatalf("default guard = %+v, %v", desc, err)
	}
	granite, err := modelregistry.Lookup(graniteModelID)
	if err != nil {
		t.Fatalf("Lookup granite: %v", err)
	}
	desc, err = resolveBankEmbedding(&banks.EmbeddingConfig{Model: granite.ID, Dim: granite.Dim}, "b")
	if err != nil || desc.ID != granite.ID {
		t.Fatalf("granite guard = %+v, %v", desc, err)
	}
	if _, err := resolveBankEmbedding(&banks.EmbeddingConfig{Model: "other/model", Dim: 8}, "badbank"); err == nil {
		t.Fatal("unregistered model passed guard")
	} else {
		msg := err.Error()
		for _, want := range []string{"unsupported embedding model", "other/model", "openlore bank set-embedding --clear", defaultModel.ID, granite.ID} {
			if !strings.Contains(msg, want) {
				t.Errorf("unregistered model error = %q, want substring %q", msg, want)
			}
		}
	}
	if _, err := resolveBankEmbedding(&banks.EmbeddingConfig{Model: defaultModel.ID, Dim: defaultModel.Dim + 1}, "dimbank"); err == nil {
		t.Fatal("dim mismatch passed guard")
	} else {
		msg := err.Error()
		for _, want := range []string{"expects dim", "config has dim", "openlore bank set-embedding --clear"} {
			if !strings.Contains(msg, want) {
				t.Errorf("dim mismatch error = %q, want substring %q", msg, want)
			}
		}
	}
}

func TestBankSetEmbeddingSelectsRegisteredModel(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "granite.db")
	bankID := seedEmbeddingFixture(t, dbPath, "granitebank")
	var gotModel string
	loader := func(_ context.Context, model string) (featureembeddings.Embedder, func() error, error) {
		gotModel = model
		desc, err := modelregistry.Lookup(model)
		if err != nil {
			return nil, nil, err
		}
		fake, err := infraembeddings.NewFakeEmbedder(desc.ID, desc.Dim)
		if err != nil {
			return nil, nil, err
		}
		return fake, func() error { return nil }, nil
	}

	out, code := runBankEmbedding(t, loader, "--db", dbPath, "--bank", "granitebank", "--model", graniteModelID)
	if code != 0 {
		t.Fatalf("set-embedding granite exit = %d:\n%s", code, out)
	}
	if gotModel != graniteModelID {
		t.Fatalf("loader model = %q, want %q", gotModel, graniteModelID)
	}
	want := `openlore: bank "granitebank": embeddings enabled (ibm-granite/granite-embedding-97m-multilingual-r2, 384); indexed 1 memories, 1 chunks`
	if strings.TrimSpace(out) != want {
		t.Fatalf("granite output = %q, want %q", out, want)
	}
	model, dim, total, memories := readBankEmbeddingState(t, dbPath, bankID)
	if model == nil || *model != graniteModelID || dim != 384 || total != 2 || memories != 1 {
		t.Fatalf("granite state = model %v dim %d total %d memories %d", model, dim, total, memories)
	}

	// Unknown --model fails clearly before loading anything or touching state.
	out, code = runBankEmbedding(t, mustNotLoadEmbedder(t), "--db", dbPath, "--bank", "granitebank", "--model", "unknown/model")
	if code == 0 {
		t.Fatalf("unknown model exit = 0:\n%s", out)
	}
	for _, want := range []string{"unknown/model", "openlore bank set-embedding:", modelregistry.Default().ID, graniteModelID} {
		if !strings.Contains(out, want) {
			t.Errorf("unknown model output = %q, want substring %q", out, want)
		}
	}
	model, dim, _, _ = readBankEmbeddingState(t, dbPath, bankID)
	if model == nil || *model != graniteModelID || dim != 384 {
		t.Fatalf("state after failed unknown model = %v/%d, want granite/384", model, dim)
	}
}

func TestBankSetEmbeddingSelectsE5Alternative(t *testing.T) {
	const e5ModelID = "intfloat/multilingual-e5-small"
	dbPath := filepath.Join(t.TempDir(), "e5.db")
	bankID := seedEmbeddingFixture(t, dbPath, "e5bank")
	var gotModel string
	loader := func(_ context.Context, model string) (featureembeddings.Embedder, func() error, error) {
		gotModel = model
		desc, err := modelregistry.Lookup(model)
		if err != nil {
			return nil, nil, err
		}
		fake, err := infraembeddings.NewFakeEmbedder(desc.ID, desc.Dim)
		if err != nil {
			return nil, nil, err
		}
		return fake, func() error { return nil }, nil
	}

	out, code := runBankEmbedding(t, loader, "--db", dbPath, "--bank", "e5bank", "--model", e5ModelID)
	if code != 0 {
		t.Fatalf("set-embedding e5 exit = %d:\n%s", code, out)
	}
	if gotModel != e5ModelID {
		t.Fatalf("loader model = %q, want %q", gotModel, e5ModelID)
	}
	want := `openlore: bank "e5bank": embeddings enabled (intfloat/multilingual-e5-small, 384); indexed 1 memories, 1 chunks`
	if strings.TrimSpace(out) != want {
		t.Fatalf("e5 output = %q, want %q", out, want)
	}
	model, dim, total, memories := readBankEmbeddingState(t, dbPath, bankID)
	if model == nil || *model != e5ModelID || dim != 384 || total != 2 || memories != 1 {
		t.Fatalf("e5 state = model %v dim %d total %d memories %d", model, dim, total, memories)
	}
}

func TestLoadHugotModelRejectsUnknownEnvModelFile(t *testing.T) {
	t.Setenv("OPENLORE_MODEL_FILE", "onnx/not-a-candidate.onnx")
	defaultModel := modelregistry.Default()
	_, _, err := loadHugotModel(context.Background(), t.TempDir(), defaultModel.ID)
	if err == nil {
		t.Fatal("unknown OPENLORE_MODEL_FILE loaded successfully, want error")
	}
	for _, want := range []string{"unknown ONNX candidate", "onnx/not-a-candidate.onnx", "onnx/model.onnx", "onnx/model_quint8_avx2.onnx"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want substring %q", err.Error(), want)
		}
	}
}

func TestModelPullSelectsRegisteredModel(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "model-cache")
	t.Setenv("OPENLORE_MODEL_CACHE", cacheDir)
	var gotModel, gotCache string
	loader := func(_ context.Context, dir, model string) (featureembeddings.Embedder, func() error, error) {
		gotModel = model
		gotCache = dir
		desc, err := modelregistry.Lookup(model)
		if err != nil {
			return nil, nil, err
		}
		fake, err := infraembeddings.NewFakeEmbedder(desc.ID, desc.Dim)
		if err != nil {
			return nil, nil, err
		}
		return fake, func() error { return nil }, nil
	}
	var stdout, stderr bytes.Buffer
	if code := runModelPull([]string{"--model", graniteModelID}, &stdout, &stderr, loader); code != 0 {
		t.Fatalf("model pull granite exit = %d, stderr=%q", code, stderr.String())
	}
	if gotModel != graniteModelID || gotCache != filepath.Clean(cacheDir) {
		t.Fatalf("loader args = model %q cache %q", gotModel, gotCache)
	}
	want := "openlore: model " + graniteModelID + " ready in " + filepath.Clean(cacheDir) + "\n"
	if stdout.String() != want {
		t.Fatalf("model pull granite stdout = %q, want %q", stdout.String(), want)
	}

	stdout.Reset()
	stderr.Reset()
	code := runModelPull([]string{"--model", "unknown/model"}, &stdout, &stderr, func(context.Context, string, string) (featureembeddings.Embedder, func() error, error) {
		t.Fatal("loader must not be called for an unregistered model")
		return nil, nil, nil
	})
	if code == 0 {
		t.Fatalf("model pull unknown model exit = 0")
	}
	for _, want := range []string{"unknown/model", modelregistry.Default().ID, graniteModelID} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("unknown model stderr = %q, want substring %q", stderr.String(), want)
		}
	}
}
