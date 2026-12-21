package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"
	"time"

	"openlore/internal/features/memory"
)

func TestConcurrentEnsureBankCreatesOneBankAndAllWritesLandThere(t *testing.T) {
	path := openFreshPath(t)
	setup, err := Open(path)
	if err != nil {
		t.Fatalf("Open setup: %v", err)
	}
	if _, err := Migrate(context.Background(), setup); err != nil {
		_ = setup.Close()
		t.Fatalf("Migrate setup: %v", err)
	}
	if err := setup.Close(); err != nil {
		t.Fatalf("close setup db: %v", err)
	}

	const workers = 8
	const iterations = 12
	handles := make([]*sql.DB, workers)
	stores := make([]*Store, workers)
	for i := range handles {
		db, err := Open(path)
		if err != nil {
			t.Fatalf("Open worker %d: %v", i, err)
		}
		handles[i] = db
		stores[i] = NewStore(db)
	}
	t.Cleanup(func() {
		for _, db := range handles {
			_ = db.Close()
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	for iter := 0; iter < iterations; iter++ {
		name := fmt.Sprintf("shared-bank-%02d", iter)
		start := make(chan struct{})
		ids := make([]string, workers)
		errs := make([]error, workers)
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(worker int) {
				defer wg.Done()
				<-start
				id, err := stores[worker].EnsureBank(ctx, name)
				ids[worker] = id
				errs[worker] = err
			}(i)
		}
		close(start)
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("iteration %d worker %d EnsureBank: %v", iter, i, err)
			}
			if ids[i] != ids[0] {
				t.Fatalf("iteration %d EnsureBank ids differ: %v", iter, ids)
			}
		}

		// New banks default to hybrid; clear the config once so these lexical
		// writes do not require an embedder.
		if err := stores[0].SetEmbeddingConfig(ctx, ids[0], "", 0); err != nil {
			t.Fatalf("iteration %d clear embedding config: %v", iter, err)
		}

		// Each worker writes through its own connection using the returned bank id.
		wg = sync.WaitGroup{}
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(worker int) {
				defer wg.Done()
				if _, err := stores[worker].Remember(ctx, ids[worker], memory.RememberInput{
					Content: fmt.Sprintf("write from worker %d iteration %d", worker, iter),
					Kind:    "fact",
				}); err != nil {
					errs[worker] = err
				}
			}(i)
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("iteration %d worker %d Remember: %v", iter, i, err)
			}
		}

		var bankRows, eventRows int
		if err := stores[0].DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM banks WHERE name = ?`, name).Scan(&bankRows); err != nil {
			t.Fatalf("iteration %d count banks: %v", iter, err)
		}
		if bankRows != 1 {
			t.Fatalf("iteration %d banks rows for %q = %d, want 1", iter, name, bankRows)
		}
		if err := stores[0].DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM events WHERE bank_id = ?`, ids[0]).Scan(&eventRows); err != nil {
			t.Fatalf("iteration %d count events: %v", iter, err)
		}
		if eventRows != workers {
			t.Fatalf("iteration %d events in bank %q = %d, want %d", iter, ids[0], eventRows, workers)
		}
		var otherEvents int
		if err := stores[0].DB().QueryRowContext(ctx,
			`SELECT COUNT(*) FROM events e JOIN banks b ON b.id = e.bank_id WHERE b.name = ? AND e.bank_id <> ?`,
			name, ids[0]).Scan(&otherEvents); err != nil {
			t.Fatalf("iteration %d count split events: %v", iter, err)
		}
		if otherEvents != 0 {
			t.Fatalf("iteration %d found %d events in a duplicate bank", iter, otherEvents)
		}
	}
}

func TestConcurrentMigrateSameFreshDB(t *testing.T) {
	const workers = 8
	const iterations = 5
	for iter := 0; iter < iterations; iter++ {
		path := openFreshPath(t)
		start := make(chan struct{})
		applied := make([]int, workers)
		errs := make([]error, workers)
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(worker int) {
				defer wg.Done()
				<-start
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				db, err := Open(path)
				if err != nil {
					errs[worker] = fmt.Errorf("Open: %w", err)
					return
				}
				defer db.Close()
				n, err := Migrate(ctx, db)
				applied[worker] = n
				errs[worker] = err
			}(i)
		}
		close(start)
		wg.Wait()

		successes := 0
		for i, err := range errs {
			if err != nil {
				t.Fatalf("iteration %d worker %d failed: %v", iter, i, err)
			}
			if applied[i] == 1 {
				successes++
			} else if applied[i] != 0 {
				t.Fatalf("iteration %d worker %d applied = %d, want 0 or 1", iter, i, applied[i])
			}
		}
		if successes != 1 {
			t.Fatalf("iteration %d workers reporting applied=1: %d, want exactly 1 (applied=%v)", iter, successes, applied)
		}

		verify, err := Open(path)
		if err != nil {
			t.Fatalf("iteration %d open verifier: %v", iter, err)
		}
		var migrations, banksTable int
		if err := verify.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil {
			_ = verify.Close()
			t.Fatalf("iteration %d count schema_migrations: %v", iter, err)
		}
		if migrations != 1 {
			_ = verify.Close()
			t.Fatalf("iteration %d schema_migrations rows = %d, want 1", iter, migrations)
		}
		if err := verify.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'banks'`).Scan(&banksTable); err != nil {
			_ = verify.Close()
			t.Fatalf("iteration %d check banks table: %v", iter, err)
		}
		if banksTable != 1 {
			_ = verify.Close()
			t.Fatalf("iteration %d banks table count = %d, want 1", iter, banksTable)
		}
		if err := verify.Close(); err != nil {
			t.Fatalf("iteration %d close verifier: %v", iter, err)
		}
	}
}

func openFreshPath(t *testing.T) string {
	t.Helper()
	return t.TempDir() + "/concurrent.db"
}
