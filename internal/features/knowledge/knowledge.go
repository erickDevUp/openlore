package knowledge

import (
	"context"
	"errors"
)

var (
	ErrInvalidInput = errors.New("invalid knowledge input")
)

const (
	StatusActive = "active"
)

// AddInput is the kb_add contract. Source identifies the document within a
// bank; re-adding the same source replaces its chunks and bumps the version.
type AddInput struct {
	Source  string            `json:"source"`
	Title   *string           `json:"title,omitempty"`
	Content string            `json:"content"`
	Tags    map[string]string `json:"tags,omitempty"`
}

// AddResult is kb_add's payload.
type AddResult struct {
	DocumentID string `json:"document_id"`
	Chunks     int    `json:"chunks"`
	Status     string `json:"status"`
}

// RemoveInput is the kb_remove contract: exactly one of ID or Source.
type RemoveInput struct {
	ID     string `json:"id,omitempty"`
	Source string `json:"source,omitempty"`
}

// RemoveResult is kb_remove's payload; removing an unknown record returns
// Removed false without error.
type RemoveResult struct {
	Removed bool `json:"removed"`
}

// SearchInput is the kb_search contract. Limit nil uses the bank's
// retrieval.top_k; explicit values <= 0 are invalid.
type SearchInput struct {
	Query string            `json:"query"`
	Tags  map[string]string `json:"tags,omitempty"`
	Limit *int              `json:"limit,omitempty"`
}

// SearchItem is one kb_search result. HeadingPath and Title are null when the
// chunk/document has none.
type SearchItem struct {
	DocumentID  string  `json:"document_id"`
	Source      string  `json:"source"`
	Title       *string `json:"title"`
	HeadingPath *string `json:"heading_path"`
	Text        string  `json:"text"`
	Score       float64 `json:"score"`
}

// SearchResult is kb_search's payload: {"items":[...]}. Items is always a
// non-nil array.
type SearchResult struct {
	Items []SearchItem `json:"items"`
}

// Service is the knowledge-base contract.
type Service interface {
	AddDocument(ctx context.Context, bankID string, input AddInput) (AddResult, error)
	RemoveDocument(ctx context.Context, bankID string, input RemoveInput) (RemoveResult, error)
	SearchKB(ctx context.Context, bankID string, input SearchInput) (SearchResult, error)
}
