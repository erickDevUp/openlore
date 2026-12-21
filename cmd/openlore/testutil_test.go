package main

import (
	"context"
	"testing"

	"openlore/internal/infra/sqlite"
)

// createLexicalBank creates the database/bank and explicitly clears the
// default hybrid embedding config so tests can exercise lexical-only paths
// without loading a model.
func createLexicalBank(t *testing.T, dbPath, name string) string {
	t.Helper()
	ctx := context.Background()
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open db %s: %v", dbPath, err)
	}
	defer db.Close()
	if _, err := sqlite.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate %s: %v", dbPath, err)
	}
	store := sqlite.NewStore(db)
	id, err := store.EnsureBank(ctx, name)
	if err != nil {
		t.Fatalf("EnsureBank(%q): %v", name, err)
	}
	if err := store.SetEmbeddingConfig(ctx, id, "", 0); err != nil {
		t.Fatalf("clear embedding config for %q: %v", name, err)
	}
	return id
}
