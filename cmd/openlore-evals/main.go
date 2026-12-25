package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"openlore/internal/evals"
	featureembeddings "openlore/internal/features/embeddings"
	infraembeddings "openlore/internal/infra/embeddings"
	"openlore/internal/modelregistry"
)

const (
	defaultCasesPath = "internal/evals/datasets/v1.1/cases.jsonl"
	defaultOutDir    = "internal/evals/reports"
	defaultName      = "v1.1-baseline"
	defaultSystems   = "A,B,C"
	defaultFormats   = "json,md"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" || arg == "-help" {
			printUsage(stdout)
			return 0
		}
	}

	fs := flag.NewFlagSet("openlore-evals", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printUsage(fs.Output()) }

	casesPath := defaultCasesPath
	outDir := defaultOutDir
	name := defaultName
	systemsRaw := defaultSystems
	modelCache := os.Getenv("OPENLORE_MODEL_CACHE")
	modelID := modelregistry.Default().ID
	formatsRaw := defaultFormats
	fs.StringVar(&casesPath, "cases", casesPath, "dataset JSONL path")
	fs.StringVar(&outDir, "out", outDir, "output directory for reports")
	fs.StringVar(&name, "name", name, "report base filename (without extension)")
	fs.StringVar(&systemsRaw, "systems", systemsRaw, "comma-separated systems to run (A,B,C)")
	fs.StringVar(&modelCache, "model-cache", modelCache, "embedding model cache directory (env OPENLORE_MODEL_CACHE)")
	fs.StringVar(&modelID, "model", modelID, "registered embedding model id for system C")
	fs.StringVar(&formatsRaw, "format", formatsRaw, "comma-separated report formats (json,md)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "openlore-evals: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(name) == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		fmt.Fprintf(stderr, "openlore-evals: invalid -name %q\n", name)
		return 2
	}
	systems := splitCommaList(systemsRaw)
	if len(systems) == 0 {
		fmt.Fprintln(stderr, "openlore-evals: -systems must select at least one of A, B, C")
		return 2
	}
	formats := splitCommaList(formatsRaw)
	if len(formats) == 0 {
		fmt.Fprintln(stderr, "openlore-evals: -format must select at least one of json, md")
		return 2
	}
	for _, format := range formats {
		if lower := strings.ToLower(format); lower != "json" && lower != "md" {
			fmt.Fprintf(stderr, "openlore-evals: unsupported -format %q (allowed: json, md)\n", format)
			return 2
		}
	}
	modelDesc, err := modelregistry.Lookup(modelID)
	if err != nil {
		fmt.Fprintf(stderr, "openlore-evals: %v\n", err)
		return 2
	}

	cfg := evals.Config{
		CasesPath:     casesPath,
		Systems:       systems,
		ModelCacheDir: modelCache,
		LoadEmbedder: func(ctx context.Context, cacheDir string) (featureembeddings.Embedder, error) {
			return infraembeddings.NewHugotEmbedder(ctx, infraembeddings.HugotConfig{Model: modelDesc.ID, CacheDir: cacheDir})
		},
	}
	report, err := evals.Run(context.Background(), cfg)
	if err != nil {
		fmt.Fprintf(stderr, "openlore-evals: %v\n", err)
		return 1
	}
	written, err := evals.WriteReports(report, outDir, name, formats)
	if err != nil {
		fmt.Fprintf(stderr, "openlore-evals: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "openlore-evals: %d cases, systems %s, runtime %.2fs\n",
		report.Metadata.Dataset.Cases, strings.Join(report.Metadata.Systems, ","), report.Metadata.RuntimeSeconds)
	leaks := 0
	for _, system := range report.Metadata.Systems {
		m := report.Systems[system].Overall
		leaks += m.Leaks
		fmt.Fprintf(stdout, "  %s: recall@1=%.3f recall@3=%.3f recall@10=%.3f mrr=%.3f ndcg@10=%.3f leaks=%d latency_p50=%.3fms latency_p95=%.3fms context_mean=%.1f\n",
			system, m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10, m.Leaks, m.LatencyMsP50, m.LatencyMsP95, m.ContextTokensMean)
	}
	for _, path := range written {
		fmt.Fprintf(stdout, "wrote %s\n", path)
	}
	if leaks > 0 {
		fmt.Fprintf(stderr, "openlore-evals: isolation leaks detected (total %d); leaks must be 0\n", leaks)
		return 1
	}
	return 0
}

func splitCommaList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: openlore-evals [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Runs the retrieval-only A/B/C evaluation on a JSONL dataset and writes")
	fmt.Fprintln(w, "JSON and/or Markdown reports with overall, per-category, per-language and")
	fmt.Fprintln(w, "cross-lingual metrics.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Systems:")
	fmt.Fprintln(w, "  A  no memory (empty results; latency 0)")
	fmt.Fprintln(w, "  B  FTS5-only lexical search (no embedding model loaded)")
	fmt.Fprintf(w, "  C  hybrid FTS5 + registered embedding model + RRF (model loaded once; default %s)\n", modelregistry.Default().ID)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  -cases <path>         Dataset JSONL path (default %q)\n", defaultCasesPath)
	fmt.Fprintf(w, "  -out <dir>            Report output directory (default %q)\n", defaultOutDir)
	fmt.Fprintf(w, "  -name <base>          Report base filename without extension (default %q)\n", defaultName)
	fmt.Fprintf(w, "  -systems <list>       Comma-separated systems from A,B,C (default %q)\n", defaultSystems)
	fmt.Fprintf(w, "  -model <id>           Registered embedding model id for system C (default %q; registered: %s)\n", modelregistry.Default().ID, strings.Join(modelregistry.IDs(), ", "))
	fmt.Fprintf(w, "  -model-cache <dir>    Embedding model cache dir (default env OPENLORE_MODEL_CACHE, else user cache)\n")
	fmt.Fprintf(w, "  -format <list>        Comma-separated formats from json,md (default %q)\n", defaultFormats)
	fmt.Fprintln(w, "  -h, --help            Show this help")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Outputs: <out>/<name>.json and <out>/<name>.md for selected formats.")
	fmt.Fprintln(w, "Model weights are never downloaded into the repository. Existing cache example:")
	fmt.Fprintln(w, "  OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models openlore-evals -systems A,B,C")
}
