package evals

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/features/events"
	"openlore/internal/features/knowledge"
	"openlore/internal/features/memory"
	"openlore/internal/features/tags"
	"openlore/internal/infra/sqlite"
	"openlore/internal/modelregistry"
)

const (
	SystemA = "A"
	SystemB = "B"
	SystemC = "C"
)

// AllSystems is the default system order.
var AllSystems = []string{SystemA, SystemB, SystemC}

// EmbedderLoader lazily constructs the real or fake embedder for system C.
type EmbedderLoader func(ctx context.Context, cacheDir string) (featureembeddings.Embedder, error)

// Config controls one evaluation run.
type Config struct {
	CasesPath       string
	CasesPaths      []string
	QueriesJSONPath string
	ManifestPath    string
	Systems         []string
	LoadEmbedder    EmbedderLoader
	ModelCacheDir   string
	WorkDir         string
	GeneratedAt     time.Time
	// Repeat runs the suite N times and compares deterministic quality/gate
	// metrics. Zero or one means a single run.
	Repeat int
}

type resolvedSeed struct {
	recordType    string
	primaryID     string
	sourceEventID string
	expectedIDs   []string
	allIDs        []string
	headingIDs    map[string][]string
}

type seedOutcome struct {
	refs        map[string]*resolvedSeed
	chunkLookup map[string]string
}

type returnedItem struct {
	identities []string
	text       string
}

// Run executes the selected systems over the dataset and returns the report.
func Run(ctx context.Context, cfg Config) (*Report, error) {
	paths := cfg.CasesPaths
	if len(paths) == 0 {
		if strings.TrimSpace(cfg.CasesPath) == "" {
			return nil, errors.New("evals: cases path must be non-empty")
		}
		paths = []string{cfg.CasesPath}
	}
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			return nil, errors.New("evals: cases path must be non-empty")
		}
	}
	repeat := cfg.Repeat
	if repeat == 0 {
		repeat = 1
	}
	if repeat < 0 {
		return nil, errors.New("evals: repeat must be >= 1")
	}
	started := time.Now()
	generatedAt := cfg.GeneratedAt
	if generatedAt.IsZero() {
		generatedAt = time.Now()
	}
	generatedAt = generatedAt.UTC()

	systems, err := normalizeSystems(cfg.Systems)
	if err != nil {
		return nil, err
	}
	var manifest *DatasetManifest
	var manifestPath, manifestSHA string
	if strings.TrimSpace(cfg.ManifestPath) != "" {
		loadedManifest, sha, err := LoadManifest(cfg.ManifestPath)
		if err != nil {
			return nil, err
		}
		if err := verifyManifestFiles(filepath.Dir(cfg.ManifestPath), loadedManifest); err != nil {
			return nil, err
		}
		manifest = &loadedManifest
		manifestPath = cfg.ManifestPath
		manifestSHA = sha
	}
	var cases []Case
	fileCounts := make([]int, 0, len(paths))
	seenCasePaths := make(map[string]string)
	for _, p := range paths {
		loaded, err := LoadCases(p)
		if err != nil {
			return nil, err
		}
		fileCounts = append(fileCounts, len(loaded))
		for _, c := range loaded {
			if prev, dup := seenCasePaths[c.ID]; dup {
				return nil, fmt.Errorf("evals: duplicate case id %q in %q and %q", c.ID, prev, p)
			}
			seenCasePaths[c.ID] = p
			cases = append(cases, c)
		}
	}
	var overrideQueries map[string]string
	var overrideMeta *QueriesJSONMetadata
	if cfg.QueriesJSONPath != "" {
		overrideQueries, overrideMeta, err = loadFrozenQueries(cfg.QueriesJSONPath, cases)
		if err != nil {
			return nil, err
		}
		for i := range cases {
			cases[i].Query = overrideQueries[cases[i].ID]
		}
	}
	datasetInfo, err := buildDatasetInfo(paths, fileCounts, cases, manifest, manifestPath, manifestSHA)
	if err != nil {
		return nil, err
	}

	var embedder featureembeddings.Embedder
	cSelected := containsString(systems, SystemC)
	if cSelected {
		if cfg.LoadEmbedder == nil {
			return nil, errors.New("evals: system C selected but no embedder loader configured")
		}
		embedder, err = cfg.LoadEmbedder(ctx, cfg.ModelCacheDir)
		if err != nil {
			return nil, fmt.Errorf("evals: load embedding model: %w", err)
		}
		if embedder == nil {
			return nil, errors.New("evals: load embedding model: loader returned nil embedder")
		}
		if closer, ok := embedder.(interface{ Close() error }); ok {
			defer closer.Close()
		}
	}
	modelInfo := buildModelInfo(embedder)
	if datasetInfo.Suite == "evals@v3" && modelInfo.Name == "intfloat/multilingual-e5-small" {
		return nil, errors.New("evals: evals@v3 requires the granite fp32 embedder; intfloat/multilingual-e5-small is not allowed")
	}
	commit, dirty := gitMetadata(cfg.WorkDir)
	shared := sharedRunContext{
		cfg:          cfg,
		cases:        cases,
		systems:      systems,
		datasetInfo:  datasetInfo,
		modelInfo:    modelInfo,
		generatedAt:  generatedAt,
		overrideMeta: overrideMeta,
		commit:       commit,
		dirty:        dirty,
		embedder:     embedder,
		cSelected:    cSelected,
	}

	var primary *Report
	var totalIngest IngestMetrics
	var digests []string
	var outcomes [][]byte
	for i := 0; i < repeat; i++ {
		report, ingest, outcomeMap, err := runOnce(ctx, shared)
		if err != nil {
			return nil, err
		}
		totalIngest.Items += ingest.Items
		totalIngest.Seconds += ingest.Seconds
		if primary == nil {
			primary = report
		}
		data, err := json.Marshal(outcomeMap)
		if err != nil {
			return nil, fmt.Errorf("evals: encode determinism metrics: %w", err)
		}
		outcomes = append(outcomes, data)
		digests = append(digests, sha256Hex(data))
	}
	if totalIngest.Seconds > 0 {
		totalIngest.ItemsPerSecond = float64(totalIngest.Items) / totalIngest.Seconds
	}
	primary.Metadata.RuntimeSeconds = time.Since(started).Seconds()
	primary.Metadata.Ingest = totalIngest
	primary.Metadata.CostUSD = 0
	primary.Metadata.PeakRSSBytes = peakRSSBytes()
	primary.Metadata.PeakRSSMiB = float64(primary.Metadata.PeakRSSBytes) / (1024 * 1024)
	if repeat > 1 {
		primary.Metadata.Determinism = buildDeterminism(repeat, digests, outcomes)
	}
	return primary, nil
}

type runStats struct {
	ingest IngestMetrics
}

type sharedRunContext struct {
	cfg          Config
	cases        []Case
	systems      []string
	datasetInfo  DatasetInfo
	modelInfo    ModelInfo
	generatedAt  time.Time
	overrideMeta *QueriesJSONMetadata
	commit       string
	dirty        bool
	embedder     featureembeddings.Embedder
	cSelected    bool
}

func runOnce(ctx context.Context, shared sharedRunContext) (*Report, IngestMetrics, map[string]caseQualityOutcome, error) {
	runStarted := time.Now()
	tmpDir, err := os.MkdirTemp("", "openlore-evals-*")
	if err != nil {
		return nil, IngestMetrics{}, nil, fmt.Errorf("evals: create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	dbPath := filepath.Join(tmpDir, "eval.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		return nil, IngestMetrics{}, nil, fmt.Errorf("evals: open temp database: %w", err)
	}
	defer db.Close()
	if _, err := sqlite.Migrate(ctx, db); err != nil {
		return nil, IngestMetrics{}, nil, fmt.Errorf("evals: migrate temp database: %w", err)
	}

	storeB := sqlite.NewStore(db)
	var storeC *sqlite.Store
	var runEmbedder featureembeddings.Embedder
	if shared.cSelected {
		runEmbedder = newCachedEmbedder(shared.embedder)
		storeC = sqlite.NewStore(db, sqlite.WithEmbedder(runEmbedder))
	}

	report := &Report{
		SchemaVersion: 1,
		Metadata: ReportMetadata{
			GeneratedAt: shared.generatedAt.Format(time.RFC3339),
			Model:       shared.modelInfo,
			Dataset:     shared.datasetInfo,
			Systems:     append([]string(nil), shared.systems...),
			Retrieval:   RetrievalConfig{TopK: banks.DefaultTopK, ContextTokens: banks.DefaultContextTokens},
		},
		Systems: make(map[string]SystemReport, len(shared.systems)),
	}
	if shared.overrideMeta != nil {
		report.Metadata.QueryMode = QueryModeFrozenJSON
		report.Metadata.QueriesJSON = shared.overrideMeta
	}
	report.Metadata.OpenLoreCommit = shared.commit
	report.Metadata.OpenLoreDirty = shared.dirty

	stats := &runStats{}
	outcomes := make(map[string]caseQualityOutcome, len(shared.systems)*len(shared.cases))
	for _, system := range shared.systems {
		sysResults := make([]CaseResult, 0, len(shared.cases))
		for _, c := range shared.cases {
			var result CaseResult
			if system == SystemA {
				result = evaluateSystemA(c)
			} else {
				store := storeB
				if system == SystemC {
					store = storeC
				}
				result, err = evaluateWithStore(ctx, store, system, c, runEmbedder, stats)
				if err != nil {
					return nil, IngestMetrics{}, nil, err
				}
			}
			sysResults = append(sysResults, result)
			outcomes[system+"/"+c.ID] = caseQualityOutcomeFromResult(result)
		}
		report.Systems[system] = AggregateSystem(sysResults)
	}
	report.Metadata.RuntimeSeconds = time.Since(runStarted).Seconds()
	return report, stats.ingest, outcomes, nil
}

func normalizeSystems(systems []string) ([]string, error) {
	if len(systems) == 0 {
		systems = AllSystems
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(systems))
	for _, raw := range systems {
		s := strings.ToUpper(strings.TrimSpace(raw))
		if s != SystemA && s != SystemB && s != SystemC {
			return nil, fmt.Errorf("evals: unknown system %q (allowed: A, B, C)", raw)
		}
		if seen[s] {
			return nil, fmt.Errorf("evals: duplicate system %q", s)
		}
		seen[s] = true
		out = append(out, s)
	}
	return out, nil
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func buildModelInfo(embedder featureembeddings.Embedder) ModelInfo {
	if embedder == nil {
		model := modelregistry.Default()
		return ModelInfo{
			Name: model.ID,
			Dim:  model.Dim,
		}
	}
	info := ModelInfo{Name: embedder.Model(), Dim: embedder.Dim()}
	if reporter, ok := embedder.(interface{ ModelFile() string }); ok {
		info.File = reporter.ModelFile()
	}
	return info
}

func evaluateSystemA(c Case) CaseResult {
	result := CaseResult{
		CaseID:         c.ID,
		Category:       c.Category,
		Lang:           c.Lang,
		Origin:         c.OriginValue(),
		QueryLang:      c.QueryLang,
		EvidenceLang:   c.EvidenceLang,
		CrossLingual:   c.IsCrossLingual(),
		OutOfCorpus:    c.OutOfCorpus,
		LatencyMs:      0,
		ContextTokens:  0,
		ReturnedDigest: returnedDigest(nil),
		Leaked:         false,
		Set:            c.Set,
		ExpectEmpty:    c.ExpectEmpty,
		AsOf:           c.AsOf != "" && len(c.ExpectedIDs) > 0,
		ExpectedFail:   c.ExpectedFail,
		Lineage:        c.ChainRef != "",
	}
	if !c.OutOfCorpus && !c.ExpectEmpty {
		score := ComputeRanking(make([][]string, len(c.ExpectedIDs)), nil)
		result.Ranking = &score
	}
	return result
}

const (
	forbidKindExpiredFuture = "expired_or_future"
	forbidKindSuperseded    = "superseded"
	forbidKindScope         = "scope"
)

type forbidRefOutcome struct {
	ref      string
	kind     string
	identity map[string]struct{}
}

func evaluateWithStore(ctx context.Context, store *sqlite.Store, system string, c Case, embedder featureembeddings.Embedder, stats *runStats) (CaseResult, error) {
	asOf, err := parseOptionalTime(c.AsOf)
	if err != nil {
		return CaseResult{}, fmt.Errorf("evals: system %s case %q: as_of: %w", system, c.ID, err)
	}
	mainName := fmt.Sprintf("eval-%s-%s-main", c.ID, system)
	forbiddenName := fmt.Sprintf("eval-%s-%s-forbidden", c.ID, system)
	mainBankID, err := store.EnsureBank(ctx, mainName)
	if err != nil {
		return CaseResult{}, fmt.Errorf("evals: system %s case %q: create main bank: %w", system, c.ID, err)
	}
	// B and C share the same bank retrieval config (same top_k and context
	// token budget). New banks default to hybrid, but evals semantics stay
	// unchanged: A/B (and every forbidden bank) are explicitly lexical-only and
	// only system C's main bank keeps an active embedding model.
	baseConfig := banks.DefaultConfig()
	baseConfig.ApplyDefaults()
	if system != SystemC {
		baseConfig.Embedding = nil
	}
	if err := store.UpdateBankConfig(ctx, mainBankID, baseConfig); err != nil {
		return CaseResult{}, fmt.Errorf("evals: system %s case %q: set main bank retrieval config: %w", system, c.ID, err)
	}
	forbiddenBankID, err := store.EnsureBank(ctx, forbiddenName)
	if err != nil {
		return CaseResult{}, fmt.Errorf("evals: system %s case %q: create forbidden bank: %w", system, c.ID, err)
	}
	forbiddenConfig := banks.DefaultConfig()
	forbiddenConfig.ApplyDefaults()
	forbiddenConfig.Embedding = nil
	if err := store.UpdateBankConfig(ctx, forbiddenBankID, forbiddenConfig); err != nil {
		return CaseResult{}, fmt.Errorf("evals: system %s case %q: set forbidden bank lexical config: %w", system, c.ID, err)
	}
	if system == SystemC {
		if err := store.SetEmbeddingConfig(ctx, mainBankID, embedder.Model(), embedder.Dim()); err != nil {
			return CaseResult{}, fmt.Errorf("evals: system %s case %q: configure main bank embedding: %w", system, c.ID, err)
		}
	}

	seedStarted := time.Now()
	mainSeed, err := seedBank(ctx, store, mainBankID, c.Seed.Main)
	if err != nil {
		return CaseResult{}, fmt.Errorf("evals: system %s case %q: seed main bank: %w", system, c.ID, err)
	}
	forbiddenSeed, err := seedBank(ctx, store, forbiddenBankID, c.Seed.Forbidden)
	if err != nil {
		return CaseResult{}, fmt.Errorf("evals: system %s case %q: seed forbidden bank: %w", system, c.ID, err)
	}
	if stats != nil {
		stats.ingest.Items += len(c.Seed.Main) + len(c.Seed.Forbidden)
		stats.ingest.Seconds += time.Since(seedStarted).Seconds()
	}

	expectedSets := make([][]string, 0, len(c.ExpectedIDs))
	for _, ref := range c.ExpectedIDs {
		ids, err := resolveExpectedRef(ref, mainSeed.refs)
		if err != nil {
			return CaseResult{}, fmt.Errorf("evals: system %s case %q: expected ref %q: %w", system, c.ID, ref, err)
		}
		expectedSets = append(expectedSets, ids)
	}
	forbiddenSet := map[string]struct{}{}
	for _, ref := range c.ForbiddenIDs {
		ids, err := resolveForbiddenRef(ref, forbiddenSeed.refs)
		if err != nil {
			return CaseResult{}, fmt.Errorf("evals: system %s case %q: forbidden ref %q: %w", system, c.ID, ref, err)
		}
		for _, id := range ids {
			forbiddenSet[id] = struct{}{}
		}
	}
	mainRecords := make(map[string]SeedRecord, len(c.Seed.Main))
	for _, rec := range c.Seed.Main {
		mainRecords[rec.Ref] = rec
	}
	at := time.Now().UTC()
	if asOf != nil {
		at = *asOf
	}
	forbidRefs := make([]forbidRefOutcome, 0, len(c.ForbidRefs))
	for _, ref := range c.ForbidRefs {
		ids, err := resolveExpectedRef(ref, mainSeed.refs)
		if err != nil {
			return CaseResult{}, fmt.Errorf("evals: system %s case %q: forbid_ref %q: %w", system, c.ID, ref, err)
		}
		idSet := make(map[string]struct{}, len(ids))
		for _, id := range ids {
			idSet[id] = struct{}{}
		}
		forbidRefs = append(forbidRefs, forbidRefOutcome{
			ref:      ref,
			kind:     classifyForbidRef(mainRecords[ref], mainRecords, at),
			identity: idSet,
		})
	}

	limit := TopK
	var returned []returnedItem
	var latencyMs float64
	start := time.Now()
	switch c.Target {
	case TargetMemory:
		searchResult, err := store.Search(ctx, mainBankID, memory.SearchInput{
			Query: c.Query,
			Tags:  c.Tags,
			Limit: &limit,
			AsOf:  asOf,
		})
		latencyMs = time.Since(start).Seconds() * 1000
		if err != nil {
			return CaseResult{}, fmt.Errorf("evals: system %s case %q: memory search: %w", system, c.ID, err)
		}
		returned = make([]returnedItem, 0, len(searchResult.Items))
		for _, item := range searchResult.Items {
			ids := []string{item.ID}
			seen := map[string]bool{item.ID: true}
			for _, src := range item.Sources {
				if src.EventID == "" || seen[src.EventID] {
					continue
				}
				seen[src.EventID] = true
				ids = append(ids, src.EventID)
			}
			returned = append(returned, returnedItem{identities: ids, text: item.Content})
		}
	case TargetKB:
		if asOf != nil {
			return CaseResult{}, fmt.Errorf("evals: system %s case %q: as_of is only supported for memory target", system, c.ID)
		}
		searchResult, err := store.SearchKB(ctx, mainBankID, knowledge.SearchInput{
			Query: c.Query,
			Tags:  c.Tags,
			Limit: &limit,
		})
		latencyMs = time.Since(start).Seconds() * 1000
		if err != nil {
			return CaseResult{}, fmt.Errorf("evals: system %s case %q: kb search: %w", system, c.ID, err)
		}
		returned = make([]returnedItem, 0, len(searchResult.Items))
		for _, item := range searchResult.Items {
			heading := ""
			if item.HeadingPath != nil {
				heading = *item.HeadingPath
			}
			key := chunkLookupKey(item.DocumentID, heading, item.Text)
			chunkID, ok := mainSeed.chunkLookup[key]
			if !ok {
				err := store.DB().QueryRowContext(ctx, `
					SELECT id FROM kb_chunks
					WHERE document_id = ? AND bank_id = ? AND COALESCE(heading_path, '') = ? AND text = ?
					ORDER BY ordinal LIMIT 1`, item.DocumentID, mainBankID, heading, item.Text,
				).Scan(&chunkID)
				if errors.Is(err, sql.ErrNoRows) {
					return CaseResult{}, fmt.Errorf("evals: system %s case %q: resolve kb chunk id for document %q heading %q", system, c.ID, item.DocumentID, heading)
				}
				if err != nil {
					return CaseResult{}, fmt.Errorf("evals: system %s case %q: query kb chunk id: %w", system, c.ID, err)
				}
			}
			ids := []string{chunkID, item.DocumentID}
			returned = append(returned, returnedItem{identities: ids, text: item.Text})
		}
	default:
		return CaseResult{}, fmt.Errorf("evals: system %s case %q: unsupported target %q", system, c.ID, c.Target)
	}

	returnedIdentities := make([][]string, len(returned))
	texts := make([]string, len(returned))
	for i, item := range returned {
		returnedIdentities[i] = item.identities
		texts[i] = item.text
	}
	digest := returnedDigestWithLabels(returnedIdentities, seedIDLabels(mainSeed.refs, forbiddenSeed.refs))
	result := CaseResult{
		CaseID:         c.ID,
		Category:       c.Category,
		Lang:           c.Lang,
		Origin:         c.OriginValue(),
		QueryLang:      c.QueryLang,
		EvidenceLang:   c.EvidenceLang,
		CrossLingual:   c.IsCrossLingual(),
		OutOfCorpus:    c.OutOfCorpus,
		LatencyMs:      latencyMs,
		ContextTokens:  ContextTokens(texts),
		ReturnedDigest: digest,
		NoiseAt10:      0,
		Leaked:         detectLeak(returnedIdentities, forbiddenSet),
		Set:            c.Set,
		ExpectEmpty:    c.ExpectEmpty,
		AsOf:           asOf != nil && len(c.ExpectedIDs) > 0,
		ExpectedFail:   c.ExpectedFail,
	}
	if !c.OutOfCorpus && !c.ExpectEmpty {
		score := ComputeRanking(expectedSets, returnedIdentities)
		result.Ranking = &score
		result.NoiseAt10 = NoiseAt10(expectedSets, returnedIdentities)
	}
	if result.Leaked {
		result.IsolationViolation = true
	}
	if c.ExpectEmpty && len(returned) > 0 {
		result.AbstentionLeak = true
	}
	leakedForbid := make(map[string]string)
	// recurse over returned items not needed; flatten ids
	for _, ids := range returnedIdentities {
		for _, id := range ids {
			for _, fr := range forbidRefs {
				if _, ok := fr.identity[id]; ok {
					leakedForbid[fr.ref] = fr.kind
				}
			}
		}
	}
	for _, kind := range leakedForbid {
		if c.ExpectedFail {
			result.ExpectedFailObserved = true
			continue
		}
		switch kind {
		case forbidKindExpiredFuture:
			result.ExpiredOrFutureLeaks++
		case forbidKindSuperseded:
			result.SupersededLeaks++
		case forbidKindScope:
			result.IsolationViolation = true
		}
	}
	if asOf != nil && len(c.ExpectedIDs) > 0 {
		clean := len(leakedForbid) == 0 && !result.Leaked
		result.AsOfHit = allExpectedMatched(expectedSets, returnedIdentities) && clean
	}
	if c.ChainRef != "" {
		result.Lineage = true
		ok, err := verifyLineage(ctx, store, mainBankID, c, mainSeed, asOf)
		if err != nil {
			return CaseResult{}, fmt.Errorf("evals: system %s case %q: lineage: %w", system, c.ID, err)
		}
		result.LineageCorrect = ok
	}
	if c.Set == SetEfficiencyContext && c.Target == TargetMemory {
		ctxRes, err := store.GetContext(ctx, mainBankID, memory.ContextInput{Query: c.Query, AsOf: asOf})
		if err != nil {
			return CaseResult{}, fmt.Errorf("evals: system %s case %q: memory_get_context: %w", system, c.ID, err)
		}
		budgetTokens := ContextTokens([]string{ctxRes.Context})
		result.ContextBudgetChecked = true
		result.ContextBudgetTokens = budgetTokens
		result.ContextBudgetViolation = budgetTokens > banks.DefaultContextTokens
	}
	return result, nil
}

func parseOptionalTime(raw string) (*time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil || t.IsZero() {
		return nil, errors.New("must be a non-zero RFC3339 timestamp")
	}
	t = t.UTC()
	return &t, nil
}

func classifyForbidRef(rec SeedRecord, mainRecords map[string]SeedRecord, at time.Time) string {
	if rec.Status == memory.StatusRetracted || rec.Status == memory.StatusExpired {
		return forbidKindExpiredFuture
	}
	if rec.ValidFrom != "" {
		if t, err := time.Parse(time.RFC3339, rec.ValidFrom); err == nil && at.Before(t.UTC()) {
			return forbidKindExpiredFuture
		}
	}
	if rec.ValidUntil != "" {
		if t, err := time.Parse(time.RFC3339, rec.ValidUntil); err == nil && !at.Before(t.UTC()) {
			return forbidKindExpiredFuture
		}
	}
	if rec.Status == memory.StatusSuperseded {
		return forbidKindSuperseded
	}
	for _, other := range mainRecords {
		if other.SupersedesRef == rec.Ref {
			return forbidKindSuperseded
		}
	}
	return forbidKindScope
}

func allExpectedMatched(expectedSets, returnedIdentities [][]string) bool {
	limit := len(returnedIdentities)
	if limit > TopK {
		limit = TopK
	}
	for _, expected := range expectedSets {
		found := false
		for i := 0; i < limit; i++ {
			if intersects(expected, returnedIdentities[i]) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func verifyLineage(ctx context.Context, store *sqlite.Store, bankID string, c Case, mainSeed seedOutcome, asOf *time.Time) (bool, error) {
	chainIDs, err := resolveExpectedRef(c.ChainRef, mainSeed.refs)
	if err != nil {
		return false, err
	}
	if len(chainIDs) < 2 {
		return false, fmt.Errorf("chain_ref %q has no source event identity", c.ChainRef)
	}
	chainMemoryID, chainEventID := chainIDs[0], chainIDs[1]
	wantMemoryIDs := make([]string, 0, len(c.ExpectChain))
	wantEventIDs := make([]string, 0, len(c.ExpectChain))
	for _, ref := range c.ExpectChain {
		ids, err := resolveExpectedRef(ref, mainSeed.refs)
		if err != nil {
			return false, err
		}
		if len(ids) < 2 {
			return false, fmt.Errorf("expect_chain ref %q has no source event identity", ref)
		}
		wantMemoryIDs = append(wantMemoryIDs, ids[0])
		wantEventIDs = append(wantEventIDs, ids[1])
	}
	read, err := store.Read(ctx, bankID, chainMemoryID)
	if err != nil {
		return false, err
	}
	if read.RecordType != memory.RecordMemory || read.Memory == nil {
		return false, nil
	}
	if !hasSourceEvent(read.Memory.Sources, chainEventID) {
		return false, nil
	}
	if !chainMatches(read.Memory.SupersedesChain, wantMemoryIDs, wantEventIDs) {
		return false, nil
	}
	if !c.ExpectContextLineage {
		return true, nil
	}
	ctxRes, err := store.GetContext(ctx, bankID, memory.ContextInput{Query: c.Query, AsOf: asOf})
	if err != nil {
		return false, err
	}
	for _, entry := range ctxRes.Lineage {
		if entry.ID != chainMemoryID {
			continue
		}
		if !hasSourceEvent(entry.Sources, chainEventID) {
			return false, nil
		}
		return chainMatches(entry.SupersedesChain, wantMemoryIDs, wantEventIDs), nil
	}
	return false, nil
}

func hasSourceEvent(sources []memory.SourceDetail, eventID string) bool {
	for _, src := range sources {
		if src.EventID == eventID && memory.ValidRole(src.Role) {
			return true
		}
	}
	return false
}

func chainMatches(chain []memory.SupersedesEntry, wantMemoryIDs, wantEventIDs []string) bool {
	if len(chain) != len(wantMemoryIDs) {
		return false
	}
	for i, entry := range chain {
		if entry.ID != wantMemoryIDs[i] {
			return false
		}
		if !hasSourceEvent(entry.Sources, wantEventIDs[i]) {
			return false
		}
	}
	return true
}

func seedBank(ctx context.Context, store *sqlite.Store, bankID string, records []SeedRecord) (seedOutcome, error) {
	outcome := seedOutcome{
		refs:        make(map[string]*resolvedSeed, len(records)),
		chunkLookup: make(map[string]string),
	}
	for _, rec := range records {
		switch rec.Type {
		case SeedTypeMemory:
			structured := rec.ValidFrom != "" || rec.ValidUntil != "" || rec.SupersedesRef != "" || rec.Status != ""
			if !structured {
				remembered, err := store.Remember(ctx, bankID, memory.RememberInput{
					Content: rec.Content,
					Kind:    rec.Kind,
					Tags:    rec.Tags,
				})
				if err != nil {
					return seedOutcome{}, fmt.Errorf("seed memory ref %q: %w", rec.Ref, err)
				}
				if len(remembered.EventIDs) == 0 {
					return seedOutcome{}, fmt.Errorf("seed memory ref %q: no source event created", rec.Ref)
				}
				eventID := remembered.EventIDs[0]
				var memoryID string
				err = store.DB().QueryRowContext(ctx, `
					SELECT m.id FROM memories m
					JOIN memory_sources ms ON ms.memory_id = m.id
					WHERE ms.event_id = ? AND m.bank_id = ?
					ORDER BY m.id LIMIT 1`, eventID, bankID,
				).Scan(&memoryID)
				if errors.Is(err, sql.ErrNoRows) {
					return seedOutcome{}, fmt.Errorf("seed memory ref %q: no memory row for source event %q", rec.Ref, eventID)
				}
				if err != nil {
					return seedOutcome{}, fmt.Errorf("seed memory ref %q: resolve memory id: %w", rec.Ref, err)
				}
				ids := []string{memoryID, eventID}
				outcome.refs[rec.Ref] = &resolvedSeed{
					recordType:    SeedTypeMemory,
					primaryID:     memoryID,
					sourceEventID: eventID,
					expectedIDs:   append([]string(nil), ids...),
					allIDs:        append([]string(nil), ids...),
				}
				continue
			}
			var validFrom, validUntil *time.Time
			var err error
			if rec.ValidFrom != "" {
				validFrom, err = parseOptionalTime(rec.ValidFrom)
				if err != nil {
					return seedOutcome{}, fmt.Errorf("seed memory ref %q: valid_from: %w", rec.Ref, err)
				}
			}
			if rec.ValidUntil != "" {
				validUntil, err = parseOptionalTime(rec.ValidUntil)
				if err != nil {
					return seedOutcome{}, fmt.Errorf("seed memory ref %q: valid_until: %w", rec.Ref, err)
				}
			}
			var supersedesID *string
			if rec.SupersedesRef != "" {
				target, ok := outcome.refs[rec.SupersedesRef]
				if !ok || target.recordType != SeedTypeMemory {
					return seedOutcome{}, fmt.Errorf("seed memory ref %q: supersedes_ref %q not seeded as memory", rec.Ref, rec.SupersedesRef)
				}
				id := target.primaryID
				supersedesID = &id
			}
			status := rec.Status
			if status == "" {
				status = memory.StatusActive
			}
			ev, err := store.InsertEvent(ctx, bankID, events.InsertInput{
				EventType: events.TypeRemember,
				Content:   "seed provenance " + rec.Ref,
			})
			if err != nil {
				return seedOutcome{}, fmt.Errorf("seed memory ref %q: insert source event: %w", rec.Ref, err)
			}
			if len(rec.Tags) > 0 {
				if err := store.SetTags(ctx, bankID, tags.Event, ev.ID, rec.Tags); err != nil {
					return seedOutcome{}, fmt.Errorf("seed memory ref %q: tag source event: %w", rec.Ref, err)
				}
			}
			kind := rec.Kind
			inserted, err := store.InsertMemory(ctx, bankID, memory.InsertInput{
				Kind:         &kind,
				Content:      rec.Content,
				Status:       status,
				ValidFrom:    validFrom,
				ValidUntil:   validUntil,
				SupersedesID: supersedesID,
				Sources:      []memory.NewSource{{EventID: ev.ID, Role: memory.RoleEvidence}},
				Tags:         rec.Tags,
			})
			if err != nil {
				return seedOutcome{}, fmt.Errorf("seed memory ref %q: insert memory: %w", rec.Ref, err)
			}
			ids := []string{inserted.ID, ev.ID}
			outcome.refs[rec.Ref] = &resolvedSeed{
				recordType:    SeedTypeMemory,
				primaryID:     inserted.ID,
				sourceEventID: ev.ID,
				expectedIDs:   append([]string(nil), ids...),
				allIDs:        append([]string(nil), ids...),
			}
		case SeedTypeEvent:
			remembered, err := store.Remember(ctx, bankID, memory.RememberInput{
				Content: rec.Content,
				Tags:    rec.Tags,
			})
			if err != nil {
				return seedOutcome{}, fmt.Errorf("seed event ref %q: %w", rec.Ref, err)
			}
			if len(remembered.EventIDs) == 0 {
				return seedOutcome{}, fmt.Errorf("seed event ref %q: no event created", rec.Ref)
			}
			eventID := remembered.EventIDs[0]
			outcome.refs[rec.Ref] = &resolvedSeed{
				recordType:  SeedTypeEvent,
				primaryID:   eventID,
				expectedIDs: []string{eventID},
				allIDs:      []string{eventID},
			}
		case SeedTypeDocument:
			var title *string
			if rec.Title != "" {
				t := rec.Title
				title = &t
			}
			added, err := store.AddDocument(ctx, bankID, knowledge.AddInput{
				Source:  rec.Source,
				Title:   title,
				Content: rec.Content,
				Tags:    rec.Tags,
			})
			if err != nil {
				return seedOutcome{}, fmt.Errorf("seed document ref %q: %w", rec.Ref, err)
			}
			rows, err := store.DB().QueryContext(ctx, `
				SELECT id, COALESCE(heading_path, ''), text
				FROM kb_chunks
				WHERE document_id = ? AND bank_id = ?
				ORDER BY ordinal`, added.DocumentID, bankID)
			if err != nil {
				return seedOutcome{}, fmt.Errorf("seed document ref %q: list chunks: %w", rec.Ref, err)
			}
			allIDs := []string{added.DocumentID}
			headingIDs := make(map[string][]string)
			for rows.Next() {
				var chunkID, heading, text string
				if err := rows.Scan(&chunkID, &heading, &text); err != nil {
					rows.Close()
					return seedOutcome{}, fmt.Errorf("seed document ref %q: scan chunk: %w", rec.Ref, err)
				}
				allIDs = append(allIDs, chunkID)
				headingIDs[heading] = append(headingIDs[heading], chunkID)
				outcome.chunkLookup[chunkLookupKey(added.DocumentID, heading, text)] = chunkID
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return seedOutcome{}, fmt.Errorf("seed document ref %q: iterate chunks: %w", rec.Ref, err)
			}
			rows.Close()
			outcome.refs[rec.Ref] = &resolvedSeed{
				recordType:  SeedTypeDocument,
				primaryID:   added.DocumentID,
				expectedIDs: []string{added.DocumentID},
				allIDs:      allIDs,
				headingIDs:  headingIDs,
			}
		default:
			return seedOutcome{}, fmt.Errorf("seed ref %q: unsupported type %q", rec.Ref, rec.Type)
		}
	}
	return outcome, nil
}

func chunkLookupKey(documentID, heading, text string) string {
	return documentID + "\x00" + heading + "\x00" + text
}

func resolveExpectedRef(ref string, refs map[string]*resolvedSeed) ([]string, error) {
	base, heading, hasHeading, err := splitRef(ref)
	if err != nil {
		return nil, err
	}
	target, ok := refs[base]
	if !ok {
		return nil, fmt.Errorf("base ref %q not found in seeded main bank", base)
	}
	if !hasHeading {
		return append([]string(nil), target.expectedIDs...), nil
	}
	if target.recordType != SeedTypeDocument {
		return nil, fmt.Errorf("base ref %q has type %q; only document refs may include '#heading'", base, target.recordType)
	}
	ids := target.headingIDs[heading]
	if len(ids) == 0 {
		return nil, fmt.Errorf("heading %q not found in document %q %q", heading, base, target.primaryID)
	}
	return append([]string(nil), ids...), nil
}

func resolveForbiddenRef(ref string, refs map[string]*resolvedSeed) ([]string, error) {
	base, heading, hasHeading, err := splitRef(ref)
	if err != nil {
		return nil, err
	}
	target, ok := refs[base]
	if !ok {
		return nil, fmt.Errorf("base ref %q not found in seeded forbidden bank", base)
	}
	if !hasHeading {
		return append([]string(nil), target.allIDs...), nil
	}
	if target.recordType != SeedTypeDocument {
		return nil, fmt.Errorf("base ref %q has type %q; only document refs may include '#heading'", base, target.recordType)
	}
	ids := target.headingIDs[heading]
	if len(ids) == 0 {
		return nil, fmt.Errorf("heading %q not found in document %q %q", heading, base, target.primaryID)
	}
	return append([]string(nil), ids...), nil
}
