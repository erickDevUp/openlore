package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"openlore/internal/bench/locomo"
	"openlore/internal/modelregistry"
)

const (
	defaultOpenLore      = "openlore"
	defaultOutJSON       = "internal/bench/locomo/reports/locomo-retrieval.json"
	defaultOutMD         = "internal/bench/locomo/reports/locomo-retrieval.md"
	defaultOutJSONV2     = "internal/bench/locomo/reports/locomo-retrieval-v2.json"
	defaultOutMDV2       = "internal/bench/locomo/reports/locomo-retrieval-v2.md"
	defaultOutJSONEngram = "internal/bench/locomo/reports/locomo-retrieval-engram-v2.json"
	defaultOutMDEngram   = "internal/bench/locomo/reports/locomo-retrieval-engram-v2.md"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	if isHelpFlag(args[0]) {
		printUsage(stdout)
		return 0
	}
	switch args[0] {
	case "locomo":
		return runLocomo(args[1:], stdout, stderr)
	case "locomo-v2":
		return runLocomoV2(args[1:], stdout, stderr)
	case "locomo-engram":
		return runLocomoEngram(args[1:], stdout, stderr)
	case "longmemeval":
		return runLongMemEval(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "openlore-bench: unknown subcommand %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func isHelpFlag(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "-help"
}

func runLocomo(args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if isHelpFlag(arg) {
			printLocomoUsage(stdout)
			return 0
		}
	}

	fs := flag.NewFlagSet("openlore-bench locomo", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printLocomoUsage(fs.Output()) }

	openlorePath := defaultOpenLore
	datasetPath := ""
	outJSON := defaultOutJSON
	outMD := defaultOutMD
	workDir := ""
	modelID := ""
	modelFile := ""
	fs.StringVar(&openlorePath, "openlore", openlorePath, "openlore binary path or PATH name")
	fs.StringVar(&datasetPath, "dataset", datasetPath, "locomo10.json path (required; sha256 verified)")
	fs.StringVar(&outJSON, "out-json", outJSON, "JSON report path")
	fs.StringVar(&outMD, "out-md", outMD, "Markdown report path")
	fs.StringVar(&workDir, "work-dir", workDir, "base dir for per-conversation temp DBs (default OS temp dir)")
	fs.StringVar(&modelID, "model", modelID, "registered embedding model id (default fresh-bank model)")
	fs.StringVar(&modelFile, "model-file", modelFile, "force one of the model descriptor's ONNX candidates (default candidate order)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "openlore-bench locomo: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(datasetPath) == "" {
		fmt.Fprintln(stderr, "openlore-bench locomo: --dataset is required")
		return 2
	}
	if strings.TrimSpace(outJSON) == "" || strings.TrimSpace(outMD) == "" {
		fmt.Fprintln(stderr, "openlore-bench locomo: --out-json and --out-md must be non-empty")
		return 2
	}

	report, err := locomo.Run(locomo.Config{
		OpenLoreBinary: openlorePath,
		DatasetPath:    datasetPath,
		WorkDir:        workDir,
		Model:          modelID,
		ModelFile:      modelFile,
	})
	if err != nil {
		fmt.Fprintf(stderr, "openlore-bench locomo: %v\n", err)
		return 1
	}
	if err := locomo.WriteReports(report, outJSON, outMD); err != nil {
		fmt.Fprintf(stderr, "openlore-bench locomo: %v\n", err)
		return 1
	}

	counts := report.Metadata.Counts
	fmt.Fprintf(stdout, "openlore-bench locomo: %d conversations, %d turns ingested, %d/%d questions scored, %d excluded, %d unresolved evidence tokens, runtime %.2fs\n",
		counts.Conversations, counts.TurnsIngested, counts.QuestionsScored, counts.QuestionsConsidered,
		counts.QuestionsExcluded, counts.UnresolvedEvidenceTokens, report.Metadata.RuntimeSeconds)
	m := report.Overall
	fmt.Fprintf(stdout, "  overall: recall@1=%.4f recall@3=%.4f recall@10=%.4f mrr=%.4f ndcg@10=%.4f latency_p50=%.3fms latency_p95=%.3fms\n",
		m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10, report.Latency.P50Ms, report.Latency.P95Ms)
	printModelResources(stdout, report.Metadata.Model, report.Metadata.Resources)
	fmt.Fprintf(stdout, "wrote %s\n", outJSON)
	fmt.Fprintf(stdout, "wrote %s\n", outMD)
	return 0
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore-bench locomo --dataset <locomo10.json> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "External retrieval-only LoCoMo benchmark. Drives the installed openlore")
	fmt.Fprintln(w, "binary as an MCP stdio black box and writes JSON and Markdown reports.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  locomo      Run the LoCoMo v1 retrieval-only benchmark")
	fmt.Fprintln(w, "  locomo-v2   Run the LoCoMo v2 complete-evidence benchmark (AgentMemory rules)")
	fmt.Fprintln(w, "  locomo-engram  Run the LoCoMo complete-evidence benchmark against Engram (isolated data dir)")
	fmt.Fprintln(w, "  longmemeval  Run the LongMemEval-S cleaned retrieval-only diagnostic (30-question subset)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'openlore-bench locomo --help' for flags and defaults.")
}

func runLocomoV2(args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if isHelpFlag(arg) {
			printLocomoV2Usage(stdout)
			return 0
		}
	}

	fs := flag.NewFlagSet("openlore-bench locomo-v2", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printLocomoV2Usage(fs.Output()) }

	openlorePath := defaultOpenLore
	datasetPath := ""
	outJSON := defaultOutJSONV2
	outMD := defaultOutMDV2
	workDir := ""
	tokenizerPath := ""
	modelID := ""
	modelFile := ""
	queriesJSONPath := ""
	lexicalOnly := false
	noNeighbors := false
	fs.StringVar(&openlorePath, "openlore", openlorePath, "openlore binary path or PATH name")
	fs.StringVar(&datasetPath, "dataset", datasetPath, "locomo10.json path (required; sha256 verified)")
	fs.StringVar(&tokenizerPath, "tokenizer", tokenizerPath, "Qwen3-0.6B tokenizer.json path outside the repo (required)")
	fs.StringVar(&outJSON, "out-json", outJSON, "JSON report path")
	fs.StringVar(&outMD, "out-md", outMD, "Markdown report path")
	fs.StringVar(&workDir, "work-dir", workDir, "base dir for per-conversation temp DBs (default OS temp dir)")
	fs.StringVar(&modelID, "model", modelID, "registered embedding model id (default fresh-bank model)")
	fs.StringVar(&modelFile, "model-file", modelFile, "force one of the model descriptor's ONNX candidates (default candidate order)")
	fs.StringVar(&queriesJSONPath, "queries-json", queriesJSONPath, "optional frozen query-writer JSON file (replaces raw question query; evidence/ranking rules unchanged)")
	fs.BoolVar(&lexicalOnly, "lexical-only", lexicalOnly, "clear each fresh bank embedding config before ingest/search (no embedding model loaded; preliminary lexical-only run)")
	fs.BoolVar(&noNeighbors, "no-neighbors", noNeighbors, "ablation: omit turn_id tag at ingest so neighbor expansion is inactive (not a normal configuration)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "openlore-bench locomo-v2: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(datasetPath) == "" {
		fmt.Fprintln(stderr, "openlore-bench locomo-v2: --dataset is required")
		return 2
	}
	if strings.TrimSpace(tokenizerPath) == "" {
		fmt.Fprintln(stderr, "openlore-bench locomo-v2: --tokenizer is required")
		return 2
	}
	if strings.TrimSpace(outJSON) == "" || strings.TrimSpace(outMD) == "" {
		fmt.Fprintln(stderr, "openlore-bench locomo-v2: --out-json and --out-md must be non-empty")
		return 2
	}

	report, err := locomo.RunV2(locomo.V2Config{
		OpenLoreBinary:  openlorePath,
		DatasetPath:     datasetPath,
		WorkDir:         workDir,
		TokenizerPath:   tokenizerPath,
		Model:           modelID,
		ModelFile:       modelFile,
		QueriesJSONPath: queriesJSONPath,
		LexicalOnly:     lexicalOnly,
		NoNeighbors:     noNeighbors,
	})
	if err != nil {
		fmt.Fprintf(stderr, "openlore-bench locomo-v2: %v\n", err)
		return 1
	}
	if err := locomo.WriteReportsV2(report, outJSON, outMD); err != nil {
		fmt.Fprintf(stderr, "openlore-bench locomo-v2: %v\n", err)
		return 1
	}

	counts := report.Metadata.Counts
	fmt.Fprintf(stdout, "openlore-bench locomo-v2: %d conversations, %d turns ingested, %d/%d complete-evidence questions scored, %d excluded (empty=%d unresolved=%d), ranking questions %d, runtime %.2fs\n",
		counts.Conversations, counts.TurnsIngested, counts.QuestionsScored, counts.QuestionsConsidered,
		counts.QuestionsExcluded, counts.ExcludedEmptyEvidence, counts.ExcludedUnresolvedEvidence,
		counts.RankingQuestionsScored, report.Metadata.RuntimeSeconds)
	ce := report.CompleteEvidence.Overall
	fmt.Fprintf(stdout, "  complete evidence: five=%d/%d (%.2f%%) short=%d/%d (%.2f%%) long=%d/%d (%.2f%%)\n",
		ce.Five.Hits, ce.Questions, ce.Five.Percent,
		ce.Short.Hits, ce.Questions, ce.Short.Percent,
		ce.Long.Hits, ce.Questions, ce.Long.Percent)
	m := report.Ranking.Overall
	fmt.Fprintf(stdout, "  ranking: recall@1=%.4f recall@3=%.4f recall@10=%.4f mrr=%.4f ndcg@10=%.4f latency_p50=%.3fms latency_p95=%.3fms\n",
		m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10, report.Latency.P50Ms, report.Latency.P95Ms)
	printModelResources(stdout, report.Metadata.Model, report.Metadata.Resources)
	fmt.Fprintf(stdout, "  retrieval mode: %s\n", report.Metadata.RetrievalMode)
	fmt.Fprintf(stdout, "wrote %s\n", outJSON)
	fmt.Fprintf(stdout, "wrote %s\n", outMD)
	return 0
}

func printModelResources(w io.Writer, model locomo.ModelMeta, res locomo.ResourcesMeta) {
	fmt.Fprintf(w, "  model: %s", model.Name)
	if model.ONNXFile != "" {
		fmt.Fprintf(w, " (onnx=%s, precision=%s, %d bytes, model_disk=%d bytes, dims=%d)", model.ONNXFile, model.Precision, model.ONNXBytes, model.ModelDiskBytes, model.Dims)
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  resources: peak_rss=%.2f MiB, ingest=%.2fs (%.2f turns/s)\n",
		res.PeakRSSMiB, res.IngestSeconds, res.IngestTurnsPerSecond)
}

func printLocomoV2Usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore-bench locomo-v2 --dataset <locomo10.json> --tokenizer <tokenizer.json> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Runs the LoCoMo v2 retrieval-only benchmark: the 1,531-question set scored")
	fmt.Fprintln(w, "with the external complete-evidence rules (five results / 400 / 1200 Qwen3")
	fmt.Fprintln(w, "tokens) plus the v1-compatible ranking metrics. Drives the installed")
	fmt.Fprintln(w, "openlore binary as an MCP stdio black box and writes JSON and Markdown reports.")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "The dataset is not committed. Download locomo10.json from\n%s\nand verify sha256 %s.\n", locomo.DatasetURL, locomo.DatasetSHA256)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "The Qwen3-0.6B tokenizer.json is not committed either; download it from")
	fmt.Fprintf(w, "https://huggingface.co/%s/tree/%s and pass it with --tokenizer.\n", locomo.QwenTokenizerName, locomo.QwenTokenizerRevision)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Each conversation runs sequentially with a fresh temp SQLite DB outside")
	fmt.Fprintln(w, "the repository; the server inherits OPENLORE_MODEL_CACHE from the")
	fmt.Fprintln(w, "environment.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  --openlore <path>     openlore binary path or PATH name (default %q)\n", defaultOpenLore)
	fmt.Fprintln(w, "  --dataset <path>      locomo10.json path (required; sha256 verified)")
	fmt.Fprintln(w, "  --tokenizer <path>    Qwen3-0.6B tokenizer.json path outside the repo (required)")
	fmt.Fprintf(w, "  --out-json <path>     JSON report path (default %q)\n", defaultOutJSONV2)
	fmt.Fprintf(w, "  --out-md <path>       Markdown report path (default %q)\n", defaultOutMDV2)
	fmt.Fprintln(w, "  --work-dir <dir>      Base dir for per-conversation temp DBs (default OS temp dir)")
	fmt.Fprintf(w, "  --model <id>          Registered embedding model id for hybrid retrieval; presets each fresh temp DB with 'openlore bank set-embedding' (default fresh-bank model %s, fp32 onnx/model.onnx; registered: %s)\n", locomo.ModelName, strings.Join(modelregistry.IDs(), ", "))
	fmt.Fprintln(w, "  --model-file <path>   Force one of the model descriptor's ONNX candidates for the spawned openlore processes (default descriptor order; unknown candidate fails)")
	fmt.Fprintln(w, "  --queries-json <path> Optional frozen query-writer JSON (replaces raw question as memory_search query; same evidence/ranking rules)")
	fmt.Fprintln(w, "  --lexical-only        Clear bank embeddings per fresh DB (no model loaded; preliminary lexical-only, not hybrid)")
	fmt.Fprintln(w, "  --no-neighbors        Ablation: omit turn_id tag at ingest so neighbor expansion is inactive (not normal config)")
	fmt.Fprintln(w, "  -h, --help            Show this help")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Example:")
	fmt.Fprintln(w, "  OPENLORE_MODEL_CACHE=/tmp/openlore-models \\")
	fmt.Fprintln(w, "    openlore-bench locomo-v2 --dataset /tmp/locomo10.json \\")
	fmt.Fprintln(w, "      --tokenizer /tmp/qwen3-tokenizer/tokenizer.json \\")
	fmt.Fprintln(w, "      --out-json internal/bench/locomo/reports/locomo-retrieval-v2.json \\")
	fmt.Fprintln(w, "      --out-md internal/bench/locomo/reports/locomo-retrieval-v2.md")
}

func printLocomoUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore-bench locomo --dataset <locomo10.json> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Runs the LoCoMo retrieval-only benchmark against the installed openlore")
	fmt.Fprintln(w, "binary as an MCP stdio black box and writes JSON and Markdown reports.")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "The dataset is not committed. Download locomo10.json from\n%s\nand verify sha256 %s.\n", locomo.DatasetURL, locomo.DatasetSHA256)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Each conversation runs sequentially with a fresh temp SQLite DB outside")
	fmt.Fprintln(w, "the repository; the server inherits OPENLORE_MODEL_CACHE from the")
	fmt.Fprintln(w, "environment.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  --openlore <path>   openlore binary path or PATH name (default %q)\n", defaultOpenLore)
	fmt.Fprintln(w, "  --dataset <path>    locomo10.json path (required; sha256 verified)")
	fmt.Fprintf(w, "  --out-json <path>   JSON report path (default %q)\n", defaultOutJSON)
	fmt.Fprintf(w, "  --out-md <path>     Markdown report path (default %q)\n", defaultOutMD)
	fmt.Fprintln(w, "  --work-dir <dir>    Base dir for per-conversation temp DBs (default OS temp dir)")
	fmt.Fprintf(w, "  --model <id>        Registered embedding model id for hybrid retrieval; presets each fresh temp DB with 'openlore bank set-embedding' (default fresh-bank model %s, fp32 onnx/model.onnx; registered: %s)\n", locomo.ModelName, strings.Join(modelregistry.IDs(), ", "))
	fmt.Fprintln(w, "  --model-file <path> Force one of the model descriptor's ONNX candidates for the spawned openlore processes (default descriptor order; unknown candidate fails)")
	fmt.Fprintln(w, "  -h, --help          Show this help")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Example:")
	fmt.Fprintln(w, "  OPENLORE_MODEL_CACHE=/tmp/openlore-models \\")
	fmt.Fprintln(w, "    openlore-bench locomo --dataset /tmp/locomo10.json \\")
	fmt.Fprintln(w, "      --out-json internal/bench/locomo/reports/locomo-retrieval-v2.json \\")
	fmt.Fprintln(w, "      --out-md internal/bench/locomo/reports/locomo-retrieval-v2.md")
}

func runLocomoEngram(args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if isHelpFlag(arg) {
			printLocomoEngramUsage(stdout)
			return 0
		}
	}

	fs := flag.NewFlagSet("openlore-bench locomo-engram", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printLocomoEngramUsage(fs.Output()) }

	engramPath := "engram"
	datasetPath := ""
	outJSON := defaultOutJSONEngram
	outMD := defaultOutMDEngram
	workDir := ""
	tokenizerPath := ""
	fs.StringVar(&engramPath, "engram", engramPath, "engram binary path or PATH name")
	fs.StringVar(&datasetPath, "dataset", datasetPath, "locomo10.json path (required; sha256 verified)")
	fs.StringVar(&tokenizerPath, "tokenizer", tokenizerPath, "Qwen3-0.6B tokenizer.json path outside the repo (required)")
	fs.StringVar(&outJSON, "out-json", outJSON, "JSON report path")
	fs.StringVar(&outMD, "out-md", outMD, "Markdown report path")
	fs.StringVar(&workDir, "work-dir", workDir, "base dir for the isolated temp ENGRAM_DATA_DIR (default OS temp dir)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "openlore-bench locomo-engram: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(datasetPath) == "" {
		fmt.Fprintln(stderr, "openlore-bench locomo-engram: --dataset is required")
		return 2
	}
	if strings.TrimSpace(tokenizerPath) == "" {
		fmt.Fprintln(stderr, "openlore-bench locomo-engram: --tokenizer is required")
		return 2
	}
	if strings.TrimSpace(outJSON) == "" || strings.TrimSpace(outMD) == "" {
		fmt.Fprintln(stderr, "openlore-bench locomo-engram: --out-json and --out-md must be non-empty")
		return 2
	}

	report, err := locomo.RunEngram(locomo.EngramConfig{
		EngramBinary:  engramPath,
		DatasetPath:   datasetPath,
		WorkDir:       workDir,
		TokenizerPath: tokenizerPath,
	})
	if err != nil {
		fmt.Fprintf(stderr, "openlore-bench locomo-engram: %v\n", err)
		return 1
	}
	if err := locomo.WriteReportsEngram(report, outJSON, outMD); err != nil {
		fmt.Fprintf(stderr, "openlore-bench locomo-engram: %v\n", err)
		return 1
	}

	counts := report.Metadata.Counts
	fmt.Fprintf(stdout, "openlore-bench locomo-engram: Engram %s, %d conversations, %d turns ingested and verified, %d/%d complete-evidence questions scored, %d excluded (empty=%d unresolved=%d), ranking questions %d, runtime %.2fs\n",
		report.Metadata.EngramVersion, counts.Conversations, counts.TurnsIngested, counts.QuestionsScored, counts.QuestionsConsidered,
		counts.QuestionsExcluded, counts.ExcludedEmptyEvidence, counts.ExcludedUnresolvedEvidence,
		counts.RankingQuestionsScored, report.Metadata.RuntimeSeconds)
	ad := report.Metadata.Adapter
	fmt.Fprintf(stdout, "  adapter: %s; search requested limit=%d effective_max=%d observed_max=%d match_mode=%s embedding=%s\n",
		ad.Mode, ad.RequestedLimit, ad.EffectiveMaxResults, ad.ObservedMaxResultsReturned, ad.MatchMode, ad.EmbeddingPath)
	ce := report.CompleteEvidence.Overall
	fmt.Fprintf(stdout, "  complete evidence: five=%d/%d (%.2f%%) short=%d/%d (%.2f%%) long=%d/%d (%.2f%%)\n",
		ce.Five.Hits, ce.Questions, ce.Five.Percent,
		ce.Short.Hits, ce.Questions, ce.Short.Percent,
		ce.Long.Hits, ce.Questions, ce.Long.Percent)
	m := report.Ranking.Overall
	fmt.Fprintf(stdout, "  ranking: recall@1=%.4f recall@3=%.4f recall@10=%.4f mrr=%.4f ndcg@10=%.4f latency_p50=%.3fms latency_p95=%.3fms\n",
		m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10, report.Latency.P50Ms, report.Latency.P95Ms)
	fmt.Fprintf(stdout, "wrote %s\n", outJSON)
	fmt.Fprintf(stdout, "wrote %s\n", outMD)
	return 0
}

func printLocomoEngramUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore-bench locomo-engram --dataset <locomo10.json> --tokenizer <tokenizer.json> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Runs the LoCoMo complete-evidence benchmark against Engram as an external")
	fmt.Fprintln(w, "system: ingests each conversation into a separate Engram project in an")
	fmt.Fprintln(w, "isolated temporary ENGRAM_DATA_DIR via a local `engram serve <port>` HTTP")
	fmt.Fprintln(w, "process (never the live/default Engram data directory), searches with the")
	fmt.Fprintln(w, "Engram default behaviour, and writes JSON and Markdown reports.")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "The dataset is not committed. Download locomo10.json from\n%s\nand verify sha256 %s.\n", locomo.DatasetURL, locomo.DatasetSHA256)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "The Qwen3-0.6B tokenizer.json is not committed either; download it from")
	fmt.Fprintf(w, "https://huggingface.co/%s/tree/%s and pass it with --tokenizer.\n", locomo.QwenTokenizerName, locomo.QwenTokenizerRevision)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Every Engram invocation sets ENGRAM_DATA_DIR to a temp dir under --work-dir")
	fmt.Fprintln(w, "(removed after the run) and ENGRAM_NO_UPDATE_CHECK=1; no cloud/network sync.")
	fmt.Fprintln(w, "Engram v3.9.0 hard-caps search results at 20 even when limit 100 is requested;")
	fmt.Fprintln(w, "with match_mode omitted its default search is relevance-ranked (full-query")
	fmt.Fprintln(w, "matches first, then relevance). The report records the requested limit and")
	fmt.Fprintln(w, "the effective cap.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintln(w, "  --engram <path>       engram binary path or PATH name (default \"engram\")")
	fmt.Fprintln(w, "  --dataset <path>      locomo10.json path (required; sha256 verified)")
	fmt.Fprintln(w, "  --tokenizer <path>    Qwen3-0.6B tokenizer.json path outside the repo (required)")
	fmt.Fprintf(w, "  --out-json <path>     JSON report path (default %q)\n", defaultOutJSONEngram)
	fmt.Fprintf(w, "  --out-md <path>       Markdown report path (default %q)\n", defaultOutMDEngram)
	fmt.Fprintln(w, "  --work-dir <dir>      Base dir for the isolated temp ENGRAM_DATA_DIR (default OS temp dir)")
	fmt.Fprintln(w, "  -h, --help            Show this help")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Example:")
	fmt.Fprintln(w, "  openlore-bench locomo-engram \\")
	fmt.Fprintln(w, "    --engram /path/to/engram \\")
	fmt.Fprintln(w, "    --dataset /tmp/locomo10.json \\")
	fmt.Fprintln(w, "    --tokenizer /tmp/qwen3-tokenizer/tokenizer.json \\")
	fmt.Fprintln(w, "    --work-dir /tmp/engram-locomo-work \\")
	fmt.Fprintln(w, "    --out-json internal/bench/locomo/reports/locomo-retrieval-engram-v2.json \\")
	fmt.Fprintln(w, "    --out-md internal/bench/locomo/reports/locomo-retrieval-engram-v2.md")
}
