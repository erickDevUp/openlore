package memory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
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

	TargetMemory = "memory"
	TargetEvent  = "event"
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

// MemoryDetail is memory_read's output: full memory row plus tags and sources.
type MemoryDetail struct {
	Memory
	Tags    map[string]string `json:"tags"`
	Sources []SourceDetail    `json:"sources"`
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
}

type SearchItem struct {
	ID      string   `json:"id"`
	Kind    *string  `json:"kind"`
	Content string   `json:"content"`
	Sources []Source `json:"sources"`
	Score   float64  `json:"score"`
}

type SearchResult struct {
	Items []SearchItem `json:"items"`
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
	ReadMemory(ctx context.Context, bankID, memoryID string) (MemoryDetail, error)
	SearchLexical(ctx context.Context, bankID string, input SearchInput) (SearchResult, error)
	RecordFeedback(ctx context.Context, bankID string, input FeedbackInput) (FeedbackResult, error)
}
