package memoryagentbench

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"openlore/internal/evals"
)

// SchemaVersion is the JSON report schema version.
const SchemaVersion = 1

// System names recorded in report metadata.
const (
	SystemMainHybrid = "main-hybrid"
	SystemLexical    = "lexical-only"
	SystemBroken     = "broken"
)

// ModelMeta records the embedding model identity used by the main hybrid
// system.
type ModelMeta struct {
	Name       string `json:"name"`
	ONNXFile   string `json:"onnx_file,omitempty"`
	Precision  string `json:"precision,omitempty"`
	ONNXSHA256 string `json:"onnx_sha256,omitempty"`
	ONNXBytes  int64  `json:"onnx_bytes,omitempty"`
	Dims       int    `json:"dims,omitempty"`
}

// Metadata is the reproducibility metadata attached to each report.
type Metadata struct {
	GeneratedAt          string    `json:"generated_at"`
	Dataset              string    `json:"dataset"`
	DatasetSource        string    `json:"dataset_source"`
	DatasetRevision      string    `json:"dataset_revision"`
	DatasetLicense       string    `json:"dataset_license"`
	DatasetFiles         []FilePin `json:"dataset_files"`
	MQuAKESource         string    `json:"mquake_source,omitempty"`
	MQuAKECommit         string    `json:"mquake_commit,omitempty"`
	MQuAKEFiles          []FilePin `json:"mquake_files,omitempty"`
	ExtractCommand       string    `json:"extract_command,omitempty"`
	OpenLoreVersion      string    `json:"openlore_version"`
	OpenLoreBinarySHA256 string    `json:"openlore_binary_sha256"`
	BrokenBinarySHA256   string    `json:"broken_binary_sha256,omitempty"`
	Model                ModelMeta `json:"model"`
	TopK                 int       `json:"top_k"`
	Limit                int       `json:"limit"`
	HostGOOS             string    `json:"host_goos"`
	HostGOARCH           string    `json:"host_goarch"`
	GOMAXPROCS           string    `json:"gomaxprocs,omitempty"`
	RuntimeSeconds       float64   `json:"runtime_seconds"`
	CostUSD              float64   `json:"cost_usd"`
	CostNote             string    `json:"cost_note"`
	RetrievalOnly        bool      `json:"retrieval_only"`
	Legend               string    `json:"legend"`
	Notes                []string  `json:"notes,omitempty"`
}

// RankingMetrics holds aggregate retrieval quality metrics.
type RankingMetrics struct {
	Questions  int     `json:"questions"`
	RecallAt1  float64 `json:"recall_at_1"`
	RecallAt3  float64 `json:"recall_at_3"`
	RecallAt5  float64 `json:"recall_at_5"`
	RecallAt10 float64 `json:"recall_at_10"`
	MRR        float64 `json:"mrr"`
	NDCGAt10   float64 `json:"ndcg_at_10"`
}

// LatencyStats summarizes search latency in milliseconds.
type LatencyStats struct {
	Queries int     `json:"queries"`
	MeanMs  float64 `json:"mean_ms"`
	P50Ms   float64 `json:"p50_ms"`
	P95Ms   float64 `json:"p95_ms"`
}

// TokenStats summarizes returned tokens per query using the chars/4 estimate.
type TokenStats struct {
	Queries int     `json:"queries"`
	Mean    float64 `json:"mean"`
	P50     float64 `json:"p50"`
	P95     float64 `json:"p95"`
}

// ResourcesMeta records measured runtime resources for a run.
type ResourcesMeta struct {
	PeakRSSMiB           float64 `json:"peak_rss_mib,omitempty"`
	PeakRSSMethod        string  `json:"peak_rss_method,omitempty"`
	IngestSeconds        float64 `json:"ingest_seconds,omitempty"`
	IngestItemsPerSecond float64 `json:"ingest_items_per_second,omitempty"`
	ReindexSeconds       float64 `json:"reindex_seconds,omitempty"`
	DBBytes              int64   `json:"db_bytes,omitempty"`
	WallSeconds          float64 `json:"wall_seconds"`
}

// QuestionOutcome records one scored question's metrics.
type QuestionOutcome struct {
	QAPairID   string   `json:"qa_pair_id"`
	Question   string   `json:"question,omitempty"`
	Expected   []string `json:"expected,omitempty"`
	Forbidden  []string `json:"forbidden,omitempty"`
	Returned   []string `json:"returned,omitempty"`
	RecallAt5  float64  `json:"recall_at_5"`
	RecallAt10 float64  `json:"recall_at_10"`
	MRR        float64  `json:"mrr"`
	HitAt5     bool     `json:"hit_at_5"`
	HitAt10    bool     `json:"hit_at_10"`
	LeakAt5    bool     `json:"leak_at_5"`
	LeakAt10   bool     `json:"leak_at_10"`
}

// FCTable holds per-(SH/MH x 6k/32k) results for one system and repeat.
type FCTable struct {
	Benchmark            string            `json:"benchmark"`
	QuestionsTotal       int               `json:"questions_total"`
	QuestionsScored      int               `json:"questions_scored"`
	QuestionsMissingEdge int               `json:"questions_missing_edge"`
	GoldMismatch         int               `json:"gold_mismatch_questions"`
	AvgExpectedFacts     float64           `json:"avg_expected_facts"`
	AvgForbiddenFacts    float64           `json:"avg_forbidden_facts"`
	HitAt5               float64           `json:"hit_at_5"`
	HitAt10              float64           `json:"hit_at_10"`
	RecallAt5            float64           `json:"recall_at_5"`
	RecallAt10           float64           `json:"recall_at_10"`
	MRR                  float64           `json:"mrr"`
	LeakAt5              float64           `json:"leak_at_5"`
	LeakAt10             float64           `json:"leak_at_10"`
	ZeroLeakAt10         float64           `json:"zero_leak_at_10"`
	Latency              LatencyStats      `json:"latency"`
	Tokens               TokenStats        `json:"tokens"`
	Resources            ResourcesMeta     `json:"resources"`
	Outcomes             []QuestionOutcome `json:"outcomes,omitempty"`
}

// FCSystemResult holds all tables for one system across repeats.
type FCSystemResult struct {
	System  string     `json:"system"`
	Repeats []FCRepeat `json:"repeats"`
}

// FCRepeat is one full repeat over all four benchmarks for one system.
type FCRepeat struct {
	Repeat    int                `json:"repeat"`
	Tables    map[string]FCTable `json:"tables"`
	Resources ResourcesMeta      `json:"resources"`
	Notes     []string           `json:"notes,omitempty"`
}

// FCReport is the complete FactConsolidation audition report.
type FCReport struct {
	SchemaVersion int              `json:"schema_version"`
	Metadata      Metadata         `json:"metadata"`
	Systems       []FCSystemResult `json:"systems"`
}

// LMEOutcome is one scored LME(S*) question.
type LMEOutcome struct {
	QAPairID   string   `json:"qa_pair_id,omitempty"`
	Row        int      `json:"row"`
	Group      int      `json:"group"`
	Question   string   `json:"question"`
	GoldTurns  []string `json:"gold_turns"`
	Returned   []string `json:"returned"`
	RecallAt5  float64  `json:"recall_at_5"`
	RecallAt10 float64  `json:"recall_at_10"`
	MRR        float64  `json:"mrr"`
}

// LMERepeat is one repeat for one LME(S*) system.
type LMERepeat struct {
	Repeat                   int            `json:"repeat"`
	Ranking                  RankingMetrics `json:"ranking"`
	Latency                  LatencyStats   `json:"latency"`
	Tokens                   TokenStats     `json:"tokens"`
	Resources                ResourcesMeta  `json:"resources"`
	TurnsIngested            int            `json:"turns_ingested"`
	FullDatasetTurns         int            `json:"full_dataset_turns"`
	ProjectedFullIngestS     float64        `json:"projected_full_ingest_seconds"`
	SplitGroupsPerDialogue   int            `json:"split_groups_per_dialogue"`
	SplitSessionsPerDialogue int            `json:"split_sessions_per_dialogue"`
	QuestionsTotal           int            `json:"questions_total"`
	QuestionsScored          int            `json:"questions_scored"`
	QuestionsNoGold          int            `json:"questions_no_gold_turns"`
	QuestionsOutsideSplit    int            `json:"questions_outside_split"`
	Outcomes                 []LMEOutcome   `json:"outcomes,omitempty"`
}

// LMESystemResult holds all repeats for one system.
type LMESystemResult struct {
	System  string      `json:"system"`
	Repeats []LMERepeat `json:"repeats"`
}

// LMEStats holds observed ingest measurement and split documentation.
type LMEStats struct {
	FullDialogues            int    `json:"full_dialogues"`
	FullQuestions            int    `json:"full_questions"`
	FullTurns                int    `json:"full_turns"`
	SplitGroupsPerDialogue   int    `json:"split_groups_per_dialogue"`
	SplitSessionsPerDialogue int    `json:"split_sessions_per_dialogue"`
	SplitRuleNote            string `json:"split_rule_note"`
	ThresholdMinutes         int    `json:"threshold_minutes"`
}

// LMEReport is the complete LME(S*) audition report.
type LMEReport struct {
	SchemaVersion int               `json:"schema_version"`
	Metadata      Metadata          `json:"metadata"`
	LME           LMEStats          `json:"lme"`
	Systems       []LMESystemResult `json:"systems"`
}

func computeLatency(values []float64) LatencyStats {
	stats := LatencyStats{Queries: len(values)}
	if len(values) == 0 {
		return stats
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	stats.MeanMs = sum / float64(len(values))
	stats.P50Ms = evals.PercentileNearestRank(values, 50)
	stats.P95Ms = evals.PercentileNearestRank(values, 95)
	return stats
}

func computeTokens(values []float64) TokenStats {
	stats := TokenStats{Queries: len(values)}
	if len(values) == 0 {
		return stats
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	stats.Mean = sum / float64(len(values))
	stats.P50 = evals.PercentileNearestRank(values, 50)
	stats.P95 = evals.PercentileNearestRank(values, 95)
	return stats
}

func recallAt(expected [][]string, returned [][]string, k int) float64 {
	if len(expected) == 0 {
		return 0
	}
	matched := make([]bool, len(expected))
	limit := len(returned)
	if limit > k {
		limit = k
	}
	for i := 0; i < limit; i++ {
		item := returned[i]
		for j, exp := range expected {
			if matched[j] {
				continue
			}
			if slicesIntersect(exp, item) {
				matched[j] = true
			}
		}
	}
	count := 0
	for _, ok := range matched {
		if ok {
			count++
		}
	}
	return float64(count) / float64(len(expected))
}

func slicesIntersect(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

func containsAny(set map[string]struct{}, identities []string) bool {
	for _, id := range identities {
		if _, ok := set[id]; ok {
			return true
		}
	}
	return false
}

func allExpectedPresent(expected [][]string, returned [][]string, k int) bool {
	if len(expected) == 0 {
		return false
	}
	limit := len(returned)
	if limit > k {
		limit = k
	}
	for _, exp := range expected {
		found := false
		for i := 0; i < limit; i++ {
			if slicesIntersect(exp, returned[i]) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func aggregateRanking(outcomes []QuestionOutcome, k5, k10, mrr []float64) RankingMetrics {
	m := RankingMetrics{Questions: len(outcomes)}
	if len(outcomes) == 0 {
		return m
	}
	var r1, r3, r10, mrrSum, ndcg float64
	for _, o := range outcomes {
		exp := make([][]string, len(o.Expected))
		for i, ref := range o.Expected {
			exp[i] = []string{ref}
		}
		ret := make([][]string, len(o.Returned))
		for i, ref := range o.Returned {
			ret[i] = []string{ref}
		}
		score := evals.ComputeRanking(exp, ret)
		r1 += score.RecallAt1
		r3 += score.RecallAt3
		r10 += score.RecallAt10
		mrrSum += score.MRR
		ndcg += score.NDCGAt10
	}
	n := float64(len(outcomes))
	m.RecallAt1 = r1 / n
	m.RecallAt3 = r3 / n
	m.RecallAt10 = r10 / n
	m.MRR = mrrSum / n
	m.NDCGAt10 = ndcg / n
	if len(k5) > 0 {
		m.RecallAt5 = avg(k5)
	}
	if len(k10) > 0 {
		m.RecallAt10 = avg(k10)
	}
	if len(mrr) > 0 {
		m.MRR = avg(mrr)
	}
	return m
}

func avg(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func fileBytes(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// WriteJSON writes the report as indented JSON.
func WriteJSON(path string, report any) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// RenderFCMarkdown renders the FactConsolidation report tables.
func RenderFCMarkdown(r *FCReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# MemoryAgentBench FactConsolidation audition report\n\n")
	fmt.Fprintf(&b, "- Generated: %s\n", r.Metadata.GeneratedAt)
	fmt.Fprintf(&b, "- Dataset: %s @ %s (SHA-256 pinned in JSON metadata)\n", r.Metadata.DatasetSource, r.Metadata.DatasetRevision)
	fmt.Fprintf(&b, "- OpenLore: %s (binary %s)\n", r.Metadata.OpenLoreVersion, r.Metadata.OpenLoreBinarySHA256)
	fmt.Fprintf(&b, "- Model: %s %s (%s)\n", r.Metadata.Model.Name, r.Metadata.Model.Precision, r.Metadata.Model.ONNXFile)
	fmt.Fprintf(&b, "- Cost: US$%.2f (retrieval-only)\n", r.Metadata.CostUSD)
	fmt.Fprintf(&b, "- Legend: %s\n\n", r.Metadata.Legend)
	for _, sys := range r.Systems {
		fmt.Fprintf(&b, "## System: %s\n\n", sys.System)
		for _, rep := range sys.Repeats {
			fmt.Fprintf(&b, "### Repeat %d\n\n", rep.Repeat)
			fmt.Fprintf(&b, "| benchmark | scored | hit@5 | hit@10 | R@5 | R@10 | MRR | leak@10 | zero-leak@10 | p50 ms | p95 ms | tokens mean |\n")
			fmt.Fprintf(&b, "| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |\n")
			keys := make([]string, 0, len(rep.Tables))
			for k := range rep.Tables {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				t := rep.Tables[k]
				fmt.Fprintf(&b, "| %s | %d/%d | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f | %.1f | %.1f | %.1f |\n",
					t.Benchmark, t.QuestionsScored, t.QuestionsTotal, t.HitAt5, t.HitAt10, t.RecallAt5, t.RecallAt10, t.MRR, t.LeakAt10, t.ZeroLeakAt10, t.Latency.P50Ms, t.Latency.P95Ms, t.Tokens.Mean)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// RenderLMEMarkdown renders the LME(S*) report tables.
func RenderLMEMarkdown(r *LMEReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# MemoryAgentBench LME(S*) audition report\n\n")
	fmt.Fprintf(&b, "- Generated: %s\n", r.Metadata.GeneratedAt)
	fmt.Fprintf(&b, "- Dataset: %s @ %s\n", r.Metadata.DatasetSource, r.Metadata.DatasetRevision)
	fmt.Fprintf(&b, "- OpenLore: %s (binary %s)\n", r.Metadata.OpenLoreVersion, r.Metadata.OpenLoreBinarySHA256)
	fmt.Fprintf(&b, "- Split: first %d question groups + first %d context sessions (distractors) per dialogue (0/0 = full); full dataset: %d dialogues, %d questions, %d turns\n", r.LME.SplitGroupsPerDialogue, r.LME.SplitSessionsPerDialogue, r.LME.FullDialogues, r.LME.FullQuestions, r.LME.FullTurns)
	fmt.Fprintf(&b, "- Cost: US$%.2f (retrieval-only)\n", r.Metadata.CostUSD)
	fmt.Fprintf(&b, "- Legend: %s\n\n", r.Metadata.Legend)
	for _, sys := range r.Systems {
		fmt.Fprintf(&b, "## System: %s\n\n", sys.System)
		for _, rep := range sys.Repeats {
			fmt.Fprintf(&b, "- repeat %d: R@5 %.3f | R@10 %.3f | MRR %.3f | n=%d/%d (no-gold %d, outside-split %d) | turns=%d | ingest %.3f t/s | p50 %.1f ms | p95 %.1f ms\n",
				rep.Repeat, rep.Ranking.RecallAt5, rep.Ranking.RecallAt10, rep.Ranking.MRR, rep.QuestionsScored, rep.QuestionsTotal,
				rep.QuestionsNoGold, rep.QuestionsOutsideSplit, rep.TurnsIngested,
				rep.Resources.IngestItemsPerSecond, rep.Latency.P50Ms, rep.Latency.P95Ms)
		}
		b.WriteString("\n")
	}
	return b.String()
}
