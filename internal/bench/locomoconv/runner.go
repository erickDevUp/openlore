package locomoconv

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

	"openlore/internal/bench/locomo"
	"openlore/internal/evals"
)

const (
	// SearchLimit is the memory_search limit passed for every query.
	SearchLimit = 100
	// TopK is the ranking top-K evaluated from the returned items.
	TopK = 10
	// RetrievalModeHybrid and RetrievalModeLexicalOnly are recorded in metadata.
	RetrievalModeHybrid      = "hybrid"
	RetrievalModeLexicalOnly = "lexical-only"
	// LexicalOnlyNote documents the lexical-only system configuration.
	LexicalOnlyNote = "lexical-only mode: no embedding model loaded; each fresh conversation bank cleared with 'openlore bank set-embedding --db <tmp> --bank default --clear' before ingest/search"
	// CostNote documents the retrieval-only cost.
	CostNote = "USD 0 (retrieval-only; local embeddings; no LLM answerer or judge)"
	// LegendProtocol is the fixed contract protocol label for this adaptation.
	LegendProtocol = "retrieval-only (adapted)"
	// SharedBankLegend declares the contract shared-bank semantics.
	SharedBankLegend = "one local shared bank for all agents: no per-agent ACLs, keys or private scopes; isolation is enforced at bank level (separate/forbidden bank) and by record tags agent/session/project; every agent may read and write everything in the shared bank"
	// TokensPerQueryLegend documents the mandatory tokens/query estimate.
	TokensPerQueryLegend = "Tokens returned per query estimated as chars/4 (ceil(total returned runes / 4)) over the contents of the top-10 returned memory_search results; reported mean / p50 / p95."
)

// Config configures one LoCoMo-Conv audition run.
type Config struct {
	OpenLoreBinary string
	DialogPath     string
	MultimemPath   string
	WorkDir        string
	TokenizerPath  string
	Model          string
	ModelFile      string
	LexicalOnly    bool
	SystemName     string
	SystemNote     string
	Repeats        int
	RunID          string
	DialogSHA256   string
	MultimemSHA256 string
	Now            func() time.Time
}

type queryOutcome struct {
	SampleID         string
	Style            string
	Scored           bool
	Score            evals.RankingScore
	Complete         locomo.CompleteEvidenceResult
	LatencyMs        float64
	TokensReturned   int
	UnresolvedTokens int
}

type questionScore struct {
	SampleID string
	Style    string
	Score    evals.RankingScore
}

type convRunResult struct {
	outcomes      []queryOutcome
	excluded      []ExcludedQuestion
	unresolved    []UnresolvedEvidence
	turnsIngested int
	ingestSeconds float64
	peakRSSBytes  uint64
	diskBytes     int64
}

type runResources struct {
	peakRSSBytes      uint64
	ingestSeconds     float64
	turnsIngested     int
	diskPeak          int64
	diskSum           int64
	conversationsSeen int
}

func (r *runResources) observeConversation(peakRSSBytes uint64, ingestSeconds float64, turns int, diskBytes int64) {
	if peakRSSBytes > r.peakRSSBytes {
		r.peakRSSBytes = peakRSSBytes
	}
	r.ingestSeconds += ingestSeconds
	r.turnsIngested += turns
	if diskBytes > r.diskPeak {
		r.diskPeak = diskBytes
	}
	r.diskSum += diskBytes
	r.conversationsSeen++
}

func (r runResources) metadata(runtimeSeconds float64) ResourcesMeta {
	meta := ResourcesMeta{
		PeakRSSMiB:                bytesToMiB(r.peakRSSBytes),
		PeakRSSMethod:             peakRSSMethod,
		IngestSeconds:             r.ingestSeconds,
		DiskPeakConversationBytes: r.diskPeak,
		DiskSumConversationsBytes: r.diskSum,
		DiskMethod:                diskMethod,
		RuntimeSeconds:            runtimeSeconds,
	}
	if r.ingestSeconds > 0 {
		meta.IngestTurnsPerSecond = float64(r.turnsIngested) / r.ingestSeconds
	}
	return meta
}

// Run executes the LoCoMo-Conv retrieval-only benchmark against the openlore
// binary as an MCP stdio black box and returns the aggregated report.
func Run(cfg Config) (*Report, error) {
	if cfg.Repeats <= 0 {
		cfg.Repeats = 1
	}
	if strings.TrimSpace(cfg.OpenLoreBinary) == "" {
		cfg.OpenLoreBinary = "openlore"
	}
	if cfg.LexicalOnly && strings.TrimSpace(cfg.Model) != "" {
		return nil, fmt.Errorf("locomoconv: --model cannot be combined with --lexical-only")
	}
	if strings.TrimSpace(cfg.TokenizerPath) == "" {
		return nil, fmt.Errorf("locomoconv: --tokenizer is required (Qwen3-0.6B tokenizer.json outside the repo)")
	}
	if strings.TrimSpace(cfg.RunID) == "" {
		return nil, fmt.Errorf("locomoconv: --run-id is required (<suite>@<version>-<YYYYMMDDThhmmZ>-<sha7>)")
	}
	if err := ValidateRunID(cfg.RunID); err != nil {
		return nil, err
	}
	expectedDialogSHA := cfg.DialogSHA256
	if expectedDialogSHA == "" {
		expectedDialogSHA = DatasetSHA256
	}
	expectedMultimemSHA := cfg.MultimemSHA256
	if expectedMultimemSHA == "" {
		expectedMultimemSHA = MultimemSHA256
	}
	dataset, err := LoadDataset(cfg.DialogPath, cfg.MultimemPath, expectedDialogSHA, expectedMultimemSHA)
	if err != nil {
		return nil, err
	}
	tokenizer, err := locomo.LoadQwenTokenizer(cfg.TokenizerPath)
	if err != nil {
		return nil, err
	}
	tokenizerSHA, err := fileSHA256(cfg.TokenizerPath)
	if err != nil {
		return nil, fmt.Errorf("locomoconv: hash tokenizer %q: %w", cfg.TokenizerPath, err)
	}
	scorer := locomo.NewCompleteEvidenceScorer(tokenizer)

	var (
		modelMeta     ModelMeta
		preseedModel  string
		modelFile     string
		retrievalMode = RetrievalModeHybrid
		systemName    = cfg.SystemName
		retrievalNote = cfg.SystemNote
	)
	if cfg.LexicalOnly {
		retrievalMode = RetrievalModeLexicalOnly
		if systemName == "" {
			systemName = RetrievalModeLexicalOnly
		}
		if retrievalNote == "" {
			retrievalNote = LexicalOnlyNote
		}
		modelMeta = ModelMeta{
			Name:          "none (embedding disabled)",
			BankMode:      "lexical-only via 'openlore bank set-embedding --db <tmp> --bank default --clear' on fresh DB",
			RetrievalMode: retrievalMode,
		}
	} else {
		modelDesc, explicitModel, err := resolveRunModel(cfg.Model)
		if err != nil {
			return nil, err
		}
		modelFile, err = resolveModelFile(modelDesc, cfg.ModelFile)
		if err != nil {
			return nil, err
		}
		if explicitModel {
			preseedModel = modelDesc.ID
		}
		if systemName == "" {
			systemName = "main-hybrid"
		}
		modelMeta = modelArtifactMeta(modelDesc, explicitModel, modelFile, retrievalMode)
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
		return nil, fmt.Errorf("locomoconv: hash openlore binary %q: %w", binaryPath, err)
	}

	queriesBySample := make(map[int][]Query, len(dataset.Conversations))
	for _, q := range dataset.Queries {
		queriesBySample[q.SampleIndex] = append(queriesBySample[q.SampleIndex], q)
	}

	now := time.Now
	if cfg.Now != nil {
		now = cfg.Now
	}
	report := &Report{
		SchemaVersion: SchemaVersion,
	}
	runs := make([]RepeatResult, 0, cfg.Repeats)
	var counts Counts
	var totalRuntime float64

	for repeat := 1; repeat <= cfg.Repeats; repeat++ {
		repeatStart := time.Now()
		var (
			outcomes       = make([]queryOutcome, 0, len(dataset.Queries))
			excluded       = make([]ExcludedQuestion, 0)
			unresolved     = make([]UnresolvedEvidence, 0)
			resources      runResources
			turnsIngested  int
			sessionsTotal  int
			byConvOutcomes = make(map[string][]queryOutcome)
		)
		for convIdx, conv := range dataset.Conversations {
			res, err := runConversation(conv, queriesBySample[convIdx], binaryPath, cfg.WorkDir, preseedModel, modelFile, cfg.LexicalOnly, scorer)
			if err != nil {
				return nil, err
			}
			resources.observeConversation(res.peakRSSBytes, res.ingestSeconds, res.turnsIngested, res.diskBytes)
			turnsIngested += res.turnsIngested
			sessionsTotal += len(conv.Sessions)
			outcomes = append(outcomes, res.outcomes...)
			excluded = append(excluded, res.excluded...)
			unresolved = append(unresolved, res.unresolved...)
			for _, o := range res.outcomes {
				byConvOutcomes[conv.SampleID] = append(byConvOutcomes[conv.SampleID], o)
			}
		}

		byStyle := make(map[string]StyleMetrics, len(ScoredStyles))
		for _, style := range ScoredStyles {
			byStyle[style] = aggregateStyle(filterStyle(outcomes, style))
		}
		byConv := make(map[string]RankingMetrics, len(dataset.Conversations))
		for _, conv := range dataset.Conversations {
			byConv[conv.SampleID] = aggregateRanking(filterScored(byConvOutcomes[conv.SampleID]))
		}
		run := RepeatResult{
			Repeat:             repeat,
			Overall:            aggregateStyle(outcomes),
			ByStyle:            byStyle,
			ByConversation:     byConv,
			Resources:          resources.metadata(time.Since(repeatStart).Seconds()),
			ExcludedQuestions:  excluded,
			UnresolvedEvidence: unresolved,
		}
		runs = append(runs, run)
		counts = buildCounts(dataset, outcomes, turnsIngested, sessionsTotal)
		totalRuntime += run.Resources.RuntimeSeconds
	}

	legend := LegendMeta{
		Protocol:       LegendProtocol,
		Embedder:       legendEmbedder(cfg, modelMeta, systemName),
		TokensPerQuery: TokensPerQueryLegend,
		SharedBank:     SharedBankLegend,
	}
	report.Metadata = Metadata{
		GeneratedAt:          now().UTC().Format(time.RFC3339),
		RunID:                cfg.RunID,
		System:               systemName,
		Legend:               legend,
		Gates:                benchmarkGates(),
		LexicalOnly:          cfg.LexicalOnly,
		RetrievalNote:        retrievalNote,
		OpenLoreVersion:      version,
		OpenLoreBinarySHA256: binarySHA,
		Model:                modelMeta,
		Dataset: DatasetMeta{
			Name:           DatasetName,
			Source:         DatasetSource,
			URL:            DatasetURL,
			Commit:         DatasetCommit,
			SHA256:         dataset.DialogSHA256,
			Bytes:          dataset.DialogBytes,
			MultimemName:   MultimemName,
			MultimemURL:    MultimemURL,
			MultimemSHA256: dataset.MultimemSHA256,
			MultimemBytes:  dataset.MultimemBytes,
			License:        LicenseNote,
		},
		Tokenizer: TokenizerMeta{
			Name:          locomo.QwenTokenizerName,
			Revision:      locomo.QwenTokenizerRevision,
			File:          filepath.Base(cfg.TokenizerPath),
			SHA256:        tokenizerSHA,
			Mode:          "exact",
			SpecialTokens: false,
			Separator:     "newline",
		},
		TopK:                TopK,
		Limit:               SearchLimit,
		Cost:                CostNote,
		Counts:              counts,
		RuntimeSecondsTotal: totalRuntime,
		Host:                HostMeta{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH},
	}
	report.Runs = runs
	report.Summary = summarizeRuns(runs)
	return report, nil
}

func runConversation(conv Conversation, queries []Query, binary, workDir, preseedModel, modelFile string, lexicalOnly bool, scorer *locomo.CompleteEvidenceScorer) (res convRunResult, err error) {
	dir, err := newConversationDir(workDir)
	if err != nil {
		return res, fmt.Errorf("locomoconv: conversation %s: %w", conv.SampleID, err)
	}
	defer os.RemoveAll(dir)
	dbPath := filepath.Join(dir, "openlore.db")
	if lexicalOnly {
		if err := clearBankEmbedding(binary, dbPath, dir); err != nil {
			return res, fmt.Errorf("locomoconv: conversation %s: %w", conv.SampleID, err)
		}
	} else if preseedModel != "" {
		if err := configureFreshBankModel(binary, dbPath, dir, preseedModel, modelFile); err != nil {
			return res, fmt.Errorf("locomoconv: conversation %s: %w", conv.SampleID, err)
		}
	}

	client, err := startMCPClient(binary, dbPath, dir, modelFile)
	if err != nil {
		return res, fmt.Errorf("locomoconv: conversation %s: %w", conv.SampleID, err)
	}
	closed := false
	defer func() {
		if closed {
			return
		}
		if cerr := client.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("locomoconv: conversation %s: %w", conv.SampleID, cerr)
		}
	}()

	ingestStart := time.Now()
	diaIDs, turnsIngested, err := ingestConversation(client, conv)
	res.ingestSeconds = time.Since(ingestStart).Seconds()
	if err != nil {
		return res, err
	}
	res.turnsIngested = turnsIngested
	turnTexts := conv.TurnTexts()
	readCache := make(map[string]string)

	for _, q := range queries {
		outcome := queryOutcome{SampleID: conv.SampleID, Style: q.Style}
		refs, unresolvedTokens := locomo.ResolveEvidence(q.Evidence, diaIDs)
		if len(unresolvedTokens) > 0 {
			outcome.UnresolvedTokens = len(unresolvedTokens)
			for _, u := range unresolvedTokens {
				res.unresolved = append(res.unresolved, UnresolvedEvidence{
					SampleID:  conv.SampleID,
					Style:     q.Style,
					QueryID:   q.QueryID,
					Category:  q.Category,
					QueryText: q.Text,
					Token:     u.Token,
					Reason:    u.Reason,
				})
			}
		}
		if len(refs) == 0 {
			rawEvidence := q.Evidence
			if rawEvidence == nil {
				rawEvidence = []string{}
			}
			reason := "no evidence token resolved to an ingested turn"
			if len(q.Evidence) == 0 {
				reason = "evidence is empty"
			}
			res.excluded = append(res.excluded, ExcludedQuestion{
				SampleID:    conv.SampleID,
				Style:       q.Style,
				QueryID:     q.QueryID,
				Category:    q.Category,
				QueryText:   q.Text,
				RawEvidence: rawEvidence,
				Reason:      reason,
			})
			res.outcomes = append(res.outcomes, outcome)
			continue
		}

		start := time.Now()
		var searchOut struct {
			Items []struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"items"`
		}
		if err := client.callTool("memory_search", map[string]any{"query": q.Text, "limit": SearchLimit}, &searchOut); err != nil {
			return res, fmt.Errorf("locomoconv: conversation %s: query %s/%s: %w", conv.SampleID, q.Style, q.QueryID, err)
		}
		outcome.LatencyMs = float64(time.Since(start).Microseconds()) / 1000.0
		topReturned := searchOut.Items
		if len(topReturned) > TopK {
			topReturned = topReturned[:TopK]
		}
		topTexts := make([]string, 0, len(topReturned))
		for _, item := range topReturned {
			topTexts = append(topTexts, item.Content)
		}
		outcome.TokensReturned = evals.ContextTokens(topTexts)

		returned := make([][]string, 0, len(searchOut.Items))
		contents := make([]string, 0, len(searchOut.Items))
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
					return res, fmt.Errorf("locomoconv: conversation %s: read result %q: %w", conv.SampleID, item.ID, err)
				}
				turnID = readOut.Tags["turn_id"]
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
		evidenceTexts := make([]string, 0, len(refs))
		for _, ref := range refs {
			if text := turnTexts[ref]; text != "" {
				evidenceTexts = append(evidenceTexts, text)
			}
		}
		outcome.Scored = true
		outcome.Score = scoreQuestion(refs, returned)
		outcome.Complete = scorer.Score(contents, evidenceTexts)
		res.outcomes = append(res.outcomes, outcome)
	}

	res.diskBytes = dirSize(dir)
	res.peakRSSBytes = client.peakRSSBytes()
	closed = true
	if err := client.Close(); err != nil {
		return res, fmt.Errorf("locomoconv: conversation %s: %w", conv.SampleID, err)
	}
	return res, nil
}

func ingestConversation(client *mcpClient, conv Conversation) (map[string]struct{}, int, error) {
	diaIDs := make(map[string]struct{})
	turns := 0
	for _, session := range conv.Sessions {
		for _, turn := range session.Turns {
			tags := map[string]string{
				"turn_id":      turn.DiaID,
				"session":      strconv.Itoa(session.Number),
				"speaker":      turn.Speaker,
				"session_date": session.DateTime,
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
				return nil, 0, fmt.Errorf("locomoconv: conversation %s: ingest turn %s: %w", conv.SampleID, turn.DiaID, err)
			}
			if len(out.EventIDs) == 0 {
				return nil, 0, fmt.Errorf("locomoconv: conversation %s: ingest turn %s: memory_remember returned no event_ids", conv.SampleID, turn.DiaID)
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

func filterStyle(outcomes []queryOutcome, style string) []queryOutcome {
	out := make([]queryOutcome, 0)
	for _, o := range outcomes {
		if o.Style == style {
			out = append(out, o)
		}
	}
	return out
}

func filterScored(outcomes []queryOutcome) []questionScore {
	out := make([]questionScore, 0)
	for _, o := range outcomes {
		if !o.Scored {
			continue
		}
		out = append(out, questionScore{SampleID: o.SampleID, Style: o.Style, Score: o.Score})
	}
	return out
}

func aggregateStyle(outcomes []queryOutcome) StyleMetrics {
	var (
		scores    []evals.RankingScore
		latencies []float64
		tokens    []float64
		five      int
		short     int
		long      int
	)
	for _, o := range outcomes {
		if !o.Scored {
			continue
		}
		scores = append(scores, o.Score)
		latencies = append(latencies, o.LatencyMs)
		tokens = append(tokens, float64(o.TokensReturned))
		if o.Complete.Five {
			five++
		}
		if o.Complete.Short {
			short++
		}
		if o.Complete.Long {
			long++
		}
	}
	var ranking evals.RankingScore
	if len(scores) > 0 {
		var r1, r3, r10, mrr, ndcg float64
		for _, s := range scores {
			r1 += s.RecallAt1
			r3 += s.RecallAt3
			r10 += s.RecallAt10
			mrr += s.MRR
			ndcg += s.NDCGAt10
		}
		n := float64(len(scores))
		ranking = evals.RankingScore{
			RecallAt1:  r1 / n,
			RecallAt3:  r3 / n,
			RecallAt10: r10 / n,
			MRR:        mrr / n,
			NDCGAt10:   ndcg / n,
		}
	}
	complete := CompleteMetrics{Questions: len(scores)}
	if len(scores) > 0 {
		n := float64(len(scores))
		complete.FiveHits = five
		complete.FivePercent = 100 * float64(five) / n
		complete.ShortHits = short
		complete.ShortPercent = 100 * float64(short) / n
		complete.LongHits = long
		complete.LongPercent = 100 * float64(long) / n
	}
	return StyleMetrics{
		Questions:        len(scores),
		RankingScore:     ranking,
		CompleteEvidence: complete,
		Latency:          computeLatency(latencies),
		TokensPerQuery:   computeTokenStats(tokens),
	}
}

func computeTokenStats(values []float64) TokenStats {
	stats := TokenStats{Queries: len(values)}
	if len(values) == 0 {
		return stats
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	stats.Mean = sum / float64(len(values))
	stats.P50 = evals.PercentileNearestRank(values, 50)
	stats.P95 = evals.PercentileNearestRank(values, 95)
	return stats
}

func aggregateRanking(scores []questionScore) RankingMetrics {
	metrics := RankingMetrics{Questions: len(scores)}
	if len(scores) == 0 {
		return metrics
	}
	var r1, r3, r10, mrr, ndcg float64
	for _, s := range scores {
		r1 += s.Score.RecallAt1
		r3 += s.Score.RecallAt3
		r10 += s.Score.RecallAt10
		mrr += s.Score.MRR
		ndcg += s.Score.NDCGAt10
	}
	n := float64(len(scores))
	metrics.RankingScore = evals.RankingScore{
		RecallAt1:  r1 / n,
		RecallAt3:  r3 / n,
		RecallAt10: r10 / n,
		MRR:        mrr / n,
		NDCGAt10:   ndcg / n,
	}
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
	stats.P50Ms = evals.PercentileNearestRank(values, 50)
	stats.P95Ms = evals.PercentileNearestRank(values, 95)
	return stats
}

func buildCounts(dataset *Dataset, outcomes []queryOutcome, turnsIngested, sessionsTotal int) Counts {
	counts := Counts{
		Conversations: len(dataset.Conversations),
		Sessions:      sessionsTotal,
		TurnsIngested: turnsIngested,
		QueriesTotal:  len(outcomes),
		ByStyle:       make(map[string]StyleCounts, len(ScoredStyles)),
	}
	for _, style := range ScoredStyles {
		counts.ByStyle[style] = StyleCounts{}
	}
	for _, o := range outcomes {
		sc := counts.ByStyle[o.Style]
		sc.QuestionsTotal++
		if o.Scored {
			sc.QuestionsScored++
			counts.QueriesScored++
		} else {
			sc.QuestionsExcluded++
			counts.QueriesExcluded++
		}
		if o.UnresolvedTokens > 0 {
			sc.UnresolvedEvidenceTokens += o.UnresolvedTokens
			sc.UnresolvedEvidenceQuestions++
			counts.UnresolvedEvidenceTokens += o.UnresolvedTokens
			counts.UnresolvedEvidenceQuestions++
		}
		counts.ByStyle[o.Style] = sc
	}
	for _, conv := range dataset.Conversations {
		for _, qa := range conv.QA {
			counts.SupportiveMemoryEntries += len(qa.SupportiveMemory)
		}
	}
	return counts
}

func metricRange(values []float64) MetricRange {
	if len(values) == 0 {
		return MetricRange{}
	}
	minV, maxV, sum := values[0], values[0], 0.0
	for _, v := range values {
		sum += v
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	return MetricRange{Mean: sum / float64(len(values)), Min: minV, Max: maxV, Spread: maxV - minV}
}

func metricsRangeFromStyles(styles []StyleMetrics) MetricsRange {
	out := MetricsRange{}
	if len(styles) == 0 {
		return out
	}
	out.Questions = styles[len(styles)-1].Questions
	var r1, r3, r10, mrr, ndcg, five, short, long, p50, p95, tokMean, tokP50, tokP95 []float64
	for _, s := range styles {
		r1 = append(r1, s.RecallAt1)
		r3 = append(r3, s.RecallAt3)
		r10 = append(r10, s.RecallAt10)
		mrr = append(mrr, s.MRR)
		ndcg = append(ndcg, s.NDCGAt10)
		five = append(five, s.CompleteEvidence.FivePercent)
		short = append(short, s.CompleteEvidence.ShortPercent)
		long = append(long, s.CompleteEvidence.LongPercent)
		p50 = append(p50, s.Latency.P50Ms)
		p95 = append(p95, s.Latency.P95Ms)
		tokMean = append(tokMean, s.TokensPerQuery.Mean)
		tokP50 = append(tokP50, s.TokensPerQuery.P50)
		tokP95 = append(tokP95, s.TokensPerQuery.P95)
	}
	out.RecallAt1 = metricRange(r1)
	out.RecallAt3 = metricRange(r3)
	out.RecallAt10 = metricRange(r10)
	out.MRR = metricRange(mrr)
	out.NDCGAt10 = metricRange(ndcg)
	out.Five = metricRange(five)
	out.Short = metricRange(short)
	out.Long = metricRange(long)
	out.LatencyP50 = metricRange(p50)
	out.LatencyP95 = metricRange(p95)
	out.TokensMean = metricRange(tokMean)
	out.TokensP50 = metricRange(tokP50)
	out.TokensP95 = metricRange(tokP95)
	return out
}

func summarizeRuns(runs []RepeatResult) Summary {
	summary := Summary{Repeats: len(runs), ByStyle: make(map[string]MetricsRange, len(ScoredStyles))}
	if len(runs) == 0 {
		return summary
	}
	overall := make([]StyleMetrics, 0, len(runs))
	byStyle := make(map[string][]StyleMetrics, len(ScoredStyles))
	for _, style := range ScoredStyles {
		byStyle[style] = make([]StyleMetrics, 0, len(runs))
	}
	for _, run := range runs {
		overall = append(overall, run.Overall)
		for _, style := range ScoredStyles {
			byStyle[style] = append(byStyle[style], run.ByStyle[style])
		}
	}
	summary.Overall = metricsRangeFromStyles(overall)
	for _, style := range ScoredStyles {
		summary.ByStyle[style] = metricsRangeFromStyles(byStyle[style])
	}
	return summary
}

func resolveBinary(name string) (string, error) {
	resolved, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("locomoconv: openlore binary %q not found: %w", name, err)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return "", fmt.Errorf("locomoconv: resolve openlore binary %q: %w", name, err)
	}
	return abs, nil
}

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
	dir, err := os.MkdirTemp(base, "openlore-bench-locomoconv-")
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
		return "", fmt.Errorf("locomoconv: run %q --version: %w (stderr: %s)", binary, err, strings.TrimSpace(stderr.String()))
	}
	version := strings.TrimSpace(stdout.String())
	if version == "" {
		return "", fmt.Errorf("locomoconv: %q --version printed no version", binary)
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

func legendEmbedder(cfg Config, modelMeta ModelMeta, systemName string) string {
	if cfg.LexicalOnly {
		return "none (lexical-only; no embedding model loaded)"
	}
	parts := []string{modelMeta.Name}
	if modelMeta.Precision != "" {
		parts = append(parts, modelMeta.Precision)
	}
	if modelMeta.ONNXFile != "" {
		parts = append(parts, modelMeta.ONNXFile)
	}
	desc := strings.Join(parts, " ") + " (hybrid FTS5+RRF)"
	if systemName == "broken-retrieval-disabled" {
		desc += "; retrieval disabled in scratch build (D5)"
	}
	return desc
}

func benchmarkGates() GatesMeta {
	return GatesMeta{
		Leaks: GateMeta{
			Status: "n/a",
			Reason: "no cross-bank leak scenario: each conversation runs in an isolated fresh temp SQLite DB with one bank; leaks=0 is not measured by a cross-bank test",
		},
		Abstention: GateMeta{
			Status: "n/a",
			Reason: "LoCoMo-Conv queries all expect gold evidence; there are no unanswerable/abstention cases (empty-evidence rows are excluded queries, not abstention tests)",
		},
		AsOf: GateMeta{
			Status: "n/a",
			Reason: "no as_of/time-filter query in LoCoMo-Conv; the adapter never passes as_of",
		},
		Lineage: GateMeta{
			Status: "n/a",
			Reason: "no derived or superseded memories are created; only kind=turn turns are remembered, so there is no lineage/supersession expectation",
		},
	}
}
