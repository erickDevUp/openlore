package memoryagentbench

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"openlore/internal/evals"
)

// LMEConfig configures one LME(S*) run.
type LMEConfig struct {
	CommonConfig
	// SplitSessionsPerDialogue ingests only the first N context sessions of
	// each shared dialogue and scores questions whose gold sessions all fall
	// inside that prefix (0 = full context). Set to a small value only when
	// the pre-registered >30 min full-ingest threshold rules out the full run;
	// the split is recorded in the report.
	SplitSessionsPerDialogue int
}

// RunLME executes the LME(S*) retrieval-only audition.
func RunLME(cfg LMEConfig) (*LMEReport, error) {
	started := time.Now()
	if err := cfg.applyDefaults(); err != nil {
		return nil, err
	}
	mainBin, err := resolveBinary(cfg.OpenLoreBinary)
	if err != nil {
		return nil, err
	}
	brokenBin := ""
	for _, sys := range cfg.Systems {
		if sys == SystemBroken {
			if cfg.BrokenBinary == "" {
				return nil, errors.New("memoryagentbench: broken system requested but --broken-openlore is empty")
			}
			brokenBin, err = resolveBinary(cfg.BrokenBinary)
			if err != nil {
				return nil, err
			}
		}
	}

	if _, err := VerifyFileSHA256(filepath.Join(cfg.CacheDir, "raw", "Accurate_Retrieval.parquet"), LMEAccurateRetrievalSHA256, LMEAccurateRetrievalBytes); err != nil {
		return nil, fmt.Errorf("memoryagentbench: raw parquet: %w", err)
	}
	rows, err := LoadLMERows(filepath.Join(cfg.CacheDir, ExtractedLMEFile), ExtractedLMESHA256)
	if err != nil {
		return nil, err
	}
	if len(rows) != 5 {
		return nil, fmt.Errorf("memoryagentbench: LME rows = %d, want 5", len(rows))
	}

	fullTurns := 0
	fullQuestions := 0
	for _, row := range rows {
		fullQuestions += len(row.Questions)
		for _, session := range row.ContextSessions {
			fullTurns += len(session.Turns)
		}
	}
	goldMaps := make([]LMEGoldMap, len(rows))
	for rowIdx, row := range rows {
		m, err := BuildLMEGoldMap(rowIdx, row)
		if err != nil {
			return nil, fmt.Errorf("memoryagentbench: lme gold map: %w", err)
		}
		goldMaps[rowIdx] = m
	}

	notes := []string{
		"LME(S*) = longmemeval_s* rows of ai-hyz/MemoryAgentBench Accurate_Retrieval (5 dialogues, ~355k tokens each, 300 questions).",
		"Gold evidence mapping: MemoryAgentBench haystack_sessions[question_index] lists the question's gold sessions (subsets of the full dialogue); gold turns are turns with has_answer=true (identity lme-r<row>-s<context-session>-t<turn> after exact session matching).",
		"Each dialogue's full shared context (all sessions, including distractors) is ingested once into its own fresh bank; every question queries its own dialogue bank. A split run ingests only the first N context sessions per dialogue and scores questions whose gold sessions all lie inside that prefix.",
		"Query text is the exact dataset question string (including its Current Date prefix); no rewriting.",
		"Recall@k uses evals.RankingScore semantics over gold turn identities; tokens/query uses chars/4.",
		"No reader LLM or judge is used: retrieval-only adapted protocol (non-official).",
	}
	lmeStats := LMEStats{
		FullDialogues:            len(rows),
		FullQuestions:            fullQuestions,
		FullTurns:                fullTurns,
		SplitSessionsPerDialogue: cfg.SplitSessionsPerDialogue,
		ThresholdMinutes:         30,
		SplitRuleNote:            "Full-corpus granite fp32 ingest exceeds the >30 min pre-registered threshold (see report projection); SplitSessionsPerDialogue=0 means full run, >0 is the documented context-prefix split recorded here.",
	}

	meta, err := campaignMetadata(&cfg.CommonConfig, mainBin, brokenBin, "MemoryAgentBench LME(S*) (longmemeval_s*)", rawLMEFiles(cfg.CacheDir), nil, notes)
	if err != nil {
		return nil, err
	}

	report := &LMEReport{SchemaVersion: SchemaVersion, Metadata: meta, LME: lmeStats}
	for _, system := range cfg.Systems {
		binary := mainBin
		if system == SystemBroken {
			binary = brokenBin
		}
		sysResult := LMESystemResult{System: system}
		for rep := 1; rep <= cfg.Repeats; rep++ {
			repeatResult, err := runLMERepeat(cfg, rows, goldMaps, binary, system, rep, fullTurns)
			if err != nil {
				return nil, err
			}
			sysResult.Repeats = append(sysResult.Repeats, repeatResult)
		}
		report.Systems = append(report.Systems, sysResult)
	}
	report.Metadata.RuntimeSeconds = time.Since(started).Seconds()
	return report, nil
}

func lmeGoldInsidePrefix(gold LMEGoldMap, group, ingestLimit int) bool {
	for _, si := range gold.Sessions[group] {
		if si >= ingestLimit {
			return false
		}
	}
	return true
}

func runLMERepeat(cfg LMEConfig, rows []LMERow, goldMaps []LMEGoldMap, binary, system string, repeat, fullTurns int) (LMERepeat, error) {
	started := time.Now()
	res := LMERepeat{
		Repeat:                   repeat,
		SplitSessionsPerDialogue: cfg.SplitSessionsPerDialogue,
		FullDatasetTurns:         fullTurns,
	}
	var (
		latencies  []float64
		tokens     []float64
		r1Sum      float64
		r3Sum      float64
		r5Sum      float64
		r10Sum     float64
		mrrSum     float64
		ndcgSum    float64
		ingestSecs float64
		peakRSS    uint64
		dbBytes    int64
		turnsTotal int
		scored     int
	)
	for rowIdx, row := range rows {
		res.QuestionsTotal += len(row.Questions)
		ingestLimit := len(row.ContextSessions)
		if cfg.SplitSessionsPerDialogue > 0 && cfg.SplitSessionsPerDialogue < ingestLimit {
			ingestLimit = cfg.SplitSessionsPerDialogue
		}
		dir, err := newTempDir(cfg.WorkDir, "openlore-mab-lme-")
		if err != nil {
			return res, err
		}
		dbPath := filepath.Join(dir, "openlore.db")
		if system == SystemLexical {
			if err := clearBankEmbedding(binary, dbPath, dir); err != nil {
				_ = os.RemoveAll(dir)
				return res, err
			}
		}
		client, err := startMCPClient(binary, dbPath, dir)
		if err != nil {
			_ = os.RemoveAll(dir)
			return res, fmt.Errorf("lme row %d: %w", rowIdx, err)
		}
		closed := false
		cleanup := func() {
			if !closed {
				closed = true
				_ = client.Close()
			}
			_ = os.RemoveAll(dir)
		}

		// Ingest the shared dialogue context prefix (all turns) once.
		ingestStart := time.Now()
		for si := 0; si < ingestLimit; si++ {
			session := row.ContextSessions[si]
			for ti, turn := range session.Turns {
				tags := map[string]string{
					"turn_id": LMETurnID(rowIdx, si, ti),
					"session": strconv.Itoa(si),
					"role":    turn.Role,
				}
				args := map[string]any{"content": turn.Content, "kind": "turn", "tags": tags}
				var out struct {
					EventIDs []string `json:"event_ids"`
				}
				if err := client.callTool("memory_remember", args, &out); err != nil {
					cleanup()
					return res, fmt.Errorf("lme row %d session %d turn %d: %w", rowIdx, si, ti, err)
				}
				if len(out.EventIDs) == 0 {
					cleanup()
					return res, fmt.Errorf("lme row %d session %d: memory_remember returned no event_ids", rowIdx, si)
				}
				turnsTotal++
			}
		}
		ingestSecs += time.Since(ingestStart).Seconds()

		readCache := make(map[string]string)
		for g := 0; g < len(row.Questions); g++ {
			goldTurns := goldMaps[rowIdx].Turns[g]
			if len(goldTurns) == 0 {
				res.QuestionsNoGold++
				continue
			}
			if !lmeGoldInsidePrefix(goldMaps[rowIdx], g, ingestLimit) {
				res.QuestionsOutsideSplit++
				continue
			}
			question := row.Questions[g]
			start := time.Now()
			var searchOut struct {
				Items []struct {
					ID      string `json:"id"`
					Content string `json:"content"`
				} `json:"items"`
			}
			if err := client.callTool("memory_search", map[string]any{"query": question, "limit": cfg.Limit}, &searchOut); err != nil {
				cleanup()
				return res, fmt.Errorf("lme row %d group %d query: %w", rowIdx, g, err)
			}
			latencies = append(latencies, float64(time.Since(start).Microseconds())/1000.0)
			texts := make([]string, 0, len(searchOut.Items))
			for _, item := range searchOut.Items {
				texts = append(texts, item.Content)
			}
			tokens = append(tokens, float64(evals.ContextTokens(texts)))

			expected := make([][]string, 0, len(goldTurns))
			for _, id := range goldTurns {
				expected = append(expected, []string{id})
			}
			returned := make([][]string, 0, len(searchOut.Items))
			seenTurn := make(map[string]struct{})
			returnedFlat := make([]string, 0, len(searchOut.Items))
			for _, item := range searchOut.Items {
				turnID, ok := readCache[item.ID]
				if !ok {
					var readOut struct {
						Tags map[string]string `json:"tags"`
					}
					if err := client.callTool("memory_read", map[string]any{"id": item.ID}, &readOut); err != nil {
						cleanup()
						return res, fmt.Errorf("lme row %d group %d read result %q: %w", rowIdx, g, item.ID, err)
					}
					turnID = readOut.Tags["turn_id"]
					readCache[item.ID] = turnID
				}
				if turnID == "" {
					returned = append(returned, []string{})
					returnedFlat = append(returnedFlat, "")
					continue
				}
				if _, dup := seenTurn[turnID]; dup {
					continue
				}
				seenTurn[turnID] = struct{}{}
				returned = append(returned, []string{turnID})
				returnedFlat = append(returnedFlat, turnID)
			}
			score := evals.ComputeRanking(expected, returned)
			r5 := recallAt(expected, returned, 5)
			r1Sum += score.RecallAt1
			r3Sum += score.RecallAt3
			r5Sum += r5
			r10Sum += score.RecallAt10
			mrrSum += score.MRR
			ndcgSum += score.NDCGAt10
			scored++
			qid := ""
			if g < len(row.QAPairIDs) {
				qid = row.QAPairIDs[g]
			}
			res.Outcomes = append(res.Outcomes, LMEOutcome{
				QAPairID: qid, Row: rowIdx, Group: g, Question: question,
				GoldTurns: goldTurns, Returned: returnedFlat,
				RecallAt5: r5, RecallAt10: score.RecallAt10, MRR: score.MRR,
			})
		}

		if bytes := client.peakRSSBytes(); bytes > peakRSS {
			peakRSS = bytes
		}
		dbBytes += fileBytes(dbPath)
		cleanup()
		res.TurnsIngested = turnsTotal
	}
	if scored > 0 {
		n := float64(scored)
		res.Ranking = RankingMetrics{
			Questions:  scored,
			RecallAt1:  r1Sum / n,
			RecallAt3:  r3Sum / n,
			RecallAt5:  r5Sum / n,
			RecallAt10: r10Sum / n,
			MRR:        mrrSum / n,
			NDCGAt10:   ndcgSum / n,
		}
	}
	res.QuestionsScored = scored
	res.Latency = computeLatency(latencies)
	res.Tokens = computeTokens(tokens)
	rate := 0.0
	if ingestSecs > 0 {
		rate = float64(turnsTotal) / ingestSecs
	}
	res.Resources = ResourcesMeta{
		PeakRSSMiB:           float64(peakRSS) / (1024 * 1024),
		PeakRSSMethod:        "max VmHWM from /proc/<pid>/status of the openlore mcp server process, sampled before shutdown",
		IngestSeconds:        ingestSecs,
		IngestItemsPerSecond: rate,
		DBBytes:              dbBytes,
		WallSeconds:          time.Since(started).Seconds(),
	}
	if rate > 0 {
		res.ProjectedFullIngestS = float64(fullTurns) / rate
	}
	return res, nil
}
