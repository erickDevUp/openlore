package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/oklog/ulid/v2"

	"openlore/internal/features/banks"
	"openlore/internal/features/events"
	"openlore/internal/features/tags"
	"openlore/internal/modelregistry"
)

func setupStore(t *testing.T) (*Store, *sql.DB) {
	t.Helper()
	db := openTestDB(t)
	migrateTestDB(t, db)
	return NewStore(db), db
}

func strPtr(s string) *string        { return &s }
func timePtr(t time.Time) *time.Time { return &t }

func seedMemoryRow(t *testing.T, db *sql.DB, id, bankID, status, updatedAt string) {
	t.Helper()
	mustExec(t, db, `INSERT INTO memories (id, bank_id, kind, content, status, created_at, updated_at)
		VALUES (?, ?, 'fact', ?, ?, '2026-01-01T00:00:00Z', ?)`, id, bankID, "seed "+id, status, updatedAt)
}

func seedMemorySourceRow(t *testing.T, db *sql.DB, memoryID, eventID, role string) {
	t.Helper()
	mustExec(t, db, `INSERT INTO memory_sources (memory_id, event_id, role) VALUES (?, ?, ?)`, memoryID, eventID, role)
}

func TestEnsureBankCreatesWithDefaultsAndGetBank(t *testing.T) {
	store, db := setupStore(t)
	ctx := context.Background()

	id, err := store.EnsureBank(ctx, "Acme")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	if _, err := ulid.Parse(id); err != nil {
		t.Fatalf("EnsureBank id %q is not a ULID: %v", id, err)
	}

	sameID, err := store.EnsureBank(ctx, "Acme")
	if err != nil {
		t.Fatalf("EnsureBank existing: %v", err)
	}
	if sameID != id {
		t.Fatalf("EnsureBank existing returned %q, want %q", sameID, id)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM banks`).Scan(&count); err != nil {
		t.Fatalf("count banks: %v", err)
	}
	if count != 1 {
		t.Fatalf("banks count = %d, want 1", count)
	}

	bank, err := store.GetBank(ctx, id)
	if err != nil {
		t.Fatalf("GetBank: %v", err)
	}
	if bank.ID != id || bank.Name != "Acme" {
		t.Fatalf("GetBank = %+v, want id=%q name=Acme", bank, id)
	}
	if bank.Config.Retrieval.TopK != 10 || bank.Config.Retrieval.ContextTokens != 800 {
		t.Fatalf("default retrieval config = %+v, want top_k=10 context_tokens=800", bank.Config.Retrieval)
	}
	defaultModel := modelregistry.Default()
	if bank.Config.Embedding == nil || bank.Config.Embedding.Model != defaultModel.ID || bank.Config.Embedding.Dim != defaultModel.Dim {
		t.Fatalf("default embedding config = %+v, want %s/%d", bank.Config.Embedding, defaultModel.ID, defaultModel.Dim)
	}
	if bank.Config.Embedding.Model != "ibm-granite/granite-embedding-97m-multilingual-r2" || bank.Config.Embedding.Dim != 384 {
		t.Fatalf("default bank embedding = %s/%d, want granite 384", bank.Config.Embedding.Model, bank.Config.Embedding.Dim)
	}
	if bank.CreatedAt.IsZero() || bank.CreatedAt.Location() != time.UTC {
		t.Fatalf("CreatedAt = %v, want non-zero UTC", bank.CreatedAt)
	}

	// A bank row with empty/partial config still reports documented retrieval
	// defaults and stays lexical-only (existing stored config is kept).
	mustExec(t, db, `UPDATE banks SET config_json = '{}' WHERE id = ?`, id)
	bank, err = store.GetBank(ctx, id)
	if err != nil {
		t.Fatalf("GetBank with empty config: %v", err)
	}
	if bank.Config.Retrieval.TopK != 10 || bank.Config.Retrieval.ContextTokens != 800 {
		t.Fatalf("empty config defaults = %+v, want top_k=10 context_tokens=800", bank.Config.Retrieval)
	}
	if bank.Config.Embedding != nil {
		t.Fatalf("empty stored config embedding = %+v, want nil (lexical-only)", bank.Config.Embedding)
	}

	otherID, err := store.EnsureBank(ctx, "Beta")
	if err != nil {
		t.Fatalf("EnsureBank Beta: %v", err)
	}
	if otherID == id {
		t.Fatalf("EnsureBank Beta reused id %q", id)
	}

	if _, err := store.GetBank(ctx, "missing"); !errors.Is(err, banks.ErrNotFound) {
		t.Fatalf("GetBank missing error = %v, want banks.ErrNotFound", err)
	}
	if _, err := store.EnsureBank(ctx, "   "); !errors.Is(err, banks.ErrInvalidName) {
		t.Fatalf("EnsureBank empty name error = %v, want banks.ErrInvalidName", err)
	}
}

func TestTagsCRUDAndBankIsolation(t *testing.T) {
	store, db := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")

	event, err := store.InsertEvent(ctx, bankA, events.InsertInput{EventType: "note", Content: "hello tags"})
	if err != nil {
		t.Fatalf("InsertEvent: %v", err)
	}
	// Seed a memory row directly to cover the memory record_type before slice (b) memory repos.
	seedMemoryRow(t, db, "mem-1", bankA, "active", "2026-01-01T00:00:00Z")
	if err := store.SetTag(ctx, bankA, tags.Memory, "mem-1", "kind_tag", "value"); err != nil {
		t.Fatalf("SetTag memory: %v", err)
	}

	if err := store.SetTag(ctx, bankA, tags.Event, event.ID, "project", "openlore"); err != nil {
		t.Fatalf("SetTag: %v", err)
	}
	// Upsert one value per key.
	if err := store.SetTag(ctx, bankA, tags.Event, event.ID, "project", "other"); err != nil {
		t.Fatalf("SetTag update: %v", err)
	}
	if err := store.SetTags(ctx, bankA, tags.Event, event.ID, map[string]string{
		"user": "u1",
		"team": "core",
	}); err != nil {
		t.Fatalf("SetTags: %v", err)
	}

	got, err := store.GetTags(ctx, bankA, tags.Event, event.ID)
	if err != nil {
		t.Fatalf("GetTags: %v", err)
	}
	want := map[string]string{"project": "other", "user": "u1", "team": "core"}
	if len(got) != len(want) {
		t.Fatalf("GetTags = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("GetTags[%q] = %q, want %q", k, got[k], v)
		}
	}
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM record_tags WHERE bank_id = ? AND record_type = 'event' AND record_id = ?`, bankA, event.ID).Scan(&rows); err != nil {
		t.Fatalf("count tags: %v", err)
	}
	if rows != 3 {
		t.Fatalf("record_tags rows = %d, want 3", rows)
	}

	// Bank isolation for reads, updates and deletes.
	gotB, err := store.GetTags(ctx, bankB, tags.Event, event.ID)
	if err != nil {
		t.Fatalf("GetTags cross-bank: %v", err)
	}
	if len(gotB) != 0 {
		t.Fatalf("cross-bank GetTags = %v, want empty", gotB)
	}
	if err := store.SetTag(ctx, bankB, tags.Event, event.ID, "project", "hijack"); !errors.Is(err, tags.ErrRecordNotFound) {
		t.Fatalf("cross-bank SetTag error = %v, want tags.ErrRecordNotFound", err)
	}
	if err := store.DeleteTag(ctx, bankB, tags.Event, event.ID, "project"); err != nil {
		t.Fatalf("cross-bank DeleteTag: %v", err)
	}
	if err := store.DeleteTags(ctx, bankB, tags.Event, event.ID); err != nil {
		t.Fatalf("cross-bank DeleteTags: %v", err)
	}
	got, _ = store.GetTags(ctx, bankA, tags.Event, event.ID)
	if got["project"] != "other" || len(got) != 3 {
		t.Fatalf("cross-bank ops mutated bank A tags: %v", got)
	}

	// Delete one tag, then all.
	if err := store.DeleteTag(ctx, bankA, tags.Event, event.ID, "user"); err != nil {
		t.Fatalf("DeleteTag: %v", err)
	}
	got, _ = store.GetTags(ctx, bankA, tags.Event, event.ID)
	if _, ok := got["user"]; ok || len(got) != 2 {
		t.Fatalf("after DeleteTag = %v, want project+team", got)
	}
	if err := store.DeleteTag(ctx, bankA, tags.Event, event.ID, "absent"); err != nil {
		t.Fatalf("DeleteTag absent: %v", err)
	}
	if err := store.DeleteTags(ctx, bankA, tags.Event, event.ID); err != nil {
		t.Fatalf("DeleteTags: %v", err)
	}
	got, _ = store.GetTags(ctx, bankA, tags.Event, event.ID)
	if len(got) != 0 {
		t.Fatalf("after DeleteTags = %v, want empty", got)
	}

	// Validation.
	if err := store.SetTag(ctx, bankA, tags.RecordType("bogus"), event.ID, "k", "v"); !errors.Is(err, tags.ErrInvalidRecordType) {
		t.Fatalf("bogus record type error = %v, want tags.ErrInvalidRecordType", err)
	}
	for _, kv := range [][2]string{{"", "v"}, {"k", ""}, {"   ", "v"}, {"k", "   "}} {
		if err := store.SetTag(ctx, bankA, tags.Event, event.ID, kv[0], kv[1]); !errors.Is(err, tags.ErrInvalidTag) {
			t.Fatalf("SetTag(%q,%q) error = %v, want tags.ErrInvalidTag", kv[0], kv[1], err)
		}
	}
	if err := store.SetTag(ctx, bankA, tags.Event, "missing-event", "k", "v"); !errors.Is(err, tags.ErrRecordNotFound) {
		t.Fatalf("SetTag missing record error = %v, want tags.ErrRecordNotFound", err)
	}
	// Memory tag readback.
	memTags, err := store.GetTags(ctx, bankA, tags.Memory, "mem-1")
	if err != nil || memTags["kind_tag"] != "value" {
		t.Fatalf("memory GetTags = %v, %v", memTags, err)
	}
}

func TestEventsInsertGetBankIsolationAndFTS(t *testing.T) {
	store, db := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")

	occurred := time.Date(2026, 2, 3, 4, 5, 6, 7000, time.FixedZone("ART", -3*3600))
	recorded := time.Date(2026, 2, 3, 5, 0, 0, 0, time.UTC)
	retention := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	ev, err := store.InsertEvent(ctx, bankA, events.InsertInput{
		EventType:      "note",
		Actor:          strPtr("agent-1"),
		Content:        "Tomamos café y decisión",
		OccurredAt:     occurred,
		RecordedAt:     recorded,
		Source:         strPtr("chat"),
		MetadataJSON:   strPtr(`{"k":"v"}`),
		RetentionUntil: &retention,
	})
	if err != nil {
		t.Fatalf("InsertEvent: %v", err)
	}
	if _, err := ulid.Parse(ev.ID); err != nil {
		t.Fatalf("event id %q not ULID: %v", ev.ID, err)
	}
	if ev.BankID != bankA || ev.EventType != "note" || ev.Content != "Tomamos café y decisión" {
		t.Fatalf("InsertEvent result = %+v", ev)
	}
	if ev.OccurredAt.Location() != time.UTC || !ev.OccurredAt.Equal(occurred) {
		t.Fatalf("OccurredAt = %v, want UTC %v", ev.OccurredAt, occurred.UTC())
	}
	if ev.RecordedAt.Location() != time.UTC || !ev.RecordedAt.Equal(recorded) {
		t.Fatalf("RecordedAt = %v, want %v", ev.RecordedAt, recorded)
	}
	if ev.Actor == nil || *ev.Actor != "agent-1" || ev.Source == nil || *ev.Source != "chat" {
		t.Fatalf("nullable fields not preserved: %+v", ev)
	}
	if ev.MetadataJSON == nil || *ev.MetadataJSON != `{"k":"v"}` {
		t.Fatalf("MetadataJSON = %v", ev.MetadataJSON)
	}
	if ev.RetentionUntil == nil || !ev.RetentionUntil.Equal(retention) {
		t.Fatalf("RetentionUntil = %v, want %v", ev.RetentionUntil, retention)
	}

	// Stored timestamp is UTC ISO-8601.
	var storedOccurred string
	if err := db.QueryRow(`SELECT occurred_at FROM events WHERE id = ?`, ev.ID).Scan(&storedOccurred); err != nil {
		t.Fatalf("read occurred_at: %v", err)
	}
	if !strings.HasSuffix(storedOccurred, "Z") {
		t.Fatalf("stored occurred_at = %q, want UTC Z suffix", storedOccurred)
	}
	if _, err := time.Parse(time.RFC3339Nano, storedOccurred); err != nil {
		t.Fatalf("stored occurred_at %q not RFC3339: %v", storedOccurred, err)
	}

	got, err := store.GetEvent(ctx, bankA, ev.ID)
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	if got.ID != ev.ID || got.Content != ev.Content || got.EventType != ev.EventType {
		t.Fatalf("GetEvent = %+v, want %+v", got, ev)
	}

	// Defaults for zero timestamps.
	ev2, err := store.InsertEvent(ctx, bankA, events.InsertInput{EventType: "note", Content: "second"})
	if err != nil {
		t.Fatalf("InsertEvent defaults: %v", err)
	}
	if ev2.OccurredAt.IsZero() || ev2.RecordedAt.IsZero() || ev2.OccurredAt.Location() != time.UTC {
		t.Fatalf("default timestamps = %v / %v", ev2.OccurredAt, ev2.RecordedAt)
	}

	// FTS trigger indexes event content and matches accents.
	var matched string
	if err := db.QueryRow(`SELECT e.id FROM events_fts JOIN events e ON e.rowid = events_fts.rowid WHERE events_fts MATCH 'cafe'`).Scan(&matched); err != nil {
		t.Fatalf("events_fts cafe match: %v", err)
	}
	if matched != ev.ID {
		t.Fatalf("events_fts matched %q, want %q", matched, ev.ID)
	}

	// Bank isolation and not-found.
	if _, err := store.GetEvent(ctx, bankB, ev.ID); !errors.Is(err, events.ErrNotFound) {
		t.Fatalf("GetEvent other bank error = %v, want events.ErrNotFound", err)
	}
	if _, err := store.GetEvent(ctx, bankA, "missing"); !errors.Is(err, events.ErrNotFound) {
		t.Fatalf("GetEvent missing error = %v, want events.ErrNotFound", err)
	}
	if err := store.DeleteEvent(ctx, bankB, ev.ID); !errors.Is(err, events.ErrNotFound) {
		t.Fatalf("DeleteEvent other bank error = %v, want events.ErrNotFound", err)
	}
	if _, err := store.GetEvent(ctx, bankA, ev.ID); err != nil {
		t.Fatalf("event should survive cross-bank delete: %v", err)
	}
	if _, err := store.InsertEvent(ctx, "missing-bank", events.InsertInput{EventType: "note", Content: "x"}); !errors.Is(err, banks.ErrNotFound) {
		t.Fatalf("InsertEvent missing bank error = %v, want banks.ErrNotFound", err)
	}
	if _, err := store.InsertEvent(ctx, bankA, events.InsertInput{EventType: "", Content: "x"}); !errors.Is(err, events.ErrInvalidInput) {
		t.Fatalf("InsertEvent empty type error = %v, want events.ErrInvalidInput", err)
	}
}

func TestDeleteEventCleansTagsSourcesFTSAndRetractsOrphans(t *testing.T) {
	store, db := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")

	e1, err := store.InsertEvent(ctx, bankA, events.InsertInput{EventType: "note", Content: "secreto uno"})
	if err != nil {
		t.Fatalf("insert e1: %v", err)
	}
	e2, err := store.InsertEvent(ctx, bankA, events.InsertInput{EventType: "note", Content: "secreto dos"})
	if err != nil {
		t.Fatalf("insert e2: %v", err)
	}
	if err := store.SetTag(ctx, bankA, tags.Event, e1.ID, "k", "v"); err != nil {
		t.Fatalf("SetTag e1: %v", err)
	}
	if err := store.SetTag(ctx, bankA, tags.Event, e2.ID, "k", "v"); err != nil {
		t.Fatalf("SetTag e2: %v", err)
	}

	oldTS := "2026-01-01T00:00:00Z"
	seedMemoryRow(t, db, "m-orphan", bankA, "active", oldTS)
	seedMemoryRow(t, db, "m-keep", bankA, "active", oldTS)
	seedMemoryRow(t, db, "m-e2", bankA, "active", oldTS)
	seedMemorySourceRow(t, db, "m-orphan", e1.ID, "evidence")
	seedMemorySourceRow(t, db, "m-keep", e1.ID, "evidence")
	seedMemorySourceRow(t, db, "m-keep", e2.ID, "evidence")
	seedMemorySourceRow(t, db, "m-e2", e2.ID, "evidence")

	var before int
	if err := db.QueryRow(`SELECT COUNT(*) FROM memory_sources WHERE event_id = ?`, e1.ID).Scan(&before); err != nil {
		t.Fatalf("count sources before: %v", err)
	}
	if before != 2 {
		t.Fatalf("sources before = %d, want 2", before)
	}

	if err := store.DeleteEvent(ctx, bankA, e1.ID); err != nil {
		t.Fatalf("DeleteEvent: %v", err)
	}

	if _, err := store.GetEvent(ctx, bankA, e1.ID); !errors.Is(err, events.ErrNotFound) {
		t.Fatalf("deleted event GetEvent error = %v, want ErrNotFound", err)
	}
	if _, err := store.GetEvent(ctx, bankA, e2.ID); err != nil {
		t.Fatalf("e2 should remain: %v", err)
	}
	// FTS row removed and integrity-check passes.
	var ftsCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events_fts WHERE events_fts MATCH 'secreto'`).Scan(&ftsCount); err != nil {
		t.Fatalf("events_fts match after delete: %v", err)
	}
	if ftsCount != 1 {
		t.Fatalf("events_fts match count = %d, want 1 (only e2 remains)", ftsCount)
	}
	if _, err := db.Exec(`INSERT INTO events_fts(events_fts) VALUES('integrity-check')`); err != nil {
		t.Fatalf("events_fts integrity-check: %v", err)
	}
	// Event tags removed.
	tagsAfter, err := store.GetTags(ctx, bankA, tags.Event, e1.ID)
	if err != nil {
		t.Fatalf("GetTags after delete: %v", err)
	}
	if len(tagsAfter) != 0 {
		t.Fatalf("tags after event delete = %v, want empty", tagsAfter)
	}
	var tagRows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM record_tags WHERE record_type = 'event' AND record_id = ?`, e1.ID).Scan(&tagRows); err != nil {
		t.Fatalf("count event tags: %v", err)
	}
	if tagRows != 0 {
		t.Fatalf("event tag rows = %d, want 0", tagRows)
	}
	// Sources for e1 removed; m-keep keeps e2 source.
	var sourceCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM memory_sources WHERE event_id = ?`, e1.ID).Scan(&sourceCount); err != nil {
		t.Fatalf("count e1 sources: %v", err)
	}
	if sourceCount != 0 {
		t.Fatalf("e1 memory_sources = %d, want 0", sourceCount)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM memory_sources WHERE memory_id = 'm-keep'`).Scan(&sourceCount); err != nil {
		t.Fatalf("count m-keep sources: %v", err)
	}
	if sourceCount != 1 {
		t.Fatalf("m-keep sources = %d, want 1", sourceCount)
	}

	// Orphaned memory retracted with updated_at; memories keeping a source stay active.
	var m1Status, m1Updated string
	if err := db.QueryRow(`SELECT status, updated_at FROM memories WHERE id = 'm-orphan'`).Scan(&m1Status, &m1Updated); err != nil {
		t.Fatalf("read m-orphan: %v", err)
	}
	if m1Status != "retracted" {
		t.Fatalf("m-orphan status = %q, want retracted", m1Status)
	}
	if m1Updated == oldTS {
		t.Fatalf("m-orphan updated_at not changed: %q", m1Updated)
	}
	if _, err := time.Parse(time.RFC3339Nano, m1Updated); err != nil {
		t.Fatalf("m-orphan updated_at %q not timestamp: %v", m1Updated, err)
	}
	for _, id := range []string{"m-keep", "m-e2"} {
		var status, updated string
		if err := db.QueryRow(`SELECT status, updated_at FROM memories WHERE id = ?`, id).Scan(&status, &updated); err != nil {
			t.Fatalf("read %s: %v", id, err)
		}
		if status != "active" || updated != oldTS {
			t.Fatalf("%s status/updated_at = %q/%q, want active/%q", id, status, updated, oldTS)
		}
	}
}

func TestPurgeExpiredUsesDeletePathAndBankIsolation(t *testing.T) {
	store, db := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	past := base.Add(-time.Hour)
	future := base.Add(time.Hour)

	ePast, err := store.InsertEvent(ctx, bankA, events.InsertInput{EventType: "note", Content: "caducado unico", RetentionUntil: &past})
	if err != nil {
		t.Fatalf("insert past: %v", err)
	}
	eFuture, err := store.InsertEvent(ctx, bankA, events.InsertInput{EventType: "note", Content: "futuro", RetentionUntil: &future})
	if err != nil {
		t.Fatalf("insert future: %v", err)
	}
	eKept, err := store.InsertEvent(ctx, bankA, events.InsertInput{EventType: "note", Content: "sin retencion"})
	if err != nil {
		t.Fatalf("insert kept: %v", err)
	}
	ePastB, err := store.InsertEvent(ctx, bankB, events.InsertInput{EventType: "note", Content: "caducado unico", RetentionUntil: &past})
	if err != nil {
		t.Fatalf("insert past B: %v", err)
	}
	if err := store.SetTag(ctx, bankA, tags.Event, ePast.ID, "k", "v"); err != nil {
		t.Fatalf("set tag: %v", err)
	}

	oldTS := "2026-01-01T00:00:00Z"
	seedMemoryRow(t, db, "m-a1", bankA, "active", oldTS)
	seedMemoryRow(t, db, "m-a2", bankA, "active", oldTS)
	seedMemoryRow(t, db, "m-b", bankB, "active", oldTS)
	seedMemorySourceRow(t, db, "m-a1", ePast.ID, "evidence")
	seedMemorySourceRow(t, db, "m-a2", ePast.ID, "evidence")
	seedMemorySourceRow(t, db, "m-a2", eFuture.ID, "evidence")
	seedMemorySourceRow(t, db, "m-b", ePastB.ID, "evidence")

	n, err := store.PurgeExpired(ctx, bankA, base)
	if err != nil {
		t.Fatalf("PurgeExpired: %v", err)
	}
	if n != 1 {
		t.Fatalf("PurgeExpired deleted %d, want 1", n)
	}
	if _, err := store.GetEvent(ctx, bankA, ePast.ID); !errors.Is(err, events.ErrNotFound) {
		t.Fatalf("expired event GetEvent error = %v, want ErrNotFound", err)
	}
	for _, id := range []string{eFuture.ID, eKept.ID} {
		if _, err := store.GetEvent(ctx, bankA, id); err != nil {
			t.Fatalf("kept event %s missing: %v", id, err)
		}
	}
	if _, err := store.GetEvent(ctx, bankB, ePastB.ID); err != nil {
		t.Fatalf("expired event in other bank must survive: %v", err)
	}
	tagsAfter, _ := store.GetTags(ctx, bankA, tags.Event, ePast.ID)
	if len(tagsAfter) != 0 {
		t.Fatalf("expired event tags = %v, want empty", tagsAfter)
	}
	var ftsCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events_fts WHERE events_fts MATCH 'caducado'`).Scan(&ftsCount); err != nil {
		t.Fatalf("events_fts expired match: %v", err)
	}
	if ftsCount != 1 {
		t.Fatalf("events_fts 'caducado' after purge = %d, want 1 (bank B only)", ftsCount)
	}
	// m-a1 orphaned -> retracted; m-a2 still sourced by future event -> active.
	var status string
	if err := db.QueryRow(`SELECT status FROM memories WHERE id = 'm-a1'`).Scan(&status); err != nil {
		t.Fatalf("read m-a1: %v", err)
	}
	if status != "retracted" {
		t.Fatalf("m-a1 status = %q, want retracted", status)
	}
	if err := db.QueryRow(`SELECT status FROM memories WHERE id = 'm-a2'`).Scan(&status); err != nil {
		t.Fatalf("read m-a2: %v", err)
	}
	if status != "active" {
		t.Fatalf("m-a2 status = %q, want active", status)
	}
	if err := db.QueryRow(`SELECT status FROM memories WHERE id = 'm-b'`).Scan(&status); err != nil {
		t.Fatalf("read m-b: %v", err)
	}
	if status != "active" {
		t.Fatalf("m-b status = %q, want active", status)
	}

	// Nothing else expired yet.
	n, err = store.PurgeExpired(ctx, bankA, base)
	if err != nil || n != 0 {
		t.Fatalf("second PurgeExpired = %d, %v; want 0, nil", n, err)
	}

	// Later purge removes the future event through the same path and retracts m-a2.
	n, err = store.PurgeExpired(ctx, bankA, future.Add(time.Second))
	if err != nil {
		t.Fatalf("late PurgeExpired: %v", err)
	}
	if n != 1 {
		t.Fatalf("late PurgeExpired deleted %d, want 1", n)
	}
	if err := db.QueryRow(`SELECT status FROM memories WHERE id = 'm-a2'`).Scan(&status); err != nil {
		t.Fatalf("read m-a2 after late purge: %v", err)
	}
	if status != "retracted" {
		t.Fatalf("m-a2 status after late purge = %q, want retracted", status)
	}
	if _, err := store.GetEvent(ctx, bankA, eKept.ID); err != nil {
		t.Fatalf("no-retention event should survive: %v", err)
	}
}

// Compile-time check that config JSON round-trips through the banks contract.
func TestBankConfigDefaultsJSON(t *testing.T) {
	var cfg banks.Config
	if err := json.Unmarshal([]byte(`{"retrieval":{"top_k":3}}`), &cfg); err != nil {
		t.Fatalf("unmarshal config: %v", err)
	}
	cfg.ApplyDefaults()
	if cfg.Retrieval.TopK != 3 || cfg.Retrieval.ContextTokens != 800 {
		t.Fatalf("partial config defaults = %+v", cfg.Retrieval)
	}
}
