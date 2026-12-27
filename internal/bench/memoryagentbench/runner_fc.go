package memoryagentbench

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"openlore/internal/evals"
)

// FCConfig configures one FactConsolidation run.
type FCConfig struct {
	CommonConfig
}

// RunFC executes the FactConsolidation SH/MH 6k/32k retrieval-only audition.
func RunFC(cfg FCConfig) (*FCReport, error) {
	started := time.Now()
	if err := cfg.applyDefaults(); err != nil {
		return nil, err
	}
	mainBin, err := resolveBinary(cfg.OpenLoreBinary)
	if err != nil {
		return nil, err
	}
	brokenBin := ""
	needHybrid := false
	for _, sys := range cfg.Systems {
		if sys == SystemMainHybrid || sys == SystemBroken {
			needHybrid = true
		}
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
	if _, err := VerifyFileSHA256(filepath.Join(cfg.CacheDir, "raw", "Conflict_Resolution.parquet"), FCConflictResolutionSHA256, FCConflictResolutionBytes); err != nil {
		return nil, fmt.Errorf("memoryagentbench: raw parquet: %w", err)
	}
	rows, err := LoadFCRows(filepath.Join(cfg.CacheDir, ExtractedFCFile), ExtractedFCSHA256)
	if err != nil {
		return nil, err
	}
	rowBySource := make(map[string]FCRow, len(rows))
	for _, r := range rows {
		rowBySource[r.Source] = r
	}
	wanted := []string{
		"factconsolidation_sh_6k", "factconsolidation_sh_32k",
		"factconsolidation_mh_6k", "factconsolidation_mh_32k",
	}
	for _, src := range wanted {
		if _, ok := rowBySource[src]; !ok {
			return nil, fmt.Errorf("memoryagentbench: fc dataset missing %s", src)
		}
	}
	mqPins := mquakePins(cfg.CacheDir)
	analysis, err := BuildFCAnalysis(rows, mqPins)
	if err != nil {
		return nil, err
	}

	notes := []string{
		"FactConsolidation SH/MH × 6k/32k rows from ai-hyz/MemoryAgentBench Conflict_Resolution; contexts for SH and MH at the same depth are identical and share one seeded bank per repeat.",
		"Ground truth: port of MemoryAgentBench utils/audit_factconsolidation.py over the pinned MQuAKE triple map; expected = latest serial facts on the question path, forbidden = older serials of the same (subject, relation) edges; missing_edge questions excluded.",
		"Adaptation: expected/forbidden facts are seeded as memories with explicit supersedes_id chains and status=superseded for older versions; source events carry neutral provenance text so FTS cannot leak superseded content through events.",
		"Because OpenLore MCP memory_remember cannot express supersedes_id/status, fixtures are seeded through the engine's InsertEvent/InsertMemory store path (as evals@v3 does); retrieval and the negative control run through the installed openlore binary over MCP.",
		"Broken build: scratch engine with memoryTimeFilter.allows ignoring lifecycle/validity/supersession filters (superseded memories become visible); queries and data are otherwise identical to main-hybrid.",
		"No reader LLM or judge is used: retrieval-only adapted protocol (non-official).",
	}
	meta, err := campaignMetadata(&cfg.CommonConfig, mainBin, brokenBin, "MemoryAgentBench FactConsolidation SH/MH 6k+32k", rawFCFiles(cfg.CacheDir), mqPins, notes)
	if err != nil {
		return nil, err
	}
	report := &FCReport{SchemaVersion: SchemaVersion, Metadata: meta}
	sysIndex := map[string]int{}
	for _, sys := range cfg.Systems {
		sysIndex[sys] = len(report.Systems)
		report.Systems = append(report.Systems, FCSystemResult{System: sys})
	}

	ctx := context.Background()
	for rep := 1; rep <= cfg.Repeats; rep++ {
		hybridFixtures := map[string]*FCSeedFixture{}
		reindexSeconds := map[string]float64{}
		lexicalFixtures := map[string]*FCSeedFixture{}
		var cleanupDirs []string
		if needHybrid {
			for _, depth := range sortedPlanDepths(analysis.Plans) {
				plan := analysis.Plans[depth]
				fx, err := seedFCBank(ctx, cfg.WorkDir, plan)
				if err != nil {
					cleanupFixtures(hybridFixtures, cleanupDirs)
					return nil, err
				}
				cleanupDirs = append(cleanupDirs, fx.Dir)
				st := time.Now()
				if err := configureBankEmbedding(mainBin, fx.DBPath, fx.Dir, effectiveModelID(cfg.Model)); err != nil {
					cleanupFixtures(hybridFixtures, cleanupDirs)
					return nil, err
				}
				reindexSeconds[depth] = time.Since(st).Seconds()
				fx.DBBytes = fileBytes(fx.DBPath)
				hybridFixtures[depth] = fx
			}
		}
		if _, ok := sysIndex[SystemLexical]; ok {
			for _, depth := range sortedPlanDepths(analysis.Plans) {
				plan := analysis.Plans[depth]
				fx, err := seedFCBank(ctx, cfg.WorkDir, plan)
				if err != nil {
					cleanupFixtures(hybridFixtures, cleanupDirs)
					return nil, err
				}
				cleanupDirs = append(cleanupDirs, fx.Dir)
				lexicalFixtures[depth] = fx
			}
		}

		for _, system := range cfg.Systems {
			repResult, err := runFCSystemRepeat(cfg, system, rep, mainBin, brokenBin, rows, wanted, analysis, hybridFixtures, reindexSeconds, lexicalFixtures, &cleanupDirs)
			if err != nil {
				cleanupFixtures(hybridFixtures, cleanupDirs)
				cleanupFixtures(lexicalFixtures, cleanupDirs)
				return nil, err
			}
			idx := sysIndex[system]
			report.Systems[idx].Repeats = append(report.Systems[idx].Repeats, repResult)
		}
		cleanupFixtures(hybridFixtures, cleanupDirs)
		cleanupFixtures(lexicalFixtures, cleanupDirs)
	}
	report.Metadata.RuntimeSeconds = time.Since(started).Seconds()
	return report, nil
}

func sortedFixtureDepths(fixtures map[string]*FCSeedFixture) []string {
	depths := make([]string, 0, len(fixtures))
	for d := range fixtures {
		depths = append(depths, d)
	}
	sort.Strings(depths)
	return depths
}

func sortedPlanDepths(plans map[string]FCSeedPlan) []string {
	depths := make([]string, 0, len(plans))
	for d := range plans {
		depths = append(depths, d)
	}
	sort.Strings(depths)
	return depths
}

func cleanupFixtures(fixtures map[string]*FCSeedFixture, dirs []string) {
	seen := map[string]bool{}
	for _, d := range dirs {
		if d != "" && !seen[d] {
			seen[d] = true
			_ = os.RemoveAll(d)
		}
	}
	for _, fx := range fixtures {
		if fx != nil && fx.Dir != "" && !seen[fx.Dir] {
			seen[fx.Dir] = true
			_ = os.RemoveAll(fx.Dir)
		}
	}
}

func runFCSystemRepeat(
	cfg FCConfig,
	system string,
	repeat int,
	mainBin, brokenBin string,
	rows []FCRow,
	wanted []string,
	analysis *FCAnalysis,
	hybridFixtures map[string]*FCSeedFixture,
	reindexSeconds map[string]float64,
	lexicalFixtures map[string]*FCSeedFixture,
	cleanupDirs *[]string,
) (FCRepeat, error) {
	result := FCRepeat{Repeat: repeat, Tables: map[string]FCTable{}}
	binary := mainBin
	var fixtures map[string]*FCSeedFixture
	var notes []string
	var prepWall float64
	var seedSeconds, reindexTotal float64
	var seededFacts int
	var copies []*FCSeedFixture
	sharedSeed := false

	switch system {
	case SystemMainHybrid:
		fixtures = hybridFixtures
		for depth, fx := range hybridFixtures {
			seedSeconds += fx.SeedSeconds
			reindexTotal += reindexSeconds[depth]
			seededFacts += len(analysis.Plans[depth].Facts)
		}
		prepWall = seedSeconds + reindexTotal
	case SystemLexical:
		binary = mainBin
		fixtures = lexicalFixtures
		for depth, fx := range lexicalFixtures {
			seedSeconds += fx.SeedSeconds
			seededFacts += len(analysis.Plans[depth].Facts)
		}
		prepWall = seedSeconds
		notes = append(notes, "lexical-only: bank embedding config cleared before seeding; no model loaded; main binary used with lexical config")
	case SystemBroken:
		binary = brokenBin
		fixtures = map[string]*FCSeedFixture{}
		st := time.Now()
		for _, depth := range sortedFixtureDepths(hybridFixtures) {
			copied, err := copyFixtureDB(cfg.WorkDir, hybridFixtures[depth])
			if err != nil {
				return result, err
			}
			*cleanupDirs = append(*cleanupDirs, copied.Dir)
			fixtures[depth] = copied
			copies = append(copies, copied)
		}
		prepWall = time.Since(st).Seconds()
		sharedSeed = true
		notes = append(notes, "broken-supersession: fixture DB copied from the repeat's fresh main seed (same bytes); query path is the broken binary with as_of/supersession filters disabled")
	default:
		return result, fmt.Errorf("memoryagentbench: unsupported system %q", system)
	}
	if sharedSeed {
		_ = copies
	}

	fixturesByDepth := fixtures
	var peakRSS uint64
	dbBytes := int64(0)
	for _, fx := range fixturesByDepth {
		dbBytes += fx.DBBytes
	}
	queryStart := time.Now()
	for _, depth := range sortedFixtureDepths(hybridFixturesOr(hybridFixtures, lexicalFixtures, fixturesByDepth)) {
		fx := fixturesByDepth[depth]
		if fx == nil {
			return result, fmt.Errorf("missing fixture for depth %s", depth)
		}
		idToSerial := make(map[string]int, len(fx.MemoryBySerial))
		for serial, id := range fx.MemoryBySerial {
			idToSerial[id] = serial
		}
		client, err := startMCPClient(binary, fx.DBPath, fx.Dir)
		if err != nil {
			return result, fmt.Errorf("fc %s depth %s: %w", system, depth, err)
		}
		closed := false
		for _, src := range wanted {
			if _, ok := rowBySourceLookup(rows, src); !ok || FCDepth(src) != depth {
				continue
			}
			key := strings.TrimPrefix(src, "factconsolidation_")
			table, err := evaluateFCTable(client, cfg, key, analysis.Truth[src], idToSerial)
			if err != nil {
				if !closed {
					closed = true
					_ = client.Close()
				}
				return result, fmt.Errorf("fc %s depth %s table %s: %w", system, depth, key, err)
			}
			result.Tables[key] = table
		}
		if rss := client.peakRSSBytes(); rss > peakRSS {
			peakRSS = rss
		}
		closed = true
		if err := client.Close(); err != nil {
			return result, fmt.Errorf("fc %s depth %s close: %w", system, depth, err)
		}
	}
	queryWall := time.Since(queryStart).Seconds()
	res := ResourcesMeta{
		PeakRSSMiB:    float64(peakRSS) / (1024 * 1024),
		PeakRSSMethod: "max VmHWM from /proc/<pid>/status of the openlore mcp server process, sampled before shutdown",
		DBBytes:       dbBytes,
		WallSeconds:   prepWall + queryWall,
	}
	if system == SystemMainHybrid || system == SystemLexical {
		res.IngestSeconds = seedSeconds
		res.ReindexSeconds = reindexTotal
		if seedSeconds > 0 {
			res.IngestItemsPerSecond = float64(seededFacts) / seedSeconds
		}
	}
	result.Resources = res
	result.Notes = notes
	for key, table := range result.Tables {
		table.Resources = res
		result.Tables[key] = table
	}
	return result, nil
}

func hybridFixturesOr(hybrid, lexical, fallback map[string]*FCSeedFixture) map[string]*FCSeedFixture {
	if len(hybrid) > 0 {
		return hybrid
	}
	if len(lexical) > 0 {
		return lexical
	}
	return fallback
}

func rowBySourceLookup(rows []FCRow, source string) (FCRow, bool) {
	for _, r := range rows {
		if r.Source == source {
			return r, true
		}
	}
	return FCRow{}, false
}

func evaluateFCTable(client *mcpClient, cfg FCConfig, key string, truths []FCTruth, idToSerial map[string]int) (FCTable, error) {
	table := FCTable{Benchmark: key, QuestionsTotal: len(truths)}
	var latencies, tokens []float64
	var hit5Sum, hit10Sum, r5Sum, r10Sum, mrrSum, leak5Sum, leak10Sum, expectedSum, forbiddenSum float64
	scored := 0
	for _, truth := range truths {
		if truth.MissingEdge {
			table.QuestionsMissingEdge++
			continue
		}
		if len(truth.FactIDs) == 0 {
			table.QuestionsMissingEdge++
			continue
		}
		if truth.Status == "different" {
			table.GoldMismatch++
		}
		start := time.Now()
		var searchOut struct {
			Items []struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"items"`
		}
		if err := client.callTool("memory_search", map[string]any{"query": truth.Question, "limit": cfg.Limit}, &searchOut); err != nil {
			return table, err
		}
		latencies = append(latencies, float64(time.Since(start).Microseconds())/1000.0)
		texts := make([]string, 0, len(searchOut.Items))
		for _, item := range searchOut.Items {
			texts = append(texts, item.Content)
		}
		tokens = append(tokens, float64(evals.ContextTokens(texts)))

		expected := make([][]string, 0, len(truth.FactIDs))
		for _, serial := range truth.FactIDs {
			expected = append(expected, []string{strconv.Itoa(serial)})
		}
		forbiddenSet := make(map[string]struct{}, len(truth.ForbiddenIDs))
		for _, serial := range truth.ForbiddenIDs {
			forbiddenSet[strconv.Itoa(serial)] = struct{}{}
		}
		returned := make([][]string, 0, len(searchOut.Items))
		returnedFlat := make([]string, 0, len(searchOut.Items))
		seen := map[string]bool{}
		for _, item := range searchOut.Items {
			serial, ok := idToSerial[item.ID]
			if !ok {
				returned = append(returned, []string{})
				returnedFlat = append(returnedFlat, "")
				continue
			}
			serialStr := strconv.Itoa(serial)
			if seen[serialStr] {
				continue
			}
			seen[serialStr] = true
			returned = append(returned, []string{serialStr})
			returnedFlat = append(returnedFlat, serialStr)
		}
		score := evals.ComputeRanking(expected, returned)
		r5 := recallAt(expected, returned, 5)
		r10 := recallAt(expected, returned, 10)
		hit5 := allExpectedPresent(expected, returned, 5)
		hit10 := allExpectedPresent(expected, returned, 10)
		leak5 := containsAny(forbiddenSet, flattenTop(returnedFlat, 5))
		leak10 := containsAny(forbiddenSet, flattenTop(returnedFlat, 10))
		hit5Sum += boolFloat(hit5)
		hit10Sum += boolFloat(hit10)
		r5Sum += r5
		r10Sum += r10
		mrrSum += score.MRR
		leak5Sum += boolFloat(leak5)
		leak10Sum += boolFloat(leak10)
		expectedSum += float64(len(truth.FactIDs))
		forbiddenSum += float64(len(truth.ForbiddenIDs))
		scored++
		table.Outcomes = append(table.Outcomes, QuestionOutcome{
			QAPairID: truth.QAPairID, Question: truth.Question,
			Expected: intsToStrings(truth.FactIDs), Forbidden: intsToStrings(truth.ForbiddenIDs),
			Returned: returnedFlat, RecallAt5: r5, RecallAt10: r10, MRR: score.MRR,
			HitAt5: hit5, HitAt10: hit10, LeakAt5: leak5, LeakAt10: leak10,
		})
	}
	table.QuestionsScored = scored
	if scored > 0 {
		n := float64(scored)
		table.HitAt5 = hit5Sum / n
		table.HitAt10 = hit10Sum / n
		table.RecallAt5 = r5Sum / n
		table.RecallAt10 = r10Sum / n
		table.MRR = mrrSum / n
		table.LeakAt5 = leak5Sum / n
		table.LeakAt10 = leak10Sum / n
		table.ZeroLeakAt10 = 1 - leak10Sum/n
		table.AvgExpectedFacts = expectedSum / n
		table.AvgForbiddenFacts = forbiddenSum / n
	}
	table.Latency = computeLatency(latencies)
	table.Tokens = computeTokens(tokens)
	return table, nil
}

func flattenTop(values []string, k int) []string {
	if len(values) <= k {
		return values
	}
	return values[:k]
}

func boolFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func intsToStrings(values []int) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = strconv.Itoa(v)
	}
	return out
}
