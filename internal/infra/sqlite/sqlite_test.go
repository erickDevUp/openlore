package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type columnSpec struct {
	name string
	typ  string
	pk   int
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "openlore-test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func migrateTestDB(t *testing.T, db *sql.DB) {
	t.Helper()
	applied, err := Migrate(context.Background(), db)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if applied != 1 {
		t.Fatalf("first Migrate applied %d migrations, want 1", applied)
	}
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func TestMigrationsApplyAndAreIdempotent(t *testing.T) {
	db := openTestDB(t)

	applied, err := Migrate(context.Background(), db)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if applied != 1 {
		t.Fatalf("first Migrate applied %d migrations, want 1", applied)
	}

	applied, err = Migrate(context.Background(), db)
	if err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	if applied != 0 {
		t.Fatalf("second Migrate applied %d migrations, want 0", applied)
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}
	if count != 1 {
		t.Fatalf("schema_migrations rows = %d, want 1", count)
	}

	wantTables := map[string]bool{
		"banks":             false,
		"record_tags":       false,
		"events":            false,
		"memories":          false,
		"memory_sources":    false,
		"kb_documents":      false,
		"kb_chunks":         false,
		"embeddings":        false,
		"events_fts":        false,
		"memories_fts":      false,
		"kb_chunks_fts":     false,
		"schema_migrations": false,
	}
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table name: %v", err)
		}
		if _, ok := wantTables[name]; ok {
			wantTables[name] = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate tables: %v", err)
	}
	for name, found := range wantTables {
		if !found {
			t.Errorf("missing table %q", name)
		}
	}

	for _, deferred := range []string{"entities", "relations", "memory_entities"} {
		var found int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, deferred).Scan(&found); err != nil {
			t.Fatalf("check deferred table %q: %v", deferred, err)
		}
		if found != 0 {
			t.Errorf("V1.5 table %q must not exist in V1", deferred)
		}
	}
}

func TestOpenAppliesPragmas(t *testing.T) {
	db := openTestDB(t)
	db.SetMaxOpenConns(4)

	ctx := context.Background()
	conn1, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("conn1: %v", err)
	}
	defer conn1.Close()
	conn2, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("conn2: %v", err)
	}
	defer conn2.Close()

	for i, conn := range []*sql.Conn{conn1, conn2} {
		var journalMode string
		if err := conn.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journalMode); err != nil {
			t.Fatalf("conn%d journal_mode: %v", i+1, err)
		}
		if strings.ToLower(journalMode) != "wal" {
			t.Errorf("conn%d journal_mode = %q, want wal", i+1, journalMode)
		}

		var foreignKeys int
		if err := conn.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
			t.Fatalf("conn%d foreign_keys: %v", i+1, err)
		}
		if foreignKeys != 1 {
			t.Errorf("conn%d foreign_keys = %d, want 1", i+1, foreignKeys)
		}

		var busyTimeout int
		if err := conn.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
			t.Fatalf("conn%d busy_timeout: %v", i+1, err)
		}
		if busyTimeout != 5000 {
			t.Errorf("conn%d busy_timeout = %d, want 5000", i+1, busyTimeout)
		}
	}
}

func TestSchemaColumnsAndPrimaryKeys(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)

	want := map[string][]columnSpec{
		"banks": {
			{"id", "TEXT", 1},
			{"name", "TEXT", 0},
			{"config_json", "TEXT", 0},
			{"created_at", "TEXT", 0},
		},
		"record_tags": {
			{"bank_id", "TEXT", 0},
			{"record_type", "TEXT", 1},
			{"record_id", "TEXT", 2},
			{"key", "TEXT", 3},
			{"value", "TEXT", 0},
		},
		"events": {
			{"id", "TEXT", 1},
			{"bank_id", "TEXT", 0},
			{"event_type", "TEXT", 0},
			{"actor", "TEXT", 0},
			{"content", "TEXT", 0},
			{"occurred_at", "TEXT", 0},
			{"recorded_at", "TEXT", 0},
			{"source", "TEXT", 0},
			{"metadata_json", "TEXT", 0},
			{"retention_until", "TEXT", 0},
		},
		"memories": {
			{"id", "TEXT", 1},
			{"bank_id", "TEXT", 0},
			{"kind", "TEXT", 0},
			{"content", "TEXT", 0},
			{"status", "TEXT", 0},
			{"confidence", "REAL", 0},
			{"valid_from", "TEXT", 0},
			{"valid_until", "TEXT", 0},
			{"supersedes_id", "TEXT", 0},
			{"created_at", "TEXT", 0},
			{"updated_at", "TEXT", 0},
			{"metadata_json", "TEXT", 0},
		},
		"memory_sources": {
			{"memory_id", "TEXT", 1},
			{"event_id", "TEXT", 2},
			{"role", "TEXT", 0},
			{"quote", "TEXT", 0},
		},
		"kb_documents": {
			{"id", "TEXT", 1},
			{"bank_id", "TEXT", 0},
			{"source", "TEXT", 0},
			{"title", "TEXT", 0},
			{"sha256", "TEXT", 0},
			{"version", "INTEGER", 0},
			{"status", "TEXT", 0},
			{"content", "TEXT", 0},
			{"metadata_json", "TEXT", 0},
		},
		"kb_chunks": {
			{"id", "TEXT", 1},
			{"document_id", "TEXT", 0},
			{"bank_id", "TEXT", 0},
			{"ordinal", "INTEGER", 0},
			{"heading_path", "TEXT", 0},
			{"text", "TEXT", 0},
			{"n_tokens", "INTEGER", 0},
			{"metadata_json", "TEXT", 0},
		},
		"embeddings": {
			{"owner_type", "TEXT", 1},
			{"owner_id", "TEXT", 2},
			{"bank_id", "TEXT", 0},
			{"model", "TEXT", 3},
			{"dim", "INTEGER", 0},
			{"vector", "BLOB", 0},
		},
	}

	for table, wantCols := range want {
		rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
		if err != nil {
			t.Fatalf("PRAGMA table_info(%s): %v", table, err)
		}
		var got []columnSpec
		for rows.Next() {
			var cid int
			var name, typ string
			var notNull, pk int
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
				t.Fatalf("scan table_info(%s): %v", table, err)
			}
			got = append(got, columnSpec{name, typ, pk})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatalf("iterate table_info(%s): %v", table, err)
		}
		rows.Close()

		if !reflect.DeepEqual(got, wantCols) {
			t.Errorf("table %s columns/pk:\n got  %+v\n want %+v", table, got, wantCols)
		}
	}
}

func TestSchemaForeignKeysAndUniqueConstraints(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)

	wantFKs := map[string]map[string]bool{
		"record_tags":    {"bank_id->banks.id": true},
		"events":         {"bank_id->banks.id": true},
		"memories":       {"bank_id->banks.id": true, "supersedes_id->memories.id": true},
		"memory_sources": {"memory_id->memories.id": true, "event_id->events.id": true},
		"kb_documents":   {"bank_id->banks.id": true},
		"kb_chunks":      {"document_id->kb_documents.id": true, "bank_id->banks.id": true},
		"embeddings":     {"bank_id->banks.id": true},
	}

	for table, want := range wantFKs {
		rows, err := db.Query(`PRAGMA foreign_key_list(` + table + `)`)
		if err != nil {
			t.Fatalf("PRAGMA foreign_key_list(%s): %v", table, err)
		}
		got := map[string]bool{}
		for rows.Next() {
			var id, seq int
			var refTable, from, to, onUpdate, onDelete, match string
			if err := rows.Scan(&id, &seq, &refTable, &from, &to, &onUpdate, &onDelete, &match); err != nil {
				t.Fatalf("scan fk list(%s): %v", table, err)
			}
			got[from+"->"+refTable+"."+to] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatalf("iterate fk list(%s): %v", table, err)
		}
		rows.Close()

		if !reflect.DeepEqual(got, want) {
			t.Errorf("table %s foreign keys:\n got  %v\n want %v", table, got, want)
		}
	}

	// Helper to collect index columns and uniqueness.
	type indexInfo struct {
		columns []string
		unique  bool
	}
	indexes := func(table string) []indexInfo {
		t.Helper()
		rows, err := db.Query(`PRAGMA index_list(` + table + `)`)
		if err != nil {
			t.Fatalf("PRAGMA index_list(%s): %v", table, err)
		}
		var names []string
		var uniques []bool
		for rows.Next() {
			var seq, unique, partial int
			var name, origin string
			if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
				t.Fatalf("scan index_list(%s): %v", table, err)
			}
			names = append(names, name)
			uniques = append(uniques, unique == 1)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatalf("iterate index_list(%s): %v", table, err)
		}
		rows.Close()

		var out []indexInfo
		for i, name := range names {
			infoRows, err := db.Query(`PRAGMA index_info(` + name + `)`)
			if err != nil {
				t.Fatalf("PRAGMA index_info(%s): %v", name, err)
			}
			var cols []string
			for infoRows.Next() {
				var seqno, cid int
				var colName string
				if err := infoRows.Scan(&seqno, &cid, &colName); err != nil {
					infoRows.Close()
					t.Fatalf("scan index_info(%s): %v", name, err)
				}
				cols = append(cols, colName)
			}
			if err := infoRows.Err(); err != nil {
				infoRows.Close()
				t.Fatalf("iterate index_info(%s): %v", name, err)
			}
			infoRows.Close()
			out = append(out, indexInfo{columns: cols, unique: uniques[i]})
		}
		return out
	}

	hasIndex := func(table string, cols []string, unique bool) bool {
		for _, idx := range indexes(table) {
			if idx.unique == unique && reflect.DeepEqual(idx.columns, cols) {
				return true
			}
		}
		return false
	}

	if !hasIndex("banks", []string{"name"}, true) {
		t.Error("banks missing UNIQUE (name)")
	}
	if !hasIndex("record_tags", []string{"bank_id", "key", "value"}, false) {
		t.Error("record_tags missing index (bank_id, key, value)")
	}
	if !hasIndex("record_tags", []string{"record_type", "record_id", "key"}, true) {
		t.Error("record_tags missing PK/UNIQUE (record_type, record_id, key)")
	}
	if !hasIndex("kb_documents", []string{"bank_id", "source"}, true) {
		t.Error("kb_documents missing UNIQUE (bank_id, source)")
	}
	if !hasIndex("kb_chunks", []string{"document_id", "ordinal"}, true) {
		t.Error("kb_chunks missing UNIQUE (document_id, ordinal)")
	}
	if !hasIndex("memory_sources", []string{"memory_id", "event_id"}, true) {
		t.Error("memory_sources missing PK (memory_id, event_id)")
	}
	if !hasIndex("embeddings", []string{"owner_type", "owner_id", "model"}, true) {
		t.Error("embeddings missing PK (owner_type, owner_id, model)")
	}
}

func TestForeignKeysAndConstraintsEnforced(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)

	mustExec(t, db, `INSERT INTO banks (id, name, created_at) VALUES ('b1', 'Bank', '2026-01-01T00:00:00Z')`)

	// FK violation on insert.
	if _, err := db.Exec(`INSERT INTO events (id, bank_id, event_type, content, occurred_at, recorded_at) VALUES ('e1', 'missing', 'message', 'hello', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err == nil {
		t.Fatal("expected foreign key violation for events.bank_id, got nil")
	} else if !strings.Contains(strings.ToUpper(err.Error()), "FOREIGN KEY") {
		t.Fatalf("expected FOREIGN KEY error, got %v", err)
	}

	// Valid base rows.
	mustExec(t, db, `INSERT INTO events (id, bank_id, event_type, content, occurred_at, recorded_at) VALUES ('e1', 'b1', 'message', 'hello', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO memories (id, bank_id, kind, content, created_at, updated_at) VALUES ('m1', 'b1', 'fact', 'fact', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO memory_sources (memory_id, event_id, role) VALUES ('m1', 'e1', 'evidence')`)

	// Duplicate record_tags key rejected.
	mustExec(t, db, `INSERT INTO record_tags (bank_id, record_type, record_id, key, value) VALUES ('b1', 'memory', 'm1', 'user', 'u1')`)
	if _, err := db.Exec(`INSERT INTO record_tags (bank_id, record_type, record_id, key, value) VALUES ('b1', 'memory', 'm1', 'user', 'u2')`); err == nil {
		t.Fatal("expected duplicate record_tags key violation")
	}

	// Invalid enum values rejected.
	if _, err := db.Exec(`INSERT INTO record_tags (bank_id, record_type, record_id, key, value) VALUES ('b1', 'bogus', 'm1', 'k', 'v')`); err == nil {
		t.Fatal("expected record_type check violation")
	}
	if _, err := db.Exec(`INSERT INTO memories (id, bank_id, content, status, created_at, updated_at) VALUES ('m2', 'b1', 'x', 'bogus', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err == nil {
		t.Fatal("expected memories.status check violation")
	}
	if _, err := db.Exec(`INSERT INTO memory_sources (memory_id, event_id, role) VALUES ('m1', 'e1', 'bogus')`); err == nil {
		t.Fatal("expected memory_sources.role check violation")
	}
	if _, err := db.Exec(`INSERT INTO embeddings (owner_type, owner_id, bank_id, model, dim, vector) VALUES ('event', 'e1', 'b1', 'm', 2, x'00')`); err == nil {
		t.Fatal("expected embeddings.owner_type check violation")
	}

	// kb_documents unique (bank_id, source) and kb_chunks unique (document_id, ordinal).
	mustExec(t, db, `INSERT INTO kb_documents (id, bank_id, source, content) VALUES ('d1', 'b1', 'doc.md', 'content')`)
	if _, err := db.Exec(`INSERT INTO kb_documents (id, bank_id, source, content) VALUES ('d2', 'b1', 'doc.md', 'other')`); err == nil {
		t.Fatal("expected duplicate kb_documents (bank_id, source) violation")
	}
	mustExec(t, db, `INSERT INTO kb_chunks (id, document_id, bank_id, ordinal, text) VALUES ('c1', 'd1', 'b1', 0, 'chunk')`)
	if _, err := db.Exec(`INSERT INTO kb_chunks (id, document_id, bank_id, ordinal, text) VALUES ('c2', 'd1', 'b1', 0, 'dup')`); err == nil {
		t.Fatal("expected duplicate kb_chunks (document_id, ordinal) violation")
	}

	// Deleting an event cascades memory_sources.
	mustExec(t, db, `DELETE FROM events WHERE id = 'e1'`)
	var sources int
	if err := db.QueryRow(`SELECT COUNT(*) FROM memory_sources WHERE event_id = 'e1'`).Scan(&sources); err != nil {
		t.Fatalf("count memory_sources: %v", err)
	}
	if sources != 0 {
		t.Fatalf("memory_sources after event delete = %d, want 0", sources)
	}
}
