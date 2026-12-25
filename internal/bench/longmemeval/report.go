package longmemeval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"openlore/internal/bench/locomo"
	"openlore/internal/evals"
)

// SchemaVersion is the JSON report schema version.
const SchemaVersion = 1

// Caveat is printed prominently in every report because this subset is a
// directional diagnostic, not a leaderboard-comparable benchmark.
const Caveat = "30-question non-abstention stratified subset; directional diagnostic, not comparable to official LongMemEval leaderboard numbers; English-only; no LLM judge."

// Retrieval mode values recorded in report metadata.
const (
	RetrievalModeHybrid      = "hybrid"
	RetrievalModeLexicalOnly = "lexical-only"

	// HybridModeNote documents the default hybrid bank behavior.
	HybridModeNote = "hybrid default (new bank on fresh DB with ibm-granite/granite-embedding-97m-multilingual-r2 fp32 onnx/model.onnx; no explicit config)"
	// LexicalModeNote documents the preliminary lexical-only mode.
	LexicalModeNote = "preliminary lexical-only run: no embedding model loaded; each fresh question bank cleared with `openlore bank set-embedding --db <tmp> --bank default --clear` before ingest/search; not the hybrid benchmark"
	// LexicalNoNeighborsModeNote documents the lexical-only no-neighbors ablation.
	LexicalNoNeighborsModeNote = "preliminary lexical-only ablation (no-neighbors): no embedding model loaded; turn_id tag omitted during ingest so FTS5 v3 +/-1 neighbor expansion is inactive; not the normal configuration"
	// NoNeighborsModeNote documents the no-neighbors ablation in any mode.
	NoNeighborsModeNote = "ablation (no-neighbors): turn_id tag omitted during ingest so FTS5 v3 +/-1 neighbor expansion is inactive; not the normal configuration"
	// AblationNoNeighbors is the ablation label recorded in report metadata.
	AblationNoNeighbors = "no-neighbors"
)

// IngestMappingNoNeighbors documents the ablation mapping without turn_id.
const IngestMappingNoNeighbors = "ingest every turn of haystack_sessions in order via memory_remember with content = turn content verbatim (read back via memory_read and verified byte-identical) and tags session = haystack_session_ids[i] only; turn_id is omitted (ablation no-neighbors: FTS5 v3 +/-1 neighbor expansion is inactive); kind = turn"

// DatasetMeta records the pinned dataset identity in the report.
type DatasetMeta struct {
	Name         string `json:"name"`
	Source       string `json:"source"`
	URL          string `json:"url"`
	File         string `json:"file"`
	License      string `json:"license"`
	Language     string `json:"language"`
	SHA256       string `json:"sha256"`
	SourceSHA256 string `json:"source_sha256"`
	SubsetSHA256 string `json:"subset_sha256"`
	Bytes        int64  `json:"bytes"`
}

// SelectionMeta records the frozen subset rule and exact selected IDs.
type SelectionMeta struct {
	Rule                     string              `json:"rule"`
	Salt                     string              `json:"salt"`
	ExcludedAbstentionSuffix string              `json:"excluded_abstention_suffix"`
	ExcludedAbstentionCount  int                 `json:"excluded_abstention_count"`
	QuestionTypes            []string            `json:"question_types"`
	PerQuestionType          int                 `json:"per_question_type"`
	QuestionsSelected        int                 `json:"questions_selected"`
	QuestionIDs              []string            `json:"question_ids"`
	ByQuestionType           map[string][]string `json:"by_question_type"`
}

// Counts records dataset and run counts.
type Counts struct {
	QuestionsLoaded           int `json:"questions_loaded"`
	QuestionsSelected         int `json:"questions_selected"`
	QuestionTypes             int `json:"question_types"`
	SessionsIngested          int `json:"sessions_ingested"`
	TurnsIngested             int `json:"turns_ingested"`
	ExpectedEvidenceTurns     int `json:"expected_evidence_turns"`
	CompleteEvidenceQuestions int `json:"complete_evidence_questions"`
	RankingQuestionsScored    int `json:"ranking_questions_scored"`
}

// Rules documents the scoring and mapping rules applied by the run.
type Rules struct {
	QuestionSet   string            `json:"question_set"`
	HitRule       string            `json:"hit_rule"`
	RankingRule   string            `json:"ranking_rule"`
	IngestMapping string            `json:"ingest_mapping"`
	Cutoffs       map[string]string `json:"cutoffs"`
	MaxResults    int               `json:"max_results"`
}

// Metadata is the reproducibility metadata of a report.
type Metadata struct {
	GeneratedAt          string               `json:"generated_at"`
	Dataset              DatasetMeta          `json:"dataset"`
	OpenLoreVersion      string               `json:"openlore_version"`
	OpenLoreBinarySHA256 string               `json:"openlore_binary_sha256"`
	EngineCommit         string               `json:"engine_commit"`
	EngineLabel          string               `json:"engine_label"`
	HarnessBinarySHA256  string               `json:"harness_binary_sha256"`
	Model                locomo.ModelMeta     `json:"model"`
	RetrievalMode        string               `json:"retrieval_mode"`
	LexicalOnly          bool                 `json:"lexical_only"`
	NoNeighbors          bool                 `json:"no_neighbors"`
	Ablation             string               `json:"ablation,omitempty"`
	ModeNote             string               `json:"mode_note"`
	TopK                 int                  `json:"top_k"`
	Limit                int                  `json:"limit"`
	Selection            SelectionMeta        `json:"selection"`
	Counts               Counts               `json:"counts"`
	Rules                Rules                `json:"rules"`
	Tokenizer            locomo.TokenizerMeta `json:"tokenizer"`
	RuntimeSeconds       float64              `json:"runtime_seconds"`
	Host                 locomo.HostMeta      `json:"host"`
	Caveat               string               `json:"caveat"`
}

// RankingReport holds overall and per-question_type ranking metrics.
type RankingReport struct {
	Note           string                           `json:"note"`
	Overall        locomo.RankingMetrics            `json:"overall"`
	ByQuestionType map[string]locomo.CategoryReport `json:"by_question_type"`
}

// EvidenceTurnRef identifies one expected evidence turn without committing
// dataset turn text.
type EvidenceTurnRef struct {
	Session string `json:"session"`
	TurnID  string `json:"turn_id"`
}

// ReturnedRef is one returned search item mapped through memory_read tags.
type ReturnedRef struct {
	Rank    int    `json:"rank"`
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Session string `json:"session"`
	TurnID  string `json:"turn_id"`
}

// CompleteEvidenceJSON holds the three cutoff outcomes for one question.
type CompleteEvidenceJSON struct {
	Five  bool `json:"five"`
	Short bool `json:"short"`
	Long  bool `json:"long"`
}

// QuestionResult preserves per-question metrics and audit references.
type QuestionResult struct {
	QuestionID               string               `json:"question_id"`
	QuestionType             string               `json:"question_type"`
	Question                 string               `json:"question"`
	ExpectedEvidenceTurns    []EvidenceTurnRef    `json:"expected_evidence_turns"`
	ExpectedEvidenceSessions []string             `json:"expected_evidence_sessions"`
	SearchResultsReturned    int                  `json:"search_results_returned"`
	ReturnedTop              []ReturnedRef        `json:"returned_top10"`
	CompleteEvidence         CompleteEvidenceJSON `json:"complete_evidence"`
	Ranking                  evals.RankingScore   `json:"ranking"`
	LatencyMs                float64              `json:"latency_ms"`
}

// Report is the top-level JSON and Markdown report payload.
type Report struct {
	SchemaVersion    int                            `json:"schema_version"`
	Metadata         Metadata                       `json:"metadata"`
	CompleteEvidence locomo.CompleteEvidenceSummary `json:"complete_evidence"`
	Ranking          RankingReport                  `json:"ranking"`
	Latency          locomo.LatencyStats            `json:"latency"`
	Questions        []QuestionResult               `json:"questions"`
}

// MarshalJSON renders the report JSON document with stable indentation.
func MarshalJSON(report *Report) ([]byte, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("longmemeval: encode report json: %w", err)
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
	return writeFile(mdPath, []byte(RenderMarkdown(report)))
}

func writeFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("longmemeval: create report dir %q: %w", dir, err)
		}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("longmemeval: write report %q: %w", path, err)
	}
	return nil
}

// RenderMarkdown renders the human-readable report.
func RenderMarkdown(report *Report) string {
	var b strings.Builder
	meta := report.Metadata
	ds := meta.Dataset
	counts := meta.Counts
	ce := report.CompleteEvidence

	b.WriteString("# OpenLore LongMemEval-S cleaned retrieval-only diagnostic")
	if meta.EngineLabel != "" {
		fmt.Fprintf(&b, " — %s", meta.EngineLabel)
	}
	b.WriteString("\n\n")
	fmt.Fprintf(&b, "> **Caveat:** %s\n\n", Caveat)
	fmt.Fprintf(&b, "> **Mode:** %s\n\n", meta.ModeNote)
	if meta.NoNeighbors {
		b.WriteString("> **Ablation:** no-neighbors — `turn_id` tag omitted at ingest so FTS5 v3 ±1 neighbor expansion is inactive; not a normal configuration.\n\n")
	}

	fmt.Fprintf(&b, "- Generated (UTC): `%s`\n", meta.GeneratedAt)
	if meta.EngineLabel != "" {
		fmt.Fprintf(&b, "- Engine label: `%s`\n", meta.EngineLabel)
	}
	fmt.Fprintf(&b, "- OpenLore version: `%s`\n", meta.OpenLoreVersion)
	fmt.Fprintf(&b, "- Engine commit: `%s`\n", meta.EngineCommit)
	fmt.Fprintf(&b, "- OpenLore binary sha256: `%s`\n", meta.OpenLoreBinarySHA256)
	fmt.Fprintf(&b, "- Harness binary sha256: `%s`\n", meta.HarnessBinarySHA256)
	fmt.Fprintf(&b, "- Dataset: `%s` (%s, %s, %s), file `%s`, license %s\n", ds.Name, ds.Source, ds.URL, ds.Language, ds.File, ds.License)
	fmt.Fprintf(&b, "- Dataset sha256 (loaded file): `%s`, %d bytes\n", ds.SHA256, ds.Bytes)
	fmt.Fprintf(&b, "- Dataset source sha256 (full 500-question file): `%s`\n", ds.SourceSHA256)
	fmt.Fprintf(&b, "- Dataset subset sha256 (30-question file): `%s`\n", ds.SubsetSHA256)
	fmt.Fprintf(&b, "- Model: `%s` (%s)\n", meta.Model.Name, meta.Model.BankMode)
	fmt.Fprintf(&b, "- Retrieval mode: `%s`; bank `top_k=%d`, `memory_search` `limit=%d`\n", meta.RetrievalMode, meta.TopK, meta.Limit)
	if meta.Ablation != "" {
		fmt.Fprintf(&b, "- Ablation: `%s` (turn_id omitted at ingest; not a normal configuration)\n", meta.Ablation)
	}
	fmt.Fprintf(&b, "- Tokenizer: `%s` @ `%s` (%s sha256 `%s`, mode `%s`, special tokens=%t, separator `%s`)\n",
		meta.Tokenizer.Name, meta.Tokenizer.Revision, meta.Tokenizer.File, meta.Tokenizer.SHA256,
		meta.Tokenizer.Mode, meta.Tokenizer.SpecialTokens, meta.Tokenizer.Separator)
	fmt.Fprintf(&b, "- Counts: questions_loaded=%d, questions_selected=%d, question_types=%d, sessions_ingested=%d, turns_ingested=%d, expected_evidence_turns=%d, complete_evidence_questions=%d, ranking_questions_scored=%d\n",
		counts.QuestionsLoaded, counts.QuestionsSelected, counts.QuestionTypes,
		counts.SessionsIngested, counts.TurnsIngested, counts.ExpectedEvidenceTurns,
		counts.CompleteEvidenceQuestions, counts.RankingQuestionsScored)
	fmt.Fprintf(&b, "- Runtime: %.2f s\n", meta.RuntimeSeconds)
	fmt.Fprintf(&b, "- Host: %s/%s\n\n", meta.Host.GOOS, meta.Host.GOARCH)

	b.WriteString("## Fixed subset selection\n\n")
	fmt.Fprintf(&b, "- Rule: %s.\n", meta.Selection.Rule)
	fmt.Fprintf(&b, "- Abstention questions (`_abs`) excluded: %d (the 500-question source has 30 abstention questions with no `has_answer` turns/session evidence).\n", meta.Selection.ExcludedAbstentionCount)
	fmt.Fprintf(&b, "- Question types (in selection order): %s; %d per type.\n", strings.Join(meta.Selection.QuestionTypes, ", "), meta.Selection.PerQuestionType)
	fmt.Fprintf(&b, "- Selected question_ids: `%s`\n\n", strings.Join(meta.Selection.QuestionIDs, "`, `"))

	b.WriteString("## Ingest and retrieval mapping\n\n")
	fmt.Fprintf(&b, "- %s\n", meta.Rules.IngestMapping)
	b.WriteString("- One fresh isolated temp SQLite DB/bank per question, spawned as `openlore mcp --db <tmp> --bank default` with the inherited environment (including `OPENLORE_MODEL_CACHE`); the DB dir is removed after each question.\n")
	fmt.Fprintf(&b, "- One `memory_search` per question with the raw `question` text verbatim and `limit: %d`; returned text is the `content` field of each result in rank order.\n\n", meta.Rules.MaxResults)

	b.WriteString("## Complete-evidence rules\n\n")
	fmt.Fprintf(&b, "- Question set: %s.\n", meta.Rules.QuestionSet)
	fmt.Fprintf(&b, "- Hit: %s.\n", meta.Rules.HitRule)
	fmt.Fprintf(&b, "- Cutoffs: `five` = %s; `short` = %s; `long` = %s.\n", meta.Rules.Cutoffs["five"], meta.Rules.Cutoffs["short"], meta.Rules.Cutoffs["long"])
	b.WriteString("- Token cutoffs join the returned results with newline separators and take the first N tokens of the joined text.\n\n")

	b.WriteString("## Complete evidence — overall\n\n")
	b.WriteString("| Cutoff | Hits | Questions | Percentage |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	writeCutoffRow(&b, "five (first 5 results)", ce.Overall.Five, ce.Overall.Questions)
	writeCutoffRow(&b, "short (first 400 tokens)", ce.Overall.Short, ce.Overall.Questions)
	writeCutoffRow(&b, "long (first 1200 tokens)", ce.Overall.Long, ce.Overall.Questions)
	b.WriteString("\n")

	b.WriteString("## Complete evidence — by question_type\n\n")
	b.WriteString("| question_type | Questions | five | short | long |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, questionType := range QuestionTypes {
		cr, ok := ce.ByCategory[questionType]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "| %s | %d | %s | %s | %s |\n",
			questionType, cr.Questions,
			formatCutoffCell(cr.Five), formatCutoffCell(cr.Short), formatCutoffCell(cr.Long))
	}
	b.WriteString("\n")

	b.WriteString("## Ranking metrics (v1-compatible top-10)\n\n")
	fmt.Fprintf(&b, "_%s._\n\n", report.Ranking.Note)
	b.WriteString("### Overall\n\n")
	b.WriteString("| Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	writeRankingRow(&b, report.Ranking.Overall)
	b.WriteString("\n")
	b.WriteString("### By question_type\n\n")
	b.WriteString("| question_type | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, questionType := range QuestionTypes {
		cr, ok := report.Ranking.ByQuestionType[questionType]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "| %s | %d | %.4f | %.4f | %.4f | %.4f | %.4f |\n",
			questionType, cr.Questions,
			cr.RecallAt1, cr.RecallAt3, cr.RecallAt10, cr.MRR, cr.NDCGAt10)
	}
	b.WriteString("\n")

	b.WriteString("## Latency (`memory_search`)\n\n")
	b.WriteString("| Queries | Mean (ms) | p50 (ms) | p95 (ms) |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| %d | %.3f | %.3f | %.3f |\n\n",
		report.Latency.Queries, report.Latency.MeanMs, report.Latency.P50Ms, report.Latency.P95Ms)

	b.WriteString("## Per-question results\n\n")
	b.WriteString("| question_id | question_type | five | short | long | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | latency_ms |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, q := range report.Questions {
		fmt.Fprintf(&b, "| %s | %s | %t | %t | %t | %.4f | %.4f | %.4f | %.4f | %.4f | %.3f |\n",
			mdCell(q.QuestionID), mdCell(q.QuestionType),
			q.CompleteEvidence.Five, q.CompleteEvidence.Short, q.CompleteEvidence.Long,
			q.Ranking.RecallAt1, q.Ranking.RecallAt3, q.Ranking.RecallAt10, q.Ranking.MRR, q.Ranking.NDCGAt10,
			q.LatencyMs)
	}
	b.WriteString("\n")

	b.WriteString("## Notes\n\n")
	fmt.Fprintf(&b, "- %s\n", Caveat)
	b.WriteString("- This is retrieval-only with no LLM answerer or judge; abstention questions are excluded and never scored or queried; answers are not judged.\n")
	b.WriteString("- Expected evidence turns are every turn with `has_answer == true` in the question; identical text can satisfy multiple evidence turns. Complete-evidence hit: whitespace-normalized returned text must contain every expected evidence turn in full.\n")
	b.WriteString("- Ranking (v1-compatible top-10): expected evidence sessions are `answer_session_ids`; each returned item is mapped to its `session` tag via `memory_read`, deduplicating repeated session identities keeping first, and the first 10 returned identities of the limit-100 response are scored with Recall@1/3/10, MRR and nDCG@10. Returned items without a `session` tag occupy a rank slot but match nothing.\n")
	if meta.LexicalOnly {
		b.WriteString("- Never changes or tunes retrieval behavior: no stemmer, stopword list, fusion or switch changes; no embedding model is loaded or called; each fresh per-question bank has its embedding config cleared with `openlore bank set-embedding --clear` before ingest and search. This is a preliminary lexical-only diagnostic, not the hybrid benchmark.\n")
	} else {
		b.WriteString("- Never changes or tunes retrieval behavior: no stemmer, stopword list, fusion or switch changes; default hybrid `ibm-granite/granite-embedding-97m-multilingual-r2` bank config (fp32 `onnx/model.onnx`).\n")
	}
	b.WriteString("- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent. Runtime covers ingest (with read-back verification), queries and per-question DB setup from the same host.\n")
	b.WriteString("- Dataset, tokenizer, model weights, temp DBs and scratch work dirs are never committed. Dataset provenance, method and comparison table: [internal/bench/longmemeval/README.md](../README.md).\n")
	return b.String()
}

func writeCutoffRow(b *strings.Builder, label string, c locomo.CutoffCount, questions int) {
	fmt.Fprintf(b, "| %s | %d | %d | %.2f%% |\n", label, c.Hits, questions, c.Percent)
}

func formatCutoffCell(c locomo.CutoffCount) string {
	return fmt.Sprintf("%d (%.2f%%)", c.Hits, c.Percent)
}

func writeRankingRow(b *strings.Builder, m locomo.RankingMetrics) {
	fmt.Fprintf(b, "| %d | %.4f | %.4f | %.4f | %.4f | %.4f |\n",
		m.Questions, m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10)
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.ReplaceAll(s, "|", "\\|")
}
