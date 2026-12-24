package evals

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"openlore/internal/features/banks"
	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/features/knowledge"
	"openlore/internal/features/memory"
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
	CasesPath     string
	Systems       []string
	LoadEmbedder  EmbedderLoader
	ModelCacheDir string
	WorkDir       string
	GeneratedAt   time.Time
}

type resolvedSeed struct {
	recordType  string
	primaryID   string
	expectedIDs []string
	allIDs      []string
	headingIDs  map[string][]string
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
	if strings.TrimSpace(cfg.CasesPath) == "" {
		return nil, errors.New("evals: cases path must be non-empty")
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
	cases, err := LoadCases(cfg.CasesPath)
	if err != nil {
		return nil, err
	}
	datasetInfo, err := buildDatasetInfo(cfg.CasesPath, cases)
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
		embedder = newCachedEmbedder(embedder)
	}
	modelInfo := buildModelInfo(embedder)

	tmpDir, err := os.MkdirTemp("", "openlore-evals-*")
	if err != nil {
		return nil, fmt.Errorf("evals: create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	dbPath := filepath.Join(tmpDir, "eval.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("evals: open temp database: %w", err)
	}
	defer db.Close()
	if _, err := sqlite.Migrate(ctx, db); err != nil {
		return nil, fmt.Errorf("evals: migrate temp database: %w", err)
	}

	storeB := sqlite.NewStore(db)
	var storeC *sqlite.Store
	if cSelected {
		storeC = sqlite.NewStore(db, sqlite.WithEmbedder(embedder))
	}

	report := &Report{
		SchemaVersion: 1,
		Metadata: ReportMetadata{
			GeneratedAt: generatedAt.Format(time.RFC3339),
			Model:       modelInfo,
			Dataset:     datasetInfo,
			Systems:     append([]string(nil), systems...),
			Retrieval:   RetrievalConfig{TopK: banks.DefaultTopK, ContextTokens: banks.DefaultContextTokens},
		},
		Systems: make(map[string]SystemReport, len(systems)),
	}
	commit, dirty := gitMetadata(cfg.WorkDir)
	report.Metadata.OpenLoreCommit = commit
	report.Metadata.OpenLoreDirty = dirty

	results := make(map[string][]CaseResult, len(systems))
	for _, system := range systems {
		sysResults := make([]CaseResult, 0, len(cases))
		for _, c := range cases {
			var result CaseResult
			if system == SystemA {
				result = evaluateSystemA(c)
			} else {
				store := storeB
				if system == SystemC {
					store = storeC
				}
				result, err = evaluateWithStore(ctx, store, system, c, embedder)
				if err != nil {
					return nil, err
				}
			}
			sysResults = append(sysResults, result)
		}
		results[system] = sysResults
		report.Systems[system] = AggregateSystem(sysResults)
	}
	report.Metadata.RuntimeSeconds = time.Since(started).Seconds()
	return report, nil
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
		CaseID:        c.ID,
		Category:      c.Category,
		Lang:          c.Lang,
		Origin:        c.OriginValue(),
		QueryLang:     c.QueryLang,
		EvidenceLang:  c.EvidenceLang,
		CrossLingual:  c.IsCrossLingual(),
		OutOfCorpus:   c.OutOfCorpus,
		LatencyMs:     0,
		ContextTokens: 0,
		Leaked:        false,
	}
	if !c.OutOfCorpus {
		score := ComputeRanking(make([][]string, len(c.ExpectedIDs)), nil)
		result.Ranking = &score
	}
	return result
}

func evaluateWithStore(ctx context.Context, store *sqlite.Store, system string, c Case, embedder featureembeddings.Embedder) (CaseResult, error) {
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

	mainSeed, err := seedBank(ctx, store, mainBankID, c.Seed.Main)
	if err != nil {
		return CaseResult{}, fmt.Errorf("evals: system %s case %q: seed main bank: %w", system, c.ID, err)
	}
	forbiddenSeed, err := seedBank(ctx, store, forbiddenBankID, c.Seed.Forbidden)
	if err != nil {
		return CaseResult{}, fmt.Errorf("evals: system %s case %q: seed forbidden bank: %w", system, c.ID, err)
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
	result := CaseResult{
		CaseID:        c.ID,
		Category:      c.Category,
		Lang:          c.Lang,
		Origin:        c.OriginValue(),
		QueryLang:     c.QueryLang,
		EvidenceLang:  c.EvidenceLang,
		CrossLingual:  c.IsCrossLingual(),
		OutOfCorpus:   c.OutOfCorpus,
		LatencyMs:     latencyMs,
		ContextTokens: ContextTokens(texts),
		Leaked:        detectLeak(returnedIdentities, forbiddenSet),
	}
	if !c.OutOfCorpus {
		score := ComputeRanking(expectedSets, returnedIdentities)
		result.Ranking = &score
	}
	return result, nil
}

func seedBank(ctx context.Context, store *sqlite.Store, bankID string, records []SeedRecord) (seedOutcome, error) {
	outcome := seedOutcome{
		refs:        make(map[string]*resolvedSeed, len(records)),
		chunkLookup: make(map[string]string),
	}
	for _, rec := range records {
		switch rec.Type {
		case SeedTypeMemory:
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
				recordType:  SeedTypeMemory,
				primaryID:   memoryID,
				expectedIDs: append([]string(nil), ids...),
				allIDs:      append([]string(nil), ids...),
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
