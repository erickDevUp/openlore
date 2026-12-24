package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"openlore/internal/features/knowledge"
	"openlore/internal/infra/sqlite"
	"openlore/internal/modelregistry"
)

func runCLI(t *testing.T, bin, dir string, env []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestKBImportCommand(t *testing.T) {
	bin := buildBinary(t)

	// Help documents flags, env vars and defaults.
	helpOut, err := runCLI(t, bin, t.TempDir(), nil, "kb", "import", "--help")
	if err != nil {
		t.Fatalf("kb import --help failed: %v\n%s", err, helpOut)
	}
	for _, want := range []string{"--db", "--bank", "OPENLORE_DB", "OPENLORE_BANK", "openlore.db", "default", ".md", ".markdown", ".txt"} {
		if !strings.Contains(helpOut, want) {
			t.Errorf("kb import help missing %q:\n%s", want, helpOut)
		}
	}
	topHelp, err := runCLI(t, bin, t.TempDir(), nil, "--help")
	if err != nil || !strings.Contains(topHelp, "kb") {
		t.Fatalf("top-level help = %q, %v", topHelp, err)
	}

	// Single-file import into an explicitly lexical-only bank: never touches
	// the model cache.
	work := t.TempDir()
	dbPath := filepath.Join(work, "flag.db")
	createLexicalBank(t, dbPath, "mybank")
	modelCache := filepath.Join(work, "model-cache-should-not-exist")
	single := filepath.Join(work, "notes.md")
	if err := os.WriteFile(single, []byte("# Heading\nBody unique token\n"), 0o600); err != nil {
		t.Fatalf("write single file: %v", err)
	}
	out, err := runCLI(t, bin, work, []string{"OPENLORE_MODEL_CACHE=" + modelCache},
		"kb", "import", "--db", dbPath, "--bank", "mybank", single)
	if err != nil {
		t.Fatalf("kb import single failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "imported 1 document") || !strings.Contains(out, "mybank") {
		t.Fatalf("single import output = %q", out)
	}
	if _, err := os.Stat(modelCache); !os.IsNotExist(err) {
		t.Fatalf("lexical-only import created model cache path: %v", err)
	}
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	var source, status string
	var version int
	if err := db.QueryRow(`SELECT source, status, version FROM kb_documents`).Scan(&source, &status, &version); err != nil {
		t.Fatalf("read kb document: %v", err)
	}
	if source != "notes.md" || status != "active" || version != 1 {
		t.Fatalf("document = source %q status %q version %d", source, status, version)
	}
	store := sqlite.NewStore(db)
	searchResult, err := store.SearchKB(context.Background(), mustBankID(t, store, "mybank"), knowledge.SearchInput{Query: "unique"})
	if err != nil || len(searchResult.Items) != 1 || searchResult.Items[0].Text != "Body unique token" {
		t.Fatalf("search imported doc = %+v, %v", searchResult, err)
	}

	// Recursive folder import: relative slash sources, supported extensions only.
	root := filepath.Join(work, "docs")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("mkdir docs: %v", err)
	}
	for name, content := range map[string]string{
		"root.md":          "# Root\nshared token root",
		"doc.markdown":     "# MD\nshared token markdown",
		"sub/child.txt":    "shared token child paragraph",
		"sub/ignored.json": `{"ignored": true}`,
		"sub/ignored.bin":  "binary",
		"sub/ignored.html": "<p>ignored</p>",
	} {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	out, err = runCLI(t, bin, work, []string{"OPENLORE_MODEL_CACHE=" + modelCache},
		"kb", "import", "--db", dbPath, "--bank", "mybank", root)
	if err != nil {
		t.Fatalf("kb import folder failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "imported 3 document") {
		t.Fatalf("folder import output = %q", out)
	}
	if _, err := os.Stat(modelCache); !os.IsNotExist(err) {
		t.Fatalf("folder lexical-only import created model cache path: %v", err)
	}
	rows, err := db.Query(`SELECT source FROM kb_documents WHERE bank_id = ? ORDER BY source`, mustBankID(t, store, "mybank"))
	if err != nil {
		t.Fatalf("list folder docs: %v", err)
	}
	var sources []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("scan source: %v", err)
		}
		sources = append(sources, s)
	}
	rows.Close()
	wantSources := []string{"doc.markdown", "notes.md", "root.md", "sub/child.txt"}
	if len(sources) != len(wantSources) {
		t.Fatalf("sources = %v, want %v", sources, wantSources)
	}
	for i := range wantSources {
		if sources[i] != wantSources[i] {
			t.Fatalf("sources = %v, want %v", sources, wantSources)
		}
	}

	// Reimport same source is stable and bumps version.
	out, err = runCLI(t, bin, work, []string{"OPENLORE_MODEL_CACHE=" + modelCache},
		"kb", "import", "--db", dbPath, "--bank", "mybank", root)
	if err != nil {
		t.Fatalf("kb import folder reimport failed: %v\n%s", err, out)
	}
	var rootVersion int
	if err := db.QueryRow(`SELECT version FROM kb_documents WHERE bank_id = ? AND source = 'root.md'`, mustBankID(t, store, "mybank")).Scan(&rootVersion); err != nil {
		t.Fatalf("read root.md version: %v", err)
	}
	if rootVersion != 2 {
		t.Fatalf("root.md version after reimport = %d, want 2", rootVersion)
	}

	// OPENLORE_DB and OPENLORE_BANK env vars are honored.
	envDir := t.TempDir()
	envDB := filepath.Join(envDir, "env.db")
	createLexicalBank(t, envDB, "envbank")
	envFile := filepath.Join(envDir, "envfile.txt")
	if err := os.WriteFile(envFile, []byte("plain env paragraph"), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}
	out, err = runCLI(t, bin, envDir, []string{"OPENLORE_DB=" + envDB, "OPENLORE_BANK=envbank", "OPENLORE_MODEL_CACHE=" + modelCache},
		"kb", "import", envFile)
	if err != nil {
		t.Fatalf("kb import env failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "envbank") {
		t.Fatalf("env import output = %q", out)
	}
	envHandle, err := sqlite.Open(envDB)
	if err != nil {
		t.Fatalf("open env db: %v", err)
	}
	var envBankName, envSource string
	if err := envHandle.QueryRow(`SELECT b.name, d.source FROM banks b JOIN kb_documents d ON d.bank_id = b.id`).Scan(&envBankName, &envSource); err != nil {
		t.Fatalf("read env bank/doc: %v", err)
	}
	if envBankName != "envbank" || envSource != "envfile.txt" {
		t.Fatalf("env bank/doc = %q/%q", envBankName, envSource)
	}
	envHandle.Close()

	// Defaults: ./openlore.db and bank "default".
	defDir := t.TempDir()
	createLexicalBank(t, filepath.Join(defDir, "openlore.db"), "default")
	defFile := filepath.Join(defDir, "def.md")
	if err := os.WriteFile(defFile, []byte("# Def\ndefault import"), 0o600); err != nil {
		t.Fatalf("write def file: %v", err)
	}
	out, err = runCLI(t, bin, defDir, []string{"OPENLORE_DB=", "OPENLORE_BANK=", "OPENLORE_MODEL_CACHE=" + modelCache},
		"kb", "import", defFile)
	if err != nil {
		t.Fatalf("kb import defaults failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"default"`) {
		t.Fatalf("default import output = %q", out)
	}
	defHandle, err := sqlite.Open(filepath.Join(defDir, "openlore.db"))
	if err != nil {
		t.Fatalf("open default db: %v", err)
	}
	var defBank, defSource string
	if err := defHandle.QueryRow(`SELECT b.name, d.source FROM banks b JOIN kb_documents d ON d.bank_id = b.id`).Scan(&defBank, &defSource); err != nil {
		t.Fatalf("read default bank/doc: %v", err)
	}
	if defBank != "default" || defSource != "def.md" {
		t.Fatalf("default bank/doc = %q/%q", defBank, defSource)
	}
	defHandle.Close()

	// Unsupported single file extension is an error.
	badFile := filepath.Join(work, "bad.pdf")
	if err := os.WriteFile(badFile, []byte("pdf"), 0o600); err != nil {
		t.Fatalf("write bad file: %v", err)
	}
	if out, err := runCLI(t, bin, work, nil, "kb", "import", "--db", dbPath, badFile); err == nil {
		t.Fatalf("unsupported extension succeeded: %q", out)
	}
	// Missing path argument is a usage error.
	if out, err := runCLI(t, bin, work, nil, "kb", "import", "--db", dbPath); err == nil {
		t.Fatalf("missing path succeeded: %q", out)
	}

	// New banks default to hybrid: a model load failure mentions the opt-out
	// and never downloads in tests (model cache path is a regular file).
	hybridDB := filepath.Join(work, "hybrid.db")
	notADir := filepath.Join(work, "cache-is-a-file")
	if err := os.WriteFile(notADir, []byte("x"), 0o600); err != nil {
		t.Fatalf("write cache file: %v", err)
	}
	out, err = runCLI(t, bin, work, []string{"OPENLORE_MODEL_CACHE=" + notADir},
		"kb", "import", "--db", hybridDB, "--bank", "hybridbank", single)
	if err == nil {
		t.Fatalf("hybrid bank import without model succeeded: %q", out)
	}
	for _, want := range []string{"load embeddings model", "openlore bank set-embedding --clear"} {
		if !strings.Contains(out, want) {
			t.Errorf("hybrid import failure missing %q:\n%s", want, out)
		}
	}
	hybridHandle, err := sqlite.Open(hybridDB)
	if err != nil {
		t.Fatalf("open hybrid db: %v", err)
	}
	hybridStore := sqlite.NewStore(hybridHandle)
	hybridBank, err := hybridStore.GetBank(context.Background(), mustBankID(t, hybridStore, "hybridbank"))
	if err != nil {
		t.Fatalf("get hybrid bank: %v", err)
	}
	defaultModel := modelregistry.Default()
	if active := hybridBank.Config.ActiveEmbedding(); active == nil || active.Model != defaultModel.ID || active.Dim != defaultModel.Dim {
		t.Fatalf("new bank default embedding = %+v, want %s/%d", active, defaultModel.ID, defaultModel.Dim)
	}
	hybridHandle.Close()

	// Active embedding config with an unsupported model fails before downloading.
	embDB := filepath.Join(work, "emb.db")
	embHandle, err := sqlite.Open(embDB)
	if err != nil {
		t.Fatalf("open emb db: %v", err)
	}
	if _, err := sqlite.Migrate(context.Background(), embHandle); err != nil {
		t.Fatalf("migrate emb db: %v", err)
	}
	embStore := sqlite.NewStore(embHandle)
	embBankID, err := embStore.EnsureBank(context.Background(), "embbank")
	if err != nil {
		t.Fatalf("ensure emb bank: %v", err)
	}
	if err := embStore.SetEmbeddingConfig(context.Background(), embBankID, "other/model", 8); err != nil {
		t.Fatalf("set emb config: %v", err)
	}
	embHandle.Close()
	embCache := filepath.Join(work, "emb-cache-should-not-exist")
	if out, err := runCLI(t, bin, work, []string{"OPENLORE_MODEL_CACHE=" + embCache},
		"kb", "import", "--db", embDB, "--bank", "embbank", single); err == nil {
		t.Fatalf("unsupported active model succeeded: %q", out)
	}
	if _, err := os.Stat(embCache); !os.IsNotExist(err) {
		t.Fatalf("unsupported active model created model cache: %v", err)
	}
}

func mustBankID(t *testing.T, store *sqlite.Store, name string) string {
	t.Helper()
	id, err := store.EnsureBank(context.Background(), name)
	if err != nil {
		t.Fatalf("EnsureBank(%q): %v", name, err)
	}
	return id
}
