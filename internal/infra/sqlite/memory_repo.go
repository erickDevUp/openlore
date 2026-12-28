package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"openlore/internal/features/memory"
	"openlore/internal/features/tags"
)

var _ memory.Repository = (*Store)(nil)

func (s *Store) InsertMemory(ctx context.Context, bankID string, input memory.InsertInput) (memory.Memory, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return memory.Memory{}, fmt.Errorf("sqlite: begin insert memory: %w", err)
	}
	defer rollbackTx(tx)

	m, err := s.insertMemoryTx(ctx, tx, bankID, input, time.Now().UTC())
	if err != nil {
		return memory.Memory{}, err
	}
	if err := tx.Commit(); err != nil {
		return memory.Memory{}, fmt.Errorf("sqlite: commit insert memory: %w", err)
	}
	return m, nil
}

func (s *Store) insertMemoryTx(ctx context.Context, q dbtx, bankID string, input memory.InsertInput, now time.Time) (memory.Memory, error) {
	status, err := validateMemoryInsert(ctx, q, bankID, input)
	if err != nil {
		return memory.Memory{}, err
	}

	id := newID()
	now = now.UTC()
	nowText := formatTime(now)
	if _, err := q.ExecContext(ctx, `
		INSERT INTO memories (id, bank_id, kind, content, status, confidence, valid_from, valid_until, supersedes_id, created_at, updated_at, metadata_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, bankID, nullableString(input.Kind), input.Content, status,
		nullableFloat64(input.Confidence), nullableTime(input.ValidFrom), nullableTime(input.ValidUntil),
		nullableString(input.SupersedesID), nowText, nowText, nullableString(input.MetadataJSON),
	); err != nil {
		return memory.Memory{}, fmt.Errorf("sqlite: insert memory: %w", err)
	}

	for _, src := range input.Sources {
		if _, err := q.ExecContext(ctx,
			`INSERT INTO memory_sources (memory_id, event_id, role, quote) VALUES (?, ?, ?, ?)`,
			id, src.EventID, src.Role, nullableString(src.Quote),
		); err != nil {
			return memory.Memory{}, fmt.Errorf("sqlite: insert memory source: %w", err)
		}
	}
	if len(input.Tags) > 0 {
		if err := setTagsTx(ctx, q, bankID, tags.Memory, id, input.Tags); err != nil {
			return memory.Memory{}, err
		}
	}
	if status == memory.StatusActive || status == memory.StatusSuperseded {
		if err := s.embedMemoryTx(ctx, q, bankID, id, input.Content); err != nil {
			return memory.Memory{}, err
		}
	}

	return memory.Memory{
		ID:           id,
		BankID:       bankID,
		Kind:         copyStringPtr(input.Kind),
		Content:      input.Content,
		Status:       status,
		Confidence:   copyFloat64Ptr(input.Confidence),
		ValidFrom:    copyTimePtrUTC(input.ValidFrom),
		ValidUntil:   copyTimePtrUTC(input.ValidUntil),
		SupersedesID: copyStringPtr(input.SupersedesID),
		CreatedAt:    now,
		UpdatedAt:    now,
		MetadataJSON: copyStringPtr(input.MetadataJSON),
	}, nil
}

func validateMemoryInsert(ctx context.Context, q dbtx, bankID string, input memory.InsertInput) (string, error) {
	if strings.TrimSpace(input.Content) == "" {
		return "", fmt.Errorf("%w: content must be non-empty", memory.ErrInvalidInput)
	}
	status := input.Status
	if status == "" {
		status = memory.StatusActive
	}
	if !memory.ValidStatus(status) {
		return "", fmt.Errorf("%w: invalid status %q", memory.ErrInvalidInput, status)
	}
	for key, value := range input.Tags {
		if err := tags.ValidateKeyValue(key, value); err != nil {
			return "", err
		}
	}
	if err := bankExists(ctx, q, bankID); err != nil {
		return "", err
	}
	if len(input.Sources) == 0 {
		return "", fmt.Errorf("%w: memory requires at least one source event", memory.ErrInvalidInput)
	}
	seenSources := make(map[string]bool, len(input.Sources))
	for _, src := range input.Sources {
		if strings.TrimSpace(src.EventID) == "" {
			return "", fmt.Errorf("%w: source event id must be non-empty", memory.ErrInvalidInput)
		}
		if !memory.ValidRole(src.Role) {
			return "", fmt.Errorf("%w: invalid source role %q", memory.ErrInvalidInput, src.Role)
		}
		if seenSources[src.EventID] {
			return "", fmt.Errorf("%w: duplicate source event %q", memory.ErrInvalidInput, src.EventID)
		}
		seenSources[src.EventID] = true
		var one int
		err := q.QueryRowContext(ctx,
			`SELECT 1 FROM events WHERE id = ? AND bank_id = ?`, src.EventID, bankID,
		).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: event %q in bank %q", memory.ErrSourceNotFound, src.EventID, bankID)
		}
		if err != nil {
			return "", fmt.Errorf("sqlite: check source event %q: %w", src.EventID, err)
		}
	}
	if input.SupersedesID != nil {
		var one int
		err := q.QueryRowContext(ctx,
			`SELECT 1 FROM memories WHERE id = ? AND bank_id = ?`, *input.SupersedesID, bankID,
		).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: supersedes memory %q not found in bank %q", memory.ErrInvalidInput, *input.SupersedesID, bankID)
		}
		if err != nil {
			return "", fmt.Errorf("sqlite: check supersedes memory %q: %w", *input.SupersedesID, err)
		}
	}
	return status, nil
}

func (s *Store) getMemory(ctx context.Context, q dbtx, bankID, memoryID string) (memory.Memory, error) {
	var m memory.Memory
	var kind, validFrom, validUntil, supersedes, metadata sql.NullString
	var confidence sql.NullFloat64
	var createdAt, updatedAt string
	err := q.QueryRowContext(ctx, `
		SELECT id, bank_id, kind, content, status, confidence, valid_from, valid_until, supersedes_id, created_at, updated_at, metadata_json
		FROM memories WHERE id = ? AND bank_id = ?`, memoryID, bankID,
	).Scan(
		&m.ID, &m.BankID, &kind, &m.Content, &m.Status, &confidence,
		&validFrom, &validUntil, &supersedes, &createdAt, &updatedAt, &metadata,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return memory.Memory{}, fmt.Errorf("%w: %q in bank %q", memory.ErrNotFound, memoryID, bankID)
	}
	if err != nil {
		return memory.Memory{}, fmt.Errorf("sqlite: get memory %q: %w", memoryID, err)
	}
	m.Kind = stringFromNull(kind)
	m.Confidence = floatFromNull(confidence)
	m.ValidFrom, err = timeFromNull(validFrom)
	if err != nil {
		return memory.Memory{}, fmt.Errorf("sqlite: memory %q valid_from: %w", memoryID, err)
	}
	m.ValidUntil, err = timeFromNull(validUntil)
	if err != nil {
		return memory.Memory{}, fmt.Errorf("sqlite: memory %q valid_until: %w", memoryID, err)
	}
	m.SupersedesID = stringFromNull(supersedes)
	m.MetadataJSON = stringFromNull(metadata)
	m.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return memory.Memory{}, fmt.Errorf("sqlite: memory %q created_at: %w", memoryID, err)
	}
	m.UpdatedAt, err = parseTime(updatedAt)
	if err != nil {
		return memory.Memory{}, fmt.Errorf("sqlite: memory %q updated_at: %w", memoryID, err)
	}
	return m, nil
}

func (s *Store) getMemorySourceDetails(ctx context.Context, bankID, memoryID string) ([]memory.SourceDetail, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT ms.event_id, ms.role, ms.quote, e.event_type, e.content, e.occurred_at
		FROM memory_sources ms
		JOIN events e ON e.id = ms.event_id AND e.bank_id = ?
		WHERE ms.memory_id = ?
		ORDER BY e.occurred_at, ms.event_id`, bankID, memoryID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: get memory sources: %w", err)
	}
	defer rows.Close()

	out := make([]memory.SourceDetail, 0)
	for rows.Next() {
		var src memory.SourceDetail
		var quote sql.NullString
		var occurredAt string
		if err := rows.Scan(&src.EventID, &src.Role, &quote, &src.EventType, &src.EventContent, &occurredAt); err != nil {
			return nil, fmt.Errorf("sqlite: scan memory source: %w", err)
		}
		src.Quote = stringFromNull(quote)
		src.EventOccurredAt, err = parseTime(occurredAt)
		if err != nil {
			return nil, fmt.Errorf("sqlite: source event %q occurred_at: %w", src.EventID, err)
		}
		out = append(out, src)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate memory sources: %w", err)
	}
	return out, nil
}

func (s *Store) DeleteMemory(ctx context.Context, bankID, memoryID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin delete memory: %w", err)
	}
	defer rollbackTx(tx)

	var one int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM memories WHERE id = ? AND bank_id = ?`, memoryID, bankID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %q in bank %q", memory.ErrNotFound, memoryID, bankID)
	}
	if err != nil {
		return fmt.Errorf("sqlite: find memory %q: %w", memoryID, err)
	}

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM record_tags WHERE bank_id = ? AND record_type = 'memory' AND record_id = ?`,
		bankID, memoryID,
	); err != nil {
		return fmt.Errorf("sqlite: delete memory tags: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM embeddings WHERE owner_type = 'memory' AND owner_id = ?`,
		memoryID,
	); err != nil {
		return fmt.Errorf("sqlite: delete memory embeddings: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_sources WHERE memory_id = ?`, memoryID); err != nil {
		return fmt.Errorf("sqlite: delete memory sources: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM memories WHERE id = ? AND bank_id = ?`, memoryID, bankID)
	if err != nil {
		return fmt.Errorf("sqlite: delete memory %q: %w", memoryID, err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return fmt.Errorf("%w: %q in bank %q", memory.ErrNotFound, memoryID, bankID)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit delete memory: %w", err)
	}
	return nil
}
