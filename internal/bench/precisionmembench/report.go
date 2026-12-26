package precisionmembench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"openlore/internal/evals"
)

// SchemaVersion is the JSON report schema version.
const SchemaVersion = 1

// Caveat is printed prominently in every report: this is our retrieval-only
// adaptation of a vendor-made benchmark with a small N.
const Caveat = "Vendor-made benchmark with small N (35 seed beliefs; 77 single-turn cases + 12 session turn assertions); our numbers are a retrieval-only OpenLore adaptation, not the official vendor protocol or leaderboard; English-only; no LLM judge; US$0 retrieval-only."

// System labels recorded in reports.
const (
	SystemMain    = "main-hybrid"
	SystemLexical = "lexical-only"
	SystemBroken  = "broken-scope-off"
)

// PrimaryMetrics are the pre-registered quality metrics used by the audition
// rule (higher is better).
var PrimaryMetrics = []string{
	"mean_precision",
	"mean_recall",
	"pass_rate",
	"must_exclude_accuracy",
	"scope_accuracy",
	"supersession_chain_accuracy",
	"cross_user_isolation_accuracy",
}

const (
	DefaultLimit = 20

	ExpectedMapping  = "beliefs.seed.json (35 beliefs) -> memory_remember per belief with kind=belief and content = canonical_name + aliases + content + why_it_matters (vendor BaseAdapter.beliefToText); tags belief_id, user, scope (first/only scope), type, pinned, epistemic, superseded, resolved; read back via memory_read and verified"
	ForbiddenMapping = "case expect.*.mustExclude (relevantBeliefs, pinnedFacts, openQuestions; plus session noiseCheck.mustNotSurface) -> forbidden_ids; expected_ids = relevantBeliefs.shouldOnlyInclude when present else mustInclude"
	SearchMapping    = "per case: query = verbatim case.query (session turn: userMessage), user = case.userId else test-user, scopes = case.scope; one memory_search per scope with tags {user, scope} at limit = budget.maxBeliefs or 20, results interleaved/deduped by belief_id via memory_read tags (vendor BaseAdapter single-scope provider multi-scope behavior), pinned-fact IDs excluded, relation participants expanded, capped at maxBeliefs - pinnedFactCount; no search when query is whitespace or maxBeliefs=0"
	PassRule         = "case passed = relevantBeliefs constraints satisfied (shouldOnlyInclude exact set when present, else mustInclude/shouldInclude, orderedBefore, max/minCount) AND no explicit forbidden_id surfaced AND every returned belief is in case.scope AND no superseded or resolved belief surfaced AND every returned belief belongs to the effective user"
	PrecisionRule    = "per case precision = hits/len(retrieved), null when retrieved and expected are both empty, 0 when retrieved empty and expected non-empty; recall = hits/len(expected), null when expected empty; means are over non-null cases (vendor buildRetrievalReport rule)"
	MetricDefs       = "must_exclude_accuracy = 1 - (leaked explicit forbidden_id occurrences)/(total explicit forbidden_id checks); scope_accuracy = fraction of cases with no returned belief whose scope is disjoint from case.scope; supersession_chain_accuracy = pass fraction over cases in category 'Supersession chain exclusion' with no superseded belief returned; cross_user_isolation_accuracy = pass fraction over cases in category 'Cross-user isolation' with no other-user belief returned and no explicit forbidden_id leaked"
)

// DatasetCounts records fixture counts.
type DatasetCounts struct {
	Beliefs      int `json:"beliefs"`
	Cases        int `json:"cases"`
	Sessions     int `json:"sessions"`
	SessionTurns int `json:"session_turns"`
	Users        int `json:"users"`
}

// DatasetReportMeta records pinned dataset provenance in the report.
type DatasetReportMeta struct {
	Name    string        `json:"name"`
	Source  string        `json:"source"`
	URL     string        `json:"url"`
	Commit  string        `json:"commit"`
	License string        `json:"license"`
	Author  string        `json:"author"`
	Pinned  bool          `json:"pinned"`
	Files   []FileMeta    `json:"files"`
	Counts  DatasetCounts `json:"counts"`
}

// ModelMeta records the embedding model / mode identity.
type ModelMeta struct {
	Name           string `json:"name"`
	BankMode       string `json:"bank_mode"`
	Revision       string `json:"revision,omitempty"`
	Dims           int    `json:"dims,omitempty"`
	ONNXFile       string `json:"onnx_file,omitempty"`
	Precision      string `json:"precision,omitempty"`
	ONNXSHA256     string `json:"onnx_sha256,omitempty"`
	ONNXBytes      int64  `json:"onnx_bytes,omitempty"`
	ModelDiskBytes int64  `json:"model_disk_bytes,omitempty"`
}

// EngineMeta records engine/system provenance.
type EngineMeta struct {
	System               string `json:"system"`
	Mode                 string `json:"mode"`
	OpenLoreVersion      string `json:"openlore_version"`
	OpenLoreBinarySHA256 string `json:"openlore_binary_sha256"`
	EngineCommit         string `json:"engine_commit,omitempty"`
	HarnessBinarySHA256  string `json:"harness_binary_sha256"`
	LexicalOnly          bool   `json:"lexical_only"`
	ModeNote             string `json:"mode_note"`
	BrokenPatchNote      string `json:"broken_patch_note,omitempty"`
}

// SuiteResources records per-suite resource measurements for one repeat.
type SuiteResources struct {
	BeliefsIngested        int     `json:"beliefs_ingested"`
	IngestSeconds          float64 `json:"ingest_seconds"`
	IngestBeliefsPerSecond float64 `json:"ingest_beliefs_per_second"`
	Queries                int     `json:"queries"`
	PeakRSSBytes           uint64  `json:"peak_rss_bytes"`
	PeakRSSMiB             float64 `json:"peak_rss_mib"`
	DiskBytes              int64   `json:"disk_bytes"`
	DiskMiB                float64 `json:"disk_mib"`
	RuntimeSeconds         float64 `json:"runtime_seconds"`
}

// ResourcesMeta records resources for one repeat (both suites).
type ResourcesMeta struct {
	SingleTurn             SuiteResources `json:"single_turn"`
	Session                SuiteResources `json:"session"`
	PeakRSSBytes           uint64         `json:"peak_rss_bytes"`
	PeakRSSMiB             float64        `json:"peak_rss_mib"`
	PeakRSSMethod          string         `json:"peak_rss_method"`
	DiskBytesMax           int64          `json:"disk_bytes_max"`
	DiskMiBMax             float64        `json:"disk_mib_max"`
	DiskMethod             string         `json:"disk_method"`
	IngestBeliefs          int            `json:"ingest_beliefs"`
	IngestSeconds          float64        `json:"ingest_seconds"`
	IngestBeliefsPerSecond float64        `json:"ingest_beliefs_per_second"`
	SearchQueries          int            `json:"search_queries"`
	RuntimeSeconds         float64        `json:"runtime_seconds"`
}

// RulesMeta records the deterministic mapping and scoring rules.
type RulesMeta struct {
	ExpectedMapping   string `json:"expected_mapping"`
	ForbiddenMapping  string `json:"forbidden_mapping"`
	SearchMapping     string `json:"search_mapping"`
	PassRule          string `json:"pass_rule"`
	PrecisionRule     string `json:"precision_recall_rule"`
	MetricDefinitions string `json:"metric_definitions"`
	Limit             int    `json:"default_limit"`
	CostUSD           int    `json:"cost_usd"`
}

// HostMeta records host/runtime identity.
type HostMeta struct {
	GOOS   string `json:"goos"`
	GOARCH string `json:"goarch"`
}

// ReportMetadata is the reproducibility metadata of a system report.
type ReportMetadata struct {
	GeneratedAt string            `json:"generated_at"`
	Dataset     DatasetReportMeta `json:"dataset"`
	Engine      EngineMeta        `json:"engine"`
	Model       ModelMeta         `json:"model"`
	Repeats     int               `json:"repeats"`
	Host        HostMeta          `json:"host"`
	Caveat      string            `json:"caveat"`
}

// LatencyStats holds latency percentiles in milliseconds.
type LatencyStats struct {
	Queries int     `json:"queries"`
	MeanMs  float64 `json:"mean_ms"`
	P50Ms   float64 `json:"p50_ms"`
	P95Ms   float64 `json:"p95_ms"`
}

// RankingSummary aggregates ranking metrics over cases with a non-empty
// expected set (ranking uses the first 10 returned items).
type RankingSummary struct {
	Cases      int     `json:"cases"`
	RecallAt1  float64 `json:"recall_at_1"`
	RecallAt3  float64 `json:"recall_at_3"`
	RecallAt10 float64 `json:"recall_at_10"`
	MRR        float64 `json:"mrr"`
	NDCGAt10   float64 `json:"ndcg_at_10"`
}

// CategoryMetrics aggregates metrics per vendor category.
type CategoryMetrics struct {
	Category            string   `json:"category"`
	Cases               int      `json:"cases"`
	Passed              int      `json:"passed"`
	PassRate            float64  `json:"pass_rate"`
	MeanPrecision       *float64 `json:"mean_precision"`
	MeanRecall          *float64 `json:"mean_recall"`
	ScopeViolationCases int      `json:"scope_violation_cases"`
}

// SuiteMetrics is the aggregate metric block for one suite (single-turn or
// session) of one repeat.
type SuiteMetrics struct {
	Cases                         int               `json:"cases"`
	MeanPrecision                 *float64          `json:"mean_precision"`
	MeanRecall                    *float64          `json:"mean_recall"`
	PrecisionCases                int               `json:"precision_cases"`
	RecallCases                   int               `json:"recall_cases"`
	Passed                        int               `json:"passed"`
	PassRate                      float64           `json:"pass_rate"`
	MustExcludeChecks             int               `json:"must_exclude_checks"`
	MustExcludeViolations         int               `json:"must_exclude_violations"`
	MustExcludeAccuracy           *float64          `json:"must_exclude_accuracy"`
	CasesWithMustExcludeViolation int               `json:"cases_with_must_exclude_violation"`
	ScopeViolationCases           int               `json:"scope_violation_cases"`
	ScopeViolationItems           int               `json:"scope_violation_items"`
	ScopeAccuracy                 float64           `json:"scope_accuracy"`
	SupersessionChainCases        int               `json:"supersession_chain_cases"`
	SupersessionChainPassed       int               `json:"supersession_chain_passed"`
	SupersessionChainAccuracy     float64           `json:"supersession_chain_accuracy"`
	SupersededLeakItems           int               `json:"superseded_leak_items"`
	CrossUserIsolationCases       int               `json:"cross_user_isolation_cases"`
	CrossUserIsolationPassed      int               `json:"cross_user_isolation_passed"`
	CrossUserIsolationAccuracy    float64           `json:"cross_user_isolation_accuracy"`
	CrossUserLeakItems            int               `json:"cross_user_leak_items"`
	ResolvedLeakItems             int               `json:"resolved_leak_items"`
	Categories                    []CategoryMetrics `json:"categories"`
	Ranking                       RankingSummary    `json:"ranking"`
	Latency                       LatencyStats      `json:"latency"`
}

// CaseResult preserves per-case metrics and audit references. Dataset text is
// not duplicated beyond the query already present in the public fixture.
type CaseResult struct {
	CaseID               string              `json:"case_id"`
	Category             string              `json:"category"`
	Description          string              `json:"description,omitempty"`
	SessionCaseID        string              `json:"session_case_id,omitempty"`
	TurnIndex            *int                `json:"turn_index,omitempty"`
	UserID               string              `json:"user_id"`
	Scope                []string            `json:"scope"`
	Query                string              `json:"query"`
	ExpectedIDs          []string            `json:"expected_ids"`
	ForbiddenIDs         []string            `json:"forbidden_ids"`
	RetrievedIDs         []string            `json:"retrieved_ids"`
	RetrievedCount       int                 `json:"retrieved_count"`
	Precision            *float64            `json:"retrieval_precision"`
	Recall               *float64            `json:"retrieval_recall"`
	Passed               bool                `json:"passed"`
	Failures             []string            `json:"failures"`
	ForbiddenViolations  []string            `json:"forbidden_violations"`
	ScopeViolations      []string            `json:"scope_violations"`
	SupersededViolations []string            `json:"superseded_violations"`
	ResolvedViolations   []string            `json:"resolved_violations"`
	UserViolations       []string            `json:"user_violations"`
	Ranking              *evals.RankingScore `json:"ranking,omitempty"`
	LatencyMs            float64             `json:"latency_ms"`
}

// SuiteResult is one suite run (77 single-turn cases or 12 session turns).
type SuiteResult struct {
	Metrics SuiteMetrics `json:"metrics"`
	Cases   []CaseResult `json:"cases"`
}

// RepeatResult is one independent fresh-DB repeat of a system.
type RepeatResult struct {
	Repeat          int           `json:"repeat"`
	StartedAt       string        `json:"started_at"`
	RuntimeSeconds  float64       `json:"runtime_seconds"`
	SingleTurn      SuiteResult   `json:"single_turn"`
	Session         SuiteResult   `json:"session"`
	CombinedMetrics SuiteMetrics  `json:"combined_metrics"`
	Resources       ResourcesMeta `json:"resources"`
}

// MetricAggregate summarizes one primary metric across repeats.
type MetricAggregate struct {
	Mean   float64   `json:"mean"`
	Min    float64   `json:"min"`
	Max    float64   `json:"max"`
	Range  float64   `json:"range"`
	Values []float64 `json:"values"`
}

// Aggregate summarizes primary metrics across repeats and the measured noise
// floor (maximum repeat range over primary metrics).
type Aggregate struct {
	PrimaryMetrics    []string                   `json:"primary_metrics"`
	Metrics           map[string]MetricAggregate `json:"metrics"`
	NoiseFloor        float64                    `json:"noise_floor"`
	MaxRuntimeSeconds float64                    `json:"max_runtime_seconds"`
	CostUSD           int                        `json:"cost_usd"`
}

// Report is the top-level JSON and Markdown report for one system run.
type Report struct {
	SchemaVersion int            `json:"schema_version"`
	Metadata      ReportMetadata `json:"metadata"`
	Rules         RulesMeta      `json:"rules"`
	Aggregate     Aggregate      `json:"aggregate"`
	Repeats       []RepeatResult `json:"repeats"`
}

// MarshalJSON renders the report JSON document with stable indentation.
func MarshalJSON(report *Report) ([]byte, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("precisionmembench: encode report json: %w", err)
	}
	return append(data, '\n'), nil
}

// WriteReports writes the JSON and Markdown report files, creating parent
// directories as needed.
func WriteReports(report *Report, jsonPath, mdPath string) error {
	if strings.TrimSpace(jsonPath) == "" || strings.TrimSpace(mdPath) == "" {
		return fmt.Errorf("precisionmembench: out-json and out-md are required")
	}
	data, err := MarshalJSON(report)
	if err != nil {
		return err
	}
	if err := writeFile(jsonPath, data); err != nil {
		return err
	}
	return writeFile(mdPath, []byte(RenderMarkdown(report)))
}

func writeFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("precisionmembench: create report dir %q: %w", dir, err)
		}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("precisionmembench: write report %q: %w", path, err)
	}
	return nil
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.ReplaceAll(s, "|", "\\|")
}

func fmtMetricPtr(v *float64) string {
	if v == nil {
		return "null"
	}
	return fmt.Sprintf("%.4f", *v)
}

// RenderMarkdown renders the human-readable report for one system run.
func RenderMarkdown(report *Report) string {
	var b strings.Builder
	meta := report.Metadata
	ds := meta.Dataset
	eng := meta.Engine
	model := meta.Model

	b.WriteString("# OpenLore PrecisionMemBench retrieval-only audition")
	if eng.System != "" {
		fmt.Fprintf(&b, " — %s", eng.System)
	}
	b.WriteString("\n\n")
	fmt.Fprintf(&b, "> **Caveat:** %s\n\n", Caveat)
	fmt.Fprintf(&b, "> **System:** `%s` (`%s`)\n\n", eng.System, eng.Mode)

	fmt.Fprintf(&b, "- Generated (UTC): `%s`\n", meta.GeneratedAt)
	fmt.Fprintf(&b, "- OpenLore version: `%s`\n", eng.OpenLoreVersion)
	if eng.EngineCommit != "" {
		fmt.Fprintf(&b, "- Engine commit: `%s`\n", eng.EngineCommit)
	}
	fmt.Fprintf(&b, "- OpenLore binary sha256: `%s`\n", eng.OpenLoreBinarySHA256)
	fmt.Fprintf(&b, "- Harness binary sha256: `%s`\n", eng.HarnessBinarySHA256)
	fmt.Fprintf(&b, "- Mode: `%s` — %s\n", eng.Mode, eng.ModeNote)
	if eng.BrokenPatchNote != "" {
		fmt.Fprintf(&b, "- Broken-build patch: %s\n", eng.BrokenPatchNote)
	}
	fmt.Fprintf(&b, "- Dataset: `%s` (%s, commit `%s`, license %s, author %s)\n", ds.Name, ds.Source, ds.Commit, ds.License, ds.Author)
	fmt.Fprintf(&b, "- Dataset URL: %s\n", ds.URL)
	for _, f := range ds.Files {
		fmt.Fprintf(&b, "- Fixture `%s`: sha256 `%s`, %d bytes\n", f.Name, f.SHA256, f.Bytes)
	}
	fmt.Fprintf(&b, "- Dataset counts: beliefs=%d, single-turn cases=%d, sessions=%d, session turns=%d, users=%d\n", ds.Counts.Beliefs, ds.Counts.Cases, ds.Counts.Sessions, ds.Counts.SessionTurns, ds.Counts.Users)
	fmt.Fprintf(&b, "- Model: `%s` — %s\n", model.Name, model.BankMode)
	if model.ONNXFile != "" {
		fmt.Fprintf(&b, "- Model artifact: `%s` (%s, %d bytes, sha256 `%s`), cache dir %d bytes\n", model.ONNXFile, model.Precision, model.ONNXBytes, model.ONNXSHA256, model.ModelDiskBytes)
	}
	fmt.Fprintf(&b, "- Host: %s/%s\n", meta.Host.GOOS, meta.Host.GOARCH)
	fmt.Fprintf(&b, "- Cost: US$%d (retrieval-only, no LLM)\n\n", report.Rules.CostUSD)

	b.WriteString("## Mapping and scoring rules\n\n")
	fmt.Fprintf(&b, "- Beliefs -> memory seeds: %s.\n", report.Rules.ExpectedMapping)
	fmt.Fprintf(&b, "- Expected/forbidden sets: %s.\n", report.Rules.ForbiddenMapping)
	fmt.Fprintf(&b, "- Search mapping: %s.\n", report.Rules.SearchMapping)
	fmt.Fprintf(&b, "- Pass rule: %s.\n", report.Rules.PassRule)
	fmt.Fprintf(&b, "- Precision/recall: %s.\n", report.Rules.PrecisionRule)
	fmt.Fprintf(&b, "- Metric definitions: %s.\n\n", report.Rules.MetricDefinitions)

	b.WriteString("## Primary metrics by repeat\n\n")
	b.WriteString("| Suite | Repeat | Cases | Mean precision | Mean recall | Passed | Pass rate | mustExclude acc | Scope acc | Supersession acc | Cross-user acc | p50 ms | p95 ms |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, rep := range report.Repeats {
		for _, item := range []struct {
			name string
			m    SuiteMetrics
		}{{"single-turn", rep.SingleTurn.Metrics}, {"session", rep.Session.Metrics}} {
			m := item.m
			fmt.Fprintf(&b, "| %s | %d | %d | %s | %s | %d | %.4f | %s | %.4f | %d/%d %.4f | %d/%d %.4f | %.3f | %.3f |\n",
				item.name, rep.Repeat, m.Cases, fmtMetricPtr(m.MeanPrecision), fmtMetricPtr(m.MeanRecall), m.Passed, m.PassRate,
				fmtMetricPtr(m.MustExcludeAccuracy), m.ScopeAccuracy,
				m.SupersessionChainPassed, m.SupersessionChainCases, m.SupersessionChainAccuracy,
				m.CrossUserIsolationPassed, m.CrossUserIsolationCases, m.CrossUserIsolationAccuracy,
				m.Latency.P50Ms, m.Latency.P95Ms)
		}
	}
	b.WriteString("\n")

	b.WriteString("## Aggregate primary metrics and noise floor\n\n")
	b.WriteString("| Metric | Mean | Min | Max | Range (repeat spread) |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, name := range report.Aggregate.PrimaryMetrics {
		m := report.Aggregate.Metrics[name]
		fmt.Fprintf(&b, "| %s | %.4f | %.4f | %.4f | %.4f |\n", name, m.Mean, m.Min, m.Max, m.Range)
	}
	fmt.Fprintf(&b, "\n- Noise floor (max repeat range over primary metrics): `%.4f`\n", report.Aggregate.NoiseFloor)
	fmt.Fprintf(&b, "- Max repeat runtime: `%.2f s`\n", report.Aggregate.MaxRuntimeSeconds)
	b.WriteString("- Aggregates pool all single-turn (77) and session (12) case results per repeat (89 cases per repeat).\n\n")

	b.WriteString("## Resources by repeat\n\n")
	b.WriteString("| Repeat | Runtime s | Single-turn ingest s | Session ingest s | Ingest beliefs/s (both) | Queries | Peak RSS MiB | DB disk MiB (max) |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, rep := range report.Repeats {
		r := rep.Resources
		fmt.Fprintf(&b, "| %d | %.2f | %.3f | %.3f | %.2f | %d | %.2f | %.2f |\n",
			rep.Repeat, rep.RuntimeSeconds, r.SingleTurn.IngestSeconds, r.Session.IngestSeconds,
			r.IngestBeliefsPerSecond, r.SearchQueries, r.PeakRSSMiB, r.DiskMiBMax)
	}
	fmt.Fprintf(&b, "\n- %s\n\n", resourcesMethodNote())

	b.WriteString("## Per-category results (repeat 1)\n\n")
	if len(report.Repeats) > 0 {
		for _, item := range []struct {
			name string
			m    SuiteMetrics
		}{{"single-turn", report.Repeats[0].SingleTurn.Metrics}, {"session", report.Repeats[0].Session.Metrics}} {
			fmt.Fprintf(&b, "### %s\n\n", item.name)
			b.WriteString("| Category | Cases | Passed | Pass rate | Mean precision | Mean recall | Scope violation cases |\n")
			b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
			for _, cat := range item.m.Categories {
				fmt.Fprintf(&b, "| %s | %d | %d | %.4f | %s | %s | %d |\n",
					mdCell(cat.Category), cat.Cases, cat.Passed, cat.PassRate,
					fmtMetricPtr(cat.MeanPrecision), fmtMetricPtr(cat.MeanRecall), cat.ScopeViolationCases)
			}
			b.WriteString("\n")
		}
	}

	if len(report.Repeats) > 0 {
		b.WriteString("## Per-case results (repeat 1, single-turn)\n\n")
		b.WriteString("| Case | Category | Retrieved | Precision | Recall | Passed | Failures | Latency ms |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
		for _, c := range report.Repeats[0].SingleTurn.Cases {
			fmt.Fprintf(&b, "| %s | %s | %d | %s | %s | %t | %s | %.3f |\n",
				mdCell(c.CaseID), mdCell(c.Category), c.RetrievedCount,
				fmtMetricPtr(c.Precision), fmtMetricPtr(c.Recall), c.Passed,
				mdCell(strings.Join(c.Failures, "; ")), c.LatencyMs)
		}
		b.WriteString("\n## Per-turn results (repeat 1, session)\n\n")
		b.WriteString("| Session | Turn | Retrieved | Precision | Recall | Passed | Failures | Latency ms |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
		for _, c := range report.Repeats[0].Session.Cases {
			turn := 0
			if c.TurnIndex != nil {
				turn = *c.TurnIndex
			}
			fmt.Fprintf(&b, "| %s | %d | %d | %s | %s | %t | %s | %.3f |\n",
				mdCell(c.SessionCaseID), turn, c.RetrievedCount,
				fmtMetricPtr(c.Precision), fmtMetricPtr(c.Recall), c.Passed,
				mdCell(strings.Join(c.Failures, "; ")), c.LatencyMs)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Notes\n\n")
	fmt.Fprintf(&b, "- %s\n", Caveat)
	b.WriteString("- One fresh isolated temp SQLite DB/bank per repeat (shared by the single-turn and session suites, which run sequentially against the same store), driven through the installed/built openlore binary as an MCP stdio black box (`openlore mcp --db <tmp> --bank default`); the DB dir is removed after each repeat.\n")
	b.WriteString("- Dataset files are never committed; they are SHA-256 verified on load against the pinned vendor commit.\n")
	b.WriteString("- Pinned facts and open questions are not scored as separate tiers in this retrieval-only adaptation; all 35 beliefs are seeded and the `relevantBeliefs` expectation is the retrieval target, with pinned-fact IDs excluded from relevant results like the vendor BaseAdapter. Superseded/resolved beliefs are not filtered by the MCP adapter, so they are observed as leakage when they surface.\n")
	b.WriteString("- This is retrieval-only with no LLM answerer or judge; latency is `memory_search` wall time per case in milliseconds (nearest-rank p50/p95; skipped queries where the query is whitespace or `maxBeliefs=0` are included as 0 ms samples), host and load dependent.\n")
	return b.String()
}

func resourcesMethodNote() string {
	return fmt.Sprintf("peak RSS: %s; disk: %s", peakRSSMethod, diskUsageMethod)
}
