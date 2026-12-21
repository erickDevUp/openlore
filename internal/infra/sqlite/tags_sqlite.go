package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"openlore/internal/features/tags"
)

var _ tags.Repository = (*Store)(nil)

func (s *Store) SetTag(ctx context.Context, bankID string, recordType tags.RecordType, recordID, key, value string) error {
	return s.SetTags(ctx, bankID, recordType, recordID, map[string]string{key: value})
}

func (s *Store) SetTags(ctx context.Context, bankID string, recordType tags.RecordType, recordID string, values map[string]string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin set tags: %w", err)
	}
	defer rollbackTx(tx)

	if err := setTagsTx(ctx, tx, bankID, recordType, recordID, values); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit set tags: %w", err)
	}
	return nil
}

func setTagsTx(ctx context.Context, q dbtx, bankID string, recordType tags.RecordType, recordID string, values map[string]string) error {
	if err := tags.ValidateRecordType(recordType); err != nil {
		return err
	}
	if strings.TrimSpace(recordID) == "" {
		return fmt.Errorf("%w: record id must be non-empty", tags.ErrRecordNotFound)
	}
	for key, value := range values {
		if err := tags.ValidateKeyValue(key, value); err != nil {
			return err
		}
	}
	if err := ensureTagTarget(ctx, q, bankID, recordType, recordID); err != nil {
		return err
	}
	for key, value := range values {
		res, err := q.ExecContext(ctx, `
			INSERT INTO record_tags (bank_id, record_type, record_id, key, value)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (record_type, record_id, key) DO UPDATE SET value = excluded.value
			WHERE record_tags.bank_id = excluded.bank_id`,
			bankID, string(recordType), recordID, key, value,
		)
		if err != nil {
			return fmt.Errorf("sqlite: set tag %q: %w", key, err)
		}
		if n, err := res.RowsAffected(); err == nil && n == 0 {
			return fmt.Errorf("%w: tag %q for %s %q belongs to another bank", tags.ErrRecordNotFound, key, recordType, recordID)
		}
	}
	return nil
}

func ensureTagTarget(ctx context.Context, q dbtx, bankID string, recordType tags.RecordType, recordID string) error {
	if err := tags.ValidateRecordType(recordType); err != nil {
		return err
	}
	var query string
	switch recordType {
	case tags.Event:
		query = `SELECT 1 FROM events WHERE id = ? AND bank_id = ?`
	case tags.Memory:
		query = `SELECT 1 FROM memories WHERE id = ? AND bank_id = ?`
	case tags.Document:
		query = `SELECT 1 FROM kb_documents WHERE id = ? AND bank_id = ?`
	}
	var one int
	err := q.QueryRowContext(ctx, query, recordID, bankID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %s %q in bank %q", tags.ErrRecordNotFound, recordType, recordID, bankID)
	}
	if err != nil {
		return fmt.Errorf("sqlite: check tag target %s %q: %w", recordType, recordID, err)
	}
	return nil
}

func (s *Store) GetTags(ctx context.Context, bankID string, recordType tags.RecordType, recordID string) (map[string]string, error) {
	if err := tags.ValidateRecordType(recordType); err != nil {
		return nil, err
	}
	out := make(map[string]string)
	rows, err := s.db.QueryContext(ctx,
		`SELECT key, value FROM record_tags WHERE bank_id = ? AND record_type = ? AND record_id = ? ORDER BY key`,
		bankID, string(recordType), recordID,
	)
	if err != nil {
		return nil, fmt.Errorf("sqlite: get tags: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("sqlite: scan tag: %w", err)
		}
		out[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate tags: %w", err)
	}
	return out, nil
}

func (s *Store) DeleteTag(ctx context.Context, bankID string, recordType tags.RecordType, recordID, key string) error {
	if err := tags.ValidateRecordType(recordType); err != nil {
		return err
	}
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("%w: key must be non-empty", tags.ErrInvalidTag)
	}
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM record_tags WHERE bank_id = ? AND record_type = ? AND record_id = ? AND key = ?`,
		bankID, string(recordType), recordID, key,
	); err != nil {
		return fmt.Errorf("sqlite: delete tag %q: %w", key, err)
	}
	return nil
}

func (s *Store) DeleteTags(ctx context.Context, bankID string, recordType tags.RecordType, recordID string) error {
	if err := tags.ValidateRecordType(recordType); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM record_tags WHERE bank_id = ? AND record_type = ? AND record_id = ?`,
		bankID, string(recordType), recordID,
	); err != nil {
		return fmt.Errorf("sqlite: delete tags: %w", err)
	}
	return nil
}
