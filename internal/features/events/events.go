package events

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound     = errors.New("event not found")
	ErrInvalidInput = errors.New("invalid event input")
)

const (
	// TypeRemember is the event_type used by memory_remember without a kind
	// (and as the source event when a memory is created).
	TypeRemember = "remember"
	// TypeFeedback is the event_type used by memory_record_feedback.
	TypeFeedback = "feedback"
)

type Event struct {
	ID             string     `json:"id"`
	BankID         string     `json:"bank_id"`
	EventType      string     `json:"event_type"`
	Actor          *string    `json:"actor,omitempty"`
	Content        string     `json:"content"`
	OccurredAt     time.Time  `json:"occurred_at"`
	RecordedAt     time.Time  `json:"recorded_at"`
	Source         *string    `json:"source,omitempty"`
	MetadataJSON   *string    `json:"metadata_json,omitempty"`
	RetentionUntil *time.Time `json:"retention_until,omitempty"`
}

type InsertInput struct {
	EventType      string
	Actor          *string
	Content        string
	OccurredAt     time.Time
	RecordedAt     time.Time
	Source         *string
	MetadataJSON   *string
	RetentionUntil *time.Time
}

type Repository interface {
	InsertEvent(ctx context.Context, bankID string, input InsertInput) (Event, error)
	GetEvent(ctx context.Context, bankID, eventID string) (Event, error)
	// DeleteEvent deletes the event, its tags and memory_sources, removes its
	// FTS row and retracts memories left with zero sources.
	DeleteEvent(ctx context.Context, bankID, eventID string) error
	// PurgeExpired deletes events with retention_until <= now using the same
	// delete path as DeleteEvent.
	PurgeExpired(ctx context.Context, bankID string, now time.Time) (int, error)
}
