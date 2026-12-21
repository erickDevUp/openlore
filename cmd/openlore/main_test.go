package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"openlore/internal/infra/sqlite"
)

func buildBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "openlore")
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if _, err := os.Stat(goBin); err != nil {
		goBin = "go"
	}
	cmd := exec.Command(goBin, "build", "-o", bin, ".")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, out)
	}
	return bin
}

func TestMigrateSubcommandWithFlagAndEnv(t *testing.T) {
	bin := buildBinary(t)

	run := func(env []string, args ...string) (string, error) {
		cmd := exec.Command(bin, args...)
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	flagDB := filepath.Join(t.TempDir(), "flag.db")
	if out, err := run(nil, "migrate", "--db", flagDB); err != nil {
		t.Fatalf("migrate --db failed: %v\n%s", err, out)
	}
	db, err := sqlite.Open(flagDB)
	if err != nil {
		t.Fatalf("open migrated flag db: %v", err)
	}
	defer db.Close()

	var applied int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	if applied != 1 {
		t.Fatalf("schema_migrations rows = %d, want 1", applied)
	}

	// Re-running migrate is idempotent.
	if out, err := run(nil, "migrate", "--db", flagDB); err != nil {
		t.Fatalf("second migrate failed: %v\n%s", err, out)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatalf("query schema_migrations after rerun: %v", err)
	}
	if applied != 1 {
		t.Fatalf("schema_migrations rows after rerun = %d, want 1", applied)
	}

	// OPENLORE_DB env is honored when --db is absent.
	envDir := t.TempDir()
	envDB := filepath.Join(envDir, "env.db")
	if out, err := run([]string{"OPENLORE_DB=" + envDB}, "migrate"); err != nil {
		t.Fatalf("migrate with OPENLORE_DB failed: %v\n%s", err, out)
	}
	envHandle, err := sqlite.Open(envDB)
	if err != nil {
		t.Fatalf("open migrated env db: %v", err)
	}
	defer envHandle.Close()
	if err := envHandle.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'banks'`).Scan(&applied); err != nil {
		t.Fatalf("check banks table: %v", err)
	}
	if applied != 1 {
		t.Fatalf("banks table not created via OPENLORE_DB migrate")
	}

	// No flag and no OPENLORE_DB falls back to ./openlore.db in the working directory.
	defaultDir := t.TempDir()
	cmd := exec.Command(bin, "migrate")
	cmd.Dir = defaultDir
	cmd.Env = append(os.Environ(), "OPENLORE_DB=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("migrate with default db failed: %v\n%s", err, out)
	}
	defaultHandle, err := sqlite.Open(filepath.Join(defaultDir, "openlore.db"))
	if err != nil {
		t.Fatalf("open default ./openlore.db: %v", err)
	}
	defer defaultHandle.Close()
	if err := defaultHandle.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'banks'`).Scan(&applied); err != nil {
		t.Fatalf("check banks table in default db: %v", err)
	}
	if applied != 1 {
		t.Fatalf("default ./openlore.db was not migrated")
	}

	// Smoke query against the migrated flag DB.
	var smoke string
	if err := db.QueryRow(`SELECT sqlite_version()`).Scan(&smoke); err != nil {
		t.Fatalf("smoke query: %v", err)
	}
	if smoke == "" {
		t.Fatal("empty sqlite_version()")
	}
}

func TestHelpDocumentsDBResolution(t *testing.T) {
	bin := buildBinary(t)
	cmd := exec.Command(bin, "migrate", "--help")
	cmd.Dir = t.TempDir()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("migrate --help failed: %v\n%s", err, out)
	}
	help := string(out)
	for _, want := range []string{"--db", "OPENLORE_DB", "openlore.db"} {
		if !strings.Contains(help, want) {
			t.Errorf("help output missing %q:\n%s", want, help)
		}
	}
}
