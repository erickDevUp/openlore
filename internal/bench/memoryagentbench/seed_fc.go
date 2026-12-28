package memoryagentbench

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"openlore/internal/features/banks"
	"openlore/internal/features/events"
	"openlore/internal/features/memory"
	"openlore/internal/infra/sqlite"
)

// FCSeedFixture holds one seeded FactConsolidation bank and its identity map.
type FCSeedFixture struct {
	Depth          string
	Dir            string
	DBPath         string
	BankID         string
	MemoryBySerial map[int]string
	EventBySerial  map[int]string
	SeedSeconds    float64
	DBBytes        int64
}

// seedFCBank creates a fresh SQLite bank with lexical config (no embedder),
// inserts one neutral source event + one tagged memory per fact in serial
// order, and links supersession chains via supersedes_id/status. The caller
// reindexes active and superseded memories with the binary when hybrid retrieval is needed.
func seedFCBank(ctx context.Context, workDir string, plan FCSeedPlan) (*FCSeedFixture, error) {
	dir, err := newTempDir(workDir, "openlore-mab-fc-"+plan.Depth+"-")
	if err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dir, "openlore.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("fc seed open db: %w", err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = db.Close()
		}
	}()
	if _, err := sqlite.Migrate(ctx, db); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("fc seed migrate: %w", err)
	}
	store := sqlite.NewStore(db)
	bankID, err := store.EnsureBank(ctx, "default")
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("fc seed ensure bank: %w", err)
	}
	cfg := banks.DefaultConfig()
	cfg.ApplyDefaults()
	cfg.Embedding = nil
	if err := store.UpdateBankConfig(ctx, bankID, cfg); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("fc seed lexical bank config: %w", err)
	}

	fixture := &FCSeedFixture{
		Depth:          plan.Depth,
		Dir:            dir,
		DBPath:         dbPath,
		BankID:         bankID,
		MemoryBySerial: make(map[int]string, len(plan.Facts)),
		EventBySerial:  make(map[int]string, len(plan.Facts)),
	}
	kind := "fact"
	start := time.Now()
	for _, fact := range plan.Facts {
		ev, err := store.InsertEvent(ctx, bankID, events.InsertInput{
			EventType: events.TypeRemember,
			Content:   fmt.Sprintf("fact provenance serial %d", fact.Serial),
		})
		if err != nil {
			_ = os.RemoveAll(dir)
			return nil, fmt.Errorf("fc seed serial %d event: %w", fact.Serial, err)
		}
		tags := map[string]string{"fact_serial": strconv.Itoa(fact.Serial)}
		// Tag the source event too (harmless; event content stays neutral so the
		// event never leaks a superseded fact through FTS).
		var supID *string
		if fact.SupersedesSerial != nil {
			prev, ok := fixture.MemoryBySerial[*fact.SupersedesSerial]
			if !ok {
				_ = os.RemoveAll(dir)
				return nil, fmt.Errorf("fc seed serial %d: supersedes %d not seeded", fact.Serial, *fact.SupersedesSerial)
			}
			supID = &prev
		}
		inserted, err := store.InsertMemory(ctx, bankID, memory.InsertInput{
			Kind:         &kind,
			Content:      fact.Sentence,
			Status:       fact.Status,
			SupersedesID: supID,
			Sources:      []memory.NewSource{{EventID: ev.ID, Role: memory.RoleEvidence}},
			Tags:         tags,
		})
		if err != nil {
			_ = os.RemoveAll(dir)
			return nil, fmt.Errorf("fc seed serial %d memory: %w", fact.Serial, err)
		}
		fixture.EventBySerial[fact.Serial] = ev.ID
		fixture.MemoryBySerial[fact.Serial] = inserted.ID
	}
	fixture.SeedSeconds = time.Since(start).Seconds()
	if err := db.Close(); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("fc seed close db: %w", err)
	}
	closed = true
	fixture.DBBytes = fileBytes(dbPath)
	return fixture, nil
}

// copyFixtureDB copies the closed SQLite database files into a new temp dir so
// a second system can query the exact same fixture (used for the broken
// supersession-off negative control).
func copyFixtureDB(workDir string, src *FCSeedFixture) (*FCSeedFixture, error) {
	dir, err := newTempDir(workDir, "openlore-mab-fc-copy-")
	if err != nil {
		return nil, err
	}
	dstPath := filepath.Join(dir, "openlore.db")
	for _, suffix := range []string{"", "-wal", "-shm"} {
		data, err := os.ReadFile(src.DBPath + suffix)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			_ = os.RemoveAll(dir)
			return nil, err
		}
		if err := os.WriteFile(dstPath+suffix, data, 0o644); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
	}
	copyFixture := *src
	copyFixture.Dir = dir
	copyFixture.DBPath = dstPath
	copyFixture.SeedSeconds = 0
	copyFixture.DBBytes = fileBytes(dstPath)
	return &copyFixture, nil
}
