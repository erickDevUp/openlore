package sqlite

import (
	"context"
	"strings"
	"testing"
)

func TestFTS5TokenizerAndBM25(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)

	// Tokenizer configuration is embedded in the virtual table DDL.
	for _, table := range []string{"events_fts", "memories_fts", "kb_chunks_fts"} {
		var ddl string
		if err := db.QueryRow(`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&ddl); err != nil {
			t.Fatalf("read DDL for %s: %v", table, err)
		}
		lower := strings.ToLower(ddl)
		if !strings.Contains(lower, "fts5") || !strings.Contains(lower, "remove_diacritics 2") {
			t.Errorf("%s DDL missing FTS5 remove_diacritics 2: %s", table, ddl)
		}
	}

	mustExec(t, db, `INSERT INTO banks (id, name, created_at) VALUES ('b1', 'Bank', '2026-01-01T00:00:00Z')`)

	// Accent-insensitive matching on events_fts.
	mustExec(t, db, `INSERT INTO events (id, bank_id, event_type, content, occurred_at, recorded_at) VALUES
		('e-cafe', 'b1', 'message', 'Tomamos café en la reunión', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
		('e-decision', 'b1', 'message', 'La decisión final fue aprobada', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)

	var rowid int64
	if err := db.QueryRow(`SELECT rowid FROM events_fts WHERE events_fts MATCH 'cafe'`).Scan(&rowid); err != nil {
		t.Fatalf("unaccented MATCH 'cafe' failed: %v", err)
	}
	var decisionID string
	if err := db.QueryRow(`SELECT e.id FROM events_fts JOIN events e ON e.rowid = events_fts.rowid WHERE events_fts MATCH 'decision'`).Scan(&decisionID); err != nil {
		t.Fatalf("unaccented MATCH 'decision' failed: %v", err)
	}
	if decisionID == "" {
		t.Fatal("unaccented MATCH 'decision' returned empty id")
	}

	// bm25() ranking: repetitive short doc should rank before long low-frequency doc.
	mustExec(t, db, `INSERT INTO events (id, bank_id, event_type, content, occurred_at, recorded_at) VALUES
		('e-dense', 'b1', 'message', 'alpha alpha alpha', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
		('e-sparse', 'b1', 'message', 'alpha beta gamma delta epsilon zeta eta theta', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)

	rows, err := db.Query(`SELECT e.id, bm25(events_fts) AS score FROM events_fts JOIN events e ON e.rowid = events_fts.rowid WHERE events_fts MATCH 'alpha' ORDER BY score LIMIT 2`)
	if err != nil {
		t.Fatalf("bm25 query failed: %v", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		var score float64
		if err := rows.Scan(&id, &score); err != nil {
			t.Fatalf("scan bm25 row: %v", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate bm25 rows: %v", err)
	}
	if len(ids) != 2 || ids[0] != "e-dense" {
		t.Fatalf("bm25 order = %v, want e-dense first", ids)
	}

	// memories_fts and kb_chunks_fts work and are accent-insensitive.
	mustExec(t, db, `INSERT INTO memories (id, bank_id, kind, content, created_at, updated_at) VALUES ('m-cafe', 'b1', 'preference', 'Prefiere café sin azúcar', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	var memoryID string
	if err := db.QueryRow(`SELECT m.id FROM memories_fts JOIN memories m ON m.rowid = memories_fts.rowid WHERE memories_fts MATCH 'cafe'`).Scan(&memoryID); err != nil {
		t.Fatalf("memories_fts MATCH 'cafe': %v", err)
	}
	if memoryID != "m-cafe" {
		t.Fatalf("memories_fts matched %q, want m-cafe", memoryID)
	}

	mustExec(t, db, `INSERT INTO kb_documents (id, bank_id, source, content) VALUES ('d1', 'b1', 'doc.md', 'doc')`)
	mustExec(t, db, `INSERT INTO kb_chunks (id, document_id, bank_id, ordinal, text) VALUES ('c1', 'd1', 'b1', 0, 'Procedimiento de decisión operativa')`)
	var chunkID string
	if err := db.QueryRow(`SELECT c.id FROM kb_chunks_fts JOIN kb_chunks c ON c.rowid = kb_chunks_fts.rowid WHERE kb_chunks_fts MATCH 'decision'`).Scan(&chunkID); err != nil {
		t.Fatalf("kb_chunks_fts MATCH 'decision': %v", err)
	}
	if chunkID != "c1" {
		t.Fatalf("kb_chunks_fts matched %q, want c1", chunkID)
	}
}

func TestFTS5TriggersSyncInsertUpdateDelete(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)

	mustExec(t, db, `INSERT INTO banks (id, name, created_at) VALUES ('b1', 'Bank', '2026-01-01T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO events (id, bank_id, event_type, content, occurred_at, recorded_at) VALUES ('e1', 'b1', 'message', 'palabra única secreta', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO memories (id, bank_id, kind, content, created_at, updated_at) VALUES ('m1', 'b1', 'fact', 'memoria efímera', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO kb_documents (id, bank_id, source, content) VALUES ('d1', 'b1', 'doc.md', 'doc')`)
	mustExec(t, db, `INSERT INTO kb_chunks (id, document_id, bank_id, ordinal, text) VALUES ('c1', 'd1', 'b1', 0, 'fragmento temporal')`)

	matchCount := func(table, query string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE `+table+` MATCH ?`, query).Scan(&n); err != nil {
			t.Fatalf("MATCH %q on %s: %v", query, table, err)
		}
		return n
	}

	if n := matchCount("events_fts", "secreta"); n != 1 {
		t.Fatalf("events_fts after insert = %d, want 1", n)
	}
	if n := matchCount("memories_fts", "efimera"); n != 1 {
		t.Fatalf("memories_fts after insert = %d, want 1", n)
	}
	if n := matchCount("kb_chunks_fts", "temporal"); n != 1 {
		t.Fatalf("kb_chunks_fts after insert = %d, want 1", n)
	}

	// Update keeps the index in sync (old term gone, new term found).
	mustExec(t, db, `UPDATE events SET content = 'palabra renovada' WHERE id = 'e1'`)
	if n := matchCount("events_fts", "secreta"); n != 0 {
		t.Fatalf("events_fts old term after update = %d, want 0", n)
	}
	if n := matchCount("events_fts", "renovada"); n != 1 {
		t.Fatalf("events_fts new term after update = %d, want 1", n)
	}

	// Delete removes FTS rows through the triggers.
	mustExec(t, db, `DELETE FROM events WHERE id = 'e1'`)
	if n := matchCount("events_fts", "renovada"); n != 0 {
		t.Fatalf("events_fts after delete = %d, want 0", n)
	}
	mustExec(t, db, `DELETE FROM memories WHERE id = 'm1'`)
	if n := matchCount("memories_fts", "efimera"); n != 0 {
		t.Fatalf("memories_fts after delete = %d, want 0", n)
	}
	mustExec(t, db, `DELETE FROM kb_chunks WHERE id = 'c1'`)
	if n := matchCount("kb_chunks_fts", "temporal"); n != 0 {
		t.Fatalf("kb_chunks_fts after delete = %d, want 0", n)
	}

	// FTS5 integrity-check confirms index and content tables agree.
	ctx := context.Background()
	for _, table := range []string{"events_fts", "memories_fts", "kb_chunks_fts"} {
		if _, err := db.ExecContext(ctx, `INSERT INTO `+table+`(`+table+`) VALUES('integrity-check')`); err != nil {
			t.Errorf("FTS5 integrity-check on %s: %v", table, err)
		}
	}
}
