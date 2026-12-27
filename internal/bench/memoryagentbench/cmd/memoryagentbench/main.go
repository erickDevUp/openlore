// Command memoryagentbench runs the retrieval-only MemoryAgentBench audition
// (LME(S*) and FactConsolidation SH/MH) against installed openlore binaries.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"openlore/internal/bench/memoryagentbench"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || isHelp(args[0]) {
		usage(stdout)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	switch args[0] {
	case "lme":
		return runLME(args[1:], stdout, stderr)
	case "fc":
		return runFC(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "memoryagentbench: unknown subcommand %q\n\n", args[0])
		usage(stderr)
		return 2
	}
}

func isHelp(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "-help"
}

func usage(w io.Writer) {
	fmt.Fprintln(w, `Usage: memoryagentbench <lme|fc> [flags]

Commands:
  lme   LME(S*) longmemeval_s* retrieval-only audition (5 dialogues, 300 questions)
  fc    FactConsolidation SH/MH x 6k/32k retrieval-only audition

Common flags:
  --openlore <path>         main openlore binary (default openlore)
  --broken-openlore <path>  negative-control binary (required for broken system)
  --cache-dir <dir>         ignored dataset cache (default $XDG_CACHE_HOME/openlore-bench/memoryagentbench, else OS user cache)
  --work-dir <dir>          scratch base for temp SQLite DBs
  --systems <list>          comma list of main-hybrid,lexical-only,broken (default all)
  --repeats <n>             independent repeats per system (default 2)
  --limit <n>               memory_search limit (default 10)
  --model <id>              registered embedding model id (default engine default granite fp32)
  --out-json <path>         immutable JSON report path (refuses overwrite)
  --out-md <path>           immutable Markdown report path (refuses overwrite)

LME flag:
  --lme-split-groups <n>    limit scoring to the first n question groups per dialogue; their gold sessions are ingested (0 = all)
  --lme-split-sessions <n>  also ingest the first n context sessions per dialogue as non-gold distractors (0 = none)

The report metadata records all pinned dataset/MQuAKE file SHA-256 values and
the extraction command; the raw datasets and extracted caches live outside the
repository and are verified on load.`)
}

type commonFlags struct {
	openlore string
	broken   string
	cacheDir string
	workDir  string
	systems  string
	repeats  int
	limit    int
	model    string
	outJSON  string
	outMD    string
}

func addCommon(fs *flag.FlagSet, c *commonFlags) {
	fs.StringVar(&c.openlore, "openlore", "openlore", "main openlore binary path or PATH name")
	fs.StringVar(&c.broken, "broken-openlore", "", "negative-control openlore binary path")
	fs.StringVar(&c.cacheDir, "cache-dir", memoryagentbench.DefaultCacheDir(), "ignored dataset cache directory")
	fs.StringVar(&c.workDir, "work-dir", "", "scratch base dir for temp SQLite DBs")
	fs.StringVar(&c.systems, "systems", "main-hybrid,lexical-only,broken", "comma-separated systems")
	fs.IntVar(&c.repeats, "repeats", 2, "repeats per system")
	fs.IntVar(&c.limit, "limit", 10, "memory_search limit")
	fs.StringVar(&c.model, "model", "", "registered embedding model id (empty = engine default granite fp32)")
	fs.StringVar(&c.outJSON, "out-json", "", "immutable JSON report path")
	fs.StringVar(&c.outMD, "out-md", "", "immutable Markdown report path")
}

func (c *commonFlags) common() memoryagentbench.CommonConfig {
	systems := make([]string, 0)
	for _, part := range strings.Split(c.systems, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			systems = append(systems, part)
		}
	}
	return memoryagentbench.CommonConfig{
		OpenLoreBinary: c.openlore,
		BrokenBinary:   c.broken,
		CacheDir:       c.cacheDir,
		WorkDir:        c.workDir,
		Systems:        systems,
		Repeats:        c.repeats,
		Limit:          c.limit,
		Model:          c.model,
		Now:            time.Now,
	}
}

func writeImmutable(jsonPath, mdPath string, report any, md string) error {
	if jsonPath == "" && mdPath == "" {
		return fmt.Errorf("at least one of --out-json/--out-md is required")
	}
	if jsonPath != "" {
		if _, err := os.Stat(jsonPath); err == nil {
			return fmt.Errorf("refusing to overwrite immutable report %s", jsonPath)
		}
	}
	if mdPath != "" {
		if _, err := os.Stat(mdPath); err == nil {
			return fmt.Errorf("refusing to overwrite immutable report %s", mdPath)
		}
	}
	if jsonPath != "" {
		if err := os.MkdirAll(filepath.Dir(jsonPath), 0o755); err != nil {
			return err
		}
		if err := memoryagentbench.WriteJSON(jsonPath, report); err != nil {
			return err
		}
	}
	if mdPath != "" {
		if err := os.MkdirAll(filepath.Dir(mdPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(mdPath, []byte(md), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func runLME(args []string, stdout, stderr io.Writer) int {
	for _, a := range args {
		if isHelp(a) {
			usage(stdout)
			return 0
		}
	}
	fs := flag.NewFlagSet("memoryagentbench lme", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var cf commonFlags
	addCommon(fs, &cf)
	splitGroups := fs.Int("lme-split-groups", 0, "limit scoring to first n question groups per dialogue (0 = all)")
	splitSessions := fs.Int("lme-split-sessions", 0, "ingest first n context sessions per dialogue as non-gold distractors (0 = none)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg := memoryagentbench.LMEConfig{CommonConfig: cf.common(), SplitGroupsPerDialogue: *splitGroups, SplitSessionsPerDialogue: *splitSessions}
	report, err := memoryagentbench.RunLME(cfg)
	if err != nil {
		fmt.Fprintf(stderr, "memoryagentbench lme: %v\n", err)
		return 1
	}
	if err := writeImmutable(cf.outJSON, cf.outMD, report, memoryagentbench.RenderLMEMarkdown(report)); err != nil {
		fmt.Fprintf(stderr, "memoryagentbench lme: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "memoryagentbench lme: wrote %d system(s), %d repeat(s)\n", len(report.Systems), cf.repeats)
	return 0
}

func runFC(args []string, stdout, stderr io.Writer) int {
	for _, a := range args {
		if isHelp(a) {
			usage(stdout)
			return 0
		}
	}
	fs := flag.NewFlagSet("memoryagentbench fc", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var cf commonFlags
	addCommon(fs, &cf)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg := memoryagentbench.FCConfig{CommonConfig: cf.common()}
	report, err := memoryagentbench.RunFC(cfg)
	if err != nil {
		fmt.Fprintf(stderr, "memoryagentbench fc: %v\n", err)
		return 1
	}
	if err := writeImmutable(cf.outJSON, cf.outMD, report, memoryagentbench.RenderFCMarkdown(report)); err != nil {
		fmt.Fprintf(stderr, "memoryagentbench fc: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "memoryagentbench fc: wrote %d system(s), %d repeat(s)\n", len(report.Systems), cf.repeats)
	return 0
}
