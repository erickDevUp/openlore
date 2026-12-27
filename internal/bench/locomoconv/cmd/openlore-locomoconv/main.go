package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"openlore/internal/bench/locomoconv"
)

const (
	defaultOpenLore   = "openlore"
	defaultReportsDir = "internal/bench/locomoconv/reports"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	for _, arg := range args {
		if isHelpFlag(arg) {
			printUsage(stdout)
			return 0
		}
	}
	fs := flag.NewFlagSet("openlore-locomoconv", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printUsage(fs.Output()) }

	openlorePath := defaultOpenLore
	datasetPath := ""
	multimemPath := ""
	tokenizerPath := ""
	outJSON := ""
	outMD := ""
	runID := ""
	workDir := ""
	modelID := ""
	modelFile := ""
	systemName := ""
	systemNote := ""
	lexicalOnly := false
	repeats := 2
	fs.StringVar(&openlorePath, "openlore", openlorePath, "openlore binary path or PATH name")
	fs.StringVar(&datasetPath, "dataset", datasetPath, "locomo10_dialog.json path (required; sha256 verified)")
	fs.StringVar(&multimemPath, "multimem", multimemPath, "locomo10_multimem_full.json path (required; sha256 verified)")
	fs.StringVar(&tokenizerPath, "tokenizer", tokenizerPath, "Qwen3-0.6B tokenizer.json path outside the repo (required)")
	fs.StringVar(&outJSON, "out-json", outJSON, "JSON report path (default <reports-dir>/<run-id>.json)")
	fs.StringVar(&outMD, "out-md", outMD, "Markdown report path (default <reports-dir>/<run-id>.md)")
	fs.StringVar(&runID, "run-id", runID, "immutable report run-id <suite>@<version>-<YYYYMMDDThhmmZ>-<sha7> (required)")
	fs.StringVar(&workDir, "work-dir", workDir, "base dir for per-conversation temp DBs (default OS temp dir)")
	fs.StringVar(&modelID, "model", modelID, "registered embedding model id (default fresh-bank model)")
	fs.StringVar(&modelFile, "model-file", modelFile, "force one of the model descriptor's ONNX candidates")
	fs.BoolVar(&lexicalOnly, "lexical-only", lexicalOnly, "clear each fresh bank's embedding config before ingest/search")
	fs.StringVar(&systemName, "system", systemName, "system label recorded in report metadata (default derived)")
	fs.StringVar(&systemNote, "system-note", systemNote, "free-form retrieval note recorded in report metadata")
	fs.IntVar(&repeats, "repeats", repeats, "number of repeats (same commit and dataset)")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "openlore-locomoconv: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(datasetPath) == "" {
		fmt.Fprintln(stderr, "openlore-locomoconv: --dataset is required")
		return 2
	}
	if strings.TrimSpace(multimemPath) == "" {
		fmt.Fprintln(stderr, "openlore-locomoconv: --multimem is required")
		return 2
	}
	if strings.TrimSpace(tokenizerPath) == "" {
		fmt.Fprintln(stderr, "openlore-locomoconv: --tokenizer is required")
		return 2
	}
	if strings.TrimSpace(runID) == "" {
		fmt.Fprintln(stderr, "openlore-locomoconv: --run-id is required")
		return 2
	}
	if err := locomoconv.ValidateRunID(runID); err != nil {
		fmt.Fprintf(stderr, "openlore-locomoconv: %v\n", err)
		return 2
	}
	if strings.TrimSpace(outJSON) == "" {
		outJSON = filepath.Join(defaultReportsDir, runID+".json")
	}
	if strings.TrimSpace(outMD) == "" {
		outMD = filepath.Join(defaultReportsDir, runID+".md")
	}
	if err := locomoconv.EnsureReportPathsNew(outJSON, outMD); err != nil {
		fmt.Fprintf(stderr, "openlore-locomoconv: %v\n", err)
		return 1
	}
	if repeats < 1 {
		fmt.Fprintln(stderr, "openlore-locomoconv: --repeats must be >= 1")
		return 2
	}

	report, err := locomoconv.Run(locomoconv.Config{
		OpenLoreBinary: openlorePath,
		DialogPath:     datasetPath,
		MultimemPath:   multimemPath,
		WorkDir:        workDir,
		TokenizerPath:  tokenizerPath,
		Model:          modelID,
		ModelFile:      modelFile,
		LexicalOnly:    lexicalOnly,
		SystemName:     systemName,
		SystemNote:     systemNote,
		Repeats:        repeats,
		RunID:          runID,
	})
	if err != nil {
		fmt.Fprintf(stderr, "openlore-locomoconv: %v\n", err)
		return 1
	}
	if err := locomoconv.WriteReports(report, outJSON, outMD); err != nil {
		fmt.Fprintf(stderr, "openlore-locomoconv: %v\n", err)
		return 1
	}
	counts := report.Metadata.Counts
	fmt.Fprintf(stdout, "openlore-locomoconv: system=%s repeats=%d conversations=%d turns=%d queries=%d scored=%d excluded=%d unresolved_tokens=%d overall R@10=%.4f MRR=%.4f\n",
		report.Metadata.System, report.Summary.Repeats, counts.Conversations, counts.TurnsIngested,
		counts.QueriesTotal, counts.QueriesScored, counts.QueriesExcluded, counts.UnresolvedEvidenceTokens,
		report.Summary.Overall.RecallAt10.Mean, report.Summary.Overall.MRR.Mean)
	return 0
}

func isHelpFlag(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "-help"
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `Usage: openlore-locomoconv [flags]

Retrieval-only LoCoMo-Conv audition harness (MiuLab/LoCoMo-Conv): drives an
openlore binary as an MCP stdio black box over fresh per-conversation temp
SQLite DBs and reports Recall@k, MRR, nDCG@10 and complete-evidence
five/short/long per style plus latency, ingest t/s, RSS and disk usage.

Flags:
  --openlore <path>     openlore binary path or PATH name (default `+defaultOpenLore+`)
  --dataset <path>      locomo10_dialog.json path (required; pinned sha256 verified)
  --multimem <path>     locomo10_multimem_full.json path (required; pinned sha256 verified)
  --tokenizer <path>    Qwen3-0.6B tokenizer.json path (required)
  --run-id <id>         immutable run-id '<suite>@<version>-<YYYYMMDDThhmmZ>-<sha7>' (required)
  --out-json <path>     JSON report path (default `+defaultReportsDir+`/<run-id>.json)
  --out-md <path>       Markdown report path (default `+defaultReportsDir+`/<run-id>.md)
  --work-dir <dir>      base dir for per-conversation temp DBs
  --model <id>          registered embedding model id
  --model-file <path>   force one of the descriptor's ONNX candidates
  --lexical-only        clear each fresh bank's embedding config (no embedder)
  --system <label>      system label recorded in metadata
  --system-note <text>  retrieval note recorded in metadata
  --repeats <n>         repeats per system (default 2)
  -h, --help            show this help
`)
}
