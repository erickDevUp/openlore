package locomoconv

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"openlore/internal/evals"
)

// SchemaVersion is the JSON report schema version.
const SchemaVersion = 2

// runIDPattern is the contract run-id format: <suite>@<version>-<YYYYMMDDThhmmZ>-<sha7>.
var runIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*@v[0-9][a-z0-9._-]*-[0-9]{8}T[0-9]{4}Z-[0-9a-f]{7}$`)

// ValidateRunID checks the immutable report run-id format.
func ValidateRunID(runID string) error {
	if !runIDPattern.MatchString(runID) {
		return fmt.Errorf("locomoconv: invalid run-id %q: want <suite>@<version>-<YYYYMMDDThhmmZ>-<sha7>", runID)
	}
	return nil
}

// GateMeta records one contract gate as measured or explicitly not applicable.
type GateMeta struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// GatesMeta records the mandatory contract gates for a report.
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

// DatasetMeta records the pinned dataset identities in the report.
type DatasetMeta struct {
	Name           string `json:"name"`
	Source         string `json:"source"`
	URL            string `json:"url"`
	Commit         string `json:"commit"`
	SHA256         string `json:"sha256"`
	Bytes          int64  `json:"bytes"`
	MultimemName   string `json:"multimem_name"`
	MultimemURL    string `json:"multimem_url"`
	MultimemSHA256 string `json:"multimem_sha256"`
	MultimemBytes  int64  `json:"multimem_bytes"`
	License        string `json:"license"`
}

// ModelMeta records the embedding model, bank retrieval mode and artifact identity.
type ModelMeta struct {
	Name           string `json:"name"`
	BankMode       string `json:"bank_mode"`
	RetrievalMode  string `json:"retrieval_mode"`
	Revision       string `json:"revision,omitempty"`
	ONNXFile       string `json:"onnx_file,omitempty"`
	Precision      string `json:"precision,omitempty"`
	ONNXSHA256     string `json:"onnx_sha256,omitempty"`
	ONNXBytes      int64  `json:"onnx_bytes,omitempty"`
	ModelDiskBytes int64  `json:"model_disk_bytes,omitempty"`
	Dims           int    `json:"dims,omitempty"`
}

// TokenizerMeta records the pinned tokenizer used for complete-evidence cutoffs.
type TokenizerMeta struct {
	Name          string `json:"name"`
	Revision      string `json:"revision"`
	File          string `json:"file"`
	SHA256        string `json:"sha256"`
	Mode          string `json:"mode"`
	SpecialTokens bool   `json:"special_tokens"`
	Separator     string `json:"separator"`
}

// ResourcesMeta records measured runtime resources for one repeat.
type ResourcesMeta struct {
	PeakRSSMiB                float64 `json:"peak_rss_mib,omitempty"`
	PeakRSSMethod             string  `json:"peak_rss_method,omitempty"`
	IngestSeconds             float64 `json:"ingest_seconds,omitempty"`
	IngestTurnsPerSecond      float64 `json:"ingest_turns_per_second,omitempty"`
	DiskPeakConversationBytes int64   `json:"disk_peak_conversation_bytes"`
	DiskSumConversationsBytes int64   `json:"disk_sum_conversations_bytes"`
	DiskMethod                string  `json:"disk_method"`
	RuntimeSeconds            float64 `json:"runtime_seconds"`
}

// HostMeta records the host platform that produced the report.
type HostMeta struct {
	GOOS   string `json:"goos"`
	GOARCH string `json:"goarch"`
}

// StyleCounts records per-style question and evidence resolution counts.
type StyleCounts struct {
	QuestionsTotal              int `json:"questions_total"`
	QuestionsScored             int `json:"questions_scored"`
	QuestionsExcluded           int `json:"questions_excluded"`
	UnresolvedEvidenceTokens    int `json:"unresolved_evidence_tokens"`
	UnresolvedEvidenceQuestions int `json:"unresolved_evidence_questions"`
}

// Counts records dataset and scoring counts plus per-style breakdown.
type Counts struct {
	Conversations               int                    `json:"conversations"`
	Sessions                    int                    `json:"sessions"`
	TurnsIngested               int                    `json:"turns_ingested"`
	QueriesTotal                int                    `json:"queries_total"`
	QueriesScored               int                    `json:"queries_scored"`
	QueriesExcluded             int                    `json:"queries_excluded"`
	UnresolvedEvidenceTokens    int                    `json:"unresolved_evidence_tokens"`
	UnresolvedEvidenceQuestions int                    `json:"unresolved_evidence_questions"`
	SupportiveMemoryEntries     int                    `json:"supportive_memory_entries"`
	ByStyle                     map[string]StyleCounts `json:"by_style"`
}

// Metadata is the reproducibility metadata attached to the report.
type Metadata struct {
	GeneratedAt          string        `json:"generated_at"`
	RunID                string        `json:"run_id"`
	System               string        `json:"system"`
	Legend               LegendMeta    `json:"legend"`
	Gates                GatesMeta     `json:"gates"`
	LexicalOnly          bool          `json:"lexical_only"`
	RetrievalNote        string        `json:"retrieval_note,omitempty"`
	OpenLoreVersion      string        `json:"openlore_version"`
	OpenLoreBinarySHA256 string        `json:"openlore_binary_sha256"`
	Model                ModelMeta     `json:"model"`
	Dataset              DatasetMeta   `json:"dataset"`
	Tokenizer            TokenizerMeta `json:"tokenizer"`
	TopK                 int           `json:"top_k"`
	Limit                int           `json:"limit"`
	Cost                 string        `json:"cost"`
	Counts               Counts        `json:"counts"`
	RuntimeSecondsTotal  float64       `json:"runtime_seconds_total"`
	Host                 HostMeta      `json:"host"`
}

// RankingMetrics holds mean ranking metrics over scored queries.
type RankingMetrics struct {
	Questions int `json:"questions"`
	evals.RankingScore
}

// CompleteMetrics holds complete-evidence hits for five/short/long cutoffs.
type CompleteMetrics struct {
	Questions    int     `json:"questions"`
	FiveHits     int     `json:"five_hits"`
	FivePercent  float64 `json:"five_percent"`
	ShortHits    int     `json:"short_hits"`
	ShortPercent float64 `json:"short_percent"`
	LongHits     int     `json:"long_hits"`
	LongPercent  float64 `json:"long_percent"`
}

// LatencyStats summarizes memory_search latency in milliseconds.
type LatencyStats struct {
	Queries int     `json:"queries"`
	MeanMs  float64 `json:"mean_ms"`
	P50Ms   float64 `json:"p50_ms"`
	P95Ms   float64 `json:"p95_ms"`
}

// TokenStats summarizes tokens returned per query (chars/4 estimate).
type TokenStats struct {
	Queries int     `json:"queries"`
	Mean    float64 `json:"mean"`
	P50     float64 `json:"p50"`
	P95     float64 `json:"p95"`
}

// StyleMetrics is the aggregate payload for one style or overall.
type StyleMetrics struct {
	Questions int `json:"questions"`
	evals.RankingScore
	CompleteEvidence CompleteMetrics `json:"complete_evidence"`
	Latency          LatencyStats    `json:"latency"`
	TokensPerQuery   TokenStats      `json:"tokens_per_query"`
}

// ExcludedQuestion is one query without resolved evidence tokens.
type ExcludedQuestion struct {
	SampleID    string   `json:"sample_id"`
	Style       string   `json:"style"`
	QueryID     string   `json:"query_id"`
	Category    int      `json:"category"`
	QueryText   string   `json:"query_text"`
	RawEvidence []string `json:"raw_evidence"`
	Reason      string   `json:"reason"`
}

// UnresolvedEvidence is one evidence token that did not resolve to a turn.
type UnresolvedEvidence struct {
	SampleID  string `json:"sample_id"`
	Style     string `json:"style"`
	QueryID   string `json:"query_id"`
	Category  int    `json:"category"`
	QueryText string `json:"query_text"`
	Token     string `json:"token"`
	Reason    string `json:"reason"`
}

// RepeatResult is one complete repeat of all conversations for one system.
type RepeatResult struct {
	Repeat             int                       `json:"repeat"`
	Overall            StyleMetrics              `json:"overall"`
	ByStyle            map[string]StyleMetrics   `json:"by_style"`
	ByConversation     map[string]RankingMetrics `json:"by_conversation"`
	Resources          ResourcesMeta             `json:"resources"`
	ExcludedQuestions  []ExcludedQuestion        `json:"excluded_questions"`
	UnresolvedEvidence []UnresolvedEvidence      `json:"unresolved_evidence"`
}

// MetricRange records mean/min/max/spread over repeats.
type MetricRange struct {
	Mean   float64 `json:"mean"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	Spread float64 `json:"spread"`
}

// MetricsRange is the per-style repeat noise summary.
type MetricsRange struct {
	Questions  int         `json:"questions"`
	RecallAt1  MetricRange `json:"recall_at_1"`
	RecallAt3  MetricRange `json:"recall_at_3"`
	RecallAt10 MetricRange `json:"recall_at_10"`
	MRR        MetricRange `json:"mrr"`
	NDCGAt10   MetricRange `json:"ndcg_at_10"`
	Five       MetricRange `json:"five_percent"`
	Short      MetricRange `json:"short_percent"`
	Long       MetricRange `json:"long_percent"`
	LatencyP50 MetricRange `json:"latency_p50_ms"`
	LatencyP95 MetricRange `json:"latency_p95_ms"`
	TokensMean MetricRange `json:"tokens_per_query_mean"`
	TokensP50  MetricRange `json:"tokens_per_query_p50"`
	TokensP95  MetricRange `json:"tokens_per_query_p95"`
}

// Summary records the repeat noise floor across runs.
type Summary struct {
	Repeats int                     `json:"repeats"`
	Overall MetricsRange            `json:"overall"`
	ByStyle map[string]MetricsRange `json:"by_style"`
}

// Report is the top-level JSON and Markdown report payload.
type Report struct {
	SchemaVersion int            `json:"schema_version"`
	Metadata      Metadata       `json:"metadata"`
	Runs          []RepeatResult `json:"runs"`
	Summary       Summary        `json:"summary"`
}

// MarshalJSON renders the report JSON document with stable indentation.
func MarshalJSON(report *Report) ([]byte, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("locomoconv: encode report json: %w", err)
	}
	return append(data, '\n'), nil
}

// EnsureReportPathsNew fails when either report path already exists. Committed
// reports are immutable: every run must write new run-id files.
func EnsureReportPathsNew(paths ...string) error {
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("locomoconv: report path must be non-empty")
		}
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("locomoconv: report %q already exists; reports are immutable, use a new run-id", path)
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("locomoconv: stat report %q: %w", path, err)
		}
	}
	return nil
}

// WriteReports writes new JSON and Markdown report files without overwriting
// existing ones, creating parent directories as needed.
func WriteReports(report *Report, jsonPath, mdPath string) error {
	data, err := MarshalJSON(report)
	if err != nil {
		return err
	}
	md := []byte(RenderMarkdown(report))
	if err := EnsureReportPathsNew(jsonPath, mdPath); err != nil {
		return err
	}
	if err := writeNewFile(jsonPath, data); err != nil {
		return err
	}
	return writeNewFile(mdPath, md)
}

func writeNewFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("locomoconv: create report dir %q: %w", dir, err)
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("locomoconv: create report %q (immutable, no overwrite): %w", path, err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("locomoconv: write report %q: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("locomoconv: close report %q: %w", path, err)
	}
	return nil
}

// RenderMarkdown renders the human-readable report.
func RenderMarkdown(report *Report) string {
	var b strings.Builder
	meta := report.Metadata
	ds := meta.Dataset
	counts := meta.Counts

	b.WriteString("# OpenLore LoCoMo-Conv retrieval-only audition\n\n")
	fmt.Fprintf(&b, "- Generated (UTC): `%s`\n", meta.GeneratedAt)
	fmt.Fprintf(&b, "- Run id: `%s`\n", meta.RunID)
	fmt.Fprintf(&b, "- System: `%s` (lexical-only=%t)\n", meta.System, meta.LexicalOnly)
	fmt.Fprintf(&b, "- Legend: protocol=`%s`; embedder=`%s`; tokens/query: %s; shared bank: %s\n",
		meta.Legend.Protocol, meta.Legend.Embedder, meta.Legend.TokensPerQuery, meta.Legend.SharedBank)
	fmt.Fprintf(&b, "- Gates: leaks=%s (%s); abstention=%s (%s); as_of=%s (%s); lineage=%s (%s)\n",
		meta.Gates.Leaks.Status, meta.Gates.Leaks.Reason,
		meta.Gates.Abstention.Status, meta.Gates.Abstention.Reason,
		meta.Gates.AsOf.Status, meta.Gates.AsOf.Reason,
		meta.Gates.Lineage.Status, meta.Gates.Lineage.Reason)
	if meta.RetrievalNote != "" {
		fmt.Fprintf(&b, "- Retrieval note: %s\n", meta.RetrievalNote)
	}
	fmt.Fprintf(&b, "- OpenLore version: `%s`\n", meta.OpenLoreVersion)
	fmt.Fprintf(&b, "- OpenLore binary sha256: `%s`\n", meta.OpenLoreBinarySHA256)
	fmt.Fprintf(&b, "- Model: `%s` retrieval_mode=`%s` (%s)\n", meta.Model.Name, meta.Model.RetrievalMode, meta.Model.BankMode)
	if meta.Model.ONNXFile != "" || meta.Model.ModelDiskBytes > 0 {
		fmt.Fprintf(&b, "- Model artifact: ONNX `%s` precision `%s` sha256 `%s` (%d bytes), model disk %d bytes, dims %d\n",
			meta.Model.ONNXFile, meta.Model.Precision, meta.Model.ONNXSHA256, meta.Model.ONNXBytes, meta.Model.ModelDiskBytes, meta.Model.Dims)
	}
	fmt.Fprintf(&b, "- Dataset: `%s` (%s @ `%s`) sha256 `%s`, %d bytes; URL %s\n", ds.Name, ds.Source, ds.Commit, ds.SHA256, ds.Bytes, ds.URL)
	fmt.Fprintf(&b, "- Composed clusters: `%s` sha256 `%s`, %d bytes; URL %s\n", ds.MultimemName, ds.MultimemSHA256, ds.MultimemBytes, ds.MultimemURL)
	fmt.Fprintf(&b, "- License: %s\n", ds.License)
	fmt.Fprintf(&b, "- Tokenizer: `%s` revision `%s` sha256 `%s` (%s, special_tokens=%t, separator=%s)\n",
		meta.Tokenizer.Name, meta.Tokenizer.Revision, meta.Tokenizer.SHA256, meta.Tokenizer.Mode, meta.Tokenizer.SpecialTokens, meta.Tokenizer.Separator)
	fmt.Fprintf(&b, "- Retrieval: `memory_search` `limit=%d`, ranking top-K=%d\n", meta.Limit, meta.TopK)
	fmt.Fprintf(&b, "- Cost: %s\n", meta.Cost)
	fmt.Fprintf(&b, "- Counts: conversations=%d, sessions=%d, turns_ingested=%d, queries_total=%d, queries_scored=%d, queries_excluded=%d, unresolved_tokens=%d, unresolved_questions=%d, supportive_memory_entries=%d\n",
		counts.Conversations, counts.Sessions, counts.TurnsIngested, counts.QueriesTotal, counts.QueriesScored,
		counts.QueriesExcluded, counts.UnresolvedEvidenceTokens, counts.UnresolvedEvidenceQuestions, counts.SupportiveMemoryEntries)
	fmt.Fprintf(&b, "- Repeats: %d; total runtime %.2f s; host %s/%s\n\n", report.Summary.Repeats, meta.RuntimeSecondsTotal, meta.Host.GOOS, meta.Host.GOARCH)

	b.WriteString("## Summary across repeats (mean / spread)\n\n")
	b.WriteString("| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	writeSummaryMetrics(&b, "Overall", report.Summary.Overall)
	for _, style := range ScoredStyles {
		writeSummaryMetrics(&b, "style "+style, report.Summary.ByStyle[style])
	}
	b.WriteString("\n")

	b.WriteString("## Tokens returned per query (top-10 content, chars/4)\n\n")
	b.WriteString("| Scope | Questions | Mean mean/spread | p50 mean/spread | p95 mean/spread |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	writeTokenSummaryRow(&b, "Overall", report.Summary.Overall)
	for _, style := range ScoredStyles {
		writeTokenSummaryRow(&b, "style "+style, report.Summary.ByStyle[style])
	}
	b.WriteString("\n")

	for _, run := range report.Runs {
		fmt.Fprintf(&b, "## Repeat %d\n\n", run.Repeat)
		fmt.Fprintf(&b, "- Resources: peak RSS %.2f MiB (%s), ingest %.2f s (%.2f turns/s), disk peak conversation %d bytes, disk sum conversations %d bytes (%s), runtime %.2f s\n",
			run.Resources.PeakRSSMiB, run.Resources.PeakRSSMethod, run.Resources.IngestSeconds,
			run.Resources.IngestTurnsPerSecond, run.Resources.DiskPeakConversationBytes,
			run.Resources.DiskSumConversationsBytes, run.Resources.DiskMethod, run.Resources.RuntimeSeconds)
		fmt.Fprintf(&b, "- Tokens returned per query (top-10 content, chars/4): mean %.1f, p50 %.1f, p95 %.1f\n\n",
			run.Overall.TokensPerQuery.Mean, run.Overall.TokensPerQuery.P50, run.Overall.TokensPerQuery.P95)
		b.WriteString("| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
		writeStyleRow(&b, "overall", run.Overall)
		for _, style := range ScoredStyles {
			writeStyleRow(&b, style, run.ByStyle[style])
		}
		b.WriteString("\n")
	}

	b.WriteString("## By conversation (last repeat)\n\n")
	if len(report.Runs) > 0 {
		last := report.Runs[len(report.Runs)-1]
		b.WriteString("| Sample | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
		samples := make([]string, 0, len(last.ByConversation))
		for sample := range last.ByConversation {
			samples = append(samples, sample)
		}
		sort.Strings(samples)
		for _, sample := range samples {
			row := last.ByConversation[sample]
			fmt.Fprintf(&b, "| %s | %d | %.4f | %.4f | %.4f | %.4f | %.4f |\n",
				mdCell(sample), row.Questions, row.RecallAt1, row.RecallAt3, row.RecallAt10, row.MRR, row.NDCGAt10)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Unresolved evidence (last repeat)\n\n")
	if len(report.Runs) == 0 || len(report.Runs[len(report.Runs)-1].UnresolvedEvidence) == 0 {
		b.WriteString("_None._\n\n")
	} else {
		uList := report.Runs[len(report.Runs)-1].UnresolvedEvidence
		fmt.Fprintf(&b, "%d unresolved tokens; see JSON report for full rows.\n\n", len(uList))
	}
	b.WriteString("## Notes\n\n")
	fmt.Fprintf(&b, "- Legend: protocol=`%s`; embedder=`%s`; tokens/query: %s; shared bank: %s\n",
		meta.Legend.Protocol, meta.Legend.Embedder, meta.Legend.TokensPerQuery, meta.Legend.SharedBank)
	fmt.Fprintf(&b, "- Gates: leaks=%s (%s); abstention=%s (%s); as_of=%s (%s); lineage=%s (%s)\n",
		meta.Gates.Leaks.Status, meta.Gates.Leaks.Reason,
		meta.Gates.Abstention.Status, meta.Gates.Abstention.Reason,
		meta.Gates.AsOf.Status, meta.Gates.AsOf.Reason,
		meta.Gates.Lineage.Status, meta.Gates.Lineage.Reason)
	b.WriteString("- Retrieval-only benchmark: no LLM answerer or judge; cost is $0.\n")
	b.WriteString("- Ranking uses top-10 returned turn identities mapped only through `memory_read` `tags.turn_id`, with LoCoMo v1-compatible evidence canonicalization (`locomo.ResolveEvidence`).\n")
	b.WriteString("- Complete-evidence five/short/long uses the same rule and Qwen3-0.6B tokenizer cutoffs as the LoCoMo v2 anchor.\n")
	b.WriteString("- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.\n")
	b.WriteString("- LoCoMo-Conv is a retrieval-only adaptation; dialog, implicit, counterfactual and composed styles are reported separately because counterfactual/composed queries can test reasoning beyond retrieval.\n")
	return b.String()
}

func writeSummaryMetrics(b *strings.Builder, label string, m MetricsRange) {
	fmt.Fprintf(b, "| %s | %d | %.4f/%.4f | %.4f/%.4f | %.4f/%.4f | %.4f/%.4f | %.4f/%.4f | %.2f/%.2f | %.2f/%.2f | %.2f/%.2f | %.1f/%.1f | %.1f/%.1f |\n",
		mdCell(label), m.Questions,
		m.RecallAt1.Mean, m.RecallAt1.Spread,
		m.RecallAt3.Mean, m.RecallAt3.Spread,
		m.RecallAt10.Mean, m.RecallAt10.Spread,
		m.MRR.Mean, m.MRR.Spread,
		m.NDCGAt10.Mean, m.NDCGAt10.Spread,
		m.Five.Mean, m.Five.Spread,
		m.Short.Mean, m.Short.Spread,
		m.Long.Mean, m.Long.Spread,
		m.LatencyP50.Mean, m.LatencyP50.Spread,
		m.LatencyP95.Mean, m.LatencyP95.Spread)
}

func writeTokenSummaryRow(b *strings.Builder, label string, m MetricsRange) {
	fmt.Fprintf(b, "| %s | %d | %.1f/%.1f | %.1f/%.1f | %.1f/%.1f |\n",
		mdCell(label), m.Questions,
		m.TokensMean.Mean, m.TokensMean.Spread,
		m.TokensP50.Mean, m.TokensP50.Spread,
		m.TokensP95.Mean, m.TokensP95.Spread)
}

func writeStyleRow(b *strings.Builder, label string, m StyleMetrics) {
	fmt.Fprintf(b, "| %s | %d | %.4f | %.4f | %.4f | %.4f | %.4f | %.2f | %.2f | %.2f | %.1f | %.1f |\n",
		mdCell(label), m.Questions, m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10,
		m.CompleteEvidence.FivePercent, m.CompleteEvidence.ShortPercent, m.CompleteEvidence.LongPercent,
		m.Latency.P50Ms, m.Latency.P95Ms)
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.ReplaceAll(s, "|", "\\|")
}
