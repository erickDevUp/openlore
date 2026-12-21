package sqlite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"testing"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/features/knowledge"
	"openlore/internal/features/tags"
)

func TestKBAddSearchReimportAndRemoveLexicalOnly(t *testing.T) {
	store, db := setupStore(t)
	ctx := context.Background()
	bankA, _ := lexicalBank(t, store, ctx, "A")
	bankB, _ := lexicalBank(t, store, ctx, "B")

	content := "Preamble.\n\n# Uno\nsection one\n## Sub\nsection two\n"
	title := "Guide"
	res, err := store.AddDocument(ctx, bankA, knowledge.AddInput{
		Source:  "docs/guide.md",
		Title:   &title,
		Content: content,
		Tags:    map[string]string{"project": "openlore", "lang": "es"},
	})
	if err != nil {
		t.Fatalf("AddDocument: %v", err)
	}
	if res.Status != "active" || res.Chunks != 3 || res.DocumentID == "" {
		t.Fatalf("AddDocument result = %+v, want active/3 chunks", res)
	}

	var sha, status, storedContent string
	var version int
	var storedTitle *string
	if err := db.QueryRow(`SELECT sha256, version, status, content, title FROM kb_documents WHERE id = ?`, res.DocumentID).
		Scan(&sha, &version, &status, &storedContent, &storedTitle); err != nil {
		t.Fatalf("read kb document: %v", err)
	}
	sum := sha256.Sum256([]byte(content))
	if sha != hex.EncodeToString(sum[:]) {
		t.Fatalf("sha256 = %q, want %q", sha, hex.EncodeToString(sum[:]))
	}
	if version != 1 || status != "active" || storedContent != content || storedTitle == nil || *storedTitle != "Guide" {
		t.Fatalf("stored document = version %d status %q title %v", version, status, storedTitle)
	}

	var chunkCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM kb_chunks WHERE document_id = ? AND bank_id = ?`, res.DocumentID, bankA).Scan(&chunkCount); err != nil {
		t.Fatalf("count chunks: %v", err)
	}
	if chunkCount != 3 {
		t.Fatalf("chunks = %d, want 3", chunkCount)
	}
	rows, err := db.Query(`SELECT ordinal, heading_path, text, n_tokens FROM kb_chunks WHERE document_id = ? ORDER BY ordinal`, res.DocumentID)
	if err != nil {
		t.Fatalf("query chunks: %v", err)
	}
	type chunkRow struct {
		ordinal     int
		headingPath *string
		text        string
		nTokens     int
	}
	var gotChunks []chunkRow
	for rows.Next() {
		var c chunkRow
		var heading *string
		if err := rows.Scan(&c.ordinal, &heading, &c.text, &c.nTokens); err != nil {
			t.Fatalf("scan chunk: %v", err)
		}
		c.headingPath = heading
		gotChunks = append(gotChunks, c)
	}
	rows.Close()
	if len(gotChunks) != 3 {
		t.Fatalf("scanned chunks = %+v", gotChunks)
	}
	if gotChunks[0].headingPath != nil || gotChunks[0].text != "Preamble." || gotChunks[0].nTokens != 3 {
		t.Fatalf("chunk 0 = %+v", gotChunks[0])
	}
	if gotChunks[1].headingPath == nil || *gotChunks[1].headingPath != "Uno" || gotChunks[1].text != "section one" {
		t.Fatalf("chunk 1 = %+v", gotChunks[1])
	}
	if gotChunks[2].headingPath == nil || *gotChunks[2].headingPath != "Uno > Sub" || gotChunks[2].text != "section two" {
		t.Fatalf("chunk 2 = %+v", gotChunks[2])
	}

	docTags, err := store.GetTags(ctx, bankA, tags.Document, res.DocumentID)
	if err != nil {
		t.Fatalf("GetTags document: %v", err)
	}
	if docTags["project"] != "openlore" || docTags["lang"] != "es" {
		t.Fatalf("document tags = %v", docTags)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE bank_id = ?`, bankA); n != 0 {
		t.Fatalf("lexical-only embeddings = %d, want 0", n)
	}

	// Lexical-only search uses single-branch RRF.
	search, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "section"})
	if err != nil {
		t.Fatalf("SearchKB: %v", err)
	}
	if len(search.Items) != 2 {
		t.Fatalf("SearchKB items = %+v, want 2", search.Items)
	}
	if search.Items[0].Text != "section one" || search.Items[1].Text != "section two" {
		t.Fatalf("SearchKB order = %+v", search.Items)
	}
	if math.Abs(search.Items[0].Score-1.0/61.0) > 1e-12 || math.Abs(search.Items[1].Score-1.0/62.0) > 1e-12 {
		t.Fatalf("lexical RRF scores = %v, %v", search.Items[0].Score, search.Items[1].Score)
	}
	if search.Items[0].DocumentID != res.DocumentID || search.Items[0].Source != "docs/guide.md" ||
		search.Items[0].Title == nil || *search.Items[0].Title != "Guide" ||
		search.Items[0].HeadingPath == nil || *search.Items[0].HeadingPath != "Uno" {
		t.Fatalf("SearchKB item fields = %+v", search.Items[0])
	}

	// Tag filters apply to the document record.
	filtered, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "section", Tags: map[string]string{"project": "other"}})
	if err != nil {
		t.Fatalf("SearchKB filtered: %v", err)
	}
	if len(filtered.Items) != 0 {
		t.Fatalf("filtered items = %+v, want 0", filtered.Items)
	}
	matched, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "section", Tags: map[string]string{"project": "openlore"}})
	if err != nil {
		t.Fatalf("SearchKB tag matched: %v", err)
	}
	if len(matched.Items) != 2 {
		t.Fatalf("tag matched items = %d, want 2", len(matched.Items))
	}

	// Limit, validation, empty query and bank isolation.
	limit := 1
	limited, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "section", Limit: &limit})
	if err != nil {
		t.Fatalf("SearchKB limit 1: %v", err)
	}
	if len(limited.Items) != 1 || limited.Items[0].Text != "section one" {
		t.Fatalf("limited items = %+v", limited.Items)
	}
	zero := 0
	if _, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "section", Limit: &zero}); !errors.Is(err, knowledge.ErrInvalidInput) {
		t.Fatalf("limit 0 error = %v, want knowledge.ErrInvalidInput", err)
	}
	if _, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "section", Tags: map[string]string{"": "x"}}); !errors.Is(err, knowledge.ErrInvalidInput) {
		t.Fatalf("bad tag error = %v, want knowledge.ErrInvalidInput", err)
	}
	empty, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "   "})
	if err != nil || empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("empty query result = %+v, %v", empty, err)
	}
	otherBank, err := store.SearchKB(ctx, bankB, knowledge.SearchInput{Query: "section"})
	if err != nil || len(otherBank.Items) != 0 {
		t.Fatalf("bank B search = %+v, %v", otherBank, err)
	}
	if _, err := store.SearchKB(ctx, "missing", knowledge.SearchInput{Query: "section"}); !errors.Is(err, banks.ErrNotFound) {
		t.Fatalf("missing bank search error = %v, want banks.ErrNotFound", err)
	}

	// Reimport same source: stable id, version bump, chunks/tags replaced.
	reimport, err := store.AddDocument(ctx, bankA, knowledge.AddInput{
		Source:  "docs/guide.md",
		Content: "# Nuevo\ncontenido nuevo\n",
		Tags:    map[string]string{"project": "openlore"},
	})
	if err != nil {
		t.Fatalf("AddDocument reimport: %v", err)
	}
	if reimport.DocumentID != res.DocumentID || reimport.Chunks != 1 {
		t.Fatalf("reimport result = %+v, want same id and 1 chunk", reimport)
	}
	if err := db.QueryRow(`SELECT version FROM kb_documents WHERE id = ?`, res.DocumentID).Scan(&version); err != nil {
		t.Fatalf("read version: %v", err)
	}
	if version != 2 {
		t.Fatalf("version after reimport = %d, want 2", version)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM kb_chunks WHERE document_id = ?`, res.DocumentID); n != 1 {
		t.Fatalf("chunks after reimport = %d, want 1", n)
	}
	docTags, _ = store.GetTags(ctx, bankA, tags.Document, res.DocumentID)
	if len(docTags) != 1 || docTags["project"] != "openlore" {
		t.Fatalf("tags after reimport = %v", docTags)
	}
	oldSearch, _ := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "section"})
	if len(oldSearch.Items) != 0 {
		t.Fatalf("old chunk still searchable after reimport: %+v", oldSearch.Items)
	}
	newSearch, _ := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "nuevo"})
	if len(newSearch.Items) != 1 || newSearch.Items[0].HeadingPath == nil || *newSearch.Items[0].HeadingPath != "Nuevo" {
		t.Fatalf("new search = %+v", newSearch.Items)
	}

	// Remove validation and behavior.
	if _, err := store.RemoveDocument(ctx, bankA, knowledge.RemoveInput{}); !errors.Is(err, knowledge.ErrInvalidInput) {
		t.Fatalf("remove empty error = %v, want knowledge.ErrInvalidInput", err)
	}
	if _, err := store.RemoveDocument(ctx, bankA, knowledge.RemoveInput{ID: res.DocumentID, Source: "docs/guide.md"}); !errors.Is(err, knowledge.ErrInvalidInput) {
		t.Fatalf("remove both error = %v, want knowledge.ErrInvalidInput", err)
	}
	if _, err := store.RemoveDocument(ctx, "missing", knowledge.RemoveInput{ID: res.DocumentID}); !errors.Is(err, banks.ErrNotFound) {
		t.Fatalf("remove missing bank error = %v, want banks.ErrNotFound", err)
	}
	gone, err := store.RemoveDocument(ctx, bankA, knowledge.RemoveInput{Source: "absent.md"})
	if err != nil || gone.Removed {
		t.Fatalf("remove absent = %+v, %v, want removed false", gone, err)
	}
	crossBank, err := store.RemoveDocument(ctx, bankB, knowledge.RemoveInput{ID: res.DocumentID})
	if err != nil || crossBank.Removed {
		t.Fatalf("remove cross bank = %+v, %v, want removed false", crossBank, err)
	}
	removed, err := store.RemoveDocument(ctx, bankA, knowledge.RemoveInput{Source: "docs/guide.md"})
	if err != nil || !removed.Removed {
		t.Fatalf("remove by source = %+v, %v", removed, err)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM kb_documents WHERE id = ?`, res.DocumentID); n != 0 {
		t.Fatalf("documents after remove = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM kb_chunks WHERE document_id = ?`, res.DocumentID); n != 0 {
		t.Fatalf("chunks after remove = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM record_tags WHERE record_type = 'document' AND record_id = ?`, res.DocumentID); n != 0 {
		t.Fatalf("document tags after remove = %d, want 0", n)
	}
	var ftsMatches int
	if err := db.QueryRow(`SELECT COUNT(*) FROM kb_chunks_fts WHERE kb_chunks_fts MATCH 'nuevo'`).Scan(&ftsMatches); err != nil {
		t.Fatalf("kb_chunks_fts after remove: %v", err)
	}
	if ftsMatches != 0 {
		t.Fatalf("kb_chunks_fts matches after remove = %d, want 0", ftsMatches)
	}
	again, err := store.RemoveDocument(ctx, bankA, knowledge.RemoveInput{Source: "docs/guide.md"})
	if err != nil || again.Removed {
		t.Fatalf("second remove = %+v, %v, want removed false", again, err)
	}

	// Remove by id.
	doc2, err := store.AddDocument(ctx, bankA, knowledge.AddInput{Source: "other.txt", Content: "plain paragraph"})
	if err != nil {
		t.Fatalf("AddDocument doc2: %v", err)
	}
	removed, err = store.RemoveDocument(ctx, bankA, knowledge.RemoveInput{ID: doc2.DocumentID})
	if err != nil || !removed.Removed {
		t.Fatalf("remove by id = %+v, %v", removed, err)
	}
}

func TestKBEmbeddingsHybridSearchReindexAndRemove(t *testing.T) {
	db := openTestDB(t)
	migrateTestDB(t, db)
	ctx := context.Background()
	fake := newFakeEmbedder(t, "fake-embedder", 4)
	store := NewStore(db, WithEmbedder(fake))
	bankA, err := lexicalBank(t, store, ctx, "A")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	if err := store.SetEmbeddingConfig(ctx, bankA, "fake-embedder", 4); err != nil {
		t.Fatalf("SetEmbeddingConfig: %v", err)
	}
	if err := fake.SetPassageVector("semantic alpha text", []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("SetPassageVector alpha: %v", err)
	}
	if err := fake.SetPassageVector("lexical beta text", []float32{0, 1, 0, 0}); err != nil {
		t.Fatalf("SetPassageVector beta: %v", err)
	}
	title := "Doc"
	res, err := store.AddDocument(ctx, bankA, knowledge.AddInput{
		Source:  "doc.md",
		Title:   &title,
		Content: "# Alpha\nsemantic alpha text\n# Beta\nlexical beta text",
		Tags:    map[string]string{"topic": "x"},
	})
	if err != nil {
		t.Fatalf("AddDocument: %v", err)
	}
	if res.Chunks != 2 {
		t.Fatalf("AddDocument chunks = %d, want 2", res.Chunks)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE bank_id = ? AND owner_type = 'kb_chunk' AND model = 'fake-embedder' AND dim = 4`, bankA); n != 2 {
		t.Fatalf("chunk embeddings = %d, want 2", n)
	}
	rows, err := db.Query(`SELECT c.text, e.vector FROM embeddings e JOIN kb_chunks c ON c.id = e.owner_id WHERE e.bank_id = ? AND e.owner_type = 'kb_chunk' ORDER BY c.ordinal`, bankA)
	if err != nil {
		t.Fatalf("query chunk embeddings: %v", err)
	}
	var texts []string
	var vectors [][]float32
	for rows.Next() {
		var text string
		var blob []byte
		if err := rows.Scan(&text, &blob); err != nil {
			t.Fatalf("scan embedding: %v", err)
		}
		vec, err := decodeVector(blob, 4)
		if err != nil {
			t.Fatalf("decode embedding: %v", err)
		}
		texts = append(texts, text)
		vectors = append(vectors, vec)
	}
	rows.Close()
	if len(texts) != 2 || texts[0] != "semantic alpha text" || texts[1] != "lexical beta text" {
		t.Fatalf("embedded chunk texts = %v", texts)
	}
	if math.Abs(float64(vectors[0][0]-1)) > 1e-6 || math.Abs(float64(vectors[1][1]-1)) > 1e-6 {
		t.Fatalf("embedded vectors = %v", vectors)
	}

	// Semantic-only branch with RRF rank scores.
	if err := fake.SetQueryVector("consulta", []float32{1, 0, 0, 0}); err != nil {
		t.Fatalf("SetQueryVector consulta: %v", err)
	}
	semantic, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "consulta"})
	if err != nil {
		t.Fatalf("SearchKB semantic: %v", err)
	}
	if len(semantic.Items) != 2 {
		t.Fatalf("semantic items = %+v, want 2", semantic.Items)
	}
	if semantic.Items[0].Text != "semantic alpha text" || semantic.Items[1].Text != "lexical beta text" {
		t.Fatalf("semantic order = %+v", semantic.Items)
	}
	if math.Abs(semantic.Items[0].Score-1.0/61.0) > 1e-12 || math.Abs(semantic.Items[1].Score-1.0/62.0) > 1e-12 {
		t.Fatalf("semantic scores = %v, %v", semantic.Items[0].Score, semantic.Items[1].Score)
	}
	if semantic.Items[0].HeadingPath == nil || *semantic.Items[0].HeadingPath != "Alpha" {
		t.Fatalf("semantic heading_path = %v", semantic.Items[0].HeadingPath)
	}

	// Tags filter both branches.
	noMatch, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "consulta", Tags: map[string]string{"topic": "other"}})
	if err != nil || len(noMatch.Items) != 0 {
		t.Fatalf("semantic tag mismatch = %+v, %v", noMatch, err)
	}
	tagMatch, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "consulta", Tags: map[string]string{"topic": "x"}})
	if err != nil || len(tagMatch.Items) != 2 {
		t.Fatalf("semantic tag match = %+v, %v", tagMatch, err)
	}

	// Hybrid RRF: lexical ranks alpha first, semantic ranks beta first.
	if err := fake.SetQueryVector("alpha", []float32{0, 1, 0, 0}); err != nil {
		t.Fatalf("SetQueryVector alpha: %v", err)
	}
	hybrid, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "alpha"})
	if err != nil {
		t.Fatalf("SearchKB hybrid: %v", err)
	}
	if len(hybrid.Items) != 2 {
		t.Fatalf("hybrid items = %+v, want 2", hybrid.Items)
	}
	if hybrid.Items[0].Text != "semantic alpha text" || hybrid.Items[1].Text != "lexical beta text" {
		t.Fatalf("hybrid order = %+v", hybrid.Items)
	}
	wantAlpha := 1.0/61.0 + 1.0/62.0
	if math.Abs(hybrid.Items[0].Score-wantAlpha) > 1e-12 || math.Abs(hybrid.Items[1].Score-1.0/61.0) > 1e-12 {
		t.Fatalf("hybrid scores = %v, %v, want %v, %v", hybrid.Items[0].Score, hybrid.Items[1].Score, wantAlpha, 1.0/61.0)
	}
	one := 1
	limited, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "alpha", Limit: &one})
	if err != nil || len(limited.Items) != 1 || limited.Items[0].Text != "semantic alpha text" {
		t.Fatalf("hybrid limit 1 = %+v, %v", limited, err)
	}

	// Reimport replaces chunks and embeddings.
	if err := fake.SetPassageVector("gamma text", []float32{0, 0, 1, 0}); err != nil {
		t.Fatalf("SetPassageVector gamma: %v", err)
	}
	res2, err := store.AddDocument(ctx, bankA, knowledge.AddInput{
		Source:  "doc.md",
		Content: "# Gamma\ngamma text",
		Tags:    map[string]string{"topic": "x"},
	})
	if err != nil {
		t.Fatalf("reimport document: %v", err)
	}
	if res2.DocumentID != res.DocumentID || res2.Chunks != 1 {
		t.Fatalf("reimport result = %+v", res2)
	}
	var version int
	if err := db.QueryRow(`SELECT version FROM kb_documents WHERE id = ?`, res.DocumentID).Scan(&version); err != nil {
		t.Fatalf("read version: %v", err)
	}
	if version != 2 {
		t.Fatalf("version = %d, want 2", version)
	}
	var newChunkID string
	var newBlob []byte
	if err := db.QueryRow(`
		SELECT c.id, e.vector FROM kb_chunks c
		JOIN embeddings e ON e.owner_type = 'kb_chunk' AND e.owner_id = c.id
		WHERE c.document_id = ? AND e.model = 'fake-embedder' AND e.dim = 4`, res.DocumentID).Scan(&newChunkID, &newBlob); err != nil {
		t.Fatalf("read new chunk embedding: %v", err)
	}
	newVec, err := decodeVector(newBlob, 4)
	if err != nil {
		t.Fatalf("decode new vector: %v", err)
	}
	if math.Abs(float64(newVec[2]-1)) > 1e-6 {
		t.Fatalf("new embedding = %v, want gamma vector", newVec)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM kb_chunks WHERE document_id = ?`, res.DocumentID); n != 1 {
		t.Fatalf("chunks after reimport = %d, want 1", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE bank_id = ? AND owner_type = 'kb_chunk'`, bankA); n != 1 {
		t.Fatalf("embeddings after reimport = %d, want 1", n)
	}
	if err := fake.SetQueryVector("buscargamma", []float32{0, 0, 1, 0}); err != nil {
		t.Fatalf("SetQueryVector gamma: %v", err)
	}
	gamma, err := store.SearchKB(ctx, bankA, knowledge.SearchInput{Query: "buscargamma"})
	if err != nil || len(gamma.Items) != 1 || gamma.Items[0].Text != "gamma text" ||
		gamma.Items[0].HeadingPath == nil || *gamma.Items[0].HeadingPath != "Gamma" {
		t.Fatalf("gamma search = %+v, %v", gamma, err)
	}

	// Embedder errors: no embedder and model mismatch.
	if _, err := NewStore(db).SearchKB(ctx, bankA, knowledge.SearchInput{Query: "gamma"}); !errors.Is(err, featureembeddings.ErrNotConfigured) {
		t.Fatalf("search without embedder error = %v, want ErrNotConfigured", err)
	}
	if _, err := NewStore(db, WithEmbedder(newFakeEmbedder(t, "other-model", 4))).SearchKB(ctx, bankA, knowledge.SearchInput{Query: "gamma"}); !errors.Is(err, featureembeddings.ErrModelMismatch) {
		t.Fatalf("search mismatched embedder error = %v, want ErrModelMismatch", err)
	}
	if _, err := NewStore(db).AddDocument(ctx, bankA, knowledge.AddInput{Source: "x.md", Content: "# X\nbody"}); !errors.Is(err, featureembeddings.ErrNotConfigured) {
		t.Fatalf("add without embedder error = %v, want ErrNotConfigured", err)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM kb_documents WHERE bank_id = ?`, bankA); n != 1 {
		t.Fatalf("documents after failed add = %d, want 1", n)
	}

	// Remove cascades chunks, embeddings, tags and FTS.
	removed, err := store.RemoveDocument(ctx, bankA, knowledge.RemoveInput{ID: res.DocumentID})
	if err != nil || !removed.Removed {
		t.Fatalf("remove = %+v, %v", removed, err)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM embeddings WHERE bank_id = ?`, bankA); n != 0 {
		t.Fatalf("embeddings after remove = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM kb_chunks WHERE bank_id = ?`, bankA); n != 0 {
		t.Fatalf("chunks after remove = %d, want 0", n)
	}
	if n := countRows(t, store, ctx, `SELECT COUNT(*) FROM record_tags WHERE bank_id = ? AND record_type = 'document'`, bankA); n != 0 {
		t.Fatalf("document tags after remove = %d, want 0", n)
	}
}
