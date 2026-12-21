package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/features/knowledge"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/infra/sqlite"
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
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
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
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'openlore migrate --help' or 'openlore kb import --help' for flags.")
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
	if active := bank.Config.ActiveEmbedding(); active != nil {
		if active.Model != featureembeddings.E5SmallModel || active.Dim != featureembeddings.E5SmallDim {
			fmt.Fprintf(stderr, "openlore kb import: bank %q requires unsupported embedding model %q (dim %d)\n",
				bankName, active.Model, active.Dim)
			return 1
		}
		embedder, err := infraembeddings.NewHugotEmbedder(ctx, infraembeddings.HugotConfig{})
		if err != nil {
			fmt.Fprintf(stderr, "openlore kb import: load embeddings model: %v\n", err)
			return 1
		}
		defer embedder.Close()
		store = sqlite.NewStore(db, sqlite.WithEmbedder(embedder))
	}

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
