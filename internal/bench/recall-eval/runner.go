package recalleval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"openlore/internal/features/banks"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/infra/sqlite"
	"openlore/internal/modelregistry"
)

// Phase1Config controls the Phase 1 audition run (published BM25 reproduction
// + system B lexical-only + broken retrieval-off build over all sets).
type Phase1Config struct {
	Paths             Paths
	Pins              *Pins
	Sets              []SetSpec
	Repeats           int
	Python            string
	ScorePy           string
	HitsDir           string
	WorkDir           string
	OutDir            string
	Name              string
	Force             bool
	Branch            string
	BaseCommit        string
	EngineCommit      string
	BrokenBinary      string
	BrokenCommit      string
	BrokenPatchNote   string
	BaselinePython    string
	LocalBaselineSets []SetSpec
	LocalBaselineOut  string
	BlockedBSets      []string
	BlockedReason     string
	BlockedEvidence   string
	Kind              string
	ExtraNotes        []string
	Logf              func(format string, args ...any)
}

func (c *Phase1Config) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
	}
}

// RunPhase1 executes Phase 1 and returns the report plus report paths.
func RunPhase1(ctx context.Context, cfg Phase1Config) (*Phase1Report, string, string, error) {
	if len(cfg.Sets) == 0 {
		cfg.Sets = append([]SetSpec(nil), Sets...)
	}
	if cfg.Repeats <= 0 {
		cfg.Repeats = 2
	}
	if strings.TrimSpace(cfg.Python) == "" {
		cfg.Python = "python3"
	}
	if strings.TrimSpace(cfg.ScorePy) == "" {
		cfg.ScorePy = filepath.Join(cfg.Paths.RepoDir, "score.py")
	}
	if strings.TrimSpace(cfg.WorkDir) == "" {
		cfg.WorkDir = filepath.Join(cfg.Paths.WorkDir, "phase1")
	}
	if strings.TrimSpace(cfg.Name) == "" {
		cfg.Name = "recall-eval-phase1"
	}
	if strings.TrimSpace(cfg.Kind) == "" {
		cfg.Kind = "recall-eval-phase1"
	}
	if cfg.Pins == nil {
		pins, err := LoadPins()
		if err != nil {
			return nil, "", "", err
		}
		cfg.Pins = pins
	}

	cfg.logf("verifying dataset pins...")
	pinReport, err := VerifyPins(cfg.Paths, cfg.Pins)
	if err != nil {
		return nil, "", "", err
	}
	cfg.logf("pins verified: %d files", len(pinReport.Verified))

	cfg.logf("reproducing published BM25 with score.py over published hits...")
	pubResults, pubAllMatch, err := ReproducePublishedBM25(ctx, cfg.Python, cfg.ScorePy, cfg.Paths, cfg.Pins, cfg.Sets)
	if err != nil {
		return nil, "", "", err
	}
	cfg.logf("published BM25 all match: %v", pubAllMatch)

	localReport := (*LocalBM25Report)(nil)
	if strings.TrimSpace(cfg.BaselinePython) != "" {
		localReport = runLocalBaselineBM25(ctx, cfg)
	}

	harnessSHA, err := ProcessSHA256()
	if err != nil {
		return nil, "", "", fmt.Errorf("recall-eval: hash harness binary: %w", err)
	}
	brokenSHA := ""
	if strings.TrimSpace(cfg.BrokenBinary) != "" {
		sha, _, err := FileSHA256(cfg.BrokenBinary)
		if err != nil {
			return nil, "", "", fmt.Errorf("recall-eval: hash broken binary: %w", err)
		}
		brokenSHA = sha
	}

	report := &Phase1Report{
		SchemaVersion:         1,
		Kind:                  cfg.Kind,
		GeneratedAt:           time.Now().UTC().Format(time.RFC3339),
		Branch:                cfg.Branch,
		BaseCommit:            cfg.BaseCommit,
		EngineCommit:          cfg.EngineCommit,
		HarnessBinarySHA256:   harnessSHA,
		BrokenBinarySHA256:    brokenSHA,
		BrokenCommit:          cfg.BrokenCommit,
		BrokenPatchNote:       cfg.BrokenPatchNote,
		CostUSD:               0,
		Pins:                  pinReport,
		PublishedBM25:         pubResults,
		PublishedBM25AllMatch: pubAllMatch,
		LocalBM25:             localReport,
		Mapping:               MappingRulesV1,
	}

	blockedB := make(map[string]bool, len(cfg.BlockedBSets))
	for _, name := range cfg.BlockedBSets {
		blockedB[strings.TrimSpace(name)] = true
	}
	systems := []string{SystemB, SystemBroken}
	for _, system := range systems {
		for _, set := range cfg.Sets {
			if system == SystemB && blockedB[set.Name] {
				msgCount := 0
				if cfg.Pins != nil {
					msgCount = cfg.Pins.ExtractedCounts[set.Name].Messages
				}
				report.BlockedSets = append(report.BlockedSets, BlockedSet{
					Set:      set.Name,
					Systems:  []string{SystemB, SystemC},
					Status:   "blocked",
					Messages: msgCount,
					Reason:   cfg.BlockedReason,
					Evidence: cfg.BlockedEvidence,
				})
				cfg.logf("system %s set %s: blocked for B/C (skipped; broken build still runs)", system, set.Name)
				continue
			}
			questionsPath := cfg.Paths.QuestionsPath(set)
			sessionsPath := cfg.Paths.SessionsPath(set)
			questions, err := LoadQuestions(questionsPath)
			if err != nil {
				return nil, "", "", err
			}
			sessions, err := LoadSessions(sessionsPath)
			if err != nil {
				return nil, "", "", err
			}
			listed := make(map[string]bool, len(sessions))
			for _, s := range sessions {
				listed[s.SessionID] = true
			}
			messagesPath := cfg.Paths.ExtractedPath(set)
			messages, _, err := LoadExtractedMessages(messagesPath, set.Name, cfg.Pins)
			if err != nil {
				return nil, "", "", err
			}
			cfg.logf("system %s set %s: %d questions, %d messages, %d repeats", system, set.Name, len(questions), len(messages), cfg.Repeats)
			for repeat := 1; repeat <= cfg.Repeats; repeat++ {
				hitsPath := filepath.Join(cfg.HitsDir, system, set.Name, fmt.Sprintf("r%d.jsonl", repeat))
				workDir := filepath.Join(cfg.WorkDir, system, set.Name, fmt.Sprintf("r%d", repeat))
				var result *SystemRunResult
				if cached, ok := loadRunCheckpoint(workDir, system, set.Name, repeat); ok {
					result = cached
					cfg.logf("system %s set %s repeat %d: resumed from checkpoint %s", system, set.Name, repeat, filepath.Join(workDir, "result.json"))
				} else {
					if system == SystemBroken && strings.TrimSpace(cfg.BrokenBinary) != "" {
						result, err = runBrokenSubprocess(ctx, cfg, set, repeat, questionsPath, messagesPath, hitsPath, workDir)
					} else {
						result, err = RunSystem(ctx, SystemRunConfig{
							System:    system,
							Hybrid:    false,
							Set:       set,
							Questions: questions,
							Messages:  messages,
							Repeat:    repeat,
							WorkDir:   workDir,
							HitsPath:  hitsPath,
							Logf:      cfg.Logf,
						})
					}
					if err != nil {
						return nil, "", "", err
					}
					if err := scoreAndValidate(ctx, cfg.Python, cfg.ScorePy, questionsPath, questions, listed, result); err != nil {
						return nil, "", "", err
					}
					if err := saveRunCheckpoint(workDir, result); err != nil {
						return nil, "", "", err
					}
				}
				report.Runs = append(report.Runs, *result)
				if result.Score != nil {
					cfg.logf("  system %s set %s repeat %d: found@8=%d MRR=%.3f ingest %.1fs (%.1f msg/s)",
						system, set.Name, repeat, result.Score.Found8, result.Score.MRR, result.IngestSeconds, result.IngestPerSecond)
				} else {
					cfg.logf("  system %s set %s repeat %d: score.py failed: %s", system, set.Name, repeat, result.ScorePyError)
				}
			}
		}
	}

	report.Determinism, err = buildDeterminism(report.Runs)
	if err != nil {
		return nil, "", "", err
	}
	report.Notes = append(phase1Notes(cfg, report), cfg.ExtraNotes...)
	jsonPath := filepath.Join(cfg.OutDir, cfg.Name+".json")
	mdPath := filepath.Join(cfg.OutDir, cfg.Name+".md")
	if err := WritePhase1Report(report, jsonPath, mdPath, cfg.Force); err != nil {
		return nil, "", "", err
	}
	return report, jsonPath, mdPath, nil
}

// runBrokenSubprocess runs the broken (retrieval-off) harness binary for one
// set/repeat and reads its result JSON.
func runBrokenSubprocess(ctx context.Context, cfg Phase1Config, set SetSpec, repeat int, questionsPath, messagesPath, hitsPath, workDir string) (*SystemRunResult, error) {
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return nil, fmt.Errorf("recall-eval: create broken work dir: %w", err)
	}
	resultPath := filepath.Join(workDir, "result.json")
	args := []string{
		"run",
		"--system", SystemBroken,
		"--set", set.Name,
		"--repeat", strconv.Itoa(repeat),
		"--questions", questionsPath,
		"--messages", messagesPath,
		"--hits", hitsPath,
		"--work-dir", workDir,
		"--result-json", resultPath,
	}
	cmd := exec.CommandContext(ctx, cfg.BrokenBinary, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("recall-eval: broken binary failed for %s r%d: %v: %s", set.Name, repeat, err, strings.TrimSpace(stderr.String()))
	}
	data, err := os.ReadFile(resultPath)
	if err != nil {
		return nil, fmt.Errorf("recall-eval: read broken result: %w", err)
	}
	var result SystemRunResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("recall-eval: parse broken result: %w", err)
	}
	return &result, nil
}

func saveRunCheckpoint(workDir string, result *SystemRunResult) error {
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return fmt.Errorf("recall-eval: create checkpoint dir: %w", err)
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return fmt.Errorf("recall-eval: marshal run checkpoint: %w", err)
	}
	path := filepath.Join(workDir, "result.json")
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("recall-eval: write run checkpoint %s: %w", path, err)
	}
	return nil
}

func loadRunCheckpoint(workDir, system, set string, repeat int) (*SystemRunResult, bool) {
	path := filepath.Join(workDir, "result.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var result SystemRunResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, false
	}
	if result.System != system || result.Set != set || result.Repeat != repeat || result.Score == nil || !result.ScorePyOK {
		return nil, false
	}
	sha, _, err := FileSHA256(result.HitsPath)
	if err != nil || sha != result.HitsSHA256 {
		return nil, false
	}
	return &result, true
}

// scoreAndValidate runs score.py on the hits file, computes the independent Go
// metrics and cross-checks both.
func scoreAndValidate(ctx context.Context, python, scorePy, questionsPath string, questions []Question, listedSessions map[string]bool, result *SystemRunResult) error {
	out, err := RunScorePy(ctx, python, scorePy, questionsPath, result.HitsPath)
	if err != nil {
		result.ScorePyOK = false
		result.ScorePyError = err.Error()
	} else {
		result.Score = &out.Metrics
		result.ScorePyOK = true
		textPath := result.HitsPath + ".score.txt"
		if werr := os.WriteFile(textPath, []byte(out.Stdout), 0o644); werr == nil {
			result.ScorePyTextPath = textPath
		}
	}
	hits, err := LoadHits(result.HitsPath)
	if err != nil {
		return err
	}
	goScore, err := ComputeMetrics(questions, hits, listedSessions)
	if err != nil {
		return fmt.Errorf("recall-eval: validate hits %s: %w", result.HitsPath, err)
	}
	result.GoScore = goScore
	if result.Score != nil {
		if err := CheckScoreMatch(*result.Score, goScore); err != nil {
			result.ScorePyOK = false
			result.ScorePyError = err.Error()
		}
	}
	return nil
}

func buildDeterminism(runs []SystemRunResult) ([]DeterminismResult, error) {
	type key struct{ system, set string }
	groups := map[key][]SystemRunResult{}
	order := []key{}
	for _, r := range runs {
		k := key{r.System, r.Set}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	out := make([]DeterminismResult, 0, len(order))
	for _, k := range order {
		grp := groups[k]
		d := DeterminismResult{System: k.system, Set: k.set, Repeats: len(grp), HitsEqual: true}
		var baseHits []HitLine
		minFound, maxFound := 0, 0
		minMRR, maxMRR := 0.0, 0.0
		minHit1, maxHit1 := 0, 0
		minHit5, maxHit5 := 0, 0
		for i, r := range grp {
			hits, err := LoadHits(r.HitsPath)
			if err != nil {
				return nil, err
			}
			if i == 0 {
				baseHits = hits
			} else if !HitsEqual(baseHits, hits) {
				d.HitsEqual = false
			}
			hit1, hit5, found8, mrr := 0, 0, 0, 0.0
			if r.Score != nil {
				hit1, hit5, found8, mrr = r.Score.Hit1, r.Score.Hit5, r.Score.Found8, r.Score.MRR
			}
			if i == 0 {
				minFound, maxFound = found8, found8
				minMRR, maxMRR = mrr, mrr
				minHit1, maxHit1 = hit1, hit1
				minHit5, maxHit5 = hit5, hit5
			} else {
				if found8 < minFound {
					minFound = found8
				}
				if found8 > maxFound {
					maxFound = found8
				}
				if mrr < minMRR {
					minMRR = mrr
				}
				if mrr > maxMRR {
					maxMRR = mrr
				}
				if hit1 < minHit1 {
					minHit1 = hit1
				}
				if hit1 > maxHit1 {
					maxHit1 = hit1
				}
				if hit5 < minHit5 {
					minHit5 = hit5
				}
				if hit5 > maxHit5 {
					maxHit5 = hit5
				}
			}
		}
		d.Found8Range = maxFound - minFound
		d.MRRRange = maxMRR - minMRR
		d.Hit1Range = maxHit1 - minHit1
		d.Hit5Range = maxHit5 - minHit5
		if grp[0].Questions > 0 {
			d.NoiseFloorFound8 = float64(d.Found8Range) / float64(grp[0].Questions)
		}
		d.NoiseFloorMRR = d.MRRRange
		out = append(out, d)
	}
	return out, nil
}

// runLocalBaselineBM25 attempts to run the dataset's baseline.py BM25 locally
// (with --rerankers empty) over local sets and compares with the published row.
func runLocalBaselineBM25(ctx context.Context, cfg Phase1Config) *LocalBM25Report {
	report := &LocalBM25Report{Attempted: true, Status: "unavailable"}
	sets := cfg.LocalBaselineSets
	if len(sets) == 0 {
		for _, s := range cfg.Sets {
			if s.Deciding {
				sets = append(sets, s)
			}
		}
	}
	for _, s := range sets {
		report.Sets = append(report.Sets, s.Name)
	}
	materialized, err := MaterializeDataset(cfg.Paths, cfg.Pins)
	if err != nil {
		report.Note = err.Error()
		return report
	}
	outDir := cfg.LocalBaselineOut
	if strings.TrimSpace(outDir) == "" {
		outDir = filepath.Join(cfg.Paths.WorkDir, "local-baseline")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		report.Note = err.Error()
		return report
	}
	args := []string{filepath.Join(materialized, "baseline.py"), "--sets"}
	for _, s := range sets {
		args = append(args, s.Name)
	}
	args = append(args, "--rerankers", "--out", outDir)
	cmd := exec.CommandContext(ctx, cfg.BaselinePython, args...)
	cmd.Dir = materialized
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		report.Note = fmt.Sprintf("local baseline.py BM25 run failed: %v: %s", err, strings.TrimSpace(stderr.String()))
		return report
	}
	report.Status = "reproduced"
	allMatch := true
	for _, set := range sets {
		hitsPath := filepath.Join(outDir, set.Name, "bm25.jsonl")
		sha, _, err := FileSHA256(hitsPath)
		if err != nil {
			report.Status = "error"
			report.Note = fmt.Sprintf("local baseline hits missing for %s: %v", set.Name, err)
			return report
		}
		out, err := RunScorePy(ctx, cfg.Python, cfg.ScorePy, cfg.Paths.QuestionsPath(set), hitsPath)
		if err != nil {
			report.Status = "error"
			report.Note = err.Error()
			return report
		}
		expected := cfg.Pins.PublishedBM25[set.Name]
		match, mismatches := ComparePublished(out.Metrics, expected)
		if !match {
			allMatch = false
		}
		report.Results = append(report.Results, ReproduceResult{
			Set:        set.Name,
			HitsFile:   hitsPath,
			HitsSHA256: sha,
			Expected:   expected,
			Observed:   out.Metrics,
			Match:      match,
			Mismatches: mismatches,
		})
	}
	if allMatch {
		report.Note = "local baseline.py BM25 (--rerankers empty) scored with score.py matches the published BM25 table on the local sets"
	} else {
		report.Status = "mismatch"
		report.Note = "local baseline.py BM25 ran but some rows differ from the published table"
	}
	return report
}

func phase1Notes(cfg Phase1Config, report *Phase1Report) []string {
	first := "Phase 1 covers published BM25 reproduction, system B (lexical-only) and the broken retrieval-off build; system C hybrid is probed separately and not run in Phase 1."
	if report.Kind == "recall-eval-addendum" {
		first = "Addendum covers published BM25 reproduction, system B (lexical-only) and the broken retrieval-off control on the four sets previously blocked by Store.Search SQLite variable limit (engine bug item 128); system C is not run."
	}
	notes := []string{
		first,
		"Published BM25 reproduction re-scores the pinned published BM25 hits from huggingface/recall-eval-hits with the dataset's stdlib score.py and compares against the README table (hit@1/hit@5/found@8/MRR exact; reply p50 at the README's 0.1k precision).",
		"Latency is engine store.Search wall time per question (nearest-rank p50/p95), tag metadata mapping excluded; measurements ran on a shared host and are not latency-isolated.",
		"chars = sum of utf8 rune counts of the returned top-8 message texts (item content), no JSON wrappers; p50 matches score.py statistics.median, p95 is nearest-rank; tokens/query = chars/4.",
		"Broken build is a scratch copy with retrieval off (Search/SearchLexical return empty results); the patch is never committed and is recorded in docs/design/evals/auditions/recall-eval.md.",
	}
	if load, err := os.ReadFile("/proc/loadavg"); err == nil {
		notes = append(notes, "Host load average at report time: "+strings.TrimSpace(string(load))+".")
	}
	if report.LocalBM25 == nil {
		notes = append(notes, "Local baseline.py BM25 reproduction was not requested (--baseline-python empty); published-hits re-scoring is the recorded reproduction.")
	}
	if len(report.BlockedSets) > 0 {
		names := make([]string, 0, len(report.BlockedSets))
		for _, bs := range report.BlockedSets {
			names = append(names, bs.Set)
		}
		notes = append(notes, "Blocked B/C sets (recorded, not executed for B/C; broken build still ran): "+strings.Join(names, ", ")+". Engine bug evidence is in blocked_sets; this is not a benchmark verdict.")
	}
	return notes
}

// ProbeConfig controls the C-hybrid ingest budget probe.
type ProbeConfig struct {
	Paths          Paths
	Pins           *Pins
	ModelID        string
	ModelCacheDir  string
	WorkDir        string
	OutDir         string
	Name           string
	Force          bool
	Branch         string
	EngineCommit   string
	SetName        string
	ProbeMessages  int
	CapMinutes     float64
	MaxWallMinutes float64
	Logf           func(format string, args ...any)
}

func (c *ProbeConfig) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
	}
}

// ProbeSampleMethod is the fixed deterministic sampling method used by the
// ingest probe: uniformly spaced indices over the set's non-empty messages.
const ProbeSampleMethod = "deterministic uniform stride over the set's non-empty extracted messages in session-list/message-index order: index_i = floor(i*N/k), i=0..k-1"

// sampleMessagesUniform returns k records spaced uniformly across messages.
func sampleMessagesUniform(messages []MessageRecord, k int) []MessageRecord {
	if k <= 0 || k >= len(messages) {
		return append([]MessageRecord(nil), messages...)
	}
	out := make([]MessageRecord, 0, k)
	for i := 0; i < k; i++ {
		idx := int(int64(i) * int64(len(messages)) / int64(k))
		out = append(out, messages[idx])
	}
	return out
}

// RunProbe measures the C-hybrid ingest throughput on a fixed uniform sample
// of ProbeMessages messages of cfg.SetName and projects the full-set ingest.
func RunProbe(ctx context.Context, cfg ProbeConfig) (*ProbeReport, string, string, error) {
	if cfg.ProbeMessages <= 0 {
		cfg.ProbeMessages = 200
	}
	if cfg.CapMinutes <= 0 {
		cfg.CapMinutes = 45
	}
	if strings.TrimSpace(cfg.ModelID) == "" {
		cfg.ModelID = modelregistry.Default().ID
	}
	if strings.TrimSpace(cfg.Name) == "" {
		cfg.Name = "recall-eval-probe"
	}
	if strings.TrimSpace(cfg.SetName) == "" {
		cfg.SetName = "funes-memory"
	}
	if cfg.Pins == nil {
		pins, err := LoadPins()
		if err != nil {
			return nil, "", "", err
		}
		cfg.Pins = pins
	}
	if strings.TrimSpace(cfg.WorkDir) == "" {
		cfg.WorkDir = filepath.Join(cfg.Paths.WorkDir, "probe")
	}
	pinReport, err := VerifyPins(cfg.Paths, cfg.Pins)
	if err != nil {
		return nil, "", "", err
	}
	set, ok := SetByName(cfg.SetName)
	if !ok {
		return nil, "", "", fmt.Errorf("recall-eval: unknown probe set %q", cfg.SetName)
	}
	messages, _, err := LoadExtractedMessages(cfg.Paths.ExtractedPath(set), set.Name, cfg.Pins)
	if err != nil {
		return nil, "", "", err
	}
	if len(messages) == 0 {
		return nil, "", "", fmt.Errorf("recall-eval: %s has no messages", set.Name)
	}
	probeN := cfg.ProbeMessages
	if probeN > len(messages) {
		probeN = len(messages)
	}
	sample := sampleMessagesUniform(messages, probeN)

	cacheDir := strings.TrimSpace(cfg.ModelCacheDir)
	if cacheDir == "" {
		var err error
		cacheDir, err = infraembeddings.DefaultModelCacheDir()
		if err != nil {
			return nil, "", "", err
		}
	}
	loadStart := time.Now()
	embedder, err := infraembeddings.NewHugotEmbedder(ctx, infraembeddings.HugotConfig{Model: cfg.ModelID, CacheDir: cacheDir})
	if err != nil {
		return nil, "", "", fmt.Errorf("recall-eval: load embedder: %w", err)
	}
	defer embedder.Close()
	modelLoadSeconds := time.Since(loadStart).Seconds()
	modelInfo := ModelInfo{ID: embedder.Model(), Dim: embedder.Dim(), ONNXFile: embedder.ModelFile()}
	onnxPath := filepath.Join(cacheDir, strings.ReplaceAll(embedder.Model(), "/", "_"), filepath.FromSlash(embedder.ModelFile()))
	if sha, size, err := FileSHA256(onnxPath); err == nil {
		modelInfo.ONNXSHA256 = sha
		modelInfo.ONNXBytes = size
	}

	setupStart := time.Now()
	if err := os.MkdirAll(cfg.WorkDir, 0o755); err != nil {
		return nil, "", "", fmt.Errorf("recall-eval: create probe work dir: %w", err)
	}
	tmpDir, err := os.MkdirTemp(cfg.WorkDir, "probe-")
	if err != nil {
		return nil, "", "", fmt.Errorf("recall-eval: create probe temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	dbPath := filepath.Join(tmpDir, "probe.db")
	db, err := openScratchDB(ctx, dbPath)
	if err != nil {
		return nil, "", "", fmt.Errorf("recall-eval: open probe db: %w", err)
	}
	defer db.Close()
	store := sqlite.NewStore(db, sqlite.WithEmbedder(embedder))
	bankID, err := store.EnsureBank(ctx, "recall-eval-probe")
	if err != nil {
		return nil, "", "", fmt.Errorf("recall-eval: ensure probe bank: %w", err)
	}
	bankCfg := banks.DefaultConfig()
	bankCfg.ApplyDefaults()
	bankCfg.Embedding = &banks.EmbeddingConfig{Model: embedder.Model(), Dim: embedder.Dim()}
	if err := store.UpdateBankConfig(ctx, bankID, bankCfg); err != nil {
		return nil, "", "", fmt.Errorf("recall-eval: configure probe bank: %w", err)
	}
	setupSeconds := time.Since(setupStart).Seconds()

	maxWallSeconds := 0.0
	ingestCtx := ctx
	if cfg.MaxWallMinutes > 0 {
		maxWallSeconds = cfg.MaxWallMinutes * 60
		var cancel context.CancelFunc
		ingestCtx, cancel = context.WithTimeout(ctx, time.Duration(maxWallSeconds*float64(time.Second)))
		defer cancel()
	}
	ingestStart := time.Now()
	latenciesMs, err := ingestMessagesTimed(ingestCtx, store, bankID, set.Name, sample, time.Duration(maxWallSeconds*float64(time.Second)), cfg.logf)
	if err != nil {
		return nil, "", "", err
	}
	ingestSeconds := time.Since(ingestStart).Seconds()
	if ingestSeconds <= 0 {
		ingestSeconds = 1e-9
	}
	completed := len(latenciesMs)
	completedAll := completed == len(sample)
	msgPerSec := 0.0
	if completed > 0 {
		msgPerSec = float64(completed) / ingestSeconds
	}
	projectedSeconds := 0.0
	if msgPerSec > 0 {
		projectedSeconds = float64(len(messages)) / msgPerSec
	}
	projectedMinutes := projectedSeconds / 60
	sharegptMessages := 6738
	if want, ok := cfg.Pins.ExtractedCounts["sharegpt-en"]; ok && want.Messages > 0 {
		sharegptMessages = want.Messages
	}
	funesMessages := 38703
	if want, ok := cfg.Pins.ExtractedCounts["funes-memory"]; ok && want.Messages > 0 {
		funesMessages = want.Messages
	}
	sharegptSeconds := 0.0
	funesSeconds := 0.0
	if msgPerSec > 0 {
		sharegptSeconds = float64(sharegptMessages) / msgPerSec
		funesSeconds = float64(funesMessages) / msgPerSec
	}
	// Per-message latency stats use nearest-rank percentiles; worst case is
	// the slowest successful Remember with its message size.
	var latStats PerMessageLatencyStats
	if completed > 0 {
		sorted := append([]float64(nil), latenciesMs...)
		sort.Float64s(sorted)
		latStats.MeanMs = meanFloat(latenciesMs)
		latStats.P50Ms = nearestRank(sorted, 50)
		latStats.P95Ms = nearestRank(sorted, 95)
		worstIdx := 0
		for i, v := range latenciesMs {
			if v > latenciesMs[worstIdx] {
				worstIdx = i
			}
		}
		latStats.WorstMs = latenciesMs[worstIdx]
		latStats.WorstSample = worstIdx
		if worstIdx < len(sample) {
			latStats.WorstChars = utf8.RuneCountInString(sample[worstIdx].Text)
		}
	}

	harnessSHA, err := ProcessSHA256()
	if err != nil {
		return nil, "", "", err
	}
	report := &ProbeReport{
		SchemaVersion:           1,
		Kind:                    "recall-eval-probe",
		GeneratedAt:             time.Now().UTC().Format(time.RFC3339),
		Branch:                  cfg.Branch,
		EngineCommit:            cfg.EngineCommit,
		HarnessBinarySHA256:     harnessSHA,
		System:                  SystemC,
		Model:                   modelInfo,
		Set:                     set.Name,
		SamplingMethod:          ProbeSampleMethod,
		ProbeMessages:           probeN,
		TotalSetMessages:        len(messages),
		ModelLoadSeconds:        modelLoadSeconds,
		SetupSeconds:            setupSeconds,
		IngestSeconds:           ingestSeconds,
		IngestPerSecond:         msgPerSec,
		CompletedMessages:       completed,
		Completed:               completedAll,
		MaxWallSeconds:          maxWallSeconds,
		MessageLatency:          latStats,
		ProjectedFullSetSeconds: projectedSeconds,
		ProjectedFullSetMinutes: projectedMinutes,
		CapMinutesPerRepeat:     cfg.CapMinutes,
		ExceedsCap:              completed == 0 || projectedMinutes > cfg.CapMinutes,
		ProjectedSharegptEnSec:  sharegptSeconds,
		ProjectedSharegptEnMin:  sharegptSeconds / 60,
		ProjectedFunesMemSec:    funesSeconds,
		ProjectedFunesMemMin:    funesSeconds / 60,
		PeakRSSBytes:            readVmHWM(),
		DBSizeBytes:             dbSizeBytes(dbPath),
		Pins:                    pinReport,
		Mapping:                 MappingRulesV1,
		Notes: []string{
			"Probe samples " + fmt.Sprintf("%d", probeN) + " messages of " + set.Name + " with a fixed deterministic method: " + ProbeSampleMethod + ".",
			"Each sampled message is ingested through the exact adapter ingest path: one store.Remember per message on a fresh hybrid bank with granite fp32, per-record embedding; per-message latency is Remember wall time in ms (nearest-rank p50/p95).",
			"Projection = total non-empty messages of the set / observed msg/s (completed messages / ingest seconds); cap is 45 minutes per repeat per set (<=90 min/set for 2 repeats).",
			"Scratch SQLite DB uses the engine Open pragmas plus synchronous=OFF (scratch durability disabled; retrieval behavior unchanged).",
			"Measured on a shared host; CPU contention from other jobs affects msg/s.",
		},
	}
	if !completedAll {
		report.Notes = append(report.Notes, fmt.Sprintf("Probe wall cap hit: completed %d/%d sampled messages in %.2f s (max wall %.2f s); projection is an observed lower bound.", completed, len(sample), ingestSeconds, maxWallSeconds))
	}
	if load, err := os.ReadFile("/proc/loadavg"); err == nil {
		report.Notes = append(report.Notes, "Host load average at probe time: "+strings.TrimSpace(string(load))+".")
	}
	jsonPath := filepath.Join(cfg.OutDir, cfg.Name+".json")
	mdPath := filepath.Join(cfg.OutDir, cfg.Name+".md")
	if err := WriteProbeReport(report, jsonPath, mdPath, cfg.Force); err != nil {
		return nil, "", "", err
	}
	return report, jsonPath, mdPath, nil
}
