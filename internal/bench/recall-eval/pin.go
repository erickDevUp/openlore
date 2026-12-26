// Package recalleval implements the OpenLore retrieval-only audition adapter
// for huggingface/recall-eval. It is measurement tooling only: no engine or
// retrieval behavior is changed to produce numbers.
package recalleval

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

//go:embed pins.json
var pinFS embed.FS

// SetSpec describes one recall-eval set and where its files live in the
// pinned dataset repository.
type SetSpec struct {
	Name       string
	Questions  string
	Sessions   string
	Traces     []string
	Deciding   bool
	Primary    bool
	Control    bool
	Language   string
	HarnessMix string
}

// Sets is the fixed set order used in reports and the CLI.
var Sets = []SetSpec{
	{Name: "funes-memory", Questions: "funes-memory/questions.jsonl", Sessions: "funes-memory/sessions.jsonl", Traces: []string{"funes-memory/traces.parquet"}, Deciding: true, Primary: true, Language: "en", HarnessMix: "claude_code/codex/pi"},
	{Name: "sharegpt-en", Questions: "sharegpt/questions-en.jsonl", Sessions: "sharegpt/sessions-en.jsonl", Traces: []string{"sharegpt/traces-en.parquet"}, Deciding: true, Control: true, Language: "en", HarnessMix: "sharegpt"},
	{Name: "sharegpt-zh", Questions: "sharegpt/questions-zh.jsonl", Sessions: "sharegpt/sessions-zh.jsonl", Traces: []string{"sharegpt/traces-zh.parquet"}, Language: "zh", HarnessMix: "sharegpt"},
	{Name: "swe-chat-zh", Questions: "swe-chat/questions-zh.jsonl", Sessions: "swe-chat/sessions-zh.jsonl", Traces: []string{"swe-chat/traces.parquet"}, Language: "zh", HarnessMix: "claude_code/opencode/cursor/codex/pi"},
	{Name: "swe-chat-pt", Questions: "swe-chat/questions-pt.jsonl", Sessions: "swe-chat/sessions-pt.jsonl", Traces: []string{"swe-chat/traces.parquet"}, Language: "pt", HarnessMix: "claude_code/gemini_cli"},
	{Name: "thomasmustier-pi-sessions", Questions: "thomasmustier-pi-sessions/questions.jsonl", Sessions: "thomasmustier-pi-sessions/sessions.jsonl", Language: "en", HarnessMix: "pi"},
}

// SetByName returns the set spec for name.
func SetByName(name string) (SetSpec, bool) {
	for _, s := range Sets {
		if s.Name == name {
			return s, true
		}
	}
	return SetSpec{}, false
}

// PublishedBM25 is one row of the dataset README's published BM25 table.
type PublishedBM25 struct {
	Questions         int     `json:"questions"`
	Hit1              int     `json:"hit1"`
	Hit5              int     `json:"hit5"`
	Found8            int     `json:"found8"`
	MRR               float64 `json:"mrr"`
	ReplyMedianChars  int     `json:"reply_median_chars"`
}

// ExtractedCount is the expected number of sessions and indexed (non-empty
// text) messages produced by the parquet extraction step for one set.
type ExtractedCount struct {
	Sessions int `json:"sessions"`
	Messages int `json:"messages"`
}

// Pins is the committed dataset/published-baseline pin manifest.
type Pins struct {
	DatasetRepo           string                       `json:"dataset_repo"`
	DatasetCommit         string                       `json:"dataset_commit"`
	PublishedHitsRepo     string                       `json:"published_hits_repo"`
	PublishedHitsRevision string                       `json:"published_hits_revision"`
	RepoFiles             map[string]string            `json:"repo_files"`
	ParquetFiles          map[string]string            `json:"parquet_files"`
	ExternalParquetFiles  map[string]string            `json:"external_parquet_files"`
	PublishedHitsFiles    map[string]string            `json:"published_hits_files"`
	PublishedBM25         map[string]PublishedBM25     `json:"published_bm25"`
	ExtractedCounts       map[string]ExtractedCount    `json:"extracted_counts"`
}

// LoadPins parses the embedded pin manifest.
func LoadPins() (*Pins, error) {
	data, err := pinFS.ReadFile("pins.json")
	if err != nil {
		return nil, fmt.Errorf("recall-eval: read embedded pins: %w", err)
	}
	var pins Pins
	if err := json.Unmarshal(data, &pins); err != nil {
		return nil, fmt.Errorf("recall-eval: parse embedded pins: %w", err)
	}
	if pins.DatasetRepo == "" || pins.DatasetCommit == "" {
		return nil, errors.New("recall-eval: embedded pins missing dataset repo/commit")
	}
	return &pins, nil
}

// Paths holds the ignored external cache locations and working directories.
type Paths struct {
	CacheDir         string
	RepoDir          string
	ParquetDir       string
	PublishedHitsDir string
	ExtractedDir     string
	WorkDir          string
}

// DefaultPaths resolves the contract cache convention:
// $XDG_CACHE_HOME/openlore-bench/recall-eval (or ~/.cache/...).
func DefaultPaths() (Paths, error) {
	cache := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME"))
	if cache == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return Paths{}, fmt.Errorf("recall-eval: resolve user cache dir: %w", err)
		}
		cache = base
	}
	root := filepath.Join(cache, "openlore-bench", "recall-eval")
	return Paths{
		CacheDir:         root,
		RepoDir:          filepath.Join(root, "repo"),
		ParquetDir:       filepath.Join(root, "parquet"),
		PublishedHitsDir: filepath.Join(root, "published-hits", "6b23ae37ecc075d8acb8c073"),
		ExtractedDir:     filepath.Join(root, "extracted"),
		WorkDir:          filepath.Join(root, "work"),
	}, nil
}

// ParquetPath returns the cache path for a parquet file of a Hub dataset repo.
func (p Paths) ParquetPath(repo, path string) string {
	return filepath.Join(p.ParquetDir, strings.ReplaceAll(repo, "/", "__"), filepath.FromSlash(path))
}

// PinnedFile records one verified file.
type PinnedFile struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// PinReport is the result of verifying the dataset and published-hits pins.
type PinReport struct {
	DatasetRepo           string       `json:"dataset_repo"`
	DatasetCommit         string       `json:"dataset_commit"`
	PublishedHitsRepo     string       `json:"published_hits_repo"`
	PublishedHitsRevision string       `json:"published_hits_revision"`
	Verified              []PinnedFile `json:"verified"`
}

// VerifyPins checks every pinned file against its SHA-256 and byte size.
func VerifyPins(paths Paths, pins *Pins) (*PinReport, error) {
	report := &PinReport{
		DatasetRepo:           pins.DatasetRepo,
		DatasetCommit:         pins.DatasetCommit,
		PublishedHitsRepo:     pins.PublishedHitsRepo,
		PublishedHitsRevision: pins.PublishedHitsRevision,
	}
	check := func(name, path, want string) error {
		got, size, err := fileSHA256(path)
		if err != nil {
			return fmt.Errorf("recall-eval: pinned file %s (%s): %w", name, path, err)
		}
		if got != want {
			return fmt.Errorf("recall-eval: pinned file %s sha256 mismatch: got %s want %s", name, got, want)
		}
		report.Verified = append(report.Verified, PinnedFile{Name: name, Bytes: size, SHA256: got})
		return nil
	}
	for _, rel := range sortedKeys(pins.RepoFiles) {
		if err := check("dataset/"+rel, filepath.Join(paths.RepoDir, filepath.FromSlash(rel)), pins.RepoFiles[rel]); err != nil {
			return nil, err
		}
	}
	for _, rel := range sortedKeys(pins.ParquetFiles) {
		if err := check("parquet/"+rel, paths.ParquetPath(pins.DatasetRepo, rel), pins.ParquetFiles[rel]); err != nil {
			return nil, err
		}
	}
	for _, key := range sortedKeys(pins.ExternalParquetFiles) {
		parts := strings.Split(key, "|")
		if len(parts) != 3 {
			return nil, fmt.Errorf("recall-eval: bad external parquet pin key %q", key)
		}
		if err := check("external-parquet/"+parts[0]+"/"+parts[2], paths.ParquetPath(parts[0], parts[2]), pins.ExternalParquetFiles[key]); err != nil {
			return nil, err
		}
	}
	for _, rel := range sortedKeys(pins.PublishedHitsFiles) {
		if err := check("published-hits/"+rel, filepath.Join(paths.PublishedHitsDir, filepath.FromSlash(rel)), pins.PublishedHitsFiles[rel]); err != nil {
			return nil, err
		}
	}
	// Every external file referenced by any session list must be pinned.
	seen := map[string]bool{}
	for _, set := range Sets {
		entries, err := LoadSessions(filepath.Join(paths.RepoDir, filepath.FromSlash(set.Sessions)))
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.Repo == pins.DatasetRepo && e.Revision == nil {
				continue
			}
			rev := ""
			if e.Revision != nil {
				rev = *e.Revision
			}
			key := e.Repo + "|" + rev + "|" + e.Path
			if !seen[key] {
				seen[key] = true
				if _, ok := pins.ExternalParquetFiles[key]; !ok {
					return nil, fmt.Errorf("recall-eval: unpinned external parquet file %s", key)
				}
			}
		}
	}
	return report, nil
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sortStrings(out)
	return out
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func fileSHA256(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// FileSHA256 returns the hex SHA-256 and byte size of path.
func FileSHA256(path string) (string, int64, error) {
	return fileSHA256(path)
}
