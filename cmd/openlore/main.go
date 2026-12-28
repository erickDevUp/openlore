package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/features/knowledge"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/infra/sqlite"
	"openlore/internal/mcp"
	"openlore/internal/modelregistry"
)

const defaultDBName = "openlore.db"

// version is reported by --version; release builds override it with
// -ldflags "-X main.version=<version>".
var version = "dev"

func defaultDBPath() string {
	if path := os.Getenv("OPENLORE_DB"); path != "" {
		return path
	}
	return defaultDBName
}

func defaultBankName() string {
	if name := os.Getenv("OPENLORE_BANK"); name != "" {
		return name
	}
	return "default"
}

func main() {
	os.Exit(runWithIO(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWithIO(args, os.Stdin, stdout, stderr)
}

func runWithIO(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	case "--version", "-version":
		fmt.Fprintf(stdout, "openlore %s\n", version)
		return 0
	case "migrate":
		return runMigrate(args[1:], stdout, stderr)
	case "kb":
		return runKB(args[1:], stdout, stderr)
	case "bank":
		return runBank(args[1:], stdout, stderr)
	case "model":
		return runModel(args[1:], stdout, stderr)
	case "mcp":
		return runMCP(args[1:], stdin, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "openlore: unknown command %q\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore <command> [flags]")
	fmt.Fprintln(w, "       openlore --version")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintf(w, "  migrate   Apply embedded SQLite migrations (--db <path>, env OPENLORE_DB, default ./%s)\n", defaultDBName)
	fmt.Fprintf(w, "  kb        Import knowledge-base documents (kb import --db <path> --bank <name> <file|dir>, env OPENLORE_DB, OPENLORE_BANK)\n")
	fmt.Fprintf(w, "  bank      Configure a bank (bank set-embedding --db <path> --bank <name|id> [--model <id>|--clear], env OPENLORE_DB, OPENLORE_BANK)\n")
	fmt.Fprintf(w, "  model     Manage the embedding model cache (model pull [--model <id>])\n")
	fmt.Fprintf(w, "  mcp       Start the MCP server over stdio (--db <path> --bank <name|id>, env OPENLORE_DB, OPENLORE_BANK)\n")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintln(w, "  --version   Print the OpenLore version and exit")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'openlore migrate --help', 'openlore kb import --help', 'openlore bank set-embedding --help', 'openlore model pull --help' or 'openlore mcp --help' for flags.")
}

func migrateUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore migrate [--db <path>]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Applies embedded SQLite migrations to the database (idempotent).")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  --db <path>   SQLite database path (env OPENLORE_DB; default ./%s)\n", defaultDBName)
}

func runMigrate(args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" || arg == "-help" {
			migrateUsage(stdout)
			return 0
		}
	}

	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { migrateUsage(fs.Output()) }

	dbPath := defaultDBPath()
	fs.StringVar(&dbPath, "db", dbPath, "SQLite database path (env OPENLORE_DB)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "openlore migrate: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	db, err := sqlite.Open(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "openlore migrate: %v\n", err)
		return 1
	}
	defer db.Close()

	applied, err := sqlite.Migrate(context.Background(), db)
	if err != nil {
		fmt.Fprintf(stderr, "openlore migrate: %v\n", err)
		return 1
	}
	if applied == 0 {
		fmt.Fprintf(stdout, "openlore: database up to date (%s)\n", dbPath)
	} else {
		fmt.Fprintf(stdout, "openlore: applied %d migration(s) (%s)\n", applied, dbPath)
	}
	return 0
}

func kbUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore kb <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  import   Import markdown/text files into the knowledge base")
}

func kbImportUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore kb import [--db <path>] [--bank <name>] <file|dir>")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Imports a single file or recursively imports .md, .markdown and .txt files")
	fmt.Fprintln(w, "from a directory. Applies migrations and creates the bank if needed; new banks")
	fmt.Fprintf(w, "default to hybrid retrieval with %s (dim %d).\n", modelregistry.Default().ID, modelregistry.Default().Dim)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  --db <path>     SQLite database path (env OPENLORE_DB; default ./%s)\n", defaultDBName)
	fmt.Fprintln(w, "  --bank <name>   Bank name (env OPENLORE_BANK; default \"default\")")
}

func runKB(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		kbUsage(stderr)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "-help", "help":
		kbUsage(stdout)
		return 0
	case "import":
		return runKBImport(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "openlore kb: unknown subcommand %q\n", args[0])
		kbUsage(stderr)
		return 2
	}
}

func runKBImport(args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" || arg == "-help" {
			kbImportUsage(stdout)
			return 0
		}
	}

	fs := flag.NewFlagSet("kb import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { kbImportUsage(fs.Output()) }

	dbPath := defaultDBPath()
	bankName := defaultBankName()
	fs.StringVar(&dbPath, "db", dbPath, "SQLite database path (env OPENLORE_DB)")
	fs.StringVar(&bankName, "bank", bankName, "Bank name (env OPENLORE_BANK)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		if fs.NArg() == 0 {
			fmt.Fprintln(stderr, "openlore kb import: missing <file|dir>")
		} else {
			fmt.Fprintf(stderr, "openlore kb import: unexpected argument %q\n", fs.Arg(1))
		}
		return 2
	}
	target := fs.Arg(0)

	files, err := collectImportFiles(target)
	if err != nil {
		fmt.Fprintf(stderr, "openlore kb import: %v\n", err)
		return 1
	}

	ctx := context.Background()
	db, err := sqlite.Open(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "openlore kb import: %v\n", err)
		return 1
	}
	defer db.Close()
	if _, err := sqlite.Migrate(ctx, db); err != nil {
		fmt.Fprintf(stderr, "openlore kb import: %v\n", err)
		return 1
	}
	store := sqlite.NewStore(db)
	bankID, err := store.EnsureBank(ctx, bankName)
	if err != nil {
		fmt.Fprintf(stderr, "openlore kb import: %v\n", err)
		return 1
	}
	bank, err := store.GetBank(ctx, bankID)
	if err != nil {
		fmt.Fprintf(stderr, "openlore kb import: %v\n", err)
		return 1
	}
	store, closeEmbedder, err := storeForBank(ctx, db, bank, bankName)
	if err != nil {
		fmt.Fprintf(stderr, "openlore kb import: %v\n", err)
		return 1
	}
	defer func() { _ = closeEmbedder() }()

	documents, chunks := 0, 0
	for _, file := range files {
		data, err := os.ReadFile(file.path)
		if err != nil {
			fmt.Fprintf(stderr, "openlore kb import: read %s: %v\n", file.path, err)
			return 1
		}
		res, err := store.AddDocument(ctx, bankID, knowledge.AddInput{
			Source:  file.source,
			Content: string(data),
		})
		if err != nil {
			fmt.Fprintf(stderr, "openlore kb import: import %s: %v\n", file.source, err)
			return 1
		}
		documents++
		chunks += res.Chunks
	}
	fmt.Fprintf(stdout, "openlore: imported %d document(s), %d chunk(s) into bank %q\n", documents, chunks, bankName)
	return 0
}

func bankUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore bank <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  set-embedding   Enable hybrid retrieval on a bank (default for new banks) or opt out with --clear")
}

func bankSetEmbeddingUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore bank set-embedding [--db <path>] [--bank <name|id>] [--model <id>] [--clear]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Applies migrations and resolves the bank (existing id/name, else creates it; new banks")
	fmt.Fprintln(w, "already default to hybrid retrieval). Enables hybrid retrieval with a registered model")
	fmt.Fprintf(w, "(default: %s, dim %d, fp32 onnx/model.onnx):\n", modelregistry.Default().ID, modelregistry.Default().Dim)
	for _, model := range modelregistry.All() {
		fmt.Fprintf(w, "  %s (dim %d; ONNX: %s)\n", model.ID, model.Dim, strings.Join(model.ONNXCandidates, ", "))
	}
	fmt.Fprintln(w, "Use it for existing/legacy banks created before hybrid defaults, or to re-enable after --clear.")
	fmt.Fprintln(w, "It loads the embedder before activating the config, then reindexes active and superseded")
	fmt.Fprintln(w, "memories and KB chunks (retracted/expired memories excluded). If loading or reindexing fails, the previous embedding config is restored.")
	fmt.Fprintln(w, "--clear sets the bank embedding config to nil: lexical-only (no model). Existing embedding rows")
	fmt.Fprintln(w, "are ignored until re-enabled, and re-enabling reindexes the bank.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Model cache: OPENLORE_MODEL_CACHE or ~/.cache/openlore/models.")
	fmt.Fprintln(w, "Model artifact override: OPENLORE_MODEL_FILE=<hub-relative ONNX candidate> forces one")
	fmt.Fprintln(w, "registered candidate (default: descriptor candidate order).")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  --db <path>        SQLite database path (env OPENLORE_DB; default ./%s)\n", defaultDBName)
	fmt.Fprintln(w, "  --bank <name|id>   Bank name or id (env OPENLORE_BANK; default \"default\")")
	fmt.Fprintln(w, "  --model <id>       Registered embedding model id (default: the default model)")
	fmt.Fprintln(w, "  --clear            Disable embeddings: lexical-only (no model)")
}

func runBank(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		bankUsage(stderr)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "-help", "help":
		bankUsage(stdout)
		return 0
	case "set-embedding":
		return runBankSetEmbedding(args[1:], stdout, stderr, loadHugotEmbedder)
	default:
		fmt.Fprintf(stderr, "openlore bank: unknown subcommand %q\n", args[0])
		bankUsage(stderr)
		return 2
	}
}

type embedderLoader func(ctx context.Context, model string) (featureembeddings.Embedder, func() error, error)

type modelLoader func(ctx context.Context, cacheDir, model string) (featureembeddings.Embedder, func() error, error)

func loadHugotModel(ctx context.Context, cacheDir, model string) (featureembeddings.Embedder, func() error, error) {
	embedder, err := infraembeddings.NewHugotEmbedder(ctx, infraembeddings.HugotConfig{
		Model:     model,
		CacheDir:  cacheDir,
		ModelFile: strings.TrimSpace(os.Getenv("OPENLORE_MODEL_FILE")),
	})
	if err != nil {
		return nil, nil, err
	}
	return embedder, embedder.Close, nil
}

func loadHugotEmbedder(ctx context.Context, model string) (featureembeddings.Embedder, func() error, error) {
	cacheDir, err := infraembeddings.DefaultModelCacheDir()
	if err != nil {
		return nil, nil, err
	}
	return loadHugotModel(ctx, cacheDir, model)
}

func modelUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore model <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  pull   Download and load the embedding model into the configured cache")
}

func modelPullUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore model pull [--model <id>]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Forces download and load of a registered embedding model into the model cache.")
	fmt.Fprintf(w, "Default model: %s (dim %d, fp32 onnx/model.onnx).\n", modelregistry.Default().ID, modelregistry.Default().Dim)
	fmt.Fprintln(w, "Registered models (select alternatives with --model; e.g. e5 fp32 or e5 qint8 via OPENLORE_MODEL_FILE):")
	for _, model := range modelregistry.All() {
		fmt.Fprintf(w, "  %s (dim %d; ONNX: %s)\n", model.ID, model.Dim, strings.Join(model.ONNXCandidates, ", "))
	}
	fmt.Fprintln(w, "Touches no database and exits non-zero on failure.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Model cache: OPENLORE_MODEL_CACHE or ~/.cache/openlore/models.")
	fmt.Fprintln(w, "Model artifact override: OPENLORE_MODEL_FILE=<hub-relative ONNX candidate> forces one")
	fmt.Fprintln(w, "registered candidate (default: descriptor candidate order).")
}

func runModel(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		modelUsage(stderr)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "-help", "help":
		modelUsage(stdout)
		return 0
	case "pull":
		return runModelPull(args[1:], stdout, stderr, loadHugotModel)
	default:
		fmt.Fprintf(stderr, "openlore model: unknown subcommand %q\n", args[0])
		modelUsage(stderr)
		return 2
	}
}

func runModelPull(args []string, stdout, stderr io.Writer, loadModel modelLoader) int {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" || arg == "-help" {
			modelPullUsage(stdout)
			return 0
		}
	}

	fs := flag.NewFlagSet("model pull", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { modelPullUsage(fs.Output()) }
	modelID := modelregistry.Default().ID
	fs.StringVar(&modelID, "model", modelID, "registered embedding model id")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "openlore model pull: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	desc, err := modelregistry.Lookup(modelID)
	if err != nil {
		fmt.Fprintf(stderr, "openlore model pull: %v\n", err)
		return 1
	}

	cacheDir, err := infraembeddings.DefaultModelCacheDir()
	if err != nil {
		fmt.Fprintf(stderr, "openlore model pull: %v\n", err)
		return 1
	}
	cacheDir = filepath.Clean(cacheDir)
	embedder, closeEmbedder, err := loadModel(context.Background(), cacheDir, desc.ID)
	if err != nil {
		fmt.Fprintf(stderr, "openlore model pull: load model into %s: %v\n", cacheDir, err)
		return 1
	}
	if closeEmbedder != nil {
		defer func() { _ = closeEmbedder() }()
	}
	if embedder == nil {
		fmt.Fprintln(stderr, "openlore model pull: loader returned nil embedder")
		return 1
	}
	fmt.Fprintf(stdout, "openlore: model %s ready in %s\n", desc.ID, cacheDir)
	return 0
}

func runBankSetEmbedding(args []string, stdout, stderr io.Writer, loadEmbedder embedderLoader) int {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" || arg == "-help" {
			bankSetEmbeddingUsage(stdout)
			return 0
		}
	}

	fs := flag.NewFlagSet("bank set-embedding", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { bankSetEmbeddingUsage(fs.Output()) }

	dbPath := defaultDBPath()
	bankRef := defaultBankName()
	modelID := modelregistry.Default().ID
	clear := false
	fs.StringVar(&dbPath, "db", dbPath, "SQLite database path (env OPENLORE_DB)")
	fs.StringVar(&bankRef, "bank", bankRef, "Bank name or id (env OPENLORE_BANK)")
	fs.StringVar(&modelID, "model", modelID, "Registered embedding model id")
	fs.BoolVar(&clear, "clear", false, "Disable embeddings: lexical-only (no model)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "openlore bank set-embedding: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	ctx := context.Background()
	db, err := sqlite.Open(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "openlore bank set-embedding: %v\n", err)
		return 1
	}
	defer db.Close()
	if _, err := sqlite.Migrate(ctx, db); err != nil {
		fmt.Fprintf(stderr, "openlore bank set-embedding: %v\n", err)
		return 1
	}
	store := sqlite.NewStore(db)
	bank, err := resolveBank(ctx, store, bankRef)
	if err != nil {
		fmt.Fprintf(stderr, "openlore bank set-embedding: %v\n", err)
		return 1
	}

	if clear {
		if err := store.SetEmbeddingConfig(ctx, bank.ID, "", 0); err != nil {
			fmt.Fprintf(stderr, "openlore bank set-embedding: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "openlore: bank %q: embeddings disabled; search is lexical-only (no model)\n", bank.Name)
		return 0
	}

	desc, err := modelregistry.Lookup(modelID)
	if err != nil {
		fmt.Fprintf(stderr, "openlore bank set-embedding: %v\n", err)
		return 1
	}
	// Load the embedder before activating the config so a load failure leaves
	// the bank untouched.
	embedder, closeEmbedder, err := loadEmbedder(ctx, desc.ID)
	if err != nil {
		fmt.Fprintf(stderr, "openlore bank set-embedding: load embeddings model: %v (run 'openlore bank set-embedding --clear' for lexical-only (no model))\n", err)
		return 1
	}
	if closeEmbedder != nil {
		defer func() { _ = closeEmbedder() }()
	}

	previous := bank.Config.ActiveEmbedding()
	if err := store.SetEmbeddingConfig(ctx, bank.ID, desc.ID, desc.Dim); err != nil {
		fmt.Fprintf(stderr, "openlore bank set-embedding: %v\n", err)
		return 1
	}
	embedStore := sqlite.NewStore(db, sqlite.WithEmbedder(embedder))
	result, err := embedStore.ReindexBank(ctx, bank.ID)
	if err != nil {
		if restoreErr := restoreEmbeddingConfig(ctx, store, bank.ID, previous); restoreErr != nil {
			fmt.Fprintf(stderr, "openlore bank set-embedding: reindex failed: %v; restoring previous embedding config failed: %v\n", err, restoreErr)
		} else {
			fmt.Fprintf(stderr, "openlore bank set-embedding: reindex failed, previous embedding config restored: %v\n", err)
		}
		return 1
	}
	fmt.Fprintf(stdout, "openlore: bank %q: embeddings enabled (%s, %d); indexed %d memories, %d chunks\n",
		bank.Name, desc.ID, desc.Dim, result.Memories, result.Chunks)
	return 0
}

func restoreEmbeddingConfig(ctx context.Context, store *sqlite.Store, bankID string, previous *banks.EmbeddingConfig) error {
	if previous == nil {
		return store.SetEmbeddingConfig(ctx, bankID, "", 0)
	}
	return store.SetEmbeddingConfig(ctx, bankID, previous.Model, previous.Dim)
}

func mcpUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore mcp [--db <path>] [--bank <name|id>]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Starts the MCP server over stdio: JSON-RPC 2.0, one JSON object per line.")
	fmt.Fprintln(w, "Applies migrations and resolves or creates the bank bound to all tools (new banks")
	fmt.Fprintln(w, "default to hybrid retrieval; existing banks keep their stored config).")
	fmt.Fprintln(w, "A bank with an unregistered embedding model, a dimension mismatch, or a model")
	fmt.Fprintln(w, "that cannot be loaded/downloaded fails at startup; use")
	fmt.Fprintln(w, "'openlore bank set-embedding --clear' for lexical-only (no model).")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  --db <path>        SQLite database path (env OPENLORE_DB; default ./%s)\n", defaultDBName)
	fmt.Fprintln(w, "  --bank <name|id>   Bank name or id (env OPENLORE_BANK; default \"default\")")
}

func isolateMCPStdout(stdout io.Writer) {
	if f, ok := stdout.(*os.File); ok && f == os.Stdout {
		os.Stdout = os.Stderr
	}
}

func runMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" || arg == "-help" {
			mcpUsage(stdout)
			return 0
		}
	}
	// Keep stdout reserved for JSON-RPC: third-party libraries (e.g. hugot's
	// GoMLX fallback notice) may fmt.Printf to the global os.Stdout.
	isolateMCPStdout(stdout)

	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { mcpUsage(fs.Output()) }

	dbPath := defaultDBPath()
	bankRef := defaultBankName()
	fs.StringVar(&dbPath, "db", dbPath, "SQLite database path (env OPENLORE_DB)")
	fs.StringVar(&bankRef, "bank", bankRef, "Bank name or id (env OPENLORE_BANK)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "openlore mcp: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	ctx := context.Background()
	db, err := sqlite.Open(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "openlore mcp: %v\n", err)
		return 1
	}
	defer db.Close()
	if _, err := sqlite.Migrate(ctx, db); err != nil {
		fmt.Fprintf(stderr, "openlore mcp: %v\n", err)
		return 1
	}
	baseStore := sqlite.NewStore(db)
	bank, err := resolveBank(ctx, baseStore, bankRef)
	if err != nil {
		fmt.Fprintf(stderr, "openlore mcp: %v\n", err)
		return 1
	}
	store, closeEmbedder, err := storeForBank(ctx, db, bank, bankRef)
	if err != nil {
		fmt.Fprintf(stderr, "openlore mcp: %v\n", err)
		return 1
	}
	defer func() { _ = closeEmbedder() }()

	handler := mcp.NewServiceHandler(bank.ID, store)
	server := mcp.NewServer(handler)
	if err := server.Serve(ctx, stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "openlore mcp: %v\n", err)
		return 1
	}
	return 0
}

// resolveBank resolves ref as an existing bank id, then as an existing or new
// bank name.
func resolveBank(ctx context.Context, store *sqlite.Store, ref string) (banks.Bank, error) {
	if bank, err := store.GetBank(ctx, ref); err == nil {
		return bank, nil
	} else if !errors.Is(err, banks.ErrNotFound) {
		return banks.Bank{}, err
	}
	id, err := store.EnsureBank(ctx, ref)
	if err != nil {
		return banks.Bank{}, err
	}
	return store.GetBank(ctx, id)
}

// storeForBank constructs the store and, only when the bank has an active
// embedding config, loads the hugot embedder. Without an active config it
// never touches the model cache or hugot.
func storeForBank(ctx context.Context, db *sql.DB, bank banks.Bank, bankLabel string) (*sqlite.Store, func() error, error) {
	noop := func() error { return nil }
	active := bank.Config.ActiveEmbedding()
	if active == nil {
		return sqlite.NewStore(db), noop, nil
	}
	desc, err := resolveBankEmbedding(active, bankLabel)
	if err != nil {
		return nil, nil, err
	}
	embedder, closeEmbedder, err := loadHugotEmbedder(ctx, desc.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("load embeddings model: %w; run 'openlore bank set-embedding --clear' for lexical-only (no model)", err)
	}
	return sqlite.NewStore(db, sqlite.WithEmbedder(embedder)), closeEmbedder, nil
}

// resolveBankEmbedding validates a bank's active embedding config against the
// model registry: the model must be registered and the stored dim must match.
func resolveBankEmbedding(active *banks.EmbeddingConfig, bankLabel string) (modelregistry.Descriptor, error) {
	desc, err := modelregistry.Lookup(active.Model)
	if err != nil {
		return modelregistry.Descriptor{}, fmt.Errorf("bank %q requires unsupported embedding model %q (dim %d): %v; run 'openlore bank set-embedding --clear' for lexical-only (no model) or 'openlore bank set-embedding --model <id>' to configure a registered model",
			bankLabel, active.Model, active.Dim, err)
	}
	if active.Dim != desc.Dim {
		return modelregistry.Descriptor{}, fmt.Errorf("bank %q embedding model %q expects dim %d, config has dim %d; run 'openlore bank set-embedding --clear' for lexical-only (no model) or 'openlore bank set-embedding --model %s' to reconfigure",
			bankLabel, active.Model, desc.Dim, active.Dim, desc.ID)
	}
	return desc, nil
}

type importFile struct {
	path   string
	source string
}

func supportedImportFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".txt":
		return true
	default:
		return false
	}
}

func collectImportFiles(target string) ([]importFile, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s is not a regular file", target)
		}
		if !supportedImportFile(target) {
			return nil, fmt.Errorf("unsupported file extension %q (expected .md, .markdown or .txt)", filepath.Ext(target))
		}
		return []importFile{{path: target, source: filepath.Base(target)}}, nil
	}

	root := filepath.Clean(target)
	var files []importFile
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !d.Type().IsRegular() || !supportedImportFile(path) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, importFile{path: path, source: filepath.ToSlash(rel)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}
