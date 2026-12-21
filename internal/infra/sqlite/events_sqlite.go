package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"openlore/internal/features/events"
)

var _ events.Repository = (*Store)(nil)

func (s *Store) InsertEvent(ctx context.Context, bankID string, input events.InsertInput) (events.Event, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return events.Event{}, fmt.Errorf("sqlite: begin insert event: %w", err)
	}
	defer rollbackTx(tx)

	ev, err := s.insertEventTx(ctx, tx, bankID, input)
	if err != nil {
		return events.Event{}, err
	}
	if err := tx.Commit(); err != nil {
		return events.Event{}, fmt.Errorf("sqlite: commit insert event: %w", err)
	}
	return ev, nil
}

func (s *Store) insertEventTx(ctx context.Context, q dbtx, bankID string, input events.InsertInput) (events.Event, error) {
	if strings.TrimSpace(input.EventType) == "" {
		return events.Event{}, fmt.Errorf("%w: event_type must be non-empty", events.ErrInvalidInput)
	}
	if err := bankExists(ctx, q, bankID); err != nil {
		return events.Event{}, err
	}

	now := time.Now().UTC()
	occurred := input.OccurredAt
	if occurred.IsZero() {
		occurred = now
	} else {
		occurred = occurred.UTC()
	}
	recorded := input.RecordedAt
	if recorded.IsZero() {
		recorded = now
	} else {
		recorded = recorded.UTC()
	}

	id := newID()
	if _, err := q.ExecContext(ctx, `
		INSERT INTO events (id, bank_id, event_type, actor, content, occurred_at, recorded_at, source, metadata_json, retention_until)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, bankID, input.EventType, nullableString(input.Actor), input.Content,
		formatTime(occurred), formatTime(recorded), nullableString(input.Source),
		nullableString(input.MetadataJSON), nullableTime(input.RetentionUntil),
	); err != nil {
		return events.Event{}, fmt.Errorf("sqlite: insert event: %w", err)
	}

	return events.Event{
		ID:             id,
		BankID:         bankID,
		EventType:      input.EventType,
		Actor:          copyStringPtr(input.Actor),
		Content:        input.Content,
		OccurredAt:     occurred,
		RecordedAt:     recorded,
		Source:         copyStringPtr(input.Source),
		MetadataJSON:   copyStringPtr(input.MetadataJSON),
		RetentionUntil: copyTimePtrUTC(input.RetentionUntil),
	}, nil
}

func (s *Store) GetEvent(ctx context.Context, bankID, eventID string) (events.Event, error) {
	var ev events.Event
	var actor, source, metadata, retention sql.NullString
	var occurredAt, recordedAt string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, bank_id, event_type, actor, content, occurred_at, recorded_at, source, metadata_json, retention_until
		FROM events WHERE id = ? AND bank_id = ?`, eventID, bankID,
	).Scan(
		&ev.ID, &ev.BankID, &ev.EventType, &actor, &ev.Content, &occurredAt, &recordedAt,
		&source, &metadata, &retention,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return events.Event{}, fmt.Errorf("%w: %q in bank %q", events.ErrNotFound, eventID, bankID)
	}
	if err != nil {
		return events.Event{}, fmt.Errorf("sqlite: get event %q: %w", eventID, err)
	}
	ev.Actor = stringFromNull(actor)
	ev.Source = stringFromNull(source)
	ev.MetadataJSON = stringFromNull(metadata)
	ev.OccurredAt, err = parseTime(occurredAt)
	if err != nil {
		return events.Event{}, fmt.Errorf("sqlite: event %q occurred_at: %w", eventID, err)
	}
	ev.RecordedAt, err = parseTime(recordedAt)
	if err != nil {
		return events.Event{}, fmt.Errorf("sqlite: event %q recorded_at: %w", eventID, err)
	}
	ev.RetentionUntil, err = timeFromNull(retention)
	if err != nil {
		return events.Event{}, fmt.Errorf("sqlite: event %q retention_until: %w", eventID, err)
	}
	return ev, nil
}

func (s *Store) DeleteEvent(ctx context.Context, bankID, eventID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin delete event: %w", err)
	}
	defer rollbackTx(tx)

	if err := s.deleteEventTx(ctx, tx, bankID, eventID, time.Now().UTC()); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit delete event: %w", err)
	}
	return nil
}

func (s *Store) deleteEventTx(ctx context.Context, tx *sql.Tx, bankID, eventID string, now time.Time) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM events WHERE id = ? AND bank_id = ?`, eventID, bankID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %q in bank %q", events.ErrNotFound, eventID, bankID)
	}
	if err != nil {
		return fmt.Errorf("sqlite: find event %q: %w", eventID, err)
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT ms.memory_id
		FROM memory_sources ms
		JOIN memories m ON m.id = ms.memory_id
		WHERE ms.event_id = ? AND m.bank_id = ?`, eventID, bankID)
	if err != nil {
		return fmt.Errorf("sqlite: find memories sourced by event %q: %w", eventID, err)
	}
	var affected []string
	for rows.Next() {
		var memoryID string
		if err := rows.Scan(&memoryID); err != nil {
			rows.Close()
			return fmt.Errorf("sqlite: scan affected memory: %w", err)
		}
		affected = append(affected, memoryID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("sqlite: iterate affected memories: %w", err)
	}
	rows.Close()

	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_sources WHERE event_id = ?`, eventID); err != nil {
		return fmt.Errorf("sqlite: delete event sources: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM record_tags WHERE bank_id = ? AND record_type = 'event' AND record_id = ?`,
		bankID, eventID,
	); err != nil {
		return fmt.Errorf("sqlite: delete event tags: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM events WHERE id = ? AND bank_id = ?`, eventID, bankID)
	if err != nil {
		return fmt.Errorf("sqlite: delete event %q: %w", eventID, err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return fmt.Errorf("%w: %q in bank %q", events.ErrNotFound, eventID, bankID)
	}

	updatedAt := formatTime(now)
	for _, memoryID := range affected {
		if _, err := tx.ExecContext(ctx, `
			UPDATE memories
			SET status = 'retracted', updated_at = ?
			WHERE id = ? AND bank_id = ? AND status <> 'retracted'
			  AND NOT EXISTS (SELECT 1 FROM memory_sources WHERE memory_id = memories.id)`,
			updatedAt, memoryID, bankID,
		); err != nil {
			return fmt.Errorf("sqlite: retract memory %q: %w", memoryID, err)
		}
	}
	return nil
}

func (s *Store) PurgeExpired(ctx context.Context, bankID string, now time.Time) (int, error) {
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("sqlite: begin purge expired: %w", err)
	}
	defer rollbackTx(tx)

	rows, err := tx.QueryContext(ctx,
		`SELECT id, retention_until FROM events WHERE bank_id = ? AND retention_until IS NOT NULL ORDER BY id`,
		bankID,
	)
	if err != nil {
		return 0, fmt.Errorf("sqlite: find expired events: %w", err)
	}
	var expired []string
	for rows.Next() {
		var id, retentionUntil string
		if err := rows.Scan(&id, &retentionUntil); err != nil {
			rows.Close()
			return 0, fmt.Errorf("sqlite: scan expired event: %w", err)
		}
		t, err := parseTime(retentionUntil)
		if err != nil {
			rows.Close()
			return 0, fmt.Errorf("sqlite: event %q retention_until: %w", id, err)
		}
		if !t.After(now) {
			expired = append(expired, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("sqlite: iterate events for purge: %w", err)
	}
	rows.Close()

	deleted := 0
	for _, eventID := range expired {
		if err := s.deleteEventTx(ctx, tx, bankID, eventID, now); err != nil {
			return deleted, err
		}
		deleted++
	}
	if err := tx.Commit(); err != nil {
		return deleted, fmt.Errorf("sqlite: commit purge expired: %w", err)
	}
	return deleted, nil
}
