package locomo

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
	"strconv"
	"strings"
	"time"

	"openlore/internal/evals"
	"openlore/internal/modelregistry"
)

const (
	// SearchLimit is the memory_search limit passed for every question.
	SearchLimit = 10
	// TopK is the bank retrieval top_k recorded in the report metadata.
	TopK = 10
	// ModelBankMode documents the fresh-DB default hybrid bank used by the run.
	ModelBankMode = "hybrid default (new bank on fresh DB; fp32 onnx/model.onnx; no explicit config)"
)

// ModelName is the embedding model a fresh bank defaults to.
var ModelName = modelregistry.Default().ID

// Config configures one LoCoMo benchmark run.
type Config struct {
	// OpenLoreBinary is the openlore binary path or PATH name (default "openlore").
	OpenLoreBinary string
	// DatasetPath is the locomo10.json path; the file is never committed.
	DatasetPath string
	// WorkDir is an optional base directory for per-conversation temp dirs;
	// empty uses os.MkdirTemp's default temp directory. Each conversation's
	// directory is removed afterwards.
	WorkDir string
	// DatasetSHA256 overrides the expected dataset hash; empty uses the pinned
	// DatasetSHA256. It exists so tests can load tiny synthetic fixtures; the
	// CLI never overrides it.
	DatasetSHA256 string
	// Model optionally selects a registered embedding model id for the run.
	// Empty keeps the fresh-bank default without touching the bank config;
	// otherwise each fresh temp DB is configured with 'bank set-embedding'.
	Model string
	// ModelFile optionally forces one of the model descriptor's ONNX
	// candidates for the spawned openlore processes. Empty uses descriptor
	// candidate order.
	ModelFile string
	// Now is an optional clock for generated_at; default time.Now.
	Now func() time.Time
}

type questionScore struct {
	SampleID string
	Category int
	Score    evals.RankingScore
}

type conversationResult struct {
	scores              []questionScore
	latencies           []float64
	excluded            []ExcludedQuestion
	unresolved          []UnresolvedEvidence
	turnsIngested       int
	excludedCategory5   int
	unresolvedQuestions int
	ingestSeconds       float64
	peakRSSBytes        uint64
}

// Run executes the retrieval-only benchmark against the installed openlore
// binary as an MCP stdio black box and returns the aggregated report.
func Run(cfg Config) (*Report, error) {
	started := time.Now()
	modelDesc, explicitModel, err := resolveRunModel(cfg.Model)
	if err != nil {
		return nil, err
	}
	modelFile, err := resolveModelFile(modelDesc, cfg.ModelFile)
	if err != nil {
		return nil, err
	}
	preseedModel := ""
	if explicitModel {
		preseedModel = modelDesc.ID
	}
	if strings.TrimSpace(cfg.OpenLoreBinary) == "" {
		cfg.OpenLoreBinary = "openlore"
	}
	expectedSHA := cfg.DatasetSHA256
	if expectedSHA == "" {
		expectedSHA = DatasetSHA256
	}
	dataset, err := LoadDataset(cfg.DatasetPath, expectedSHA)
	if err != nil {
		return nil, err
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
		return nil, fmt.Errorf("locomo: hash openlore binary %q: %w", binaryPath, err)
	}

	var (
		allScores         []questionScore
		byConversation    = make(map[string][]questionScore, len(dataset.Conversations))
		latencies         []float64
		excluded          = make([]ExcludedQuestion, 0)
		unresolved        = make([]UnresolvedEvidence, 0)
		turnsIngested     int
		sessionsTotal     int
		questionsTotal    int
		excludedCategory5 int
		unresolvedQCount  int
		resources         runResources
	)

	for _, conv := range dataset.Conversations {
		res, err := runConversation(conv, binaryPath, cfg.WorkDir, preseedModel, modelFile)
		if err != nil {
			return nil, err
		}
		resources.observeConversation(res.peakRSSBytes, res.ingestSeconds, res.turnsIngested)
		turnsIngested += res.turnsIngested
		sessionsTotal += len(conv.Sessions)
		questionsTotal += len(conv.QA)
		excludedCategory5 += res.excludedCategory5
		unresolvedQCount += res.unresolvedQuestions
		excluded = append(excluded, res.excluded...)
		unresolved = append(unresolved, res.unresolved...)
		latencies = append(latencies, res.latencies...)
		allScores = append(allScores, res.scores...)
		byConversation[conv.SampleID] = append(byConversation[conv.SampleID], res.scores...)
	}

	byCategory := make(map[string]CategoryReport, len(ScoredCategories))
	for _, category := range ScoredCategories {
		group := make([]questionScore, 0)
		for _, s := range allScores {
			if s.Category == category {
				group = append(group, s)
			}
		}
		byCategory[strconv.Itoa(category)] = CategoryReport{
			Name:           CategoryName(category),
			RankingMetrics: aggregateScores(group),
		}
	}
	byConvReport := make(map[string]RankingMetrics, len(dataset.Conversations))
	for _, conv := range dataset.Conversations {
		byConvReport[conv.SampleID] = aggregateScores(byConversation[conv.SampleID])
	}

	now := time.Now
	if cfg.Now != nil {
		now = cfg.Now
	}
	report := &Report{
		SchemaVersion: SchemaVersion,
		Metadata: Metadata{
			GeneratedAt:          now().UTC().Format(time.RFC3339),
			Dataset:              DatasetMeta{Name: DatasetName, Source: DatasetSource, URL: DatasetURL, Commit: DatasetCommit, SHA256: dataset.SHA256, Bytes: dataset.Bytes},
			OpenLoreVersion:      version,
			OpenLoreBinarySHA256: binarySHA,
			Model:                modelArtifactMeta(modelDesc, explicitModel, modelFile),
			Resources:            resources.metadata(),
			TopK:                 TopK,
			Limit:                SearchLimit,
			ExcludedCategories:   []int{CategoryAdversarial},
			Counts: Counts{
				Conversations:               len(dataset.Conversations),
				Sessions:                    sessionsTotal,
				TurnsIngested:               turnsIngested,
				QuestionsTotal:              questionsTotal,
				ExcludedCategory5:           excludedCategory5,
				QuestionsConsidered:         questionsTotal - excludedCategory5,
				QuestionsScored:             len(allScores),
				QuestionsExcluded:           len(excluded),
				UnresolvedEvidenceTokens:    len(unresolved),
				UnresolvedEvidenceQuestions: unresolvedQCount,
			},
			RuntimeSeconds: time.Since(started).Seconds(),
			Host:           HostMeta{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH},
		},
		Overall:            aggregateScores(allScores),
		ByCategory:         byCategory,
		ByConversation:     byConvReport,
		Latency:            computeLatency(latencies),
		ExcludedQuestions:  excluded,
		UnresolvedEvidence: unresolved,
	}
	return report, nil
}

func runConversation(conv Conversation, binary, workDir, modelID, modelFile string) (res conversationResult, err error) {
	dir, err := newConversationDir(workDir)
	if err != nil {
		return res, fmt.Errorf("locomo: conversation %s: %w", conv.SampleID, err)
	}
	defer os.RemoveAll(dir)
	dbPath := filepath.Join(dir, "openlore.db")
	if modelID != "" {
		if err := configureFreshBankModel(binary, dbPath, dir, modelID, modelFile); err != nil {
			return res, fmt.Errorf("locomo: conversation %s: %w", conv.SampleID, err)
		}
	}

	client, err := startMCPClient(binary, dbPath, dir, modelFile)
	if err != nil {
		return res, fmt.Errorf("locomo: conversation %s: %w", conv.SampleID, err)
	}
	closed := false
	defer func() {
		if closed {
			return
		}
		if cerr := client.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("locomo: conversation %s: %w", conv.SampleID, cerr)
		}
	}()

	// Ingestion: sessions in numeric order, turns in order.
	ingestStart := time.Now()
	diaIDs, turnsIngested, err := ingestConversation(client, conv, false)
	res.ingestSeconds = time.Since(ingestStart).Seconds()
	if err != nil {
		return res, err
	}
	res.turnsIngested = turnsIngested

	// Queries: category 5 skipped; empty resolved evidence excluded.
	readCache := make(map[string]string)
	for _, qa := range conv.QA {
		if qa.Category == CategoryAdversarial {
			res.excludedCategory5++
			continue
		}
		refs, unresolvedTokens := ResolveEvidence(qa.Evidence, diaIDs)
		if len(unresolvedTokens) > 0 {
			res.unresolvedQuestions++
			for _, u := range unresolvedTokens {
				res.unresolved = append(res.unresolved, UnresolvedEvidence{
					SampleID: conv.SampleID,
					Category: qa.Category,
					Question: qa.Question,
					Token:    u.Token,
					Reason:   u.Reason,
				})
			}
		}
		if len(refs) == 0 {
			rawEvidence := qa.Evidence
			if rawEvidence == nil {
				rawEvidence = []string{}
			}
			reason := "no evidence token resolved to an ingested turn"
			if len(qa.Evidence) == 0 {
				reason = "evidence is empty"
			}
			res.excluded = append(res.excluded, ExcludedQuestion{
				SampleID:    conv.SampleID,
				Category:    qa.Category,
				Question:    qa.Question,
				RawEvidence: rawEvidence,
				Reason:      reason,
			})
			continue
		}

		start := time.Now()
		var searchOut struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		err := client.callTool("memory_search", map[string]any{"query": qa.Question, "limit": SearchLimit}, &searchOut)
		latencyMs := float64(time.Since(start).Microseconds()) / 1000.0
		if err != nil {
			return res, fmt.Errorf("locomo: conversation %s: question %q: %w", conv.SampleID, qa.Question, err)
		}
		res.latencies = append(res.latencies, latencyMs)

		returned := make([][]string, 0, len(searchOut.Items))
		seenTurn := make(map[string]struct{})
		for _, item := range searchOut.Items {
			turnID, ok := readCache[item.ID]
			if !ok {
				var readOut struct {
					RecordType string            `json:"record_type"`
					Tags       map[string]string `json:"tags"`
				}
				if err := client.callTool("memory_read", map[string]any{"id": item.ID}, &readOut); err != nil {
					return res, fmt.Errorf("locomo: conversation %s: read result %q: %w", conv.SampleID, item.ID, err)
				}
				turnID = readOut.Tags["turn_id"]
				readCache[item.ID] = turnID
			}
			if turnID == "" {
				// A non-turn result occupies a rank slot but matches nothing.
				returned = append(returned, []string{})
				continue
			}
			if _, dup := seenTurn[turnID]; dup {
				continue
			}
			seenTurn[turnID] = struct{}{}
			returned = append(returned, []string{turnID})
		}
		res.scores = append(res.scores, questionScore{
			SampleID: conv.SampleID,
			Category: qa.Category,
			Score:    scoreQuestion(refs, returned),
		})
	}

	res.peakRSSBytes = client.peakRSSBytes()
	closed = true
	if err := client.Close(); err != nil {
		return res, fmt.Errorf("locomo: conversation %s: %w", conv.SampleID, err)
	}
	return res, nil
}

// ingestConversation remembers every turn of conv in session/turn order via
// memory_remember and returns the set of ingested dia_ids and turn count.
func ingestConversation(client *mcpClient, conv Conversation, noNeighbors bool) (map[string]struct{}, int, error) {
	diaIDs := make(map[string]struct{})
	turns := 0
	for _, session := range conv.Sessions {
		for _, turn := range session.Turns {
			tags := map[string]string{
				"session":      strconv.Itoa(session.Number),
				"speaker":      turn.Speaker,
				"session_date": session.DateTime,
			}
			if noNeighbors {
				tags["dia_id"] = turn.DiaID
			} else {
				tags["turn_id"] = turn.DiaID
			}
			args := map[string]any{
				"content": turn.Text,
				"kind":    "turn",
				"tags":    tags,
			}
			var out struct {
				EventIDs []string `json:"event_ids"`
			}
			if err := client.callTool("memory_remember", args, &out); err != nil {
				return nil, 0, fmt.Errorf("locomo: conversation %s: ingest turn %s: %w", conv.SampleID, turn.DiaID, err)
			}
			if len(out.EventIDs) == 0 {
				return nil, 0, fmt.Errorf("locomo: conversation %s: ingest turn %s: memory_remember returned no event_ids", conv.SampleID, turn.DiaID)
			}
			turns++
			diaIDs[turn.DiaID] = struct{}{}
		}
	}
	return diaIDs, turns, nil
}

func scoreQuestion(expectedRefs []string, returned [][]string) evals.RankingScore {
	expected := make([][]string, 0, len(expectedRefs))
	for _, ref := range expectedRefs {
		expected = append(expected, []string{ref})
	}
	return evals.ComputeRanking(expected, returned)
}

func aggregateScores(scores []questionScore) RankingMetrics {
	metrics := RankingMetrics{Questions: len(scores)}
	if len(scores) == 0 {
		return metrics
	}
	var recall1, recall3, recall10, mrr, ndcg float64
	for _, s := range scores {
		recall1 += s.Score.RecallAt1
		recall3 += s.Score.RecallAt3
		recall10 += s.Score.RecallAt10
		mrr += s.Score.MRR
		ndcg += s.Score.NDCGAt10
	}
	n := float64(len(scores))
	metrics.RecallAt1 = recall1 / n
	metrics.RecallAt3 = recall3 / n
	metrics.RecallAt10 = recall10 / n
	metrics.MRR = mrr / n
	metrics.NDCGAt10 = ndcg / n
	return metrics
}

func computeLatency(values []float64) LatencyStats {
	stats := LatencyStats{Queries: len(values)}
	if len(values) == 0 {
		return stats
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	stats.MeanMs = sum / float64(len(values))
	// Nearest-rank percentiles, same definition as evals.PercentileNearestRank.
	stats.P50Ms = evals.PercentileNearestRank(values, 50)
	stats.P95Ms = evals.PercentileNearestRank(values, 95)
	return stats
}

// resolveBinary resolves the openlore binary to an absolute path using the
// harness process cwd for relative names/paths (including relative PATH
// entries), so spawning from a temp conversation cwd always finds it.
func resolveBinary(name string) (string, error) {
	resolved, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("locomo: openlore binary %q not found: %w", name, err)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return "", fmt.Errorf("locomo: resolve openlore binary %q: %w", name, err)
	}
	return abs, nil
}

// newConversationDir returns an absolute per-conversation temp dir so the
// child's --db path stays absolute even though its cwd is that directory.
func newConversationDir(workDir string) (string, error) {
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
	dir, err := os.MkdirTemp(base, "openlore-bench-locomo-")
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("resolve conversation dir %q: %w", dir, err)
	}
	return abs, nil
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

func openloreVersion(binary string) (string, error) {
	cmd := exec.Command(binary, "--version")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("locomo: run %q --version: %w (stderr: %s)", binary, err, strings.TrimSpace(stderr.String()))
	}
	version := strings.TrimSpace(stdout.String())
	if version == "" {
		return "", fmt.Errorf("locomo: %q --version printed no version", binary)
	}
	return version, nil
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
