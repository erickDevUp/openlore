package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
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

// Read resolves recordID within bankID as either a memory or a raw event and
// returns the discriminated memory_read payload; unknown ids or ids from other
// banks return memory.ErrNotFound.
func (s *Store) Read(ctx context.Context, bankID, recordID string) (memory.ReadResult, error) {
	detail, err := s.ReadMemory(ctx, bankID, recordID)
	if err == nil {
		return memory.ReadResult{RecordType: memory.RecordMemory, Memory: &detail}, nil
	}
	if !errors.Is(err, memory.ErrNotFound) {
		return memory.ReadResult{}, err
	}
	ev, err := s.GetEvent(ctx, bankID, recordID)
	if err != nil {
		if errors.Is(err, events.ErrNotFound) {
			return memory.ReadResult{}, fmt.Errorf("%w: %q in bank %q", memory.ErrNotFound, recordID, bankID)
		}
		return memory.ReadResult{}, err
	}
	eventTags, err := s.GetTags(ctx, bankID, tags.Event, recordID)
	if err != nil {
		return memory.ReadResult{}, err
	}
	return memory.ReadResult{
		RecordType: memory.RecordEvent,
		Event:      &memory.EventDetail{Event: ev, Tags: eventTags},
	}, nil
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
	chain, err := s.getSupersedesChain(ctx, bankID, memoryID)
	if err != nil {
		return memory.MemoryDetail{}, err
	}
	return memory.MemoryDetail{Memory: m, Tags: tagMap, Sources: sources, SupersedesChain: chain}, nil
}

// getSupersedesChain walks supersedes_id ancestors inside bankID and returns
// them oldest-first, each with its provenance sources. The read memory itself
// is excluded; missing/cyclic links stop the walk safely.
func (s *Store) getSupersedesChain(ctx context.Context, bankID, memoryID string) ([]memory.SupersedesEntry, error) {
	chain := make([]memory.SupersedesEntry, 0)
	seen := map[string]bool{memoryID: true}
	current, err := s.getMemory(ctx, s.db, bankID, memoryID)
	if err != nil {
		return nil, err
	}
	for current.SupersedesID != nil {
		parentID := *current.SupersedesID
		if seen[parentID] {
			break
		}
		seen[parentID] = true
		parent, err := s.getMemory(ctx, s.db, bankID, parentID)
		if errors.Is(err, memory.ErrNotFound) {
			break
		}
		if err != nil {
			return nil, err
		}
		sources, err := s.getMemorySourceDetails(ctx, bankID, parent.ID)
		if err != nil {
			return nil, err
		}
		chain = append(chain, memory.SupersedesEntry{
			ID:           parent.ID,
			Kind:         parent.Kind,
			Content:      parent.Content,
			Status:       parent.Status,
			ValidFrom:    parent.ValidFrom,
			ValidUntil:   parent.ValidUntil,
			SupersedesID: parent.SupersedesID,
			Sources:      sources,
		})
		current = parent
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain, nil
}

// resolveAsOf normalizes an optional as-of instant. A present zero timestamp
// is rejected as invalid input.
func resolveAsOf(asOf *time.Time) (*time.Time, error) {
	if asOf == nil {
		return nil, nil
	}
	if asOf.IsZero() {
		return nil, fmt.Errorf("%w: as_of must be a non-zero RFC3339 timestamp", memory.ErrInvalidInput)
	}
	t := asOf.UTC()
	return &t, nil
}

// memoryTimeFilter applies validity-window and lifecycle filtering. With
// asOf == nil, only active memories whose validity window covers now are
// visible. With asOf set, the window must cover asOf; superseded memories
// remain visible until a direct successor is effective at asOf; retracted and
// expired memories are always excluded. Validity windows are half-open:
// valid_from <= at < valid_until, with null bounds unbounded.
type memoryTimeFilter struct {
	asOf         *time.Time
	now          time.Time
	supersededAt map[string]time.Time
}

func (s *Store) newMemoryTimeFilter(ctx context.Context, bankID string, asOf *time.Time) (*memoryTimeFilter, error) {
	f := &memoryTimeFilter{asOf: asOf, now: time.Now().UTC(), supersededAt: map[string]time.Time{}}
	if asOf == nil {
		return f, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT supersedes_id, valid_from, created_at
		FROM memories
		WHERE bank_id = ? AND supersedes_id IS NOT NULL`, bankID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: load supersession times: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var oldID, createdAt string
		var validFrom sql.NullString
		if err := rows.Scan(&oldID, &validFrom, &createdAt); err != nil {
			return nil, fmt.Errorf("sqlite: scan supersession time: %w", err)
		}
		effective, err := parseTime(createdAt)
		if err != nil {
			return nil, fmt.Errorf("sqlite: supersession created_at: %w", err)
		}
		if validFrom.Valid {
			effective, err = parseTime(validFrom.String)
			if err != nil {
				return nil, fmt.Errorf("sqlite: supersession valid_from: %w", err)
			}
		}
		if prev, ok := f.supersededAt[oldID]; !ok || effective.Before(prev) {
			f.supersededAt[oldID] = effective
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate supersession times: %w", err)
	}
	return f, nil
}

func (f *memoryTimeFilter) allows(id, status string, validFromNS, validUntilNS sql.NullString) (bool, error) {
	validFrom, err := timeFromNull(validFromNS)
	if err != nil {
		return false, err
	}
	validUntil, err := timeFromNull(validUntilNS)
	if err != nil {
		return false, err
	}
	var at time.Time
	if f.asOf == nil {
		if status != memory.StatusActive {
			return false, nil
		}
		at = f.now
	} else {
		at = *f.asOf
		switch status {
		case memory.StatusActive:
		case memory.StatusSuperseded:
			if effective, ok := f.supersededAt[id]; ok && !effective.After(at) {
				return false, nil
			}
		default:
			return false, nil
		}
	}
	if validFrom != nil && at.Before(*validFrom) {
		return false, nil
	}
	if validUntil != nil && !at.Before(*validUntil) {
		return false, nil
	}
	return true, nil
}

// SearchLexical searches active memories and raw events in bankID with FTS5
// BM25. Tag filters apply to each branch's own record_tags (AND semantics). A
// raw event that is a same-content source of a matched memory is deduped in
// favor of the memory. Items are ordered by score descending (-bm25 per FTS5
// table, higher is better; memory before event on ties), then id, and the
// limit is applied globally after merging both branches.
func (s *Store) SearchLexical(ctx context.Context, bankID string, input memory.SearchInput) (memory.SearchResult, error) {
	empty := memory.SearchResult{Items: []memory.SearchItem{}}
	bank, err := s.GetBank(ctx, bankID)
	if err != nil {
		return empty, err
	}
	asOf, err := resolveAsOf(input.AsOf)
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
	timeFilter, err := s.newMemoryTimeFilter(ctx, bankID, asOf)
	if err != nil {
		return empty, err
	}

	items, err := s.lexicalCandidates(ctx, bankID, input.Query, keys, input.Tags, timeFilter)
	if err != nil {
		return empty, err
	}
	var full []memory.SearchItem
	if limit >= 2 {
		full, err = s.fullMatchCandidates(ctx, bankID, input.Query, keys, input.Tags, timeFilter)
		if err != nil {
			return empty, err
		}
	}
	items = reserveFullMatches(items, full, limit)
	return memory.SearchResult{Items: items}, nil
}

func (s *Store) lexicalCandidates(ctx context.Context, bankID, queryText string, keys []string, filter map[string]string, timeFilter *memoryTimeFilter) ([]memory.SearchItem, error) {
	matchQuery, ok := buildFTSQuery(queryText)
	if !ok {
		return []memory.SearchItem{}, nil
	}
	return s.lexicalCandidatesForMatch(ctx, bankID, matchQuery, keys, filter, timeFilter)
}

// fullMatchCandidates returns the same lexical branches, filters, source-event
// dedupe and BM25 order as lexicalCandidates, restricted to records matching
// every query token (FTS5 AND).
func (s *Store) fullMatchCandidates(ctx context.Context, bankID, queryText string, keys []string, filter map[string]string, timeFilter *memoryTimeFilter) ([]memory.SearchItem, error) {
	_, andQuery, ok := buildFTSQueries(queryText)
	if !ok {
		return []memory.SearchItem{}, nil
	}
	return s.lexicalCandidatesForMatch(ctx, bankID, andQuery, keys, filter, timeFilter)
}

func (s *Store) lexicalCandidatesForMatch(ctx context.Context, bankID, matchQuery string, keys []string, filter map[string]string, timeFilter *memoryTimeFilter) ([]memory.SearchItem, error) {
	memoryItems, sourcesByID, err := s.searchMemoryItems(ctx, bankID, matchQuery, keys, filter, timeFilter)
	if err != nil {
		return nil, err
	}
	for i := range memoryItems {
		memoryItems[i].Sources = sourcesByID[memoryItems[i].ID]
		if memoryItems[i].Sources == nil {
			memoryItems[i].Sources = []memory.Source{}
		}
	}
	eventItems, err := s.searchEventItems(ctx, bankID, matchQuery, keys, filter)
	if err != nil {
		return nil, err
	}

	// Deduplicate a matched source event against its matched memory when the
	// contents are identical, preferring the memory item.
	eventByID := make(map[string]int, len(eventItems))
	for i := range eventItems {
		eventByID[eventItems[i].ID] = i
	}
	dropEvent := make(map[string]bool)
	for _, memItem := range memoryItems {
		for _, src := range memItem.Sources {
			idx, ok := eventByID[src.EventID]
			if ok && eventItems[idx].Content == memItem.Content {
				dropEvent[src.EventID] = true
			}
		}
	}

	items := make([]memory.SearchItem, 0, len(memoryItems)+len(eventItems))
	items = append(items, memoryItems...)
	for _, evItem := range eventItems {
		if dropEvent[evItem.ID] {
			continue
		}
		items = append(items, evItem)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Score != items[j].Score {
			return items[i].Score > items[j].Score
		}
		if items[i].Kind != items[j].Kind {
			return items[i].Kind == memory.RecordMemory
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

func searchItemKey(item memory.SearchItem) string {
	return item.Kind + ":" + item.ID
}

// reserveFullMatches reserves the first floor(limit/2) slots for full-query
// (FTS5 AND) matches, ordered by their relative position in general (the
// current v2 ranking: hybrid RRF or lexical BM25). Remaining items stay in
// general order. Fewer full matches do not pad slots; extra full matches stay
// in their general position in the remainder. Dedupe is by (kind, id).
func reserveFullMatches(general, full []memory.SearchItem, limit int) []memory.SearchItem {
	if len(general) == 0 || limit <= 0 {
		return []memory.SearchItem{}
	}
	if limit < 2 || len(full) == 0 {
		if len(general) > limit {
			return general[:limit]
		}
		return general
	}
	slots := limit / 2
	fullKeys := make(map[string]struct{}, len(full))
	for _, item := range full {
		fullKeys[searchItemKey(item)] = struct{}{}
	}
	capacity := limit
	if len(general) < capacity {
		capacity = len(general)
	}
	out := make([]memory.SearchItem, 0, capacity)
	selected := make(map[string]struct{}, capacity)
	for _, item := range general {
		if len(out) >= slots {
			break
		}
		key := searchItemKey(item)
		if _, ok := fullKeys[key]; !ok {
			continue
		}
		if _, dup := selected[key]; dup {
			continue
		}
		selected[key] = struct{}{}
		out = append(out, item)
	}
	for _, item := range general {
		if len(out) >= limit {
			break
		}
		key := searchItemKey(item)
		if _, dup := selected[key]; dup {
			continue
		}
		selected[key] = struct{}{}
		out = append(out, item)
	}
	return out
}

// Search is the MCP-facing memory search. With no active embedding model it
// returns the lexical results unchanged (-bm25 scores and order). With an
// active model it RRF-fuses the lexical branch (memories and events) with the
// semantic branch (memories with embeddings and matching tags, filtered by the
// active or as-of visibility window). The first floor(limit/2) slots are
// reserved for lexical full-query (AND) matches; the rest preserves this
// ranking order.
func (s *Store) Search(ctx context.Context, bankID string, input memory.SearchInput) (memory.SearchResult, error) {
	empty := memory.SearchResult{Items: []memory.SearchItem{}}
	bank, err := s.GetBank(ctx, bankID)
	if err != nil {
		return empty, err
	}
	asOf, err := resolveAsOf(input.AsOf)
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
	timeFilter, err := s.newMemoryTimeFilter(ctx, bankID, asOf)
	if err != nil {
		return empty, err
	}

	lexical, err := s.lexicalCandidates(ctx, bankID, input.Query, keys, input.Tags, timeFilter)
	if err != nil {
		return empty, err
	}
	var full []memory.SearchItem
	if limit >= 2 {
		full, err = s.fullMatchCandidates(ctx, bankID, input.Query, keys, input.Tags, timeFilter)
		if err != nil {
			return empty, err
		}
	}
	active := bank.Config.ActiveEmbedding()
	if active == nil {
		return memory.SearchResult{Items: reserveFullMatches(lexical, full, limit)}, nil
	}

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
	semantic, err := s.semanticMemoryItems(ctx, bankID, active, queryVec, keys, input.Tags, timeFilter)
	if err != nil {
		return empty, err
	}

	type fusedEntry struct {
		item memory.SearchItem
		rrf  float64
	}
	byID := make(map[string]*fusedEntry, len(lexical)+len(semantic))
	ensure := func(item memory.SearchItem) *fusedEntry {
		if entry, ok := byID[item.ID]; ok {
			return entry
		}
		entry := &fusedEntry{item: item}
		byID[item.ID] = entry
		return entry
	}
	for i, item := range lexical {
		ensure(item).rrf += 1.0 / (60.0 + float64(i+1))
	}
	for i, item := range semantic {
		ensure(item).rrf += 1.0 / (60.0 + float64(i+1))
	}

	fused := make([]*fusedEntry, 0, len(byID))
	eventByID := make(map[string]*fusedEntry)
	for _, entry := range byID {
		entry.item.Score = entry.rrf
		fused = append(fused, entry)
		if entry.item.Kind == memory.RecordEvent {
			eventByID[entry.item.ID] = entry
		}
	}
	dropEvent := make(map[string]bool)
	for _, entry := range fused {
		if entry.item.Kind != memory.RecordMemory {
			continue
		}
		for _, src := range entry.item.Sources {
			if ev, ok := eventByID[src.EventID]; ok && ev.item.Content == entry.item.Content {
				dropEvent[src.EventID] = true
			}
		}
	}
	items := make([]memory.SearchItem, 0, len(fused))
	for _, entry := range fused {
		if entry.item.Kind == memory.RecordEvent && dropEvent[entry.item.ID] {
			continue
		}
		items = append(items, entry.item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Score != items[j].Score {
			return items[i].Score > items[j].Score
		}
		if items[i].Kind != items[j].Kind {
			return items[i].Kind == memory.RecordMemory
		}
		return items[i].ID < items[j].ID
	})
	items = reserveFullMatches(items, full, limit)
	return memory.SearchResult{Items: items}, nil
}

func (s *Store) semanticMemoryItems(ctx context.Context, bankID string, active *banks.EmbeddingConfig, queryVec []float32, keys []string, filter map[string]string, timeFilter *memoryTimeFilter) ([]memory.SearchItem, error) {
	query := `
		SELECT m.id, m.kind, m.content, e.vector, m.status, m.valid_from, m.valid_until
		FROM memories m
		JOIN embeddings e
		  ON e.owner_type = 'memory' AND e.owner_id = m.id AND e.bank_id = m.bank_id
		WHERE m.bank_id = ?
		  AND e.model = ?
		  AND e.dim = ?`
	args := []any{bankID, active.Model, active.Dim}
	for _, key := range keys {
		query += `
		  AND EXISTS (
			SELECT 1 FROM record_tags t
			WHERE t.bank_id = m.bank_id AND t.record_type = 'memory'
			  AND t.record_id = m.id AND t.key = ? AND t.value = ?
		  )`
		args = append(args, key, filter[key])
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: semantic memory search: %w", err)
	}
	type scoredMemory struct {
		item  memory.SearchItem
		score float64
	}
	scored := make([]scoredMemory, 0)
	ids := make([]string, 0)
	for rows.Next() {
		var item memory.SearchItem
		var memoryKind sql.NullString
		var blob []byte
		var status string
		var validFrom, validUntil sql.NullString
		if err := rows.Scan(&item.ID, &memoryKind, &item.Content, &blob, &status, &validFrom, &validUntil); err != nil {
			rows.Close()
			return nil, fmt.Errorf("sqlite: scan semantic memory row: %w", err)
		}
		allowed, err := timeFilter.allows(item.ID, status, validFrom, validUntil)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("sqlite: memory %q visibility: %w", item.ID, err)
		}
		if !allowed {
			continue
		}
		vec, err := decodeVector(blob, active.Dim)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("sqlite: memory %q embedding: %w", item.ID, err)
		}
		item.Kind = memory.RecordMemory
		item.MemoryKind = stringFromNull(memoryKind)
		item.Sources = []memory.Source{}
		scored = append(scored, scoredMemory{item: item, score: featureembeddings.Dot(queryVec, vec)})
		ids = append(ids, item.ID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("sqlite: iterate semantic memory rows: %w", err)
	}
	rows.Close()

	sourcesByID, err := s.sourcesByMemoryIDs(ctx, bankID, ids)
	if err != nil {
		return nil, err
	}
	for i := range scored {
		scored[i].item.Sources = sourcesByID[scored[i].item.ID]
		if scored[i].item.Sources == nil {
			scored[i].item.Sources = []memory.Source{}
		}
		scored[i].item.Score = scored[i].score
	}
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].item.ID < scored[j].item.ID
	})
	items := make([]memory.SearchItem, len(scored))
	for i := range scored {
		items[i] = scored[i].item
	}
	return items, nil
}

// GetContext searches memories and events with the hybrid search and packs
// ordered lines "- <content> (fuente: <id>)" into the bank's token budget.
// Items are ordered by score desc, recency desc (memory updated_at or event
// occurred_at), memory before event, then id asc; packing stops before the
// first line that would exceed the budget.
func (s *Store) GetContext(ctx context.Context, bankID string, input memory.ContextInput) (memory.ContextResult, error) {
	result := memory.ContextResult{UsedIDs: []string{}}
	bank, err := s.GetBank(ctx, bankID)
	if err != nil {
		return result, err
	}
	budget := bank.Config.Retrieval.ContextTokens
	if input.Tokens != nil {
		if *input.Tokens <= 0 {
			return result, fmt.Errorf("%w: tokens must be positive", memory.ErrInvalidInput)
		}
		budget = *input.Tokens
	}
	if _, err := resolveAsOf(input.AsOf); err != nil {
		return result, err
	}
	search, err := s.Search(ctx, bankID, memory.SearchInput{Query: input.Query, AsOf: input.AsOf})
	if err != nil {
		return result, err
	}
	if len(search.Items) == 0 {
		return result, nil
	}
	recency, err := s.recencyByItem(ctx, bankID, search.Items)
	if err != nil {
		return result, err
	}
	items := append([]memory.SearchItem(nil), search.Items...)
	sort.Slice(items, func(i, j int) bool {
		if items[i].Score != items[j].Score {
			return items[i].Score > items[j].Score
		}
		ti := recency[items[i].Kind+":"+items[i].ID]
		tj := recency[items[j].Kind+":"+items[j].ID]
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		if items[i].Kind != items[j].Kind {
			return items[i].Kind == memory.RecordMemory
		}
		return items[i].ID < items[j].ID
	})

	lines := make([]string, 0, len(items))
	usedItems := make([]memory.SearchItem, 0, len(items))
	used := 0
	for _, item := range items {
		line := fmt.Sprintf("- %s (fuente: %s)", item.Content, item.ID)
		cost := (utf8.RuneCountInString(line) + 3) / 4
		if used+cost > budget {
			break
		}
		used += cost
		lines = append(lines, line)
		result.UsedIDs = append(result.UsedIDs, item.ID)
		usedItems = append(usedItems, item)
	}
	result.Context = strings.Join(lines, "\n")
	for _, item := range usedItems {
		if item.Kind != memory.RecordMemory {
			continue
		}
		sources, err := s.getMemorySourceDetails(ctx, bankID, item.ID)
		if err != nil {
			return result, err
		}
		chain, err := s.getSupersedesChain(ctx, bankID, item.ID)
		if err != nil {
			return result, err
		}
		result.Lineage = append(result.Lineage, memory.ContextLineage{
			ID:              item.ID,
			Sources:         sources,
			SupersedesChain: chain,
		})
	}
	return result, nil
}

func (s *Store) recencyByItem(ctx context.Context, bankID string, items []memory.SearchItem) (map[string]time.Time, error) {
	out := make(map[string]time.Time, len(items))
	var memoryIDs, eventIDs []string
	for _, item := range items {
		switch item.Kind {
		case memory.RecordMemory:
			memoryIDs = append(memoryIDs, item.ID)
		case memory.RecordEvent:
			eventIDs = append(eventIDs, item.ID)
		}
	}
	load := func(table, column, kind string, ids []string) error {
		if len(ids) == 0 {
			return nil
		}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		args := make([]any, 0, len(ids)+1)
		args = append(args, bankID)
		for _, id := range ids {
			args = append(args, id)
		}
		rows, err := s.db.QueryContext(ctx,
			`SELECT id, `+column+` FROM `+table+` WHERE bank_id = ? AND id IN (`+placeholders+`)`, args...)
		if err != nil {
			return fmt.Errorf("sqlite: load %s recency: %w", kind, err)
		}
		defer rows.Close()
		for rows.Next() {
			var id, ts string
			if err := rows.Scan(&id, &ts); err != nil {
				return fmt.Errorf("sqlite: scan %s recency: %w", kind, err)
			}
			t, err := parseTime(ts)
			if err != nil {
				return fmt.Errorf("sqlite: %s %q recency: %w", kind, id, err)
			}
			out[kind+":"+id] = t
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("sqlite: iterate %s recency: %w", kind, err)
		}
		return nil
	}
	if err := load("memories", "updated_at", memory.RecordMemory, memoryIDs); err != nil {
		return nil, err
	}
	if err := load("events", "occurred_at", memory.RecordEvent, eventIDs); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) searchMemoryItems(ctx context.Context, bankID, queryText string, keys []string, filter map[string]string, timeFilter *memoryTimeFilter) ([]memory.SearchItem, map[string][]memory.Source, error) {
	query := `
		SELECT m.id, m.kind, m.content, -bm25(memories_fts) AS score,
		       m.status, m.valid_from, m.valid_until
		FROM memories_fts
		JOIN memories m ON m.rowid = memories_fts.rowid
		WHERE memories_fts MATCH ?
		  AND m.bank_id = ?`
	args := []any{queryText, bankID}
	for _, key := range keys {
		query += `
		  AND EXISTS (
			SELECT 1 FROM record_tags t
			WHERE t.bank_id = m.bank_id AND t.record_type = 'memory'
			  AND t.record_id = m.id AND t.key = ? AND t.value = ?
		  )`
		args = append(args, key, filter[key])
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("sqlite: lexical memory search: %w", err)
	}
	items := make([]memory.SearchItem, 0)
	ids := make([]string, 0)
	for rows.Next() {
		var item memory.SearchItem
		var memoryKind sql.NullString
		var status string
		var validFrom, validUntil sql.NullString
		if err := rows.Scan(&item.ID, &memoryKind, &item.Content, &item.Score, &status, &validFrom, &validUntil); err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("sqlite: scan memory search row: %w", err)
		}
		allowed, err := timeFilter.allows(item.ID, status, validFrom, validUntil)
		if err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("sqlite: memory %q visibility: %w", item.ID, err)
		}
		if !allowed {
			continue
		}
		item.Kind = memory.RecordMemory
		item.MemoryKind = stringFromNull(memoryKind)
		item.Sources = []memory.Source{}
		items = append(items, item)
		ids = append(ids, item.ID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, fmt.Errorf("sqlite: iterate memory search rows: %w", err)
	}
	rows.Close()

	sourcesByID := make(map[string][]memory.Source)
	if len(ids) > 0 {
		sourcesByID, err = s.sourcesByMemoryIDs(ctx, bankID, ids)
		if err != nil {
			return nil, nil, err
		}
	}
	return items, sourcesByID, nil
}

func (s *Store) searchEventItems(ctx context.Context, bankID, queryText string, keys []string, filter map[string]string) ([]memory.SearchItem, error) {
	query := `
		SELECT e.id, e.content, -bm25(events_fts) AS score
		FROM events_fts
		JOIN events e ON e.rowid = events_fts.rowid
		WHERE events_fts MATCH ?
		  AND e.bank_id = ?`
	args := []any{queryText, bankID}
	for _, key := range keys {
		query += `
		  AND EXISTS (
			SELECT 1 FROM record_tags t
			WHERE t.bank_id = e.bank_id AND t.record_type = 'event'
			  AND t.record_id = e.id AND t.key = ? AND t.value = ?
		  )`
		args = append(args, key, filter[key])
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: lexical event search: %w", err)
	}
	defer rows.Close()
	items := make([]memory.SearchItem, 0)
	for rows.Next() {
		item := memory.SearchItem{
			Kind:       memory.RecordEvent,
			MemoryKind: nil,
			Sources:    []memory.Source{},
		}
		if err := rows.Scan(&item.ID, &item.Content, &item.Score); err != nil {
			return nil, fmt.Errorf("sqlite: scan event search row: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate event search rows: %w", err)
	}
	return items, nil
}

func (s *Store) sourcesByMemoryIDs(ctx context.Context, bankID string, ids []string) (map[string][]memory.Source, error) {
	out := make(map[string][]memory.Source, len(ids))
	for _, id := range ids {
		out[id] = make([]memory.Source, 0)
	}
	if len(ids) == 0 {
		return out, nil
	}
	const batchSize = 500
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batch := ids[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",")
		args := make([]any, 0, len(batch)+1)
		args = append(args, bankID)
		for _, id := range batch {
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
		for rows.Next() {
			var memoryID string
			var src memory.Source
			var quote sql.NullString
			if err := rows.Scan(&memoryID, &src.EventID, &src.Role, &quote); err != nil {
				rows.Close()
				return nil, fmt.Errorf("sqlite: scan memory source: %w", err)
			}
			src.Quote = stringFromNull(quote)
			out[memoryID] = append(out[memoryID], src)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("sqlite: iterate memory sources: %w", err)
		}
		rows.Close()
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
