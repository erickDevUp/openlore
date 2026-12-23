package locomo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Engram adapter constants for the retrieval-only LoCoMo benchmark.
const (
	// EngramSearchRequestedLimit is the search limit requested for every question.
	EngramSearchRequestedLimit = 100
	// EngramEffectiveMaxResults is Engram v3.9.0's hard search result cap:
	// the MCP mem_search schema says "Max results (default: 10, max: 20)" and
	// the HTTP /search endpoint clamps limit=100 to 20 (verified empirically
	// against an isolated v3.9.0 server with 41 matching observations).
	EngramEffectiveMaxResults = 20
	// EngramObservationType is the stable observation type used for turns.
	EngramObservationType = "manual"
)

const engramLimitNote = "Engram v3.9.0 hard-caps search results at 20 (MCP mem_search schema: 'Max results (default: 10, max: 20)'; HTTP /search clamps limit=100 to 20, verified empirically); scoring uses the returned items (up to 20), no tuning applied"

// EngramConfig configures one LoCoMo retrieval-only benchmark run against Engram.
type EngramConfig struct {
	// EngramBinary is the engram binary path or PATH name (default "engram").
	EngramBinary string
	// DatasetPath is the locomo10.json path; the file is never committed.
	DatasetPath string
	// WorkDir is an optional base directory for the isolated ENGRAM_DATA_DIR.
	WorkDir string
	// DatasetSHA256 overrides the expected dataset hash (tests only).
	DatasetSHA256 string
	// TokenizerPath is the Qwen3 tokenizer.json path outside the repository.
	TokenizerPath string
	// Now is an optional clock for generated_at; default time.Now.
	Now func() time.Time
}

type engramObservationInput struct {
	SessionID string
	Title     string
	Content   string
	Type      string
	Project   string
	Scope     string
}

type engramSearchItem struct {
	ID      int    `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Type    string `json:"type"`
	Project string `json:"project"`
	Scope   string `json:"scope"`
}

// engramBackend is the narrow Engram contract used by the scoring pipeline:
// create a session, save and read back one observation, and search a project.
type engramBackend interface {
	createSession(id, project, directory string) error
	saveObservation(sessionID string, in engramObservationInput) (engramSearchItem, error)
	search(query, project string, limit int) ([]engramSearchItem, error)
}

type engramHTTPClient struct {
	baseURL string
	client  *http.Client
}

func newEngramHTTPClient(baseURL string) *engramHTTPClient {
	return &engramHTTPClient{baseURL: strings.TrimRight(baseURL, "/"), client: &http.Client{Timeout: 30 * time.Second}}
}

func (c *engramHTTPClient) doJSON(method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode response %s %s: %w", method, path, err)
		}
	}
	return nil
}

func (c *engramHTTPClient) health() error {
	var out struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := c.doJSON(http.MethodGet, "/health", nil, &out); err != nil {
		return err
	}
	if out.Status != "ok" {
		return fmt.Errorf("health status = %q, want ok", out.Status)
	}
	return nil
}

func (c *engramHTTPClient) createSession(id, project, directory string) error {
	payload := map[string]string{"id": id, "project": project, "directory": directory}
	return c.doJSON(http.MethodPost, "/sessions", payload, nil)
}

func (c *engramHTTPClient) saveObservation(sessionID string, in engramObservationInput) (engramSearchItem, error) {
	payload := map[string]string{
		"session_id": sessionID,
		"title":      in.Title,
		"content":    in.Content,
		"type":       in.Type,
		"project":    in.Project,
		"scope":      in.Scope,
	}
	var saved struct {
		ID     int    `json:"id"`
		Status string `json:"status"`
	}
	if err := c.doJSON(http.MethodPost, "/observations", payload, &saved); err != nil {
		return engramSearchItem{}, err
	}
	if saved.ID <= 0 {
		return engramSearchItem{}, fmt.Errorf("save observation %q returned id %d", in.Title, saved.ID)
	}
	var stored engramSearchItem
	if err := c.doJSON(http.MethodGet, fmt.Sprintf("/observations/%d", saved.ID), nil, &stored); err != nil {
		return engramSearchItem{}, err
	}
	return stored, nil
}

func (c *engramHTTPClient) search(query, project string, limit int) ([]engramSearchItem, error) {
	// match_mode is intentionally omitted so Engram v3.9.0's default search
	// behaviour (relevance-ranked: full-query matches first, then relevance/OR)
	// is used; no dataset tuning.
	params := url.Values{}
	params.Set("q", query)
	params.Set("project", project)
	params.Set("limit", strconv.Itoa(limit))
	var items []engramSearchItem
	if err := c.doJSON(http.MethodGet, "/search?"+params.Encode(), nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

type engramServer struct {
	baseURL string
	cmd     *exec.Cmd
	done    chan error
	out     bytes.Buffer
}

func (s *engramServer) close() {
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Signal(os.Interrupt)
	}
	select {
	case <-s.done:
		return
	case <-time.After(5 * time.Second):
	}
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	<-s.done
}

func freeLocalPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// isolatedEngramEnv returns the current environment with any Engram routing
// overrides removed, then pins ENGRAM_DATA_DIR to the isolated directory and
// disables update checks. The live/default Engram data directory is never used.
func isolatedEngramEnv(dataDir string) []string {
	blocked := map[string]struct{}{
		"ENGRAM_DATA_DIR":        {},
		"ENGRAM_NO_UPDATE_CHECK": {},
		"ENGRAM_HTTP_TOKEN":      {},
		"ENGRAM_PORT":            {},
		"ENGRAM_URL":             {},
		"ENGRAM_PROJECT":         {},
	}
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if _, skip := blocked[key]; skip {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "ENGRAM_DATA_DIR="+dataDir, "ENGRAM_NO_UPDATE_CHECK=1")
}

func startEngramServer(binary, dataDir string) (*engramServer, error) {
	port, err := freeLocalPort()
	if err != nil {
		return nil, fmt.Errorf("locomo engram: choose local port: %w", err)
	}
	cmd := exec.Command(binary, "serve", strconv.Itoa(port))
	cmd.Dir = dataDir
	cmd.Env = isolatedEngramEnv(dataDir)
	server := &engramServer{baseURL: fmt.Sprintf("http://127.0.0.1:%d", port), cmd: cmd, done: make(chan error, 1)}
	cmd.Stdout = &server.out
	cmd.Stderr = &server.out
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("locomo engram: start %q serve %d: %w", binary, port, err)
	}
	go func() { server.done <- cmd.Wait() }()

	client := newEngramHTTPClient(server.baseURL)
	deadline := time.Now().Add(15 * time.Second)
	for {
		if err := client.health(); err == nil {
			return server, nil
		}
		select {
		case werr := <-server.done:
			return nil, fmt.Errorf("locomo engram: server exited before healthy: %v (output: %s)", werr, strings.TrimSpace(server.out.String()))
		default:
		}
		if time.Now().After(deadline) {
			server.close()
			return nil, fmt.Errorf("locomo engram: server did not become healthy (output: %s)", strings.TrimSpace(server.out.String()))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func resolveEngramBinary(name string) (string, error) {
	resolved, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("locomo engram: engram binary %q not found: %w", name, err)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return "", fmt.Errorf("locomo engram: resolve engram binary %q: %w", name, err)
	}
	return abs, nil
}

func engramVersion(binary string) (string, error) {
	cmd := exec.Command(binary, "version")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("locomo engram: run %q version: %w (stderr: %s)", binary, err, strings.TrimSpace(stderr.String()))
	}
	raw := strings.TrimSpace(stdout.String())
	if raw == "" {
		return "", fmt.Errorf("locomo engram: %q version printed no version", binary)
	}
	fields := strings.Fields(raw)
	version := fields[len(fields)-1]
	if !strings.HasPrefix(version, "v") {
		version = "v" + version
	}
	return version, nil
}

func newEngramDataDir(workDir string) (string, error) {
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
	dir, err := os.MkdirTemp(base, "openlore-bench-engram-")
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("resolve engram data dir %q: %w", dir, err)
	}
	return abs, nil
}

// RunEngram executes the LoCoMo retrieval-only benchmark against Engram using
// an isolated temporary ENGRAM_DATA_DIR and a persistent local HTTP server.
func RunEngram(cfg EngramConfig) (*EngramReport, error) {
	started := time.Now()
	if strings.TrimSpace(cfg.EngramBinary) == "" {
		cfg.EngramBinary = "engram"
	}
	if strings.TrimSpace(cfg.TokenizerPath) == "" {
		return nil, fmt.Errorf("locomo engram: --tokenizer is required (Qwen3-0.6B tokenizer.json outside the repo)")
	}
	expectedSHA := cfg.DatasetSHA256
	if expectedSHA == "" {
		expectedSHA = DatasetSHA256
	}
	dataset, err := LoadDataset(cfg.DatasetPath, expectedSHA)
	if err != nil {
		return nil, err
	}
	tokenizer, err := LoadQwenTokenizer(cfg.TokenizerPath)
	if err != nil {
		return nil, err
	}
	tokenizerSHA, err := fileSHA256(cfg.TokenizerPath)
	if err != nil {
		return nil, fmt.Errorf("locomo engram: hash tokenizer %q: %w", cfg.TokenizerPath, err)
	}
	binaryPath, err := resolveEngramBinary(cfg.EngramBinary)
	if err != nil {
		return nil, err
	}
	version, err := engramVersion(binaryPath)
	if err != nil {
		return nil, err
	}
	binarySHA, err := fileSHA256(binaryPath)
	if err != nil {
		return nil, fmt.Errorf("locomo engram: hash engram binary %q: %w", binaryPath, err)
	}
	dataDir, err := newEngramDataDir(cfg.WorkDir)
	if err != nil {
		return nil, err
	}
	server, err := startEngramServer(binaryPath, dataDir)
	if err != nil {
		_ = os.RemoveAll(dataDir)
		return nil, err
	}
	client := newEngramHTTPClient(server.baseURL)
	report, runErr := runEngramBenchmark(cfg, started, dataset, tokenizer, client, dataDir, version, binarySHA, tokenizerSHA)
	server.close()
	rmErr := os.RemoveAll(dataDir)
	if runErr != nil {
		return nil, runErr
	}
	if rmErr != nil {
		return nil, fmt.Errorf("locomo engram: clean isolated data dir: %w", rmErr)
	}
	return report, nil
}

func runEngramBenchmark(cfg EngramConfig, started time.Time, dataset *Dataset, tokenizer *QwenTokenizer, backend engramBackend, dataDir, version, binarySHA, tokenizerSHA string) (*EngramReport, error) {
	scorer := NewCompleteEvidenceScorer(tokenizer)
	var (
		rankingScores     []questionScore
		completeScores    []completeQuestionScore
		rankingByConv     = make(map[string][]questionScore, len(dataset.Conversations))
		completeByConv    = make(map[string][]completeQuestionScore, len(dataset.Conversations))
		latencies         []float64
		excludedEmpty     = make([]ExcludedQuestion, 0)
		unresolved        = make([]UnresolvedEvidence, 0)
		turnsIngested     int
		verifiedObs       int
		trimmedTurns      int
		sessionsTotal     int
		questionsTotal    int
		excludedCategory5 int
		unresolvedQCount  int
		emptyExcluded     int
		observedMax       int
	)
	for _, conv := range dataset.Conversations {
		sessionID := "locomo-" + conv.SampleID
		if err := backend.createSession(sessionID, conv.SampleID, dataDir); err != nil {
			return nil, fmt.Errorf("locomo engram: conversation %s: create session: %w", conv.SampleID, err)
		}
		diaIDs := make(map[string]struct{}, len(conv.QA))
		turnTexts := make(map[string]string)
		for _, session := range conv.Sessions {
			for _, turn := range session.Turns {
				stored, err := backend.saveObservation(sessionID, engramObservationInput{
					SessionID: sessionID,
					Title:     turn.DiaID,
					Content:   turn.Text,
					Type:      EngramObservationType,
					Project:   conv.SampleID,
					Scope:     "project",
				})
				if err != nil {
					return nil, fmt.Errorf("locomo engram: conversation %s: ingest turn %s: %w", conv.SampleID, turn.DiaID, err)
				}
				// Engram v3.9.0 trims leading/trailing whitespace from content on
				// save (verified empirically); every other byte (including internal
				// whitespace) must match with no truncation.
				wantContent := strings.TrimSpace(turn.Text)
				if stored.Title != turn.DiaID || stored.Content != wantContent ||
					stored.Type != EngramObservationType || stored.Project != conv.SampleID {
					return nil, fmt.Errorf("locomo engram: conversation %s: turn %s stored mismatch (title=%q type=%q project=%q content_match=%t stored_len=%d want_len=%d)",
						conv.SampleID, turn.DiaID, stored.Title, stored.Type, stored.Project, stored.Content == wantContent, len(stored.Content), len(wantContent))
				}
				if wantContent != turn.Text {
					trimmedTurns++
				}
				turnsIngested++
				verifiedObs++
				diaIDs[turn.DiaID] = struct{}{}
				turnTexts[turn.DiaID] = turn.Text
			}
		}
		sessionsTotal += len(conv.Sessions)
		questionsTotal += len(conv.QA)

		var convComplete []completeQuestionScore
		for _, qa := range conv.QA {
			if qa.Category == CategoryAdversarial {
				excludedCategory5++
				continue
			}
			class, strict := ClassifyV2Question(qa, diaIDs)
			v1Refs, _ := ResolveEvidence(qa.Evidence, diaIDs)
			eligible := class == V2ClassScored
			switch class {
			case V2ClassUnresolvedEvidence:
				unresolvedQCount++
				for _, u := range strict.Unresolved {
					unresolved = append(unresolved, UnresolvedEvidence{
						SampleID: conv.SampleID,
						Category: qa.Category,
						Question: qa.Question,
						Token:    u.Token,
						Reason:   u.Reason,
					})
				}
			case V2ClassEmptyEvidence:
				emptyExcluded++
				rawEvidence := qa.Evidence
				if rawEvidence == nil {
					rawEvidence = []string{}
				}
				reason := "no evidence token resolved to an ingested turn"
				if len(qa.Evidence) == 0 {
					reason = "evidence is empty"
				}
				excludedEmpty = append(excludedEmpty, ExcludedQuestion{
					SampleID:    conv.SampleID,
					Category:    qa.Category,
					Question:    qa.Question,
					RawEvidence: rawEvidence,
					Reason:      reason,
				})
			}
			if len(v1Refs) == 0 {
				continue
			}

			start := time.Now()
			items, err := backend.search(qa.Question, conv.SampleID, EngramSearchRequestedLimit)
			if err != nil {
				return nil, fmt.Errorf("locomo engram: conversation %s: question %q: %w", conv.SampleID, qa.Question, err)
			}
			latencies = append(latencies, float64(time.Since(start).Microseconds())/1000.0)
			if len(items) > observedMax {
				observedMax = len(items)
			}

			contents := make([]string, 0, len(items))
			returned := make([][]string, 0, len(items))
			seenTurn := make(map[string]struct{})
			for _, item := range items {
				contents = append(contents, item.Content)
				if _, ok := diaIDs[item.Title]; !ok {
					returned = append(returned, []string{})
					continue
				}
				if _, dup := seenTurn[item.Title]; dup {
					continue
				}
				seenTurn[item.Title] = struct{}{}
				returned = append(returned, []string{item.Title})
			}
			score := questionScore{
				SampleID: conv.SampleID,
				Category: qa.Category,
				Score:    scoreQuestion(v1Refs, returned),
			}
			rankingScores = append(rankingScores, score)
			rankingByConv[conv.SampleID] = append(rankingByConv[conv.SampleID], score)
			if eligible {
				evidenceTexts := make([]string, 0, len(strict.Refs))
				for _, ref := range strict.Refs {
					evidenceTexts = append(evidenceTexts, turnTexts[ref])
				}
				result := completeQuestionScore{
					SampleID: conv.SampleID,
					Category: qa.Category,
					Result:   scorer.Score(contents, evidenceTexts),
				}
				completeScores = append(completeScores, result)
				convComplete = append(convComplete, result)
			}
		}
		completeByConv[conv.SampleID] = convComplete
	}

	byCategory := make(map[string]CompleteEvidenceCategory, len(ScoredCategories))
	for _, category := range ScoredCategories {
		group := make([]completeQuestionScore, 0)
		for _, s := range completeScores {
			if s.Category == category {
				group = append(group, s)
			}
		}
		byCategory[strconv.Itoa(category)] = CompleteEvidenceCategory{
			Name:                    CategoryName(category),
			CompleteEvidenceMetrics: aggregateCompleteEvidence(group),
		}
	}
	completeByConvReport := make(map[string]CompleteEvidenceMetrics, len(dataset.Conversations))
	rankingByConvReport := make(map[string]RankingMetrics, len(dataset.Conversations))
	for _, conv := range dataset.Conversations {
		completeByConvReport[conv.SampleID] = aggregateCompleteEvidence(completeByConv[conv.SampleID])
		rankingByConvReport[conv.SampleID] = aggregateScores(rankingByConv[conv.SampleID])
	}
	rankingByCategory := make(map[string]CategoryReport, len(ScoredCategories))
	for _, category := range ScoredCategories {
		group := make([]questionScore, 0)
		for _, s := range rankingScores {
			if s.Category == category {
				group = append(group, s)
			}
		}
		rankingByCategory[strconv.Itoa(category)] = CategoryReport{
			Name:           CategoryName(category),
			RankingMetrics: aggregateScores(group),
		}
	}

	now := time.Now
	if cfg.Now != nil {
		now = cfg.Now
	}
	adapter := EngramAdapterMeta{
		Mode:          "persistent local HTTP server (`engram serve <port>`)",
		ServerCommand: "engram serve <local-port>",
		Environment: map[string]string{
			"ENGRAM_DATA_DIR":        "<isolated temporary directory outside the repository; removed after run>",
			"ENGRAM_NO_UPDATE_CHECK": "1",
		},
		IsolatedDataDir:            "isolated temporary ENGRAM_DATA_DIR outside the repository (under --work-dir); removed after run; live/default Engram data directory never opened",
		LiveDataTouched:            false,
		SessionCreation:            "POST /sessions {id: locomo-<sample_id>, project: <sample_id>, directory: <isolated data dir>}",
		IngestRequest:              "POST /observations {session_id, title: dia_id, content: turn text as sent, type: manual, project: <sample_id>, scope: project}",
		SearchRequest:              "GET /search?q=<url-encoded question>&project=<sample_id>&limit=100 (match_mode omitted -> Engram default relevance)",
		ObservationType:            EngramObservationType,
		ObservationMapping:         map[string]string{"title": "dia_id", "content": "turn text sent verbatim (text-only; blip_caption and img_url ignored; Engram trims boundary whitespace on save, see content_verification)", "type": EngramObservationType, "project": "conversation sample_id", "session": "locomo-<sample_id>"},
		ContentVerification:        fmt.Sprintf("each saved observation read back with GET /observations/<id>; title, type and project exact; content matches turn text with no truncation except Engram v3.9.0 trims leading/trailing whitespace on save (%d/%d turns had boundary whitespace trimmed; internal whitespace preserved); %d/%d verified", trimmedTurns, turnsIngested, verifiedObs, turnsIngested),
		VerifiedObservations:       verifiedObs,
		BoundaryTrimmedTurns:       trimmedTurns,
		RequestedLimit:             EngramSearchRequestedLimit,
		EffectiveMaxResults:        EngramEffectiveMaxResults,
		ObservedMaxResultsReturned: observedMax,
		EffectiveLimitNote:         engramLimitNote,
		MatchMode:                  "default relevance (match_mode omitted): first half of results reserved for full-query matches, remainder ordered by relevance/OR (Engram v3.9.0 default, PR #2629)",
		EmbeddingPath:              "none: Engram v3.9.0 search is keyword FTS5 (SQLite observations_fts with trigram tokenizer, remove_diacritics); no embedding/semantic model configured or invoked",
	}

	report := &EngramReport{
		SchemaVersion: EngramSchemaVersion,
		Metadata: EngramMetadata{
			GeneratedAt:        now().UTC().Format(time.RFC3339),
			Dataset:            DatasetMeta{Name: DatasetName, Source: DatasetSource, URL: DatasetURL, Commit: DatasetCommit, SHA256: dataset.SHA256, Bytes: dataset.Bytes},
			Harness:            "openlore-bench locomo-engram",
			EngramVersion:      version,
			EngramBinarySHA256: binarySHA,
			Adapter:            adapter,
			Tokenizer:          TokenizerMeta{Name: QwenTokenizerName, Revision: QwenTokenizerRevision, File: "tokenizer.json", SHA256: tokenizerSHA, Mode: "exact", SpecialTokens: false, Separator: "newline"},
			Counts:             V2Counts{Conversations: len(dataset.Conversations), Sessions: sessionsTotal, TurnsIngested: turnsIngested, QuestionsTotal: questionsTotal, ExcludedCategory5: excludedCategory5, QuestionsConsidered: questionsTotal - excludedCategory5, QuestionsScored: len(completeScores), QuestionsExcluded: emptyExcluded + unresolvedQCount, ExcludedEmptyEvidence: emptyExcluded, ExcludedUnresolvedEvidence: unresolvedQCount, UnresolvedEvidenceTokens: len(unresolved), UnresolvedEvidenceQuestions: unresolvedQCount, RankingQuestionsScored: len(rankingScores)},
			Rules:              V2Rules{QuestionSet: v2SetRule, HitRule: v2HitRule, Cutoffs: map[string]string{"five": "first 5 results", "short": "first 400 tokens", "long": "first 1200 tokens"}, MaxResults: EngramSearchRequestedLimit},
			RuntimeSeconds:     time.Since(started).Seconds(),
			Host:               HostMeta{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH},
		},
		CompleteEvidence: EngramCompleteEvidenceSummary{
			Overall:        aggregateCompleteEvidence(completeScores),
			ByCategory:     byCategory,
			ByConversation: completeByConvReport,
		},
		Ranking: V2RankingReport{
			Note:           "v1-compatible ranking metrics: same 1,536 questions and canonical evidence resolution as v1, computed from the top 10 of the search response; returned titles map to turns only when title equals an ingested dia_id (adapter stores dia_id as title)",
			Overall:        aggregateScores(rankingScores),
			ByCategory:     rankingByCategory,
			ByConversation: rankingByConvReport,
		},
		Latency:             computeLatency(latencies),
		ExcludedQuestions:   excludedEmpty,
		UnresolvedEvidence:  unresolved,
		OpenLoreV2Reference: openLoreV2Reference(),
		ExternalSnapshot:    engramExternalComparisonSnapshot(),
	}
	return report, nil
}
