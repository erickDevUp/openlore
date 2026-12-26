package precisionmembench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// VendorBaseline records one published vendor baseline from the pinned
// PrecisionMemBench repository snapshot.
type VendorBaseline struct {
	Name     string `json:"name"`
	Source   string `json:"source"`
	Headline string `json:"headline"`
}

// PublishedBaselineInfo records the audition's attempt to reproduce a vendor
// baseline in the retrieval-only protocol.
type PublishedBaselineInfo struct {
	VendorBaselines []VendorBaseline `json:"vendor_baselines"`
	Attempted       string           `json:"attempted"`
	Status          string           `json:"status"` // reproduced | not-reproducible | not-attempted
	Note            string           `json:"note"`
	VerdictCap      string           `json:"verdict_cap_if_not_reproduced"`
}

// DefaultPublishedBaselineInfo returns the vendor baseline table and default
// not-attempted status.
func DefaultPublishedBaselineInfo() PublishedBaselineInfo {
	return PublishedBaselineInfo{
		VendorBaselines: []VendorBaseline{
			{Name: "tenure", Source: "test-results/baseline/retrieval-report-tenure.json", Headline: "77/77 passed; mean precision 1.0; mean recall 1.0; p50 9.25 ms"},
			{Name: "open-knowledge-format", Source: "test-results/baseline/retrieval-report-open-knowledge-format.json", Headline: "36/77 passed; mean precision 0.4685; mean recall 0.9147"},
			{Name: "vector (mxbai)", Source: "test-results/baseline/retrieval-report-vector.json", Headline: "11/77 passed; mean precision 0.0876; mean recall 1.0; p50 71.87 ms"},
			{Name: "vector (nomic)", Source: "test-results/baseline/nomic-retrieval-report-vector.json", Headline: "11/77 passed; mean precision 0.0876; mean recall 1.0; p50 34.18 ms"},
			{Name: "mem0", Source: "test-results/baseline/retrieval-report-mem0.json", Headline: "9/77 passed; mean precision 0.0552; mean recall 0.9884"},
		},
		Attempted:  "vector baseline (committed nomic-embed-text seed embeddings + Ollama query embedding + MongoDB Atlas Local $vectorSearch)",
		Status:     "not-attempted",
		Note:       "No published vendor baseline is reproducible in this offline US$0 retrieval-only OpenLore protocol by default; see docs/design/evals/auditions/precisionmembench.md.",
		VerdictCap: "gate-only",
	}
}

// MetricDelta records main vs lexical for one primary metric.
type MetricDelta struct {
	Main            float64 `json:"main"`
	Lexical         float64 `json:"lexical"`
	Delta           float64 `json:"delta_main_minus_lexical"`
	BeatsNoiseFloor bool    `json:"beats_noise_floor"`
}

// RuleEvaluation records the pre-registered audition rule checks and verdict.
type RuleEvaluation struct {
	NoiseFloor                  float64                `json:"noise_floor"`
	MainVsLexical               map[string]MetricDelta `json:"main_vs_lexical"`
	MainBeatsLexicalMetrics     int                    `json:"main_beats_lexical_metric_count"`
	MainBeatsLexicalAtLeastTwo  bool                   `json:"main_beats_lexical_at_least_two"`
	BrokenMustExcludeViolations int                    `json:"broken_must_exclude_violations_max"`
	BrokenScopeViolationItems   int                    `json:"broken_scope_violation_items_max"`
	BrokenMaxDrop               float64                `json:"broken_max_drop"`
	BrokenMaxDropMetric         string                 `json:"broken_max_drop_metric"`
	BrokenGatePassed            bool                   `json:"broken_gate_passed"`
	RuntimeUnder2Min            bool                   `json:"runtime_under_2min"`
	MaxRuntimeSeconds           float64                `json:"max_runtime_seconds"`
	BaselineReproduced          bool                   `json:"baseline_reproduced"`
	CostUSD                     int                    `json:"cost_usd"`
	Verdict                     string                 `json:"verdict"`
	Justification               string                 `json:"justification"`
}

// AuditionReport is the combined audition summary across the three systems.
// Detailed per-case reports are written alongside it as per-system reports.
type AuditionReport struct {
	SchemaVersion      int                   `json:"schema_version"`
	GeneratedAt        string                `json:"generated_at"`
	EngineCommit       string                `json:"engine_commit"`
	BrokenEngineCommit string                `json:"broken_engine_commit,omitempty"`
	Dataset            DatasetReportMeta     `json:"dataset"`
	Caveat             string                `json:"caveat"`
	PublishedBaseline  PublishedBaselineInfo `json:"published_baseline"`
	RuleEvaluation     RuleEvaluation        `json:"rule_evaluation"`
	Systems            map[string]*Report    `json:"systems"`
	SystemOrder        []string              `json:"system_order"`
}

// EvaluateAudition applies the pre-registered rule.
func EvaluateAudition(main, lexical, broken *Report, baseline PublishedBaselineInfo) RuleEvaluation {
	noiseFloor := main.Aggregate.NoiseFloor
	if lexical.Aggregate.NoiseFloor > noiseFloor {
		noiseFloor = lexical.Aggregate.NoiseFloor
	}
	if broken.Aggregate.NoiseFloor > noiseFloor {
		noiseFloor = broken.Aggregate.NoiseFloor
	}
	ev := RuleEvaluation{
		NoiseFloor:         noiseFloor,
		MainVsLexical:      make(map[string]MetricDelta, len(PrimaryMetrics)),
		BaselineReproduced: baseline.Status == "reproduced",
		CostUSD:            0,
	}
	for _, name := range PrimaryMetrics {
		mMain := main.Aggregate.Metrics[name].Mean
		mLex := lexical.Aggregate.Metrics[name].Mean
		delta := mMain - mLex
		beats := delta > noiseFloor
		if beats {
			ev.MainBeatsLexicalMetrics++
		}
		ev.MainVsLexical[name] = MetricDelta{
			Main: mMain, Lexical: mLex, Delta: delta, BeatsNoiseFloor: beats,
		}
	}
	ev.MainBeatsLexicalAtLeastTwo = ev.MainBeatsLexicalMetrics >= 2

	maxMustExclude, maxScope := 0, 0
	for _, rep := range broken.Repeats {
		if rep.CombinedMetrics.MustExcludeViolations > maxMustExclude {
			maxMustExclude = rep.CombinedMetrics.MustExcludeViolations
		}
		if rep.CombinedMetrics.ScopeViolationItems > maxScope {
			maxScope = rep.CombinedMetrics.ScopeViolationItems
		}
	}
	ev.BrokenMustExcludeViolations = maxMustExclude
	ev.BrokenScopeViolationItems = maxScope
	for _, name := range PrimaryMetrics {
		mMain := main.Aggregate.Metrics[name].Mean
		mBroken := broken.Aggregate.Metrics[name].Mean
		drop := mMain - mBroken
		if drop > ev.BrokenMaxDrop {
			ev.BrokenMaxDrop = drop
			ev.BrokenMaxDropMetric = name
		}
	}
	ev.BrokenGatePassed = maxMustExclude > 0 || maxScope > 0 || ev.BrokenMaxDrop >= 0.10

	ev.MaxRuntimeSeconds = main.Aggregate.MaxRuntimeSeconds
	for _, r := range []*Report{lexical, broken} {
		if r.Aggregate.MaxRuntimeSeconds > ev.MaxRuntimeSeconds {
			ev.MaxRuntimeSeconds = r.Aggregate.MaxRuntimeSeconds
		}
	}
	ev.RuntimeUnder2Min = ev.MaxRuntimeSeconds < 120

	switch {
	case !ev.MainBeatsLexicalAtLeastTwo || !ev.BrokenGatePassed:
		ev.Verdict = "discard"
	case !ev.BaselineReproduced || !ev.RuntimeUnder2Min:
		ev.Verdict = "gate-only"
	default:
		ev.Verdict = "enter"
	}
	ev.Justification = fmt.Sprintf(
		"main %s lexical on %d/%d primary metrics above noise floor %.4f (need >=2); broken scope-off mustExcludeViolations=%d scopeViolationItems=%d maxDrop=%.4f (%s) gate=%t; published baseline reproduced=%t; max repeat runtime %.2f s (<120s=%t); cost US$%d; verdict=%s.",
		compareWord(ev.MainBeatsLexicalMetrics), ev.MainBeatsLexicalMetrics, len(PrimaryMetrics), noiseFloor,
		maxMustExclude, maxScope, ev.BrokenMaxDrop, ev.BrokenMaxDropMetric, ev.BrokenGatePassed,
		ev.BaselineReproduced, ev.MaxRuntimeSeconds, ev.RuntimeUnder2Min, ev.CostUSD, ev.Verdict,
	)
	return ev
}

func compareWord(n int) string {
	if n > 0 {
		return "beats"
	}
	return "does not beat"
}

// MarshalAuditionJSON renders the combined audition report JSON.
func MarshalAuditionJSON(report *AuditionReport) ([]byte, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("precisionmembench: encode audition json: %w", err)
	}
	return append(data, '\n'), nil
}

// WriteAuditionReport writes the combined JSON and Markdown report files.
func WriteAuditionReport(report *AuditionReport, jsonPath, mdPath string) error {
	data, err := MarshalAuditionJSON(report)
	if err != nil {
		return err
	}
	if jsonPath != "" {
		if err := writeFile(jsonPath, data); err != nil {
			return err
		}
	}
	if mdPath != "" {
		if err := writeFile(mdPath, []byte(RenderAuditionMarkdown(report))); err != nil {
			return err
		}
	}
	return nil
}

// RenderAuditionMarkdown renders the combined audition summary.
func RenderAuditionMarkdown(report *AuditionReport) string {
	var b strings.Builder
	b.WriteString("# OpenLore PrecisionMemBench audition\n\n")
	fmt.Fprintf(&b, "> **Caveat:** %s\n\n", report.Caveat)
	fmt.Fprintf(&b, "- Generated (UTC): `%s`\n", report.GeneratedAt)
	fmt.Fprintf(&b, "- Engine commit: `%s`\n", report.EngineCommit)
	if report.BrokenEngineCommit != "" {
		fmt.Fprintf(&b, "- Broken-build commit (scratch copy of same engine): `%s`\n", report.BrokenEngineCommit)
	}
	ds := report.Dataset
	fmt.Fprintf(&b, "- Dataset: `%s` (%s, commit `%s`, license %s)\n", ds.Name, ds.Source, ds.Commit, ds.License)
	for _, f := range ds.Files {
		fmt.Fprintf(&b, "- Fixture `%s`: sha256 `%s`, %d bytes\n", f.Name, f.SHA256, f.Bytes)
	}
	fmt.Fprintf(&b, "- Counts: beliefs=%d, single-turn cases=%d, sessions=%d, session turns=%d\n\n", ds.Counts.Beliefs, ds.Counts.Cases, ds.Counts.Sessions, ds.Counts.SessionTurns)

	b.WriteString("## Systems\n\n")
	b.WriteString("| System | Mode | OpenLore version | Binary sha256 | Model | Max repeat runtime s | Peak RSS MiB | DB disk MiB max | Ingest beliefs/s | Queries |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	order := append([]string(nil), report.SystemOrder...)
	if len(order) == 0 {
		for k := range report.Systems {
			order = append(order, k)
		}
		sort.Strings(order)
	}
	for _, key := range order {
		r := report.Systems[key]
		if r == nil {
			continue
		}
		maxRSS := 0.0
		maxDisk := 0.0
		ingestRate := 0.0
		if len(r.Repeats) > 0 {
			rep := r.Repeats[0]
			maxRSS = rep.Resources.PeakRSSMiB
			maxDisk = rep.Resources.DiskMiBMax
			ingestRate = rep.Resources.IngestBeliefsPerSecond
			for _, rp := range r.Repeats {
				if rp.Resources.PeakRSSMiB > maxRSS {
					maxRSS = rp.Resources.PeakRSSMiB
				}
				if rp.Resources.DiskMiBMax > maxDisk {
					maxDisk = rp.Resources.DiskMiBMax
				}
				if rp.Resources.IngestBeliefsPerSecond > 0 && (ingestRate == 0 || rp.Resources.IngestBeliefsPerSecond < ingestRate) {
					ingestRate = rp.Resources.IngestBeliefsPerSecond
				}
			}
		}
		queries := 0
		if len(r.Repeats) > 0 {
			queries = r.Repeats[0].Resources.SearchQueries
		}
		fmt.Fprintf(&b, "| %s | %s | %s | `%s` | %s | %.2f | %.2f | %.2f | %.2f | %d |\n",
			key, r.Metadata.Engine.Mode, r.Metadata.Engine.OpenLoreVersion, r.Metadata.Engine.OpenLoreBinarySHA256,
			r.Metadata.Model.Name, r.Aggregate.MaxRuntimeSeconds, maxRSS, maxDisk, ingestRate, queries)
	}
	b.WriteString("\n")

	b.WriteString("## Primary metrics by system (mean across repeats, repeat range)\n\n")
	b.WriteString("| System | Metric | Mean | Min | Max | Range |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	for _, key := range order {
		r := report.Systems[key]
		if r == nil {
			continue
		}
		for _, name := range PrimaryMetrics {
			m := r.Aggregate.Metrics[name]
			fmt.Fprintf(&b, "| %s | %s | %.4f | %.4f | %.4f | %.4f |\n", key, name, m.Mean, m.Min, m.Max, m.Range)
		}
	}
	b.WriteString("\n")

	b.WriteString("## Published vendor baseline reproduction\n\n")
	pb := report.PublishedBaseline
	fmt.Fprintf(&b, "- Status: `%s`\n", pb.Status)
	fmt.Fprintf(&b, "- Attempted: %s\n", pb.Attempted)
	fmt.Fprintf(&b, "- Note: %s\n", pb.Note)
	b.WriteString("- Vendor published baselines:\n")
	for _, vb := range pb.VendorBaselines {
		fmt.Fprintf(&b, "  - `%s` (%s): %s\n", vb.Name, vb.Source, vb.Headline)
	}
	b.WriteString("\n")

	ev := report.RuleEvaluation
	b.WriteString("## Pre-registered rule evaluation and verdict\n\n")
	fmt.Fprintf(&b, "- Noise floor (max repeat range over primary metrics/systems): `%.4f`\n", ev.NoiseFloor)
	fmt.Fprintf(&b, "- Main beats lexical above noise floor on %d/%d primary metrics: `%t`\n", ev.MainBeatsLexicalMetrics, len(PrimaryMetrics), ev.MainBeatsLexicalAtLeastTwo)
	fmt.Fprintf(&b, "- Broken build mustExclude violations: `%d`; scope violation items: `%d`; max drop vs main: `%.4f` (`%s`); broken gate passed: `%t`\n",
		ev.BrokenMustExcludeViolations, ev.BrokenScopeViolationItems, ev.BrokenMaxDrop, ev.BrokenMaxDropMetric, ev.BrokenGatePassed)
	fmt.Fprintf(&b, "- Published baseline reproduced: `%t`; max repeat runtime: `%.2f s` (<120s: `%t`); cost: US$%d\n", ev.BaselineReproduced, ev.MaxRuntimeSeconds, ev.RuntimeUnder2Min, ev.CostUSD)
	fmt.Fprintf(&b, "- **Verdict: `%s`**\n\n", ev.Verdict)
	fmt.Fprintf(&b, "Justification: %s\n\n", ev.Justification)

	b.WriteString("### Main vs lexical deltas\n\n")
	b.WriteString("| Metric | Main | Lexical | Delta | Beats noise floor |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, name := range PrimaryMetrics {
		d := ev.MainVsLexical[name]
		fmt.Fprintf(&b, "| %s | %.4f | %.4f | %+.4f | %t |\n", name, d.Main, d.Lexical, d.Delta, d.BeatsNoiseFloor)
	}
	b.WriteString("\n")
	b.WriteString("Detailed per-case reports for each system are written alongside this summary in the same output directory.\n")
	return b.String()
}

// AuditionDirNames returns the three report base names used by the audition CLI.
func AuditionDirNames() map[string]string {
	return map[string]string{
		SystemMain:    "precisionmembench-main-hybrid",
		SystemLexical: "precisionmembench-lexical-only",
		SystemBroken:  "precisionmembench-broken-scope-off",
	}
}

// WriteAudition runs and writes the three per-system reports plus the combined
// audition summary into outDir. baseline must be supplied by the caller.
func WriteAudition(outDir string, main, lexical, broken *Report, baseline PublishedBaselineInfo, engineCommit, brokenCommit string) (*AuditionReport, error) {
	if strings.TrimSpace(outDir) == "" {
		return nil, fmt.Errorf("precisionmembench: out-dir is required")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("precisionmembench: create out dir %q: %w", outDir, err)
	}
	names := AuditionDirNames()
	for key, rep := range map[string]*Report{SystemMain: main, SystemLexical: lexical, SystemBroken: broken} {
		base := names[key]
		if err := WriteReports(rep, filepath.Join(outDir, base+".json"), filepath.Join(outDir, base+".md")); err != nil {
			return nil, err
		}
	}
	audition := &AuditionReport{
		SchemaVersion:      SchemaVersion,
		GeneratedAt:        time.Now().UTC().Format(time.RFC3339),
		EngineCommit:       engineCommit,
		BrokenEngineCommit: brokenCommit,
		Dataset:            main.Metadata.Dataset,
		Caveat:             Caveat,
		PublishedBaseline:  baseline,
		RuleEvaluation:     EvaluateAudition(main, lexical, broken, baseline),
		Systems: map[string]*Report{
			SystemMain:    main,
			SystemLexical: lexical,
			SystemBroken:  broken,
		},
		SystemOrder: []string{SystemMain, SystemLexical, SystemBroken},
	}
	if err := WriteAuditionReport(audition,
		filepath.Join(outDir, "precisionmembench-audition.json"),
		filepath.Join(outDir, "precisionmembench-audition.md"),
	); err != nil {
		return nil, err
	}
	return audition, nil
}
