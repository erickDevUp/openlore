package sqlite

import (
	"context"
	"strings"
	"testing"

	"openlore/internal/features/knowledge"
	"openlore/internal/features/memory"
)

func TestBuildFTSQuery(t *testing.T) {
	got, ok := buildFTSQuery("¿Qué base de datos usa el proyecto Aurora?")
	if !ok {
		t.Fatal("buildFTSQuery(natural spanish) ok = false")
	}
	want := `"Qué" OR "base" OR "de" OR "datos" OR "usa" OR "el" OR "proyecto" OR "Aurora"`
	if got != want {
		t.Fatalf("buildFTSQuery(spanish) = %q, want %q", got, want)
	}
	if strings.ContainsAny(got, "?¿") {
		t.Fatalf("buildFTSQuery left punctuation in %q", got)
	}

	got, ok = buildFTSQuery("openlore index rebuild --all")
	if !ok || got != `"openlore" OR "index" OR "rebuild" OR "all"` {
		t.Fatalf("buildFTSQuery(dashes) = %q, %t", got, ok)
	}
	got, ok = buildFTSQuery("OPENLORE_LOG_LEVEL")
	if !ok || got != `"OPENLORE" OR "LOG" OR "LEVEL"` {
		t.Fatalf("buildFTSQuery(underscores) = %q, %t", got, ok)
	}
	got, ok = buildFTSQuery("café")
	if !ok || got != `"café"` {
		t.Fatalf("buildFTSQuery(accent) = %q, %t", got, ok)
	}
	if got, ok := buildFTSQuery("   ??? --- ¿¡! "); ok || got != "" {
		t.Fatalf("buildFTSQuery(no tokens) = %q, %t; want empty, false", got, ok)
	}
	if got, ok := buildFTSQuery(""); ok || got != "" {
		t.Fatalf("buildFTSQuery(empty) = %q, %t; want empty, false", got, ok)
	}
}

func TestSearchLexicalHandlesNaturalLanguageQueries(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, err := lexicalBank(t, store, ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "El proyecto Aurora usa PostgreSQL 16 como base de datos principal.",
		Kind:    "fact",
	}); err != nil {
		t.Fatalf("Remember m1: %v", err)
	}
	if _, err := store.Remember(ctx, bankID, memory.RememberInput{
		Content: "El proyecto Aurora usa Redis para la caché de sesiones.",
		Kind:    "fact",
	}); err != nil {
		t.Fatalf("Remember m2: %v", err)
	}
	wantID := memoryIDForContent(t, store, ctx, bankID, "El proyecto Aurora usa PostgreSQL 16 como base de datos principal.")
	query := "¿Qué base de datos usa el proyecto Aurora?"
	for name, search := range map[string]func() (memory.SearchResult, error){
		"SearchLexical": func() (memory.SearchResult, error) {
			return store.SearchLexical(ctx, bankID, memory.SearchInput{Query: query})
		},
		"Search": func() (memory.SearchResult, error) {
			return store.Search(ctx, bankID, memory.SearchInput{Query: query})
		},
	} {
		res, err := search()
		if err != nil {
			t.Fatalf("%s natural query: %v", name, err)
		}
		if len(res.Items) == 0 {
			t.Fatalf("%s natural query returned no items", name)
		}
		if res.Items[0].ID != wantID {
			t.Fatalf("%s top item = %q, want %q (items=%+v)", name, res.Items[0].ID, wantID, res.Items)
		}
	}
	punctuationOnly, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: "??? ---"})
	if err != nil {
		t.Fatalf("SearchLexical punctuation-only: %v", err)
	}
	if punctuationOnly.Items == nil || len(punctuationOnly.Items) != 0 {
		t.Fatalf("SearchLexical punctuation-only items = %#v, want non-nil empty", punctuationOnly.Items)
	}
	operators, err := store.SearchLexical(ctx, bankID, memory.SearchInput{Query: `Aurora OR "base" NOT`})
	if err != nil {
		t.Fatalf("SearchLexical literal operators: %v", err)
	}
	if len(operators.Items) == 0 {
		t.Fatal("SearchLexical literal operators returned no items")
	}
}

func TestSearchKBHandlesNaturalLanguageQueries(t *testing.T) {
	store, _ := setupStore(t)
	ctx := context.Background()
	bankID, err := lexicalBank(t, store, ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	title := "Deploy"
	if _, err := store.AddDocument(ctx, bankID, knowledge.AddInput{
		Source: "docs/deploy.md",
		Title:  &title,
		Content: "# Deploy\n## Production\nTag the commit, run the migration job, then promote the canary.\n" +
			"## Staging\nUse the staging cluster for integration tests.",
	}); err != nil {
		t.Fatalf("AddDocument: %v", err)
	}
	res, err := store.SearchKB(ctx, bankID, knowledge.SearchInput{Query: "How do we promote the canary?"})
	if err != nil {
		t.Fatalf("SearchKB natural query: %v", err)
	}
	if len(res.Items) == 0 {
		t.Fatal("SearchKB natural query returned no items")
	}
	if res.Items[0].HeadingPath == nil || *res.Items[0].HeadingPath != "Deploy > Production" {
		t.Fatalf("SearchKB top heading = %v, want Deploy > Production (items=%+v)", res.Items[0].HeadingPath, res.Items)
	}
	if !strings.Contains(res.Items[0].Text, "canary") {
		t.Fatalf("SearchKB top text = %q, want canary chunk", res.Items[0].Text)
	}
	punctuationOnly, err := store.SearchKB(ctx, bankID, knowledge.SearchInput{Query: "¿...?"})
	if err != nil {
		t.Fatalf("SearchKB punctuation-only: %v", err)
	}
	if punctuationOnly.Items == nil || len(punctuationOnly.Items) != 0 {
		t.Fatalf("SearchKB punctuation-only items = %#v, want non-nil empty", punctuationOnly.Items)
	}
}
