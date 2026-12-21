package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/oklog/ulid/v2"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
)

// Store implements the feature repositories over a SQLite database.
type Store struct {
	db       *sql.DB
	embedder featureembeddings.Embedder
}

// StoreOption configures optional Store dependencies.
type StoreOption func(*Store)

// WithEmbedder configures the embedder used for banks with an active embedding
// config.
func WithEmbedder(embedder featureembeddings.Embedder) StoreOption {
	return func(s *Store) { s.embedder = embedder }
}

func NewStore(db *sql.DB, opts ...StoreOption) *Store {
	s := &Store{db: db}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

// SetEmbedder replaces the embedder used for banks with an active embedding
// config.
func (s *Store) SetEmbedder(embedder featureembeddings.Embedder) {
	s.embedder = embedder
}

// DB exposes the underlying handle for transactions owned by callers.
func (s *Store) DB() *sql.DB {
	return s.db
}

type dbtx interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func newID() string {
	return ulid.Make().String()
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse timestamp %q: %w", s, err)
	}
	return t.UTC(), nil
}

func nullableString(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullableFloat64(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullableTime(v *time.Time) any {
	if v == nil {
		return nil
	}
	return formatTime(*v)
}

func copyFloat64Ptr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	f := *v
	return &f
}

func copyStringPtr(v *string) *string {
	if v == nil {
		return nil
	}
	s := *v
	return &s
}

func copyTimePtrUTC(v *time.Time) *time.Time {
	if v == nil {
		return nil
	}
	t := v.UTC()
	return &t
}

func stringFromNull(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	s := ns.String
	return &s
}

func floatFromNull(nf sql.NullFloat64) *float64 {
	if !nf.Valid {
		return nil
	}
	f := nf.Float64
	return &f
}

func timeFromNull(ns sql.NullString) (*time.Time, error) {
	if !ns.Valid {
		return nil, nil
	}
	t, err := parseTime(ns.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func bankExists(ctx context.Context, q dbtx, bankID string) error {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM banks WHERE id = ?`, bankID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %q", banks.ErrNotFound, bankID)
	}
	if err != nil {
		return fmt.Errorf("sqlite: check bank %q: %w", bankID, err)
	}
	return nil
}

func rollbackTx(tx *sql.Tx) {
	_ = tx.Rollback()
}
