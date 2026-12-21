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
)

const defaultDBName = "openlore.db"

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
	case "migrate":
		return runMigrate(args[1:], stdout, stderr)
	case "kb":
		return runKB(args[1:], stdout, stderr)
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
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintf(w, "  migrate   Apply embedded SQLite migrations (--db <path>, env OPENLORE_DB, default ./%s)\n", defaultDBName)
	fmt.Fprintf(w, "  kb        Import knowledge-base documents (kb import --db <path> --bank <name> <file|dir>, env OPENLORE_DB, OPENLORE_BANK)\n")
	fmt.Fprintf(w, "  mcp       Start the MCP server over stdio (--db <path> --bank <name|id>, env OPENLORE_DB, OPENLORE_BANK)\n")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'openlore migrate --help', 'openlore kb import --help' or 'openlore mcp --help' for flags.")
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
	fmt.Fprintln(w, "from a directory. Applies migrations and creates the bank if needed.")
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

func mcpUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore mcp [--db <path>] [--bank <name|id>]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Starts the MCP server over stdio: JSON-RPC 2.0, one JSON object per line.")
	fmt.Fprintln(w, "Applies migrations and resolves or creates the bank bound to all tools.")
	fmt.Fprintln(w, "A bank with an active embedding config other than intfloat/multilingual-e5-small (384) fails at startup.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  --db <path>        SQLite database path (env OPENLORE_DB; default ./%s)\n", defaultDBName)
	fmt.Fprintln(w, "  --bank <name|id>   Bank name or id (env OPENLORE_BANK; default \"default\")")
}

func runMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" || arg == "-help" {
			mcpUsage(stdout)
			return 0
		}
	}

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
	if active.Model != featureembeddings.E5SmallModel || active.Dim != featureembeddings.E5SmallDim {
		return nil, nil, fmt.Errorf("bank %q requires unsupported embedding model %q (dim %d)", bankLabel, active.Model, active.Dim)
	}
	embedder, err := infraembeddings.NewHugotEmbedder(ctx, infraembeddings.HugotConfig{})
	if err != nil {
		return nil, nil, fmt.Errorf("load embeddings model: %w", err)
	}
	return sqlite.NewStore(db, sqlite.WithEmbedder(embedder)), embedder.Close, nil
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
