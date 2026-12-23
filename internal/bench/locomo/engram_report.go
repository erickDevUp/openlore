package locomo

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// EngramSchemaVersion is the JSON report schema version for the Engram report.
const EngramSchemaVersion = 2

// EngramAdapterMeta records the Engram adapter mechanism, mapping and search
// configuration so the report is reproducible and interpretable.
type EngramAdapterMeta struct {
	Mode                       string            `json:"mode"`
	ServerCommand              string            `json:"server_command"`
	Environment                map[string]string `json:"environment"`
	IsolatedDataDir            string            `json:"isolated_data_dir"`
	LiveDataTouched            bool              `json:"live_data_touched"`
	SessionCreation            string            `json:"session_creation"`
	IngestRequest              string            `json:"ingest_request"`
	SearchRequest              string            `json:"search_request"`
	ObservationType            string            `json:"observation_type"`
	ObservationMapping         map[string]string `json:"observation_mapping"`
	ContentVerification        string            `json:"content_verification"`
	VerifiedObservations       int               `json:"verified_observations"`
	BoundaryTrimmedTurns       int               `json:"boundary_trimmed_turns"`
	RequestedLimit             int               `json:"requested_limit"`
	EffectiveMaxResults        int               `json:"effective_max_results"`
	ObservedMaxResultsReturned int               `json:"observed_max_results_returned"`
	EffectiveLimitNote         string            `json:"effective_limit_note"`
	MatchMode                  string            `json:"match_mode"`
	EmbeddingPath              string            `json:"embedding_path"`
}

// EngramMetadata is the reproducibility metadata of an Engram report.
type EngramMetadata struct {
	GeneratedAt        string            `json:"generated_at"`
	Dataset            DatasetMeta       `json:"dataset"`
	Harness            string            `json:"harness"`
	EngramVersion      string            `json:"engram_version"`
	EngramBinarySHA256 string            `json:"engram_binary_sha256"`
	Adapter            EngramAdapterMeta `json:"adapter"`
	Tokenizer          TokenizerMeta     `json:"tokenizer"`
	Counts             V2Counts          `json:"counts"`
	Rules              V2Rules           `json:"rules"`
	RuntimeSeconds     float64           `json:"runtime_seconds"`
	Host               HostMeta          `json:"host"`
}

// EngramCompleteEvidenceSummary is overall, per-category and per-conversation
// complete-evidence metrics.
type EngramCompleteEvidenceSummary struct {
	Overall        CompleteEvidenceMetrics             `json:"overall"`
	ByCategory     map[string]CompleteEvidenceCategory `json:"by_category"`
	ByConversation map[string]CompleteEvidenceMetrics  `json:"by_conversation"`
}

// ReferenceCutoffs holds the three cutoff hit counts of a reference row.
type ReferenceCutoffs struct {
	Five  int `json:"five"`
	Short int `json:"short"`
	Long  int `json:"long"`
}

// OpenLoreV2Reference records the committed OpenLore v2 reference figures used
// in the comparison tables.
type OpenLoreV2Reference struct {
	Report     string                      `json:"report"`
	SHA256     string                      `json:"sha256"`
	Questions  int                         `json:"questions"`
	Overall    ReferenceCutoffs            `json:"overall"`
	ByCategory map[string]ReferenceCutoffs `json:"by_category"`
}

// EngramReport is the top-level JSON and Markdown Engram report payload.
type EngramReport struct {
	SchemaVersion       int                           `json:"schema_version"`
	Metadata            EngramMetadata                `json:"metadata"`
	CompleteEvidence    EngramCompleteEvidenceSummary `json:"complete_evidence"`
	Ranking             V2RankingReport               `json:"ranking"`
	Latency             LatencyStats                  `json:"latency"`
	ExcludedQuestions   []ExcludedQuestion            `json:"excluded_questions"`
	UnresolvedEvidence  []UnresolvedEvidence          `json:"unresolved_evidence"`
	OpenLoreV2Reference OpenLoreV2Reference           `json:"openlore_v2_reference"`
	ExternalSnapshot    ExternalSnapshot              `json:"external_snapshot"`
}

// MarshalJSONEngram renders the Engram report JSON with stable indentation.
func MarshalJSONEngram(report *EngramReport) ([]byte, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("locomo engram: encode report json: %w", err)
	}
	return append(data, '\n'), nil
}

// WriteReportsEngram writes the Engram JSON and Markdown report files.
func WriteReportsEngram(report *EngramReport, jsonPath, mdPath string) error {
	data, err := MarshalJSONEngram(report)
	if err != nil {
		return err
	}
	if err := writeFile(jsonPath, data); err != nil {
		return err
	}
	return writeFile(mdPath, []byte(RenderMarkdownEngram(report)))
}

// openLoreV2Reference returns the committed v2 overall and per-category
// complete-evidence figures (verified against locomo-retrieval-v2.json).
func openLoreV2Reference() OpenLoreV2Reference {
	return OpenLoreV2Reference{
		Report:    "internal/bench/locomo/reports/locomo-retrieval-v2.json",
		SHA256:    "6a9409c4a91a87562ab7f42c88f1e0c34edb1a7663d94a1bd8609e4f67b4eac3",
		Questions: 1531,
		Overall:   ReferenceCutoffs{Five: 457, Short: 662, Long: 877},
		ByCategory: map[string]ReferenceCutoffs{
			"1": {Five: 4, Short: 15, Long: 37},
			"2": {Five: 121, Short: 173, Long: 218},
			"3": {Five: 8, Short: 11, Long: 20},
			"4": {Five: 324, Short: 463, Long: 602},
		},
	}
}

// engramExternalComparisonSnapshot returns the verified 2026-12-12 external
// snapshot rows used by v2 with current presentation labels, omitting the
// AgentMemory hybrid row from presentation tables by owner request.
func engramExternalComparisonSnapshot() ExternalSnapshot {
	systems := []ExternalSystem{
		externalSystem("mem0", "Mem0", 822, 914, 1081),
		externalSystem("langgraph", "LangGraph InMemoryStore", 671, 833, 1055),
		externalSystem("supermemory", "Supermemory", 680, 850, 1035),
		externalSystem("hindsight", "Hindsight", 350, 555, 952),
		externalSystem("sqlite", "SQLite FTS5 (keyword baseline)", 655, 768, 939),
	}
	return ExternalSnapshot{
		Label:             "external published snapshot, not re-run by this harness (AgentMemory hybrid row omitted from presentation tables by owner request; committed v2 report retains the full original snapshot including it)",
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
				externalSystem("mem0", "Mem0", 543, 601, 682),
				externalSystem("langgraph", "LangGraph InMemoryStore", 434, 544, 667),
				externalSystem("supermemory", "Supermemory", 437, 549, 644),
				externalSystem("hindsight", "Hindsight", 244, 369, 608),
				externalSystem("sqlite", "SQLite FTS5 (keyword baseline)", 448, 529, 625),
			},
			"temporal": {
				externalSystem("mem0", "Mem0", 221, 234, 262),
				externalSystem("langgraph", "LangGraph InMemoryStore", 189, 211, 253),
				externalSystem("supermemory", "Supermemory", 193, 217, 256),
				externalSystem("hindsight", "Hindsight", 86, 149, 246),
				externalSystem("sqlite", "SQLite FTS5 (keyword baseline)", 182, 201, 232),
			},
			"multi-hop": {
				externalSystem("mem0", "Mem0", 37, 56, 97),
				externalSystem("langgraph", "LangGraph InMemoryStore", 29, 51, 93),
				externalSystem("supermemory", "Supermemory", 29, 54, 94),
				externalSystem("hindsight", "Hindsight", 8, 19, 67),
				externalSystem("sqlite", "SQLite FTS5 (keyword baseline)", 14, 22, 57),
			},
			"open-domain": {
				externalSystem("mem0", "Mem0", 21, 23, 40),
				externalSystem("langgraph", "LangGraph InMemoryStore", 19, 27, 42),
				externalSystem("supermemory", "Supermemory", 21, 30, 41),
				externalSystem("hindsight", "Hindsight", 12, 18, 31),
				externalSystem("sqlite", "SQLite FTS5 (keyword baseline)", 11, 16, 25),
			},
		},
	}
}

// RenderMarkdownEngram renders the human-readable Engram report.
func RenderMarkdownEngram(report *EngramReport) string {
	var b strings.Builder
	meta := report.Metadata
	ds := meta.Dataset
	counts := meta.Counts
	ad := meta.Adapter
	ce := report.CompleteEvidence

	b.WriteString("# Engram LoCoMo retrieval-only benchmark — v2 (complete-evidence rules)\n\n")
	fmt.Fprintf(&b, "- Generated (UTC): `%s`\n", meta.GeneratedAt)
	fmt.Fprintf(&b, "- Harness: `%s`\n", meta.Harness)
	fmt.Fprintf(&b, "- External system: Engram `%s` (binary sha256 `%s`)\n", meta.EngramVersion, meta.EngramBinarySHA256)
	fmt.Fprintf(&b, "- Adapter mode: %s; server command `%s`\n", ad.Mode, ad.ServerCommand)
	fmt.Fprintf(&b, "- Environment: `ENGRAM_DATA_DIR=%s`, `ENGRAM_NO_UPDATE_CHECK=%s`\n", ad.Environment["ENGRAM_DATA_DIR"], ad.Environment["ENGRAM_NO_UPDATE_CHECK"])
	fmt.Fprintf(&b, "- Isolated data dir: %s (live/default DB touched=%t)\n", ad.IsolatedDataDir, ad.LiveDataTouched)
	fmt.Fprintf(&b, "- Observation mapping: title=`%s`, content=`%s`, type=`%s`, project=`%s`, session=`%s`\n",
		ad.ObservationMapping["title"], ad.ObservationMapping["content"], ad.ObservationType, ad.ObservationMapping["project"], ad.ObservationMapping["session"])
	fmt.Fprintf(&b, "- Ingest request: `%s`\n", ad.IngestRequest)
	fmt.Fprintf(&b, "- Content verification: %s\n", ad.ContentVerification)
	fmt.Fprintf(&b, "- Search request: `%s`\n", ad.SearchRequest)
	fmt.Fprintf(&b, "- Search limit: requested `%d`, Engram effective max `%d`, observed max returned `%d` (%s)\n", ad.RequestedLimit, ad.EffectiveMaxResults, ad.ObservedMaxResultsReturned, ad.EffectiveLimitNote)
	fmt.Fprintf(&b, "- Search match mode: %s\n", ad.MatchMode)
	fmt.Fprintf(&b, "- Embedding/semantic path: %s\n", ad.EmbeddingPath)
	fmt.Fprintf(&b, "- Dataset: `%s` (%s @ `%s`) sha256 `%s`, %d bytes\n", ds.Name, ds.Source, ds.Commit, ds.SHA256, ds.Bytes)
	fmt.Fprintf(&b, "- Dataset URL: %s\n", ds.URL)
	fmt.Fprintf(&b, "- Tokenizer: `%s` @ `%s` (%s sha256 `%s`, mode `%s`, special tokens=%t, separator `%s`)\n",
		meta.Tokenizer.Name, meta.Tokenizer.Revision, meta.Tokenizer.File, meta.Tokenizer.SHA256,
		meta.Tokenizer.Mode, meta.Tokenizer.SpecialTokens, meta.Tokenizer.Separator)
	fmt.Fprintf(&b, "- Excluded categories: %s\n", formatIntList([]int{CategoryAdversarial}))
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
	fmt.Fprintf(&b, "- Cutoffs: `five` = %s; `short` = %s; `long` = %s; one Engram search per question with `limit: %d` requested; returned text is the `content` field of each result in rank order (up to %d results returned by Engram %s's hard cap).\n",
		meta.Rules.Cutoffs["five"], meta.Rules.Cutoffs["short"], meta.Rules.Cutoffs["long"], meta.Rules.MaxResults, ad.EffectiveMaxResults, meta.EngramVersion)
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

	b.WriteString("## Complete evidence — by conversation\n\n")
	b.WriteString("| Sample | Questions | five | short | long |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	convSamples := make([]string, 0, len(ce.ByConversation))
	for sample := range ce.ByConversation {
		convSamples = append(convSamples, sample)
	}
	sort.Strings(convSamples)
	for _, sample := range convSamples {
		row := ce.ByConversation[sample]
		fmt.Fprintf(&b, "| %s | %d | %s | %s | %s |\n",
			mdCell(sample), row.Questions,
			formatCutoffCell(row.Five), formatCutoffCell(row.Short), formatCutoffCell(row.Long))
	}
	b.WriteString("\n")

	snap := report.ExternalSnapshot
	ref := report.OpenLoreV2Reference
	b.WriteString("## Comparison with OpenLore v2 and external published snapshot\n\n")
	fmt.Fprintf(&b, "OpenLore v2 row is from the committed [v2 report](locomo-retrieval-v2.json) (`%s`, sha256 `%s`) on the same %d questions. External rows are the **published %s snapshot** from the [AgentMemory LoCoMo article](%s) and [run record](%s) (revision `%s`, run record sha256 `%s`); they are **external figures, not re-run by this harness**. Presentation tables omit the AgentMemory hybrid row by owner request; the committed v2 report retains the full original snapshot including it. Cutoffs are the same: first 1200 tokens, first 400 tokens, first 5 results, out of %d questions.\n\n",
		ref.Report, ref.SHA256, ref.Questions, snap.SnapshotDate, snap.ArticleURL, snap.RunRecordURL, snap.RunRecordRevision, snap.RunRecordSHA256, snap.Questions)
	b.WriteString("| System | Source | 1,200 tokens | 400 tokens | 5 results |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| Engram (this report) | this report (Engram adapter; limit 100 requested, max %d served) | %s | %s | %s |\n",
		ad.EffectiveMaxResults,
		formatExternalCell(ce.Overall.Long.Hits, ce.Overall.Questions),
		formatExternalCell(ce.Overall.Short.Hits, ce.Overall.Questions),
		formatExternalCell(ce.Overall.Five.Hits, ce.Overall.Questions))
	fmt.Fprintf(&b, "| OpenLore (v2 committed report) | committed v2 report | %s | %s | %s |\n",
		formatExternalCell(ref.Overall.Long, ref.Questions),
		formatExternalCell(ref.Overall.Short, ref.Questions),
		formatExternalCell(ref.Overall.Five, ref.Questions))
	for _, sys := range snap.Systems {
		fmt.Fprintf(&b, "| %s | external published snapshot | %s | %s | %s |\n",
			mdCell(sys.Name),
			formatExternalCell(sys.Long, snap.Questions),
			formatExternalCell(sys.Short, snap.Questions),
			formatExternalCell(sys.Five, snap.Questions))
	}
	b.WriteString("\n")

	b.WriteString("### Comparison by category\n\n")
	b.WriteString("| Category | System | 1,200 tokens | 400 tokens | 5 results |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, category := range ScoredCategories {
		key := fmt.Sprintf("%d", category)
		name := CategoryName(category)
		cr, ok := ce.ByCategory[key]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "| %s | Engram (this report) | %s | %s | %s |\n",
			mdCell(name),
			formatExternalCell(cr.Long.Hits, cr.Questions),
			formatExternalCell(cr.Short.Hits, cr.Questions),
			formatExternalCell(cr.Five.Hits, cr.Questions))
		if catRef, ok := ref.ByCategory[key]; ok {
			fmt.Fprintf(&b, "| %s | OpenLore (v2 committed report) | %s | %s | %s |\n",
				mdCell(name),
				formatExternalCell(catRef.Long, cr.Questions),
				formatExternalCell(catRef.Short, cr.Questions),
				formatExternalCell(catRef.Five, cr.Questions))
		}
		for _, sys := range snap.ByCategory[name] {
			fmt.Fprintf(&b, "| %s | %s (external published snapshot) | %s | %s | %s |\n",
				mdCell(name), mdCell(sys.Name),
				formatExternalCell(sys.Long, cr.Questions),
				formatExternalCell(sys.Short, cr.Questions),
				formatExternalCell(sys.Five, cr.Questions))
		}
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

	b.WriteString("## Latency (Engram search HTTP GET)\n\n")
	b.WriteString("| Queries | Mean (ms) | p50 (ms) | p95 (ms) |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| %d | %.3f | %.3f | %.3f |\n\n",
		report.Latency.Queries, report.Latency.MeanMs, report.Latency.P50Ms, report.Latency.P95Ms)

	b.WriteString("### Ranking by conversation\n\n")
	b.WriteString("| Sample | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	rankSamples := make([]string, 0, len(report.Ranking.ByConversation))
	for sample := range report.Ranking.ByConversation {
		rankSamples = append(rankSamples, sample)
	}
	sort.Strings(rankSamples)
	for _, sample := range rankSamples {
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

	b.WriteString("## Caveats\n\n")
	b.WriteString("- Engram is an agent-memory store, not a raw turn bank; our adapter maps `title` = `dia_id`, `content` = turn text (text-only; `blip_caption` and `img_url` ignored), `type` = `manual`, project = conversation `sample_id`, one Engram session per conversation. That mapping is our adapter choice and may affect results.\n")
	fmt.Fprintf(&b, "- Engram %s trims leading/trailing whitespace from observation content on save (%d/%d turns had boundary whitespace; all other bytes and internal whitespace were preserved with no truncation, verified by read-back). The complete-evidence hit rule whitespace-normalizes, so boundary trimming does not change hit evaluation.\n", meta.EngramVersion, ad.BoundaryTrimmedTurns, counts.TurnsIngested)
	b.WriteString("- Single run; 10 conversations; retrieval-only (no LLM answerer or judge), so this is not LoCoMo QA F1 or vendor \"J\". Category 5 (adversarial) is excluded from scoring and never queried.\n")
	b.WriteString("- Complete-evidence hit: whitespace-normalized returned text must contain every cited evidence turn in full; identical text can satisfy multiple citations.\n")
	b.WriteString("- Strict raw evidence matching: tokens are split on ';' and whitespace and compared verbatim to ingested `dia_id`s, with no zero-pad canonicalization (so `D30:05` is unresolved). Any unresolved token excludes the question from the 1,531-question set; 4 empty-evidence questions are also excluded (9 exclusions listed above).\n")
	b.WriteString("- Ranking metrics keep the v1 definition (Recall@k, MRR, nDCG@10 over top 10) on the v1-compatible 1,536-question set using canonical resolution; returned items map to turns only when the returned `title` equals an ingested `dia_id` (never by content). The 5 unresolved-evidence questions are still queried for ranking; the 4 empty-evidence questions are never queried.\n")
	fmt.Fprintf(&b, "- Effective Engram search limit: %s. The returned text (and ranking) can contain at most %d results, so the `short`/`long` token cutoffs are computed over at most %d results; the request still uses `limit: %d` with no tuning.\n",
		ad.EffectiveLimitNote, ad.EffectiveMaxResults, ad.EffectiveMaxResults, ad.RequestedLimit)
	fmt.Fprintf(&b, "- Search behaviour: %s; %s.\n", ad.MatchMode, ad.EmbeddingPath)
	b.WriteString("- Engram v3.9.0's default `match_mode` (omitted) is relevance-ranked: the first half of the result window is reserved for memories matching the full query, and the remainder are ordered by relevance (OR); a query sharing no words with any memory still returns nothing. No `match_mode` or `limit` tuning is applied.\n")
	b.WriteString("- Each Engram invocation used an isolated temporary `ENGRAM_DATA_DIR` under `--work-dir` (never the live/default Engram data directory or running processes), with `ENGRAM_NO_UPDATE_CHECK=1` and no cloud/network sync. The isolated data directory is removed after the run; the dataset (CC BY-NC) and tokenizer asset are never committed.\n")
	b.WriteString("- Latency is Engram search HTTP GET wall time in milliseconds, nearest-rank p50/p95; host and load dependent.\n")
	b.WriteString("- External comparison figures are the published 2026-12-12 snapshot (not re-run here); the committed v2 report retains the full original snapshot including the AgentMemory hybrid row, which is omitted from presentation tables here by owner request.\n")
	b.WriteString("- Dataset provenance, metric definitions, comparison article and caveats: [internal/bench/locomo/README.md](../README.md).\n")
	return b.String()
}
