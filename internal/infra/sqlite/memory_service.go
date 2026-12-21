package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"openlore/internal/features/events"
	"openlore/internal/features/memory"
	"openlore/internal/features/tags"
)

var _ memory.Service = (*Store)(nil)

func (s *Store) Remember(ctx context.Context, bankID string, input memory.RememberInput) (memory.RememberResult, error) {
	if strings.TrimSpace(input.Content) == "" {
		return memory.RememberResult{}, fmt.Errorf("%w: content must be non-empty", memory.ErrInvalidInput)
	}
	if input.Kind != "" && strings.TrimSpace(input.Kind) == "" {
		return memory.RememberResult{}, fmt.Errorf("%w: kind must be non-empty when provided", memory.ErrInvalidInput)
	}
	for key, value := range input.Tags {
		if err := tags.ValidateKeyValue(key, value); err != nil {
			return memory.RememberResult{}, fmt.Errorf("%w: %w", memory.ErrInvalidInput, err)
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return memory.RememberResult{}, fmt.Errorf("sqlite: begin remember: %w", err)
	}
	defer rollbackTx(tx)

	ev, err := s.insertEventTx(ctx, tx, bankID, events.InsertInput{
		EventType: events.TypeRemember,
		Content:   input.Content,
	})
	if err != nil {
		return memory.RememberResult{}, err
	}
	if len(input.Tags) > 0 {
		if err := setTagsTx(ctx, tx, bankID, tags.Event, ev.ID, input.Tags); err != nil {
			return memory.RememberResult{}, err
		}
	}
	if input.Kind != "" {
		kind := input.Kind
		if _, err := s.insertMemoryTx(ctx, tx, bankID, memory.InsertInput{
			Kind:    &kind,
			Content: input.Content,
			Status:  memory.StatusActive,
			Sources: []memory.NewSource{{EventID: ev.ID, Role: memory.RoleEvidence}},
			Tags:    input.Tags,
		}, time.Now().UTC()); err != nil {
			return memory.RememberResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return memory.RememberResult{}, fmt.Errorf("sqlite: commit remember: %w", err)
	}
	return memory.RememberResult{EventIDs: []string{ev.ID}}, nil
}

func (s *Store) ReadMemory(ctx context.Context, bankID, memoryID string) (memory.MemoryDetail, error) {
	m, err := s.getMemory(ctx, s.db, bankID, memoryID)
	if err != nil {
		return memory.MemoryDetail{}, err
	}
	tagMap, err := s.GetTags(ctx, bankID, tags.Memory, memoryID)
	if err != nil {
		return memory.MemoryDetail{}, err
	}
	sources, err := s.getMemorySourceDetails(ctx, bankID, memoryID)
	if err != nil {
		return memory.MemoryDetail{}, err
	}
	return memory.MemoryDetail{Memory: m, Tags: tagMap, Sources: sources}, nil
}

func (s *Store) SearchLexical(ctx context.Context, bankID string, input memory.SearchInput) (memory.SearchResult, error) {
	empty := memory.SearchResult{Items: []memory.SearchItem{}}
	bank, err := s.GetBank(ctx, bankID)
	if err != nil {
		return empty, err
	}
	limit := bank.Config.Retrieval.TopK
	if input.Limit != nil {
		if *input.Limit <= 0 {
			return empty, fmt.Errorf("%w: limit must be positive", memory.ErrInvalidInput)
		}
		limit = *input.Limit
	}
	keys := make([]string, 0, len(input.Tags))
	for key, value := range input.Tags {
		if err := tags.ValidateKeyValue(key, value); err != nil {
			return empty, fmt.Errorf("%w: %w", memory.ErrInvalidInput, err)
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if strings.TrimSpace(input.Query) == "" {
		return empty, nil
	}

	query := `
		SELECT m.id, m.kind, m.content, -bm25(memories_fts) AS score
		FROM memories_fts
		JOIN memories m ON m.rowid = memories_fts.rowid
		WHERE memories_fts MATCH ?
		  AND m.bank_id = ?
		  AND m.status = 'active'`
	args := []any{input.Query, bankID}
	for _, key := range keys {
		query += `
		  AND EXISTS (
			SELECT 1 FROM record_tags t
			WHERE t.bank_id = m.bank_id AND t.record_type = 'memory'
			  AND t.record_id = m.id AND t.key = ? AND t.value = ?
		  )`
		args = append(args, key, input.Tags[key])
	}
	query += ` ORDER BY score DESC, m.id ASC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return empty, fmt.Errorf("sqlite: lexical search: %w", err)
	}
	items := make([]memory.SearchItem, 0)
	for rows.Next() {
		var item memory.SearchItem
		var kind sql.NullString
		if err := rows.Scan(&item.ID, &kind, &item.Content, &item.Score); err != nil {
			rows.Close()
			return empty, fmt.Errorf("sqlite: scan lexical search row: %w", err)
		}
		item.Kind = stringFromNull(kind)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return empty, fmt.Errorf("sqlite: iterate lexical search rows: %w", err)
	}
	rows.Close()

	if len(items) > 0 {
		ids := make([]string, len(items))
		for i := range items {
			ids[i] = items[i].ID
		}
		sourcesByID, err := s.sourcesByMemoryIDs(ctx, bankID, ids)
		if err != nil {
			return empty, err
		}
		for i := range items {
			items[i].Sources = sourcesByID[items[i].ID]
			if items[i].Sources == nil {
				items[i].Sources = []memory.Source{}
			}
		}
	}
	return memory.SearchResult{Items: items}, nil
}

func (s *Store) sourcesByMemoryIDs(ctx context.Context, bankID string, ids []string) (map[string][]memory.Source, error) {
	out := make(map[string][]memory.Source, len(ids))
	for _, id := range ids {
		out[id] = make([]memory.Source, 0)
	}
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids)+1)
	args = append(args, bankID)
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT ms.memory_id, ms.event_id, ms.role, ms.quote
		FROM memory_sources ms
		JOIN memories m ON m.id = ms.memory_id AND m.bank_id = ?
		WHERE ms.memory_id IN (`+placeholders+`)
		ORDER BY ms.memory_id, ms.event_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: get sources for memories: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var memoryID string
		var src memory.Source
		var quote sql.NullString
		if err := rows.Scan(&memoryID, &src.EventID, &src.Role, &quote); err != nil {
			return nil, fmt.Errorf("sqlite: scan memory source: %w", err)
		}
		src.Quote = stringFromNull(quote)
		out[memoryID] = append(out[memoryID], src)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate memory sources: %w", err)
	}
	return out, nil
}

func (s *Store) RecordFeedback(ctx context.Context, bankID string, input memory.FeedbackInput) (memory.FeedbackResult, error) {
	if input.TargetType != memory.TargetMemory && input.TargetType != memory.TargetEvent {
		return memory.FeedbackResult{}, fmt.Errorf("%w: target_type must be memory or event", memory.ErrInvalidInput)
	}
	if strings.TrimSpace(input.TargetID) == "" {
		return memory.FeedbackResult{}, fmt.Errorf("%w: target_id must be non-empty", memory.ErrInvalidInput)
	}
	if err := input.Rating.Validate(); err != nil {
		return memory.FeedbackResult{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return memory.FeedbackResult{}, fmt.Errorf("sqlite: begin record feedback: %w", err)
	}
	defer rollbackTx(tx)

	var targetQuery string
	switch input.TargetType {
	case memory.TargetMemory:
		targetQuery = `SELECT 1 FROM memories WHERE id = ? AND bank_id = ?`
	case memory.TargetEvent:
		targetQuery = `SELECT 1 FROM events WHERE id = ? AND bank_id = ?`
	}
	var one int
	err = tx.QueryRowContext(ctx, targetQuery, input.TargetID, bankID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return memory.FeedbackResult{}, fmt.Errorf("%w: %s %q in bank %q", memory.ErrFeedbackTargetNotFound, input.TargetType, input.TargetID, bankID)
	}
	if err != nil {
		return memory.FeedbackResult{}, fmt.Errorf("sqlite: find feedback target: %w", err)
	}

	ev, err := s.insertEventTx(ctx, tx, bankID, events.InsertInput{
		EventType: events.TypeFeedback,
		Content:   input.Comment,
	})
	if err != nil {
		return memory.FeedbackResult{}, err
	}
	if err := setTagsTx(ctx, tx, bankID, tags.Event, ev.ID, map[string]string{
		"target_type": input.TargetType,
		"target_id":   input.TargetID,
		"rating":      string(input.Rating),
	}); err != nil {
		return memory.FeedbackResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return memory.FeedbackResult{}, fmt.Errorf("sqlite: commit record feedback: %w", err)
	}
	return memory.FeedbackResult{EventID: ev.ID}, nil
}
