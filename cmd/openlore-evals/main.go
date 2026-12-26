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
	queriesJSONPath := ""
	repeat := 1
	validate := false
	runIDMode := false
	fs.StringVar(&casesPath, "cases", casesPath, "dataset JSONL path, comma list, or directory with manifest.json")
	fs.StringVar(&outDir, "out", outDir, "output directory for reports")
	fs.StringVar(&name, "name", name, "report base filename without extension (empty derives the run-id from the manifest)")
	fs.StringVar(&systemsRaw, "systems", systemsRaw, "comma-separated systems to run (A,B,C)")
	fs.StringVar(&modelCache, "model-cache", modelCache, "embedding model cache directory (env OPENLORE_MODEL_CACHE)")
	fs.StringVar(&modelID, "model", modelID, "registered embedding model id for system C")
	fs.StringVar(&formatsRaw, "format", formatsRaw, "comma-separated report formats (json,md)")
	fs.StringVar(&queriesJSONPath, "queries-json", queriesJSONPath, "optional frozen queries JSON overriding every case query")
	fs.IntVar(&repeat, "repeat", repeat, "number of identical runs for the determinism check (>=1)")
	fs.BoolVar(&validate, "validate", validate, "validate dataset/manifest and run the reference oracle only")
	fs.BoolVar(&runIDMode, "run-id", runIDMode, "write reports as <dataset>@<version>-<YYYYMMDDThhmmZ>-<sha7> using the manifest and commit")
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
	if name != "" && (strings.TrimSpace(name) == "" || strings.ContainsAny(name, `/\`) || name == "." || name == "..") {
		fmt.Fprintf(stderr, "openlore-evals: invalid -name %q\n", name)
		return 2
	}
	if repeat < 1 {
		fmt.Fprintf(stderr, "openlore-evals: -repeat must be >= 1\n")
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
	if validate {
		report, err := evals.ValidateDataset(casesPath)
		if err != nil {
			fmt.Fprintf(stderr, "openlore-evals: invalid dataset %q: %v\n", casesPath, err)
			return 1
		}
		fmt.Fprintf(stdout, "openlore-evals: valid dataset %s: %d cases, %d files, suite=%q manifest_sha256=%s\n",
			report.Paths[0], report.Cases, len(report.Files), report.Suite, report.ManifestSHA256)
		fmt.Fprintf(stdout, "  oracle: %d/%d passed (ranking cases %d, leaks=%d, min recall@10=%.3f mrr=%.3f ndcg@10=%.3f; gates as_of=%d lineage=%d abstention=%d)\n",
			report.Oracle.Passed, report.Oracle.Cases, report.Oracle.RankingCases, report.Oracle.Leaks,
			report.Oracle.MinRecallAt10, report.Oracle.MinMRR, report.Oracle.MinNDCGAt10,
			report.Oracle.AsOfCases, report.Oracle.LineageCases, report.Oracle.AbstentionCases)
		return 0
	}
	modelDesc, err := modelregistry.Lookup(modelID)
	if err != nil {
		fmt.Fprintf(stderr, "openlore-evals: %v\n", err)
		return 2
	}

	resolved, err := evals.ResolveDatasetPaths(casesPath)
	if err != nil {
		fmt.Fprintf(stderr, "openlore-evals: %v\n", err)
		return 2
	}
	if resolved.Manifest != nil && resolved.Manifest.Suite() == "evals@v3" && modelDesc.ID != modelregistry.Default().ID {
		fmt.Fprintf(stderr, "openlore-evals: evals@v3 requires the default granite fp32 embedder %q (got %q)\n", modelregistry.Default().ID, modelDesc.ID)
		return 2
	}
	cfg := evals.Config{
		CasesPaths:      resolved.Paths,
		QueriesJSONPath: queriesJSONPath,
		ManifestPath:    resolved.ManifestPath,
		Systems:         systems,
		ModelCacheDir:   modelCache,
		Repeat:          repeat,
		LoadEmbedder: func(ctx context.Context, cacheDir string) (featureembeddings.Embedder, error) {
			return infraembeddings.NewHugotEmbedder(ctx, infraembeddings.HugotConfig{Model: modelDesc.ID, CacheDir: cacheDir})
		},
	}
	report, err := evals.Run(context.Background(), cfg)
	if err != nil {
		fmt.Fprintf(stderr, "openlore-evals: %v\n", err)
		return 1
	}
	if runIDMode || name == "" {
		derived, err := evals.ReportRunID(report)
		if err != nil {
			fmt.Fprintf(stderr, "openlore-evals: %v\n", err)
			return 2
		}
		report.Metadata.RunID = derived
		name = derived
	}
	written, err := evals.WriteReports(report, outDir, name, formats)
	if err != nil {
		fmt.Fprintf(stderr, "openlore-evals: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "openlore-evals: %d cases, systems %s, runtime %.2fs\n",
		report.Metadata.Dataset.Cases, strings.Join(report.Metadata.Systems, ","), report.Metadata.RuntimeSeconds)
	if meta := report.Metadata; meta.QueryMode != "" && meta.QueriesJSON != nil {
		fmt.Fprintf(stdout, "  query_mode=%s queries_json=%s sha256=%s (evaluated queries are NOT dataset queries)\n",
			meta.QueryMode, meta.QueriesJSON.Path, meta.QueriesJSON.SHA256)
	}
	leaks := 0
	expiredFuture := 0
	superseded := 0
	isolationViolations := 0
	abstentionLeaks := 0
	contextBudgetViolations := 0
	for _, system := range report.Metadata.Systems {
		m := report.Systems[system].Overall
		leaks += m.Leaks
		expiredFuture += m.ExpiredOrFutureLeaks
		superseded += m.SupersededLeaks
		isolationViolations += m.IsolationViolations
		abstentionLeaks += m.AbstentionLeaks
		contextBudgetViolations += m.ContextBudgetViolations
		fmt.Fprintf(stdout, "  %s: recall@1=%.3f recall@3=%.3f recall@10=%.3f mrr=%.3f ndcg@10=%.3f leaks=%d latency_p50=%.3fms latency_p95=%.3fms context_mean=%.1f expired_or_future_leaks=%d superseded_leaks=%d isolation_violations=%d abstention_leaks=%d as_of_accuracy=%.3f lineage_chain_correct=%d/%d expected_fail_observed=%d/%d context_budget_violations=%d\n",
			system, m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10, m.Leaks, m.LatencyMsP50, m.LatencyMsP95, m.ContextTokensMean,
			m.ExpiredOrFutureLeaks, m.SupersededLeaks, m.IsolationViolations, m.AbstentionLeaks, m.AsOfAccuracy,
			m.LineageChainCorrect, m.LineageCases, m.ExpectedFailObserved, m.ExpectedFailCases, m.ContextBudgetViolations)
	}
	fmt.Fprintf(stdout, "  ingest=%.2f items/s (%d items, %.3fs) peak_rss_mib=%.1f cost_usd=%.2f\n",
		report.Metadata.Ingest.ItemsPerSecond, report.Metadata.Ingest.Items, report.Metadata.Ingest.Seconds,
		report.Metadata.PeakRSSMiB, report.Metadata.CostUSD)
	if det := report.Metadata.Determinism; det != nil {
		fmt.Fprintf(stdout, "  determinism: repeats=%d identical=%t\n", det.Repeats, det.Identical)
	}
	for _, path := range written {
		fmt.Fprintf(stdout, "wrote %s\n", path)
	}
	if leaks > 0 {
		fmt.Fprintf(stderr, "openlore-evals: isolation leaks detected (total %d); leaks must be 0\n", leaks)
		return 1
	}
	if expiredFuture > 0 || superseded > 0 || isolationViolations > 0 || abstentionLeaks > 0 || contextBudgetViolations > 0 {
		fmt.Fprintf(stderr, "openlore-evals: hard-gate violations detected (expired_or_future=%d superseded=%d isolation=%d abstention=%d context_budget=%d); must be 0\n",
			expiredFuture, superseded, isolationViolations, abstentionLeaks, contextBudgetViolations)
		return 1
	}
	return 0
}

// resolveCasesPaths expands -cases into dataset file paths.
func resolveCasesPaths(raw string) ([]string, error) {
	resolved, err := evals.ResolveDatasetPaths(raw)
	if err != nil {
		return nil, err
	}
	return resolved.Paths, nil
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
	fmt.Fprintln(w, "     evals@v3 requires the default granite fp32 model; intfloat/multilingual-e5-small is not allowed.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  -cases <path>         Dataset JSONL path, comma list, or directory with manifest.json (default %q)\n", defaultCasesPath)
	fmt.Fprintf(w, "  -out <dir>            Report output directory (default %q)\n", defaultOutDir)
	fmt.Fprintf(w, "  -name <base>          Report base filename without extension (default %q; empty derives run-id)\n", defaultName)
	fmt.Fprintf(w, "  -systems <list>       Comma-separated systems from A,B,C (default %q)\n", defaultSystems)
	fmt.Fprintf(w, "  -model <id>           Registered embedding model id for system C (default %q; registered: %s)\n", modelregistry.Default().ID, strings.Join(modelregistry.IDs(), ", "))
	fmt.Fprintf(w, "  -model-cache <dir>    Embedding model cache dir (default env OPENLORE_MODEL_CACHE, else user cache)\n")
	fmt.Fprintf(w, "  -format <list>        Comma-separated formats from json,md (default %q)\n", defaultFormats)
	fmt.Fprintln(w, "  -queries-json <path>  Optional frozen queries JSON overriding every case query (metadata query_mode=frozen-json)")
	fmt.Fprintln(w, "  -repeat <n>           Run the suite n times for the determinism check (default 1; quality/gate metrics compared)")
	fmt.Fprintln(w, "  -validate             Validate dataset schema/manifest sha256 and run the reference oracle only")
	fmt.Fprintln(w, "  -run-id               Write reports as <dataset>@<version>-<YYYYMMDDThhmmZ>-<sha7> from the manifest and commit")
	fmt.Fprintln(w, "  -h, --help            Show this help")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Outputs: <out>/<name>.json and <out>/<name>.md for selected formats.")
	fmt.Fprintln(w, "Run-id naming: evals@v3 -> <out>/evals@v3-<YYYYMMDDThhmmZ>-<sha7>.{json,md}.")
	fmt.Fprintln(w, "Model weights are never downloaded into the repository. Existing cache example:")
	fmt.Fprintln(w, "  OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models openlore-evals -systems A,B,C")
}
