package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"
	"unicode/utf8"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/features/events"
	"openlore/internal/features/memory"
)

func TestMemorySearchWithoutModelMatchesLexical(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, _ := lexicalBank(t, store, ctx, "A")
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "decision clave uno", Kind: "decision", Tags: map[string]string{"user": "u1"},
	}); err != nil {
		t.Fatalf("remember decision: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "evento crudo clave", Tags: map[string]string{"user": "u1"},
	}); err != nil {
		t.Fatalf("remember event: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "memoria clave dos", Kind: "fact",
	}); err != nil {
		t.Fatalf("remember fact: %v", err)
	}

	for _, input := range []memory.SearchInput{
		{Query: "clave"},
		{Query: "clave", Tags: map[string]string{"user": "u1"}},
		{Query: "clave", Tags: map[string]string{"user": "other"}},
	} {
		hybrid, err := store.Search(ctx, bankID, input)
		if err != nil {
			t.Fatalf("Search(%+v): %v", input, err)
		}
		lexical, err := store.SearchLexical(ctx, bankID, input)
		if err != nil {
			t.Fatalf("SearchLexical(%+v): %v", input, err)
		}
		if !reflect.DeepEqual(hybrid.Items, lexical.Items) {
			t.Fatalf("Search(%+v) items = %+v, want lexical %+v", input, hybrid.Items, lexical.Items)
		}
	}
	empty, err := store.Search(ctx, bankID, memory.SearchInput{Query: "   "})
	if err != nil || empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("empty query = %+v, %v", empty, err)
	}
}

func TestMemorySearchHybridSemanticRRFAndTags(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)
	ctx := context.Background()
	fake := newFakeEmbedder(t, "fake-embedder", 4)
	store := NewStore(db, WithEmbedder(fake))
	bankID, err := store.EnsureBank(ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	if err := store.SetEmbeddingConfig(ctx, bankID, "fake-embedder", 4); err != nil {
		t.Fatalf("SetEmbeddingConfig: %v", err)
	}
	if err := fake.SetPassageVector("prefiere cafe sin azucar", []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("SetPassageVector 1: %v", err)
	}
	if err := fake.SetPassageVector("usa vim para editar", []float32{0, 1, 0, 0}); err != nil {
		t.Fatalf("SetPassageVector 2: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "prefiere cafe sin azucar", Kind: "preference", Tags: map[string]string{"user": "u1"},
	}); err != nil {
		t.Fatalf("remember memory 1: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "usa vim para editar", Kind: "fact", Tags: map[string]string{"user": "u2"},
	}); err != nil {
		t.Fatalf("remember memory 2: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "cafe molido evento", Tags: map[string]string{"user": "u1"},
	}); err != nil {
		t.Fatalf("remember event: %v", err)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE bank_id = ? AND owner_type = 'memory'`, bankID); n != 2 {
		t.Fatalf("memory embeddings = %d, want 2 (events never embedded)", n)
	}
	mem1 := memoryIDForContent(t, store, ctx, bankID, "prefiere cafe sin azucar")
	mem2 := memoryIDForContent(t, store, ctx, bankID, "usa vim para editar")

	// Semantic-only query ("consulta" is not in any content): ranks by dot product.
	if err := fake.SetQueryVector("consulta", []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("SetQueryVector consulta: %v", err)
	}
	semantic, err := store.Search(ctx, bankID, memory.SearchInput{Query: "consulta"})
	if err != nil {
		t.Fatalf("Search semantic: %v", err)
	}
	if len(semantic.Items) != 2 {
		t.Fatalf("semantic items = %+v, want 2", semantic.Items)
	}
	if semantic.Items[0].ID != mem1 || semantic.Items[1].ID != mem2 {
		t.Fatalf("semantic order = %+v, want %s then %s", semantic.Items, mem1, mem2)
	}
	if math.Abs(semantic.Items[0].Score-1.0/61.0) > 1e-12 || math.Abs(semantic.Items[1].Score-1.0/62.0) > 1e-12 {
		t.Fatalf("semantic scores = %v, %v", semantic.Items[0].Score, semantic.Items[1].Score)
	}
	item := semantic.Items[0]
	if item.Kind != memory.RecordMemory || item.MemoryKind == nil || *item.MemoryKind != "preference" ||
		item.Content != "prefiere cafe sin azucar" || len(item.Sources) != 1 ||
		item.Sources[0].Role != memory.RoleEvidence || item.Sources[0].EventID == "" {
		t.Fatalf("semantic item shape = %+v", item)
	}

	// Tag filters apply to semantic memories too.
	tagged, err := store.Search(ctx, bankID, memory.SearchInput{Query: "consulta", Tags: map[string]string{"user": "u1"}})
	if err != nil || len(tagged.Items) != 1 || tagged.Items[0].ID != mem1 {
		t.Fatalf("semantic tag filter = %+v, %v", tagged, err)
	}
	noTag, err := store.Search(ctx, bankID, memory.SearchInput{Query: "consulta", Tags: map[string]string{"user": "other"}})
	if err != nil || len(noTag.Items) != 0 {
		t.Fatalf("semantic tag mismatch = %+v, %v", noTag, err)
	}

	// Hybrid RRF: lexical ranks memory 1 first, semantic ranks memory 2 first.
	if err := fake.SetQueryVector("prefiere", []float32{0, 1, 0, 0}); err != nil {
		t.Fatalf("SetQueryVector prefiere: %v", err)
	}
	hybrid, err := store.Search(ctx, bankID, memory.SearchInput{Query: "prefiere"})
	if err != nil {
		t.Fatalf("Search hybrid: %v", err)
	}
	if len(hybrid.Items) != 2 {
		t.Fatalf("hybrid items = %+v, want 2", hybrid.Items)
	}
	if hybrid.Items[0].ID != mem1 || hybrid.Items[1].ID != mem2 {
		t.Fatalf("hybrid order = %+v, want %s then %s", hybrid.Items, mem1, mem2)
	}
	wantMem1 := 1.0/61.0 + 1.0/62.0
	if math.Abs(hybrid.Items[0].Score-wantMem1) > 1e-12 || math.Abs(hybrid.Items[1].Score-1.0/61.0) > 1e-12 {
		t.Fatalf("hybrid scores = %v, %v, want %v, %v", hybrid.Items[0].Score, hybrid.Items[1].Score, wantMem1, 1.0/61.0)
	}
	one := 1
	limited, err := store.Search(ctx, bankID, memory.SearchInput{Query: "prefiere", Limit: &one})
	if err != nil || len(limited.Items) != 1 || limited.Items[0].ID != mem1 {
		t.Fatalf("hybrid limit 1 = %+v, %v", limited, err)
	}
	zero := 0
	if _, err := store.Search(ctx, bankID, memory.SearchInput{Query: "prefiere", Limit: &zero}); !errors.Is(err, memory.ErrInvalidInput) {
		t.Fatalf("limit 0 error = %v, want memory.ErrInvalidInput", err)
	}
	if _, err := store.Search(ctx, bankID, memory.SearchInput{Query: "prefiere", Tags: map[string]string{"": "x"}}); !errors.Is(err, memory.ErrInvalidInput) {
		t.Fatalf("bad tag error = %v, want memory.ErrInvalidInput", err)
	}

	// Active-model error paths and empty query.
	if _, err := NewStore(db).Search(ctx, bankID, memory.SearchInput{Query: "prefiere"}); !errors.Is(err, featureembeddings.ErrNotConfigured) {
		t.Fatalf("search without embedder error = %v, want ErrNotConfigured", err)
	}
	if _, err := NewStore(db, WithEmbedder(newFakeEmbedder(t, "other-model", 4))).Search(ctx, bankID, memory.SearchInput{Query: "prefiere"}); !errors.Is(err, featureembeddings.ErrModelMismatch) {
		t.Fatalf("search mismatched embedder error = %v, want ErrModelMismatch", err)
	}
	empty, err := NewStore(db).Search(ctx, bankID, memory.SearchInput{Query: "  "})
	if err != nil || empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("empty query with active model = %+v, %v", empty, err)
	}
}

func TestMemoryGetContextOrderingBudgetFormatAndErrors(t *testing.T) {
	store, db := setupStore(t)
	ctx := context.Background()
	bankID, _ := lexicalBank(t, store, ctx, "A")
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{Content: "contexto alfa", Kind: "fact"}); err != nil {
		t.Fatalf("remember alfa: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{Content: "contexto beta", Kind: "fact"}); err != nil {
		t.Fatalf("remember beta: %v", err)
	}
	memAlfa := memoryIDForContent(t, store, ctx, bankID, "contexto alfa")
	memBeta := memoryIDForContent(t, store, ctx, bankID, "contexto beta")
	mustExec(t, db, `UPDATE memories SET updated_at = ? WHERE id = ?`, "2026-01-01T00:00:00Z", memAlfa)
	mustExec(t, db, `UPDATE memories SET updated_at = ? WHERE id = ?`, "2026-02-01T00:00:00Z", memBeta)

	lineBeta := fmt.Sprintf("- contexto beta (fuente: %s)", memBeta)
	lineAlfa := fmt.Sprintf("- contexto alfa (fuente: %s)", memAlfa)

	// Equal lexical scores -> newer memory first; exact line format.
	res, err := store.GetContext(ctx, bankID, memory.ContextInput{Query: "contexto"})
	if err != nil {
		t.Fatalf("GetContext: %v", err)
	}
	if len(res.UsedIDs) != 2 || res.UsedIDs[0] != memBeta || res.UsedIDs[1] != memAlfa {
		t.Fatalf("UsedIDs = %v, want [%s %s]", res.UsedIDs, memBeta, memAlfa)
	}
	if res.Context != lineBeta+"\n"+lineAlfa {
		t.Fatalf("Context = %q, want %q", res.Context, lineBeta+"\n"+lineAlfa)
	}

	// Budget exactly fitting one line includes only the first and stops.
	betaCost := (utf8.RuneCountInString(lineBeta) + 3) / 4
	budget := betaCost
	packed, err := store.GetContext(ctx, bankID, memory.ContextInput{Query: "contexto", Tokens: &budget})
	if err != nil {
		t.Fatalf("GetContext budget: %v", err)
	}
	if len(packed.UsedIDs) != 1 || packed.UsedIDs[0] != memBeta || packed.Context != lineBeta {
		t.Fatalf("packed = %+v, want only beta line %q", packed, lineBeta)
	}
	tiny := 1
	if tiny >= betaCost {
		tiny = betaCost - 1
	}
	none, err := store.GetContext(ctx, bankID, memory.ContextInput{Query: "contexto", Tokens: &tiny})
	if err != nil {
		t.Fatalf("GetContext tiny budget: %v", err)
	}
	if none.Context != "" || none.UsedIDs == nil || len(none.UsedIDs) != 0 {
		t.Fatalf("tiny budget = %+v, want empty non-nil ids", none)
	}

	// Default budget comes from bank retrieval.context_tokens.
	bank, err := store.GetBank(ctx, bankID)
	if err != nil {
		t.Fatalf("GetBank: %v", err)
	}
	cfg := bank.Config
	cfg.Retrieval.ContextTokens = betaCost
	if err := store.UpdateBankConfig(ctx, bankID, cfg); err != nil {
		t.Fatalf("UpdateBankConfig: %v", err)
	}
	defaultBudget, err := store.GetContext(ctx, bankID, memory.ContextInput{Query: "contexto"})
	if err != nil || len(defaultBudget.UsedIDs) != 1 || defaultBudget.UsedIDs[0] != memBeta {
		t.Fatalf("default budget = %+v, %v", defaultBudget, err)
	}

	// Empty query returns empty non-nil used_ids and JSON shape.
	empty, err := store.GetContext(ctx, bankID, memory.ContextInput{Query: "   "})
	if err != nil {
		t.Fatalf("GetContext empty: %v", err)
	}
	data, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("marshal empty: %v", err)
	}
	if string(data) != `{"context":"","used_ids":[]}` {
		t.Fatalf("empty JSON = %s", data)
	}

	invalid := 0
	if _, err := store.GetContext(ctx, bankID, memory.ContextInput{Query: "contexto", Tokens: &invalid}); !errors.Is(err, memory.ErrInvalidInput) {
		t.Fatalf("tokens 0 error = %v, want memory.ErrInvalidInput", err)
	}
	if _, err := store.GetContext(ctx, "missing", memory.ContextInput{Query: "contexto"}); !errors.Is(err, banks.ErrNotFound) {
		t.Fatalf("missing bank error = %v, want banks.ErrNotFound", err)
	}
}

func TestMemoryGetContextHybridSemanticMemory(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)
	ctx := context.Background()
	fake := newFakeEmbedder(t, "fake-embedder", 4)
	store := NewStore(db, WithEmbedder(fake))
	bankID, err := store.EnsureBank(ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	if err := store.SetEmbeddingConfig(ctx, bankID, "fake-embedder", 4); err != nil {
		t.Fatalf("SetEmbeddingConfig: %v", err)
	}
	if err := fake.SetPassageVector("prefiere te verde", []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("SetPassageVector: %v", err)
	}
	if err := fake.SetQueryVector("infusion", []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("SetQueryVector: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "prefiere te verde", Kind: "preference",
	}); err != nil {
		t.Fatalf("remember: %v", err)
	}
	memID := memoryIDForContent(t, store, ctx, bankID, "prefiere te verde")
	res, err := store.GetContext(ctx, bankID, memory.ContextInput{Query: "infusion"})
	if err != nil {
		t.Fatalf("GetContext hybrid: %v", err)
	}
	wantLine := fmt.Sprintf("- prefiere te verde (fuente: %s)", memID)
	if len(res.UsedIDs) != 1 || res.UsedIDs[0] != memID || res.Context != wantLine {
		t.Fatalf("hybrid context = %+v, want line %q", res, wantLine)
	}
}

// TestHybridSearchAsOfReturnsValidSupersededMemory reproduces the
// updates-lineage regression: a superseded memory valid at as_of must be
// ranked by the hybrid branch alongside active memories, instead of being
// excluded from embeddings and buried by semantic noise in RRF fusion.
func TestHybridSearchAsOfReturnsValidSupersededMemory(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)
	ctx := context.Background()
	fake := newFakeEmbedder(t, "fake-embedder", 4)
	store := NewStore(db, WithEmbedder(fake))
	bankID, err := store.EnsureBank(ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	if err := store.SetEmbeddingConfig(ctx, bankID, "fake-embedder", 4); err != nil {
		t.Fatalf("SetEmbeddingConfig: %v", err)
	}

	jan := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	apr := time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)
	jul := time.Date(2025, 7, 1, 0, 0, 0, 0, time.UTC)
	feb := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	may := time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC)
	aug := time.Date(2025, 8, 1, 0, 0, 0, 0, time.UTC)

	insert := func(content, status string, validFrom *time.Time, supersedesID *string) string {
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
			SupersedesID: supersedesID,
			Sources:      []memory.NewSource{{EventID: ev.ID, Role: memory.RoleEvidence}},
		})
		if err != nil {
			t.Fatalf("InsertMemory %q: %v", content, err)
		}
		return m.ID
	}

	query := "alpha beta gamma delta epsilon"
	oldContent, midContent, newContent := "alpha old", "alpha mid", "alpha new"
	noiseContents := []string{
		"alpha beta gamma delta epsilon noise one",
		"alpha beta gamma delta epsilon noise two",
		"alpha beta gamma delta epsilon noise three",
		"alpha beta gamma delta epsilon noise four",
	}
	noiseVectors := [][]float32{
		{0.99, 0.10, 0, 0},
		{0.98, 0.15, 0, 0},
		{0.97, 0.20, 0, 0},
		{0.96, 0.25, 0, 0},
	}
	for _, content := range []string{oldContent, midContent, newContent} {
		if err := fake.SetPassageVector(content, []float32{1, 0, 0, 0}); err != nil {
			t.Fatalf("SetPassageVector %q: %v", content, err)
		}
	}
	for i, content := range noiseContents {
		if err := fake.SetPassageVector(content, noiseVectors[i]); err != nil {
			t.Fatalf("SetPassageVector noise %d: %v", i, err)
		}
	}
	if err := fake.SetQueryVector(query, []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("SetQueryVector: %v", err)
	}

	m1ID := insert(oldContent, memory.StatusSuperseded, &jan, nil)
	m2ID := insert(midContent, memory.StatusSuperseded, &apr, &m1ID)
	m3ID := insert(newContent, memory.StatusActive, &jul, &m2ID)
	for _, content := range noiseContents {
		insert(content, memory.StatusActive, nil, nil)
	}

	limit := 4
	cases := []struct {
		name     string
		asOf     time.Time
		wantID   string
		forbidID []string
	}{
		{name: "before successor", asOf: feb, wantID: m1ID, forbidID: []string{m2ID, m3ID}},
		{name: "between successor windows", asOf: may, wantID: m2ID, forbidID: []string{m1ID, m3ID}},
		{name: "after final successor", asOf: aug, wantID: m3ID, forbidID: []string{m1ID, m2ID}},
	}
	for _, tc := range cases {
		at := tc.asOf
		res, err := store.Search(ctx, bankID, memory.SearchInput{Query: query, Limit: &limit, AsOf: &at})
		if err != nil {
			t.Fatalf("Search %s: %v", tc.name, err)
		}
		got := make(map[string]bool, len(res.Items))
		for _, item := range res.Items {
			got[item.ID] = true
		}
		if !got[tc.wantID] {
			t.Fatalf("%s items = %+v, want valid memory %q", tc.name, res.Items, tc.wantID)
		}
		for _, id := range tc.forbidID {
			if got[id] {
				t.Fatalf("%s items = %+v, leaked %q", tc.name, res.Items, id)
			}
		}
	}
}
