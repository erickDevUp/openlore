package longmemeval

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"openlore/internal/bench/locomo"
	"openlore/internal/evals"
)

const (
	// SearchLimit is the memory_search limit passed for every question.
	SearchLimit = 100
	// TopK is the bank retrieval top_k recorded in the report metadata.
	TopK = 10

	// HitRule documents the complete-evidence rule (reused from LoCoMo v2).
	HitRule = "returned text (whitespace-normalized) must contain every expected evidence turn (every turn with has_answer == true) in full; identical text can satisfy multiple evidence turns; no LLM answerer or judge"
	// RankingRule documents the v1-compatible session ranking rule.
	RankingRule = "expected evidence sessions = answer_session_ids; each returned item maps to its session tag via memory_read; first 10 deduplicated returned identities of the limit-100 response scored with Recall@1/3/10, MRR, nDCG@10"
	// IngestMapping documents the turn-to-record mapping.
	IngestMapping = "ingest every turn of haystack_sessions in order via memory_remember with content = turn content verbatim (read back via memory_read and verified byte-identical) and tags session = haystack_session_ids[i], turn_id = turn-<j> (zero-based turn index within that session); kind = turn"
)

// Config configures one LongMemEval diagnostic run.
type Config struct {
	// OpenLoreBinary is the openlore binary path or PATH name (default "openlore").
	OpenLoreBinary string
	// DatasetPath is the 30-question subset JSON path; never committed.
	DatasetPath string
	// WorkDir is an optional base directory for per-question temp dirs.
	WorkDir string
	// DatasetSHA256 overrides the pinned dataset hash (tests only).
	DatasetSHA256 string
	// TokenizerPath is the Qwen3 tokenizer.json path outside the repository.
	TokenizerPath string
	// EngineLabel optionally labels the engine in the report (e.g. "v2").
	EngineLabel string
	// EngineCommit optionally records the engine git commit in the report.
	EngineCommit string
	// LexicalOnly clears each fresh bank's embedding config before ingest and
	// search (no embedding model loaded); preliminary lexical-only diagnostic.
	LexicalOnly bool
	// NoNeighbors omits the turn_id tag during ingest so FTS5 v3 +/-1 neighbor
	// expansion is inactive; ablation only, not a normal configuration.
	NoNeighbors bool
	// Now is an optional clock for generated_at; default time.Now.
	Now func() time.Time
}

// Run executes the LongMemEval-S retrieval-only diagnostic against the
// openlore binary as an MCP stdio black box and returns the aggregated report.
func Run(cfg Config) (*Report, error) {
	started := time.Now()
	if strings.TrimSpace(cfg.OpenLoreBinary) == "" {
		cfg.OpenLoreBinary = "openlore"
	}
	if strings.TrimSpace(cfg.TokenizerPath) == "" {
		return nil, fmt.Errorf("longmemeval: --tokenizer is required (Qwen3-0.6B tokenizer.json outside the repo)")
	}

	dataset, err := LoadDataset(cfg.DatasetPath, cfg.DatasetSHA256)
	if err != nil {
		return nil, err
	}
	selection, err := SelectSubset(dataset.Questions)
	if err != nil {
		return nil, err
	}
	if dataset.Pinned {
		if err := VerifyFrozenSelection(selection); err != nil {
			return nil, err
		}
	}

	tokenizer, err := locomo.LoadQwenTokenizer(cfg.TokenizerPath)
	if err != nil {
		return nil, err
	}
	tokenizerSHA, err := fileSHA256(cfg.TokenizerPath)
	if err != nil {
		return nil, fmt.Errorf("longmemeval: hash tokenizer %q: %w", cfg.TokenizerPath, err)
	}

	binaryPath, err := resolveBinary(cfg.OpenLoreBinary)
	if err != nil {
		return nil, err
	}
	version, err := openloreVersion(binaryPath)
	if err != nil {
		return nil, err
	}
	binarySHA, err := fileSHA256(binaryPath)
	if err != nil {
		return nil, fmt.Errorf("longmemeval: hash openlore binary %q: %w", binaryPath, err)
	}
	harnessSHA, err := harnessBinarySHA()
	if err != nil {
		return nil, err
	}

	scorer := locomo.NewCompleteEvidenceScorer(tokenizer)
	results := make([]QuestionResult, 0, len(selection.Questions))
	sessionsTotal := 0
	turnsIngested := 0
	expectedEvidenceTurns := 0
	for _, q := range selection.Questions {
		sessionsTotal += len(q.Sessions)
		expectedEvidenceTurns += len(q.EvidenceTurns())
		res, ingested, err := runQuestion(q, binaryPath, cfg.WorkDir, cfg.LexicalOnly, cfg.NoNeighbors, scorer)
		if err != nil {
			return nil, err
		}
		turnsIngested += ingested
		results = append(results, res)
	}

	byType := make(map[string][]QuestionResult, len(QuestionTypes))
	for _, res := range results {
		byType[res.QuestionType] = append(byType[res.QuestionType], res)
	}
	completeByType := make(map[string]locomo.CompleteEvidenceCategory, len(QuestionTypes))
	rankingByType := make(map[string]locomo.CategoryReport, len(QuestionTypes))
	for _, questionType := range QuestionTypes {
		group := byType[questionType]
		completeByType[questionType] = locomo.CompleteEvidenceCategory{
			Name:                    questionType,
			CompleteEvidenceMetrics: aggregateCompleteEvidence(group),
		}
		rankingByType[questionType] = locomo.CategoryReport{
			Name:           questionType,
			RankingMetrics: aggregateRanking(group),
		}
	}

	latencies := make([]float64, 0, len(results))
	for _, res := range results {
		latencies = append(latencies, res.LatencyMs)
	}

	abstentionExcluded := selection.AbstentionExcluded
	if dataset.Pinned {
		abstentionExcluded = SourceAbstentionCount
	}

	model := locomo.ModelMeta{Name: locomo.ModelName, BankMode: locomo.ModelBankMode}
	retrievalMode := RetrievalModeHybrid
	modeNote := HybridModeNote
	if cfg.LexicalOnly {
		model = locomo.ModelMeta{
			Name:     "none (lexical-only; no embedding model loaded)",
			BankMode: "lexical-only (fresh bank embedding config cleared via openlore bank set-embedding --clear before ingest)",
		}
		retrievalMode = RetrievalModeLexicalOnly
		modeNote = LexicalModeNote
	}
	ingestMapping := IngestMapping
	ablation := ""
	if cfg.NoNeighbors {
		ablation = AblationNoNeighbors
		ingestMapping = IngestMappingNoNeighbors
		if cfg.LexicalOnly {
			modeNote = LexicalNoNeighborsModeNote
		} else {
			modeNote = NoNeighborsModeNote
		}
	}

	now := time.Now
	if cfg.Now != nil {
		now = cfg.Now
	}
	report := &Report{
		SchemaVersion: SchemaVersion,
		Metadata: Metadata{
			GeneratedAt: now().UTC().Format(time.RFC3339),
			Dataset: DatasetMeta{
				Name:         DatasetName,
				Source:       DatasetSource,
				URL:          DatasetURL,
				File:         DatasetFile,
				License:      DatasetLicense,
				Language:     DatasetLanguage,
				SHA256:       dataset.SHA256,
				SourceSHA256: dataset.SourceSHA256,
				SubsetSHA256: dataset.SubsetSHA256,
				Bytes:        dataset.Bytes,
			},
			OpenLoreVersion:      version,
			OpenLoreBinarySHA256: binarySHA,
			EngineCommit:         cfg.EngineCommit,
			EngineLabel:          cfg.EngineLabel,
			HarnessBinarySHA256:  harnessSHA,
			Model:                model,
			RetrievalMode:        retrievalMode,
			LexicalOnly:          cfg.LexicalOnly,
			NoNeighbors:          cfg.NoNeighbors,
			Ablation:             ablation,
			ModeNote:             modeNote,
			TopK:                 TopK,
			Limit:                SearchLimit,
			Selection: SelectionMeta{
				Rule:                     SelectionRule,
				Salt:                     SelectionSalt,
				ExcludedAbstentionSuffix: ExcludedAbstentionSuffix,
				ExcludedAbstentionCount:  abstentionExcluded,
				QuestionTypes:            append([]string(nil), QuestionTypes...),
				PerQuestionType:          PerTypeSelect,
				QuestionsSelected:        len(selection.Questions),
				QuestionIDs:              append([]string(nil), selection.QuestionIDs...),
				ByQuestionType:           copyByType(selection.ByType),
			},
			Counts: Counts{
				QuestionsLoaded:           len(dataset.Questions),
				QuestionsSelected:         len(selection.Questions),
				QuestionTypes:             len(QuestionTypes),
				SessionsIngested:          sessionsTotal,
				TurnsIngested:             turnsIngested,
				ExpectedEvidenceTurns:     expectedEvidenceTurns,
				CompleteEvidenceQuestions: len(results),
				RankingQuestionsScored:    len(results),
			},
			Rules: Rules{
				QuestionSet:   SelectionRule,
				HitRule:       HitRule,
				RankingRule:   RankingRule,
				IngestMapping: ingestMapping,
				Cutoffs: map[string]string{
					"five":  "first 5 results",
					"short": "first 400 tokens",
					"long":  "first 1200 tokens",
				},
				MaxResults: SearchLimit,
			},
			Tokenizer: locomo.TokenizerMeta{
				Name:          locomo.QwenTokenizerName,
				Revision:      locomo.QwenTokenizerRevision,
				File:          "tokenizer.json",
				SHA256:        tokenizerSHA,
				Mode:          "exact",
				SpecialTokens: false,
				Separator:     "newline",
			},
			RuntimeSeconds: time.Since(started).Seconds(),
			Host:           locomo.HostMeta{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH},
			Caveat:         Caveat,
		},
		CompleteEvidence: locomo.CompleteEvidenceSummary{
			Overall:    aggregateCompleteEvidence(results),
			ByCategory: completeByType,
		},
		Ranking: RankingReport{
			Note:           RankingRule,
			Overall:        aggregateRanking(results),
			ByQuestionType: rankingByType,
		},
		Latency:   computeLatency(latencies),
		Questions: results,
	}
	return report, nil
}

func runQuestion(q Question, binary, workDir string, lexicalOnly, noNeighbors bool, scorer *locomo.CompleteEvidenceScorer) (QuestionResult, int, error) {
	result := QuestionResult{
		QuestionID:   q.ID,
		QuestionType: q.Type,
		Question:     q.Question,
	}
	for _, ev := range q.EvidenceTurns() {
		result.ExpectedEvidenceTurns = append(result.ExpectedEvidenceTurns, EvidenceTurnRef{Session: ev.SessionID, TurnID: ev.TurnID})
	}
	result.ExpectedEvidenceSessions = append([]string(nil), q.AnswerSessionIDs...)

	dir, err := newQuestionDir(workDir)
	if err != nil {
		return result, 0, fmt.Errorf("longmemeval: question %s: %w", q.ID, err)
	}
	defer os.RemoveAll(dir)
	dbPath := filepath.Join(dir, "openlore.db")
	if lexicalOnly {
		if err := clearBankEmbedding(binary, dbPath, dir); err != nil {
			return result, 0, fmt.Errorf("longmemeval: question %s: %w", q.ID, err)
		}
	}

	client, err := startMCPClient(binary, dbPath, dir)
	if err != nil {
		return result, 0, fmt.Errorf("longmemeval: question %s: %w", q.ID, err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = client.Close()
		}
	}()

	turnsIngested, err := ingestQuestion(client, q, noNeighbors)
	if err != nil {
		return result, 0, err
	}

	evidenceTexts := make([]string, 0, len(q.EvidenceTurns()))
	for _, ev := range q.EvidenceTurns() {
		evidenceTexts = append(evidenceTexts, ev.Content)
	}

	start := time.Now()
	var searchOut struct {
		Items []struct {
			ID      string `json:"id"`
			Kind    string `json:"kind"`
			Content string `json:"content"`
		} `json:"items"`
	}
	if err := client.callTool("memory_search", map[string]any{"query": q.Question, "limit": SearchLimit}, &searchOut); err != nil {
		return result, 0, fmt.Errorf("longmemeval: question %s: %w", q.ID, err)
	}
	result.LatencyMs = float64(time.Since(start).Microseconds()) / 1000.0
	result.SearchResultsReturned = len(searchOut.Items)

	contents := make([]string, 0, len(searchOut.Items))
	readCache := make(map[string]readRecord)
	for _, item := range searchOut.Items {
		contents = append(contents, item.Content)
	}
	for i, item := range searchOut.Items {
		if i >= TopK {
			break
		}
		rec, err := readRecordCached(client, item.ID, readCache)
		if err != nil {
			return result, 0, fmt.Errorf("longmemeval: question %s: %w", q.ID, err)
		}
		result.ReturnedTop = append(result.ReturnedTop, ReturnedRef{
			Rank:    i + 1,
			ID:      item.ID,
			Kind:    item.Kind,
			Session: rec.Tags["session"],
			TurnID:  rec.Tags["turn_id"],
		})
	}

	returned := make([][]string, 0, TopK)
	seenSession := make(map[string]struct{})
	for _, item := range searchOut.Items {
		if len(returned) >= TopK {
			break
		}
		rec, err := readRecordCached(client, item.ID, readCache)
		if err != nil {
			return result, 0, fmt.Errorf("longmemeval: question %s: %w", q.ID, err)
		}
		session := rec.Tags["session"]
		if session == "" {
			returned = append(returned, []string{})
			continue
		}
		if _, dup := seenSession[session]; dup {
			continue
		}
		seenSession[session] = struct{}{}
		returned = append(returned, []string{session})
	}

	expected := make([][]string, 0, len(q.AnswerSessionIDs))
	for _, sessionID := range q.AnswerSessionIDs {
		expected = append(expected, []string{sessionID})
	}
	result.Ranking = evals.ComputeRanking(expected, returned)
	complete := scorer.Score(contents, evidenceTexts)
	result.CompleteEvidence = CompleteEvidenceJSON{Five: complete.Five, Short: complete.Short, Long: complete.Long}

	closed = true
	if err := client.Close(); err != nil {
		return result, 0, fmt.Errorf("longmemeval: question %s: %w", q.ID, err)
	}
	return result, turnsIngested, nil
}

type readRecord struct {
	RecordType string
	Content    string
	Tags       map[string]string
}

func readRecordCached(client *mcpClient, id string, cache map[string]readRecord) (readRecord, error) {
	if rec, ok := cache[id]; ok {
		return rec, nil
	}
	var out readRecord
	if err := client.callTool("memory_read", map[string]any{"id": id}, &out); err != nil {
		return readRecord{}, fmt.Errorf("read result %q: %w", id, err)
	}
	cache[id] = out
	return out, nil
}

// ingestQuestion stores every turn of q in session/turn order and verifies
// each stored record read back byte-identical with the expected tags.
func ingestQuestion(client *mcpClient, q Question, noNeighbors bool) (int, error) {
	turns := 0
	for i, session := range q.Sessions {
		for j, turn := range session.Turns {
			turnTag := TurnTag(j)
			tags := map[string]string{"session": session.ID}
			expectedTurnID := ""
			if !noNeighbors {
				tags["turn_id"] = turnTag
				expectedTurnID = turnTag
			}
			var rem struct {
				EventIDs []string `json:"event_ids"`
			}
			if err := client.callTool("memory_remember", map[string]any{
				"content": turn.Content,
				"kind":    "turn",
				"tags":    tags,
			}, &rem); err != nil {
				return 0, fmt.Errorf("longmemeval: question %s: ingest session %d (%s) turn %d: %w", q.ID, i, session.ID, j, err)
			}
			if len(rem.EventIDs) == 0 {
				return 0, fmt.Errorf("longmemeval: question %s: ingest session %d (%s) turn %d: memory_remember returned no event_ids", q.ID, i, session.ID, j)
			}
			var readOut struct {
				RecordType string            `json:"record_type"`
				Content    string            `json:"content"`
				Tags       map[string]string `json:"tags"`
			}
			if err := client.callTool("memory_read", map[string]any{"id": rem.EventIDs[0]}, &readOut); err != nil {
				return 0, fmt.Errorf("longmemeval: question %s: read back session %d (%s) turn %d: %w", q.ID, i, session.ID, j, err)
			}
			if readOut.Content != turn.Content {
				return 0, fmt.Errorf("longmemeval: question %s: read-back content mismatch at session %d (%s) turn %d: got %d bytes, want %d bytes", q.ID, i, session.ID, j, len(readOut.Content), len(turn.Content))
			}
			if readOut.Tags["session"] != session.ID || readOut.Tags["turn_id"] != expectedTurnID {
				return 0, fmt.Errorf("longmemeval: question %s: read-back tags mismatch at session %d (%s) turn %d: got session=%q turn_id=%q, want session=%q turn_id=%q", q.ID, i, session.ID, j, readOut.Tags["session"], readOut.Tags["turn_id"], session.ID, expectedTurnID)
			}
			turns++
		}
	}
	return turns, nil
}

func aggregateCompleteEvidence(results []QuestionResult) locomo.CompleteEvidenceMetrics {
	metrics := locomo.CompleteEvidenceMetrics{Questions: len(results)}
	for _, res := range results {
		if res.CompleteEvidence.Five {
			metrics.Five.Hits++
		}
		if res.CompleteEvidence.Short {
			metrics.Short.Hits++
		}
		if res.CompleteEvidence.Long {
			metrics.Long.Hits++
		}
	}
	metrics.Five.Percent = percentOf(metrics.Five.Hits, metrics.Questions)
	metrics.Short.Percent = percentOf(metrics.Short.Hits, metrics.Questions)
	metrics.Long.Percent = percentOf(metrics.Long.Hits, metrics.Questions)
	return metrics
}

func aggregateRanking(results []QuestionResult) locomo.RankingMetrics {
	metrics := locomo.RankingMetrics{Questions: len(results)}
	if len(results) == 0 {
		return metrics
	}
	var recall1, recall3, recall10, mrr, ndcg float64
	for _, res := range results {
		recall1 += res.Ranking.RecallAt1
		recall3 += res.Ranking.RecallAt3
		recall10 += res.Ranking.RecallAt10
		mrr += res.Ranking.MRR
		ndcg += res.Ranking.NDCGAt10
	}
	n := float64(len(results))
	metrics.RecallAt1 = recall1 / n
	metrics.RecallAt3 = recall3 / n
	metrics.RecallAt10 = recall10 / n
	metrics.MRR = mrr / n
	metrics.NDCGAt10 = ndcg / n
	return metrics
}

func computeLatency(values []float64) locomo.LatencyStats {
	stats := locomo.LatencyStats{Queries: len(values)}
	if len(values) == 0 {
		return stats
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	stats.MeanMs = sum / float64(len(values))
	stats.P50Ms = evals.PercentileNearestRank(values, 50)
	stats.P95Ms = evals.PercentileNearestRank(values, 95)
	return stats
}

func percentOf(hits, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(hits) * 100 / float64(total)
}

func copyByType(in map[string][]string) map[string][]string {
	out := make(map[string][]string, len(in))
	for key, ids := range in {
		out[key] = append([]string(nil), ids...)
	}
	return out
}

// clearBankEmbedding clears the fresh bank's embedding config so the MCP
// server starts lexical-only without loading an embedding model.
func clearBankEmbedding(binary, dbPath, dir string) error {
	cmd := exec.Command(binary, "bank", "set-embedding", "--db", dbPath, "--bank", "default", "--clear")
	cmd.Dir = dir
	cmd.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("clear bank embedding (lexical-only): %w (stderr: %s)", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func resolveBinary(name string) (string, error) {
	resolved, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("longmemeval: openlore binary %q not found: %w", name, err)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return "", fmt.Errorf("longmemeval: resolve openlore binary %q: %w", name, err)
	}
	return abs, nil
}

func newQuestionDir(workDir string) (string, error) {
	base := ""
	if trimmed := strings.TrimSpace(workDir); trimmed != "" {
		absBase, err := filepath.Abs(trimmed)
		if err != nil {
			return "", fmt.Errorf("resolve work dir %q: %w", workDir, err)
		}
		if err := os.MkdirAll(absBase, 0o755); err != nil {
			return "", fmt.Errorf("create work dir %q: %w", absBase, err)
		}
		base = absBase
	}
	dir, err := os.MkdirTemp(base, "openlore-bench-longmemeval-")
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("resolve question dir %q: %w", dir, err)
	}
	return abs, nil
}

func openloreVersion(binary string) (string, error) {
	cmd := exec.Command(binary, "--version")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("longmemeval: run %q --version: %w (stderr: %s)", binary, err, strings.TrimSpace(stderr.String()))
	}
	version := strings.TrimSpace(stdout.String())
	if version == "" {
		return "", fmt.Errorf("longmemeval: %q --version printed no version", binary)
	}
	return version, nil
}

func harnessBinarySHA() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("longmemeval: resolve harness executable: %w", err)
	}
	sha, err := fileSHA256(exe)
	if err != nil {
		return "", fmt.Errorf("longmemeval: hash harness executable %q: %w", exe, err)
	}
	return sha, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
