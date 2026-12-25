package locomo

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// LoCoMo v2 benchmark constants: the external complete-evidence rules
// published by AgentMemory (snapshot 2026-12-12).
const (
	// V2SearchLimit is the memory_search limit used for every v2 question.
	V2SearchLimit = 100
	// CutoffFiveResults is the "five" cutoff: first 5 results.
	CutoffFiveResults = 5
	// CutoffShortTokens is the "short" cutoff: first 400 tokens.
	CutoffShortTokens = 400
	// CutoffLongTokens is the "long" cutoff: first 1200 tokens.
	CutoffLongTokens = 1200

	v2HitRule = "returned text (whitespace-normalized) must contain every cited evidence turn in full; identical text can satisfy multiple citations; no LLM answerer or judge"
	v2SetRule = "1,540 non-adversarial questions minus 4 with empty evidence minus 5 with unresolved turn IDs under strict raw evidence matching (split on ';' and whitespace, raw token compared to ingested dia_ids, no zero-pad canonicalization)"

	// Retrieval mode values recorded in v2 report metadata.
	RetrievalModeHybrid      = "hybrid"
	RetrievalModeLexicalOnly = "lexical-only"

	// AblationNoNeighbors is the ablation label recorded in v2 report metadata.
	AblationNoNeighbors = "no-neighbors"
	// V2NoNeighborsModeNote documents the no-neighbors ablation in v2 reports.
	V2NoNeighborsModeNote = "ablation (no-neighbors): turn_id tag omitted at ingest (session kept; FTS5 v3 +/-1 neighbor expansion is inactive); ranking maps returned items via memory_read tags.dia_id; not the normal configuration"
	// V2LexicalOnlyModeNote documents the preliminary lexical-only mode.
	V2LexicalOnlyModeNote = "preliminary lexical-only run: no embedding model loaded; each fresh conversation bank cleared with `openlore bank set-embedding --db <tmp> --bank default --clear` before ingest/search; not the hybrid benchmark"
	// V2LexicalNoNeighborsModeNote documents the lexical-only no-neighbors ablation.
	V2LexicalNoNeighborsModeNote = "preliminary lexical-only ablation (no-neighbors): no embedding model loaded; turn_id tag omitted at ingest (session kept; FTS5 v3 +/-1 neighbor expansion is inactive); ranking maps returned items via memory_read tags.dia_id; not the normal configuration"
)

// V2Config configures one LoCoMo v2 benchmark run.
type V2Config struct {
	// OpenLoreBinary is the openlore binary path or PATH name (default "openlore").
	OpenLoreBinary string
	// DatasetPath is the locomo10.json path; the file is never committed.
	DatasetPath string
	// WorkDir is an optional base directory for per-conversation temp dirs.
	WorkDir string
	// DatasetSHA256 overrides the expected dataset hash (tests only).
	DatasetSHA256 string
	// TokenizerPath is the Qwen3 tokenizer.json path outside the repository.
	TokenizerPath string
	// Model optionally selects a registered embedding model id for the run.
	// Empty keeps the fresh-bank default without touching the bank config;
	// otherwise each fresh temp DB is configured with 'bank set-embedding'.
	Model string
	// ModelFile optionally forces one of the model descriptor's ONNX
	// candidates for the spawned openlore processes. Empty uses descriptor
	// candidate order.
	ModelFile string
	// QueriesJSONPath is an optional frozen query-writer JSON file; when set,
	// each memory_search uses its frozen query instead of the raw question.
	QueriesJSONPath string
	// NoNeighbors omits the turn_id tag at ingest (keeping session) so FTS5 v3
	// +/-1 neighbor expansion is inactive; ranking uses the dia_id tag for the
	// ablated mapping. Ablation only, not a normal configuration.
	NoNeighbors bool
	// LexicalOnly clears each fresh bank's embedding config before ingest and
	// search (no embedding model loaded); preliminary lexical-only diagnostic.
	LexicalOnly bool
	// Now is an optional clock for generated_at; default time.Now.
	Now func() time.Time
}

// StrictResolution is the strict raw-token resolution of one question's evidence.
type StrictResolution struct {
	Refs       []string
	Unresolved []UnresolvedToken
}

// ResolveEvidenceStrict splits evidence on ';' and whitespace and compares each
// raw token verbatim to the conversation's ingested dia_ids. Unlike
// ResolveEvidence it never canonicalizes (no zero-pad normalization), matching
// the external 1,531-question set rule.
func ResolveEvidenceStrict(rawEvidence []string, diaIDs map[string]struct{}) StrictResolution {
	var res StrictResolution
	seenRef := make(map[string]struct{})
	seenUnresolved := make(map[string]struct{})
	for _, raw := range rawEvidence {
		for _, token := range SplitEvidenceTokens(raw) {
			if _, ok := diaIDs[token]; ok {
				if _, dup := seenRef[token]; dup {
					continue
				}
				seenRef[token] = struct{}{}
				res.Refs = append(res.Refs, token)
				continue
			}
			if _, dup := seenUnresolved[token]; dup {
				continue
			}
			seenUnresolved[token] = struct{}{}
			reason := "not found in conversation turns"
			if _, ok := CanonicalizeEvidenceToken(token); !ok {
				reason = "malformed token"
			}
			res.Unresolved = append(res.Unresolved, UnresolvedToken{Token: token, Reason: reason})
		}
	}
	return res
}

// V2QuestionClass classifies one non-adversarial question for the v2 set.
type V2QuestionClass int

const (
	// V2ClassScored is a question in the 1,531-question complete-evidence set.
	V2ClassScored V2QuestionClass = iota
	// V2ClassEmptyEvidence is a question with no evidence tokens.
	V2ClassEmptyEvidence
	// V2ClassUnresolvedEvidence is a question with at least one unresolved raw token.
	V2ClassUnresolvedEvidence
)

// ClassifyV2Question applies the strict raw-token rule: any unresolved token
// excludes the question; otherwise no tokens means empty evidence; otherwise
// the question is scored.
func ClassifyV2Question(qa QA, diaIDs map[string]struct{}) (V2QuestionClass, StrictResolution) {
	strict := ResolveEvidenceStrict(qa.Evidence, diaIDs)
	if len(strict.Unresolved) > 0 {
		return V2ClassUnresolvedEvidence, strict
	}
	if len(strict.Refs) == 0 {
		return V2ClassEmptyEvidence, strict
	}
	return V2ClassScored, strict
}

// NormalizeWhitespace collapses every run of Unicode whitespace to one ASCII
// space and trims both ends.
func NormalizeWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// CompleteEvidenceResult holds the three cutoff outcomes for one question.
type CompleteEvidenceResult struct {
	Five  bool
	Short bool
	Long  bool
}

// CompleteEvidenceScorer evaluates the complete-evidence hit rule on ordered
// memory_search result contents.
type CompleteEvidenceScorer struct {
	tokenizer *QwenTokenizer
}

// NewCompleteEvidenceScorer returns a scorer backed by an exact tokenizer.
func NewCompleteEvidenceScorer(tokenizer *QwenTokenizer) *CompleteEvidenceScorer {
	return &CompleteEvidenceScorer{tokenizer: tokenizer}
}

// Score evaluates the five/short/long cutoffs for one question. contents are
// the ordered memory_search item content strings returned to the agent;
// evidenceTexts are the full turn texts of the cited evidence turns.
func (s *CompleteEvidenceScorer) Score(contents []string, evidenceTexts []string) CompleteEvidenceResult {
	normalized := make([]string, 0, len(evidenceTexts))
	for _, text := range evidenceTexts {
		if n := NormalizeWhitespace(text); n != "" {
			normalized = append(normalized, n)
		}
	}
	if len(normalized) == 0 {
		return CompleteEvidenceResult{}
	}
	containsAll := func(text string) bool {
		norm := NormalizeWhitespace(text)
		for _, evidence := range normalized {
			if !strings.Contains(norm, evidence) {
				return false
			}
		}
		return true
	}

	fiveText := strings.Join(contents, "\n")
	if len(contents) > CutoffFiveResults {
		fiveText = strings.Join(contents[:CutoffFiveResults], "\n")
	}

	joined := strings.Join(contents, "\n")
	offsets := s.tokenizer.TokenOffsets(joined)
	totalTokens := len(offsets) - 1
	prefix := func(maxTokens int) string {
		if maxTokens >= totalTokens {
			return joined
		}
		return joined[:offsets[maxTokens]]
	}
	return CompleteEvidenceResult{
		Five:  containsAll(fiveText),
		Short: containsAll(prefix(CutoffShortTokens)),
		Long:  containsAll(prefix(CutoffLongTokens)),
	}
}

type completeQuestionScore struct {
	SampleID string
	Category int
	Result   CompleteEvidenceResult
}

type conversationResultV2 struct {
	rankingScores     []questionScore
	completeScores    []completeQuestionScore
	latencies         []float64
	excludedEmpty     []ExcludedQuestion
	unresolved        []UnresolvedEvidence
	turnsIngested     int
	excludedCategory5 int
	unresolvedCount   int
	emptyCount        int
	ingestSeconds     float64
	peakRSSBytes      uint64
}

// RunV2 executes the LoCoMo v2 benchmark: the 1,531-question set scored with
// the external complete-evidence rules, plus the v1-compatible ranking metrics
// for continuity. One memory_search call with limit 100 is made per question
// that has at least one resolved evidence token (1,531 + 5 unresolved-evidence
// questions for the ranking section; the 4 empty-evidence questions are never
// queried).
func RunV2(cfg V2Config) (*V2Report, error) {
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
	if strings.TrimSpace(cfg.TokenizerPath) == "" {
		return nil, fmt.Errorf("locomo v2: --tokenizer is required (Qwen3-0.6B tokenizer.json outside the repo)")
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
		return nil, fmt.Errorf("locomo v2: hash tokenizer %q: %w", cfg.TokenizerPath, err)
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
		return nil, fmt.Errorf("locomo v2: hash openlore binary %q: %w", binaryPath, err)
	}
	queryMode := "raw-question"
	var queries *FrozenQueries
	var queriesMeta *QueriesJSONMeta
	if strings.TrimSpace(cfg.QueriesJSONPath) != "" {
		queries, err = LoadFrozenQueries(cfg.QueriesJSONPath, dataset.SHA256, dataset)
		if err != nil {
			return nil, err
		}
		meta := queries.Meta()
		queriesMeta = &meta
		queryMode = "frozen-json"
	}

	scorer := NewCompleteEvidenceScorer(tokenizer)
	var (
		rankingScores     []questionScore
		completeScores    []completeQuestionScore
		rankingByConv     = make(map[string][]questionScore, len(dataset.Conversations))
		latencies         []float64
		excludedEmpty     = make([]ExcludedQuestion, 0)
		unresolved        = make([]UnresolvedEvidence, 0)
		turnsIngested     int
		sessionsTotal     int
		questionsTotal    int
		excludedCategory5 int
		unresolvedQCount  int
		emptyExcluded     int
		resources         runResources
	)
	for _, conv := range dataset.Conversations {
		res, err := runConversationV2(conv, binaryPath, cfg.WorkDir, scorer, preseedModel, modelFile, cfg.LexicalOnly, cfg.NoNeighbors, queries)
		if err != nil {
			return nil, err
		}
		resources.observeConversation(res.peakRSSBytes, res.ingestSeconds, res.turnsIngested)
		turnsIngested += res.turnsIngested
		sessionsTotal += len(conv.Sessions)
		questionsTotal += len(conv.QA)
		excludedCategory5 += res.excludedCategory5
		unresolvedQCount += res.unresolvedCount
		emptyExcluded += res.emptyCount
		excludedEmpty = append(excludedEmpty, res.excludedEmpty...)
		unresolved = append(unresolved, res.unresolved...)
		latencies = append(latencies, res.latencies...)
		rankingScores = append(rankingScores, res.rankingScores...)
		completeScores = append(completeScores, res.completeScores...)
		rankingByConv[conv.SampleID] = append(rankingByConv[conv.SampleID], res.rankingScores...)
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
	rankingByConvReport := make(map[string]RankingMetrics, len(dataset.Conversations))
	for _, conv := range dataset.Conversations {
		rankingByConvReport[conv.SampleID] = aggregateScores(rankingByConv[conv.SampleID])
	}

	ablation := ""
	retrievalMode := RetrievalModeHybrid
	modeNote := ""
	model := modelArtifactMeta(modelDesc, explicitModel, modelFile)
	if cfg.LexicalOnly {
		model = ModelMeta{
			Name:     "none (lexical-only; no embedding model loaded)",
			BankMode: "lexical-only (fresh bank embedding config cleared via openlore bank set-embedding --clear before ingest)",
		}
		retrievalMode = RetrievalModeLexicalOnly
		modeNote = V2LexicalOnlyModeNote
	}
	if cfg.NoNeighbors {
		ablation = AblationNoNeighbors
		if cfg.LexicalOnly {
			modeNote = V2LexicalNoNeighborsModeNote
		} else {
			modeNote = V2NoNeighborsModeNote
		}
	}

	now := time.Now
	if cfg.Now != nil {
		now = cfg.Now
	}
	report := &V2Report{
		SchemaVersion: V2SchemaVersion,
		Metadata: V2Metadata{
			GeneratedAt:          now().UTC().Format(time.RFC3339),
			Dataset:              DatasetMeta{Name: DatasetName, Source: DatasetSource, URL: DatasetURL, Commit: DatasetCommit, SHA256: dataset.SHA256, Bytes: dataset.Bytes},
			OpenLoreVersion:      version,
			OpenLoreBinarySHA256: binarySHA,
			QueryMode:            queryMode,
			QueriesJSON:          queriesMeta,
			NoNeighbors:          cfg.NoNeighbors,
			Ablation:             ablation,
			ModeNote:             modeNote,
			Model:                model,
			Resources:            resources.metadata(),
			RetrievalMode:        retrievalMode,
			LexicalOnly:          cfg.LexicalOnly,
			TopK:                 TopK,
			Limit:                V2SearchLimit,
			ExcludedCategories:   []int{CategoryAdversarial},
			Counts: V2Counts{
				Conversations:               len(dataset.Conversations),
				Sessions:                    sessionsTotal,
				TurnsIngested:               turnsIngested,
				QuestionsTotal:              questionsTotal,
				ExcludedCategory5:           excludedCategory5,
				QuestionsConsidered:         questionsTotal - excludedCategory5,
				QuestionsScored:             len(completeScores),
				QuestionsExcluded:           emptyExcluded + unresolvedQCount,
				ExcludedEmptyEvidence:       emptyExcluded,
				ExcludedUnresolvedEvidence:  unresolvedQCount,
				UnresolvedEvidenceTokens:    len(unresolved),
				UnresolvedEvidenceQuestions: unresolvedQCount,
				RankingQuestionsScored:      len(rankingScores),
			},
			Rules: V2Rules{
				QuestionSet: v2SetRule,
				HitRule:     v2HitRule,
				Cutoffs: map[string]string{
					"five":  "first 5 results",
					"short": "first 400 tokens",
					"long":  "first 1200 tokens",
				},
				MaxResults: V2SearchLimit,
			},
			Tokenizer: TokenizerMeta{
				Name:          QwenTokenizerName,
				Revision:      QwenTokenizerRevision,
				File:          "tokenizer.json",
				SHA256:        tokenizerSHA,
				Mode:          "exact",
				SpecialTokens: false,
				Separator:     "newline",
			},
			RuntimeSeconds: time.Since(started).Seconds(),
			Host:           HostMeta{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH},
		},
		CompleteEvidence: CompleteEvidenceSummary{
			Overall:    aggregateCompleteEvidence(completeScores),
			ByCategory: byCategory,
		},
		Ranking: V2RankingReport{
			Note:           "v1-compatible ranking metrics: same 1,536 questions and canonical evidence resolution as v1, computed from the top 10 of the limit-100 memory_search response",
			Overall:        aggregateScores(rankingScores),
			ByCategory:     rankingByCategory,
			ByConversation: rankingByConvReport,
		},
		Latency:            computeLatency(latencies),
		ExcludedQuestions:  excludedEmpty,
		UnresolvedEvidence: unresolved,
		ExternalSnapshot:   externalComparisonSnapshot(),
	}
	return report, nil
}

func runConversationV2(conv Conversation, binary, workDir string, scorer *CompleteEvidenceScorer, modelID, modelFile string, lexicalOnly, noNeighbors bool, queries *FrozenQueries) (res conversationResultV2, err error) {
	dir, err := newConversationDir(workDir)
	if err != nil {
		return res, fmt.Errorf("locomo: conversation %s: %w", conv.SampleID, err)
	}
	defer os.RemoveAll(dir)
	dbPath := filepath.Join(dir, "openlore.db")
	if lexicalOnly {
		if err := clearBankEmbedding(binary, dbPath, dir); err != nil {
			return res, fmt.Errorf("locomo: conversation %s: %w", conv.SampleID, err)
		}
	} else if modelID != "" {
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

	ingestStart := time.Now()
	diaIDs, turnsIngested, err := ingestConversation(client, conv, noNeighbors)
	res.ingestSeconds = time.Since(ingestStart).Seconds()
	if err != nil {
		return res, err
	}
	res.turnsIngested = turnsIngested
	turnTexts := make(map[string]string, len(diaIDs))
	for _, session := range conv.Sessions {
		for _, turn := range session.Turns {
			turnTexts[turn.DiaID] = turn.Text
		}
	}

	rankingTagKey := "turn_id"
	if noNeighbors {
		rankingTagKey = "dia_id"
	}
	readCache := make(map[string]string)
	for qaIndex, qa := range conv.QA {
		if qa.Category == CategoryAdversarial {
			res.excludedCategory5++
			continue
		}
		class, strict := ClassifyV2Question(qa, diaIDs)
		v1Refs, _ := ResolveEvidence(qa.Evidence, diaIDs)

		eligible := class == V2ClassScored
		switch class {
		case V2ClassUnresolvedEvidence:
			res.unresolvedCount++
			for _, u := range strict.Unresolved {
				res.unresolved = append(res.unresolved, UnresolvedEvidence{
					SampleID: conv.SampleID,
					Category: qa.Category,
					Question: qa.Question,
					Token:    u.Token,
					Reason:   u.Reason,
				})
			}
		case V2ClassEmptyEvidence:
			res.emptyCount++
			rawEvidence := qa.Evidence
			if rawEvidence == nil {
				rawEvidence = []string{}
			}
			reason := "no evidence token resolved to an ingested turn"
			if len(qa.Evidence) == 0 {
				reason = "evidence is empty"
			}
			res.excludedEmpty = append(res.excludedEmpty, ExcludedQuestion{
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

		searchQuery := qa.Question
		if queries != nil {
			searchQuery, err = queries.Query(conv.SampleID, qaIndex, qa.Question)
			if err != nil {
				return res, fmt.Errorf("locomo: conversation %s: question %q: %w", conv.SampleID, qa.Question, err)
			}
		}
		start := time.Now()
		var searchOut struct {
			Items []struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"items"`
		}
		if err := client.callTool("memory_search", map[string]any{"query": searchQuery, "limit": V2SearchLimit}, &searchOut); err != nil {
			return res, fmt.Errorf("locomo: conversation %s: question %q: %w", conv.SampleID, qa.Question, err)
		}
		res.latencies = append(res.latencies, float64(time.Since(start).Microseconds())/1000.0)

		contents := make([]string, 0, len(searchOut.Items))
		returned := make([][]string, 0, len(searchOut.Items))
		seenTurn := make(map[string]struct{})
		for _, item := range searchOut.Items {
			contents = append(contents, item.Content)
			turnID, ok := readCache[item.ID]
			if !ok {
				var readOut struct {
					RecordType string            `json:"record_type"`
					Tags       map[string]string `json:"tags"`
				}
				if err := client.callTool("memory_read", map[string]any{"id": item.ID}, &readOut); err != nil {
					return res, fmt.Errorf("locomo: conversation %s: read result %q: %w", conv.SampleID, item.ID, err)
				}
				turnID = readOut.Tags[rankingTagKey]
				readCache[item.ID] = turnID
			}
			if turnID == "" {
				returned = append(returned, []string{})
				continue
			}
			if _, dup := seenTurn[turnID]; dup {
				continue
			}
			seenTurn[turnID] = struct{}{}
			returned = append(returned, []string{turnID})
		}
		res.rankingScores = append(res.rankingScores, questionScore{
			SampleID: conv.SampleID,
			Category: qa.Category,
			Score:    scoreQuestion(v1Refs, returned),
		})
		if eligible {
			evidenceTexts := make([]string, 0, len(strict.Refs))
			for _, ref := range strict.Refs {
				evidenceTexts = append(evidenceTexts, turnTexts[ref])
			}
			res.completeScores = append(res.completeScores, completeQuestionScore{
				SampleID: conv.SampleID,
				Category: qa.Category,
				Result:   scorer.Score(contents, evidenceTexts),
			})
		}
	}

	res.peakRSSBytes = client.peakRSSBytes()
	closed = true
	if err := client.Close(); err != nil {
		return res, fmt.Errorf("locomo: conversation %s: %w", conv.SampleID, err)
	}
	return res, nil
}

func aggregateCompleteEvidence(scores []completeQuestionScore) CompleteEvidenceMetrics {
	metrics := CompleteEvidenceMetrics{Questions: len(scores)}
	for _, s := range scores {
		if s.Result.Five {
			metrics.Five.Hits++
		}
		if s.Result.Short {
			metrics.Short.Hits++
		}
		if s.Result.Long {
			metrics.Long.Hits++
		}
	}
	metrics.Five.Percent = percentOf(metrics.Five.Hits, metrics.Questions)
	metrics.Short.Percent = percentOf(metrics.Short.Hits, metrics.Questions)
	metrics.Long.Percent = percentOf(metrics.Long.Hits, metrics.Questions)
	return metrics
}

func percentOf(hits, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(hits) * 100 / float64(total)
}
