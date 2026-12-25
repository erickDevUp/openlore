package locomo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"openlore/internal/evals"
)

// SchemaVersion is the JSON report schema version.
const SchemaVersion = 1

// DatasetMeta records the pinned dataset identity in the report.
type DatasetMeta struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	URL    string `json:"url"`
	Commit string `json:"commit"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// ModelMeta records the embedding model, bank retrieval mode and artifact
// identity.
type ModelMeta struct {
	Name           string `json:"name"`
	BankMode       string `json:"bank_mode"`
	Revision       string `json:"revision,omitempty"`
	ONNXFile       string `json:"onnx_file,omitempty"`
	Precision      string `json:"precision,omitempty"`
	ONNXSHA256     string `json:"onnx_sha256,omitempty"`
	ONNXBytes      int64  `json:"onnx_bytes,omitempty"`
	ModelDiskBytes int64  `json:"model_disk_bytes,omitempty"`
	Dims           int    `json:"dims,omitempty"`
}

// ResourcesMeta records measured runtime resources for the run.
type ResourcesMeta struct {
	PeakRSSMiB           float64 `json:"peak_rss_mib,omitempty"`
	PeakRSSMethod        string  `json:"peak_rss_method,omitempty"`
	IngestSeconds        float64 `json:"ingest_seconds,omitempty"`
	IngestTurnsPerSecond float64 `json:"ingest_turns_per_second,omitempty"`
}

// HostMeta records the host platform that produced the report.
type HostMeta struct {
	GOOS   string `json:"goos"`
	GOARCH string `json:"goarch"`
}

// Counts records dataset and run counts.
type Counts struct {
	Conversations               int `json:"conversations"`
	Sessions                    int `json:"sessions"`
	TurnsIngested               int `json:"turns_ingested"`
	QuestionsTotal              int `json:"questions_total"`
	ExcludedCategory5           int `json:"excluded_category_5"`
	QuestionsConsidered         int `json:"questions_considered"`
	QuestionsScored             int `json:"questions_scored"`
	QuestionsExcluded           int `json:"questions_excluded"`
	UnresolvedEvidenceTokens    int `json:"unresolved_evidence_tokens"`
	UnresolvedEvidenceQuestions int `json:"unresolved_evidence_questions"`
}

// Metadata is the reproducibility metadata attached to each report.
type Metadata struct {
	GeneratedAt          string        `json:"generated_at"`
	Dataset              DatasetMeta   `json:"dataset"`
	OpenLoreVersion      string        `json:"openlore_version"`
	OpenLoreBinarySHA256 string        `json:"openlore_binary_sha256"`
	Model                ModelMeta     `json:"model"`
	Resources            ResourcesMeta `json:"resources"`
	TopK                 int           `json:"top_k"`
	Limit                int           `json:"limit"`
	ExcludedCategories   []int         `json:"excluded_categories"`
	Counts               Counts        `json:"counts"`
	RuntimeSeconds       float64       `json:"runtime_seconds"`
	Host                 HostMeta      `json:"host"`
}

// RankingMetrics holds mean ranking metrics over scored questions.
type RankingMetrics struct {
	Questions int `json:"questions"`
	evals.RankingScore
}

// CategoryReport is one category's ranking metrics with its LoCoMo name.
type CategoryReport struct {
	Name string `json:"name"`
	RankingMetrics
}

// LatencyStats summarizes memory_search latency in milliseconds.
type LatencyStats struct {
	Queries int     `json:"queries"`
	MeanMs  float64 `json:"mean_ms"`
	P50Ms   float64 `json:"p50_ms"`
	P95Ms   float64 `json:"p95_ms"`
}

// ExcludedQuestion is one queried-category question without resolved evidence.
type ExcludedQuestion struct {
	SampleID    string   `json:"sample_id"`
	Category    int      `json:"category"`
	Question    string   `json:"question"`
	RawEvidence []string `json:"raw_evidence"`
	Reason      string   `json:"reason"`
}

// UnresolvedEvidence is one evidence token that did not resolve to a turn.
type UnresolvedEvidence struct {
	SampleID string `json:"sample_id"`
	Category int    `json:"category"`
	Question string `json:"question"`
	Token    string `json:"token"`
	Reason   string `json:"reason"`
}

// Report is the top-level JSON and Markdown report payload.
type Report struct {
	SchemaVersion      int                       `json:"schema_version"`
	Metadata           Metadata                  `json:"metadata"`
	Overall            RankingMetrics            `json:"overall"`
	ByCategory         map[string]CategoryReport `json:"by_category"`
	ByConversation     map[string]RankingMetrics `json:"by_conversation"`
	Latency            LatencyStats              `json:"latency"`
	ExcludedQuestions  []ExcludedQuestion        `json:"excluded_questions"`
	UnresolvedEvidence []UnresolvedEvidence      `json:"unresolved_evidence"`
}

// MarshalJSON renders the report JSON document with stable indentation.
func MarshalJSON(report *Report) ([]byte, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("locomo: encode report json: %w", err)
	}
	return append(data, '\n'), nil
}

// WriteReports writes the JSON and Markdown report files, creating parent
// directories as needed.
func WriteReports(report *Report, jsonPath, mdPath string) error {
	data, err := MarshalJSON(report)
	if err != nil {
		return err
	}
	if err := writeFile(jsonPath, data); err != nil {
		return err
	}
	if err := writeFile(mdPath, []byte(RenderMarkdown(report))); err != nil {
		return err
	}
	return nil
}

func writeFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("locomo: create report dir %q: %w", dir, err)
		}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("locomo: write report %q: %w", path, err)
	}
	return nil
}

// RenderMarkdown renders the human-readable report.
func RenderMarkdown(report *Report) string {
	var b strings.Builder
	meta := report.Metadata
	ds := meta.Dataset
	counts := meta.Counts

	b.WriteString("# OpenLore LoCoMo retrieval-only benchmark\n\n")
	fmt.Fprintf(&b, "- Generated (UTC): `%s`\n", meta.GeneratedAt)
	fmt.Fprintf(&b, "- OpenLore version: `%s`\n", meta.OpenLoreVersion)
	fmt.Fprintf(&b, "- OpenLore binary sha256: `%s`\n", meta.OpenLoreBinarySHA256)
	fmt.Fprintf(&b, "- Dataset: `%s` (%s @ `%s`) sha256 `%s`, %d bytes\n", ds.Name, ds.Source, ds.Commit, ds.SHA256, ds.Bytes)
	fmt.Fprintf(&b, "- Dataset URL: %s\n", ds.URL)
	fmt.Fprintf(&b, "- Model: `%s` (%s)\n", meta.Model.Name, meta.Model.BankMode)
	if meta.Model.ONNXFile != "" || meta.Model.ModelDiskBytes > 0 || meta.Model.Revision != "" {
		fmt.Fprintf(&b, "- Model artifact: repo `%s` revision `%s` ONNX `%s` precision `%s` sha256 `%s` (%d bytes, %.2f MiB), model disk %d bytes (%.2f MiB), dims %d\n",
			meta.Model.Name, meta.Model.Revision, meta.Model.ONNXFile, meta.Model.Precision, meta.Model.ONNXSHA256,
			meta.Model.ONNXBytes, bytesToMiB(uint64(meta.Model.ONNXBytes)),
			meta.Model.ModelDiskBytes, bytesToMiB(uint64(meta.Model.ModelDiskBytes)), meta.Model.Dims)
	}
	if meta.Resources.PeakRSSMethod != "" {
		fmt.Fprintf(&b, "- Resources: peak RSS %.2f MiB (%s), ingest %.2f s (%.2f turns/s)\n",
			meta.Resources.PeakRSSMiB, meta.Resources.PeakRSSMethod,
			meta.Resources.IngestSeconds, meta.Resources.IngestTurnsPerSecond)
	}
	fmt.Fprintf(&b, "- Retrieval: bank `top_k=%d`, `memory_search` `limit=%d`\n", meta.TopK, meta.Limit)
	fmt.Fprintf(&b, "- Excluded categories: %s\n", formatIntList(meta.ExcludedCategories))
	fmt.Fprintf(&b, "- Counts: conversations=%d, sessions=%d, turns_ingested=%d, questions_total=%d, excluded_category_5=%d, questions_considered=%d, questions_scored=%d, questions_excluded=%d, unresolved_evidence_tokens=%d, unresolved_evidence_questions=%d\n",
		counts.Conversations, counts.Sessions, counts.TurnsIngested, counts.QuestionsTotal,
		counts.ExcludedCategory5, counts.QuestionsConsidered, counts.QuestionsScored,
		counts.QuestionsExcluded, counts.UnresolvedEvidenceTokens, counts.UnresolvedEvidenceQuestions)
	fmt.Fprintf(&b, "- Runtime: %.2f s\n", meta.RuntimeSeconds)
	fmt.Fprintf(&b, "- Host: %s/%s\n\n", meta.Host.GOOS, meta.Host.GOARCH)

	b.WriteString("## Overall\n\n")
	b.WriteString("| Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	writeRankingRow(&b, "", report.Overall)
	b.WriteString("\n")

	b.WriteString("## By category\n\n")
	b.WriteString("| Category | Name | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, category := range ScoredCategories {
		key := fmt.Sprintf("%d", category)
		cr, ok := report.ByCategory[key]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %.4f | %.4f | %.4f | %.4f | %.4f |\n",
			key, mdCell(cr.Name), cr.Questions,
			cr.RecallAt1, cr.RecallAt3, cr.RecallAt10, cr.MRR, cr.NDCGAt10)
	}
	b.WriteString("\n")

	b.WriteString("## Latency (`memory_search`)\n\n")
	b.WriteString("| Queries | Mean (ms) | p50 (ms) | p95 (ms) |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| %d | %.3f | %.3f | %.3f |\n\n",
		report.Latency.Queries, report.Latency.MeanMs, report.Latency.P50Ms, report.Latency.P95Ms)

	b.WriteString("## By conversation\n\n")
	b.WriteString("| Sample | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	samples := make([]string, 0, len(report.ByConversation))
	for sample := range report.ByConversation {
		samples = append(samples, sample)
	}
	sort.Strings(samples)
	for _, sample := range samples {
		row := report.ByConversation[sample]
		fmt.Fprintf(&b, "| %s | %d | %.4f | %.4f | %.4f | %.4f | %.4f |\n",
			mdCell(sample), row.Questions, row.RecallAt1, row.RecallAt3, row.RecallAt10, row.MRR, row.NDCGAt10)
	}
	b.WriteString("\n")

	b.WriteString("## Excluded questions\n\n")
	if len(report.ExcludedQuestions) == 0 {
		b.WriteString("_None._\n\n")
	} else {
		b.WriteString("| Sample | Category | Question | Raw evidence | Reason |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, q := range report.ExcludedQuestions {
			fmt.Fprintf(&b, "| %s | %d | %s | %s | %s |\n",
				mdCell(q.SampleID), q.Category, mdCell(q.Question), mdCell(formatRawEvidence(q.RawEvidence)), mdCell(q.Reason))
		}
		b.WriteString("\n")
	}

	b.WriteString("## Unresolved evidence\n\n")
	if len(report.UnresolvedEvidence) == 0 {
		b.WriteString("_None._\n\n")
	} else {
		b.WriteString("| Sample | Category | Question | Token | Reason |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, u := range report.UnresolvedEvidence {
			fmt.Fprintf(&b, "| %s | %d | %s | `%s` | %s |\n",
				mdCell(u.SampleID), u.Category, mdCell(u.Question), mdCell(u.Token), mdCell(u.Reason))
		}
		b.WriteString("\n")
	}

	b.WriteString("## Notes\n\n")
	b.WriteString("- Category 5 (adversarial) is excluded from scoring and never queried; the benchmark is retrieval-only (no LLM answerer or judge) and is not LoCoMo QA F1 or vendor \"J\".\n")
	b.WriteString("- Recall@k = fraction of expected evidence refs matched within the top k returned turn identities (k = 1, 3, 10).\n")
	b.WriteString("- MRR = 1 / rank of the first returned item matching any expected ref (0 when none match).\n")
	b.WriteString("- nDCG@10 = binary gains over top-10 (a returned item gains 1 when it newly matches at least one not-yet-matched expected ref); IDCG covers min(expected refs, 10).\n")
	b.WriteString("- Returned items map to turns only through `memory_read` `tags.turn_id`, never by content.\n")
	b.WriteString("- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.\n")
	b.WriteString("- Dataset provenance, metric definitions and caveats: [internal/bench/locomo/README.md](../README.md).\n")
	return b.String()
}

func writeRankingRow(b *strings.Builder, label string, m RankingMetrics) {
	if label == "" {
		fmt.Fprintf(b, "| %d | %.4f | %.4f | %.4f | %.4f | %.4f |\n",
			m.Questions, m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10)
		return
	}
	fmt.Fprintf(b, "| %s | %d | %.4f | %.4f | %.4f | %.4f | %.4f |\n",
		mdCell(label), m.Questions, m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10)
}

func formatIntList(values []int) string {
	parts := make([]string, 0, len(values))
	for _, v := range values {
		parts = append(parts, fmt.Sprintf("%d", v))
	}
	return strings.Join(parts, ", ")
}

func formatRawEvidence(raw []string) string {
	if len(raw) == 0 {
		return "[]"
	}
	return "[" + strings.Join(raw, ", ") + "]"
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.ReplaceAll(s, "|", "\\|")
}
