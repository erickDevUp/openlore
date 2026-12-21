package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/features/knowledge"
	"openlore/internal/features/tags"
)

var _ knowledge.Service = (*Store)(nil)

func (s *Store) AddDocument(ctx context.Context, bankID string, input knowledge.AddInput) (knowledge.AddResult, error) {
	fail := knowledge.AddResult{}
	if strings.TrimSpace(input.Source) == "" {
		return fail, fmt.Errorf("%w: source must be non-empty", knowledge.ErrInvalidInput)
	}
	if strings.TrimSpace(input.Content) == "" {
		return fail, fmt.Errorf("%w: content must be non-empty", knowledge.ErrInvalidInput)
	}
	if input.Title != nil && strings.TrimSpace(*input.Title) == "" {
		return fail, fmt.Errorf("%w: title must be non-empty when provided", knowledge.ErrInvalidInput)
	}
	for key, value := range input.Tags {
		if err := tags.ValidateKeyValue(key, value); err != nil {
			return fail, fmt.Errorf("%w: %w", knowledge.ErrInvalidInput, err)
		}
	}

	cfg, err := getBankConfig(ctx, s.db, bankID)
	if err != nil {
		return fail, err
	}
	active := cfg.ActiveEmbedding()

	chunks := knowledge.ChunkContent(input.Source, input.Content)
	var vectors [][]float32
	if active != nil {
		embedder, err := s.embedderFor(active)
		if err != nil {
			return fail, err
		}
		texts := make([]string, len(chunks))
		for i, chunk := range chunks {
			texts[i] = chunk.Text
		}
		vectors, err = embedInBatches(ctx, embedder, active, texts)
		if err != nil {
			return fail, err
		}
	}

	sum := sha256.Sum256([]byte(input.Content))
	shaHex := hex.EncodeToString(sum[:])

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fail, fmt.Errorf("sqlite: begin add document: %w", err)
	}
	defer rollbackTx(tx)
	if err := bankExists(ctx, tx, bankID); err != nil {
		return fail, err
	}

	var docID string
	var version int
	err = tx.QueryRowContext(ctx,
		`SELECT id, version FROM kb_documents WHERE bank_id = ? AND source = ?`, bankID, input.Source,
	).Scan(&docID, &version)
	if errors.Is(err, sql.ErrNoRows) {
		docID = newID()
		version = 1
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO kb_documents (id, bank_id, source, title, sha256, version, status, content)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			docID, bankID, input.Source, nullableString(input.Title), shaHex, version, knowledge.StatusActive, input.Content,
		); err != nil {
			return fail, fmt.Errorf("sqlite: insert kb document: %w", err)
		}
	} else if err != nil {
		return fail, fmt.Errorf("sqlite: find kb document by source: %w", err)
	} else {
		version++
		if _, err := tx.ExecContext(ctx, `
			UPDATE kb_documents
			SET title = ?, sha256 = ?, version = ?, status = ?, content = ?
			WHERE id = ? AND bank_id = ?`,
			nullableString(input.Title), shaHex, version, knowledge.StatusActive, input.Content, docID, bankID,
		); err != nil {
			return fail, fmt.Errorf("sqlite: update kb document %q: %w", docID, err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM embeddings
		WHERE owner_type = 'kb_chunk'
		  AND owner_id IN (SELECT id FROM kb_chunks WHERE document_id = ?)`, docID,
	); err != nil {
		return fail, fmt.Errorf("sqlite: delete old chunk embeddings: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM kb_chunks WHERE document_id = ?`, docID); err != nil {
		return fail, fmt.Errorf("sqlite: delete old kb chunks: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM record_tags WHERE bank_id = ? AND record_type = 'document' AND record_id = ?`,
		bankID, docID,
	); err != nil {
		return fail, fmt.Errorf("sqlite: delete old document tags: %w", err)
	}
	if len(input.Tags) > 0 {
		if err := setTagsTx(ctx, tx, bankID, tags.Document, docID, input.Tags); err != nil {
			return fail, err
		}
	}

	for i, chunk := range chunks {
		chunkID := newID()
		var heading any
		if chunk.HeadingPath != "" {
			heading = chunk.HeadingPath
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO kb_chunks (id, document_id, bank_id, ordinal, heading_path, text, n_tokens)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			chunkID, docID, bankID, i, heading, chunk.Text, chunk.NTokens,
		); err != nil {
			return fail, fmt.Errorf("sqlite: insert kb chunk %d: %w", i, err)
		}
		if active != nil {
			if err := insertEmbeddingTx(ctx, tx, "kb_chunk", chunkID, bankID, active.Model, active.Dim, vectors[i]); err != nil {
				return fail, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fail, fmt.Errorf("sqlite: commit add document: %w", err)
	}
	return knowledge.AddResult{DocumentID: docID, Chunks: len(chunks), Status: knowledge.StatusActive}, nil
}

func (s *Store) RemoveDocument(ctx context.Context, bankID string, input knowledge.RemoveInput) (knowledge.RemoveResult, error) {
	hasID := strings.TrimSpace(input.ID) != ""
	hasSource := strings.TrimSpace(input.Source) != ""
	if hasID == hasSource {
		return knowledge.RemoveResult{}, fmt.Errorf("%w: exactly one of id or source is required", knowledge.ErrInvalidInput)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return knowledge.RemoveResult{}, fmt.Errorf("sqlite: begin remove document: %w", err)
	}
	defer rollbackTx(tx)
	if err := bankExists(ctx, tx, bankID); err != nil {
		return knowledge.RemoveResult{}, err
	}

	var docID string
	if hasID {
		err = tx.QueryRowContext(ctx,
			`SELECT id FROM kb_documents WHERE id = ? AND bank_id = ?`, input.ID, bankID,
		).Scan(&docID)
	} else {
		err = tx.QueryRowContext(ctx,
			`SELECT id FROM kb_documents WHERE source = ? AND bank_id = ?`, input.Source, bankID,
		).Scan(&docID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return knowledge.RemoveResult{Removed: false}, nil
	}
	if err != nil {
		return knowledge.RemoveResult{}, fmt.Errorf("sqlite: find kb document to remove: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM record_tags WHERE bank_id = ? AND record_type = 'document' AND record_id = ?`,
		bankID, docID,
	); err != nil {
		return knowledge.RemoveResult{}, fmt.Errorf("sqlite: delete document tags: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM embeddings
		WHERE owner_type = 'kb_chunk'
		  AND owner_id IN (SELECT id FROM kb_chunks WHERE document_id = ?)`, docID,
	); err != nil {
		return knowledge.RemoveResult{}, fmt.Errorf("sqlite: delete chunk embeddings: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM kb_chunks WHERE document_id = ?`, docID); err != nil {
		return knowledge.RemoveResult{}, fmt.Errorf("sqlite: delete kb chunks: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM kb_documents WHERE id = ? AND bank_id = ?`, docID, bankID,
	); err != nil {
		return knowledge.RemoveResult{}, fmt.Errorf("sqlite: delete kb document %q: %w", docID, err)
	}
	if err := tx.Commit(); err != nil {
		return knowledge.RemoveResult{}, fmt.Errorf("sqlite: commit remove document: %w", err)
	}
	return knowledge.RemoveResult{Removed: true}, nil
}

type kbDetail struct {
	documentID  string
	source      string
	title       *string
	headingPath *string
	text        string
}

type kbScored struct {
	id     string
	detail kbDetail
	score  float64
}

func (s *Store) SearchKB(ctx context.Context, bankID string, input knowledge.SearchInput) (knowledge.SearchResult, error) {
	empty := knowledge.SearchResult{Items: []knowledge.SearchItem{}}
	bank, err := s.GetBank(ctx, bankID)
	if err != nil {
		return empty, err
	}
	limit := bank.Config.Retrieval.TopK
	if input.Limit != nil {
		if *input.Limit <= 0 {
			return empty, fmt.Errorf("%w: limit must be positive", knowledge.ErrInvalidInput)
		}
		limit = *input.Limit
	}
	keys := make([]string, 0, len(input.Tags))
	for key, value := range input.Tags {
		if err := tags.ValidateKeyValue(key, value); err != nil {
			return empty, fmt.Errorf("%w: %w", knowledge.ErrInvalidInput, err)
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if strings.TrimSpace(input.Query) == "" {
		return empty, nil
	}

	scores := make(map[string]float64)
	details := make(map[string]kbDetail)

	lexical, err := s.kbLexicalBranch(ctx, bankID, input.Query, keys, input.Tags)
	if err != nil {
		return empty, err
	}
	fuseKBRanks(lexical, scores, details)

	active := bank.Config.ActiveEmbedding()
	if active != nil {
		embedder, err := s.embedderFor(active)
		if err != nil {
			return empty, err
		}
		queryVec, err := embedder.EmbedQuery(ctx, input.Query)
		if err != nil {
			return empty, fmt.Errorf("embeddings: embed query: %w", err)
		}
		if err := featureembeddings.ValidateVector(queryVec, active.Dim); err != nil {
			return empty, fmt.Errorf("embeddings: query vector: %w", err)
		}
		semantic, err := s.kbSemanticBranch(ctx, bankID, active, queryVec, keys, input.Tags)
		if err != nil {
			return empty, err
		}
		fuseKBRanks(semantic, scores, details)
	}

	type rankedItem struct {
		id   string
		item knowledge.SearchItem
	}
	ranked := make([]rankedItem, 0, len(details))
	for id, detail := range details {
		ranked = append(ranked, rankedItem{
			id: id,
			item: knowledge.SearchItem{
				DocumentID:  detail.documentID,
				Source:      detail.source,
				Title:       detail.title,
				HeadingPath: detail.headingPath,
				Text:        detail.text,
				Score:       scores[id],
			},
		})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].item.Score != ranked[j].item.Score {
			return ranked[i].item.Score > ranked[j].item.Score
		}
		return ranked[i].id < ranked[j].id
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	items := make([]knowledge.SearchItem, len(ranked))
	for i, r := range ranked {
		items[i] = r.item
	}
	return knowledge.SearchResult{Items: items}, nil
}

func fuseKBRanks(scored []kbScored, scores map[string]float64, details map[string]kbDetail) {
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].id < scored[j].id
	})
	for i, entry := range scored {
		scores[entry.id] += 1.0 / (60.0 + float64(i+1))
		details[entry.id] = entry.detail
	}
}

func (s *Store) kbLexicalBranch(ctx context.Context, bankID, queryText string, keys []string, filter map[string]string) ([]kbScored, error) {
	matchQuery, ok := buildFTSQuery(queryText)
	if !ok {
		return []kbScored{}, nil
	}
	query := `
		SELECT c.id, c.document_id, d.source, d.title, c.heading_path, c.text, -bm25(kb_chunks_fts) AS score
		FROM kb_chunks_fts
		JOIN kb_chunks c ON c.rowid = kb_chunks_fts.rowid
		JOIN kb_documents d ON d.id = c.document_id AND d.bank_id = c.bank_id
		WHERE kb_chunks_fts MATCH ?
		  AND c.bank_id = ?
		  AND d.status = 'active'`
	args := []any{matchQuery, bankID}
	for _, key := range keys {
		query += `
		  AND EXISTS (
			SELECT 1 FROM record_tags t
			WHERE t.bank_id = d.bank_id AND t.record_type = 'document'
			  AND t.record_id = d.id AND t.key = ? AND t.value = ?
		  )`
		args = append(args, key, filter[key])
	}
	query += `
		ORDER BY score DESC, c.id ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: kb lexical search: %w", err)
	}
	defer rows.Close()
	out := make([]kbScored, 0)
	for rows.Next() {
		var entry kbScored
		var title, heading sql.NullString
		if err := rows.Scan(&entry.id, &entry.detail.documentID, &entry.detail.source, &title, &heading, &entry.detail.text, &entry.score); err != nil {
			return nil, fmt.Errorf("sqlite: scan kb lexical row: %w", err)
		}
		entry.detail.title = stringFromNull(title)
		entry.detail.headingPath = stringFromNull(heading)
		out = append(out, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate kb lexical rows: %w", err)
	}
	return out, nil
}

func (s *Store) kbSemanticBranch(ctx context.Context, bankID string, active *banks.EmbeddingConfig, queryVec []float32, keys []string, filter map[string]string) ([]kbScored, error) {
	query := `
		SELECT c.id, c.document_id, d.source, d.title, c.heading_path, c.text, e.vector
		FROM kb_chunks c
		JOIN kb_documents d ON d.id = c.document_id AND d.bank_id = c.bank_id
		JOIN embeddings e
		  ON e.owner_type = 'kb_chunk' AND e.owner_id = c.id
		 AND e.bank_id = c.bank_id AND e.model = ? AND e.dim = ?
		WHERE c.bank_id = ?
		  AND d.status = 'active'`
	args := []any{active.Model, active.Dim, bankID}
	for _, key := range keys {
		query += `
		  AND EXISTS (
			SELECT 1 FROM record_tags t
			WHERE t.bank_id = d.bank_id AND t.record_type = 'document'
			  AND t.record_id = d.id AND t.key = ? AND t.value = ?
		  )`
		args = append(args, key, filter[key])
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: kb semantic search: %w", err)
	}
	defer rows.Close()
	out := make([]kbScored, 0)
	for rows.Next() {
		var entry kbScored
		var title, heading sql.NullString
		var blob []byte
		if err := rows.Scan(&entry.id, &entry.detail.documentID, &entry.detail.source, &title, &heading, &entry.detail.text, &blob); err != nil {
			return nil, fmt.Errorf("sqlite: scan kb semantic row: %w", err)
		}
		entry.detail.title = stringFromNull(title)
		entry.detail.headingPath = stringFromNull(heading)
		vec, err := decodeVector(blob, active.Dim)
		if err != nil {
			return nil, fmt.Errorf("sqlite: kb chunk %q embedding: %w", entry.id, err)
		}
		entry.score = featureembeddings.Dot(queryVec, vec)
		out = append(out, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate kb semantic rows: %w", err)
	}
	return out, nil
}
