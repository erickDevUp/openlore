package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/features/events"
	"openlore/internal/features/memory"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/modelregistry"
)

func newFakeEmbedder(t *testing.T, model string, dim int) *infraembeddings.FakeEmbedder {
	t.Helper()
	fake, err := infraembeddings.NewFakeEmbedder(model, dim)
	if err != nil {
		t.Fatalf("NewFakeEmbedder: %v", err)
	}
	return fake
}

func TestBankEmbeddingConfigUpdate(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)
	store := NewStore(db)
	ctx := context.Background()
	bankID, err := store.EnsureBank(ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	bank, err := store.GetBank(ctx, bankID)
	if err != nil {
		t.Fatalf("GetBank: %v", err)
	}
	defaultModel := modelregistry.Default()
	if active := bank.Config.ActiveEmbedding(); active == nil || active.Model != defaultModel.ID || active.Dim != defaultModel.Dim {
		t.Fatalf("default ActiveEmbedding = %+v, want %s/%d", active, defaultModel.ID, defaultModel.Dim)
	}

	if err := store.SetEmbeddingConfig(ctx, bankID, "fake-embedder", 4); err != nil {
		t.Fatalf("SetEmbeddingConfig: %v", err)
	}
	bank, err = store.GetBank(ctx, bankID)
	if err != nil {
		t.Fatalf("GetBank after set: %v", err)
	}
	active := bank.Config.ActiveEmbedding()
	if active == nil || active.Model != "fake-embedder" || active.Dim != 4 {
		t.Fatalf("ActiveEmbedding = %+v, want fake-embedder/4", active)
	}
	if bank.Config.Retrieval.TopK != 10 || bank.Config.Retrieval.ContextTokens != 800 {
		t.Fatalf("retrieval defaults lost: %+v", bank.Config.Retrieval)
	}

	// UpdateBankConfig updates retrieval and embedding together.
	cfg := bank.Config
	cfg.Retrieval.TopK = 3
	cfg.Retrieval.ContextTokens = 250
	cfg.Embedding = &banks.EmbeddingConfig{Model: "fake-embedder", Dim: 6}
	if err := store.UpdateBankConfig(ctx, bankID, cfg); err != nil {
		t.Fatalf("UpdateBankConfig: %v", err)
	}
	bank, _ = store.GetBank(ctx, bankID)
	if bank.Config.Retrieval.TopK != 3 || bank.Config.Retrieval.ContextTokens != 250 {
		t.Fatalf("retrieval = %+v, want 3/250", bank.Config.Retrieval)
	}
	if active := bank.Config.ActiveEmbedding(); active == nil || active.Dim != 6 {
		t.Fatalf("ActiveEmbedding = %+v, want dim 6", active)
	}

	// Validation and not-found errors.
	if err := store.SetEmbeddingConfig(ctx, bankID, "", 4); !errors.Is(err, banks.ErrInvalidConfig) {
		t.Fatalf("empty model error = %v, want banks.ErrInvalidConfig", err)
	}
	if err := store.SetEmbeddingConfig(ctx, bankID, "m", 0); !errors.Is(err, banks.ErrInvalidConfig) {
		t.Fatalf("zero dim error = %v, want banks.ErrInvalidConfig", err)
	}
	if err := store.SetEmbeddingConfig(ctx, "missing", "m", 4); !errors.Is(err, banks.ErrNotFound) {
		t.Fatalf("missing bank error = %v, want banks.ErrNotFound", err)
	}
	badCfg := bank.Config
	badCfg.Embedding = &banks.EmbeddingConfig{Model: "", Dim: 0}
	if err := store.UpdateBankConfig(ctx, bankID, badCfg); !errors.Is(err, banks.ErrInvalidConfig) {
		t.Fatalf("UpdateBankConfig invalid embedding error = %v, want banks.ErrInvalidConfig", err)
	}

	// Clear active embedding.
	if err := store.SetEmbeddingConfig(ctx, bankID, "", 0); err != nil {
		t.Fatalf("clear embedding config: %v", err)
	}
	bank, _ = store.GetBank(ctx, bankID)
	if bank.Config.ActiveEmbedding() != nil {
		t.Fatalf("ActiveEmbedding after clear = %+v, want nil", bank.Config.ActiveEmbedding())
	}
	if bank.Config.Retrieval.TopK != 3 || bank.Config.Retrieval.ContextTokens != 250 {
		t.Fatalf("retrieval after clear = %+v, want 3/250 preserved", bank.Config.Retrieval)
	}
}

func TestRememberEmbedsMemoriesOnlyWhenConfigured(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)
	ctx := context.Background()
	fake := newFakeEmbedder(t, "fake-embedder", 4)
	store := NewStore(db, WithEmbedder(fake))
	bankID, _ := lexicalBank(t, store, ctx, "A")

	// No active embedding config: neither remember path touches the embedder.
	if _, err := store.Remember(ctx, bankID, memoryRememberInput("evento sin modelo", "")); err != nil {
		t.Fatalf("Remember event no model: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memoryRememberInput("memoria sin modelo", "fact")); err != nil {
		t.Fatalf("Remember memory no model: %v", err)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings`); n != 0 {
		t.Fatalf("embeddings without config = %d, want 0", n)
	}
	if p, q := fake.CallCounts(); p != 0 || q != 0 {
		t.Fatalf("fake calls without config = %d/%d, want 0/0", p, q)
	}

	// Configure active model and craft a deterministic vector.
	if err := store.SetEmbeddingConfig(ctx, bankID, "fake-embedder", 4); err != nil {
		t.Fatalf("SetEmbeddingConfig: %v", err)
	}
	if err := fake.SetPassageVector("memoria con modelo", []float32{1, 2, 2, 0}); err != nil {
		t.Fatalf("SetPassageVector: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memoryRememberInput("memoria con modelo", "fact")); err != nil {
		t.Fatalf("Remember memory with model: %v", err)
	}
	memoryID := memoryIDForContent(t, store, ctx, bankID, "memoria con modelo")

	var ownerType, ownerID, model string
	var dim int
	var blob []byte
	if err := db.QueryRowContext(ctx, `SELECT owner_type, owner_id, model, dim, vector FROM embeddings WHERE bank_id = ?`, bankID).Scan(&ownerType, &ownerID, &model, &dim, &blob); err != nil {
		t.Fatalf("read memory embedding: %v", err)
	}
	if ownerType != "memory" || ownerID != memoryID || model != "fake-embedder" || dim != 4 {
		t.Fatalf("embedding row = %s/%s %s/%d", ownerType, ownerID, model, dim)
	}
	want := []float32{1.0 / 3.0, 2.0 / 3.0, 2.0 / 3.0, 0}
	decoded, err := decodeVector(blob, dim)
	if err != nil {
		t.Fatalf("decode stored vector: %v", err)
	}
	for i := range want {
		if diff := decoded[i] - want[i]; diff > 1e-5 || diff < -1e-5 {
			t.Fatalf("stored vector = %v, want %v", decoded, want)
		}
	}
	if p, _ := fake.CallCounts(); p == 0 {
		t.Fatal("fake passage embedder was not called for configured memory")
	}

	// Without kind, event only: never embedded.
	beforeCalls, _ := fake.CallCounts()
	eventRes, err := store.Remember(ctx, bankID, memoryRememberInput("evento con modelo configurado", ""))
	if err != nil {
		t.Fatalf("Remember event with model: %v", err)
	}
	afterCalls, _ := fake.CallCounts()
	if afterCalls != beforeCalls {
		t.Fatalf("event-only remember called embedder: calls %d -> %d", beforeCalls, afterCalls)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE owner_type = 'event' OR owner_id = ?`, eventRes.EventIDs[0]); n != 0 {
		t.Fatalf("event got embeddings: count=%d", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE bank_id = ?`, bankID); n != 1 {
		t.Fatalf("embeddings after event-only remember = %d, want 1", n)
	}

	// Active model without an embedder, and mismatched embedder, are clear errors.
	noEmbedderStore := NewStore(db)
	if _, err := noEmbedderStore.Remember(ctx, bankID, memoryRememberInput("necesita embedder", "fact")); !errors.Is(err, featureembeddings.ErrNotConfigured) {
		t.Fatalf("missing embedder error = %v, want ErrNotConfigured", err)
	}
	wrongFake := newFakeEmbedder(t, "other-model", 4)
	wrongStore := NewStore(db, WithEmbedder(wrongFake))
	if _, err := wrongStore.Remember(ctx, bankID, memoryRememberInput("modelo incorrecto", "fact")); !errors.Is(err, featureembeddings.ErrModelMismatch) {
		t.Fatalf("mismatched embedder error = %v, want ErrModelMismatch", err)
	}
	// The failed attempts rolled back their events/memories (only the two
	// earlier no-model memories remain).
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM memories WHERE bank_id = ?`, bankID); n != 2 {
		t.Fatalf("memories after failed embed attempts = %d, want 2", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM events WHERE content IN (?, ?)`, "necesita embedder", "modelo incorrecto"); n != 0 {
		t.Fatalf("failed embed events = %d, want 0", n)
	}
}

func memoryRememberInput(content, kind string) memory.RememberInput {
	return memory.RememberInput{Content: content, Kind: kind}
}

func TestReindexBankReembedsAndPrunesOldModels(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)
	ctx := context.Background()
	fakeV1 := newFakeEmbedder(t, "fake-v1", 4)
	fakeV2 := newFakeEmbedder(t, "fake-v2", 4)
	storeV1 := NewStore(db, WithEmbedder(fakeV1))
	bankA, _ := storeV1.EnsureBank(ctx, "A")
	bankB, _ := storeV1.EnsureBank(ctx, "B")
	if err := storeV1.SetEmbeddingConfig(ctx, bankA, "fake-v1", 4); err != nil {
		t.Fatalf("set config A: %v", err)
	}
	if err := storeV1.SetEmbeddingConfig(ctx, bankB, "fake-v1", 4); err != nil {
		t.Fatalf("set config B: %v", err)
	}

	// Active memory in A.
	if _, err := storeV1.Remember(ctx, bankA, memoryRememberInput("memoria activa", "fact")); err != nil {
		t.Fatalf("Remember active memory: %v", err)
	}
	activeMemoryID := memoryIDForContent(t, storeV1, ctx, bankA, "memoria activa")
	// Memory in A that becomes retracted after its source event is deleted; its
	// old embedding stays until reindex.
	retractedRes, err := storeV1.Remember(ctx, bankA, memoryRememberInput("memoria retractada", "fact"))
	if err != nil {
		t.Fatalf("Remember retracted memory: %v", err)
	}
	retractedMemoryID := memoryIDForContent(t, storeV1, ctx, bankA, "memoria retractada")
	if err := storeV1.DeleteEvent(ctx, bankA, retractedRes.EventIDs[0]); err != nil {
		t.Fatalf("DeleteEvent retract: %v", err)
	}
	// Raw KB document/chunk in A (actual KB add arrives in a later commit; seed rows).
	seedKBDocChunk(t, db, "docA", bankA, "doc.md", "chunk content A")
	// Memory and embedding in bank B must not be touched by reindexing A.
	if _, err := storeV1.Remember(ctx, bankB, memoryRememberInput("memoria banco B", "fact")); err != nil {
		t.Fatalf("Remember bank B: %v", err)
	}
	bankBMemoryID := memoryIDForContent(t, storeV1, ctx, bankB, "memoria banco B")
	_ = bankB

	if n := countRows(t, storeV1, ctx, `SELECT COUNT(*) FROM embeddings WHERE bank_id = ? AND model = 'fake-v1'`, bankA); n != 2 {
		t.Fatalf("pre-reindex bank A v1 embeddings = %d, want 2 memory embeddings", n)
	}

	// Switch A's active model to v2 and reindex using a matching embedder.
	if err := storeV1.SetEmbeddingConfig(ctx, bankA, "fake-v2", 4); err != nil {
		t.Fatalf("set config A v2: %v", err)
	}
	if err := fakeV2.SetPassageVector("memoria activa", []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("set vec memory: %v", err)
	}
	if err := fakeV2.SetPassageVector("chunk content A", []float32{0, 1, 0, 0}); err != nil {
		t.Fatalf("set vec chunk: %v", err)
	}
	storeV2 := NewStore(db, WithEmbedder(fakeV2))
	result, err := storeV2.ReindexBank(ctx, bankA)
	if err != nil {
		t.Fatalf("ReindexBank: %v", err)
	}
	if result.Memories != 1 || result.Chunks != 1 {
		t.Fatalf("ReindexResult = %+v, want Memories=1 Chunks=1", result)
	}
	if n := countRows(t, storeV2, ctx, `SELECT COUNT(*) FROM embeddings WHERE bank_id = ?`, bankA); n != 2 {
		t.Fatalf("bank A embeddings after reindex = %d, want 2", n)
	}
	if n := countRows(t, storeV2, ctx, `SELECT COUNT(*) FROM embeddings WHERE bank_id = ? AND model != 'fake-v2'`, bankA); n != 0 {
		t.Fatalf("bank A stale model embeddings = %d, want 0", n)
	}
	if n := countRows(t, storeV2, ctx, `SELECT COUNT(*) FROM embeddings WHERE owner_type = 'memory' AND owner_id = ?`, activeMemoryID); n != 1 {
		t.Fatalf("active memory embeddings = %d, want 1", n)
	}
	if n := countRows(t, storeV2, ctx, `SELECT COUNT(*) FROM embeddings WHERE owner_type = 'memory' AND owner_id = ?`, retractedMemoryID); n != 0 {
		t.Fatalf("retracted memory embeddings = %d, want 0", n)
	}
	if n := countRows(t, storeV2, ctx, `SELECT COUNT(*) FROM embeddings WHERE owner_type = 'kb_chunk' AND owner_id = 'chunkA' AND model = 'fake-v2'`); n != 1 {
		t.Fatalf("kb chunk v2 embeddings = %d, want 1", n)
	}
	// Bank B untouched (still model fake-v1, one memory embedding).
	if n := countRows(t, storeV2, ctx, `SELECT COUNT(*) FROM embeddings WHERE bank_id = ? AND model = 'fake-v1' AND owner_id = ?`, bankB, bankBMemoryID); n != 1 {
		t.Fatalf("bank B embedding after A reindex = %d, want 1", n)
	}
	if n := countRows(t, storeV2, ctx, `SELECT COUNT(*) FROM embeddings WHERE bank_id = ? AND model = 'fake-v2'`, bankB); n != 0 {
		t.Fatalf("bank B got v2 embeddings = %d, want 0", n)
	}

	// Error paths.
	if _, err := storeV2.ReindexBank(ctx, "missing"); !errors.Is(err, banks.ErrNotFound) {
		t.Fatalf("reindex missing bank error = %v, want banks.ErrNotFound", err)
	}
	if err := storeV1.SetEmbeddingConfig(ctx, bankA, "", 0); err != nil {
		t.Fatalf("clear config: %v", err)
	}
	if _, err := NewStore(db).ReindexBank(ctx, bankA); !errors.Is(err, featureembeddings.ErrNotConfigured) {
		t.Fatalf("reindex without active model error = %v, want ErrNotConfigured", err)
	}
	if err := storeV1.SetEmbeddingConfig(ctx, bankA, "fake-v2", 4); err != nil {
		t.Fatalf("restore config v2: %v", err)
	}
	if _, err := storeV1.ReindexBank(ctx, bankA); !errors.Is(err, featureembeddings.ErrModelMismatch) {
		t.Fatalf("reindex with wrong embedder error = %v, want ErrModelMismatch", err)
	}
	if _, err := NewStore(db).ReindexBank(ctx, bankA); !errors.Is(err, featureembeddings.ErrNotConfigured) {
		t.Fatalf("reindex no embedder error = %v, want ErrNotConfigured", err)
	}
}

func TestSupersededMemoryEmbeddingsOnInsertAndReindex(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)
	ctx := context.Background()
	fakeV1 := newFakeEmbedder(t, "fake-v1", 4)
	store := NewStore(db, WithEmbedder(fakeV1))
	bankID, err := store.EnsureBank(ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	if err := store.SetEmbeddingConfig(ctx, bankID, "fake-v1", 4); err != nil {
		t.Fatalf("SetEmbeddingConfig: %v", err)
	}
	if err := fakeV1.SetPassageVector("historical fact", []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("SetPassageVector: %v", err)
	}
	ev, err := store.InsertEvent(ctx, bankID, events.InsertInput{EventType: "note", Content: "evidence"})
	if err != nil {
		t.Fatalf("InsertEvent: %v", err)
	}
	m, err := store.InsertMemory(ctx, bankID, memory.InsertInput{
		Kind:    strPtr("fact"),
		Content: "historical fact",
		Status:  memory.StatusSuperseded,
		Sources: []memory.NewSource{{EventID: ev.ID, Role: memory.RoleEvidence}},
	})
	if err != nil {
		t.Fatalf("InsertMemory: %v", err)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE owner_type = 'memory' AND owner_id = ? AND model = 'fake-v1'`, m.ID); n != 1 {
		t.Fatalf("superseded insert embeddings = %d, want 1", n)
	}

	fakeV2 := newFakeEmbedder(t, "fake-v2", 4)
	if err := store.SetEmbeddingConfig(ctx, bankID, "fake-v2", 4); err != nil {
		t.Fatalf("SetEmbeddingConfig v2: %v", err)
	}
	if err := fakeV2.SetPassageVector("historical fact", []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("SetPassageVector v2: %v", err)
	}
	store2 := NewStore(db, WithEmbedder(fakeV2))
	result, err := store2.ReindexBank(ctx, bankID)
	if err != nil {
		t.Fatalf("ReindexBank: %v", err)
	}
	if result.Memories != 1 {
		t.Fatalf("ReindexResult = %+v, want Memories=1", result)
	}
	if n := countRows(t, store2, ctx, `SELECT COUNT(*) FROM embeddings WHERE owner_type = 'memory' AND owner_id = ? AND model = 'fake-v2'`, m.ID); n != 1 {
		t.Fatalf("superseded reindex embeddings = %d, want 1", n)
	}
}

func seedKBDocChunk(t *testing.T, db *sql.DB, docID, bankID, source, text string) {
	t.Helper()
	mustExec(t, db, `INSERT INTO kb_documents (id, bank_id, source, content) VALUES (?, ?, ?, ?)`, docID, bankID, source, text)
	mustExec(t, db, `INSERT INTO kb_chunks (id, document_id, bank_id, ordinal, text) VALUES (?, ?, ?, 0, ?)`, "chunkA", docID, bankID, text)
}
