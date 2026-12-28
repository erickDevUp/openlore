package sqlite

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
)

var _ featureembeddings.Reindexer = (*Store)(nil)

const embeddingBatchSize = 16

func encodeVector(v []float32) []byte {
	out := make([]byte, len(v)*4)
	for i, x := range v {
		binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(x))
	}
	return out
}

func decodeVector(blob []byte, dim int) ([]float32, error) {
	if dim <= 0 || len(blob) != dim*4 {
		return nil, fmt.Errorf("%w: vector blob length %d for dim %d", featureembeddings.ErrInvalidVector, len(blob), dim)
	}
	out := make([]float32, dim)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:]))
	}
	if err := featureembeddings.ValidateVector(out, dim); err != nil {
		return nil, err
	}
	return out, nil
}

func getBankConfig(ctx context.Context, q dbtx, bankID string) (banks.Config, error) {
	var raw string
	err := q.QueryRowContext(ctx, `SELECT config_json FROM banks WHERE id = ?`, bankID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return banks.Config{}, fmt.Errorf("%w: %q", banks.ErrNotFound, bankID)
	}
	if err != nil {
		return banks.Config{}, fmt.Errorf("sqlite: read bank %q config: %w", bankID, err)
	}
	cfg, err := banks.ParseConfig(raw)
	if err != nil {
		return banks.Config{}, fmt.Errorf("sqlite: bank %q: %w", bankID, err)
	}
	return cfg, nil
}

func (s *Store) embedderFor(active *banks.EmbeddingConfig) (featureembeddings.Embedder, error) {
	if active == nil {
		return nil, fmt.Errorf("%w: bank has no active embedding model", featureembeddings.ErrNotConfigured)
	}
	if s.embedder == nil {
		return nil, fmt.Errorf("%w: model %q dim %d", featureembeddings.ErrNotConfigured, active.Model, active.Dim)
	}
	if s.embedder.Model() != active.Model || s.embedder.Dim() != active.Dim {
		return nil, fmt.Errorf("%w: bank requires %q/%d, embedder is %q/%d",
			featureembeddings.ErrModelMismatch, active.Model, active.Dim, s.embedder.Model(), s.embedder.Dim())
	}
	return s.embedder, nil
}

func embedInBatches(ctx context.Context, embedder featureembeddings.Embedder, active *banks.EmbeddingConfig, texts []string) ([][]float32, error) {
	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += embeddingBatchSize {
		end := start + embeddingBatchSize
		if end > len(texts) {
			end = len(texts)
		}
		batch, err := embedder.EmbedPassages(ctx, texts[start:end])
		if err != nil {
			return nil, fmt.Errorf("embeddings: embed batch: %w", err)
		}
		if len(batch) != end-start {
			return nil, fmt.Errorf("%w: embedder returned %d vectors for %d texts",
				featureembeddings.ErrInvalidVector, len(batch), end-start)
		}
		for i, vec := range batch {
			if err := featureembeddings.ValidateVector(vec, active.Dim); err != nil {
				return nil, fmt.Errorf("embeddings: vector %d: %w", start+i, err)
			}
			out = append(out, vec)
		}
	}
	return out, nil
}

func insertEmbeddingTx(ctx context.Context, q dbtx, ownerType, ownerID, bankID, model string, dim int, vector []float32) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO embeddings (owner_type, owner_id, bank_id, model, dim, vector)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (owner_type, owner_id, model) DO UPDATE SET
			bank_id = excluded.bank_id,
			dim = excluded.dim,
			vector = excluded.vector`,
		ownerType, ownerID, bankID, model, dim, encodeVector(vector))
	if err != nil {
		return fmt.Errorf("sqlite: insert %s embedding %q: %w", ownerType, ownerID, err)
	}
	return nil
}

// embedMemoryTx embeds an active or superseded memory when its bank has an
// active embedding model. Superseded memories stay searchable via as_of until
// their successor is effective, so they need vectors too. Without an active
// model it is a no-op. Existing banks with superseded memories need a reindex
// (`ReindexBank` / `bank set-embedding`) to backfill their vectors.
func (s *Store) embedMemoryTx(ctx context.Context, q dbtx, bankID, memoryID, content string) error {
	cfg, err := getBankConfig(ctx, q, bankID)
	if err != nil {
		return err
	}
	active := cfg.ActiveEmbedding()
	if active == nil {
		return nil
	}
	embedder, err := s.embedderFor(active)
	if err != nil {
		return err
	}
	vectors, err := embedInBatches(ctx, embedder, active, []string{content})
	if err != nil {
		return err
	}
	return insertEmbeddingTx(ctx, q, "memory", memoryID, bankID, active.Model, active.Dim, vectors[0])
}

type embeddingTarget struct {
	ownerType string
	id        string
	text      string
}

func (s *Store) ReindexBank(ctx context.Context, bankID string) (featureembeddings.ReindexResult, error) {
	var result featureembeddings.ReindexResult
	cfg, err := getBankConfig(ctx, s.db, bankID)
	if err != nil {
		return result, err
	}
	active := cfg.ActiveEmbedding()
	if active == nil {
		return result, fmt.Errorf("%w: bank %q has no active embedding model", featureembeddings.ErrNotConfigured, bankID)
	}
	embedder, err := s.embedderFor(active)
	if err != nil {
		return result, err
	}

	memories, err := s.embeddingTargets(ctx, bankID, `
		SELECT id, content FROM memories
		WHERE bank_id = ? AND status IN ('active', 'superseded')
		ORDER BY id`, "memory")
	if err != nil {
		return result, err
	}
	chunks, err := s.embeddingTargets(ctx, bankID, `
		SELECT id, text FROM kb_chunks
		WHERE bank_id = ?
		ORDER BY id`, "kb_chunk")
	if err != nil {
		return result, err
	}

	targets := make([]embeddingTarget, 0, len(memories)+len(chunks))
	targets = append(targets, memories...)
	targets = append(targets, chunks...)
	texts := make([]string, len(targets))
	for i, target := range targets {
		texts[i] = target.text
	}
	vectors, err := embedInBatches(ctx, embedder, active, texts)
	if err != nil {
		return result, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, fmt.Errorf("sqlite: begin reindex bank %q: %w", bankID, err)
	}
	defer rollbackTx(tx)

	if _, err := tx.ExecContext(ctx, `DELETE FROM embeddings WHERE bank_id = ?`, bankID); err != nil {
		return result, fmt.Errorf("sqlite: delete bank %q embeddings: %w", bankID, err)
	}
	for i, target := range targets {
		if err := insertEmbeddingTx(ctx, tx, target.ownerType, target.id, bankID, active.Model, active.Dim, vectors[i]); err != nil {
			return result, err
		}
		if target.ownerType == "memory" {
			result.Memories++
		} else {
			result.Chunks++
		}
	}
	if err := tx.Commit(); err != nil {
		return featureembeddings.ReindexResult{}, fmt.Errorf("sqlite: commit reindex bank %q: %w", bankID, err)
	}
	return result, nil
}

func (s *Store) embeddingTargets(ctx context.Context, bankID, query, ownerType string) ([]embeddingTarget, error) {
	rows, err := s.db.QueryContext(ctx, query, bankID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list %s embeddings: %w", ownerType, err)
	}
	defer rows.Close()
	targets := make([]embeddingTarget, 0)
	for rows.Next() {
		var target embeddingTarget
		target.ownerType = ownerType
		if err := rows.Scan(&target.id, &target.text); err != nil {
			return nil, fmt.Errorf("sqlite: scan %s embedding target: %w", ownerType, err)
		}
		targets = append(targets, target)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate %s embedding targets: %w", ownerType, err)
	}
	return targets, nil
}

// memoryEmbeddingVector returns the stored active-model vector of an active
// memory, if present.
func (s *Store) memoryEmbeddingVector(ctx context.Context, bankID, memoryID, model string, dim int) ([]float32, bool, error) {
	var blob []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT e.vector FROM embeddings e
		JOIN memories m ON m.id = e.owner_id AND m.bank_id = e.bank_id
		WHERE e.owner_type = 'memory' AND e.owner_id = ? AND e.bank_id = ?
		  AND e.model = ? AND e.dim = ? AND m.status = 'active'`,
		memoryID, bankID, model, dim,
	).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("sqlite: get memory %q embedding: %w", memoryID, err)
	}
	vec, err := decodeVector(blob, dim)
	if err != nil {
		return nil, false, fmt.Errorf("sqlite: memory %q embedding: %w", memoryID, err)
	}
	return vec, true, nil
}
