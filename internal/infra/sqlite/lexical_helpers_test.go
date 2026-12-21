package sqlite

import (
	"context"
	"testing"
)

// lexicalBank creates a bank and explicitly clears the default hybrid
// embedding config so lexical-only tests never need an embedder. It returns
// (id, error) like EnsureBank for drop-in test call sites.
func lexicalBank(t *testing.T, store *Store, ctx context.Context, name string) (string, error) {
	t.Helper()
	id, err := store.EnsureBank(ctx, name)
	if err != nil {
		t.Fatalf("EnsureBank(%q): %v", name, err)
		return "", err
	}
	if err := store.SetEmbeddingConfig(ctx, id, "", 0); err != nil {
		t.Fatalf("clear embedding config for %q: %v", name, err)
		return "", err
	}
	return id, nil
}
