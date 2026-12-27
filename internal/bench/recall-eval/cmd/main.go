package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	recalleval "openlore/internal/bench/recall-eval"
	featureembeddings "openlore/internal/features/embeddings"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/modelregistry"
)

const defaultExtractorScript = "internal/bench/recall-eval/tools/extract_parquet.py"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "-help", "help":
		printUsage(stdout)
		return 0
	case "verify":
		return runVerify(args[1:], stdout, stderr)
	case "extract":
		return runExtract(args[1:], stdout, stderr)
	case "run":
		return runOne(args[1:], stdout, stderr)
	case "phase1":
		return runPhase1(args[1:], stdout, stderr)
	case "probe":
		return runProbe(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "recall-eval: unknown subcommand %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `recall-eval: OpenLore audition adapter for huggingface/recall-eval

Usage:
  recall-eval verify  [paths]                        verify pinned dataset/published-hits files
  recall-eval extract [paths] [--python P] [--sets S,...]
                                                     extract parquet traces to cached message JSONL
  recall-eval run     [paths] --system B|C|broken --set S [--repeat N] ...
                                                     run one system on one set and emit score.py-format hits
  recall-eval phase1  [paths] [--repeats 2] [--broken-binary P] ...
                                                     Phase 1: published BM25 repro + B lexical + broken build
  recall-eval probe   [paths] [--set S] [--model ID] [--probe-messages 200] ...
                                                     C-hybrid ingest probe (fixed uniform sample, budget projection)

Paths default to $XDG_CACHE_HOME/openlore-bench/recall-eval (or ~/.cache/...).
`)
}

type pathsFlags struct {
	cacheDir         string
	repoDir          string
	parquetDir       string
	publishedHitsDir string
	extractedDir     string
	workDir          string
}

func (p *pathsFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&p.cacheDir, "cache-dir", "", "cache root (default $XDG_CACHE_HOME/openlore-bench/recall-eval)")
	fs.StringVar(&p.repoDir, "dataset-dir", "", "dataset repo clone (default <cache>/repo)")
	fs.StringVar(&p.parquetDir, "parquet-dir", "", "pinned parquet cache dir (default <cache>/parquet)")
	fs.StringVar(&p.publishedHitsDir, "published-hits-dir", "", "published hits dir (default <cache>/published-hits/<revision>)")
	fs.StringVar(&p.extractedDir, "extracted-dir", "", "extracted messages JSONL dir (default <cache>/extracted)")
	fs.StringVar(&p.workDir, "work-dir", "", "scratch work dir (default <cache>/work)")
}

func (p *pathsFlags) resolve() (recalleval.Paths, error) {
	paths, err := recalleval.DefaultPaths()
	if err != nil {
		return recalleval.Paths{}, err
	}
	if strings.TrimSpace(p.cacheDir) != "" {
		root := p.cacheDir
		paths = recalleval.Paths{
			CacheDir:         root,
			RepoDir:          filepath.Join(root, "repo"),
			ParquetDir:       filepath.Join(root, "parquet"),
			PublishedHitsDir: filepath.Join(root, "published-hits", "6b23ae37ecc075d8acb8c073"),
			ExtractedDir:     filepath.Join(root, "extracted"),
			WorkDir:          filepath.Join(root, "work"),
		}
	}
	if strings.TrimSpace(p.repoDir) != "" {
		paths.RepoDir = p.repoDir
	}
	if strings.TrimSpace(p.parquetDir) != "" {
		paths.ParquetDir = p.parquetDir
	}
	if strings.TrimSpace(p.publishedHitsDir) != "" {
		paths.PublishedHitsDir = p.publishedHitsDir
	}
	if strings.TrimSpace(p.extractedDir) != "" {
		paths.ExtractedDir = p.extractedDir
	}
	if strings.TrimSpace(p.workDir) != "" {
		paths.WorkDir = p.workDir
	}
	return paths, nil
}

func parseSets(raw string) ([]recalleval.SetSpec, error) {
	if strings.TrimSpace(raw) == "" {
		return append([]recalleval.SetSpec(nil), recalleval.Sets...), nil
	}
	var out []recalleval.SetSpec
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		set, ok := recalleval.SetByName(name)
		if !ok {
			return nil, fmt.Errorf("unknown set %q", name)
		}
		out = append(out, set)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no sets selected")
	}
	return out, nil
}

func runVerify(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("recall-eval verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var pf pathsFlags
	pf.register(fs)
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	paths, err := pf.resolve()
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval verify: %v\n", err)
		return 1
	}
	pins, err := recalleval.LoadPins()
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval verify: %v\n", err)
		return 1
	}
	report, err := recalleval.VerifyPins(paths, pins)
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval verify: %v\n", err)
		return 1
	}
	data, _ := json.MarshalIndent(report, "", "  ")
	fmt.Fprintln(stdout, string(data))
	return 0
}

func runExtract(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("recall-eval extract", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var pf pathsFlags
	pf.register(fs)
	python := "python3"
	script := defaultExtractorScript
	setsRaw := ""
	fs.StringVar(&python, "python", python, "python interpreter with pyarrow installed")
	fs.StringVar(&script, "script", script, "parquet extraction script path")
	fs.StringVar(&setsRaw, "sets", setsRaw, "comma-separated sets (default all)")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	paths, err := pf.resolve()
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval extract: %v\n", err)
		return 1
	}
	sets, err := parseSets(setsRaw)
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval extract: %v\n", err)
		return 2
	}
	out, err := recalleval.RunExtractor(context.Background(), python, script, paths, sets)
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval extract: %v\n", err)
		if out != "" {
			fmt.Fprint(stderr, out)
		}
		return 1
	}
	fmt.Fprint(stdout, out)
	return 0
}

func runOne(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("recall-eval run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var pf pathsFlags
	pf.register(fs)
	system := ""
	setName := ""
	repeat := 1
	questionsPath := ""
	messagesPath := ""
	hitsPath := ""
	resultJSON := ""
	modelID := modelregistry.Default().ID
	modelCache := os.Getenv("OPENLORE_MODEL_CACHE")
	keepDB := false
	fs.StringVar(&system, "system", system, "system: B (lexical), C (hybrid), broken (patched retrieval-off binary)")
	fs.StringVar(&setName, "set", setName, "set name")
	fs.IntVar(&repeat, "repeat", repeat, "repeat number")
	fs.StringVar(&questionsPath, "questions", questionsPath, "questions JSONL path override")
	fs.StringVar(&messagesPath, "messages", messagesPath, "extracted messages JSONL path override")
	fs.StringVar(&hitsPath, "hits", hitsPath, "output hits JSONL path")
	fs.StringVar(&resultJSON, "result-json", resultJSON, "optional path to write the SystemRunResult JSON")
	fs.StringVar(&modelID, "model", modelID, "embedding model id for C")
	fs.StringVar(&modelCache, "model-cache", modelCache, "embedding model cache dir for C")
	fs.BoolVar(&keepDB, "keep-db", keepDB, "keep the temp SQLite DB (debug)")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "recall-eval run: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	system = strings.TrimSpace(system)
	if system != recalleval.SystemB && system != recalleval.SystemC && system != recalleval.SystemBroken {
		fmt.Fprintf(stderr, "recall-eval run: --system must be B, C or broken\n")
		return 2
	}
	set, ok := recalleval.SetByName(strings.TrimSpace(setName))
	if !ok {
		fmt.Fprintf(stderr, "recall-eval run: unknown --set %q\n", setName)
		return 2
	}
	if strings.TrimSpace(hitsPath) == "" {
		fmt.Fprintf(stderr, "recall-eval run: --hits is required\n")
		return 2
	}
	paths, err := pf.resolve()
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval run: %v\n", err)
		return 1
	}
	if strings.TrimSpace(questionsPath) == "" {
		questionsPath = paths.QuestionsPath(set)
	}
	if strings.TrimSpace(messagesPath) == "" {
		messagesPath = paths.ExtractedPath(set)
	}
	pins, err := recalleval.LoadPins()
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval run: %v\n", err)
		return 1
	}
	questions, err := recalleval.LoadQuestions(questionsPath)
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval run: %v\n", err)
		return 1
	}
	messages, _, err := recalleval.LoadExtractedMessages(messagesPath, set.Name, pins)
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval run: %v\n", err)
		return 1
	}
	hybrid := system == recalleval.SystemC
	var embedder featureembeddings.Embedder
	if hybrid {
		loaded, err := infraembeddings.NewHugotEmbedder(context.Background(), infraembeddings.HugotConfig{Model: modelID, CacheDir: modelCache})
		if err != nil {
			fmt.Fprintf(stderr, "recall-eval run: load embedder: %v\n", err)
			return 1
		}
		defer loaded.Close()
		embedder = loaded
	}
	logf := func(format string, a ...any) {
		fmt.Fprintf(stderr, format+"\n", a...)
	}
	result, err := recalleval.RunSystem(context.Background(), recalleval.SystemRunConfig{
		System:    system,
		Hybrid:    hybrid,
		Embedder:  embedder,
		Set:       set,
		Questions: questions,
		Messages:  messages,
		Repeat:    repeat,
		WorkDir:   paths.WorkDir,
		HitsPath:  hitsPath,
		KeepDB:    keepDB,
		Logf:      logf,
	})
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval run: %v\n", err)
		return 1
	}
	if strings.TrimSpace(resultJSON) != "" {
		if err := os.MkdirAll(filepath.Dir(resultJSON), 0o755); err != nil {
			fmt.Fprintf(stderr, "recall-eval run: %v\n", err)
			return 1
		}
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "recall-eval run: %v\n", err)
			return 1
		}
		if err := os.WriteFile(resultJSON, append(data, '\n'), 0o644); err != nil {
			fmt.Fprintf(stderr, "recall-eval run: %v\n", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "recall-eval run: system %s set %s repeat %d: %d messages, %.2f msg/s, search p50/p95 %.2f/%.2f ms, hits %s\n",
		result.System, result.Set, result.Repeat, result.MessagesIngested, result.IngestPerSecond,
		result.LatencyP50Ms, result.LatencyP95Ms, result.HitsPath)
	return 0
}

func runPhase1(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("recall-eval phase1", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var pf pathsFlags
	pf.register(fs)
	repeats := 2
	setsRaw := ""
	python := "python3"
	scorePy := ""
	hitsDir := ""
	outDir := "internal/bench/recall-eval/reports"
	name := "recall-eval-phase1"
	kind := "recall-eval-phase1"
	var extraNotes []string
	force := false
	branch := ""
	baseCommit := ""
	engineCommit := ""
	brokenBinary := ""
	brokenCommit := ""
	brokenPatchNote := ""
	baselinePython := ""
	baselineSetsRaw := ""
	localBaselineOut := ""
	blockedBSetsRaw := ""
	blockedReason := ""
	blockedEvidence := ""
	fs.IntVar(&repeats, "repeats", repeats, "repeats per system/set")
	fs.StringVar(&setsRaw, "sets", setsRaw, "comma-separated sets (default all)")
	fs.StringVar(&python, "python", python, "python interpreter for score.py")
	fs.StringVar(&scorePy, "score-py", scorePy, "score.py path (default <dataset-dir>/score.py)")
	fs.StringVar(&hitsDir, "hits-dir", hitsDir, "directory for hits JSONL (default <work-dir>/hits/phase1)")
	fs.StringVar(&outDir, "out-dir", outDir, "report output directory")
	fs.StringVar(&name, "name", name, "report base name (without extension)")
	fs.StringVar(&kind, "kind", kind, "report kind recorded in JSON/Markdown (e.g. recall-eval-phase1, recall-eval-addendum)")
	fs.Func("note", "extra note appended to report notes (repeatable)", func(s string) error {
		extraNotes = append(extraNotes, s)
		return nil
	})
	fs.BoolVar(&force, "force", force, "overwrite existing report files")
	fs.StringVar(&branch, "branch", branch, "git branch recorded in report")
	fs.StringVar(&baseCommit, "base-commit", baseCommit, "base commit recorded in report")
	fs.StringVar(&engineCommit, "engine-commit", engineCommit, "engine commit recorded in report")
	fs.StringVar(&brokenBinary, "broken-binary", brokenBinary, "broken retrieval-off harness binary path")
	fs.StringVar(&brokenCommit, "broken-commit", brokenCommit, "broken build base commit")
	fs.StringVar(&brokenPatchNote, "broken-patch-note", brokenPatchNote, "broken build patch note")
	fs.StringVar(&baselinePython, "baseline-python", baselinePython, "python with pyarrow+huggingface_hub to run local baseline.py BM25 (empty skips)")
	fs.StringVar(&baselineSetsRaw, "baseline-sets", baselineSetsRaw, "comma-separated sets for local baseline.py BM25 (default deciding sets)")
	fs.StringVar(&localBaselineOut, "local-baseline-out", localBaselineOut, "output dir for local baseline.py BM25 hits")
	fs.StringVar(&blockedBSetsRaw, "blocked-b-sets", blockedBSetsRaw, "comma-separated sets whose B run is skipped and recorded blocked for B/C (broken build still runs)")
	fs.StringVar(&blockedReason, "blocked-reason", blockedReason, "reason recorded for blocked B/C sets")
	fs.StringVar(&blockedEvidence, "blocked-evidence", blockedEvidence, "evidence recorded for blocked B/C sets")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "recall-eval phase1: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	paths, err := pf.resolve()
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval phase1: %v\n", err)
		return 1
	}
	sets, err := parseSets(setsRaw)
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval phase1: %v\n", err)
		return 2
	}
	var baselineSets []recalleval.SetSpec
	if strings.TrimSpace(baselineSetsRaw) != "" {
		baselineSets, err = parseSets(baselineSetsRaw)
		if err != nil {
			fmt.Fprintf(stderr, "recall-eval phase1: %v\n", err)
			return 2
		}
	}
	var blockedBSets []string
	if strings.TrimSpace(blockedBSetsRaw) != "" {
		specs, err := parseSets(blockedBSetsRaw)
		if err != nil {
			fmt.Fprintf(stderr, "recall-eval phase1: --blocked-b-sets: %v\n", err)
			return 2
		}
		for _, s := range specs {
			blockedBSets = append(blockedBSets, s.Name)
		}
	}
	if strings.TrimSpace(hitsDir) == "" {
		hitsDir = filepath.Join(paths.WorkDir, "hits", "phase1")
	}
	if strings.TrimSpace(branch) == "" {
		branch = gitLine("rev-parse", "--abbrev-ref", "HEAD")
	}
	if strings.TrimSpace(engineCommit) == "" {
		engineCommit = gitLine("rev-parse", "HEAD")
	}
	if strings.TrimSpace(baseCommit) == "" {
		baseCommit = gitLine("rev-parse", "bf79f62")
	}
	logf := func(format string, a ...any) {
		fmt.Fprintf(stderr, format+"\n", a...)
	}
	cfg := recalleval.Phase1Config{
		Paths:             paths,
		Sets:              sets,
		Repeats:           repeats,
		Python:            python,
		ScorePy:           scorePy,
		HitsDir:           hitsDir,
		WorkDir:           filepath.Join(paths.WorkDir, "phase1"),
		OutDir:            outDir,
		Name:              name,
		Force:             force,
		Branch:            branch,
		BaseCommit:        baseCommit,
		EngineCommit:      engineCommit,
		BrokenBinary:      brokenBinary,
		BrokenCommit:      brokenCommit,
		BrokenPatchNote:   brokenPatchNote,
		BaselinePython:    baselinePython,
		LocalBaselineSets: baselineSets,
		LocalBaselineOut:  localBaselineOut,
		BlockedBSets:      blockedBSets,
		BlockedReason:     blockedReason,
		BlockedEvidence:   blockedEvidence,
		Kind:              kind,
		ExtraNotes:        extraNotes,
		Logf:              logf,
	}
	report, jsonPath, mdPath, err := recalleval.RunPhase1(context.Background(), cfg)
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval phase1: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "recall-eval phase1: reports %s and %s (published BM25 match=%v, runs=%d)\n",
		jsonPath, mdPath, report.PublishedBM25AllMatch, len(report.Runs))
	return 0
}

func runProbe(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("recall-eval probe", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var pf pathsFlags
	pf.register(fs)
	modelID := modelregistry.Default().ID
	modelCache := os.Getenv("OPENLORE_MODEL_CACHE")
	outDir := "internal/bench/recall-eval/reports"
	name := "recall-eval-probe"
	force := false
	branch := ""
	engineCommit := ""
	probeMessages := 200
	capMinutes := 45.0
	maxWallMinutes := 15.0
	setName := ""
	fs.StringVar(&modelID, "model", modelID, "embedding model id")
	fs.StringVar(&modelCache, "model-cache", modelCache, "embedding model cache dir")
	fs.StringVar(&outDir, "out-dir", outDir, "report output directory")
	fs.StringVar(&name, "name", name, "report base name (without extension)")
	fs.BoolVar(&force, "force", force, "overwrite existing report files")
	fs.StringVar(&branch, "branch", branch, "git branch recorded in report")
	fs.StringVar(&engineCommit, "engine-commit", engineCommit, "engine commit recorded in report")
	fs.StringVar(&setName, "set", "funes-memory", "set to probe")
	fs.IntVar(&probeMessages, "probe-messages", probeMessages, "number of sampled messages to ingest")
	fs.Float64Var(&capMinutes, "cap-minutes", capMinutes, "pre-registered ingest cap per repeat per set (minutes)")
	fs.Float64Var(&maxWallMinutes, "max-wall-minutes", maxWallMinutes, "wall cap for probe ingest (minutes; 0 disables)")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "recall-eval probe: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	paths, err := pf.resolve()
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval probe: %v\n", err)
		return 1
	}
	if strings.TrimSpace(branch) == "" {
		branch = gitLine("rev-parse", "--abbrev-ref", "HEAD")
	}
	if strings.TrimSpace(engineCommit) == "" {
		engineCommit = gitLine("rev-parse", "HEAD")
	}
	logf := func(format string, a ...any) {
		fmt.Fprintf(stderr, format+"\n", a...)
	}
	report, jsonPath, mdPath, err := recalleval.RunProbe(context.Background(), recalleval.ProbeConfig{
		Paths:          paths,
		ModelID:        modelID,
		ModelCacheDir:  modelCache,
		WorkDir:        filepath.Join(paths.WorkDir, "probe"),
		OutDir:         outDir,
		Name:           name,
		Force:          force,
		Branch:         branch,
		EngineCommit:   engineCommit,
		SetName:        setName,
		ProbeMessages:  probeMessages,
		CapMinutes:     capMinutes,
		MaxWallMinutes: maxWallMinutes,
		Logf:           logf,
	})
	if err != nil {
		fmt.Fprintf(stderr, "recall-eval probe: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "recall-eval probe: %.2f msg/s; projected %s %.2f min/repeat (cap %.0f min, exceeds=%v); reports %s and %s\n",
		report.IngestPerSecond, report.Set, report.ProjectedFullSetMinutes, report.CapMinutesPerRepeat, report.ExceedsCap, jsonPath, mdPath)
	return 0
}

func flagExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}

func gitLine(args ...string) string {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
