package sqlite

import (
	"context"
	"fmt"
	"testing"

	"openlore/internal/features/memory"
)

// Regression for the SQLite variable limit: Store.Search used to build one
// source query with an IN placeholder per matching memory, failing with "too
// many SQL variables" once matches exceeded SQLite's 32,766 limit.
func TestSearchChunksSourceLookupBeyondSQLiteVariableLimit(t *testing.T) {
	store, db := setupStore(t)
	ctx := context.Background()
	bankID, _ := lexicalBank(t, store, ctx, "large")

	const total = 32770 // > 32,766 SQLite MAX_VARIABLE_NUMBER after the bank id arg
	const eventID = "ev-source"
	const quote = "large bank evidence"

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin bulk seed: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO events (id, bank_id, event_type, content, occurred_at, recorded_at)
		 VALUES (?, ?, 'note', 'source evidence', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		eventID, bankID); err != nil {
		t.Fatalf("insert event: %v", err)
	}
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO memories (id, bank_id, kind, content, status, created_at, updated_at)
		 VALUES (?, ?, 'fact', 'needle', 'active', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	if err != nil {
		t.Fatalf("prepare memory insert: %v", err)
	}
	for i := 0; i < total; i++ {
		if _, err := stmt.ExecContext(ctx, fmt.Sprintf("m-%05d", i), bankID); err != nil {
			stmt.Close()
			t.Fatalf("insert memory %d: %v", i, err)
		}
	}
	stmt.Close()
	for _, id := range []string{"m-00000", "m-01642", fmt.Sprintf("m-%05d", total-1)} {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO memory_sources (memory_id, event_id, role, quote) VALUES (?, ?, 'evidence', ?)`,
			id, eventID, quote); err != nil {
			t.Fatalf("insert source for %s: %v", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit bulk seed: %v", err)
	}

	limit := total
	res, err := store.Search(ctx, bankID, memory.SearchInput{Query: "needle", Limit: &limit})
	if err != nil {
		t.Fatalf("Search over %d matches: %v", total, err)
	}
	if len(res.Items) != total {
		t.Fatalf("Search items = %d, want %d", len(res.Items), total)
	}
	// Identical content gives identical BM25 scores, so ranking falls back to
	// ascending memory id.
	for i, item := range res.Items {
		wantID := fmt.Sprintf("m-%05d", i)
		if item.ID != wantID {
			t.Fatalf("items[%d].ID = %q, want %q", i, item.ID, wantID)
		}
	}
	for _, idx := range []int{0, total - 1} {
		item := res.Items[idx]
		if len(item.Sources) != 1 ||
			item.Sources[0].EventID != eventID ||
			item.Sources[0].Role != memory.RoleEvidence ||
			item.Sources[0].Quote == nil || *item.Sources[0].Quote != quote {
			t.Fatalf("items[%d].Sources = %+v, want one %s source from %q", idx, item.Sources, memory.RoleEvidence, eventID)
		}
	}
}
