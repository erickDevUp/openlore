package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/oklog/ulid/v2"

	"openlore/internal/features/banks"
	"openlore/internal/features/events"
	"openlore/internal/features/memory"
	"openlore/internal/features/tags"
)

func memoryIDForContent(t *testing.T, store *Store, ctx context.Context, bankID, content string) string {
	t.Helper()
	var id string
	if err := store.DB().QueryRowContext(ctx, `SELECT id FROM memories WHERE bank_id = ? AND content = ? ORDER BY created_at DESC, id DESC LIMIT 1`, bankID, content).Scan(&id); err != nil {
		t.Fatalf("find memory id for content %q: %v", content, err)
	}
	return id
}

func countRows(t *testing.T, store *Store, ctx context.Context, query string, args ...any) int {
	t.Helper()
	var n int
	if err := store.DB().QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		t.Fatalf("count query %q: %v", query, err)
	}
	return n
}

func TestRememberWithoutKindCreatesEventOnly(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, err := lexicalBank(t, store, ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}

	res, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "raw message without kind",
		Tags:    map[string]string{"user": "u1", "session": "s1"},
	})
	if err != nil {
		t.Fatalf("Remember: %v", err)
	}
	if len(res.EventIDs) != 1 {
		t.Fatalf("EventIDs = %v, want one event id", res.EventIDs)
	}
	if _, err := ulid.Parse(res.EventIDs[0]); err != nil {
		t.Fatalf("event id %q not ULID: %v", res.EventIDs[0], err)
	}

	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM events WHERE bank_id = ?`, bankID); n != 1 {
		t.Fatalf("events count = %d, want 1", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memories WHERE bank_id = ?`, bankID); n != 0 {
		t.Fatalf("memories count = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memory_sources`); n != 0 {
		t.Fatalf("memory_sources count = %d, want 0", n)
	}

	ev, err := store.GetEvent(ctx, bankID, res.EventIDs[0])
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	if ev.EventType != events.TypeRemember || ev.Content != "raw message without kind" {
		t.Fatalf("event = %+v, want type=%q content=raw message", ev, events.TypeRemember)
	}
	gotTags, err := store.GetTags(ctx, bankID, tags.Event, ev.ID)
	if err != nil {
		t.Fatalf("GetTags event: %v", err)
	}
	if len(gotTags) != 2 || gotTags["user"] != "u1" || gotTags["session"] != "s1" {
		t.Fatalf("event tags = %v", gotTags)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM events_fts WHERE events_fts MATCH 'message'`); n != 1 {
		t.Fatalf("events_fts match 'message' = %d, want 1", n)
	}

	// Validation and bank checks.
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{Content: "   "}); !errors.Is(err, memory.ErrInvalidInput) {
		t.Fatalf("empty content error = %v, want memory.ErrInvalidInput", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{Content: "x", Tags: map[string]string{"": "v"}}); !errors.Is(err, tags.ErrInvalidTag) {
		t.Fatalf("invalid tag error = %v, want tags.ErrInvalidTag", err)
	}
	if _, err := store.Remember(ctx, "missing-bank", memory.RememberInput{Content: "x"}); !errors.Is(err, banks.ErrNotFound) {
		t.Fatalf("unknown bank error = %v, want banks.ErrNotFound", err)
	}
}

func TestRememberWithKindCreatesEventMemorySourceAndTags(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, err := lexicalBank(t, store, ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	inputTags := map[string]string{"project": "openlore", "user": "u1"}

	res, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "Prefiere café sin azúcar",
		Kind:    "preference",
		Tags:    inputTags,
	})
	if err != nil {
		t.Fatalf("Remember: %v", err)
	}
	if len(res.EventIDs) != 1 {
		t.Fatalf("EventIDs = %v, want one event id", res.EventIDs)
	}

	ev, err := store.GetEvent(ctx, bankID, res.EventIDs[0])
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	if ev.EventType != events.TypeRemember || ev.Content != "Prefiere café sin azúcar" {
		t.Fatalf("event = %+v", ev)
	}
	eventTags, _ := store.GetTags(ctx, bankID, tags.Event, ev.ID)
	if len(eventTags) != 2 || eventTags["project"] != "openlore" || eventTags["user"] != "u1" {
		t.Fatalf("event tags = %v, want %v", eventTags, inputTags)
	}

	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memories WHERE bank_id = ?`, bankID); n != 1 {
		t.Fatalf("memories count = %d, want 1", n)
	}
	memoryID := memoryIDForContent(t, store, ctx, bankID, "Prefiere café sin azúcar")

	detail, err := store.ReadMemory(ctx, bankID, memoryID)
	if err != nil {
		t.Fatalf("ReadMemory: %v", err)
	}
	if detail.ID != memoryID || detail.BankID != bankID {
		t.Fatalf("detail ids = %q/%q", detail.ID, detail.BankID)
	}
	if detail.Kind == nil || *detail.Kind != "preference" {
		t.Fatalf("detail.Kind = %v, want preference", detail.Kind)
	}
	if detail.Content != "Prefiere café sin azúcar" || detail.Status != memory.StatusActive {
		t.Fatalf("detail = %+v", detail.Memory)
	}
	if detail.Confidence != nil || detail.ValidFrom != nil || detail.ValidUntil != nil || detail.SupersedesID != nil || detail.MetadataJSON != nil {
		t.Fatalf("unexpected optional fields: %+v", detail.Memory)
	}
	if detail.CreatedAt.IsZero() || detail.UpdatedAt.IsZero() || detail.CreatedAt.Location() != time.UTC {
		t.Fatalf("timestamps = %v / %v", detail.CreatedAt, detail.UpdatedAt)
	}
	memoryTags, err := store.GetTags(ctx, bankID, tags.Memory, memoryID)
	if err != nil {
		t.Fatalf("GetTags memory: %v", err)
	}
	if len(memoryTags) != 2 || memoryTags["project"] != "openlore" || memoryTags["user"] != "u1" {
		t.Fatalf("memory tags = %v, want %v", memoryTags, inputTags)
	}
	if len(detail.Tags) != 2 || detail.Tags["project"] != "openlore" || detail.Tags["user"] != "u1" {
		t.Fatalf("detail.Tags = %v, want %v", detail.Tags, inputTags)
	}
	if len(detail.Sources) != 1 {
		t.Fatalf("sources = %+v, want 1", detail.Sources)
	}
	src := detail.Sources[0]
	if src.EventID != ev.ID || src.Role != memory.RoleEvidence || src.Quote != nil {
		t.Fatalf("source = %+v, want event=%q role=evidence quote=nil", src, ev.ID)
	}
	if src.EventType != events.TypeRemember || src.EventContent != "Prefiere café sin azúcar" || src.EventOccurredAt.IsZero() {
		t.Fatalf("source event detail = %+v", src)
	}

	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memory_sources WHERE memory_id = ? AND event_id = ? AND role = 'evidence'`, memoryID, ev.ID); n != 1 {
		t.Fatalf("memory_sources evidence rows = %d, want 1", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM record_tags WHERE record_type = 'memory' AND record_id = ?`, memoryID); n != 2 {
		t.Fatalf("memory record_tags rows = %d, want 2", n)
	}
}

func TestReadMemoryFullObjectAndBankIsolation(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")

	e1, err := store.InsertEvent(ctx, bankA, events.InsertInput{
		EventType:  "note",
		Content:    "evidence text",
		OccurredAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("insert e1: %v", err)
	}
	e2, err := store.InsertEvent(ctx, bankA, events.InsertInput{
		EventType:  "note",
		Content:    "contradicting text",
		OccurredAt: time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("insert e2: %v", err)
	}

	base, err := store.InsertMemory(ctx, bankA, memory.InsertInput{
		Kind:    strPtr("fact"),
		Content: "base memory",
		Status:  memory.StatusActive,
		Sources: []memory.NewSource{{EventID: e1.ID, Role: memory.RoleEvidence}},
		Tags:    map[string]string{"k": "v"},
	})
	if err != nil {
		t.Fatalf("InsertMemory base: %v", err)
	}

	confidence := 0.75
	validFrom := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	validUntil := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	metadata := `{"source":"test"}`
	quote := "exact evidence quote"
	inserted, err := store.InsertMemory(ctx, bankA, memory.InsertInput{
		Kind:         strPtr("decision"),
		Content:      "full memory object",
		Status:       memory.StatusSuperseded,
		Confidence:   &confidence,
		ValidFrom:    &validFrom,
		ValidUntil:   &validUntil,
		SupersedesID: &base.ID,
		MetadataJSON: &metadata,
		Sources: []memory.NewSource{
			{EventID: e1.ID, Role: memory.RoleEvidence, Quote: &quote},
			{EventID: e2.ID, Role: memory.RoleContradicts},
		},
		Tags: map[string]string{"user": "u1", "agent": "a1"},
	})
	if err != nil {
		t.Fatalf("InsertMemory full: %v", err)
	}
	if _, err := ulid.Parse(inserted.ID); err != nil {
		t.Fatalf("memory id %q not ULID: %v", inserted.ID, err)
	}

	detail, err := store.ReadMemory(ctx, bankA, inserted.ID)
	if err != nil {
		t.Fatalf("ReadMemory: %v", err)
	}
	if detail.ID != inserted.ID || detail.BankID != bankA {
		t.Fatalf("ids = %q/%q", detail.ID, detail.BankID)
	}
	if detail.Kind == nil || *detail.Kind != "decision" {
		t.Fatalf("Kind = %v", detail.Kind)
	}
	if detail.Content != "full memory object" || detail.Status != memory.StatusSuperseded {
		t.Fatalf("content/status = %q/%q", detail.Content, detail.Status)
	}
	if detail.Confidence == nil || *detail.Confidence != confidence {
		t.Fatalf("Confidence = %v, want %v", detail.Confidence, confidence)
	}
	if detail.ValidFrom == nil || !detail.ValidFrom.Equal(validFrom) || detail.ValidUntil == nil || !detail.ValidUntil.Equal(validUntil) {
		t.Fatalf("valid range = %v / %v", detail.ValidFrom, detail.ValidUntil)
	}
	if detail.SupersedesID == nil || *detail.SupersedesID != base.ID {
		t.Fatalf("SupersedesID = %v, want %q", detail.SupersedesID, base.ID)
	}
	if detail.MetadataJSON == nil || *detail.MetadataJSON != metadata {
		t.Fatalf("MetadataJSON = %v", detail.MetadataJSON)
	}
	if detail.CreatedAt.IsZero() || detail.UpdatedAt.IsZero() || detail.CreatedAt.Location() != time.UTC {
		t.Fatalf("timestamps = %v / %v", detail.CreatedAt, detail.UpdatedAt)
	}
	if len(detail.Tags) != 2 || detail.Tags["user"] != "u1" || detail.Tags["agent"] != "a1" {
		t.Fatalf("tags = %v", detail.Tags)
	}
	if len(detail.Sources) != 2 {
		t.Fatalf("sources = %+v, want 2", detail.Sources)
	}
	if detail.Sources[0].EventID != e1.ID || detail.Sources[0].Role != memory.RoleEvidence || detail.Sources[0].Quote == nil || *detail.Sources[0].Quote != quote || detail.Sources[0].EventContent != "evidence text" {
		t.Fatalf("source[0] = %+v", detail.Sources[0])
	}
	if detail.Sources[1].EventID != e2.ID || detail.Sources[1].Role != memory.RoleContradicts || detail.Sources[1].Quote != nil || detail.Sources[1].EventContent != "contradicting text" {
		t.Fatalf("source[1] = %+v", detail.Sources[1])
	}

	// Not found and cross-bank isolation.
	if _, err := store.ReadMemory(ctx, bankA, "missing"); !errors.Is(err, memory.ErrNotFound) {
		t.Fatalf("ReadMemory missing error = %v, want memory.ErrNotFound", err)
	}
	if _, err := store.ReadMemory(ctx, bankB, inserted.ID); !errors.Is(err, memory.ErrNotFound) {
		t.Fatalf("ReadMemory other bank error = %v, want memory.ErrNotFound", err)
	}
}

func TestInsertMemoryValidation(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")
	evA, _ := store.InsertEvent(ctx, bankA, events.InsertInput{EventType: "note", Content: "A event"})

	if _, err := store.InsertMemory(ctx, bankA, memory.InsertInput{Content: "  "}); !errors.Is(err, memory.ErrInvalidInput) {
		t.Fatalf("empty content error = %v, want memory.ErrInvalidInput", err)
	}
	if _, err := store.InsertMemory(ctx, bankA, memory.InsertInput{Content: "x", Status: "bogus"}); !errors.Is(err, memory.ErrInvalidInput) {
		t.Fatalf("invalid status error = %v, want memory.ErrInvalidInput", err)
	}
	if _, err := store.InsertMemory(ctx, bankA, memory.InsertInput{Content: "x", Sources: []memory.NewSource{{EventID: evA.ID, Role: "bogus"}}}); !errors.Is(err, memory.ErrInvalidInput) {
		t.Fatalf("invalid role error = %v, want memory.ErrInvalidInput", err)
	}
	if _, err := store.InsertMemory(ctx, bankA, memory.InsertInput{Content: "x", Sources: []memory.NewSource{{EventID: "missing", Role: memory.RoleEvidence}}}); !errors.Is(err, memory.ErrSourceNotFound) {
		t.Fatalf("missing source event error = %v, want memory.ErrSourceNotFound", err)
	}
	if _, err := store.InsertMemory(ctx, bankB, memory.InsertInput{Content: "x", Sources: []memory.NewSource{{EventID: evA.ID, Role: memory.RoleEvidence}}}); !errors.Is(err, memory.ErrSourceNotFound) {
		t.Fatalf("cross-bank source event error = %v, want memory.ErrSourceNotFound", err)
	}
	if _, err := store.InsertMemory(ctx, bankA, memory.InsertInput{Content: "x", Sources: []memory.NewSource{{EventID: evA.ID, Role: memory.RoleEvidence}, {EventID: evA.ID, Role: memory.RoleEvidence}}}); !errors.Is(err, memory.ErrInvalidInput) {
		t.Fatalf("duplicate source error = %v, want memory.ErrInvalidInput", err)
	}
	if _, err := store.InsertMemory(ctx, bankA, memory.InsertInput{Content: "x", Sources: []memory.NewSource{{EventID: evA.ID, Role: memory.RoleEvidence}}, Tags: map[string]string{"": "v"}}); !errors.Is(err, tags.ErrInvalidTag) {
		t.Fatalf("invalid tag error = %v, want tags.ErrInvalidTag", err)
	}
	baseB, err := store.InsertMemory(ctx, bankB, memory.InsertInput{Content: "base B", Sources: []memory.NewSource{{EventID: evOK(t, store, ctx, bankB).ID, Role: memory.RoleEvidence}}})
	if err != nil {
		t.Fatalf("base B: %v", err)
	}
	if _, err := store.InsertMemory(ctx, bankA, memory.InsertInput{Content: "x", SupersedesID: &baseB.ID, Sources: []memory.NewSource{{EventID: evA.ID, Role: memory.RoleEvidence}}}); err == nil {
		t.Fatal("expected cross-bank supersedes error")
	} else if !errors.Is(err, memory.ErrInvalidInput) && !errors.Is(err, memory.ErrNotFound) {
		t.Fatalf("cross-bank supersedes error = %v, want ErrInvalidInput or ErrNotFound", err)
	}
}

func evOK(t *testing.T, store *Store, ctx context.Context, bankID string) events.Event {
	t.Helper()
	ev, err := store.InsertEvent(ctx, bankID, events.InsertInput{EventType: "note", Content: "base event"})
	if err != nil {
		t.Fatalf("InsertEvent: %v", err)
	}
	return ev
}

func TestSearchLexicalBM25AccentsAndShape(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, _ := lexicalBank(t, store, ctx, "A")

	create := func(content, kind string, tagValues map[string]string) string {
		t.Helper()
		if _, err := store.Remember(ctx, bankID, memory.RememberInput{Content: content, Kind: kind, Tags: tagValues}); err != nil {
			t.Fatalf("Remember %q: %v", content, err)
		}
		return memoryIDForContent(t, store, ctx, bankID, content)
	}

	dense := create("alpha alpha alpha", "fact", map[string]string{"project": "openlore"})
	sparse := create("alpha beta gamma delta epsilon zeta eta theta", "fact", nil)
	cafe := create("Prefiere café con leche", "preference", nil)
	decision := create("La decisión final es aprobada", "decision", nil)

	res, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "alpha"})
	if err != nil {
		t.Fatalf("SearchLexical alpha: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("alpha items = %+v, want 2", res.Items)
	}
	if res.Items[0].ID != dense || res.Items[1].ID != sparse {
		t.Fatalf("bm25 order = %q, %q; want dense=%q first", res.Items[0].ID, res.Items[1].ID, dense)
	}
	if !(res.Items[0].Score > res.Items[1].Score) {
		t.Fatalf("bm25 scores = %v, %v; want higher score for dense first", res.Items[0].Score, res.Items[1].Score)
	}
	item := res.Items[0]
	if item.Content != "alpha alpha alpha" || item.Kind != memory.RecordMemory || item.MemoryKind == nil || *item.MemoryKind != "fact" {
		t.Fatalf("item = %+v, want kind=memory memory_kind=fact", item)
	}
	if len(item.Sources) != 1 || item.Sources[0].Role != memory.RoleEvidence || item.Sources[0].EventID == "" {
		t.Fatalf("item sources = %+v, want one evidence source", item.Sources)
	}
	// Tagged memory appears in tag-filtered search; source event content is usable.
	tagged, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "alpha", Tags: map[string]string{"project": "openlore"}})
	if err != nil {
		t.Fatalf("SearchLexical tagged: %v", err)
	}
	if len(tagged.Items) != 1 || tagged.Items[0].ID != dense {
		t.Fatalf("tagged alpha items = %+v, want only dense", tagged.Items)
	}

	// Accent-insensitive both ways.
	for _, q := range []string{"cafe", "café"} {
		got, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: q})
		if err != nil {
			t.Fatalf("SearchLexical %q: %v", q, err)
		}
		if len(got.Items) != 1 || got.Items[0].ID != cafe {
			t.Fatalf("SearchLexical %q = %+v, want cafe memory %q", q, got.Items, cafe)
		}
	}
	for _, q := range []string{"decision", "decisión"} {
		got, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: q})
		if err != nil {
			t.Fatalf("SearchLexical %q: %v", q, err)
		}
		if len(got.Items) != 1 || got.Items[0].ID != decision {
			t.Fatalf("SearchLexical %q = %+v, want decision memory %q", q, got.Items, decision)
		}
	}

	// Empty query and no matches are empty results, not errors.
	for _, q := range []string{"", "   ", "zzzznotfound"} {
		got, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: q})
		if err != nil {
			t.Fatalf("SearchLexical %q: %v", q, err)
		}
		if got.Items == nil {
			t.Fatalf("SearchLexical %q returned nil Items slice", q)
		}
		if len(got.Items) != 0 {
			t.Fatalf("SearchLexical %q = %+v, want empty", q, got.Items)
		}
	}
}

func TestSearchLexicalLimitDefaultsAndValidation(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, _ := lexicalBank(t, store, ctx, "A")
	for i := 0; i < 12; i++ {
		if _, err := store.Remember(ctx, bankID, memory.RememberInput{
			Content: fmt.Sprintf("common token item %02d", i),
			Kind:    "fact",
		}); err != nil {
			t.Fatalf("Remember %d: %v", i, err)
		}
	}

	res, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "common"})
	if err != nil {
		t.Fatalf("default search: %v", err)
	}
	if len(res.Items) != 10 {
		t.Fatalf("default limit items = %d, want 10", len(res.Items))
	}

	custom := 3
	res, err = store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "common", Limit: &custom})
	if err != nil {
		t.Fatalf("custom limit search: %v", err)
	}
	if len(res.Items) != 3 {
		t.Fatalf("custom limit items = %d, want 3", len(res.Items))
	}

	for _, bad := range []int{0, -1} {
		limit := bad
		if _, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "common", Limit: &limit}); !errors.Is(err, memory.ErrInvalidInput) {
			t.Fatalf("limit %d error = %v, want memory.ErrInvalidInput", bad, err)
		}
		// Invalid limit is rejected even for empty query.
		if _, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "", Limit: &limit}); !errors.Is(err, memory.ErrInvalidInput) {
			t.Fatalf("empty query limit %d error = %v, want memory.ErrInvalidInput", bad, err)
		}
	}

	// Default limit comes from bank config retrieval.top_k.
	mustExec(t, store.DB(), `UPDATE banks SET config_json = '{"retrieval":{"top_k":2,"context_tokens":800}}' WHERE id = ?`, bankID)
	res, err = store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "common"})
	if err != nil {
		t.Fatalf("bank-config limit search: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("bank-config default limit items = %d, want 2", len(res.Items))
	}
	res, err = store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "common", Limit: &custom})
	if err != nil {
		t.Fatalf("explicit limit overrides config: %v", err)
	}
	if len(res.Items) != 3 {
		t.Fatalf("explicit limit overrides config items = %d, want 3", len(res.Items))
	}
}

func TestSearchLexicalTagsStatusAndBankIsolation(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")

	makeMemory := func(bankID, content, status string, tagValues map[string]string) string {
		t.Helper()
		// Source event content deliberately does not match the "needle" query
		// so this test isolates memory-branch filters/status.
		ev, err := store.InsertEvent(ctx, bankID, events.InsertInput{EventType: "note", Content: "evidence body unrelated"})
		if err != nil {
			t.Fatalf("InsertEvent: %v", err)
		}
		m, err := store.InsertMemory(ctx, bankID, memory.InsertInput{
			Kind:    strPtr("fact"),
			Content: content,
			Status:  status,
			Sources: []memory.NewSource{{EventID: ev.ID, Role: memory.RoleEvidence}},
			Tags:    tagValues,
		})
		if err != nil {
			t.Fatalf("InsertMemory %q: %v", content, err)
		}
		return m.ID
	}

	a1 := makeMemory(bankA, "shared needle one", memory.StatusActive, map[string]string{"project": "a", "team": "core"})
	a2 := makeMemory(bankA, "shared needle two", memory.StatusActive, map[string]string{"project": "a", "team": "other"})
	a3 := makeMemory(bankA, "shared needle three", memory.StatusActive, map[string]string{"project": "a"})
	a4 := makeMemory(bankA, "shared needle four", memory.StatusSuperseded, map[string]string{"project": "a", "team": "core"})
	a5 := makeMemory(bankA, "shared needle five", memory.StatusRetracted, map[string]string{"project": "a", "team": "core"})
	a6 := makeMemory(bankA, "shared needle six", memory.StatusExpired, map[string]string{"project": "b", "team": "core"})
	a7 := makeMemory(bankA, "shared needle seven", memory.StatusActive, map[string]string{"project": "a", "team": "core"})
	b1 := makeMemory(bankB, "shared needle bank b", memory.StatusActive, map[string]string{"project": "a", "team": "core"})

	ids := func(items []memory.SearchItem) map[string]bool {
		out := make(map[string]bool, len(items))
		for _, it := range items {
			out[it.ID] = true
		}
		return out
	}

	// Active only, bank scoped.
	res, err := store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "needle"})
	if err != nil {
		t.Fatalf("search A: %v", err)
	}
	got := ids(res.Items)
	want := map[string]bool{a1: true, a2: true, a3: true, a7: true}
	if len(got) != len(want) || got[a1] != true || got[a2] != true || got[a3] != true || got[a7] != true {
		t.Fatalf("active bank A search = %v, want %v", got, want)
	}
	for _, excluded := range []string{a4, a5, a6, b1} {
		if got[excluded] {
			t.Fatalf("search returned excluded memory %q: %v", excluded, got)
		}
	}

	// Tags use AND semantics over key=value.
	res, err = store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "needle", Tags: map[string]string{"project": "a", "team": "core"}})
	if err != nil {
		t.Fatalf("search A tags: %v", err)
	}
	got = ids(res.Items)
	if len(got) != 2 || !got[a1] || !got[a7] {
		t.Fatalf("AND tag filter = %v, want %q and %q", got, a1, a7)
	}
	res, err = store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "needle", Tags: map[string]string{"project": "a"}})
	if err != nil {
		t.Fatalf("search A project tag: %v", err)
	}
	if got = ids(res.Items); len(got) != 4 || !got[a1] || !got[a2] || !got[a3] || !got[a7] {
		t.Fatalf("project tag filter = %v", got)
	}
	res, err = store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "needle", Tags: map[string]string{"project": "a", "team": "core", "missing": "x"}})
	if err != nil {
		t.Fatalf("search A impossible tags: %v", err)
	}
	if len(res.Items) != 0 {
		t.Fatalf("impossible tag filter = %+v, want empty", res.Items)
	}

	// Bank B only sees its own memory even with same tags/query.
	res, err = store.SearchLexical(ctx, bankB, memory.SearchInput{Query: "needle"})
	if err != nil {
		t.Fatalf("search B: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].ID != b1 {
		t.Fatalf("bank B search = %+v, want only %q", res.Items, b1)
	}
	res, err = store.SearchLexical(ctx, bankB, memory.SearchInput{Query: "needle", Tags: map[string]string{"project": "a", "team": "core"}})
	if err != nil {
		t.Fatalf("search B tags: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].ID != b1 {
		t.Fatalf("bank B tag search = %+v, want only %q", res.Items, b1)
	}
	if _, err := store.SearchLexical(ctx, "missing-bank", memory.SearchInput{Query: "needle"}); !errors.Is(err, banks.ErrNotFound) {
		t.Fatalf("unknown bank search error = %v, want banks.ErrNotFound", err)
	}
}

func TestDeleteMemoryCascadesTagsEmbeddingsSourcesFTSAndIsolation(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")

	if _, err := store.Remember(ctx, bankA, memory.RememberInput{
		Content: "borrar memoria unica",
		Kind:    "fact",
		Tags:    map[string]string{"user": "u1"},
	}); err != nil {
		t.Fatalf("Remember target: %v", err)
	}
	targetID := memoryIDForContent(t, store, ctx, bankA, "borrar memoria unica")

	if _, err := store.Remember(ctx, bankA, memory.RememberInput{
		Content: "conservar memoria unica",
		Kind:    "fact",
		Tags:    map[string]string{"user": "u2"},
	}); err != nil {
		t.Fatalf("Remember keep: %v", err)
	}
	keepID := memoryIDForContent(t, store, ctx, bankA, "conservar memoria unica")

	if _, err := store.Remember(ctx, bankB, memory.RememberInput{
		Content: "borrar memoria unica",
		Kind:    "fact",
		Tags:    map[string]string{"user": "u1"},
	}); err != nil {
		t.Fatalf("Remember other bank: %v", err)
	}
	otherBankID := memoryIDForContent(t, store, ctx, bankB, "borrar memoria unica")

	seedEmbedding := func(ownerID, bankID string, marker byte) {
		t.Helper()
		if _, err := store.DB().ExecContext(ctx,
			`INSERT INTO embeddings (owner_type, owner_id, bank_id, model, dim, vector) VALUES ('memory', ?, ?, 'm1', 2, ?)`,
			ownerID, bankID, []byte{marker, 0x00, 0x80, 0x3F},
		); err != nil {
			t.Fatalf("seed embedding for %s: %v", ownerID, err)
		}
	}
	seedEmbedding(targetID, bankA, 0x11)
	seedEmbedding(keepID, bankA, 0x22)
	seedEmbedding(otherBankID, bankB, 0x33)

	before, err := store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "unica"})
	if err != nil {
		t.Fatalf("search before delete: %v", err)
	}
	if len(before.Items) != 2 {
		t.Fatalf("search before delete = %d items, want 2", len(before.Items))
	}
	sourceEventID := ""
	{
		var evID string
		if err := store.DB().QueryRowContext(ctx, `SELECT event_id FROM memory_sources WHERE memory_id = ?`, targetID).Scan(&evID); err != nil {
			t.Fatalf("find source event: %v", err)
		}
		sourceEventID = evID
	}

	// Cross-bank delete must not delete.
	if err := store.DeleteMemory(ctx, bankB, targetID); !errors.Is(err, memory.ErrNotFound) {
		t.Fatalf("cross-bank DeleteMemory error = %v, want memory.ErrNotFound", err)
	}
	if _, err := store.ReadMemory(ctx, bankA, targetID); err != nil {
		t.Fatalf("target should still exist after cross-bank delete: %v", err)
	}
	var targetRowID int64
	if err := store.DB().QueryRowContext(ctx, `SELECT rowid FROM memories WHERE id = ?`, targetID).Scan(&targetRowID); err != nil {
		t.Fatalf("find target rowid: %v", err)
	}

	if err := store.DeleteMemory(ctx, bankA, targetID); err != nil {
		t.Fatalf("DeleteMemory: %v", err)
	}
	if _, err := store.ReadMemory(ctx, bankA, targetID); !errors.Is(err, memory.ErrNotFound) {
		t.Fatalf("ReadMemory after delete error = %v, want memory.ErrNotFound", err)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM record_tags WHERE record_type = 'memory' AND record_id = ?`, targetID); n != 0 {
		t.Fatalf("memory tags after delete = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE owner_type = 'memory' AND owner_id = ?`, targetID); n != 0 {
		t.Fatalf("embeddings after delete = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memory_sources WHERE memory_id = ?`, targetID); n != 0 {
		t.Fatalf("memory_sources after delete = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memories WHERE id = ?`, targetID); n != 0 {
		t.Fatalf("memories row after delete = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memories_fts WHERE memories_fts MATCH 'borrar' AND rowid = ?`, targetRowID); n != 0 {
		t.Fatalf("memories_fts rows for deleted target = %d, want 0", n)
	}
	// Only the other bank's same-content memory remains in the FTS index.
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memories_fts WHERE memories_fts MATCH 'borrar'`); n != 1 {
		t.Fatalf("memories_fts 'borrar' after delete = %d, want 1 (other bank only)", n)
	}
	if _, err := store.DB().ExecContext(ctx, `INSERT INTO memories_fts(memories_fts) VALUES('integrity-check')`); err != nil {
		t.Fatalf("memories_fts integrity-check: %v", err)
	}

	// Source event survives with its tags intact; keep memory untouched.
	if _, err := store.GetEvent(ctx, bankA, sourceEventID); err != nil {
		t.Fatalf("source event should survive memory delete: %v", err)
	}
	keepDetail, err := store.ReadMemory(ctx, bankA, keepID)
	if err != nil {
		t.Fatalf("ReadMemory keep: %v", err)
	}
	if keepDetail.Status != memory.StatusActive || len(keepDetail.Sources) != 1 || keepDetail.Tags["user"] != "u2" {
		t.Fatalf("keep memory = %+v", keepDetail)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE owner_type = 'memory' AND owner_id = ?`, keepID); n != 1 {
		t.Fatalf("keep embeddings = %d, want 1", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE owner_type = 'memory' AND owner_id = ?`, otherBankID); n != 1 {
		t.Fatalf("other-bank embeddings = %d, want 1", n)
	}
	if _, err := store.ReadMemory(ctx, bankB, otherBankID); err != nil {
		t.Fatalf("other-bank memory should survive: %v", err)
	}
	// After deleting the memory, its source event remains searchable as a raw
	// event item, the memory itself is gone, and the keep memory is still found.
	after, err := store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "unica"})
	if err != nil {
		t.Fatalf("search after delete: %v", err)
	}
	var sawKeepMemory, sawSourceEvent bool
	for _, it := range after.Items {
		if it.ID == targetID {
			t.Fatalf("search after delete returned deleted memory item %+v", it)
		}
		if it.ID == keepID && it.Kind == memory.RecordMemory {
			sawKeepMemory = true
		}
		if it.ID == sourceEventID && it.Kind == memory.RecordEvent {
			sawSourceEvent = true
			if len(it.Sources) != 0 {
				t.Fatalf("event search item sources = %+v, want empty", it.Sources)
			}
		}
	}
	if !sawKeepMemory || !sawSourceEvent || len(after.Items) != 2 {
		t.Fatalf("search after delete = %+v, want keep memory + source event", after.Items)
	}
	if err := store.DeleteMemory(ctx, bankA, "missing"); !errors.Is(err, memory.ErrNotFound) {
		t.Fatalf("DeleteMemory missing error = %v, want memory.ErrNotFound", err)
	}
}

func TestDeleteEventRetractsOrphansWithRealMemoryRepos(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, _ := lexicalBank(t, store, ctx, "A")

	e1, err := store.InsertEvent(ctx, bankID, events.InsertInput{EventType: "note", Content: "event one"})
	if err != nil {
		t.Fatalf("insert e1: %v", err)
	}
	e2, err := store.InsertEvent(ctx, bankID, events.InsertInput{EventType: "note", Content: "event two"})
	if err != nil {
		t.Fatalf("insert e2: %v", err)
	}
	if err := store.SetTag(ctx, bankID, tags.Event, e1.ID, "k", "v"); err != nil {
		t.Fatalf("tag e1: %v", err)
	}
	if err := store.SetTag(ctx, bankID, tags.Event, e2.ID, "k", "v"); err != nil {
		t.Fatalf("tag e2: %v", err)
	}

	m1, err := store.InsertMemory(ctx, bankID, memory.InsertInput{
		Kind:    strPtr("fact"),
		Content: "orphan memory",
		Sources: []memory.NewSource{{EventID: e1.ID, Role: memory.RoleEvidence}},
		Tags:    map[string]string{"keep": "m1"},
	})
	if err != nil {
		t.Fatalf("insert m1: %v", err)
	}
	m2, err := store.InsertMemory(ctx, bankID, memory.InsertInput{
		Kind:    strPtr("fact"),
		Content: "shared memory",
		Sources: []memory.NewSource{
			{EventID: e1.ID, Role: memory.RoleEvidence},
			{EventID: e2.ID, Role: memory.RoleEvidence},
		},
		Tags: map[string]string{"keep": "m2"},
	})
	if err != nil {
		t.Fatalf("insert m2: %v", err)
	}
	oldTS := "2026-01-01T00:00:00Z"
	mustExec(t, store.DB(), `UPDATE memories SET updated_at = ? WHERE id IN (?, ?)`, oldTS, m1.ID, m2.ID)
	before, err := store.ReadMemory(ctx, bankID, m1.ID)
	if err != nil {
		t.Fatalf("read m1 before: %v", err)
	}

	if err := store.DeleteEvent(ctx, bankID, e1.ID); err != nil {
		t.Fatalf("DeleteEvent: %v", err)
	}

	orphan, err := store.ReadMemory(ctx, bankID, m1.ID)
	if err != nil {
		t.Fatalf("read m1 after: %v", err)
	}
	if orphan.Status != memory.StatusRetracted {
		t.Fatalf("m1 status = %q, want retracted", orphan.Status)
	}
	if !orphan.UpdatedAt.After(before.UpdatedAt) {
		t.Fatalf("m1 updated_at = %v, want after %v", orphan.UpdatedAt, before.UpdatedAt)
	}
	if len(orphan.Sources) != 0 {
		t.Fatalf("m1 sources = %+v, want empty", orphan.Sources)
	}
	if orphan.Tags["keep"] != "m1" {
		t.Fatalf("m1 tags = %v, want memory tags preserved", orphan.Tags)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memory_sources WHERE event_id = ?`, e1.ID); n != 0 {
		t.Fatalf("e1 sources = %d, want 0", n)
	}
	if tagRows, _ := store.GetTags(ctx, bankID, tags.Event, e1.ID); len(tagRows) != 0 {
		t.Fatalf("e1 tags = %v, want empty", tagRows)
	}

	shared, err := store.ReadMemory(ctx, bankID, m2.ID)
	if err != nil {
		t.Fatalf("read m2 after: %v", err)
	}
	if shared.Status != memory.StatusActive {
		t.Fatalf("m2 status = %q, want active", shared.Status)
	}
	if len(shared.Sources) != 1 || shared.Sources[0].EventID != e2.ID {
		t.Fatalf("m2 sources = %+v, want only e2", shared.Sources)
	}
	if shared.UpdatedAt.Format(time.RFC3339Nano) != oldTS {
		t.Fatalf("m2 updated_at changed to %v, want %s", shared.UpdatedAt, oldTS)
	}
	if shared.Tags["keep"] != "m2" {
		t.Fatalf("m2 tags = %v, want kept", shared.Tags)
	}
	// Orphaned memory still exists and stays searchable (retraction only affects active search).
	res, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "memory"})
	if err != nil {
		t.Fatalf("search after event delete: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].ID != m2.ID {
		t.Fatalf("search after event delete = %+v, want only active m2", res.Items)
	}
}

func TestPurgeExpiredRetractsMemoryThroughService(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, _ := lexicalBank(t, store, ctx, "A")
	past := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ev, err := store.InsertEvent(ctx, bankID, events.InsertInput{EventType: "note", Content: "expiring", RetentionUntil: &past})
	if err != nil {
		t.Fatalf("insert expiring event: %v", err)
	}
	m, err := store.InsertMemory(ctx, bankID, memory.InsertInput{
		Kind:    strPtr("fact"),
		Content: "expiring memory",
		Sources: []memory.NewSource{{EventID: ev.ID, Role: memory.RoleEvidence}},
		Tags:    map[string]string{"k": "v"},
	})
	if err != nil {
		t.Fatalf("insert memory: %v", err)
	}
	n, err := store.PurgeExpired(ctx, bankID, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("PurgeExpired: %v", err)
	}
	if n != 1 {
		t.Fatalf("PurgeExpired count = %d, want 1", n)
	}
	detail, err := store.ReadMemory(ctx, bankID, m.ID)
	if err != nil {
		t.Fatalf("read memory after purge: %v", err)
	}
	if detail.Status != memory.StatusRetracted || len(detail.Sources) != 0 {
		t.Fatalf("memory after purge = %+v", detail)
	}
	if detail.Tags["k"] != "v" {
		t.Fatalf("memory tags after purge = %v, want kept", detail.Tags)
	}
}

func TestRecordFeedback(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")

	if _, err := store.Remember(ctx, bankA, memory.RememberInput{Content: "feedback target memory", Kind: "fact"}); err != nil {
		t.Fatalf("Remember: %v", err)
	}
	memoryID := memoryIDForContent(t, store, ctx, bankA, "feedback target memory")
	event, err := store.InsertEvent(ctx, bankA, events.InsertInput{EventType: "note", Content: "feedback target event"})
	if err != nil {
		t.Fatalf("InsertEvent: %v", err)
	}

	res, err := store.RecordFeedback(ctx, bankA, memory.FeedbackInput{
		TargetType: memory.TargetMemory,
		TargetID:   memoryID,
		Rating:     memory.Rating("5"),
		Comment:    "muy útil",
	})
	if err != nil {
		t.Fatalf("RecordFeedback memory: %v", err)
	}
	if _, err := ulid.Parse(res.EventID); err != nil {
		t.Fatalf("feedback event id %q not ULID: %v", res.EventID, err)
	}
	fb, err := store.GetEvent(ctx, bankA, res.EventID)
	if err != nil {
		t.Fatalf("GetEvent feedback: %v", err)
	}
	if fb.EventType != events.TypeFeedback || fb.Content != "muy útil" {
		t.Fatalf("feedback event = %+v", fb)
	}
	fbTags, err := store.GetTags(ctx, bankA, tags.Event, res.EventID)
	if err != nil {
		t.Fatalf("GetTags feedback: %v", err)
	}
	wantTags := map[string]string{"target_type": "memory", "target_id": memoryID, "rating": "5"}
	if len(fbTags) != 3 {
		t.Fatalf("feedback tags = %v, want %v", fbTags, wantTags)
	}
	for k, v := range wantTags {
		if fbTags[k] != v {
			t.Fatalf("feedback tag %q = %q, want %q", k, fbTags[k], v)
		}
	}

	// JSON number rating and omitted comment -> empty content.
	var numberInput memory.FeedbackInput
	if err := json.Unmarshal([]byte(fmt.Sprintf(`{"target_type":"event","target_id":%q,"rating":4}`, event.ID)), &numberInput); err != nil {
		t.Fatalf("unmarshal feedback number rating: %v", err)
	}
	if numberInput.Rating != "4" {
		t.Fatalf("number rating decoded to %q, want 4", numberInput.Rating)
	}
	res2, err := store.RecordFeedback(ctx, bankA, numberInput)
	if err != nil {
		t.Fatalf("RecordFeedback event: %v", err)
	}
	fb2, err := store.GetEvent(ctx, bankA, res2.EventID)
	if err != nil {
		t.Fatalf("GetEvent feedback 2: %v", err)
	}
	if fb2.Content != "" {
		t.Fatalf("omitted comment content = %q, want empty", fb2.Content)
	}
	fb2Tags, _ := store.GetTags(ctx, bankA, tags.Event, res2.EventID)
	if fb2Tags["target_type"] != "event" || fb2Tags["target_id"] != event.ID || fb2Tags["rating"] != "4" {
		t.Fatalf("feedback 2 tags = %v", fb2Tags)
	}

	// JSON string rating and decimal number.
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{`"up"`, "up"},
		{`"5"`, "5"},
		{`4.25`, "4.25"},
	} {
		var in memory.FeedbackInput
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"target_type":"memory","target_id":%q,"rating":%s}`, memoryID, tc.raw)), &in); err != nil {
			t.Fatalf("unmarshal rating %s: %v", tc.raw, err)
		}
		if string(in.Rating) != tc.want {
			t.Fatalf("rating %s decoded to %q, want %q", tc.raw, in.Rating, tc.want)
		}
	}
	for _, bad := range []string{`null`, `true`, `false`, `{}`, `[]`, `""`, `"   "`} {
		var in memory.FeedbackInput
		err := json.Unmarshal([]byte(fmt.Sprintf(`{"target_type":"memory","target_id":%q,"rating":%s}`, memoryID, bad)), &in)
		if !errors.Is(err, memory.ErrInvalidInput) {
			t.Fatalf("rating %s error = %v, want memory.ErrInvalidInput", bad, err)
		}
	}

	// Validation and target existence / bank isolation.
	if _, err := store.RecordFeedback(ctx, bankA, memory.FeedbackInput{TargetType: "document", TargetID: memoryID, Rating: "5"}); !errors.Is(err, memory.ErrInvalidInput) {
		t.Fatalf("invalid target_type error = %v, want ErrInvalidInput", err)
	}
	if _, err := store.RecordFeedback(ctx, bankA, memory.FeedbackInput{TargetType: memory.TargetMemory, TargetID: "", Rating: "5"}); !errors.Is(err, memory.ErrInvalidInput) {
		t.Fatalf("empty target_id error = %v, want ErrInvalidInput", err)
	}
	if _, err := store.RecordFeedback(ctx, bankA, memory.FeedbackInput{TargetType: memory.TargetMemory, TargetID: memoryID, Rating: "   "}); !errors.Is(err, memory.ErrInvalidInput) {
		t.Fatalf("blank rating error = %v, want ErrInvalidInput", err)
	}
	for _, target := range []struct {
		bankID, typ, id string
		wantErr         error
	}{
		{bankA, memory.TargetMemory, "missing", memory.ErrFeedbackTargetNotFound},
		{bankA, memory.TargetEvent, "missing", memory.ErrFeedbackTargetNotFound},
		{bankB, memory.TargetMemory, memoryID, memory.ErrFeedbackTargetNotFound},
		{bankB, memory.TargetEvent, event.ID, memory.ErrFeedbackTargetNotFound},
	} {
		_, err := store.RecordFeedback(ctx, target.bankID, memory.FeedbackInput{TargetType: target.typ, TargetID: target.id, Rating: "5"})
		if !errors.Is(err, target.wantErr) {
			t.Fatalf("feedback target %s/%s/%s error = %v, want %v", target.bankID, target.typ, target.id, err, target.wantErr)
		}
	}
	// Rejected feedback creates no events in bank B.
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM events WHERE bank_id = ?`, bankB); n != 0 {
		t.Fatalf("bank B events = %d, want 0", n)
	}
}

func TestMemoryJSONContracts(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, _ := lexicalBank(t, store, ctx, "A")
	rememberRes, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "contrato json café",
		Kind:    "fact",
		Tags:    map[string]string{"project": "openlore"},
	})
	if err != nil {
		t.Fatalf("Remember: %v", err)
	}
	sourceEventID := rememberRes.EventIDs[0]
	id := memoryIDForContent(t, store, ctx, bankID, "contrato json café")

	// memory_read on a memory id returns the discriminated memory envelope.
	readResult, err := store.Read(ctx, bankID, id)
	if err != nil {
		t.Fatalf("Read memory: %v", err)
	}
	readRaw, err := json.Marshal(readResult)
	if err != nil {
		t.Fatalf("marshal read: %v", err)
	}
	var readObj map[string]any
	if err := json.Unmarshal(readRaw, &readObj); err != nil {
		t.Fatalf("unmarshal read map: %v", err)
	}
	if readObj["record_type"] != "memory" {
		t.Fatalf("read record_type = %v, want memory", readObj["record_type"])
	}
	if _, ok := readObj["memory"]; ok {
		t.Errorf("memory read JSON should be flattened without memory key: %s", readRaw)
	}
	for _, key := range []string{
		"id", "bank_id", "kind", "content", "status", "confidence", "valid_from",
		"valid_until", "supersedes_id", "created_at", "updated_at", "metadata_json", "tags", "sources",
		"supersedes_chain",
	} {
		if _, ok := readObj[key]; !ok {
			t.Errorf("memory_read JSON missing %q: %s", key, readRaw)
		}
	}
	sources, ok := readObj["sources"].([]any)
	if !ok || len(sources) != 1 {
		t.Fatalf("memory_read sources JSON = %v", readObj["sources"])
	}
	srcObj := sources[0].(map[string]any)
	for _, key := range []string{"event_id", "role", "quote", "event_type", "event_content", "event_occurred_at"} {
		if _, ok := srcObj[key]; !ok {
			t.Errorf("source detail JSON missing %q: %s", key, readRaw)
		}
	}
	if srcObj["quote"] != nil {
		t.Errorf("source quote = %v, want null", srcObj["quote"])
	}
	if _, ok := readObj["event"]; ok {
		t.Errorf("memory read JSON unexpectedly contains event: %s", readRaw)
	}

	// memory_read on an event id returns the discriminated event envelope.
	eventRead, err := store.Read(ctx, bankID, sourceEventID)
	if err != nil {
		t.Fatalf("Read event: %v", err)
	}
	eventRaw, err := json.Marshal(eventRead)
	if err != nil {
		t.Fatalf("marshal event read: %v", err)
	}
	var eventReadObj map[string]any
	if err := json.Unmarshal(eventRaw, &eventReadObj); err != nil {
		t.Fatalf("unmarshal event read: %v", err)
	}
	if eventReadObj["record_type"] != "event" {
		t.Fatalf("event read record_type = %v, want event", eventReadObj["record_type"])
	}
	if _, ok := eventReadObj["event"]; ok {
		t.Errorf("event read JSON should be flattened without event key: %s", eventRaw)
	}
	for _, key := range []string{
		"id", "bank_id", "event_type", "actor", "content", "occurred_at",
		"recorded_at", "source", "metadata_json", "retention_until", "tags",
	} {
		if _, ok := eventReadObj[key]; !ok {
			t.Errorf("memory_read event JSON missing %q: %s", key, eventRaw)
		}
	}
	if eventReadObj["actor"] != nil || eventReadObj["source"] != nil || eventReadObj["metadata_json"] != nil || eventReadObj["retention_until"] != nil {
		t.Errorf("event nullable fields = %v/%v/%v/%v, want null", eventReadObj["actor"], eventReadObj["source"], eventReadObj["metadata_json"], eventReadObj["retention_until"])
	}

	search, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "cafe"})
	if err != nil {
		t.Fatalf("SearchLexical: %v", err)
	}
	searchRaw, err := json.Marshal(search)
	if err != nil {
		t.Fatalf("marshal search: %v", err)
	}
	var searchObj map[string]any
	if err := json.Unmarshal(searchRaw, &searchObj); err != nil {
		t.Fatalf("unmarshal search map: %v", err)
	}
	items, ok := searchObj["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("search items JSON = %v", searchObj["items"])
	}
	itemObj := items[0].(map[string]any)
	for _, key := range []string{"id", "kind", "memory_kind", "content", "sources", "score"} {
		if _, ok := itemObj[key]; !ok {
			t.Errorf("search item JSON missing %q: %s", key, searchRaw)
		}
	}
	if itemObj["kind"] != "memory" || itemObj["memory_kind"] != "fact" {
		t.Errorf("search item kind/memory_kind = %v/%v, want memory/fact", itemObj["kind"], itemObj["memory_kind"])
	}
	itemSources := itemObj["sources"].([]any)
	if len(itemSources) != 1 {
		t.Fatalf("search item sources = %v", itemObj["sources"])
	}
	for _, key := range []string{"event_id", "role", "quote"} {
		if _, ok := itemSources[0].(map[string]any)[key]; !ok {
			t.Errorf("search source JSON missing %q: %s", key, searchRaw)
		}
	}

	// Raw event item JSON: kind=event, memory_kind=null, sources=[].
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "evento json unico",
		Tags:    map[string]string{"branch": "event"},
	}); err != nil {
		t.Fatalf("Remember raw event: %v", err)
	}
	eventSearch, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "evento"})
	if err != nil {
		t.Fatalf("SearchLexical raw event: %v", err)
	}
	eventSearchRaw, err := json.Marshal(eventSearch)
	if err != nil {
		t.Fatalf("marshal raw event search: %v", err)
	}
	var rawEventSearchObj map[string]any
	if err := json.Unmarshal(eventSearchRaw, &rawEventSearchObj); err != nil {
		t.Fatalf("unmarshal raw event search: %v", err)
	}
	rawEventItems := rawEventSearchObj["items"].([]any)
	if len(rawEventItems) != 1 {
		t.Fatalf("raw event search items = %s, want 1", eventSearchRaw)
	}
	rawEventItem := rawEventItems[0].(map[string]any)
	if rawEventItem["kind"] != "event" {
		t.Errorf("raw event item kind = %v, want event", rawEventItem["kind"])
	}
	if mk, ok := rawEventItem["memory_kind"]; !ok || mk != nil {
		t.Errorf("raw event item memory_kind = %v (present=%v), want null", mk, ok)
	}
	rawEventSources, ok := rawEventItem["sources"].([]any)
	if !ok || len(rawEventSources) != 0 {
		t.Errorf("raw event item sources = %v, want []", rawEventItem["sources"])
	}

	empty, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: ""})
	if err != nil {
		t.Fatalf("SearchLexical empty: %v", err)
	}
	emptyRaw, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("marshal empty search: %v", err)
	}
	if string(emptyRaw) != `{"items":[]}` {
		t.Errorf("empty search JSON = %s, want {\"items\":[]}", emptyRaw)
	}
}

func TestSearchLexicalFindsRawEventsAndTagFiltersBothBranches(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")

	eventARes, err := store.Remember(ctx, bankA, memory.RememberInput{
		Content: "señal evento crudo",
		Tags:    map[string]string{"branch": "event", "project": "a"},
	})
	if err != nil {
		t.Fatalf("Remember event A: %v", err)
	}
	eventA := eventARes.EventIDs[0]

	memoryARes, err := store.Remember(ctx, bankA, memory.RememberInput{
		Content: "señal memoria curada",
		Kind:    "fact",
		Tags:    map[string]string{"branch": "memory", "project": "a"},
	})
	if err != nil {
		t.Fatalf("Remember memory A: %v", err)
	}
	memoryASourceEvent := memoryARes.EventIDs[0]
	memoryA := memoryIDForContent(t, store, ctx, bankA, "señal memoria curada")

	eventBRes, err := store.Remember(ctx, bankB, memory.RememberInput{
		Content: "señal evento crudo",
		Tags:    map[string]string{"branch": "event", "project": "a"},
	})
	if err != nil {
		t.Fatalf("Remember event B: %v", err)
	}
	eventB := eventBRes.EventIDs[0]

	if _, err := store.Remember(ctx, bankB, memory.RememberInput{
		Content: "señal memoria curada",
		Kind:    "fact",
		Tags:    map[string]string{"branch": "memory", "project": "a"},
	}); err != nil {
		t.Fatalf("Remember memory B: %v", err)
	}
	memoryB := memoryIDForContent(t, store, ctx, bankB, "señal memoria curada")

	// Bank A returns its raw event and its memory, never bank B's rows.
	res, err := store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "senal"})
	if err != nil {
		t.Fatalf("search A: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("search A items = %+v, want 2", res.Items)
	}
	byID := map[string]memory.SearchItem{}
	for _, it := range res.Items {
		byID[it.ID] = it
	}
	evItem, ok := byID[eventA]
	if !ok || evItem.Kind != memory.RecordEvent || evItem.MemoryKind != nil || evItem.Content != "señal evento crudo" {
		t.Fatalf("event A item = %+v, present=%v", evItem, ok)
	}
	if evItem.Sources == nil || len(evItem.Sources) != 0 {
		t.Fatalf("event A item sources = %#v, want empty non-nil slice", evItem.Sources)
	}
	memItem, ok := byID[memoryA]
	if !ok || memItem.Kind != memory.RecordMemory || memItem.MemoryKind == nil || *memItem.MemoryKind != "fact" || memItem.Content != "señal memoria curada" {
		t.Fatalf("memory A item = %+v, present=%v", memItem, ok)
	}
	if len(memItem.Sources) != 1 || memItem.Sources[0].EventID != memoryASourceEvent || memItem.Sources[0].Role != memory.RoleEvidence {
		t.Fatalf("memory A sources = %+v, want source %q", memItem.Sources, memoryASourceEvent)
	}
	if _, ok := byID[eventB]; ok {
		t.Fatalf("bank A search leaked bank B event: %+v", res.Items)
	}
	if _, ok := byID[memoryB]; ok {
		t.Fatalf("bank A search leaked bank B memory: %+v", res.Items)
	}

	// Tag filter applies to event tags, not memory tags.
	res, err = store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "senal", Tags: map[string]string{"branch": "event"}})
	if err != nil {
		t.Fatalf("search A branch=event: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].ID != eventA || res.Items[0].Kind != memory.RecordEvent {
		t.Fatalf("branch=event items = %+v, want only event %q", res.Items, eventA)
	}
	// Tag filter applies to memory tags, not event tags.
	res, err = store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "senal", Tags: map[string]string{"branch": "memory"}})
	if err != nil {
		t.Fatalf("search A branch=memory: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].ID != memoryA || res.Items[0].Kind != memory.RecordMemory {
		t.Fatalf("branch=memory items = %+v, want only memory %q", res.Items, memoryA)
	}
	// Shared project filter matches both branches.
	res, err = store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "senal", Tags: map[string]string{"project": "a"}})
	if err != nil {
		t.Fatalf("search A project=a: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("project=a items = %+v, want event+memory", res.Items)
	}
	// Event-only tag crossed with memory-only value yields nothing.
	res, err = store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "senal", Tags: map[string]string{"project": "a", "branch": "event"}})
	if err != nil {
		t.Fatalf("search A project+branch: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].ID != eventA {
		t.Fatalf("project+branch items = %+v, want only event", res.Items)
	}

	// Bank B sees only its own event and memory.
	resB, err := store.SearchLexical(ctx, bankB, memory.SearchInput{Query: "senal"})
	if err != nil {
		t.Fatalf("search B: %v", err)
	}
	if len(resB.Items) != 2 {
		t.Fatalf("search B items = %+v, want 2", resB.Items)
	}
	for _, it := range resB.Items {
		if it.ID == eventA || it.ID == memoryA || it.ID == memoryASourceEvent {
			t.Fatalf("bank B search leaked bank A item: %+v", it)
		}
	}
}

func TestSearchLexicalDedupesMemoryAndSourceEvent(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, _ := lexicalBank(t, store, ctx, "A")

	res, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "dato deduplicado unico",
		Kind:    "decision",
		Tags:    map[string]string{"project": "openlore"},
	})
	if err != nil {
		t.Fatalf("Remember: %v", err)
	}
	eventID := res.EventIDs[0]
	memoryID := memoryIDForContent(t, store, ctx, bankID, "dato deduplicado unico")

	// Both the memory and its source event match the query, but only the memory is returned.
	var eventMatches int
	if err := store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM events_fts WHERE events_fts MATCH 'deduplicado'`).Scan(&eventMatches); err != nil {
		t.Fatalf("count events_fts matches: %v", err)
	}
	if eventMatches != 1 {
		t.Fatalf("events_fts matches = %d, want 1 (source event is indexed)", eventMatches)
	}

	search, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "deduplicado"})
	if err != nil {
		t.Fatalf("SearchLexical: %v", err)
	}
	if len(search.Items) != 1 {
		t.Fatalf("dedupe search items = %+v, want only memory %q", search.Items, memoryID)
	}
	item := search.Items[0]
	if item.ID != memoryID || item.Kind != memory.RecordMemory {
		t.Fatalf("dedupe item = %+v, want memory %q", item, memoryID)
	}
	if item.MemoryKind == nil || *item.MemoryKind != "decision" {
		t.Fatalf("dedupe item memory_kind = %v, want decision", item.MemoryKind)
	}
	if len(item.Sources) != 1 || item.Sources[0].EventID != eventID || item.Sources[0].Role != memory.RoleEvidence {
		t.Fatalf("dedupe item sources = %+v, want source event %q", item.Sources, eventID)
	}
	for _, it := range search.Items {
		if it.ID == eventID {
			t.Fatalf("source event was not deduped: %+v", search.Items)
		}
	}
}

func TestSearchLexicalGlobalLimitAcrossBranches(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, _ := lexicalBank(t, store, ctx, "A")

	for i := 0; i < 5; i++ {
		if _, err := store.Remember(ctx, bankID, memory.RememberInput{
			Content: fmt.Sprintf("mixed global event %02d", i),
		}); err != nil {
			t.Fatalf("Remember event %d: %v", i, err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := store.Remember(ctx, bankID, memory.RememberInput{
			Content: fmt.Sprintf("mixed global memory %02d", i),
			Kind:    "fact",
		}); err != nil {
			t.Fatalf("Remember memory %d: %v", i, err)
		}
	}

	all, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "mixed"})
	if err != nil {
		t.Fatalf("search all: %v", err)
	}
	// 5 raw events + 2 memories; the 2 source events of the memories are deduped.
	if len(all.Items) != 7 {
		t.Fatalf("all items = %d, want 7 (5 events + 2 memories after dedupe)", len(all.Items))
	}
	kinds := map[string]int{}
	seenIDs := map[string]bool{}
	for _, it := range all.Items {
		kinds[it.Kind]++
		if seenIDs[it.ID] {
			t.Fatalf("duplicate item id %q in %+v", it.ID, all.Items)
		}
		seenIDs[it.ID] = true
	}
	if kinds[memory.RecordEvent] != 5 || kinds[memory.RecordMemory] != 2 {
		t.Fatalf("all items kinds = %v, want 5 event + 2 memory", kinds)
	}

	limit := 3
	capped, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "mixed", Limit: &limit})
	if err != nil {
		t.Fatalf("search limit 3: %v", err)
	}
	if len(capped.Items) != 3 {
		t.Fatalf("global limit items = %d, want 3 (limit applies across both branches)", len(capped.Items))
	}
}

func TestReadResolvesMemoryOrEventBankScoped(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")

	memRes, err := store.Remember(ctx, bankA, memory.RememberInput{
		Content: "leer memoria completa",
		Kind:    "fact",
		Tags:    map[string]string{"k": "memory"},
	})
	if err != nil {
		t.Fatalf("Remember memory: %v", err)
	}
	memoryID := memoryIDForContent(t, store, ctx, bankA, "leer memoria completa")

	eventRes, err := store.Remember(ctx, bankA, memory.RememberInput{
		Content: "leer evento crudo",
		Tags:    map[string]string{"k": "event"},
	})
	if err != nil {
		t.Fatalf("Remember event: %v", err)
	}
	eventID := eventRes.EventIDs[0]

	memRead, err := store.Read(ctx, bankA, memoryID)
	if err != nil {
		t.Fatalf("Read memory: %v", err)
	}
	if memRead.RecordType != memory.RecordMemory || memRead.Memory == nil || memRead.Event != nil {
		t.Fatalf("Read memory result = %+v", memRead)
	}
	if memRead.Memory.ID != memoryID || memRead.Memory.Kind == nil || *memRead.Memory.Kind != "fact" {
		t.Fatalf("Read memory detail = %+v", memRead.Memory)
	}
	if memRead.Memory.Tags["k"] != "memory" || len(memRead.Memory.Sources) != 1 || memRead.Memory.Sources[0].EventID != memRes.EventIDs[0] {
		t.Fatalf("Read memory tags/sources = %+v / %+v", memRead.Memory.Tags, memRead.Memory.Sources)
	}

	evRead, err := store.Read(ctx, bankA, eventID)
	if err != nil {
		t.Fatalf("Read event: %v", err)
	}
	if evRead.RecordType != memory.RecordEvent || evRead.Event == nil || evRead.Memory != nil {
		t.Fatalf("Read event result = %+v", evRead)
	}
	if evRead.Event.ID != eventID || evRead.Event.BankID != bankA || evRead.Event.Content != "leer evento crudo" || evRead.Event.EventType != events.TypeRemember {
		t.Fatalf("Read event detail = %+v", evRead.Event)
	}
	if evRead.Event.OccurredAt.IsZero() || evRead.Event.RecordedAt.IsZero() {
		t.Fatalf("Read event timestamps = %v / %v", evRead.Event.OccurredAt, evRead.Event.RecordedAt)
	}
	if evRead.Event.Tags["k"] != "event" {
		t.Fatalf("Read event tags = %v, want k=event", evRead.Event.Tags)
	}

	// Unknown ids and ids from another bank are not found for both record types.
	for _, tc := range []struct {
		name, bankID, id string
	}{
		{"unknown", bankA, "missing"},
		{"memory other bank", bankB, memoryID},
		{"event other bank", bankB, eventID},
	} {
		if _, err := store.Read(ctx, tc.bankID, tc.id); !errors.Is(err, memory.ErrNotFound) {
			t.Fatalf("Read %s error = %v, want memory.ErrNotFound", tc.name, err)
		}
	}
}
