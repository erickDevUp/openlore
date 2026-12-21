package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"openlore/internal/infra/sqlite"
)

const defaultDBName = "openlore.db"

func defaultDBPath() string {
	if path := os.Getenv("OPENLORE_DB"); path != "" {
		return path
	}
	return defaultDBName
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
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'openlore migrate --help' for migrate flags.")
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
