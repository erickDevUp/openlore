package sqlite

import (
	"context"
	"errors"
	"testing"

	"openlore/internal/features/events"
	"openlore/internal/features/memory"
)

func TestDeleteMemoryReferencedBySupersedesSucceedsAndNullsReference(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, err := lexicalBank(t, store, ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	event, err := store.InsertEvent(ctx, bankID, events.InsertInput{EventType: "note", Content: "source event"})
	if err != nil {
		t.Fatalf("InsertEvent: %v", err)
	}
	older, err := store.InsertMemory(ctx, bankID, memory.InsertInput{
		Kind:    strPtr("fact"),
		Content: "older memory with supersedes target",
		Status:  memory.StatusActive,
		Sources: []memory.NewSource{{EventID: event.ID, Role: memory.RoleEvidence}},
		Tags:    map[string]string{"role": "older"},
	})
	if err != nil {
		t.Fatalf("InsertMemory older: %v", err)
	}
	newer, err := store.InsertMemory(ctx, bankID, memory.InsertInput{
		Kind:         strPtr("fact"),
		Content:      "newer memory superseding older",
		Status:       memory.StatusActive,
		SupersedesID: &older.ID,
		Sources:      []memory.NewSource{{EventID: event.ID, Role: memory.RoleEvidence}},
		Tags:         map[string]string{"role": "newer"},
	})
	if err != nil {
		t.Fatalf("InsertMemory newer: %v", err)
	}
	if newer.SupersedesID == nil || *newer.SupersedesID != older.ID {
		t.Fatalf("newer.SupersedesID = %v, want %q", newer.SupersedesID, older.ID)
	}

	seedEmbedding := func(ownerID string, marker byte) {
		t.Helper()
		if _, err := store.DB().ExecContext(ctx,
			`INSERT INTO embeddings (owner_type, owner_id, bank_id, model, dim, vector) VALUES ('memory', ?, ?, 'm1', 2, ?)`,
			ownerID, bankID, []byte{marker, 0x00, 0x80, 0x3F},
		); err != nil {
			t.Fatalf("seed embedding for %s: %v", ownerID, err)
		}
	}
	seedEmbedding(older.ID, 0x11)
	seedEmbedding(newer.ID, 0x22)
	var olderRowID int64
	if err := store.DB().QueryRowContext(ctx, `SELECT rowid FROM memories WHERE id = ?`, older.ID).Scan(&olderRowID); err != nil {
		t.Fatalf("older rowid: %v", err)
	}

	if err := store.DeleteMemory(ctx, bankID, older.ID); err != nil {
		t.Fatalf("DeleteMemory(older referenced by supersedes) failed: %v", err)
	}
	if _, err := store.ReadMemory(ctx, bankID, older.ID); !errors.Is(err, memory.ErrNotFound) {
		t.Fatalf("ReadMemory(older) after delete error = %v, want memory.ErrNotFound", err)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM record_tags WHERE bank_id = ? AND record_type = 'memory' AND record_id = ?`, bankID, older.ID); n != 0 {
		t.Fatalf("older tags = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE owner_type = 'memory' AND owner_id = ?`, older.ID); n != 0 {
		t.Fatalf("older embeddings = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memory_sources WHERE memory_id = ?`, older.ID); n != 0 {
		t.Fatalf("older memory_sources = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memories_fts WHERE memories_fts MATCH 'older' AND rowid = ?`, olderRowID); n != 0 {
		t.Fatalf("older memories_fts = %d, want 0", n)
	}
	if _, err := store.DB().ExecContext(ctx, `INSERT INTO memories_fts(memories_fts) VALUES('integrity-check')`); err != nil {
		t.Fatalf("memories_fts integrity-check: %v", err)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memories WHERE id = ?`, older.ID); n != 0 {
		t.Fatalf("older memories row = %d, want 0", n)
	}

	kept, err := store.ReadMemory(ctx, bankID, newer.ID)
	if err != nil {
		t.Fatalf("ReadMemory(newer): %v", err)
	}
	if kept.ID != newer.ID || kept.Content != "newer memory superseding older" {
		t.Fatalf("newer content/id = %+v", kept)
	}
	if kept.SupersedesID != nil {
		t.Fatalf("newer.SupersedesID after deleting older = %v, want nil", *kept.SupersedesID)
	}
	if kept.Tags["role"] != "newer" {
		t.Fatalf("newer tags = %v, want role=newer", kept.Tags)
	}
	if len(kept.Sources) != 1 || kept.Sources[0].EventID != event.ID {
		t.Fatalf("newer sources = %+v, want source event %q", kept.Sources, event.ID)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE owner_type = 'memory' AND owner_id = ?`, newer.ID); n != 1 {
		t.Fatalf("newer embeddings = %d, want 1", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memories_fts WHERE memories_fts MATCH 'newer'`); n != 1 {
		t.Fatalf("newer memories_fts matches = %d, want 1", n)
	}
}
