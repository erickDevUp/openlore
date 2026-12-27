package recalleval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ModelInfo records the embedding model actually loaded for a hybrid run.
type ModelInfo struct {
	ID         string `json:"id"`
	Dim        int    `json:"dim"`
	ONNXFile   string `json:"onnx_file,omitempty"`
	ONNXBytes  int64  `json:"onnx_bytes,omitempty"`
	ONNXSHA256 string `json:"onnx_sha256,omitempty"`
}

// MappingRules records the pre-registered adaptation in the report itself.
type MappingRules struct {
	Adapter      string   `json:"adapter"`
	Record       string   `json:"record"`
	Content      string   `json:"content"`
	MetadataTags []string `json:"metadata_tags"`
	Query        string   `json:"query"`
	Limit        int      `json:"limit"`
	HitsMapping  string   `json:"hits_mapping"`
	CharsFormula string   `json:"chars_formula"`
	Latency      string   `json:"latency"`
	Surface      string   `json:"surface"`
	ScratchDB    string   `json:"scratch_db"`
}

// GateMeta records one contract gate as measured or explicitly not applicable.
type GateMeta struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// GatesMeta records the mandatory contract gates for a report. This adaptation
// is retrieval-only and has no leak, abstention, as_of or lineage cases, so
// every gate is recorded as n/a with its reason rather than as a passing 0.
type GatesMeta struct {
	Leaks      GateMeta `json:"leaks"`
	Abstention GateMeta `json:"abstention"`
	AsOf       GateMeta `json:"as_of"`
	Lineage    GateMeta `json:"lineage"`
}

// LegendMeta records the fixed report legend required by the evaluation contract.
type LegendMeta struct {
	Protocol       string `json:"protocol"`
	Embedder       string `json:"embedder"`
	TokensPerQuery string `json:"tokens_per_query"`
	SharedBank     string `json:"shared_bank"`
}

const (
	// LegendProtocol is the fixed retrieval-only adapted protocol label.
	LegendProtocol = "retrieval-only (adapted: message-level; declared sets funes-memory + sharegpt-en)"
	// LegendTokensPerQuery documents the mandatory tokens/query estimate.
	LegendTokensPerQuery = "Tokens returned per query estimated as chars/4 from the sum of returned top-8 message text runes (no JSON wrappers); reported mean / p50 / p95"
	// LegendSharedBank declares the contract shared-bank semantics.
	LegendSharedBank = "one local shared bank for all agents: no per-agent ACLs, keys or private scopes; isolation is enforced at bank level (separate/forbidden bank) and by record tags agent/session/project; every agent may read and write everything in the shared bank; this adaptation uses one fresh shared bank per set/repeat/probe with record tags session_id/message/set/harness (see mapping)"
	// GraniteModelContext is the C/probe embedder model context declared in reports.
	GraniteModelContext = "ibm-granite/granite-embedding-97m-multilingual-r2 fp32 (onnx/model.onnx, dim 384, sha256 68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70)"
)

// Phase1Legend returns the fixed Phase 1 legend: C/probe granite fp32 context,
// with B lexical-only and broken retrieval-off declaring that no model loaded.
func Phase1Legend() LegendMeta {
	return LegendMeta{
		Protocol:       LegendProtocol,
		Embedder:       "C/probe: " + GraniteModelContext + "; lexical-only B and broken retrieval-off: no embedding model loaded",
		TokensPerQuery: LegendTokensPerQuery,
		SharedBank:     LegendSharedBank,
	}
}

// ProbeLegend returns the fixed probe legend for the actually loaded model.
func ProbeLegend(m ModelInfo) LegendMeta {
	embedder := fmt.Sprintf("%s fp32 (%s, dim %d", m.ID, m.ONNXFile, m.Dim)
	if m.ONNXBytes > 0 {
		embedder += fmt.Sprintf(", %d bytes", m.ONNXBytes)
	}
	if m.ONNXSHA256 != "" {
		embedder += fmt.Sprintf(", sha256 %s", m.ONNXSHA256)
	}
	embedder += "); C hybrid (granite fp32)"
	return LegendMeta{
		Protocol:       LegendProtocol,
		Embedder:       embedder,
		TokensPerQuery: LegendTokensPerQuery,
		SharedBank:     LegendSharedBank,
	}
}

// RecallEvalGates returns the explicit N/A gate declaration with reasons.
func RecallEvalGates() GatesMeta {
	return GatesMeta{
		Leaks: GateMeta{
			Status: "n/a",
			Reason: "single shared bank, no forbidden-bank cases in this adaptation; no per-agent ACLs/keys/private scopes; leaks=0 is not measured by a cross-bank test",
		},
		Abstention: GateMeta{
			Status: "n/a",
			Reason: "all queries are ranked retrieval; there are no expect_empty/abstention cases in recall-eval",
		},
		AsOf: GateMeta{
			Status: "n/a",
			Reason: "no temporal-validity/as_of cases in recall-eval; the adapter never passes as_of",
		},
		Lineage: GateMeta{
			Status: "n/a",
			Reason: "no supersession chains or derived/superseded memories in recall-eval; every record is a plain kind=message memory",
		},
	}
}

// MappingRulesV1 is the pre-registered message-level adaptation.
var MappingRulesV1 = MappingRules{
	Adapter:      "message-level primary (no exchange framing, no neighbors, no chunking)",
	Record:       "one memory record per non-empty message of every listed session, in one shared bank",
	Content:      "message text verbatim = baseline.py text_of(message) (reasoning_content, content, tool_calls name/arguments joined by newline)",
	MetadataTags: []string{"session_id", "message", "set", "harness"},
	Query:        "question verbatim once per question in the set language; no query-writer, no translation",
	Limit:        SearchLimit,
	HitsMapping:  "record tags session_id + message index (1 record = 1 message = 1 hit; never parsed from text)",
	CharsFormula: "sum of utf8 character (rune) counts of the returned top-8 message texts (item content), no JSON wrappers; same definition as baseline.py's length of their text",
	Latency:      "engine store.Search wall time per question (p50/p95 nearest-rank), tag metadata mapping excluded",
	Surface:      "Go store API (sqlite.Store Search/Remember), not MCP",
	ScratchDB:    "fresh temp SQLite DB per set/repeat; engine Open pragmas (WAL, foreign_keys, busy_timeout) plus max 1 connection and synchronous=OFF (scratch durability disabled; retrieval behavior unchanged)",
}

// DeterminismResult compares repeat hits/ranks (never latencies).
type DeterminismResult struct {
	System           string  `json:"system"`
	Set              string  `json:"set"`
	Repeats          int     `json:"repeats"`
	HitsEqual        bool    `json:"hits_equal"`
	Found8Range      int     `json:"found8_range"`
	MRRRange         float64 `json:"mrr_range"`
	Hit1Range        int     `json:"hit1_range"`
	Hit5Range        int     `json:"hit5_range"`
	NoiseFloorFound8 float64 `json:"noise_floor_found8_pp"`
	NoiseFloorMRR    float64 `json:"noise_floor_mrr"`
}

// LocalBM25Report records the optional local baseline.py BM25 reproduction.
type LocalBM25Report struct {
	Attempted bool              `json:"attempted"`
	Status    string            `json:"status"`
	Sets      []string          `json:"sets,omitempty"`
	Results   []ReproduceResult `json:"results,omitempty"`
	Note      string            `json:"note,omitempty"`
}

// BlockedSet records a set whose B/C measurement is blocked by an engine
// limitation (not executed in this audition) while the broken build still runs.
type BlockedSet struct {
	Set      string   `json:"set"`
	Systems  []string `json:"systems"`
	Status   string   `json:"status"`
	Messages int      `json:"messages,omitempty"`
	Reason   string   `json:"reason"`
	Evidence string   `json:"evidence,omitempty"`
}

// PerMessageLatencyStats summarizes the ingest latency of one Remember call.
type PerMessageLatencyStats struct {
	MeanMs      float64 `json:"mean_ms"`
	P50Ms       float64 `json:"p50_ms"`
	P95Ms       float64 `json:"p95_ms"`
	WorstMs     float64 `json:"worst_ms"`
	WorstChars  int     `json:"worst_chars,omitempty"`
	WorstSample int     `json:"worst_sample_index,omitempty"`
}

// Phase1Report is the immutable Phase 1 audition report.
type Phase1Report struct {
	SchemaVersion         int                 `json:"schema_version"`
	Kind                  string              `json:"kind"`
	GeneratedAt           string              `json:"generated_at"`
	Branch                string              `json:"branch,omitempty"`
	BaseCommit            string              `json:"base_commit,omitempty"`
	EngineCommit          string              `json:"engine_commit,omitempty"`
	HarnessBinarySHA256   string              `json:"harness_binary_sha256"`
	BrokenBinarySHA256    string              `json:"broken_binary_sha256,omitempty"`
	BrokenCommit          string              `json:"broken_commit,omitempty"`
	BrokenPatchNote       string              `json:"broken_patch_note,omitempty"`
	CostUSD               float64             `json:"cost_usd"`
	Legend                LegendMeta          `json:"legend"`
	Gates                 GatesMeta           `json:"gates"`
	Pins                  *PinReport          `json:"pins"`
	PublishedBM25         []ReproduceResult   `json:"published_bm25"`
	PublishedBM25AllMatch bool                `json:"published_bm25_all_match"`
	LocalBM25             *LocalBM25Report    `json:"local_bm25,omitempty"`
	Runs                  []SystemRunResult   `json:"runs"`
	BlockedSets           []BlockedSet        `json:"blocked_sets,omitempty"`
	Determinism           []DeterminismResult `json:"determinism"`
	Mapping               MappingRules        `json:"mapping"`
	Notes                 []string            `json:"notes,omitempty"`
}

// ProbeReport is the immutable C-hybrid ingest budget probe.
type ProbeReport struct {
	SchemaVersion           int                    `json:"schema_version"`
	Kind                    string                 `json:"kind"`
	GeneratedAt             string                 `json:"generated_at"`
	Branch                  string                 `json:"branch,omitempty"`
	EngineCommit            string                 `json:"engine_commit,omitempty"`
	HarnessBinarySHA256     string                 `json:"harness_binary_sha256"`
	System                  string                 `json:"system"`
	Model                   ModelInfo              `json:"model"`
	Legend                  LegendMeta             `json:"legend"`
	Gates                   GatesMeta              `json:"gates"`
	Set                     string                 `json:"set"`
	SamplingMethod          string                 `json:"sampling_method"`
	ProbeMessages           int                    `json:"probe_messages"`
	TotalSetMessages        int                    `json:"total_set_messages"`
	ModelLoadSeconds        float64                `json:"model_load_seconds"`
	SetupSeconds            float64                `json:"setup_seconds"`
	IngestSeconds           float64                `json:"ingest_seconds"`
	IngestPerSecond         float64                `json:"ingest_per_second"`
	CompletedMessages       int                    `json:"completed_messages"`
	Completed               bool                   `json:"completed"`
	MaxWallSeconds          float64                `json:"max_wall_seconds,omitempty"`
	MessageLatency          PerMessageLatencyStats `json:"message_latency_ms"`
	ProjectedFullSetSeconds float64                `json:"projected_full_set_seconds"`
	ProjectedFullSetMinutes float64                `json:"projected_full_set_minutes"`
	CapMinutesPerRepeat     float64                `json:"cap_minutes_per_repeat"`
	ExceedsCap              bool                   `json:"exceeds_cap"`
	ProjectedSharegptEnSec  float64                `json:"projected_sharegpt_en_seconds"`
	ProjectedSharegptEnMin  float64                `json:"projected_sharegpt_en_minutes"`
	ProjectedFunesMemSec    float64                `json:"projected_funes_memory_seconds"`
	ProjectedFunesMemMin    float64                `json:"projected_funes_memory_minutes"`
	PeakRSSBytes            int64                  `json:"peak_rss_bytes"`
	DBSizeBytes             int64                  `json:"db_size_bytes"`
	Pins                    *PinReport             `json:"pins"`
	Mapping                 MappingRules           `json:"mapping"`
	Notes                   []string               `json:"notes,omitempty"`
}

// WritePhase1Report writes the JSON and Markdown reports. Committed reports
// are immutable: existing files are only replaced when overwrite is true.
func WritePhase1Report(report *Phase1Report, jsonPath, mdPath string, overwrite bool) error {
	report.Legend = Phase1Legend()
	report.Gates = RecallEvalGates()
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("recall-eval: marshal phase1 report: %w", err)
	}
	data = append(data, '\n')
	if err := writeImmutable(jsonPath, data, overwrite); err != nil {
		return err
	}
	return writeImmutable(mdPath, []byte(phase1Markdown(report)), overwrite)
}

// WriteProbeReport writes the probe JSON and Markdown reports.
func WriteProbeReport(report *ProbeReport, jsonPath, mdPath string, overwrite bool) error {
	report.Legend = ProbeLegend(report.Model)
	report.Gates = RecallEvalGates()
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("recall-eval: marshal probe report: %w", err)
	}
	data = append(data, '\n')
	if err := writeImmutable(jsonPath, data, overwrite); err != nil {
		return err
	}
	return writeImmutable(mdPath, []byte(probeMarkdown(report)), overwrite)
}

func writeImmutable(path string, data []byte, overwrite bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("recall-eval: create report dir: %w", err)
	}
	if !overwrite {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("recall-eval: report %s already exists (immutable; choose a new name or --force)", path)
		}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("recall-eval: write report %s: %w", path, err)
	}
	return nil
}

func fmtInt(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteString(",")
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteString(",")
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func fmtFloat(v float64, digits int) string {
	return fmt.Sprintf("%.*f", digits, v)
}

func writeLegendAndGates(b *strings.Builder, legend LegendMeta, gates GatesMeta) {
	fmt.Fprintf(b, "- Legend: protocol=`%s`; embedder=%s; tokens/query: %s; shared bank: %s\n",
		legend.Protocol, legend.Embedder, legend.TokensPerQuery, legend.SharedBank)
	fmt.Fprintf(b, "- Gates: leaks=%s (%s); abstention=%s (%s); as_of=%s (%s); lineage=%s (%s)\n",
		gates.Leaks.Status, gates.Leaks.Reason,
		gates.Abstention.Status, gates.Abstention.Reason,
		gates.AsOf.Status, gates.AsOf.Reason,
		gates.Lineage.Status, gates.Lineage.Reason)
}

func phase1Markdown(r *Phase1Report) string {
	var b strings.Builder
	title := "recall-eval Phase 1 report"
	if r.Kind == "recall-eval-addendum" {
		title = "recall-eval addendum report"
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "- Generated: `%s`\n", r.GeneratedAt)
	if r.Branch != "" {
		fmt.Fprintf(&b, "- Branch: `%s`\n", r.Branch)
	}
	if r.BaseCommit != "" {
		fmt.Fprintf(&b, "- Base commit: `%s`\n", r.BaseCommit)
	}
	if r.EngineCommit != "" {
		fmt.Fprintf(&b, "- Engine commit: `%s`\n", r.EngineCommit)
	}
	fmt.Fprintf(&b, "- Harness binary SHA-256: `%s`\n", r.HarnessBinarySHA256)
	if r.BrokenBinarySHA256 != "" {
		fmt.Fprintf(&b, "- Broken binary SHA-256: `%s`\n", r.BrokenBinarySHA256)
	}
	if r.BrokenCommit != "" {
		fmt.Fprintf(&b, "- Broken build base commit: `%s`\n", r.BrokenCommit)
	}
	if r.BrokenPatchNote != "" {
		fmt.Fprintf(&b, "- Broken patch: %s\n", r.BrokenPatchNote)
	}
	fmt.Fprintf(&b, "- Cost: US$%.0f (local, retrieval-only, no paid APIs)\n", r.CostUSD)
	if r.Pins != nil {
		fmt.Fprintf(&b, "- Dataset: `%s` @ `%s` (%d pinned files verified)\n", r.Pins.DatasetRepo, r.Pins.DatasetCommit, len(r.Pins.Verified))
		fmt.Fprintf(&b, "- Published hits: `%s` @ `%s`\n", r.Pins.PublishedHitsRepo, r.Pins.PublishedHitsRevision)
	}
	writeLegendAndGates(&b, r.Legend, r.Gates)
	fmt.Fprintf(&b, "\n## Published BM25 reproduction (score.py over published hits)\n\n")
	fmt.Fprintf(&b, "All sets match the README table: **%v**\n\n", r.PublishedBM25AllMatch)
	fmt.Fprintf(&b, "| set | questions | hit@1 | hit@5 | found@8 | MRR | reply p50 chars | expected (hit@1/hit@5/found@8/MRR/p50) | match |\n")
	fmt.Fprintf(&b, "| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- | :---: |\n")
	for _, p := range r.PublishedBM25 {
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %.3f | %s | %d/%d/%d/%.3f/%sk | %v |\n",
			p.Set, p.Observed.Questions, p.Observed.Hit1, p.Observed.Hit5, p.Observed.Found8, p.Observed.MRR,
			fmtInt(int(p.Observed.ReplyMedian)),
			p.Expected.Hit1, p.Expected.Hit5, p.Expected.Found8, p.Expected.MRR,
			fmtFloat(float64(p.Expected.ReplyMedianChars)/1000, 1), p.Match)
	}
	if r.LocalBM25 != nil {
		fmt.Fprintf(&b, "\n## Local baseline.py BM25 reproduction\n\n")
		fmt.Fprintf(&b, "- Status: `%s`\n", r.LocalBM25.Status)
		if r.LocalBM25.Note != "" {
			fmt.Fprintf(&b, "- Note: %s\n", r.LocalBM25.Note)
		}
		if len(r.LocalBM25.Results) > 0 {
			fmt.Fprintf(&b, "\n| set | hit@1 | hit@5 | found@8 | MRR | reply p50 chars | match published |\n")
			fmt.Fprintf(&b, "| --- | ---: | ---: | ---: | ---: | ---: | :---: |\n")
			for _, p := range r.LocalBM25.Results {
				fmt.Fprintf(&b, "| %s | %d | %d | %d | %.3f | %s | %v |\n",
					p.Set, p.Observed.Hit1, p.Observed.Hit5, p.Observed.Found8, p.Observed.MRR, fmtInt(int(p.Observed.ReplyMedian)), p.Match)
			}
		}
	}
	fmt.Fprintf(&b, "\n## System runs\n\n")
	fmt.Fprintf(&b, "| system | set | repeat | questions | messages | ingest s | ingest msg/s | query s | runtime s | search p50 ms | search p95 ms | peak RSS MiB | DB MiB | hit@1 | hit@5 | found@8 | MRR | reply p50 chars | reply p95 chars | score.py ok |\n")
	fmt.Fprintf(&b, "| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | :---: |\n")
	for _, run := range r.Runs {
		hit1, hit5, found8, mrr := 0, 0, 0, 0.0
		if run.Score != nil {
			hit1, hit5, found8, mrr = run.Score.Hit1, run.Score.Hit5, run.Score.Found8, run.Score.MRR
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %d | %d | %.2f | %.2f | %.2f | %.2f | %.2f | %.2f | %.1f | %.2f | %d | %d | %d | %.3f | %.1f | %.1f | %v |\n",
			run.System, run.Set, run.Repeat, run.Questions, run.MessagesIngested, run.IngestSeconds, run.IngestPerSecond,
			run.QuerySeconds, run.RuntimeSeconds, run.LatencyP50Ms, run.LatencyP95Ms,
			float64(run.PeakRSSBytes)/(1024*1024), float64(run.DBSizeBytes)/(1024*1024),
			hit1, hit5, found8, mrr, run.CharStats.P50, run.CharStats.P95, run.ScorePyOK)
	}
	if len(r.Runs) > 0 {
		fmt.Fprintf(&b, "\n## Reply chars and tokens per query (chars/4)\n\n")
		fmt.Fprintf(&b, "| system | set | repeat | chars mean | chars p50 | chars p95 | tokens/query mean | tokens/query p50 | tokens/query p95 |\n")
		fmt.Fprintf(&b, "| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |\n")
		for _, run := range r.Runs {
			fmt.Fprintf(&b, "| %s | %s | %d | %.2f | %.2f | %.2f | %.2f | %.2f | %.2f |\n",
				run.System, run.Set, run.Repeat, run.CharStats.Mean, run.CharStats.P50, run.CharStats.P95,
				run.CharStats.TokensPerQueryMean, run.CharStats.TokensPerQueryP50, run.CharStats.TokensPerQueryP95)
		}
	}
	if len(r.BlockedSets) > 0 {
		fmt.Fprintf(&b, "\n## Blocked sets (B/C)\n\n")
		fmt.Fprintf(&b, "| set | systems | status | messages | reason | evidence |\n")
		fmt.Fprintf(&b, "| --- | --- | --- | ---: | --- | --- |\n")
		for _, bs := range r.BlockedSets {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
				bs.Set, strings.Join(bs.Systems, ", "), bs.Status, fmtInt(bs.Messages), bs.Reason, bs.Evidence)
		}
	}
	fmt.Fprintf(&b, "\n## Determinism and noise floor (hits/ranks only)\n\n")
	fmt.Fprintf(&b, "| system | set | repeats | hits/ranks identical | found@8 range | MRR range | hit@1 range | hit@5 range |\n")
	fmt.Fprintf(&b, "| --- | --- | ---: | :---: | ---: | ---: | ---: | ---: |\n")
	for _, d := range r.Determinism {
		fmt.Fprintf(&b, "| %s | %s | %d | %v | %d | %.4f | %d | %d |\n",
			d.System, d.Set, d.Repeats, d.HitsEqual, d.Found8Range, d.MRRRange, d.Hit1Range, d.Hit5Range)
	}
	fmt.Fprintf(&b, "\n## Mapping\n\n")
	fmt.Fprintf(&b, "- Adapter: %s\n", r.Mapping.Adapter)
	fmt.Fprintf(&b, "- Record: %s\n", r.Mapping.Record)
	fmt.Fprintf(&b, "- Content: %s\n", r.Mapping.Content)
	fmt.Fprintf(&b, "- Metadata tags: `%s`\n", strings.Join(r.Mapping.MetadataTags, "`, `"))
	fmt.Fprintf(&b, "- Query: %s\n", r.Mapping.Query)
	fmt.Fprintf(&b, "- Limit: %d\n", r.Mapping.Limit)
	fmt.Fprintf(&b, "- Hits mapping: %s\n", r.Mapping.HitsMapping)
	fmt.Fprintf(&b, "- `chars` formula: %s\n", r.Mapping.CharsFormula)
	fmt.Fprintf(&b, "- Latency: %s\n", r.Mapping.Latency)
	fmt.Fprintf(&b, "- Surface: %s\n", r.Mapping.Surface)
	fmt.Fprintf(&b, "- Scratch DB: %s\n", r.Mapping.ScratchDB)
	if len(r.Notes) > 0 {
		fmt.Fprintf(&b, "\n## Notes\n\n")
		for _, n := range r.Notes {
			fmt.Fprintf(&b, "- %s\n", n)
		}
	}
	return b.String()
}

func probeMarkdown(r *ProbeReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# recall-eval Phase 2 C-hybrid ingest probe\n\n")
	fmt.Fprintf(&b, "- Generated: `%s`\n", r.GeneratedAt)
	if r.Branch != "" {
		fmt.Fprintf(&b, "- Branch: `%s`\n", r.Branch)
	}
	if r.EngineCommit != "" {
		fmt.Fprintf(&b, "- Engine commit: `%s`\n", r.EngineCommit)
	}
	fmt.Fprintf(&b, "- Harness binary SHA-256: `%s`\n", r.HarnessBinarySHA256)
	fmt.Fprintf(&b, "- System: `%s` (hybrid granite fp32)\n", r.System)
	fmt.Fprintf(&b, "- Model: `%s` (dim %d, ONNX `%s`, %d bytes, sha256 `%s`)\n", r.Model.ID, r.Model.Dim, r.Model.ONNXFile, r.Model.ONNXBytes, r.Model.ONNXSHA256)
	if r.Pins != nil {
		fmt.Fprintf(&b, "- Dataset: `%s` @ `%s` (%d pinned files verified)\n", r.Pins.DatasetRepo, r.Pins.DatasetCommit, len(r.Pins.Verified))
	}
	writeLegendAndGates(&b, r.Legend, r.Gates)
	fmt.Fprintf(&b, "- Set: `%s` (sample %d of %d; completed %d: %v)\n", r.Set, r.ProbeMessages, r.TotalSetMessages, r.CompletedMessages, r.Completed)
	fmt.Fprintf(&b, "- Sampling: %s\n", r.SamplingMethod)
	fmt.Fprintf(&b, "- Model load: %.2f s; setup: %.2f s\n", r.ModelLoadSeconds, r.SetupSeconds)
	fmt.Fprintf(&b, "- Ingest: %.2f s for %d messages = **%.2f msg/s**\n", r.IngestSeconds, r.CompletedMessages, r.IngestPerSecond)
	fmt.Fprintf(&b, "- Per-message latency: mean %.2f ms, p50 %.2f ms, p95 %.2f ms, worst %.2f ms (worst message %d chars, sample index %d)\n",
		r.MessageLatency.MeanMs, r.MessageLatency.P50Ms, r.MessageLatency.P95Ms, r.MessageLatency.WorstMs, r.MessageLatency.WorstChars, r.MessageLatency.WorstSample)
	fmt.Fprintf(&b, "- Projected full `%s` ingest per repeat from observed rate: %.1f s = **%.2f min** (cap %.0f min/repeat)\n", r.Set, r.ProjectedFullSetSeconds, r.ProjectedFullSetMinutes, r.CapMinutesPerRepeat)
	fmt.Fprintf(&b, "- Exceeds cap: **%v**\n", r.ExceedsCap)
	fmt.Fprintf(&b, "- Projected `sharegpt-en` (6,738 messages) ingest per repeat: %.1f s = %.2f min\n", r.ProjectedSharegptEnSec, r.ProjectedSharegptEnMin)
	fmt.Fprintf(&b, "- Projected `funes-memory` (38,703 messages) ingest per repeat: %.1f s = %.2f min\n", r.ProjectedFunesMemSec, r.ProjectedFunesMemMin)
	fmt.Fprintf(&b, "- Peak RSS: %.1f MiB; DB size: %.2f MiB\n", float64(r.PeakRSSBytes)/(1024*1024), float64(r.DBSizeBytes)/(1024*1024))
	if len(r.Notes) > 0 {
		fmt.Fprintf(&b, "\n## Notes\n\n")
		for _, n := range r.Notes {
			fmt.Fprintf(&b, "- %s\n", n)
		}
	}
	return b.String()
}
