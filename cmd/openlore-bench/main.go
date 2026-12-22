package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"openlore/internal/bench/locomo"
)

const (
	defaultOpenLore = "openlore"
	defaultOutJSON  = "bench/locomo/reports/locomo-retrieval.json"
	defaultOutMD    = "bench/locomo/reports/locomo-retrieval.md"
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
	fs.StringVar(&openlorePath, "openlore", openlorePath, "openlore binary path or PATH name")
	fs.StringVar(&datasetPath, "dataset", datasetPath, "locomo10.json path (required; sha256 verified)")
	fs.StringVar(&outJSON, "out-json", outJSON, "JSON report path")
	fs.StringVar(&outMD, "out-md", outMD, "Markdown report path")
	fs.StringVar(&workDir, "work-dir", workDir, "base dir for per-conversation temp DBs (default OS temp dir)")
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
	fmt.Fprintln(w, "  locomo   Run the LoCoMo retrieval-only benchmark")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'openlore-bench locomo --help' for flags and defaults.")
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
	fmt.Fprintln(w, "  -h, --help          Show this help")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Example:")
	fmt.Fprintln(w, "  OPENLORE_MODEL_CACHE=/tmp/openlore-models \\")
	fmt.Fprintln(w, "    openlore-bench locomo --dataset /tmp/locomo10.json \\")
	fmt.Fprintln(w, "      --out-json bench/locomo/reports/locomo-retrieval-v2.json \\")
	fmt.Fprintln(w, "      --out-md bench/locomo/reports/locomo-retrieval-v2.md")
}
