// Command precisionmembench runs the OpenLore PrecisionMemBench
// retrieval-only audition.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"openlore/internal/bench/precisionmembench"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		usage(stdout)
		return 0
	case "run":
		return runSingle(args[1:], stdout, stderr)
	case "audition":
		return runAudition(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "precisionmembench: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: precisionmembench <command> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  run       Run one system (main-hybrid, lexical-only, or broken-scope-off) with repeats")
	fmt.Fprintln(w, "  audition  Run main hybrid + lexical-only + broken-scope-off and write the audition summary")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'precisionmembench run -h' or 'precisionmembench audition -h' for flags.")
}

func runSingle(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("precisionmembench run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: precisionmembench run --dataset-dir <dir> --out-json <path> --out-md <path> [flags]")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Runs one OpenLore system against the pinned PrecisionMemBench fixtures.")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Flags:")
		fmt.Fprintln(fs.Output(), "  --dataset-dir <dir>      Directory with beliefs.seed.json, retrieval.cases.json, session-retrieval.cases.json (required)")
		fmt.Fprintln(fs.Output(), "  --openlore <path>        openlore binary (default \"openlore\")")
		fmt.Fprintln(fs.Output(), "  --system <label>         system label (default main-hybrid or lexical-only)")
		fmt.Fprintln(fs.Output(), "  --lexical-only           clear fresh bank embedding config (no embedding model loaded)")
		fmt.Fprintln(fs.Output(), "  --repeats <n>            independent fresh-DB repeats (default 2)")
		fmt.Fprintln(fs.Output(), "  --work-dir <dir>         base directory for temp DB dirs (default OS temp)")
		fmt.Fprintln(fs.Output(), "  --engine-commit <sha>    engine git commit recorded in the report")
		fmt.Fprintln(fs.Output(), "  --mode-note <text>       override mode description")
		fmt.Fprintln(fs.Output(), "  --broken-patch-note <text> describe a temporary broken-build patch")
		fmt.Fprintln(fs.Output(), "  --out-json <path>        JSON report path (required)")
		fmt.Fprintln(fs.Output(), "  --out-md <path>          Markdown report path (required)")
	}
	var cfg precisionmembench.Config
	var system, modeNote, brokenNote, outJSON, outMD string
	var repeats int
	var lexicalOnly bool
	fs.StringVar(&cfg.DatasetDir, "dataset-dir", "", "dataset fixture directory")
	fs.StringVar(&cfg.OpenLoreBinary, "openlore", "openlore", "openlore binary")
	fs.StringVar(&system, "system", "", "system label")
	fs.BoolVar(&lexicalOnly, "lexical-only", false, "clear fresh bank embeddings")
	fs.IntVar(&repeats, "repeats", 2, "repeats")
	fs.StringVar(&cfg.WorkDir, "work-dir", "", "temp work dir base")
	fs.StringVar(&cfg.EngineCommit, "engine-commit", "", "engine commit")
	fs.StringVar(&modeNote, "mode-note", "", "mode note")
	fs.StringVar(&brokenNote, "broken-patch-note", "", "broken patch note")
	fs.StringVar(&outJSON, "out-json", "", "JSON report path")
	fs.StringVar(&outMD, "out-md", "", "Markdown report path")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "precisionmembench run: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(cfg.DatasetDir) == "" || strings.TrimSpace(outJSON) == "" || strings.TrimSpace(outMD) == "" {
		fmt.Fprintln(stderr, "precisionmembench run: --dataset-dir, --out-json and --out-md are required")
		return 2
	}
	cfg.Repeats = repeats
	cfg.LexicalOnly = lexicalOnly
	cfg.System = system
	cfg.ModeNote = modeNote
	cfg.BrokenPatchNote = brokenNote
	report, err := precisionmembench.Run(cfg)
	if err != nil {
		fmt.Fprintf(stderr, "precisionmembench run: %v\n", err)
		return 1
	}
	if err := precisionmembench.WriteReports(report, outJSON, outMD); err != nil {
		fmt.Fprintf(stderr, "precisionmembench run: %v\n", err)
		return 1
	}
	m := report.Aggregate.Metrics
	fmt.Fprintf(stdout, "precisionmembench run: system=%s repeats=%d mean_precision=%.4f mean_recall=%.4f pass_rate=%.4f noise_floor=%.4f max_runtime=%.2fs\n",
		report.Metadata.Engine.System, report.Metadata.Repeats,
		m["mean_precision"].Mean, m["mean_recall"].Mean, m["pass_rate"].Mean,
		report.Aggregate.NoiseFloor, report.Aggregate.MaxRuntimeSeconds)
	return 0
}

func runAudition(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("precisionmembench audition", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: precisionmembench audition --dataset-dir <dir> --openlore <path> --broken-openlore <path> --out-dir <dir> [flags]")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Runs main hybrid, lexical-only and broken-scope-off, and writes per-system plus combined reports.")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Flags:")
		fmt.Fprintln(fs.Output(), "  --dataset-dir <dir>        pinned fixture directory (required)")
		fmt.Fprintln(fs.Output(), "  --openlore <path>          main openlore binary (default \"openlore\")")
		fmt.Fprintln(fs.Output(), "  --broken-openlore <path>   broken-build openlore binary (required)")
		fmt.Fprintln(fs.Output(), "  --out-dir <dir>            output directory for immutable reports (required)")
		fmt.Fprintln(fs.Output(), "  --repeats <n>              independent fresh-DB repeats per system (default 2)")
		fmt.Fprintln(fs.Output(), "  --work-dir <dir>           base directory for temp DB dirs (default OS temp)")
		fmt.Fprintln(fs.Output(), "  --engine-commit <sha>      main engine git commit")
		fmt.Fprintln(fs.Output(), "  --broken-commit <sha>      scratch-copy commit recorded for the broken build (default engine commit)")
		fmt.Fprintln(fs.Output(), "  --broken-patch-note <text> broken-build patch summary")
		fmt.Fprintln(fs.Output(), "  --baseline-status <status> reproduced|not-reproducible|not-attempted (default not-attempted)")
		fmt.Fprintln(fs.Output(), "  --baseline-attempted <text> what published baseline reproduction was attempted")
		fmt.Fprintln(fs.Output(), "  --baseline-note <text>     why it was/was not reproduced")
	}
	var cfg precisionmembench.Config
	var brokenBinary, outDir, brokenCommit, brokenNote, baselineStatus, baselineAttempted, baselineNote string
	var repeats int
	fs.StringVar(&cfg.DatasetDir, "dataset-dir", "", "dataset fixture directory")
	fs.StringVar(&cfg.OpenLoreBinary, "openlore", "openlore", "main openlore binary")
	fs.StringVar(&brokenBinary, "broken-openlore", "", "broken-build openlore binary")
	fs.StringVar(&outDir, "out-dir", "", "output directory")
	fs.IntVar(&repeats, "repeats", 2, "repeats")
	fs.StringVar(&cfg.WorkDir, "work-dir", "", "temp work dir base")
	fs.StringVar(&cfg.EngineCommit, "engine-commit", "", "engine commit")
	fs.StringVar(&brokenCommit, "broken-commit", "", "broken build commit")
	fs.StringVar(&brokenNote, "broken-patch-note", "temporary scope-filter-off patch of a scratch copy: Search and SearchLexical ignore user/scope tag filters; never committed", "broken patch note")
	fs.StringVar(&baselineStatus, "baseline-status", "not-attempted", "published baseline reproduction status")
	fs.StringVar(&baselineAttempted, "baseline-attempted", "", "published baseline attempt")
	fs.StringVar(&baselineNote, "baseline-note", "", "published baseline note")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "precisionmembench audition: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(cfg.DatasetDir) == "" || strings.TrimSpace(brokenBinary) == "" || strings.TrimSpace(outDir) == "" {
		fmt.Fprintln(stderr, "precisionmembench audition: --dataset-dir, --broken-openlore and --out-dir are required")
		return 2
	}
	cfg.Repeats = repeats
	mainCfg := cfg
	mainCfg.System = precisionmembench.SystemMain
	mainCfg.LexicalOnly = false
	mainReport, err := precisionmembench.Run(mainCfg)
	if err != nil {
		fmt.Fprintf(stderr, "precisionmembench audition: main: %v\n", err)
		return 1
	}
	lexCfg := cfg
	lexCfg.System = precisionmembench.SystemLexical
	lexCfg.LexicalOnly = true
	lexReport, err := precisionmembench.Run(lexCfg)
	if err != nil {
		fmt.Fprintf(stderr, "precisionmembench audition: lexical: %v\n", err)
		return 1
	}
	brokenCfg := cfg
	brokenCfg.OpenLoreBinary = brokenBinary
	brokenCfg.System = precisionmembench.SystemBroken
	brokenCfg.LexicalOnly = false
	brokenCfg.BrokenPatchNote = brokenNote
	brokenCfg.EngineCommit = brokenCommit
	brokenReport, err := precisionmembench.Run(brokenCfg)
	if err != nil {
		fmt.Fprintf(stderr, "precisionmembench audition: broken: %v\n", err)
		return 1
	}
	baseline := precisionmembench.DefaultPublishedBaselineInfo()
	if strings.TrimSpace(baselineStatus) != "" {
		baseline.Status = baselineStatus
	}
	if strings.TrimSpace(baselineAttempted) != "" {
		baseline.Attempted = baselineAttempted
	}
	if strings.TrimSpace(baselineNote) != "" {
		baseline.Note = baselineNote
	}
	audition, err := precisionmembench.WriteAudition(outDir, mainReport, lexReport, brokenReport, baseline, cfg.EngineCommit, brokenCommit)
	if err != nil {
		fmt.Fprintf(stderr, "precisionmembench audition: %v\n", err)
		return 1
	}
	ev := audition.RuleEvaluation
	fmt.Fprintf(stdout, "precisionmembench audition: verdict=%s main_beats_lexical=%d/%d noise_floor=%.4f broken_gate=%t baseline_reproduced=%t max_runtime=%.2fs out=%s\n",
		ev.Verdict, ev.MainBeatsLexicalMetrics, len(precisionmembench.PrimaryMetrics), ev.NoiseFloor, ev.BrokenGatePassed, ev.BaselineReproduced, ev.MaxRuntimeSeconds, outDir)
	return 0
}
