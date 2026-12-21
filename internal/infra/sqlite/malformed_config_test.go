package sqlite

import (
	"context"
	"errors"
	"testing"

	"openlore/internal/features/banks"
	"openlore/internal/features/knowledge"
	"openlore/internal/features/memory"
)

func TestMalformedEmbeddingConfigFailsInsteadOfFallingBackToLexical(t *testing.T) {
	store, db := setupStore(t)
	ctx := context.Background()
	bankID, err := lexicalBank(t, store, ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{Content: "valid lexical memory", Kind: "fact"}); err != nil {
		t.Fatalf("Remember seed: %v", err)
	}

	mustExec(t, db, `UPDATE banks SET config_json = '{"embedding":{}}' WHERE id = ?`, bankID)
	if _, err := store.GetBank(ctx, bankID); !errors.Is(err, banks.ErrInvalidConfig) {
		t.Fatalf("GetBank malformed embedding error = %v, want banks.ErrInvalidConfig", err)
	}
	if _, err := store.EnsureBank(ctx, "A"); !errors.Is(err, banks.ErrInvalidConfig) {
		t.Fatalf("EnsureBank malformed embedding error = %v, want banks.ErrInvalidConfig", err)
	}
	if _, err := store.Search(ctx, bankID, memory.SearchInput{Query: "valid"}); !errors.Is(err, banks.ErrInvalidConfig) {
		t.Fatalf("memory Search malformed embedding error = %v, want banks.ErrInvalidConfig", err)
	}
	if _, err := store.SearchKB(ctx, bankID, knowledge.SearchInput{Query: "valid"}); !errors.Is(err, banks.ErrInvalidConfig) {
		t.Fatalf("SearchKB malformed embedding error = %v, want banks.ErrInvalidConfig", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{Content: "another memory", Kind: "fact"}); !errors.Is(err, banks.ErrInvalidConfig) {
		t.Fatalf("Remember malformed embedding error = %v, want banks.ErrInvalidConfig", err)
	}

	// Absent embedding config remains valid FTS5-only.
	mustExec(t, db, `UPDATE banks SET config_json = '{}' WHERE id = ?`, bankID)
	if _, err := store.GetBank(ctx, bankID); err != nil {
		t.Fatalf("GetBank empty config: %v", err)
	}
	if sameID, err := store.EnsureBank(ctx, "A"); err != nil || sameID != bankID {
		t.Fatalf("EnsureBank empty config = %q, %v; want %q, nil", sameID, err, bankID)
	}
	res, err := store.Search(ctx, bankID, memory.SearchInput{Query: "valid"})
	if err != nil || len(res.Items) != 1 {
		t.Fatalf("Search with absent embedding = %+v, %v; want lexical hit", res, err)
	}
}
