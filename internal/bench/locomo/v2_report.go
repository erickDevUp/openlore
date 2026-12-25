package locomo

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// V2SchemaVersion is the JSON report schema version for the v2 report.
const V2SchemaVersion = 2

// TokenizerMeta records the tokenizer identity and mode used for cutoffs.
type TokenizerMeta struct {
	Name          string `json:"name"`
	Revision      string `json:"revision"`
	File          string `json:"file"`
	SHA256        string `json:"sha256"`
	Mode          string `json:"mode"`
	SpecialTokens bool   `json:"special_tokens"`
	Separator     string `json:"separator"`
}

// V2Rules documents the scoring rules applied by the v2 run.
type V2Rules struct {
	QuestionSet string            `json:"question_set"`
	HitRule     string            `json:"hit_rule"`
	Cutoffs     map[string]string `json:"cutoffs"`
	MaxResults  int               `json:"max_results"`
}

// V2Counts records dataset and run counts for v2.
type V2Counts struct {
	Conversations               int `json:"conversations"`
	Sessions                    int `json:"sessions"`
	TurnsIngested               int `json:"turns_ingested"`
	QuestionsTotal              int `json:"questions_total"`
	ExcludedCategory5           int `json:"excluded_category_5"`
	QuestionsConsidered         int `json:"questions_considered"`
	QuestionsScored             int `json:"questions_scored"`
	QuestionsExcluded           int `json:"questions_excluded"`
	ExcludedEmptyEvidence       int `json:"excluded_empty_evidence"`
	ExcludedUnresolvedEvidence  int `json:"excluded_unresolved_evidence"`
	UnresolvedEvidenceTokens    int `json:"unresolved_evidence_tokens"`
	UnresolvedEvidenceQuestions int `json:"unresolved_evidence_questions"`
	RankingQuestionsScored      int `json:"ranking_questions_scored"`
}

// V2Metadata is the reproducibility metadata of a v2 report.
type V2Metadata struct {
	GeneratedAt          string           `json:"generated_at"`
	Dataset              DatasetMeta      `json:"dataset"`
	OpenLoreVersion      string           `json:"openlore_version"`
	OpenLoreBinarySHA256 string           `json:"openlore_binary_sha256"`
	QueryMode            string           `json:"query_mode"`
	QueriesJSON          *QueriesJSONMeta `json:"queries_json,omitempty"`
	NoNeighbors          bool             `json:"no_neighbors"`
	Ablation             string           `json:"ablation,omitempty"`
	ModeNote             string           `json:"mode_note,omitempty"`
	Model                ModelMeta        `json:"model"`
	Resources            ResourcesMeta    `json:"resources"`
	RetrievalMode        string           `json:"retrieval_mode"`
	LexicalOnly          bool             `json:"lexical_only"`
	TopK                 int              `json:"top_k"`
	Limit                int              `json:"limit"`
	ExcludedCategories   []int            `json:"excluded_categories"`
	Counts               V2Counts         `json:"counts"`
	Rules                V2Rules          `json:"rules"`
	Tokenizer            TokenizerMeta    `json:"tokenizer"`
	RuntimeSeconds       float64          `json:"runtime_seconds"`
	Host                 HostMeta         `json:"host"`
}

// CutoffCount is one cutoff's hit count and percentage of questions.
type CutoffCount struct {
	Hits    int     `json:"hits"`
	Percent float64 `json:"percent"`
}

// CompleteEvidenceMetrics holds the three cutoff results for a question group.
type CompleteEvidenceMetrics struct {
	Questions int         `json:"questions"`
	Five      CutoffCount `json:"five"`
	Short     CutoffCount `json:"short"`
	Long      CutoffCount `json:"long"`
}

// CompleteEvidenceCategory is one category's complete-evidence metrics.
type CompleteEvidenceCategory struct {
	Name string `json:"name"`
	CompleteEvidenceMetrics
}

// CompleteEvidenceSummary is the overall and per-category v2 scoring result.
type CompleteEvidenceSummary struct {
	Overall    CompleteEvidenceMetrics             `json:"overall"`
	ByCategory map[string]CompleteEvidenceCategory `json:"by_category"`
}

// V2RankingReport holds the v1-compatible ranking metrics in a v2 report.
type V2RankingReport struct {
	Note           string                    `json:"note"`
	Overall        RankingMetrics            `json:"overall"`
	ByCategory     map[string]CategoryReport `json:"by_category"`
	ByConversation map[string]RankingMetrics `json:"by_conversation"`
}

// ExternalSystem is one system's published hit counts in the external snapshot.
type ExternalSystem struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Five  int    `json:"five"`
	Short int    `json:"short"`
	Long  int    `json:"long"`
}

// ExternalSnapshot is the external published comparison snapshot (AgentMemory
// run record revision b1bf403b, snapshot date 2026-12-12). It is static
// reference data, clearly not produced by this harness.
type ExternalSnapshot struct {
	Label             string                      `json:"label"`
	ArticleURL        string                      `json:"article_url"`
	RunRecordURL      string                      `json:"run_record_url"`
	RunRecordRevision string                      `json:"run_record_revision"`
	RunRecordSHA256   string                      `json:"run_record_sha256"`
	OverlapURL        string                      `json:"overlap_url"`
	OverlapSHA256     string                      `json:"overlap_sha256"`
	SnapshotDate      string                      `json:"snapshot_date"`
	Questions         int                         `json:"questions"`
	Cutoffs           map[string]string           `json:"cutoffs"`
	Systems           []ExternalSystem            `json:"systems"`
	CategoryQuestions map[string]int              `json:"category_questions"`
	ByCategory        map[string][]ExternalSystem `json:"by_category"`
}

// V2Report is the top-level JSON and Markdown v2 report payload.
type V2Report struct {
	SchemaVersion      int                     `json:"schema_version"`
	Metadata           V2Metadata              `json:"metadata"`
	CompleteEvidence   CompleteEvidenceSummary `json:"complete_evidence"`
	Ranking            V2RankingReport         `json:"ranking"`
	Latency            LatencyStats            `json:"latency"`
	ExcludedQuestions  []ExcludedQuestion      `json:"excluded_questions"`
	UnresolvedEvidence []UnresolvedEvidence    `json:"unresolved_evidence"`
	ExternalSnapshot   ExternalSnapshot        `json:"external_snapshot"`
}

// MarshalJSONV2 renders the v2 report JSON document with stable indentation.
func MarshalJSONV2(report *V2Report) ([]byte, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("locomo: encode v2 report json: %w", err)
	}
	return append(data, '\n'), nil
}

// WriteReportsV2 writes the v2 JSON and Markdown report files.
func WriteReportsV2(report *V2Report, jsonPath, mdPath string) error {
	data, err := MarshalJSONV2(report)
	if err != nil {
		return err
	}
	if err := writeFile(jsonPath, data); err != nil {
		return err
	}
	return writeFile(mdPath, []byte(RenderMarkdownV2(report)))
}

func externalSystem(key, name string, five, short, long int) ExternalSystem {
	return ExternalSystem{Key: key, Name: name, Five: five, Short: short, Long: long}
}

// externalComparisonSnapshot returns the verified 2026-12-12 external snapshot
// (original ordering, AgentMemory hybrid, local configurations only).
func externalComparisonSnapshot() ExternalSnapshot {
	systems := []ExternalSystem{
		externalSystem("agentmemory-hybrid", "AgentMemory (hybrid)", 770, 917, 1111),
		externalSystem("mem0", "Mem0", 822, 914, 1081),
		externalSystem("langgraph", "LangGraph", 671, 833, 1055),
		externalSystem("supermemory", "Supermemory", 680, 850, 1035),
		externalSystem("hindsight", "Hindsight", 350, 555, 952),
		externalSystem("sqlite", "their `sqlite` baseline", 655, 768, 939),
	}
	return ExternalSnapshot{
		Label:             "external published snapshot, not re-run by this harness",
		ArticleURL:        "https://www.agent-memory.dev/research/locomo-retrieval",
		RunRecordURL:      "https://www.agent-memory.dev/comparison-runs.json",
		RunRecordRevision: "b1bf403b4a255fe4e617e3639e28fa17106edd61",
		RunRecordSHA256:   "910b5cf12a143dceca802b1c85fc888006e6441c9047c2f0a316ae1ee0342519",
		OverlapURL:        "https://www.agent-memory.dev/locomo-overlap-2026-12-12.json",
		OverlapSHA256:     "8f34eeeed7645ee7fc39de7eddc4e706380100564998f6f67b9970128af51977",
		SnapshotDate:      "2026-12-12",
		Questions:         1531,
		Cutoffs: map[string]string{
			"five":  "first 5 results",
			"short": "first 400 tokens",
			"long":  "first 1200 tokens",
		},
		Systems: systems,
		CategoryQuestions: map[string]int{
			"single-hop":  840,
			"temporal":    320,
			"multi-hop":   279,
			"open-domain": 92,
		},
		ByCategory: map[string][]ExternalSystem{
			"single-hop": {
				externalSystem("agentmemory-hybrid", "AgentMemory (hybrid)", 537, 624, 726),
				externalSystem("mem0", "Mem0", 543, 601, 682),
				externalSystem("langgraph", "LangGraph", 434, 544, 667),
				externalSystem("supermemory", "Supermemory", 437, 549, 644),
				externalSystem("hindsight", "Hindsight", 244, 369, 608),
				externalSystem("sqlite", "their `sqlite` baseline", 448, 529, 625),
			},
			"temporal": {
				externalSystem("agentmemory-hybrid", "AgentMemory (hybrid)", 187, 216, 256),
				externalSystem("mem0", "Mem0", 221, 234, 262),
				externalSystem("langgraph", "LangGraph", 189, 211, 253),
				externalSystem("supermemory", "Supermemory", 193, 217, 256),
				externalSystem("hindsight", "Hindsight", 86, 149, 246),
				externalSystem("sqlite", "their `sqlite` baseline", 182, 201, 232),
			},
			"multi-hop": {
				externalSystem("agentmemory-hybrid", "AgentMemory (hybrid)", 27, 48, 93),
				externalSystem("mem0", "Mem0", 37, 56, 97),
				externalSystem("langgraph", "LangGraph", 29, 51, 93),
				externalSystem("supermemory", "Supermemory", 29, 54, 94),
				externalSystem("hindsight", "Hindsight", 8, 19, 67),
				externalSystem("sqlite", "their `sqlite` baseline", 14, 22, 57),
			},
			"open-domain": {
				externalSystem("agentmemory-hybrid", "AgentMemory (hybrid)", 19, 29, 36),
				externalSystem("mem0", "Mem0", 21, 23, 40),
				externalSystem("langgraph", "LangGraph", 19, 27, 42),
				externalSystem("supermemory", "Supermemory", 21, 30, 41),
				externalSystem("hindsight", "Hindsight", 12, 18, 31),
				externalSystem("sqlite", "their `sqlite` baseline", 11, 16, 25),
			},
		},
	}
}

// RenderMarkdownV2 renders the human-readable v2 report.
func RenderMarkdownV2(report *V2Report) string {
	var b strings.Builder
	meta := report.Metadata
	ds := meta.Dataset
	counts := meta.Counts
	ce := report.CompleteEvidence

	b.WriteString("# OpenLore LoCoMo retrieval-only benchmark — v2 (complete-evidence rules)")
	if meta.NoNeighbors {
		b.WriteString(" — no-neighbors ablation")
	}
	b.WriteString("\n\n")
	if meta.LexicalOnly {
		fmt.Fprintf(&b, "> **Mode:** %s\n\n", meta.ModeNote)
	}
	fmt.Fprintf(&b, "- Generated (UTC): `%s`\n", meta.GeneratedAt)
	fmt.Fprintf(&b, "- OpenLore version: `%s`\n", meta.OpenLoreVersion)
	fmt.Fprintf(&b, "- OpenLore binary sha256: `%s`\n", meta.OpenLoreBinarySHA256)
	fmt.Fprintf(&b, "- Query mode: `%s`", meta.QueryMode)
	if meta.QueriesJSON != nil {
		q := meta.QueriesJSON
		fmt.Fprintf(&b, " (`%s`, sha256 `%s`, %d entries, model `%s`, prompt sha256 `%s`, generated `%s`, fallbacks %d",
			q.Path, q.SHA256, q.Entries, q.Model, q.PromptSHA256, q.GeneratedAt, q.FallbackCount)
		if q.Note != "" {
			fmt.Fprintf(&b, ", note %s", q.Note)
		}
		b.WriteString(")")
	}
	b.WriteString("\n")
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
	fmt.Fprintf(&b, "- Retrieval mode: `%s`; bank `top_k=%d`, `memory_search` `limit=%d`\n", meta.RetrievalMode, meta.TopK, meta.Limit)
	if meta.NoNeighbors {
		if meta.LexicalOnly {
			fmt.Fprintf(&b, "- Ablation: `%s` (turn_id omitted at ingest; not a normal configuration)\n", meta.Ablation)
		} else {
			fmt.Fprintf(&b, "- Ablation: `%s` — %s\n", meta.Ablation, meta.ModeNote)
		}
	}
	fmt.Fprintf(&b, "- Tokenizer: `%s` @ `%s` (%s sha256 `%s`, mode `%s`, special tokens=%t, separator `%s`)\n",
		meta.Tokenizer.Name, meta.Tokenizer.Revision, meta.Tokenizer.File, meta.Tokenizer.SHA256,
		meta.Tokenizer.Mode, meta.Tokenizer.SpecialTokens, meta.Tokenizer.Separator)
	fmt.Fprintf(&b, "- Excluded categories: %s\n", formatIntList(meta.ExcludedCategories))
	fmt.Fprintf(&b, "- Counts: conversations=%d, sessions=%d, turns_ingested=%d, questions_total=%d, excluded_category_5=%d, questions_considered=%d, questions_scored=%d, questions_excluded=%d (empty_evidence=%d, unresolved_evidence=%d), unresolved_evidence_tokens=%d, unresolved_evidence_questions=%d, ranking_questions_scored=%d\n",
		counts.Conversations, counts.Sessions, counts.TurnsIngested, counts.QuestionsTotal,
		counts.ExcludedCategory5, counts.QuestionsConsidered, counts.QuestionsScored,
		counts.QuestionsExcluded, counts.ExcludedEmptyEvidence, counts.ExcludedUnresolvedEvidence,
		counts.UnresolvedEvidenceTokens, counts.UnresolvedEvidenceQuestions, counts.RankingQuestionsScored)
	fmt.Fprintf(&b, "- Runtime: %.2f s\n", meta.RuntimeSeconds)
	fmt.Fprintf(&b, "- Host: %s/%s\n\n", meta.Host.GOOS, meta.Host.GOARCH)

	b.WriteString("## Complete-evidence rules\n\n")
	fmt.Fprintf(&b, "- Question set: %s.\n", meta.Rules.QuestionSet)
	fmt.Fprintf(&b, "- Hit: %s.\n", meta.Rules.HitRule)
	fmt.Fprintf(&b, "- Cutoffs: `five` = %s; `short` = %s; `long` = %s; one `memory_search` per question with `limit: %d`; returned text is the `content` field of each result in rank order.\n",
		meta.Rules.Cutoffs["five"], meta.Rules.Cutoffs["short"], meta.Rules.Cutoffs["long"], meta.Rules.MaxResults)
	b.WriteString("- Token cutoffs join the returned results with newline separators and take the first N tokens of the joined text.\n\n")

	b.WriteString("## Complete evidence — overall\n\n")
	b.WriteString("| Cutoff | Hits | Questions | Percentage |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	writeCutoffRow(&b, "five (first 5 results)", ce.Overall.Five, ce.Overall.Questions)
	writeCutoffRow(&b, "short (first 400 tokens)", ce.Overall.Short, ce.Overall.Questions)
	writeCutoffRow(&b, "long (first 1200 tokens)", ce.Overall.Long, ce.Overall.Questions)
	b.WriteString("\n")

	b.WriteString("## Complete evidence — by category\n\n")
	b.WriteString("| Category | Name | Questions | five | short | long |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	for _, category := range ScoredCategories {
		key := fmt.Sprintf("%d", category)
		cr, ok := ce.ByCategory[key]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %s | %s | %s |\n",
			key, mdCell(cr.Name), cr.Questions,
			formatCutoffCell(cr.Five), formatCutoffCell(cr.Short), formatCutoffCell(cr.Long))
	}
	b.WriteString("\n")

	snap := report.ExternalSnapshot
	b.WriteString("## Comparison with external published snapshot\n\n")
	fmt.Fprintf(&b, "External rows are the **published %s snapshot** from the [AgentMemory LoCoMo article](%s) and [run record](%s) (revision `%s`, run record sha256 `%s`); they are **external figures, not re-run by this harness**. Cutoffs are the same: first 1200 tokens, first 400 tokens, first 5 results, out of %d questions. The OpenLore row is from this report.\n\n",
		snap.SnapshotDate, snap.ArticleURL, snap.RunRecordURL, snap.RunRecordRevision, snap.RunRecordSHA256, snap.Questions)
	b.WriteString("| System | Source | 1,200 tokens | 400 tokens | 5 results |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| OpenLore (this report) | this report (v2 rules) | %s | %s | %s |\n",
		formatExternalCell(ce.Overall.Long.Hits, ce.Overall.Questions),
		formatExternalCell(ce.Overall.Short.Hits, ce.Overall.Questions),
		formatExternalCell(ce.Overall.Five.Hits, ce.Overall.Questions))
	for _, sys := range snap.Systems {
		fmt.Fprintf(&b, "| %s | external published snapshot | %s | %s | %s |\n",
			mdCell(sys.Name),
			formatExternalCell(sys.Long, snap.Questions),
			formatExternalCell(sys.Short, snap.Questions),
			formatExternalCell(sys.Five, snap.Questions))
	}
	b.WriteString("\n")

	b.WriteString("## Ranking metrics (v1-compatible)\n\n")
	fmt.Fprintf(&b, "_%s._\n\n", report.Ranking.Note)
	b.WriteString("### Overall\n\n")
	b.WriteString("| Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	writeRankingRow(&b, "", report.Ranking.Overall)
	b.WriteString("\n")
	b.WriteString("### By category\n\n")
	b.WriteString("| Category | Name | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, category := range ScoredCategories {
		key := fmt.Sprintf("%d", category)
		cr, ok := report.Ranking.ByCategory[key]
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

	b.WriteString("### Ranking by conversation\n\n")
	b.WriteString("| Sample | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	samples := make([]string, 0, len(report.Ranking.ByConversation))
	for sample := range report.Ranking.ByConversation {
		samples = append(samples, sample)
	}
	sort.Strings(samples)
	for _, sample := range samples {
		row := report.Ranking.ByConversation[sample]
		fmt.Fprintf(&b, "| %s | %d | %.4f | %.4f | %.4f | %.4f | %.4f |\n",
			mdCell(sample), row.Questions, row.RecallAt1, row.RecallAt3, row.RecallAt10, row.MRR, row.NDCGAt10)
	}
	b.WriteString("\n")

	b.WriteString("## Excluded questions (empty evidence)\n\n")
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

	b.WriteString("## Unresolved evidence (strict raw token matching)\n\n")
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
	b.WriteString("- Category 5 (adversarial) is excluded from scoring and never queried; this is retrieval-only (no LLM answerer or judge) and is not LoCoMo QA F1 or vendor \"J\".\n")
	b.WriteString("- Complete-evidence hit: whitespace-normalized returned text must contain every cited evidence turn in full; identical text can satisfy multiple citations.\n")
	b.WriteString("- Strict raw evidence matching: tokens are split on ';' and whitespace and compared verbatim to ingested `dia_id`s, with no zero-pad canonicalization (so `D30:05` is unresolved). Any unresolved token excludes the question from the 1,531-question set; 4 empty-evidence questions are also excluded (9 exclusions listed above).\n")
	if meta.NoNeighbors {
		b.WriteString("- Ranking metrics keep the v1 definition (Recall@k, MRR, nDCG@10 over top 10) on the v1-compatible 1,536-question set using canonical resolution; in this no-neighbors ablation the `turn_id` tag is omitted at ingest so returned items map to turns only through `memory_read` `tags.dia_id`, never by content.\n")
	} else {
		b.WriteString("- Ranking metrics keep the v1 definition (Recall@k, MRR, nDCG@10 over top 10) on the v1-compatible 1,536-question set using canonical resolution; returned items map to turns only through `memory_read` `tags.turn_id`.\n")
	}
	b.WriteString("- The 5 unresolved-evidence questions are still queried with `memory_search` for the ranking section; the 4 empty-evidence questions are never queried.\n")
	if meta.QueriesJSON != nil {
		b.WriteString("- Query source: frozen query-writer JSON; each `memory_search` uses the frozen keywords for that question instead of the raw question text. Evidence, ranking and cutoff rules are unchanged.\n")
	}
	if meta.LexicalOnly {
		b.WriteString("- Never changes or tunes retrieval behavior: no stemmer, stopword list, fusion or switch changes; no embedding model is loaded or called; each fresh per-conversation bank has its embedding config cleared with `openlore bank set-embedding --clear` before ingest and search. This is a preliminary lexical-only diagnostic, not the hybrid benchmark.\n")
	}
	b.WriteString("- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.\n")
	b.WriteString("- External comparison figures are the published 2026-12-12 snapshot (not re-run here); see the comparison article for the per-category reading.\n")
	b.WriteString("- Dataset provenance, metric definitions, comparison article and caveats: [internal/bench/locomo/README.md](../README.md).\n")
	return b.String()
}

func writeCutoffRow(b *strings.Builder, label string, c CutoffCount, questions int) {
	fmt.Fprintf(b, "| %s | %d | %d | %.2f%% |\n", label, c.Hits, questions, c.Percent)
}

func formatCutoffCell(c CutoffCount) string {
	return fmt.Sprintf("%d (%.2f%%)", c.Hits, c.Percent)
}

func formatExternalCell(hits, questions int) string {
	return fmt.Sprintf("%d (%.2f%%)", hits, percentOf(hits, questions))
}
