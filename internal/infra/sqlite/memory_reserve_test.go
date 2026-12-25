package sqlite

import (
	"context"
	"reflect"
	"testing"

	"openlore/internal/features/memory"
)

func TestBuildFTSQueries(t *testing.T) {
	orQuery, andQuery, ok := buildFTSQueries("¿Qué base de datos usa el proyecto Aurora?")
	if !ok {
		t.Fatal("buildFTSQueries ok = false")
	}
	wantOR := `"Qué" OR "base" OR "de" OR "datos" OR "usa" OR "el" OR "proyecto" OR "Aurora"`
	wantAND := `"Qué" AND "base" AND "de" AND "datos" AND "usa" AND "el" AND "proyecto" AND "Aurora"`
	if orQuery != wantOR || andQuery != wantAND {
		t.Fatalf("buildFTSQueries = %q / %q, want %q / %q", orQuery, andQuery, wantOR, wantAND)
	}
	if or, and, ok := buildFTSQueries("   ??? --- "); ok || or != "" || and != "" {
		t.Fatalf("no tokens = %q / %q / %t, want empty/false", or, and, ok)
	}
}

func reserveItems(specs ...string) []memory.SearchItem {
	items := make([]memory.SearchItem, len(specs))
	for i, content := range specs {
		items[i] = memory.SearchItem{ID: content, Kind: memory.RecordMemory, Content: content}
	}
	return items
}

func reserveContents(items []memory.SearchItem) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.Content
	}
	return out
}

func TestReserveFullMatches(t *testing.T) {
	general := reserveItems("a", "b", "c", "d", "e")
	full := reserveItems("d", "b")
	// First half reserved (floor(4/2)=2) full matches in general order; remainder
	// keeps general order; extra full matches stay in their general position.
	cases := []struct {
		name    string
		general []memory.SearchItem
		full    []memory.SearchItem
		limit   int
		want    []string
	}{
		{"more full than slots", general, full, 4, []string{"b", "d", "a", "c"}},
		{"extra full remains in remainder", general, full, 5, []string{"b", "d", "a", "c", "e"}},
		{"fewer full than slots", reserveItems("a", "b", "c", "d"), reserveItems("c"), 4, []string{"c", "a", "b", "d"}},
		{"zero full unchanged", general, nil, 4, []string{"a", "b", "c", "d"}},
		{"limit one unchanged", general, full, 1, []string{"a"}},
		{"limit three floor one slot", general, full, 3, []string{"b", "a", "c"}},
		{"full order follows general", reserveItems("a", "b", "c", "d"), reserveItems("d", "b"), 4, []string{"b", "d", "a", "c"}},
		{"dedupe keeps first occurrence", reserveItems("a", "b", "b", "c"), reserveItems("b"), 3, []string{"b", "a", "c"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := reserveFullMatches(tc.general, tc.full, tc.limit)
			if !reflect.DeepEqual(reserveContents(got), tc.want) {
				t.Fatalf("contents = %v, want %v", reserveContents(got), tc.want)
			}
		})
	}
	if got := reserveFullMatches(nil, full, 4); got == nil || len(got) != 0 {
		t.Fatalf("empty general = %#v, want non-nil empty", got)
	}
	if got := reserveFullMatches(general, full, 0); got == nil || len(got) != 0 {
		t.Fatalf("zero limit = %#v, want non-nil empty", got)
	}
}

func TestSearchLexicalReservesFullMatchesAndKeepsORDefault(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, _ := lexicalBank(t, store, ctx, "A")
	contents := []string{
		"alpha beta full one",
		"alpha beta full two",
		"alpha only one",
		"alpha only two",
		"alpha only three",
		"beta only one",
	}
	for _, content := range contents {
		if _, err := store.Remember(ctx, bankID, memory.RememberInput{Content: content, Kind: "fact"}); err != nil {
			t.Fatalf("Remember %q: %v", content, err)
		}
	}
	limit := 4
	res, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "alpha beta", Limit: &limit})
	if err != nil {
		t.Fatalf("SearchLexical: %v", err)
	}
	if len(res.Items) != 4 {
		t.Fatalf("items = %d, want 4", len(res.Items))
	}
	fullByContent := map[string]bool{
		"alpha beta full one": true,
		"alpha beta full two": true,
	}
	for i := 0; i < 2; i++ {
		if !fullByContent[res.Items[i].Content] {
			t.Fatalf("first half item %d = %q, want full match", i, res.Items[i].Content)
		}
	}
	seen := make(map[string]struct{}, len(res.Items))
	for _, item := range res.Items {
		if _, dup := seen[item.Content]; dup {
			t.Fatalf("duplicate item %q in %+v", item.Content, res.Items)
		}
		seen[item.Content] = struct{}{}
	}

	allLimit := 100
	all, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "alpha beta", Limit: &allLimit})
	if err != nil {
		t.Fatalf("SearchLexical all: %v", err)
	}
	if len(all.Items) != len(contents) {
		t.Fatalf("OR default items = %d, want all %d", len(all.Items), len(contents))
	}
	for _, content := range contents {
		found := false
		for _, item := range all.Items {
			if item.Content == content {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("OR default missing %q", content)
		}
	}

	// Hybrid path with active embedding model reserves the same full matches.
	db := openTestDB(t)
	migrateTestDB(t, db)
	fake := newFakeEmbedder(t, "fake-embedder", 4)
	hybridStore := NewStore(db, WithEmbedder(fake))
	hybridBank, err := hybridStore.EnsureBank(ctx, "H")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	if err := hybridStore.SetEmbeddingConfig(ctx, hybridBank, "fake-embedder", 4); err != nil {
		t.Fatalf("SetEmbeddingConfig: %v", err)
	}
	if err := fake.SetPassageVector("alpha beta hybrid full", []float32{0, 1, 0, 0}); err != nil {
		t.Fatalf("SetPassageVector full: %v", err)
	}
	if err := fake.SetPassageVector("alpha alpha alpha alpha alpha", []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("SetPassageVector partial: %v", err)
	}
	if err := fake.SetQueryVector("alpha beta", []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("SetQueryVector: %v", err)
	}
	for _, content := range []string{"alpha beta hybrid full", "alpha alpha alpha alpha alpha"} {
		if _, err := hybridStore.Remember(ctx, hybridBank, memory.RememberInput{Content: content, Kind: "fact"}); err != nil {
			t.Fatalf("hybrid Remember %q: %v", content, err)
		}
	}
	fullID := memoryIDForContent(t, hybridStore, ctx, hybridBank, "alpha beta hybrid full")
	partialID := memoryIDForContent(t, hybridStore, ctx, hybridBank, "alpha alpha alpha alpha alpha")
	one := 1
	noReserve, err := hybridStore.Search(ctx, hybridBank, memory.SearchInput{Query: "alpha beta", Limit: &one})
	if err != nil {
		t.Fatalf("hybrid limit 1: %v", err)
	}
	if len(noReserve.Items) != 1 {
		t.Fatalf("hybrid limit 1 items = %+v", noReserve.Items)
	}
	two := 2
	reserved, err := hybridStore.Search(ctx, hybridBank, memory.SearchInput{Query: "alpha beta", Limit: &two})
	if err != nil {
		t.Fatalf("hybrid limit 2: %v", err)
	}
	if len(reserved.Items) != 2 || reserved.Items[0].ID != fullID {
		t.Fatalf("hybrid limit 2 items = %+v, want full %s first", reserved.Items, fullID)
	}
	if noReserve.Items[0].ID == fullID {
		// The test data is only meaningful if the general ranking put the
		// partial first; otherwise reservation is still verified by limit 2.
		t.Logf("general ranking already had full item first; partial=%s", partialID)
	} else if reserved.Items[1].ID != partialID {
		t.Fatalf("hybrid remainder = %+v, want partial %s second", reserved.Items, partialID)
	}
}
