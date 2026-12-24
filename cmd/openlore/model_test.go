package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	featureembeddings "openlore/internal/features/embeddings"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/modelregistry"
)

func TestModelPullWithFakeLoader(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "model-cache")
	t.Setenv("OPENLORE_MODEL_CACHE", cacheDir)
	dbPath := filepath.Join(t.TempDir(), "must-not-be-created.db")
	t.Setenv("OPENLORE_DB", dbPath)

	defaultModel := modelregistry.Default()
	var gotCacheDir string
	closed := false
	loader := func(_ context.Context, dir, model string) (featureembeddings.Embedder, func() error, error) {
		gotCacheDir = dir
		fake, err := infraembeddings.NewFakeEmbedder(model, defaultModel.Dim)
		if err != nil {
			return nil, nil, err
		}
		return fake, func() error { closed = true; return nil }, nil
	}

	var stdout, stderr bytes.Buffer
	code := runModelPull(nil, &stdout, &stderr, loader)
	if code != 0 {
		t.Fatalf("model pull exit = %d, stderr=%q", code, stderr.String())
	}
	wantOut := "openlore: model " + defaultModel.ID + " ready in " + filepath.Clean(cacheDir) + "\n"
	if stdout.String() != wantOut {
		t.Fatalf("model pull stdout = %q, want %q", stdout.String(), wantOut)
	}
	if stderr.Len() != 0 {
		t.Fatalf("model pull stderr = %q, want empty", stderr.String())
	}
	if filepath.Clean(gotCacheDir) != filepath.Clean(cacheDir) {
		t.Fatalf("loader cache dir = %q, want %q", gotCacheDir, cacheDir)
	}
	if !closed {
		t.Fatal("model pull did not close the loaded embedder")
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("model pull touched database path %s: %v", dbPath, err)
	}
}

func TestModelPullFailureIsNonZeroAndClear(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "model-cache")
	t.Setenv("OPENLORE_MODEL_CACHE", cacheDir)
	loader := func(context.Context, string, string) (featureembeddings.Embedder, func() error, error) {
		return nil, nil, errors.New("injected model pull failure")
	}
	var stdout, stderr bytes.Buffer
	code := runModelPull(nil, &stdout, &stderr, loader)
	if code == 0 {
		t.Fatalf("model pull failure exited 0, stdout=%q", stdout.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("model pull failure wrote stdout: %q", stdout.String())
	}
	for _, want := range []string{"openlore model pull: load model into", "injected model pull failure"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("model pull failure stderr missing %q: %q", want, stderr.String())
		}
	}
}

func TestModelCLIHelpAndArgs(t *testing.T) {
	bin := buildBinary(t)

	topHelp, err := runCLI(t, bin, t.TempDir(), nil, "--help")
	if err != nil || !strings.Contains(topHelp, "model") || !strings.Contains(topHelp, "model pull --help") {
		t.Fatalf("top-level help = %q, %v", topHelp, err)
	}
	modelHelp, err := runCLI(t, bin, t.TempDir(), nil, "model", "--help")
	if err != nil || !strings.Contains(modelHelp, "pull") {
		t.Fatalf("model --help = %q, %v", modelHelp, err)
	}
	pullHelp, err := runCLI(t, bin, t.TempDir(), nil, "model", "pull", "--help")
	if err != nil {
		t.Fatalf("model pull --help failed: %v\n%s", err, pullHelp)
	}
	for _, want := range []string{"openlore model pull", "OPENLORE_MODEL_CACHE", "~/.cache/openlore/models", modelregistry.Default().ID, "Touches no database"} {
		if !strings.Contains(pullHelp, want) {
			t.Errorf("model pull help missing %q:\n%s", want, pullHelp)
		}
	}
	if out, err := runCLI(t, bin, t.TempDir(), nil, "model", "pull", "extra"); err == nil {
		t.Fatalf("model pull extra arg succeeded: %q", out)
	}
	if out, err := runCLI(t, bin, t.TempDir(), nil, "model", "bogus"); err == nil {
		t.Fatalf("model bogus succeeded: %q", out)
	}
}

func TestModelPullRealModelSmoke(t *testing.T) {
	if os.Getenv("OPENLORE_TEST_EMBEDDINGS") != "1" {
		t.Skip("set OPENLORE_TEST_EMBEDDINGS=1 to run the real-model smoke test")
	}
	var stdout, stderr bytes.Buffer
	code := runModelPull(nil, &stdout, &stderr, loadHugotModel)
	if code != 0 {
		t.Fatalf("real model pull exit = %d:\nstdout: %s\nstderr: %s", code, stdout.String(), stderr.String())
	}
	cacheDir, err := infraembeddings.DefaultModelCacheDir()
	if err != nil {
		t.Fatalf("DefaultModelCacheDir: %v", err)
	}
	want := "openlore: model " + modelregistry.Default().ID + " ready in " + filepath.Clean(cacheDir) + "\n"
	if stdout.String() != want {
		t.Fatalf("real model pull stdout = %q, want %q", stdout.String(), want)
	}
}
