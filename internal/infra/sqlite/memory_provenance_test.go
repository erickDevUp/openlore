package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"openlore/internal/features/events"
	"openlore/internal/features/memory"
)

func TestRetrievalValidityWindowsAndAsOf(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")

	now := time.Now().UTC()
	base := now.Add(-10 * 24 * time.Hour)
	switchAt := base.Add(5 * 24 * time.Hour)

	insertMemory := func(bankID, content, status string, validFrom, validUntil *time.Time, supersedesID *string) string {
		t.Helper()
		ev, err := store.InsertEvent(ctx, bankID, events.InsertInput{EventType: "note", Content: "source evidence"})
		if err != nil {
			t.Fatalf("InsertEvent: %v", err)
		}
		m, err := store.InsertMemory(ctx, bankID, memory.InsertInput{
			Kind:         strPtr("fact"),
			Content:      content,
			Status:       status,
			ValidFrom:    validFrom,
			ValidUntil:   validUntil,
			SupersedesID: supersedesID,
			Sources:      []memory.NewSource{{EventID: ev.ID, Role: memory.RoleEvidence}},
		})
		if err != nil {
			t.Fatalf("InsertMemory %q: %v", content, err)
		}
		return m.ID
	}

	oldID := insertMemory(bankA, "quasar policy old", memory.StatusSuperseded, &base, nil, nil)
	newID := insertMemory(bankA, "quasar policy current", memory.StatusActive, &switchAt, nil, &oldID)
	shortID := insertMemory(bankA, "quasar policy short lived", memory.StatusActive, &base, ptrTime(base.Add(2*24*time.Hour)), nil)
	futureFrom := now.Add(5 * 24 * time.Hour)
	_ = insertMemory(bankA, "quasar policy future", memory.StatusActive, &futureFrom, nil, nil)
	_ = insertMemory(bankA, "quasar policy retracted", memory.StatusRetracted, &base, nil, nil)
	_ = insertMemory(bankA, "quasar policy expired status", memory.StatusExpired, &base, nil, nil)
	_ = insertMemory(bankB, "quasar policy other bank", memory.StatusActive, &base, nil, nil)

	// Default retrieval uses now: only active memories whose window covers now.
	res, err := store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "quasar"})
	if err != nil {
		t.Fatalf("SearchLexical default: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].ID != newID {
		t.Fatalf("default items = %+v, want only %q", res.Items, newID)
	}
	hybrid, err := store.Search(ctx, bankA, memory.SearchInput{Query: "quasar"})
	if err != nil {
		t.Fatalf("Search default: %v", err)
	}
	if len(hybrid.Items) != 1 || hybrid.Items[0].ID != newID {
		t.Fatalf("default hybrid items = %+v, want only %q", hybrid.Items, newID)
	}

	// As-of before the successor is effective: old superseded row and the
	// still-valid short-lived active memory are visible; the future successor
	// and the expired window are not.
	asOfEarly := base.Add(24 * time.Hour)
	res, err = store.Search(ctx, bankA, memory.SearchInput{Query: "quasar", AsOf: &asOfEarly})
	if err != nil {
		t.Fatalf("Search as-of early: %v", err)
	}
	got := map[string]bool{}
	for _, it := range res.Items {
		got[it.ID] = true
	}
	if len(got) != 2 || !got[oldID] || !got[shortID] {
		t.Fatalf("as-of early items = %v, want %q and %q", got, oldID, shortID)
	}
	if got[newID] {
		t.Fatalf("as-of early leaked future successor %q", newID)
	}

	// At the exact switch instant the successor is effective (valid_from
	// inclusive), the old superseded memory is replaced, and the short-lived
	// memory has left its half-open window (valid_until exclusive).
	res, err = store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "quasar", AsOf: &switchAt})
	if err != nil {
		t.Fatalf("SearchLexical as-of switch: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].ID != newID {
		t.Fatalf("as-of switch items = %+v, want only %q", res.Items, newID)
	}

	// Context obeys the same as-of filtering.
	ctxRes, err := store.GetContext(ctx, bankA, memory.ContextInput{Query: "quasar", AsOf: &asOfEarly})
	if err != nil {
		t.Fatalf("GetContext as-of early: %v", err)
	}
	used := map[string]bool{}
	for _, id := range ctxRes.UsedIDs {
		used[id] = true
	}
	if len(used) != 2 || !used[oldID] || !used[shortID] {
		t.Fatalf("context as-of early used_ids = %v, want %q and %q", ctxRes.UsedIDs, oldID, shortID)
	}

	// Invalid zero as-of is rejected.
	zero := time.Time{}
	for _, call := range []func() error{
		func() error {
			_, err := store.SearchLexical(ctx, bankA, memory.SearchInput{Query: "quasar", AsOf: &zero})
			return err
		},
		func() error {
			_, err := store.Search(ctx, bankA, memory.SearchInput{Query: "quasar", AsOf: &zero})
			return err
		},
		func() error {
			_, err := store.GetContext(ctx, bankA, memory.ContextInput{Query: "quasar", AsOf: &zero})
			return err
		},
	} {
		if err := call(); !errors.Is(err, memory.ErrInvalidInput) {
			t.Fatalf("zero as_of error = %v, want memory.ErrInvalidInput", err)
		}
	}
}

func ptrTime(t time.Time) *time.Time {
	return &t
}

func TestReadAndContextExposeLineageSourcesAndIsolation(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")

	insert := func(bankID, eventContent, content, status, role string, quote *string, supersedesID *string) (string, string) {
		t.Helper()
		ev, err := store.InsertEvent(ctx, bankID, events.InsertInput{EventType: "note", Content: eventContent})
		if err != nil {
			t.Fatalf("InsertEvent: %v", err)
		}
		m, err := store.InsertMemory(ctx, bankID, memory.InsertInput{
			Kind:         strPtr("fact"),
			Content:      content,
			Status:       status,
			SupersedesID: supersedesID,
			Sources:      []memory.NewSource{{EventID: ev.ID, Role: role, Quote: quote}},
		})
		if err != nil {
			t.Fatalf("InsertMemory: %v", err)
		}
		return m.ID, ev.ID
	}

	quote := "quoted root"
	rootID, rootEventID := insert(bankA, "root evidence event", "cadena raiz", memory.StatusSuperseded, memory.RoleEvidence, &quote, nil)
	middleID, middleEventID := insert(bankA, "middle evidence event", "cadena media", memory.StatusSuperseded, memory.RoleEvidence, nil, &rootID)
	latestID, latestEventID := insert(bankA, "latest evidence event", "cadena vigente", memory.StatusActive, memory.RoleEvidence, nil, &middleID)
	// Add a second, contradicting source on the latest memory.
	contraEvent, err := store.InsertEvent(ctx, bankA, events.InsertInput{EventType: "note", Content: "contradicting event"})
	if err != nil {
		t.Fatalf("InsertEvent contradicting: %v", err)
	}
	contraQuote := "contra quote"
	if _, err := store.DB().ExecContext(ctx,
		`INSERT INTO memory_sources (memory_id, event_id, role, quote) VALUES (?, ?, ?, ?)`,
		latestID, contraEvent.ID, memory.RoleContradicts, contraQuote,
	); err != nil {
		t.Fatalf("insert contradicting source: %v", err)
	}

	detail, err := store.ReadMemory(ctx, bankA, latestID)
	if err != nil {
		t.Fatalf("ReadMemory latest: %v", err)
	}
	if len(detail.Sources) != 2 {
		t.Fatalf("latest sources = %+v, want 2", detail.Sources)
	}
	roles := map[string]bool{}
	for _, src := range detail.Sources {
		roles[src.Role] = true
	}
	if !roles[memory.RoleEvidence] || !roles[memory.RoleContradicts] {
		t.Fatalf("latest source roles = %v, want evidence and contradicts", roles)
	}
	if detail.SupersedesChain == nil || len(detail.SupersedesChain) != 2 {
		t.Fatalf("supersedes chain = %+v, want 2 ancestors", detail.SupersedesChain)
	}
	if detail.SupersedesChain[0].ID != rootID || detail.SupersedesChain[1].ID != middleID {
		t.Fatalf("chain order = %q, %q; want oldest-to-newest %q, %q",
			detail.SupersedesChain[0].ID, detail.SupersedesChain[1].ID, rootID, middleID)
	}
	if detail.SupersedesChain[0].SupersedesID != nil || detail.SupersedesChain[1].SupersedesID == nil || *detail.SupersedesChain[1].SupersedesID != rootID {
		t.Fatalf("chain supersedes links = %+v", detail.SupersedesChain)
	}
	rootEntry := detail.SupersedesChain[0]
	if len(rootEntry.Sources) != 1 || rootEntry.Sources[0].EventID != rootEventID ||
		rootEntry.Sources[0].Role != memory.RoleEvidence || rootEntry.Sources[0].Quote == nil || *rootEntry.Sources[0].Quote != quote ||
		rootEntry.Sources[0].EventContent != "root evidence event" {
		t.Fatalf("root chain entry sources = %+v", rootEntry.Sources)
	}
	middleEntry := detail.SupersedesChain[1]
	if len(middleEntry.Sources) != 1 || middleEntry.Sources[0].EventID != middleEventID ||
		middleEntry.Sources[0].EventContent != "middle evidence event" {
		t.Fatalf("middle chain entry sources = %+v", middleEntry.Sources)
	}

	// A memory with no ancestors still exposes an empty chain.
	rootDetail, err := store.ReadMemory(ctx, bankA, rootID)
	if err != nil {
		t.Fatalf("ReadMemory root: %v", err)
	}
	if rootDetail.SupersedesChain == nil || len(rootDetail.SupersedesChain) != 0 {
		t.Fatalf("root chain = %#v, want empty non-nil", rootDetail.SupersedesChain)
	}

	// memory_read JSON includes supersedes_chain and source roles.
	readResult, err := store.Read(ctx, bankA, latestID)
	if err != nil {
		t.Fatalf("Read latest: %v", err)
	}
	readRaw, err := json.Marshal(readResult)
	if err != nil {
		t.Fatalf("marshal read result: %v", err)
	}
	var readObj map[string]any
	if err := json.Unmarshal(readRaw, &readObj); err != nil {
		t.Fatalf("unmarshal read result: %v", err)
	}
	chainJSON, ok := readObj["supersedes_chain"].([]any)
	if !ok || len(chainJSON) != 2 {
		t.Fatalf("read JSON supersedes_chain = %v, want 2", readObj["supersedes_chain"])
	}
	rootJSON := chainJSON[0].(map[string]any)
	if rootJSON["id"] != rootID || rootJSON["content"] != "cadena raiz" {
		t.Fatalf("read JSON root chain entry = %v", rootJSON)
	}
	rootJSONSources, ok := rootJSON["sources"].([]any)
	if !ok || len(rootJSONSources) != 1 || rootJSONSources[0].(map[string]any)["event_id"] != rootEventID {
		t.Fatalf("read JSON root chain sources = %v", rootJSON["sources"])
	}

	// Default context excludes superseded ancestors, but lineage still exposes
	// the chain and provenance for the included memory.
	ctxRes, err := store.GetContext(ctx, bankA, memory.ContextInput{Query: "cadena"})
	if err != nil {
		t.Fatalf("GetContext: %v", err)
	}
	if len(ctxRes.UsedIDs) != 1 || ctxRes.UsedIDs[0] != latestID {
		t.Fatalf("context used_ids = %v, want only %q", ctxRes.UsedIDs, latestID)
	}
	if len(ctxRes.Lineage) != 1 {
		t.Fatalf("context lineage = %+v, want 1 entry", ctxRes.Lineage)
	}
	lineage := ctxRes.Lineage[0]
	if lineage.ID != latestID || len(lineage.Sources) != 2 {
		t.Fatalf("context lineage entry = %+v", lineage)
	}
	if len(lineage.SupersedesChain) != 2 || lineage.SupersedesChain[0].ID != rootID || lineage.SupersedesChain[1].ID != middleID {
		t.Fatalf("context lineage chain = %+v", lineage.SupersedesChain)
	}
	if lineage.SupersedesChain[0].Sources[0].EventID != rootEventID {
		t.Fatalf("context lineage chain sources = %+v", lineage.SupersedesChain[0].Sources)
	}
	_ = latestEventID

	ctxRaw, err := json.Marshal(ctxRes)
	if err != nil {
		t.Fatalf("marshal context: %v", err)
	}
	var ctxObj map[string]any
	if err := json.Unmarshal(ctxRaw, &ctxObj); err != nil {
		t.Fatalf("unmarshal context: %v", err)
	}
	lineageJSON, ok := ctxObj["lineage"].([]any)
	if !ok || len(lineageJSON) != 1 {
		t.Fatalf("context JSON lineage = %v", ctxObj["lineage"])
	}
	lineageEntryJSON := lineageJSON[0].(map[string]any)
	if lineageEntryJSON["id"] != latestID || lineageEntryJSON["supersedes_chain"] == nil || lineageEntryJSON["sources"] == nil {
		t.Fatalf("context JSON lineage entry = %v", lineageEntryJSON)
	}

	// Cross-bank isolation: bank B sees only its own memory and cannot read
	// chain memories from bank A.
	otherID, otherEventID := insert(bankB, "bank b evidence", "cadena banco b", memory.StatusActive, memory.RoleEvidence, nil, nil)
	ctxB, err := store.GetContext(ctx, bankB, memory.ContextInput{Query: "cadena"})
	if err != nil {
		t.Fatalf("GetContext bank B: %v", err)
	}
	if len(ctxB.UsedIDs) != 1 || ctxB.UsedIDs[0] != otherID {
		t.Fatalf("bank B context used_ids = %v, want only %q", ctxB.UsedIDs, otherID)
	}
	if len(ctxB.Lineage) != 1 || ctxB.Lineage[0].ID != otherID || len(ctxB.Lineage[0].Sources) != 1 || ctxB.Lineage[0].Sources[0].EventID != otherEventID {
		t.Fatalf("bank B context lineage = %+v", ctxB.Lineage)
	}
	for _, id := range []string{rootID, middleID, latestID, contraEvent.ID} {
		if _, err := store.ReadMemory(ctx, bankB, id); !errors.Is(err, memory.ErrNotFound) {
			t.Fatalf("ReadMemory bank B for bank A id %q error = %v, want memory.ErrNotFound", id, err)
		}
	}
}
