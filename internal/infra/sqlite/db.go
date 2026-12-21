package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	sqlitedrv "modernc.org/sqlite"
)

// Immediate write transactions wait on busy_timeout instead of failing when a
// deferred read transaction would need to upgrade its snapshot.
const dsnPragmas = "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate"

const openRetryTimeout = 30 * time.Second

// Open opens the SQLite database at path with WAL, foreign keys and a 5000ms
// busy timeout applied to every pooled connection.
func Open(path string) (*sql.DB, error) {
	if path == "" {
		return nil, fmt.Errorf("sqlite: empty database path")
	}
	ctx, cancel := context.WithTimeout(context.Background(), openRetryTimeout)
	defer cancel()

	var db *sql.DB
	err := retryBusy(ctx, func() error {
		candidate, err := sql.Open("sqlite", path+dsnPragmas)
		if err != nil {
			return fmt.Errorf("sqlite: open %q: %w", path, err)
		}
		if err := candidate.PingContext(ctx); err != nil {
			_ = candidate.Close()
			return fmt.Errorf("sqlite: open %q: %w", path, err)
		}
		db = candidate
		return nil
	})
	if err != nil {
		return nil, err
	}
	return db, nil
}

func isBusyError(err error) bool {
	if err == nil {
		return false
	}
	var sqliteErr *sqlitedrv.Error
	if errors.As(err, &sqliteErr) {
		code := sqliteErr.Code() & 0xff
		// SQLITE_BUSY = 5, SQLITE_LOCKED = 6.
		if code == 5 || code == 6 {
			return true
		}
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "database is locked") ||
		strings.Contains(msg, "database table is locked") ||
		strings.Contains(msg, "sqlite_busy") ||
		strings.Contains(msg, "sqlite_locked")
}

func retryBusy(ctx context.Context, fn func() error) error {
	const (
		initialDelay = 10 * time.Millisecond
		maxDelay     = 250 * time.Millisecond
	)
	delay := initialDelay
	for {
		err := fn()
		if err == nil || !isBusyError(err) {
			return err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("%w: %w", ctx.Err(), err)
		case <-timer.C:
		}
		if delay < maxDelay {
			delay *= 2
			if delay > maxDelay {
				delay = maxDelay
			}
		}
	}
}

func withImmediateTx(ctx context.Context, db *sql.DB, fn func(*sql.Conn) error) error {
	return retryBusy(ctx, func() error {
		conn, err := db.Conn(ctx)
		if err != nil {
			return fmt.Errorf("sqlite: acquire connection: %w", err)
		}
		defer conn.Close()

		if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
			return fmt.Errorf("sqlite: begin immediate transaction: %w", err)
		}
		committed := false
		defer func() {
			if committed {
				return
			}
			rollbackCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _ = conn.ExecContext(rollbackCtx, `ROLLBACK`)
		}()

		if err := fn(conn); err != nil {
			return err
		}
		if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
			return fmt.Errorf("sqlite: commit transaction: %w", err)
		}
		committed = true
		return nil
	})
}
