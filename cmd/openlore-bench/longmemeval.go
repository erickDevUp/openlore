package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"openlore/internal/bench/locomo"
	"openlore/internal/bench/longmemeval"
)

const (
	defaultOutJSONLongMemEval = "internal/bench/longmemeval/reports/longmemeval-retrieval.json"
	defaultOutMDLongMemEval   = "internal/bench/longmemeval/reports/longmemeval-retrieval.md"
)

func runLongMemEval(args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if isHelpFlag(arg) {
			printLongMemEvalUsage(stdout)
			return 0
		}
	}

	fs := flag.NewFlagSet("openlore-bench longmemeval", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printLongMemEvalUsage(fs.Output()) }

	openlorePath := defaultOpenLore
	datasetPath := ""
	outJSON := defaultOutJSONLongMemEval
	outMD := defaultOutMDLongMemEval
	workDir := ""
	tokenizerPath := ""
	engineLabel := ""
	engineCommit := ""
	lexicalOnly := false
	noNeighbors := false
	fs.StringVar(&openlorePath, "openlore", openlorePath, "openlore binary path or PATH name")
	fs.StringVar(&datasetPath, "dataset", datasetPath, "LongMemEval-S cleaned 30-question subset JSON path (required; sha256 verified)")
	fs.StringVar(&tokenizerPath, "tokenizer", tokenizerPath, "Qwen3-0.6B tokenizer.json path outside the repo (required)")
	fs.StringVar(&outJSON, "out-json", outJSON, "JSON report path")
	fs.StringVar(&outMD, "out-md", outMD, "Markdown report path")
	fs.StringVar(&workDir, "work-dir", workDir, "base dir for per-question temp DBs (default OS temp dir)")
	fs.StringVar(&engineLabel, "engine-label", engineLabel, "optional engine label recorded in the report (e.g. v2)")
	fs.StringVar(&engineCommit, "engine-commit", engineCommit, "optional engine git commit recorded in the report")
	fs.BoolVar(&lexicalOnly, "lexical-only", lexicalOnly, "clear each fresh bank embedding config before ingest/search (no embedding model loaded; preliminary lexical-only run)")
	fs.BoolVar(&noNeighbors, "no-neighbors", noNeighbors, "ablation: omit turn_id tag at ingest so neighbor expansion is inactive (not a normal configuration)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "openlore-bench longmemeval: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(datasetPath) == "" {
		fmt.Fprintln(stderr, "openlore-bench longmemeval: --dataset is required")
		return 2
	}
	if strings.TrimSpace(tokenizerPath) == "" {
		fmt.Fprintln(stderr, "openlore-bench longmemeval: --tokenizer is required")
		return 2
	}
	if strings.TrimSpace(outJSON) == "" || strings.TrimSpace(outMD) == "" {
		fmt.Fprintln(stderr, "openlore-bench longmemeval: --out-json and --out-md must be non-empty")
		return 2
	}

	report, err := longmemeval.Run(longmemeval.Config{
		OpenLoreBinary: openlorePath,
		DatasetPath:    datasetPath,
		WorkDir:        workDir,
		TokenizerPath:  tokenizerPath,
		EngineLabel:    engineLabel,
		EngineCommit:   engineCommit,
		LexicalOnly:    lexicalOnly,
		NoNeighbors:    noNeighbors,
	})
	if err != nil {
		fmt.Fprintf(stderr, "openlore-bench longmemeval: %v\n", err)
		return 1
	}
	if err := longmemeval.WriteReports(report, outJSON, outMD); err != nil {
		fmt.Fprintf(stderr, "openlore-bench longmemeval: %v\n", err)
		return 1
	}

	counts := report.Metadata.Counts
	fmt.Fprintf(stdout, "openlore-bench longmemeval: %d/%d questions selected, %d sessions, %d turns ingested and read-back verified, %d evidence turns, %d complete-evidence questions, %d ranking questions, runtime %.2fs\n",
		counts.QuestionsSelected, counts.QuestionsLoaded, counts.SessionsIngested, counts.TurnsIngested,
		counts.ExpectedEvidenceTurns, counts.CompleteEvidenceQuestions, counts.RankingQuestionsScored,
		report.Metadata.RuntimeSeconds)
	ce := report.CompleteEvidence.Overall
	fmt.Fprintf(stdout, "  complete evidence: five=%d/%d (%.2f%%) short=%d/%d (%.2f%%) long=%d/%d (%.2f%%)\n",
		ce.Five.Hits, ce.Questions, ce.Five.Percent,
		ce.Short.Hits, ce.Questions, ce.Short.Percent,
		ce.Long.Hits, ce.Questions, ce.Long.Percent)
	m := report.Ranking.Overall
	fmt.Fprintf(stdout, "  ranking: recall@1=%.4f recall@3=%.4f recall@10=%.4f mrr=%.4f ndcg@10=%.4f latency_p50=%.3fms latency_p95=%.3fms\n",
		m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10, report.Latency.P50Ms, report.Latency.P95Ms)
	fmt.Fprintf(stdout, "  retrieval mode: %s\n", report.Metadata.RetrievalMode)
	fmt.Fprintf(stdout, "wrote %s\n", outJSON)
	fmt.Fprintf(stdout, "wrote %s\n", outMD)
	return 0
}

func printLongMemEvalUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore-bench longmemeval --dataset <longmemeval_s_cleaned_subset30.json> --tokenizer <tokenizer.json> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Runs the additive LongMemEval-S cleaned retrieval-only diagnostic over the")
	fmt.Fprintln(w, "frozen 30-question non-abstention stratified subset (5 per question_type),")
	fmt.Fprintln(w, "reusing the LoCoMo v2 complete-evidence rules/token cutoffs plus v1-compatible")
	fmt.Fprintln(w, "session ranking. Drives the installed openlore binary as an MCP stdio black")
	fmt.Fprintln(w, "box with one fresh isolated temp DB per question and writes JSON/Markdown reports.")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "Caveat: %s\n\n", longmemeval.Caveat)
	fmt.Fprintf(w, "The dataset is not committed. Source: %s\n(file %s, license %s, English only).\n",
		longmemeval.DatasetURL, longmemeval.DatasetFile, longmemeval.DatasetLicense)
	fmt.Fprintf(w, "The harness verifies the pinned 30-question subset sha256 %s\n", longmemeval.DatasetSubsetSHA256)
	fmt.Fprintf(w, "(or the full 500-question source sha256 %s) and fails loudly on mismatch.\n\n", longmemeval.DatasetSourceSHA256)
	fmt.Fprintln(w, "The Qwen3-0.6B tokenizer.json is not committed either; download it from")
	fmt.Fprintf(w, "https://huggingface.co/%s/tree/%s and pass it with --tokenizer.\n\n", locomo.QwenTokenizerName, locomo.QwenTokenizerRevision)
	fmt.Fprintln(w, "Each question runs sequentially with a fresh temp SQLite DB outside the")
	fmt.Fprintln(w, "repository; the server inherits OPENLORE_MODEL_CACHE from the environment.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  --openlore <path>       openlore binary path or PATH name (default %q)\n", defaultOpenLore)
	fmt.Fprintln(w, "  --dataset <path>        LongMemEval-S cleaned 30-question subset JSON path (required; sha256 verified)")
	fmt.Fprintln(w, "  --tokenizer <path>      Qwen3-0.6B tokenizer.json path outside the repo (required)")
	fmt.Fprintf(w, "  --out-json <path>       JSON report path (default %q)\n", defaultOutJSONLongMemEval)
	fmt.Fprintf(w, "  --out-md <path>         Markdown report path (default %q)\n", defaultOutMDLongMemEval)
	fmt.Fprintln(w, "  --work-dir <dir>        Base dir for per-question temp DBs (default OS temp dir)")
	fmt.Fprintln(w, "  --engine-label <label>  Optional engine label recorded in the report (e.g. v2)")
	fmt.Fprintln(w, "  --engine-commit <sha>   Optional engine git commit recorded in the report")
	fmt.Fprintln(w, "  --lexical-only          Clear bank embeddings per fresh DB (no model loaded; preliminary lexical-only, not hybrid)")
	fmt.Fprintln(w, "  --no-neighbors          Ablation: omit turn_id tag at ingest so neighbor expansion is inactive (not normal config)")
	fmt.Fprintln(w, "  -h, --help              Show this help")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Example:")
	fmt.Fprintln(w, "  OPENLORE_MODEL_CACHE=/tmp/openlore-models \\")
	fmt.Fprintln(w, "    openlore-bench longmemeval --openlore /tmp/openlore/openlore \\")
	fmt.Fprintln(w, "      --dataset /tmp/longmemeval-inspect/longmemeval_s_cleaned_subset30.json \\")
	fmt.Fprintln(w, "      --tokenizer /tmp/qwen3-tokenizer/tokenizer.json \\")
	fmt.Fprintln(w, "      --engine-label v2 --engine-commit <commit> \\")
	fmt.Fprintln(w, "      --out-json internal/bench/longmemeval/reports/longmemeval-retrieval-v2.json \\")
	fmt.Fprintln(w, "      --out-md internal/bench/longmemeval/reports/longmemeval-retrieval-v2.md")
}
