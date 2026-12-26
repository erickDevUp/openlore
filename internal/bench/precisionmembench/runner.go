package precisionmembench

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Config configures one PrecisionMemBench system run (repeats included).
type Config struct {
	// OpenLoreBinary is the openlore binary path or PATH name (default "openlore").
	OpenLoreBinary string
	// DatasetDir contains the three pinned fixture files; never committed.
	DatasetDir string
	// WorkDir is the optional base directory for temp DB dirs.
	WorkDir string
	// Repeats is the number of independent fresh-DB repeats (default 2).
	Repeats int
	// LexicalOnly clears each fresh bank embedding config before ingest/search.
	LexicalOnly bool
	// System labels the system in the report (main-hybrid, lexical-only, broken-scope-off).
	System string
	// EngineCommit records the engine git commit.
	EngineCommit string
	// ModeNote overrides the default mode note.
	ModeNote string
	// BrokenPatchNote records the temporary broken-build patch summary.
	BrokenPatchNote string
	// DatasetHashes overrides pinned fixture hashes (tests only).
	DatasetHashes map[string]string
	// Now is an optional clock for generated_at; default time.Now.
	Now func() time.Time
}

const (
	HybridModeNote  = "hybrid default (new bank on fresh DB with ibm-granite/granite-embedding-97m-multilingual-r2 fp32 onnx/model.onnx; no explicit config)"
	LexicalModeNote = "lexical-only (no embedding model loaded; fresh bank embedding config cleared with `openlore bank set-embedding --db <tmp> --bank default --clear` before ingest/search)"
)

// Run executes all configured repeats against the openlore binary as an MCP
// stdio black box and returns the aggregated report.
func Run(cfg Config) (*Report, error) {
	if cfg.Repeats <= 0 {
		cfg.Repeats = 2
	}
	if strings.TrimSpace(cfg.DatasetDir) == "" {
		return nil, fmt.Errorf("precisionmembench: --dataset-dir is required")
	}
	if strings.TrimSpace(cfg.System) == "" {
		if cfg.LexicalOnly {
			cfg.System = SystemLexical
		} else {
			cfg.System = SystemMain
		}
	}
	dataset, err := LoadDataset(cfg.DatasetDir, cfg.DatasetHashes)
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
		return nil, fmt.Errorf("precisionmembench: hash openlore binary %q: %w", binaryPath, err)
	}

	mode := "hybrid"
	modeNote := HybridModeNote
	if cfg.LexicalOnly {
		mode = "lexical-only"
		modeNote = LexicalModeNote
	}
	if strings.TrimSpace(cfg.ModeNote) != "" {
		modeNote = cfg.ModeNote
	}

	users := make(map[string]struct{}, len(dataset.Beliefs))
	for _, b := range dataset.Beliefs {
		users[b.UserID] = struct{}{}
	}

	repeats := make([]RepeatResult, 0, cfg.Repeats)
	for r := 1; r <= cfg.Repeats; r++ {
		repeatStart := time.Now()
		startedAt := repeatStart.UTC().Format(time.RFC3339)
		singleCases, sessionCases, singleRes, sessionRes, err := runRepeat(dataset, binaryPath, cfg.WorkDir, cfg.LexicalOnly)
		if err != nil {
			return nil, fmt.Errorf("precisionmembench: repeat %d: %w", r, err)
		}
		combinedCases := append(append([]CaseResult(nil), singleCases...), sessionCases...)
		combinedMetrics := SummarizeCases(combinedCases)

		res := ResourcesMeta{
			SingleTurn:    singleRes,
			Session:       sessionRes,
			PeakRSSBytes:  maxUint64(singleRes.PeakRSSBytes, sessionRes.PeakRSSBytes),
			PeakRSSMethod: peakRSSMethod,
			DiskBytesMax:  maxInt64(singleRes.DiskBytes, sessionRes.DiskBytes),
			DiskMethod:    diskUsageMethod,
			IngestBeliefs: singleRes.BeliefsIngested + sessionRes.BeliefsIngested,
			IngestSeconds: singleRes.IngestSeconds + sessionRes.IngestSeconds,
			SearchQueries: singleRes.Queries + sessionRes.Queries,
		}
		res.RuntimeSeconds = time.Since(repeatStart).Seconds()
		res.PeakRSSMiB = float64(res.PeakRSSBytes) / (1024 * 1024)
		res.DiskMiBMax = bytesToMiB(res.DiskBytesMax)
		if res.IngestSeconds > 0 {
			res.IngestBeliefsPerSecond = float64(res.IngestBeliefs) / res.IngestSeconds
		}
		repeats = append(repeats, RepeatResult{
			Repeat:          r,
			StartedAt:       startedAt,
			RuntimeSeconds:  res.RuntimeSeconds,
			SingleTurn:      SuiteResult{Metrics: SummarizeCases(singleCases), Cases: singleCases},
			Session:         SuiteResult{Metrics: SummarizeCases(sessionCases), Cases: sessionCases},
			CombinedMetrics: combinedMetrics,
			Resources:       res,
		})
	}

	valuesByRepeat := make([]map[string]float64, 0, len(repeats))
	var maxRuntime float64
	for _, rep := range repeats {
		valuesByRepeat = append(valuesByRepeat, PrimaryMetricValues(rep.CombinedMetrics))
		if rep.RuntimeSeconds > maxRuntime {
			maxRuntime = rep.RuntimeSeconds
		}
	}
	aggregate := AggregateRepeats(valuesByRepeat)
	aggregate.MaxRuntimeSeconds = maxRuntime

	now := time.Now
	if cfg.Now != nil {
		now = cfg.Now
	}
	report := &Report{
		SchemaVersion: SchemaVersion,
		Metadata: ReportMetadata{
			GeneratedAt: now().UTC().Format(time.RFC3339),
			Dataset: DatasetReportMeta{
				Name:    DatasetName,
				Source:  DatasetSource,
				URL:     DatasetURL,
				Commit:  DatasetCommit,
				License: DatasetLicense,
				Author:  DatasetAuthor,
				Pinned:  dataset.Pinned,
				Files:   dataset.Files,
				Counts: DatasetCounts{
					Beliefs:      len(dataset.Beliefs),
					Cases:        len(dataset.Cases),
					Sessions:     len(dataset.SessionCases),
					SessionTurns: dataset.SessionTurns,
					Users:        len(users),
				},
			},
			Engine: EngineMeta{
				System:               cfg.System,
				Mode:                 mode,
				OpenLoreVersion:      version,
				OpenLoreBinarySHA256: binarySHA,
				EngineCommit:         cfg.EngineCommit,
				HarnessBinarySHA256:  harnessBinarySHA(),
				LexicalOnly:          cfg.LexicalOnly,
				ModeNote:             modeNote,
				BrokenPatchNote:      cfg.BrokenPatchNote,
			},
			Model:   modelArtifactMeta(cfg.LexicalOnly),
			Repeats: cfg.Repeats,
			Host:    HostMeta{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH},
			Caveat:  Caveat,
		},
		Rules: RulesMeta{
			ExpectedMapping:   ExpectedMapping,
			ForbiddenMapping:  ForbiddenMapping,
			SearchMapping:     SearchMapping,
			PassRule:          PassRule,
			PrecisionRule:     PrecisionRule,
			MetricDefinitions: MetricDefs,
			Limit:             DefaultLimit,
			CostUSD:           0,
		},
		Aggregate: aggregate,
		Repeats:   repeats,
	}
	return report, nil
}

type retrieveCache struct {
	beliefByRecord map[string]string
}

func newRetrieveCache() *retrieveCache {
	return &retrieveCache{beliefByRecord: make(map[string]string)}
}

func (rc *retrieveCache) beliefID(client *mcpClient, recordID string) (string, error) {
	if id, ok := rc.beliefByRecord[recordID]; ok {
		return id, nil
	}
	var out struct {
		RecordType string            `json:"record_type"`
		Content    string            `json:"content"`
		Tags       map[string]string `json:"tags"`
	}
	if err := client.callTool("memory_read", map[string]any{"id": recordID}, &out); err != nil {
		return "", fmt.Errorf("read result %q: %w", recordID, err)
	}
	id := out.Tags["belief_id"]
	if strings.TrimSpace(id) == "" {
		return "", fmt.Errorf("record %q has no belief_id tag", recordID)
	}
	rc.beliefByRecord[recordID] = id
	return id, nil
}

func beliefTags(b Belief) map[string]string {
	return map[string]string{
		"belief_id":  b.ID,
		"user":       b.UserID,
		"scope":      b.Scope[0],
		"type":       b.Type,
		"pinned":     fmt.Sprintf("%t", b.Pinned),
		"epistemic":  b.EpistemicStatus,
		"superseded": fmt.Sprintf("%t", b.SupersededBy != nil),
		"resolved":   fmt.Sprintf("%t", b.ResolvedAt != nil),
	}
}

func rememberBelief(client *mcpClient, b Belief) error {
	content := b.Text()
	tags := beliefTags(b)
	var rem struct {
		EventIDs []string `json:"event_ids"`
	}
	if err := client.callTool("memory_remember", map[string]any{
		"content": content,
		"kind":    "belief",
		"tags":    tags,
	}, &rem); err != nil {
		return fmt.Errorf("remember belief %s: %w", b.ID, err)
	}
	if len(rem.EventIDs) == 0 {
		return fmt.Errorf("remember belief %s: memory_remember returned no event_ids", b.ID)
	}
	var readOut struct {
		RecordType string            `json:"record_type"`
		Content    string            `json:"content"`
		Tags       map[string]string `json:"tags"`
	}
	if err := client.callTool("memory_read", map[string]any{"id": rem.EventIDs[0]}, &readOut); err != nil {
		return fmt.Errorf("read back belief %s: %w", b.ID, err)
	}
	if readOut.Content != content {
		return fmt.Errorf("read-back content mismatch for belief %s: got %d bytes, want %d bytes", b.ID, len(readOut.Content), len(content))
	}
	for k, want := range tags {
		if got := readOut.Tags[k]; got != want {
			return fmt.Errorf("read-back tag mismatch for belief %s tag %s: got %q, want %q", b.ID, k, got, want)
		}
	}
	return nil
}

func pinnedFactIDs(beliefs map[string]Belief, userID string, scope []string) map[string]struct{} {
	out := make(map[string]struct{})
	for id, b := range beliefs {
		if b.UserID != userID || !b.Pinned || b.Type == "open_question" {
			continue
		}
		if b.SupersededBy != nil || b.ResolvedAt != nil {
			continue
		}
		if len(scope) == 0 || scopeIntersects(b.Scope, scope) {
			out[id] = struct{}{}
		}
	}
	return out
}

func searchMapped(client *mcpClient, cache *retrieveCache, query string, limit int, tags map[string]string, pinned map[string]struct{}) ([]string, time.Duration, error) {
	start := time.Now()
	var out struct {
		Items []struct {
			ID      string `json:"id"`
			Kind    string `json:"kind"`
			Content string `json:"content"`
		} `json:"items"`
	}
	if err := client.callTool("memory_search", map[string]any{
		"query": query,
		"limit": limit,
		"tags":  tags,
	}, &out); err != nil {
		return nil, 0, fmt.Errorf("memory_search: %w", err)
	}
	elapsed := time.Since(start)
	seen := make(map[string]struct{}, len(out.Items))
	ids := make([]string, 0, len(out.Items))
	for _, item := range out.Items {
		beliefID, err := cache.beliefID(client, item.ID)
		if err != nil {
			return nil, elapsed, err
		}
		if _, skip := pinned[beliefID]; skip {
			continue
		}
		if _, dup := seen[beliefID]; dup {
			continue
		}
		seen[beliefID] = struct{}{}
		ids = append(ids, beliefID)
	}
	return ids, elapsed, nil
}

// retrieve runs the vendor BaseAdapter-compatible context retrieval against
// the OpenLore MCP server and returns the relevant belief IDs and the
// cumulative memory_search latency (adapter memory_read mapping excluded).
func retrieve(client *mcpClient, cache *retrieveCache, beliefs map[string]Belief, userID string, scope []string, query string, maxBeliefs int) ([]string, float64, error) {
	if userID == "" {
		userID = "test-user"
	}
	if maxBeliefs <= 0 || strings.TrimSpace(query) == "" {
		return []string{}, 0, nil
	}
	pinned := pinnedFactIDs(beliefs, userID, scope)
	cappedPinned := len(pinned)
	if cappedPinned > maxBeliefs {
		cappedPinned = maxBeliefs
	}
	var searchLatency time.Duration
	var raw []string
	if len(scope) <= 1 {
		scopeVal := ""
		if len(scope) == 1 {
			scopeVal = scope[0]
		}
		tags := map[string]string{"user": userID}
		if scopeVal != "" {
			tags["scope"] = scopeVal
		}
		ids, d, err := searchMapped(client, cache, query, maxBeliefs, tags, pinned)
		if err != nil {
			return nil, 0, err
		}
		searchLatency += d
		raw = ids
	} else {
		perScope := make([][]string, 0, len(scope))
		for _, scopeVal := range scope {
			tags := map[string]string{"user": userID, "scope": scopeVal}
			ids, d, err := searchMapped(client, cache, query, maxBeliefs, tags, pinned)
			if err != nil {
				return nil, 0, err
			}
			searchLatency += d
			perScope = append(perScope, ids)
		}
		seen := make(map[string]struct{})
		maxLen := 0
		for _, ids := range perScope {
			if len(ids) > maxLen {
				maxLen = len(ids)
			}
		}
		for rank := 0; rank < maxLen && len(raw) < maxBeliefs; rank++ {
			for _, ids := range perScope {
				if rank >= len(ids) {
					continue
				}
				id := ids[rank]
				if _, dup := seen[id]; dup {
					continue
				}
				seen[id] = struct{}{}
				raw = append(raw, id)
				if len(raw) >= maxBeliefs {
					break
				}
			}
		}
	}

	// Relation participant expansion (vendor BaseAdapter.expandRelationParticipants).
	excluded := make(map[string]struct{}, len(pinned)+len(raw))
	for id := range pinned {
		excluded[id] = struct{}{}
	}
	for _, id := range raw {
		excluded[id] = struct{}{}
	}
	var expansions []string
	for _, id := range raw {
		b, ok := beliefs[id]
		if !ok || b.Type != "relation" {
			continue
		}
		for _, pid := range b.Participants {
			if _, skip := excluded[pid]; skip {
				continue
			}
			participant, ok := beliefs[pid]
			if !ok || participant.Type == "open_question" || participant.UserID != userID {
				continue
			}
			if len(scope) > 0 && !scopeIntersects(participant.Scope, scope) {
				continue
			}
			excluded[pid] = struct{}{}
			expansions = append(expansions, pid)
		}
	}
	all := append(append([]string(nil), raw...), expansions...)
	capRelevant := maxBeliefs - cappedPinned
	if capRelevant < 0 {
		capRelevant = 0
	}
	if len(all) > capRelevant {
		all = all[:capRelevant]
	}
	return all, float64(searchLatency.Microseconds()) / 1000.0, nil
}

// runRepeat runs one fresh isolated DB/bank: it ingests the 35 seed beliefs
// once, runs the 77 single-turn cases, then runs the 2 session cases (with
// their create/update steps) against the same store. Single-turn queries run
// before any session mutation, so the single-turn state is the pristine seed.
func runRepeat(ds *Dataset, binary, workDir string, lexicalOnly bool) (singleCases, sessionCases []CaseResult, singleRes, sessionRes SuiteResources, err error) {
	repeatStart := time.Now()
	dir, err := newWorkDir(workDir)
	if err != nil {
		return nil, nil, singleRes, sessionRes, err
	}
	dbPath := filepath.Join(dir, "openlore.db")
	if lexicalOnly {
		if err := clearBankEmbedding(binary, dbPath, dir); err != nil {
			_ = os.RemoveAll(dir)
			return nil, nil, singleRes, sessionRes, err
		}
	}
	client, err := startMCPClient(binary, dbPath, dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, nil, singleRes, sessionRes, err
	}
	closed := false
	defer func() {
		if !closed {
			_ = client.Close()
		}
		_ = os.RemoveAll(dir)
	}()

	ingestStart := time.Now()
	for _, b := range ds.Beliefs {
		if err := rememberBelief(client, b); err != nil {
			return nil, nil, singleRes, sessionRes, err
		}
	}
	baseIngest := time.Since(ingestStart)
	singleRes.IngestSeconds = baseIngest.Seconds()
	singleRes.BeliefsIngested = len(ds.Beliefs)
	if singleRes.IngestSeconds > 0 {
		singleRes.IngestBeliefsPerSecond = float64(singleRes.BeliefsIngested) / singleRes.IngestSeconds
	}

	beliefs, _ := ds.BeliefIndex()
	cache := newRetrieveCache()
	singleStart := time.Now()
	singleCases = make([]CaseResult, 0, len(ds.Cases))
	for _, c := range ds.Cases {
		userID := c.UserID
		if userID == "" {
			userID = "test-user"
		}
		limit := DefaultLimit
		if c.Budget != nil && c.Budget.MaxBeliefs != nil {
			limit = *c.Budget.MaxBeliefs
		}
		retrieved, latencyMs, err := retrieve(client, cache, beliefs, userID, c.Scope, c.Query, limit)
		if err != nil {
			return nil, nil, singleRes, sessionRes, fmt.Errorf("case %s: %w", c.CaseID, err)
		}
		exp := Expectation{Relevant: c.Expect.RelevantBeliefs, Pinned: c.Expect.PinnedFacts, Open: c.Expect.OpenQuestions}
		singleCases = append(singleCases, EvaluateCase(c.CaseID, c.Category, c.Description, "", nil, userID, c.Scope, c.Query, exp, retrieved, beliefs, latencyMs))
	}
	singleRes.Queries = len(singleCases)
	singleRes.PeakRSSBytes = client.peakRSSBytes()
	singleRes.PeakRSSMiB = float64(singleRes.PeakRSSBytes) / (1024 * 1024)
	singleRes.RuntimeSeconds = time.Since(singleStart).Seconds() + baseIngest.Seconds()

	sessionStart := time.Now()
	sessionCases = make([]CaseResult, 0, ds.SessionTurns)
	for _, sc := range ds.SessionCases {
		for _, turn := range sc.Turns {
			retrieved, latencyMs, err := retrieve(client, cache, beliefs, "test-user", turn.Scope, turn.UserMessage, DefaultLimit)
			if err != nil {
				return nil, nil, singleRes, sessionRes, fmt.Errorf("session %s turn %d: %w", sc.CaseID, turn.TurnIndex, err)
			}
			ti := turn.TurnIndex
			exp := Expectation{
				Relevant: turn.Expect.RelevantBeliefs,
				Pinned:   turn.Expect.PinnedFacts,
				Open:     turn.Expect.OpenQuestions,
			}
			if turn.Expect.NoiseCheck != nil {
				exp.NoiseMustNotSurface = turn.Expect.NoiseCheck.MustNotSurface
			}
			caseID := fmt.Sprintf("%s#turn-%d", sc.CaseID, turn.TurnIndex)
			sessionCases = append(sessionCases, EvaluateCase(caseID, "Session-level noise isolation", "", sc.CaseID, &ti, "test-user", turn.Scope, turn.UserMessage, exp, retrieved, beliefs, latencyMs))

			if turn.CreateBeliefAtTurn != nil {
				b := *turn.CreateBeliefAtTurn
				beliefs[b.ID] = b
				start := time.Now()
				if err := rememberBelief(client, b); err != nil {
					return nil, nil, singleRes, sessionRes, fmt.Errorf("session %s turn %d create belief %s: %w", sc.CaseID, turn.TurnIndex, b.ID, err)
				}
				sessionRes.IngestSeconds += time.Since(start).Seconds()
				sessionRes.BeliefsIngested++
			}
			if turn.UpdateBeliefAtTurn != nil && len(turn.UpdateBeliefAtTurn.AddAliases) > 0 {
				id := turn.UpdateBeliefAtTurn.BeliefID
				b, ok := beliefs[id]
				if !ok {
					return nil, nil, singleRes, sessionRes, fmt.Errorf("session %s turn %d update aliases: belief %s not in seed", sc.CaseID, turn.TurnIndex, id)
				}
				b.Aliases = appendUniqueAliases(b.Aliases, turn.UpdateBeliefAtTurn.AddAliases)
				beliefs[id] = b
				start := time.Now()
				if err := rememberBelief(client, b); err != nil {
					return nil, nil, singleRes, sessionRes, fmt.Errorf("session %s turn %d update belief %s: %w", sc.CaseID, turn.TurnIndex, id, err)
				}
				sessionRes.IngestSeconds += time.Since(start).Seconds()
				sessionRes.BeliefsIngested++
			}
		}
	}
	sessionRes.Queries = len(sessionCases)
	if sessionRes.IngestSeconds > 0 {
		sessionRes.IngestBeliefsPerSecond = float64(sessionRes.BeliefsIngested) / sessionRes.IngestSeconds
	}
	// Peak RSS is cumulative VmHWM: read before shutdown (covers both suites;
	// singleRes.PeakRSSBytes is the value observed after single-turn).
	sessionRes.PeakRSSBytes = client.peakRSSBytes()
	sessionRes.PeakRSSMiB = float64(sessionRes.PeakRSSBytes) / (1024 * 1024)
	closed = true
	if err := client.Close(); err != nil {
		return nil, nil, singleRes, sessionRes, err
	}
	finalDisk := dirSize(dir)
	singleRes.DiskBytes, singleRes.DiskMiB = finalDisk, bytesToMiB(finalDisk)
	sessionRes.DiskBytes, sessionRes.DiskMiB = finalDisk, bytesToMiB(finalDisk)
	sessionRes.RuntimeSeconds = time.Since(sessionStart).Seconds()
	_ = repeatStart
	return singleCases, sessionCases, singleRes, sessionRes, nil
}

func appendUniqueAliases(existing, added []string) []string {
	seen := make(map[string]struct{}, len(existing)+len(added))
	out := make([]string, 0, len(existing)+len(added))
	for _, a := range existing {
		key := strings.ToLower(strings.TrimSpace(a))
		if _, ok := seen[key]; ok || key == "" {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, a)
	}
	for _, a := range added {
		key := strings.ToLower(strings.TrimSpace(a))
		if _, ok := seen[key]; ok || key == "" {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return out
}

func maxUint64(a, b uint64) uint64 {
	if a > b {
		return a
	}
	return b
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
