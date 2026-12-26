package recalleval

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/features/memory"
	"openlore/internal/features/tags"
	"openlore/internal/infra/sqlite"
)

const (
	SystemB      = "B"
	SystemC      = "C"
	SystemBroken = "broken"
	SearchLimit  = 8
)

// MessageRef is one hit in score.py's hits format.
type MessageRef struct {
	SessionID string `json:"session_id"`
	Message   int    `json:"message"`
}

// HitLine is one line of a hits JSONL file in score.py's format.
type HitLine struct {
	ID    string         `json:"id"`
	Hits  [][]MessageRef `json:"hits"`
	Chars int            `json:"chars"`
}

// SystemRunConfig configures one measured run of one system over one set.
type SystemRunConfig struct {
	System    string
	Hybrid    bool
	Embedder  featureembeddings.Embedder
	Set       SetSpec
	Questions []Question
	Messages  []MessageRecord
	Repeat    int
	WorkDir   string
	HitsPath  string
	KeepDB    bool
	Logf      func(format string, args ...any)
}

// SystemRunResult holds the observed metrics and resources of one repeat.
type SystemRunResult struct {
	System           string        `json:"system"`
	Set              string        `json:"set"`
	Repeat           int           `json:"repeat"`
	Questions        int           `json:"questions"`
	MessagesIngested int           `json:"messages_ingested"`
	SetupSeconds     float64       `json:"setup_seconds"`
	IngestSeconds    float64       `json:"ingest_seconds"`
	IngestPerSecond  float64       `json:"ingest_per_second"`
	QuerySeconds     float64       `json:"query_seconds"`
	RuntimeSeconds   float64       `json:"runtime_seconds"`
	LatencyMeanMs    float64       `json:"search_latency_mean_ms"`
	LatencyP50Ms     float64       `json:"search_latency_p50_ms"`
	LatencyP95Ms     float64       `json:"search_latency_p95_ms"`
	PeakRSSBytes     int64         `json:"peak_rss_bytes"`
	DBSizeBytes      int64         `json:"db_size_bytes"`
	HitsPath         string        `json:"hits_path"`
	HitsSHA256       string        `json:"hits_sha256"`
	ScorePyOK        bool          `json:"score_py_ok"`
	ScorePyError     string        `json:"score_py_error,omitempty"`
	ScorePyTextPath  string        `json:"score_py_text_path,omitempty"`
	Score            *ScoreMetrics `json:"score,omitempty"`
	GoScore          *GoScore      `json:"go_score,omitempty"`
	CharStats        CharStats     `json:"char_stats"`
}

func (c *SystemRunConfig) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
	}
}

// RunSystem ingests the set's messages into a fresh isolated SQLite bank,
// asks every question once verbatim with limit=8, maps hits to messages via
// record tags, and writes a score.py-format hits JSONL.
func RunSystem(ctx context.Context, cfg SystemRunConfig) (*SystemRunResult, error) {
	started := time.Now()
	if strings.TrimSpace(cfg.WorkDir) == "" {
		return nil, fmt.Errorf("recall-eval: work dir must be non-empty")
	}
	if err := os.MkdirAll(cfg.WorkDir, 0o755); err != nil {
		return nil, fmt.Errorf("recall-eval: create work dir: %w", err)
	}
	if cfg.HitsPath != "" {
		if err := os.MkdirAll(filepath.Dir(cfg.HitsPath), 0o755); err != nil {
			return nil, fmt.Errorf("recall-eval: create hits dir: %w", err)
		}
	}
	tmpDir, err := os.MkdirTemp(cfg.WorkDir, "recall-eval-"+cfg.Set.Name+"-"+cfg.System+"-")
	if err != nil {
		return nil, fmt.Errorf("recall-eval: create temp dir: %w", err)
	}
	if !cfg.KeepDB {
		defer os.RemoveAll(tmpDir)
	}
	dbPath := filepath.Join(tmpDir, "recall-eval.db")
	db, err := openScratchDB(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("recall-eval: open db: %w", err)
	}
	defer db.Close()
	var store *sqlite.Store
	if cfg.Hybrid {
		if cfg.Embedder == nil {
			return nil, fmt.Errorf("recall-eval: hybrid system %s requires an embedder", cfg.System)
		}
		store = sqlite.NewStore(db, sqlite.WithEmbedder(cfg.Embedder))
	} else {
		store = sqlite.NewStore(db)
	}
	bankName := fmt.Sprintf("recall-eval-%s-%s-r%d", cfg.Set.Name, cfg.System, cfg.Repeat)
	bankID, err := store.EnsureBank(ctx, bankName)
	if err != nil {
		return nil, fmt.Errorf("recall-eval: ensure bank: %w", err)
	}
	bankCfg := banks.DefaultConfig()
	bankCfg.ApplyDefaults()
	if cfg.Hybrid {
		bankCfg.Embedding = &banks.EmbeddingConfig{Model: cfg.Embedder.Model(), Dim: cfg.Embedder.Dim()}
	} else {
		bankCfg.Embedding = nil
	}
	if err := store.UpdateBankConfig(ctx, bankID, bankCfg); err != nil {
		return nil, fmt.Errorf("recall-eval: configure bank: %w", err)
	}
	setupSeconds := time.Since(started).Seconds()

	// Ingest one record per non-empty message in the shared bank.
	ingestStart := time.Now()
	if err := ingestMessages(ctx, store, bankID, cfg.Set.Name, cfg.Messages, cfg.logf); err != nil {
		return nil, err
	}
	ingestSeconds := time.Since(ingestStart).Seconds()
	if ingestSeconds <= 0 {
		ingestSeconds = 1e-9
	}

	// Ask each question once, verbatim, limit=8, no tag filter.
	queryStart := time.Now()
	limit := SearchLimit
	hits := make([]HitLine, 0, len(cfg.Questions))
	latencies := make([]float64, 0, len(cfg.Questions))
	charValues := make([]int, 0, len(cfg.Questions))
	for _, q := range cfg.Questions {
		t0 := time.Now()
		res, err := store.Search(ctx, bankID, memory.SearchInput{
			Query: q.Question,
			Limit: &limit,
		})
		latencies = append(latencies, time.Since(t0).Seconds()*1000)
		if err != nil {
			return nil, fmt.Errorf("recall-eval: search question %s: %w", q.ID, err)
		}
		line := HitLine{ID: q.ID, Hits: make([][]MessageRef, 0, len(res.Items))}
		totalChars := 0
		for _, item := range res.Items {
			recType := tags.Memory
			if item.Kind == memory.RecordEvent {
				recType = tags.Event
			}
			tagMap, err := store.GetTags(ctx, bankID, recType, item.ID)
			if err != nil {
				return nil, fmt.Errorf("recall-eval: read tags for %s %s: %w", item.Kind, item.ID, err)
			}
			sid := tagMap["session_id"]
			msgRaw := tagMap["message"]
			if sid == "" || msgRaw == "" {
				return nil, fmt.Errorf("recall-eval: item %s (%s) missing session_id/message metadata tags", item.ID, item.Kind)
			}
			msgIdx, err := strconv.Atoi(msgRaw)
			if err != nil {
				return nil, fmt.Errorf("recall-eval: item %s message tag %q: %w", item.ID, msgRaw, err)
			}
			line.Hits = append(line.Hits, []MessageRef{{SessionID: sid, Message: msgIdx}})
			totalChars += utf8.RuneCountInString(item.Content)
		}
		line.Chars = totalChars
		hits = append(hits, line)
		charValues = append(charValues, totalChars)
	}
	querySeconds := time.Since(queryStart).Seconds()

	if err := writeHits(cfg.HitsPath, hits); err != nil {
		return nil, err
	}
	hitsSHA, _, err := FileSHA256(cfg.HitsPath)
	if err != nil {
		return nil, fmt.Errorf("recall-eval: hash hits: %w", err)
	}
	dbSize := dbSizeBytes(dbPath)
	peakRSS := readVmHWM()

	// Latency stats are nearest-rank; char stats use Python statistics.median
	// for p50 (to match score.py) and nearest-rank for p95.
	sortedLat := append([]float64(nil), latencies...)
	sort.Float64s(sortedLat)
	latMean := meanFloat(latencies)
	latP50 := nearestRank(sortedLat, 50)
	latP95 := nearestRank(sortedLat, 95)
	chars := CharStatsFromValues(charValues)

	return &SystemRunResult{
		System:           cfg.System,
		Set:              cfg.Set.Name,
		Repeat:           cfg.Repeat,
		Questions:        len(cfg.Questions),
		MessagesIngested: len(cfg.Messages),
		SetupSeconds:     setupSeconds,
		IngestSeconds:    ingestSeconds,
		IngestPerSecond:  float64(len(cfg.Messages)) / ingestSeconds,
		QuerySeconds:     querySeconds,
		RuntimeSeconds:   time.Since(started).Seconds(),
		LatencyMeanMs:    latMean,
		LatencyP50Ms:     latP50,
		LatencyP95Ms:     latP95,
		PeakRSSBytes:     peakRSS,
		DBSizeBytes:      dbSize,
		HitsPath:         cfg.HitsPath,
		HitsSHA256:       hitsSHA,
		CharStats:        chars,
	}, nil
}

// openScratchDB opens and migrates an isolated scratch SQLite DB. The engine's
// Open keeps WAL and foreign keys; the adapter also pins one connection and
// disables fsync (synchronous=OFF) for the scratch DB only, since durability
// is irrelevant here and per-message Remember commits otherwise dominate
// lexical ingest time. Retrieval behavior is unchanged.
func openScratchDB(ctx context.Context, dbPath string) (*sql.DB, error) {
	db, err := sqlite.Open(dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, "PRAGMA synchronous=OFF"); err != nil {
		db.Close()
		return nil, fmt.Errorf("recall-eval: scratch db pragma: %w", err)
	}
	if _, err := sqlite.Migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("recall-eval: migrate scratch db: %w", err)
	}
	return db, nil
}

// ingestMessages writes one memory record per message in the shared bank,
// with metadata in tags (session_id, message index, set, harness). It is the
// exact ingest path used by the measured systems.
func ingestMessages(ctx context.Context, store *sqlite.Store, bankID, setName string, messages []MessageRecord, logf func(string, ...any)) error {
	_, err := ingestMessagesTimed(ctx, store, bankID, setName, messages, 0, logf)
	return err
}

// ingestMessagesTimed is the same ingest path and also returns the wall time
// in milliseconds of each successful Remember call. When maxWall > 0 it stops
// starting new messages once elapsed time reaches maxWall and returns the
// completed count and latencies; a context timeout during a message stops the
// probe the same way instead of returning an error.
func ingestMessagesTimed(ctx context.Context, store *sqlite.Store, bankID, setName string, messages []MessageRecord, maxWall time.Duration, logf func(string, ...any)) ([]float64, error) {
	start := time.Now()
	latenciesMs := make([]float64, 0, len(messages))
	for i, rec := range messages {
		if maxWall > 0 && time.Since(start) >= maxWall {
			return latenciesMs, nil
		}
		if maxWall > 0 {
			if err := ctx.Err(); err != nil {
				return latenciesMs, nil
			}
		}
		t0 := time.Now()
		harness := strings.TrimSpace(rec.Harness)
		if harness == "" {
			harness = "unknown"
		}
		_, err := store.Remember(ctx, bankID, memory.RememberInput{
			Content: rec.Text,
			Kind:    "message",
			Tags: map[string]string{
				"session_id": rec.SessionID,
				"message":    strconv.Itoa(rec.Message),
				"set":        setName,
				"harness":    harness,
			},
		})
		if err != nil {
			if maxWall > 0 && (ctx.Err() != nil || time.Since(start) >= maxWall) {
				return latenciesMs, nil
			}
			return latenciesMs, fmt.Errorf("recall-eval: ingest message %d (%s:%d): %w", i, rec.SessionID, rec.Message, err)
		}
		latenciesMs = append(latenciesMs, time.Since(t0).Seconds()*1000)
		if logf != nil && (i+1)%10000 == 0 {
			logf("  ingested %d/%d messages in %.1fs", i+1, len(messages), time.Since(start).Seconds())
		}
	}
	return latenciesMs, nil
}

func writeHits(path string, hits []HitLine) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("recall-eval: hits path must be non-empty")
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("recall-eval: create hits file: %w", err)
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 1024*1024)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, line := range hits {
		if err := enc.Encode(line); err != nil {
			return fmt.Errorf("recall-eval: write hits line %s: %w", line.ID, err)
		}
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("recall-eval: flush hits: %w", err)
	}
	return f.Close()
}

// LoadHits parses a hits JSONL file.
func LoadHits(path string) ([]HitLine, error) {
	var out []HitLine
	err := readJSONL(path, func(raw []byte) error {
		var line HitLine
		if err := json.Unmarshal(raw, &line); err != nil {
			return err
		}
		out = append(out, line)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("recall-eval: load hits %s: %w", path, err)
	}
	return out, nil
}

// HitsEqual reports whether two hit lines have identical id, hit message
// references and chars (ranks/hits determinism; latencies are never compared).
func HitsEqual(a, b []HitLine) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Chars != b[i].Chars || len(a[i].Hits) != len(b[i].Hits) {
			return false
		}
		for j := range a[i].Hits {
			if len(a[i].Hits[j]) != len(b[i].Hits[j]) {
				return false
			}
			for k := range a[i].Hits[j] {
				if a[i].Hits[j][k] != b[i].Hits[j][k] {
					return false
				}
			}
		}
	}
	return true
}

func dbSizeBytes(dbPath string) int64 {
	var total int64
	for _, p := range []string{dbPath, dbPath + "-wal", dbPath + "-shm", dbPath + "-journal"} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			total += info.Size()
		}
	}
	return total
}

// readVmHWM reads the process high-water RSS from /proc/self/status.
func readVmHWM() int64 {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return 0
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "VmHWM:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				if kb, err := strconv.ParseInt(fields[1], 10, 64); err == nil {
					return kb * 1024
				}
			}
		}
	}
	return 0
}

// ProcessSHA256 returns the SHA-256 of the running executable.
func ProcessSHA256() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	sha, _, err := fileSHA256(exe)
	return sha, err
}
