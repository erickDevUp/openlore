package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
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
	fs.StringVar(&casesPath, "cases", casesPath, "dataset JSONL path")
	fs.StringVar(&outDir, "out", outDir, "output directory for reports")
	fs.StringVar(&name, "name", name, "report base filename (without extension)")
	fs.StringVar(&systemsRaw, "systems", systemsRaw, "comma-separated systems to run (A,B,C)")
	fs.StringVar(&modelCache, "model-cache", modelCache, "embedding model cache directory (env OPENLORE_MODEL_CACHE)")
	fs.StringVar(&modelID, "model", modelID, "registered embedding model id for system C")
	fs.StringVar(&formatsRaw, "format", formatsRaw, "comma-separated report formats (json,md)")
	fs.StringVar(&queriesJSONPath, "queries-json", queriesJSONPath, "optional frozen queries JSON overriding every case query")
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

	casePaths, err := resolveCasesPaths(casesPath)
	if err != nil {
		fmt.Fprintf(stderr, "openlore-evals: %v\n", err)
		return 2
	}
	cfg := evals.Config{
		CasesPaths:      casePaths,
		QueriesJSONPath: queriesJSONPath,
		Systems:         systems,
		ModelCacheDir:   modelCache,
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
	if meta := report.Metadata; meta.QueryMode != "" && meta.QueriesJSON != nil {
		fmt.Fprintf(stdout, "  query_mode=%s queries_json=%s sha256=%s (evaluated queries are NOT dataset queries)\n",
			meta.QueryMode, meta.QueriesJSON.Path, meta.QueriesJSON.SHA256)
	}
	leaks := 0
	expiredFuture := 0
	superseded := 0
	isolationViolations := 0
	abstentionLeaks := 0
	for _, system := range report.Metadata.Systems {
		m := report.Systems[system].Overall
		leaks += m.Leaks
		expiredFuture += m.ExpiredOrFutureLeaks
		superseded += m.SupersededLeaks
		isolationViolations += m.IsolationViolations
		abstentionLeaks += m.AbstentionLeaks
		fmt.Fprintf(stdout, "  %s: recall@1=%.3f recall@3=%.3f recall@10=%.3f mrr=%.3f ndcg@10=%.3f leaks=%d latency_p50=%.3fms latency_p95=%.3fms context_mean=%.1f expired_or_future_leaks=%d superseded_leaks=%d isolation_violations=%d abstention_leaks=%d as_of_accuracy=%.3f lineage_chain_correct=%d/%d expected_fail_observed=%d/%d\n",
			system, m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10, m.Leaks, m.LatencyMsP50, m.LatencyMsP95, m.ContextTokensMean,
			m.ExpiredOrFutureLeaks, m.SupersededLeaks, m.IsolationViolations, m.AbstentionLeaks, m.AsOfAccuracy,
			m.LineageChainCorrect, m.LineageCases, m.ExpectedFailObserved, m.ExpectedFailCases)
	}
	for _, path := range written {
		fmt.Fprintf(stdout, "wrote %s\n", path)
	}
	if leaks > 0 {
		fmt.Fprintf(stderr, "openlore-evals: isolation leaks detected (total %d); leaks must be 0\n", leaks)
		return 1
	}
	if expiredFuture > 0 || superseded > 0 || isolationViolations > 0 || abstentionLeaks > 0 {
		fmt.Fprintf(stderr, "openlore-evals: v2 violations detected (expired_or_future=%d superseded=%d isolation=%d abstention=%d); must be 0\n",
			expiredFuture, superseded, isolationViolations, abstentionLeaks)
		return 1
	}
	return 0
}

type datasetManifest struct {
	Files []struct {
		Path string `json:"path"`
	} `json:"files"`
}

// resolveCasesPaths expands -cases: single file, comma-separated files, or a
// directory containing manifest.json (or sorted *.jsonl files).
func resolveCasesPaths(raw string) ([]string, error) {
	items := splitCommaList(raw)
	if len(items) == 0 {
		return nil, errors.New("-cases must not be empty")
	}
	paths := make([]string, 0, len(items))
	for _, item := range items {
		info, err := os.Stat(item)
		if err != nil {
			paths = append(paths, item)
			continue
		}
		if !info.IsDir() {
			paths = append(paths, item)
			continue
		}
		manifestPath := filepath.Join(item, "manifest.json")
		if data, err := os.ReadFile(manifestPath); err == nil {
			var manifest datasetManifest
			if err := json.Unmarshal(data, &manifest); err != nil {
				return nil, fmt.Errorf("decode %q: %w", manifestPath, err)
			}
			if len(manifest.Files) == 0 {
				return nil, fmt.Errorf("%q lists no files", manifestPath)
			}
			for _, f := range manifest.Files {
				if strings.TrimSpace(f.Path) == "" {
					return nil, fmt.Errorf("%q has an empty file path", manifestPath)
				}
				paths = append(paths, filepath.Join(item, f.Path))
			}
			continue
		}
		matches, err := filepath.Glob(filepath.Join(item, "*.jsonl"))
		if err != nil {
			return nil, fmt.Errorf("glob %q: %w", item, err)
		}
		sort.Strings(matches)
		if len(matches) == 0 {
			return nil, fmt.Errorf("directory %q has no manifest.json or *.jsonl files", item)
		}
		paths = append(paths, matches...)
	}
	if len(paths) == 0 {
		return nil, errors.New("-cases resolved no dataset files")
	}
	return paths, nil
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
	fmt.Fprintf(w, "  -cases <path>         Dataset JSONL path, comma list, or directory with manifest.json (default %q)\n", defaultCasesPath)
	fmt.Fprintf(w, "  -out <dir>            Report output directory (default %q)\n", defaultOutDir)
	fmt.Fprintf(w, "  -name <base>          Report base filename without extension (default %q)\n", defaultName)
	fmt.Fprintf(w, "  -systems <list>       Comma-separated systems from A,B,C (default %q)\n", defaultSystems)
	fmt.Fprintf(w, "  -model <id>           Registered embedding model id for system C (default %q; registered: %s)\n", modelregistry.Default().ID, strings.Join(modelregistry.IDs(), ", "))
	fmt.Fprintf(w, "  -model-cache <dir>    Embedding model cache dir (default env OPENLORE_MODEL_CACHE, else user cache)\n")
	fmt.Fprintf(w, "  -format <list>        Comma-separated formats from json,md (default %q)\n", defaultFormats)
	fmt.Fprintln(w, "  -queries-json <path>  Optional frozen queries JSON overriding every case query (metadata query_mode=frozen-json)")
	fmt.Fprintln(w, "  -h, --help            Show this help")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Outputs: <out>/<name>.json and <out>/<name>.md for selected formats.")
	fmt.Fprintln(w, "Model weights are never downloaded into the repository. Existing cache example:")
	fmt.Fprintln(w, "  OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models openlore-evals -systems A,B,C")
}
