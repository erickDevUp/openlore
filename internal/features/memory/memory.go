package memory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"openlore/internal/features/events"
)

var (
	ErrNotFound               = errors.New("memory not found")
	ErrInvalidInput           = errors.New("invalid memory input")
	ErrSourceNotFound         = errors.New("source event not found")
	ErrFeedbackTargetNotFound = errors.New("feedback target not found")
)

const (
	StatusActive     = "active"
	StatusSuperseded = "superseded"
	StatusRetracted  = "retracted"
	StatusExpired    = "expired"

	RoleEvidence    = "evidence"
	RoleContradicts = "contradicts"

	// RecordMemory and RecordEvent identify the record type of a
	// memory_search item or memory_read result.
	RecordMemory = "memory"
	RecordEvent  = "event"

	TargetMemory = RecordMemory
	TargetEvent  = RecordEvent
)

func ValidStatus(status string) bool {
	switch status {
	case StatusActive, StatusSuperseded, StatusRetracted, StatusExpired:
		return true
	default:
		return false
	}
}

func ValidRole(role string) bool {
	return role == RoleEvidence || role == RoleContradicts
}

// Memory mirrors all columns of the memories table.
type Memory struct {
	ID           string     `json:"id"`
	BankID       string     `json:"bank_id"`
	Kind         *string    `json:"kind"`
	Content      string     `json:"content"`
	Status       string     `json:"status"`
	Confidence   *float64   `json:"confidence"`
	ValidFrom    *time.Time `json:"valid_from"`
	ValidUntil   *time.Time `json:"valid_until"`
	SupersedesID *string    `json:"supersedes_id"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	MetadataJSON *string    `json:"metadata_json"`
}

// Source is the provenance reference carried in lexical search results.
type Source struct {
	EventID string  `json:"event_id"`
	Role    string  `json:"role"`
	Quote   *string `json:"quote"`
}

// SourceDetail adds the useful fields of the source event for memory_read.
type SourceDetail struct {
	Source
	EventType       string    `json:"event_type"`
	EventContent    string    `json:"event_content"`
	EventOccurredAt time.Time `json:"event_occurred_at"`
}

// SupersedesEntry is one ancestor memory in a supersedes chain, carrying its
// own validity window and provenance sources so an answer can be traced to
// original events.
type SupersedesEntry struct {
	ID           string         `json:"id"`
	Kind         *string        `json:"kind"`
	Content      string         `json:"content"`
	Status       string         `json:"status"`
	ValidFrom    *time.Time     `json:"valid_from"`
	ValidUntil   *time.Time     `json:"valid_until"`
	SupersedesID *string        `json:"supersedes_id"`
	Sources      []SourceDetail `json:"sources"`
}

// MemoryDetail is memory_read's memory payload: full memory row plus tags,
// sources and the supersedes chain. SupersedesChain holds the ancestor
// memories from oldest to newest (excluding this memory) and is never nil.
// Its JSON shape is the flattened Memory fields plus:
//
//	"tags": {"key": "value", ...},
//	"sources": [{"event_id","role","quote","event_type","event_content","event_occurred_at"}],
//	"supersedes_chain": [{"id","kind","content","status","valid_from","valid_until","supersedes_id","sources"}]
type MemoryDetail struct {
	Memory
	Tags            map[string]string `json:"tags"`
	Sources         []SourceDetail    `json:"sources"`
	SupersedesChain []SupersedesEntry `json:"supersedes_chain"`
}

// EventDetail is memory_read's event payload: the full events row plus its
// own record_tags.
type EventDetail struct {
	events.Event
	Tags map[string]string `json:"tags"`
}

// ReadResult is memory_read's discriminated result. Exactly one of Memory or
// Event is set, and RecordType is "memory" or "event". Exact JSON shapes
// (flattened, with record_type added as discriminator):
//
//	{"record_type":"memory", ...MemoryDetail fields...}
//	{"record_type":"event", ...event row fields..., "tags":{...}}
type ReadResult struct {
	RecordType string        `json:"record_type"`
	Memory     *MemoryDetail `json:"memory,omitempty"`
	Event      *EventDetail  `json:"event,omitempty"`
}

func (r ReadResult) MarshalJSON() ([]byte, error) {
	switch r.RecordType {
	case RecordMemory:
		if r.Memory == nil {
			return nil, fmt.Errorf("memory: memory read result has no memory payload")
		}
		return json.Marshal(struct {
			RecordType string `json:"record_type"`
			*MemoryDetail
		}{RecordType: RecordMemory, MemoryDetail: r.Memory})
	case RecordEvent:
		if r.Event == nil {
			return nil, fmt.Errorf("memory: event read result has no event payload")
		}
		return json.Marshal(struct {
			RecordType string `json:"record_type"`
			*EventDetail
		}{RecordType: RecordEvent, EventDetail: r.Event})
	default:
		return nil, fmt.Errorf("memory: read result has invalid record type %q", r.RecordType)
	}
}

type NewSource struct {
	EventID string
	Role    string
	Quote   *string
}

// InsertInput is the repository-level memory insert contract.
type InsertInput struct {
	Kind         *string
	Content      string
	Status       string
	Confidence   *float64
	ValidFrom    *time.Time
	ValidUntil   *time.Time
	SupersedesID *string
	MetadataJSON *string
	Sources      []NewSource
	Tags         map[string]string
}

type RememberInput struct {
	Content string
	Kind    string
	Tags    map[string]string
}

type RememberResult struct {
	EventIDs []string `json:"event_ids"`
}

type SearchInput struct {
	Query string
	Tags  map[string]string
	// Limit nil uses the bank's retrieval.top_k; explicit values <= 0 are invalid.
	Limit *int
	// AsOf nil retrieves memories valid now with status active. When set,
	// memories whose validity window covers AsOf are returned, excluding
	// superseded memories whose replacement is effective by AsOf and always
	// excluding retracted/expired memories.
	AsOf *time.Time
}

// SearchItem is one memory_search result. Kind is the record type ("memory"
// or "event"), not the memory's own kind. MemoryKind carries memories.kind
// only for kind="memory" and is null for events. Sources carries the
// memory_sources provenance for memory items and is always [] for event items.
// Score is higher-is-better (-bm25 from the item's FTS5 table). Exact JSON:
//
//	{"id":"...","kind":"memory"|"event","memory_kind":"fact"|null,
//	 "content":"...","sources":[{"event_id":"...","role":"...","quote":null}],
//	 "score":1.23}
type SearchItem struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	MemoryKind *string  `json:"memory_kind"`
	Content    string   `json:"content"`
	Sources    []Source `json:"sources"`
	Score      float64  `json:"score"`
}

// SearchResult is memory_search's payload: {"items":[...]}. Items is always a
// non-nil array ({"items":[]} for an empty query or no matches).
type SearchResult struct {
	Items []SearchItem `json:"items"`
}

// ContextInput is memory_get_context's contract. Tokens nil uses the bank's
// retrieval.context_tokens; explicit values <= 0 are invalid. AsOf follows
// SearchInput.AsOf semantics.
type ContextInput struct {
	Query  string     `json:"query"`
	Tokens *int       `json:"tokens,omitempty"`
	AsOf   *time.Time `json:"as_of,omitempty"`
}

// ContextLineage exposes provenance for one memory included in context: its
// sources and its supersedes chain (oldest to newest, excluding itself).
type ContextLineage struct {
	ID              string            `json:"id"`
	Sources         []SourceDetail    `json:"sources"`
	SupersedesChain []SupersedesEntry `json:"supersedes_chain"`
}

// ContextResult is memory_get_context's payload: newline-joined lines of the
// form "- <content> (fuente: <id>)" and the ids included in order. UsedIDs is
// always a non-nil array. Lineage carries provenance for included memories in
// UsedIDs order and is omitted when no memory is included.
type ContextResult struct {
	Context string           `json:"context"`
	UsedIDs []string         `json:"used_ids"`
	Lineage []ContextLineage `json:"lineage,omitempty"`
}

// Rating is a feedback rating stored as text. JSON input may be a non-empty
// string or a JSON number (stored using its JSON numeric text); null, booleans,
// objects, arrays and empty/whitespace-only strings are rejected.
type Rating string

func (r *Rating) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return fmt.Errorf("%w: rating must be a non-empty string or number", ErrInvalidInput)
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("%w: rating: %v", ErrInvalidInput, err)
		}
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("%w: rating must be non-empty", ErrInvalidInput)
		}
		*r = Rating(s)
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return fmt.Errorf("%w: rating: %v", ErrInvalidInput, err)
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return fmt.Errorf("%w: rating must be a single value", ErrInvalidInput)
	}
	num, ok := v.(json.Number)
	if !ok {
		return fmt.Errorf("%w: rating must be a non-empty string or number", ErrInvalidInput)
	}
	*r = Rating(num.String())
	return nil
}

func (r Rating) Validate() error {
	if strings.TrimSpace(string(r)) == "" {
		return fmt.Errorf("%w: rating must be non-empty", ErrInvalidInput)
	}
	return nil
}

// FeedbackInput is the memory_record_feedback contract. TargetType must be
// "memory" or "event"; TargetID must reference an existing row in the same
// bank; TargetType/TargetID/Rating become event tags. Rating validation lives
// in Rating.Validate: non-empty text or JSON number, stored as text; null,
// booleans, objects, arrays and blank strings are rejected.
type FeedbackInput struct {
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	Rating     Rating `json:"rating"`
	Comment    string `json:"comment,omitempty"`
}

type FeedbackResult struct {
	EventID string `json:"event_id"`
}

type Repository interface {
	InsertMemory(ctx context.Context, bankID string, input InsertInput) (Memory, error)
	DeleteMemory(ctx context.Context, bankID, memoryID string) error
}

type Service interface {
	Remember(ctx context.Context, bankID string, input RememberInput) (RememberResult, error)
	// Read resolves an id as a memory or a raw event in the bank.
	Read(ctx context.Context, bankID, recordID string) (ReadResult, error)
	ReadMemory(ctx context.Context, bankID, memoryID string) (MemoryDetail, error)
	SearchLexical(ctx context.Context, bankID string, input SearchInput) (SearchResult, error)
	// Search is the MCP-facing hybrid search: lexical-only when the bank has no
	// active embedding model, lexical+semantic RRF fusion otherwise.
	Search(ctx context.Context, bankID string, input SearchInput) (SearchResult, error)
	// GetContext returns packed context lines for a query within a token budget.
	GetContext(ctx context.Context, bankID string, input ContextInput) (ContextResult, error)
	RecordFeedback(ctx context.Context, bankID string, input FeedbackInput) (FeedbackResult, error)
}
