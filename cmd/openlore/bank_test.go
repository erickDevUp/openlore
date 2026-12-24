package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/features/knowledge"
	"openlore/internal/features/memory"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/infra/sqlite"
	"openlore/internal/modelregistry"
)

type failingEmbedder struct {
	model string
	dim   int
}

func (f failingEmbedder) Model() string { return f.model }
func (f failingEmbedder) Dim() int      { return f.dim }
func (f failingEmbedder) EmbedPassages(context.Context, []string) ([][]float32, error) {
	return nil, errors.New("injected embedding failure")
}
func (f failingEmbedder) EmbedQuery(context.Context, string) ([]float32, error) {
	return nil, errors.New("injected embedding failure")
}

func fakeEmbedderLoader(t *testing.T) (embedderLoader, *infraembeddings.FakeEmbedder) {
	t.Helper()
	defaultModel := modelregistry.Default()
	fake, err := infraembeddings.NewFakeEmbedder(defaultModel.ID, defaultModel.Dim)
	if err != nil {
		t.Fatalf("NewFakeEmbedder: %v", err)
	}
	return func(_ context.Context, model string) (featureembeddings.Embedder, func() error, error) {
		if model == "" || model == defaultModel.ID {
			return fake, func() error { return nil }, nil
		}
		desc, err := modelregistry.Lookup(model)
		if err != nil {
			return nil, nil, err
		}
		other, err := infraembeddings.NewFakeEmbedder(desc.ID, desc.Dim)
		if err != nil {
			return nil, nil, err
		}
		return other, func() error { return nil }, nil
	}, fake
}

func mustNotLoadEmbedder(t *testing.T) embedderLoader {
	t.Helper()
	return func(context.Context, string) (featureembeddings.Embedder, func() error, error) {
		t.Fatal("embedder loader must not be called")
		return nil, nil, errors.New("embedder loader must not be called")
	}
}

func seedEmbeddingFixture(t *testing.T, dbPath, bankName string) string {
	t.Helper()
	ctx := context.Background()
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if _, err := sqlite.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := sqlite.NewStore(db)
	bankID, err := store.EnsureBank(ctx, bankName)
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	// Seed with an explicitly lexical bank, then exercise set-embedding.
	if err := store.SetEmbeddingConfig(ctx, bankID, "", 0); err != nil {
		t.Fatalf("clear embedding config: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "prefiere cafe sin azucar", Kind: "preference",
	}); err != nil {
		t.Fatalf("Remember memory: %v", err)
	}
	// Raw event: never embedded, must not be counted by reindex.
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "evento crudo sin memoria",
	}); err != nil {
		t.Fatalf("Remember event: %v", err)
	}
	if _, err := store.AddDocument(ctx, bankID, knowledge.AddInput{
		Source:  "guide.md",
		Content: "# Guide\nhybrid retrieval body",
	}); err != nil {
		t.Fatalf("AddDocument: %v", err)
	}
	return bankID
}

func runBankEmbedding(t *testing.T, loader embedderLoader, args ...string) (string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runBankSetEmbedding(args, &stdout, &stderr, loader)
	return stdout.String() + stderr.String(), code
}

func readBankEmbeddingState(t *testing.T, dbPath, bankID string) (*string, int, int, int) {
	t.Helper()
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	store := sqlite.NewStore(db)
	bank, err := store.GetBank(context.Background(), bankID)
	if err != nil {
		t.Fatalf("GetBank: %v", err)
	}
	active := bank.Config.ActiveEmbedding()
	var model *string
	var dim int
	if active != nil {
		model = &active.Model
		dim = active.Dim
	}
	var total, memories int
	if err := db.QueryRow(`SELECT COUNT(*) FROM embeddings WHERE bank_id = ?`, bankID).Scan(&total); err != nil {
		t.Fatalf("count embeddings: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM embeddings WHERE bank_id = ? AND owner_type = 'memory'`, bankID).Scan(&memories); err != nil {
		t.Fatalf("count memory embeddings: %v", err)
	}
	return model, dim, total, memories
}

func TestBankSetEmbeddingEnableReindexIdempotentClear(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "bank.db")
	bankID := seedEmbeddingFixture(t, dbPath, "mybank")
	loader, _ := fakeEmbedderLoader(t)

	out, code := runBankEmbedding(t, loader, "--db", dbPath, "--bank", "mybank")
	if code != 0 {
		t.Fatalf("set-embedding exit = %d:\n%s", code, out)
	}
	wantLine := fmt.Sprintf(`openlore: bank "mybank": embeddings enabled (%s, %d); indexed 1 memories, 1 chunks`,
		modelregistry.Default().ID, modelregistry.Default().Dim)
	if strings.TrimSpace(out) != wantLine {
		t.Fatalf("set-embedding output = %q, want %q", out, wantLine)
	}
	defaultModel := modelregistry.Default()
	model, dim, total, memories := readBankEmbeddingState(t, dbPath, bankID)
	if model == nil || *model != defaultModel.ID || dim != defaultModel.Dim {
		t.Fatalf("active embedding = %v/%d, want %s/%d", model, dim, defaultModel.ID, defaultModel.Dim)
	}
	if total != 2 || memories != 1 {
		t.Fatalf("embeddings = total %d memories %d, want 2/1 (one memory, one kb chunk)", total, memories)
	}

	// Re-running is idempotent.
	out, code = runBankEmbedding(t, loader, "--db", dbPath, "--bank", "mybank")
	if code != 0 || strings.TrimSpace(out) != wantLine {
		t.Fatalf("rerun exit = %d output = %q, want %q", code, out, wantLine)
	}
	_, _, total, memories = readBankEmbeddingState(t, dbPath, bankID)
	if total != 2 || memories != 1 {
		t.Fatalf("embeddings after rerun = total %d memories %d, want 2/1", total, memories)
	}

	// --clear disables embeddings without loading the embedder; existing rows remain.
	out, code = runBankEmbedding(t, mustNotLoadEmbedder(t), "--db", dbPath, "--bank", "mybank", "--clear")
	if code != 0 {
		t.Fatalf("clear exit = %d:\n%s", code, out)
	}
	wantClear := `openlore: bank "mybank": embeddings disabled; search is lexical-only (no model)`
	if strings.TrimSpace(out) != wantClear {
		t.Fatalf("clear output = %q, want %q", out, wantClear)
	}
	model, dim, total, _ = readBankEmbeddingState(t, dbPath, bankID)
	if model != nil || dim != 0 {
		t.Fatalf("active embedding after clear = %v/%d, want nil", model, dim)
	}
	if total != 2 {
		t.Fatalf("embedding rows after clear = %d, want preserved 2", total)
	}

	// Re-enabling reindexes.
	out, code = runBankEmbedding(t, loader, "--db", dbPath, "--bank", "mybank")
	if code != 0 || strings.TrimSpace(out) != wantLine {
		t.Fatalf("re-enable exit = %d output = %q, want %q", code, out, wantLine)
	}
	_, _, total, memories = readBankEmbeddingState(t, dbPath, bankID)
	if total != 2 || memories != 1 {
		t.Fatalf("embeddings after re-enable = total %d memories %d, want 2/1", total, memories)
	}
}

func TestBankSetEmbeddingCreatesBankAndHonorsEnvAndFlags(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "env.db")
	loader, _ := fakeEmbedderLoader(t)

	t.Setenv("OPENLORE_DB", dbPath)
	t.Setenv("OPENLORE_BANK", "envbank")
	out, code := runBankEmbedding(t, loader)
	if code != 0 {
		t.Fatalf("env set-embedding exit = %d:\n%s", code, out)
	}
	wantEnv := fmt.Sprintf(`openlore: bank "envbank": embeddings enabled (%s, %d); indexed 0 memories, 0 chunks`,
		modelregistry.Default().ID, modelregistry.Default().Dim)
	if strings.TrimSpace(out) != wantEnv {
		t.Fatalf("env output = %q, want %q", out, wantEnv)
	}

	// --bank overrides OPENLORE_BANK and creates the new bank.
	out, code = runBankEmbedding(t, loader, "--bank", "flagbank")
	if code != 0 {
		t.Fatalf("flag set-embedding exit = %d:\n%s", code, out)
	}
	if !strings.Contains(out, `bank "flagbank"`) || !strings.Contains(out, "indexed 0 memories, 0 chunks") {
		t.Fatalf("flag output = %q", out)
	}

	// --db overrides OPENLORE_DB.
	otherDB := filepath.Join(t.TempDir(), "other.db")
	t.Setenv("OPENLORE_DB", filepath.Join(t.TempDir(), "ignored.db"))
	out, code = runBankEmbedding(t, loader, "--db", otherDB, "--bank", "otherbank")
	if code != 0 {
		t.Fatalf("db override exit = %d:\n%s", code, out)
	}
	if _, err := os.Stat(otherDB); err != nil {
		t.Fatalf("override db was not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(otherDB), "ignored.db")); !os.IsNotExist(err) {
		t.Fatalf("ignored env db was created: %v", err)
	}
}

func TestBankSetEmbeddingReindexFailureRestoresPreviousConfig(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "restore.db")
	bankID := seedEmbeddingFixture(t, dbPath, "restorebank")
	defaultModel := modelregistry.Default()
	failing := func(context.Context, string) (featureembeddings.Embedder, func() error, error) {
		return failingEmbedder{model: defaultModel.ID, dim: defaultModel.Dim}, func() error { return nil }, nil
	}

	// Previous config nil: failed reindex restores nil.
	out, code := runBankEmbedding(t, failing, "--db", dbPath, "--bank", "restorebank")
	if code == 0 {
		t.Fatalf("failing reindex exited 0:\n%s", out)
	}
	if !strings.Contains(out, "injected embedding failure") || !strings.Contains(out, "previous embedding config restored") {
		t.Fatalf("failure output = %q", out)
	}
	model, dim, total, _ := readBankEmbeddingState(t, dbPath, bankID)
	if model != nil || dim != 0 || total != 0 {
		t.Fatalf("state after failed reindex = model %v dim %d embeddings %d, want nil/0/0", model, dim, total)
	}

	// Previous non-nil config is restored exactly.
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := sqlite.NewStore(db).SetEmbeddingConfig(context.Background(), bankID, "old/model", 7); err != nil {
		t.Fatalf("set previous config: %v", err)
	}
	db.Close()
	out, code = runBankEmbedding(t, failing, "--db", dbPath, "--bank", "restorebank")
	if code == 0 {
		t.Fatalf("failing reindex with previous config exited 0:\n%s", out)
	}
	model, dim, total, _ = readBankEmbeddingState(t, dbPath, bankID)
	if model == nil || *model != "old/model" || dim != 7 || total != 0 {
		t.Fatalf("state after failed reindex = model %v dim %d embeddings %d, want old/model/7/0", model, dim, total)
	}

	// Embedder load failure leaves the previous config untouched.
	loadErr := func(context.Context, string) (featureembeddings.Embedder, func() error, error) {
		return nil, nil, errors.New("injected load failure")
	}
	out, code = runBankEmbedding(t, loadErr, "--db", dbPath, "--bank", "restorebank")
	if code == 0 {
		t.Fatalf("load failure exited 0:\n%s", out)
	}
	if !strings.Contains(out, "load embeddings model") || !strings.Contains(out, "injected load failure") {
		t.Fatalf("load failure output = %q", out)
	}
	model, dim, total, _ = readBankEmbeddingState(t, dbPath, bankID)
	if model == nil || *model != "old/model" || dim != 7 || total != 0 {
		t.Fatalf("state after load failure = model %v dim %d embeddings %d, want old/model/7/0", model, dim, total)
	}
}

func TestBankSetEmbeddingCorruptConfigUnchanged(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "corrupt.db")
	bankID := seedEmbeddingFixture(t, dbPath, "corruptbank")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if _, err := db.Exec(`UPDATE banks SET config_json = ? WHERE id = ?`, `{"embedding":{"model":"","dim":0}}`, bankID); err != nil {
		t.Fatalf("corrupt config: %v", err)
	}
	db.Close()

	out, code := runBankEmbedding(t, mustNotLoadEmbedder(t), "--db", dbPath, "--bank", "corruptbank")
	if code == 0 {
		t.Fatalf("corrupt config exited 0:\n%s", out)
	}
	if !strings.Contains(out, "invalid bank config") {
		t.Fatalf("corrupt config output = %q, want invalid bank config", out)
	}
	db, err = sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	defer db.Close()
	var raw string
	if err := db.QueryRow(`SELECT config_json FROM banks WHERE id = ?`, bankID).Scan(&raw); err != nil {
		t.Fatalf("read raw config: %v", err)
	}
	if raw != `{"embedding":{"model":"","dim":0}}` {
		t.Fatalf("corrupt config was modified to %q", raw)
	}
}

func TestBankSetEmbeddingHelpAndVersion(t *testing.T) {
	bin := buildBinary(t)

	topHelp, err := runCLI(t, bin, t.TempDir(), nil, "--help")
	if err != nil {
		t.Fatalf("--help failed: %v\n%s", err, topHelp)
	}
	for _, want := range []string{"bank", "--version"} {
		if !strings.Contains(topHelp, want) {
			t.Errorf("top-level help missing %q:\n%s", want, topHelp)
		}
	}

	bankHelp, err := runCLI(t, bin, t.TempDir(), nil, "bank", "--help")
	if err != nil || !strings.Contains(bankHelp, "set-embedding") {
		t.Fatalf("bank --help = %q, %v", bankHelp, err)
	}

	help, err := runCLI(t, bin, t.TempDir(), nil, "bank", "set-embedding", "--help")
	if err != nil {
		t.Fatalf("bank set-embedding --help failed: %v\n%s", err, help)
	}
	for _, want := range []string{
		"--db", "--bank", "--clear", "OPENLORE_DB", "OPENLORE_BANK", "OPENLORE_MODEL_CACHE",
		modelregistry.Default().ID, fmt.Sprint(modelregistry.Default().Dim), "lexical-only (no model)", "reindexes", "restored",
		"hybrid retrieval",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("bank set-embedding help missing %q:\n%s", want, help)
		}
	}

	versionOut, err := runCLI(t, bin, t.TempDir(), nil, "--version")
	if err != nil {
		t.Fatalf("--version failed: %v\n%s", err, versionOut)
	}
	if strings.TrimSpace(versionOut) != "openlore dev" {
		t.Fatalf("--version output = %q, want openlore dev", versionOut)
	}
	if lines := strings.Split(strings.TrimSpace(versionOut), "\n"); len(lines) != 1 {
		t.Fatalf("--version printed %d lines, want 1: %q", len(lines), versionOut)
	}

	// Injected version value.
	previous := version
	version = "1.2.3"
	defer func() { version = previous }()
	var stdout, stderr bytes.Buffer
	if code := runWithIO([]string{"--version"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("in-process --version exit = %d stderr=%q", code, stderr.String())
	}
	if stdout.String() != "openlore 1.2.3\n" {
		t.Fatalf("in-process --version output = %q", stdout.String())
	}
}

// Gated real-model smoke: OPENLORE_TEST_EMBEDDINGS=1 with OPENLORE_MODEL_CACHE
// pointing at a pre-populated model cache (never downloads in default tests).
func TestBankSetEmbeddingRealModelSmoke(t *testing.T) {
	if os.Getenv("OPENLORE_TEST_EMBEDDINGS") != "1" {
		t.Skip("set OPENLORE_TEST_EMBEDDINGS=1 to run the real-model smoke test")
	}
	dbPath := filepath.Join(t.TempDir(), "real.db")
	bankID := seedEmbeddingFixture(t, dbPath, "realbank")

	out, code := runBankEmbedding(t, loadHugotEmbedder, "--db", dbPath, "--bank", "realbank")
	if code != 0 {
		t.Fatalf("real set-embedding exit = %d:\n%s", code, out)
	}
	want := fmt.Sprintf(`openlore: bank "realbank": embeddings enabled (%s, %d); indexed 1 memories, 1 chunks`,
		modelregistry.Default().ID, modelregistry.Default().Dim)
	if strings.TrimSpace(out) != want {
		t.Fatalf("real set-embedding output = %q, want %q", out, want)
	}
	defaultModel := modelregistry.Default()
	model, dim, total, memories := readBankEmbeddingState(t, dbPath, bankID)
	if model == nil || *model != defaultModel.ID || dim != defaultModel.Dim || total != 2 || memories != 1 {
		t.Fatalf("real embedding state = model %v dim %d total %d memories %d", model, dim, total, memories)
	}

	clearOut, clearCode := runBankEmbedding(t, mustNotLoadEmbedder(t), "--db", dbPath, "--bank", "realbank", "--clear")
	if clearCode != 0 {
		t.Fatalf("real clear exit = %d:\n%s", clearCode, clearOut)
	}
	if strings.TrimSpace(clearOut) != `openlore: bank "realbank": embeddings disabled; search is lexical-only (no model)` {
		t.Fatalf("real clear output = %q", clearOut)
	}
	model, dim, total, _ = readBankEmbeddingState(t, dbPath, bankID)
	if model != nil || dim != 0 || total != 2 {
		t.Fatalf("real state after clear = model %v dim %d total %d", model, dim, total)
	}
}
