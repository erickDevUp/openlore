package evals

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"openlore/internal/modelregistry"
)

const (
	formatJSON = "json"
	formatMD   = "md"
)

// ModelInfo describes the embedding model metadata recorded in the report.
type ModelInfo struct {
	Name string `json:"name"`
	Dim  int    `json:"dim"`
	File string `json:"file"`
}

// DatasetFileInfo identifies one dataset file in a multi-file run.
type DatasetFileInfo struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Cases  int    `json:"cases"`
}

// DatasetInfo describes the evaluated dataset file(s) and their composition.
type DatasetInfo struct {
	Path           string            `json:"path"`
	SHA256         string            `json:"sha256"`
	Cases          int               `json:"cases"`
	ByOrigin       map[string]int    `json:"by_origin"`
	ByLanguage     map[string]int    `json:"by_language"`
	ByCategory     map[string]int    `json:"by_category"`
	CrossLingual   int               `json:"cross_lingual"`
	OutOfCorpus    int               `json:"out_of_corpus"`
	Files          []DatasetFileInfo `json:"files,omitempty"`
	BySet          map[string]int    `json:"by_set,omitempty"`
	ByDifficulty   map[string]int    `json:"by_difficulty,omitempty"`
	AsOfCases      int               `json:"as_of_cases,omitempty"`
	ExpectEmpty    int               `json:"expect_empty,omitempty"`
	ExpectedFail   int               `json:"expected_fail,omitempty"`
	LineageCases   int               `json:"lineage_cases,omitempty"`
	Name           string            `json:"name,omitempty"`
	Version        string            `json:"version,omitempty"`
	Suite          string            `json:"suite,omitempty"`
	ManifestPath   string            `json:"manifest_path,omitempty"`
	ManifestSHA256 string            `json:"manifest_sha256,omitempty"`
}

// IngestMetrics measures seeding throughput across the evaluated systems.
type IngestMetrics struct {
	Items          int     `json:"items"`
	Seconds        float64 `json:"seconds"`
	ItemsPerSecond float64 `json:"items_per_second"`
}

// DeterminismReport compares quality/gate metrics across repeated runs.
type DeterminismReport struct {
	Repeats      int      `json:"repeats"`
	Identical    bool     `json:"identical"`
	MetricSHA256 []string `json:"metrics_sha256,omitempty"`
	Diffs        []string `json:"diffs,omitempty"`
}

// RetrievalConfig is the bank retrieval config shared by systems B and C.
type RetrievalConfig struct {
	TopK          int `json:"top_k"`
	ContextTokens int `json:"context_tokens"`
}

// ReportMetadata is the reproducibility metadata attached to each report.
type ReportMetadata struct {
	GeneratedAt    string               `json:"generated_at"`
	OpenLoreCommit string               `json:"openlore_commit"`
	OpenLoreDirty  bool                 `json:"openlore_dirty"`
	RunID          string               `json:"run_id,omitempty"`
	Model          ModelInfo            `json:"model"`
	Dataset        DatasetInfo          `json:"dataset"`
	QueryMode      string               `json:"query_mode,omitempty"`
	QueriesJSON    *QueriesJSONMetadata `json:"queries_json,omitempty"`
	Systems        []string             `json:"systems"`
	Retrieval      RetrievalConfig      `json:"retrieval"`
	RuntimeSeconds float64              `json:"runtime_seconds"`
	Ingest         IngestMetrics        `json:"ingest"`
	PeakRSSBytes   int64                `json:"peak_rss_bytes"`
	PeakRSSMiB     float64              `json:"peak_rss_mib"`
	CostUSD        float64              `json:"cost_usd"`
	Determinism    *DeterminismReport   `json:"determinism,omitempty"`
}

// Report is the top-level JSON report payload.
type Report struct {
	SchemaVersion int                     `json:"schema_version"`
	Metadata      ReportMetadata          `json:"metadata"`
	Systems       map[string]SystemReport `json:"systems"`
}

func buildDatasetInfo(paths []string, fileCounts []int, cases []Case, manifest *DatasetManifest, manifestPath, manifestSHA string) (DatasetInfo, error) {
	hash := sha256.New()
	collectFiles := len(paths) > 1 || manifest != nil
	var files []DatasetFileInfo
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return DatasetInfo{}, fmt.Errorf("evals: open dataset for sha256: %w", err)
		}
		fileHash := sha256.New()
		_, copyErr := io.Copy(io.MultiWriter(hash, fileHash), f)
		f.Close()
		if copyErr != nil {
			return DatasetInfo{}, fmt.Errorf("evals: hash dataset: %w", copyErr)
		}
		if collectFiles {
			files = append(files, DatasetFileInfo{
				Path:   filepath.ToSlash(path),
				SHA256: hex.EncodeToString(fileHash.Sum(nil)),
			})
		}
	}
	info := DatasetInfo{
		Path:       filepath.ToSlash(strings.Join(paths, ",")),
		SHA256:     hex.EncodeToString(hash.Sum(nil)),
		Cases:      len(cases),
		ByOrigin:   make(map[string]int),
		ByLanguage: make(map[string]int),
		ByCategory: make(map[string]int),
	}
	if collectFiles {
		if len(fileCounts) != len(paths) {
			return DatasetInfo{}, errors.New("evals: internal dataset file counts mismatch")
		}
		for i := range files {
			files[i].Cases = fileCounts[i]
		}
		if manifest != nil {
			if len(manifest.Files) != len(paths) {
				return DatasetInfo{}, fmt.Errorf("evals: manifest lists %d files but %d were evaluated", len(manifest.Files), len(paths))
			}
			for i, mf := range manifest.Files {
				if mf.Cases > 0 && mf.Cases != fileCounts[i] {
					return DatasetInfo{}, fmt.Errorf("evals: manifest file %q declares %d cases, found %d", mf.Path, mf.Cases, fileCounts[i])
				}
				if want := strings.TrimSpace(mf.SHA256); want != "" && !strings.EqualFold(want, files[i].SHA256) {
					return DatasetInfo{}, fmt.Errorf("evals: manifest file %q sha256 mismatch: got %s, want %s", mf.Path, files[i].SHA256, want)
				}
			}
			info.Name = manifest.Dataset
			info.Version = manifest.Version
			info.Suite = manifest.Suite()
			info.ManifestPath = filepath.ToSlash(manifestPath)
			info.ManifestSHA256 = manifestSHA
		}
		info.Files = files
	}
	for _, c := range cases {
		info.ByOrigin[c.OriginValue()]++
		info.ByLanguage[c.Lang]++
		info.ByCategory[c.Category]++
		if c.IsCrossLingual() {
			info.CrossLingual++
		}
		if c.OutOfCorpus {
			info.OutOfCorpus++
		}
		if c.Set != "" {
			if info.BySet == nil {
				info.BySet = make(map[string]int)
			}
			info.BySet[c.Set]++
		}
		if c.Difficulty != "" {
			if info.ByDifficulty == nil {
				info.ByDifficulty = make(map[string]int)
			}
			info.ByDifficulty[c.Difficulty]++
		}
		if c.AsOf != "" {
			info.AsOfCases++
		}
		if c.ExpectEmpty {
			info.ExpectEmpty++
		}
		if c.ExpectedFail {
			info.ExpectedFail++
		}
		if c.ChainRef != "" {
			info.LineageCases++
		}
	}
	return info, nil
}

func gitMetadata(dir string) (string, bool) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	commitOut, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return "unknown", false
	}
	commit := strings.TrimSpace(string(commitOut))
	statusOut, err := exec.Command("git", "-C", dir, "status", "--porcelain", "--untracked-files=no").Output()
	if err != nil {
		return commit, false
	}
	return commit, strings.TrimSpace(string(statusOut)) != ""
}

// MarshalJSON renders the report JSON document with stable indentation.
func MarshalJSON(report *Report) ([]byte, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("evals: encode report json: %w", err)
	}
	return append(data, '\n'), nil
}

// RenderMarkdown renders the human-readable B vs C report.
func RenderMarkdown(report *Report) string {
	var b strings.Builder
	meta := report.Metadata
	v3 := isV3Report(report)
	v2 := isV2Report(report)
	switch {
	case v3:
		b.WriteString("# OpenLore evals@v3 — retrieval, temporal, updates, isolation & efficiency\n\n")
	case v2:
		b.WriteString("# OpenLore evals v2 — temporal, lineage & isolation\n\n")
	default:
		b.WriteString("# OpenLore V1 evals — retrieval-only\n\n")
	}
	fmt.Fprintf(&b, "- Generated (UTC): `%s`\n", meta.GeneratedAt)
	if meta.RunID != "" {
		fmt.Fprintf(&b, "- Run ID: `%s`\n", meta.RunID)
	}
	fmt.Fprintf(&b, "- OpenLore commit: `%s` (dirty: %t)\n", meta.OpenLoreCommit, meta.OpenLoreDirty)
	if meta.Model.File != "" {
		fmt.Fprintf(&b, "- Model: `%s` (dim %d, file `%s`)\n", meta.Model.Name, meta.Model.Dim, meta.Model.File)
	} else {
		fmt.Fprintf(&b, "- Model: `%s` (dim %d, file: n/a)\n", meta.Model.Name, meta.Model.Dim)
	}
	ds := meta.Dataset
	if ds.Suite != "" {
		fmt.Fprintf(&b, "- Dataset: `%s`", ds.Suite)
	} else {
		b.WriteString("- Dataset:")
	}
	fmt.Fprintf(&b, " `%s` sha256 `%s` — %d cases (origin: %s; language: %s; category: %s; cross-lingual: %d; out-of-corpus: %d)",
		ds.Path, ds.SHA256, ds.Cases,
		formatCountMap(ds.ByOrigin),
		formatCountMap(ds.ByLanguage),
		formatCategoryCounts(ds.ByCategory),
		ds.CrossLingual, ds.OutOfCorpus)
	if ds.ExpectEmpty != 0 || ds.AsOfCases != 0 || ds.ExpectedFail != 0 || ds.LineageCases != 0 || len(ds.BySet) > 0 || len(ds.ByDifficulty) > 0 {
		fmt.Fprintf(&b, "; expect-empty=%d; as-of=%d; expected-fail=%d; lineage=%d", ds.ExpectEmpty, ds.AsOfCases, ds.ExpectedFail, ds.LineageCases)
		if len(ds.BySet) > 0 {
			fmt.Fprintf(&b, "; set=%s", formatSetCounts(ds.BySet))
		}
		if len(ds.ByDifficulty) > 0 {
			fmt.Fprintf(&b, "; difficulty=%s", formatCountMap(ds.ByDifficulty))
		}
	}
	b.WriteString("\n")
	if ds.ManifestPath != "" {
		fmt.Fprintf(&b, "- Dataset manifest: `%s` sha256 `%s`\n", ds.ManifestPath, ds.ManifestSHA256)
	}
	for _, f := range ds.Files {
		fmt.Fprintf(&b, "  - file `%s` sha256 `%s` — %d cases\n", f.Path, f.SHA256, f.Cases)
	}
	if meta.QueryMode != "" || meta.QueriesJSON != nil {
		mode := meta.QueryMode
		if mode == "" {
			mode = "custom"
		}
		path, sha, model := "n/a", "n/a", "n/a"
		if meta.QueriesJSON != nil {
			if meta.QueriesJSON.Path != "" {
				path = meta.QueriesJSON.Path
			}
			if meta.QueriesJSON.SHA256 != "" {
				sha = meta.QueriesJSON.SHA256
			}
			if meta.QueriesJSON.Model != "" {
				model = "`" + meta.QueriesJSON.Model + "`"
			}
		}
		fmt.Fprintf(&b, "- Queries: **frozen JSON override** (`query_mode=%s`, path `%s`, sha256 `%s`, generator model %s) — **evaluated queries are NOT the dataset queries**\n", mode, path, sha, model)
	}
	modelLabel := shortModelName(meta.Model.Name)
	fmt.Fprintf(&b, "- Systems: %s\n", formatSystems(meta.Systems, modelLabel))
	fmt.Fprintf(&b, "- Retrieval config (B/C main banks): top_k=%d, context_tokens=%d (identical for B and C; only C configures embeddings)\n",
		meta.Retrieval.TopK, meta.Retrieval.ContextTokens)
	fmt.Fprintf(&b, "- Runtime: %.2f s\n", meta.RuntimeSeconds)
	fmt.Fprintf(&b, "- Ingest: %d items in %.3f s (%.2f items/s)\n", meta.Ingest.Items, meta.Ingest.Seconds, meta.Ingest.ItemsPerSecond)
	fmt.Fprintf(&b, "- Peak RSS: %.1f MiB (%d bytes)\n", meta.PeakRSSMiB, meta.PeakRSSBytes)
	fmt.Fprintf(&b, "- Cost: US$%.2f (retrieval-only; no LLM/judge calls)\n", meta.CostUSD)
	if meta.Determinism != nil {
		fmt.Fprintf(&b, "- Determinism: %d repeats, quality/gate metrics identical: %t\n", meta.Determinism.Repeats, meta.Determinism.Identical)
	}
	b.WriteString("\n")

	b.WriteString("## Overall\n\n")
	b.WriteString("| System | Cases | Ranking cases | Out-of-corpus | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50 (ms) | Latency p95 (ms) | Context tokens mean | Context tokens p50 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	leakParts := make([]string, 0, len(meta.Systems))
	for _, sys := range meta.Systems {
		sr, ok := report.Systems[sys]
		if !ok {
			continue
		}
		m := sr.Overall
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %.3f | %.3f | %.3f | %.3f | %.3f | %d | %.3f | %.3f | %.1f | %.1f |\n",
			sys, m.Cases, m.RankingCases, m.OutOfCorpusCases,
			m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10, m.Leaks,
			m.LatencyMsP50, m.LatencyMsP95, m.ContextTokensMean, m.ContextTokensP50)
		leakParts = append(leakParts, fmt.Sprintf("%s=%d", sys, m.Leaks))
	}
	fmt.Fprintf(&b, "\nIsolation leaks (must be 0): %s.\n\n", strings.Join(leakParts, ", "))

	b.WriteString("## Speed, tokens & cost\n\n")
	b.WriteString("| System | Latency p50 (ms) | Latency p95 (ms) | Tokens/query mean | Tokens/query p50 | Tokens/query p95 | Noise@10 mean |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, sys := range meta.Systems {
		sr, ok := report.Systems[sys]
		if !ok {
			continue
		}
		m := sr.Overall
		fmt.Fprintf(&b, "| %s | %.3f | %.3f | %.1f | %.1f | %.1f | %.2f |\n",
			sys, m.LatencyMsP50, m.LatencyMsP95, m.ContextTokensMean, m.ContextTokensP50, m.ContextTokensP95, m.NoiseAt10Mean)
	}
	b.WriteString("\nCost is US$0.00 for every system (retrieval-only; no paid API or judge calls).\n\n")

	if meta.Determinism != nil {
		b.WriteString("## Determinism\n\n")
		fmt.Fprintf(&b, "- Repeats: %d\n", meta.Determinism.Repeats)
		fmt.Fprintf(&b, "- Quality/gate metrics identical across repeats (timing excluded): %t\n", meta.Determinism.Identical)
		for i, digest := range meta.Determinism.MetricSHA256 {
			fmt.Fprintf(&b, "- Repeat %d metrics sha256: `%s`\n", i+1, digest)
		}
		for _, diff := range meta.Determinism.Diffs {
			fmt.Fprintf(&b, "- Diff: %s\n", diff)
		}
		b.WriteString("\n")
	}

	if v2 {
		b.WriteString("## Temporal, lineage & isolation gates\n\n")
		b.WriteString("| System | Expired/future leaks | Superseded leaks | Isolation violations | Abstention leaks | As-of hits/cases | As-of accuracy | Lineage chain correct | Expected-fail observed/cases | Context budget violations/checked |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
		for _, sys := range meta.Systems {
			sr, ok := report.Systems[sys]
			if !ok {
				continue
			}
			m := sr.Overall
			fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %d/%d | %.3f | %d/%d | %d/%d | %d/%d |\n",
				sys, m.ExpiredOrFutureLeaks, m.SupersededLeaks, m.IsolationViolations, m.AbstentionLeaks,
				m.AsOfHits, m.AsOfCases, m.AsOfAccuracy, m.LineageChainCorrect, m.LineageCases,
				m.ExpectedFailObserved, m.ExpectedFailCases, m.ContextBudgetViolations, m.ContextBudgetCases)
		}
		b.WriteString("\nGates: expired/future leaks, superseded leaks, isolation violations, abstention leaks and memory_get_context context-budget violations must be 0. Expected-fail cases are documented known gaps, not gates.\n\n")
		if hasBySet(report) {
			b.WriteString("## By set\n\n")
			b.WriteString("| System | Set | Cases (ranking) | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Expired/future | Superseded | Isolation | Abstention | As-of accuracy | Lineage correct | Tokens mean/p50/p95 | Noise@10 mean |\n")
			b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
			for _, sys := range meta.Systems {
				sr, ok := report.Systems[sys]
				if !ok {
					continue
				}
				for _, set := range sortedSetKeys(sr.BySet) {
					m := sr.BySet[set]
					asOfCell := "—"
					if m.AsOfCases > 0 {
						asOfCell = fmt.Sprintf("%.3f", m.AsOfAccuracy)
					}
					fmt.Fprintf(&b, "| %s | %s | %d (%d) | %.3f | %.3f | %.3f | %.3f | %.3f | %d | %d | %d | %d | %d | %s | %d/%d | %.1f / %.1f / %.1f | %.2f |\n",
						sys, set, m.Cases, m.RankingCases, m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10, m.Leaks,
						m.ExpiredOrFutureLeaks, m.SupersededLeaks, m.IsolationViolations, m.AbstentionLeaks, asOfCell,
						m.LineageChainCorrect, m.LineageCases, m.ContextTokensMean, m.ContextTokensP50, m.ContextTokensP95, m.NoiseAt10Mean)
				}
			}
			b.WriteString("\n")
		}
	}

	bSelected := containsString(meta.Systems, SystemB)
	cSelected := containsString(meta.Systems, SystemC)
	if bSelected && cSelected {
		sb, sbOK := report.Systems[SystemB]
		sc, scOK := report.Systems[SystemC]
		if sbOK && scOK {
			b.WriteString("## B vs C by category\n\n")
			writeComparisonHeader(&b)
			for _, category := range Categories {
				mb, okB := sb.ByCategory[category]
				mc, okC := sc.ByCategory[category]
				if !okB && !okC {
					continue
				}
				writeComparisonRow(&b, category, mb, okB, mc, okC)
			}
			b.WriteString("\n## B vs C by language\n\n")
			writeComparisonHeader(&b)
			for _, lang := range unionKeys(sb.ByLanguage, sc.ByLanguage) {
				mb, okB := sb.ByLanguage[lang]
				mc, okC := sc.ByLanguage[lang]
				writeComparisonRow(&b, lang, mb, okB, mc, okC)
			}
			b.WriteString("\n## Cross-lingual (B vs C)\n\n")
			writeComparisonHeader(&b)
			writeComparisonRow(&b, "cross-lingual", sb.CrossLingual, true, sc.CrossLingual, true)
			b.WriteString("\n")
		}
	} else {
		b.WriteString("_B vs C comparison tables require systems B and C in the same run._\n\n")
	}

	b.WriteString("## Per-system language x category\n\n")
	for _, sys := range meta.Systems {
		sr, ok := report.Systems[sys]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "### System %s\n\n", sys)
		b.WriteString("| Language | Category | Cases (ranking) | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50/p95 (ms) | Context mean/p50 | Noise@10 mean |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
		rows := 0
		languages := sortedMetricMapKeys(sr.ByLanguageCategory)
		for _, lang := range languages {
			categories := sr.ByLanguageCategory[lang]
			for _, category := range Categories {
				m, ok := categories[category]
				if !ok {
					continue
				}
				writePerSystemRow(&b, lang, category, m)
				rows++
			}
		}
		for _, category := range Categories {
			m, ok := sr.CrossLingualByCategory[category]
			if !ok {
				continue
			}
			writePerSystemRow(&b, "cross-lingual", category, m)
			rows++
		}
		if rows == 0 {
			b.WriteString("| — | — | 0 (0) | — | — | — | — | — | 0 | — | — | — |\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("## Notes\n\n")
	b.WriteString("- Recall@k = matched expected refs / expected refs within the top k returned items (k = 1, 3, 10).\n")
	b.WriteString("- MRR uses the rank of the first returned item matching any expected ref (0 when none match).\n")
	b.WriteString("- nDCG@10 uses binary gains: a returned item gains 1 when it newly matches at least one not-yet-matched expected ref; IDCG covers min(expected refs, 10).\n")
	b.WriteString("- Out-of-corpus cases (`expected_ids` empty) are excluded from Recall@1, Recall@3, Recall@10, MRR and nDCG@10; they remain included in leaks, latency and context.\n")
	b.WriteString("- Latency measures only the retrieval call in milliseconds (host/load dependent; compare relative/order-of-magnitude only); seeding and model loading are excluded.\n")
	b.WriteString("- Context tokens estimate delivered top-k text as ceil(total runes / 4), not the bank retrieval.context_tokens cap.\n")
	b.WriteString("- Tokens/query convention: chars/4 (ceil of total runes / 4) across returned top-k texts; mean/p50/p95 are reported per system and per set.\n")
	b.WriteString("- noise@10 = mean number of top-10 returned items that match no expected ref, over ranking cases (out-of-corpus and expect_empty excluded); lower is better and the metric is deterministic.\n")
	b.WriteString("- Ingest throughput counts seeded main+forbidden records per evaluated system divided by seeding wall time; peak RSS is process VmHWM at run end; cost is US$0 (retrieval-only).\n")
	b.WriteString("- Leaks count cases where at least one returned identity (memory ID/source event ID or KB document/chunk ID) belongs to the forbidden bank; leaks must be 0.\n")
	fmt.Fprintf(&b, "- Systems: A = no memory (empty results); B = FTS5-only lexical; C = hybrid FTS5 + %s + RRF.\n", modelLabel)
	b.WriteString("- B and C use identical bank retrieval config (same top_k and context_tokens); only C configures an embedding model.\n")
	b.WriteString("- Out-of-corpus rule: ranking metrics ignore these cases; no pass/fail score is invented for them.\n")
	if v2 {
		b.WriteString("- V2 gates: expired_or_future_leaks counts forbid_refs from seed.main whose validity window excludes the query instant (or retracted/expired status); superseded_leaks counts superseded forbid_refs; isolation_violations counts cases with forbidden-bank identities or scope-excluded main refs; abstention_leaks counts expect_empty cases with any returned item.\n")
		if !v3 {
			b.WriteString("- as_of_accuracy = fraction of as_of cases where every expected ref matched within top-k with no forbidden-bank or forbid_ref leak (expect_empty as_of cases count only when no item returned).\n")
		}
		b.WriteString("- lineage_chain_correct asserts memory_read supersedes_chain order (oldest-to-newest) with each ancestor source event; expect_context_lineage also verifies memory_get_context lineage and source roles.\n")
		b.WriteString("- expected_fail cases document known engine gaps (overlapping active validity windows without supersedes_ref); expected_fail_observed reports how often the documented mismatch occurred and is not a gate.\n")
		b.WriteString("- V2 memory seeds using validity/status/supersedes fields are created through the repository InsertMemory contract with a distinct non-matching source event (seed provenance <ref>); raw events are not filtered by memory validity windows.\n")
	}
	if v3 {
		b.WriteString("- evals@v3 adds optional difficulty labels (easy|medium|hard), the five v3 sets and mandatory speed/tokens/cost/determinism metadata; dataset rules live in internal/evals/datasets/v3/README.md.\n")
		b.WriteString("- evals@v3: expected_fail is not used to hang a case off gate; if a case ever declares it, it is a documented non-gate gap and does not count as a negative.\n")
		b.WriteString("- evals@v3: as_of_accuracy counts only cases with non-empty expected_ids; expect_empty cases with as_of are covered by abstention.\n")
		b.WriteString("- evals@v3: efficiency-context cases also assert memory_get_context keeps packed context tokens <= retrieval.context_tokens (chars/4); context_budget_violations must be 0.\n")
		b.WriteString("- Determinism compares per-case rankings, returned-ID digests, leaks, gates, tokens and noise across repeats; latency is never compared; repeat timings, ingest and peak RSS are aggregated in metadata, not duplicated per case.\n")
	}
	return b.String()
}

func isV3Report(report *Report) bool {
	ds := report.Metadata.Dataset
	if ds.Suite == "evals@v3" {
		return true
	}
	if ds.Name == "evals" && ds.Version == "v3" {
		return true
	}
	for _, set := range []string{SetRetrievalCore, SetUpdatesLineage, SetIsolationScope, SetEfficiencyContext} {
		if ds.BySet[set] > 0 {
			return true
		}
	}
	return false
}

func isV2Report(report *Report) bool {
	if len(report.Metadata.Dataset.Files) > 0 || len(report.Metadata.Dataset.BySet) > 0 ||
		report.Metadata.Dataset.AsOfCases > 0 || report.Metadata.Dataset.ExpectEmpty > 0 ||
		report.Metadata.Dataset.ExpectedFail > 0 || report.Metadata.Dataset.LineageCases > 0 {
		return true
	}
	for _, sr := range report.Systems {
		m := sr.Overall
		if m.AsOfCases > 0 || m.ExpectEmptyCases > 0 || m.LineageCases > 0 || m.ExpectedFailCases > 0 ||
			m.ExpiredOrFutureLeaks > 0 || m.SupersededLeaks > 0 || m.IsolationViolations > 0 || m.AbstentionLeaks > 0 {
			return true
		}
	}
	return false
}

func hasBySet(report *Report) bool {
	for _, sr := range report.Systems {
		if len(sr.BySet) > 0 {
			return true
		}
	}
	return false
}

func sortedSetKeys(values map[string]Metrics) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		return setOrder(keys[i]) < setOrder(keys[j])
	})
	return keys
}

func setOrder(set string) int {
	all := allSets()
	for i, s := range all {
		if s == set {
			return i
		}
	}
	return len(all)
}

func formatSetCounts(counts map[string]int) string {
	parts := make([]string, 0, len(counts))
	all := allSets()
	for _, set := range all {
		if n, ok := counts[set]; ok && n > 0 {
			parts = append(parts, fmt.Sprintf("%s=%d", set, n))
		}
	}
	seen := map[string]bool{}
	for _, set := range all {
		seen[set] = true
	}
	extra := make([]string, 0)
	for key, n := range counts {
		if !seen[key] && n > 0 {
			extra = append(extra, fmt.Sprintf("%s=%d", key, n))
		}
	}
	sort.Strings(extra)
	parts = append(parts, extra...)
	return strings.Join(parts, ", ")
}

func formatCountMap(counts map[string]int) string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", key, counts[key]))
	}
	return strings.Join(parts, ", ")
}

func formatCategoryCounts(counts map[string]int) string {
	parts := make([]string, 0, len(counts))
	for _, category := range Categories {
		if n, ok := counts[category]; ok && n > 0 {
			parts = append(parts, fmt.Sprintf("%s=%d", category, n))
		}
	}
	for key, n := range counts {
		if !isCategory(key) && n > 0 {
			parts = append(parts, fmt.Sprintf("%s=%d", key, n))
		}
	}
	return strings.Join(parts, ", ")
}

func shortModelName(name string) string {
	if strings.TrimSpace(name) == "" {
		return modelregistry.Default().ShortName()
	}
	if i := strings.LastIndex(name, "/"); i >= 0 {
		return name[i+1:]
	}
	return name
}

func formatSystems(systems []string, modelLabel string) string {
	labels := map[string]string{
		SystemA: "no memory (empty results)",
		SystemB: "FTS5-only lexical",
		SystemC: "hybrid FTS5 + " + modelLabel + " + RRF",
	}
	parts := make([]string, 0, len(systems))
	for _, s := range systems {
		if label, ok := labels[s]; ok {
			parts = append(parts, fmt.Sprintf("%s (%s)", s, label))
		} else {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

func unionKeys(a, b map[string]Metrics) []string {
	seen := make(map[string]bool)
	for key := range a {
		seen[key] = true
	}
	for key := range b {
		seen[key] = true
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedMetricMapKeys(values map[string]map[string]Metrics) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func writePerSystemRow(b *strings.Builder, lang, category string, m Metrics) {
	fmt.Fprintf(b, "| %s | %s | %d (%d) | %.3f | %.3f | %.3f | %.3f | %.3f | %d | %.3f / %.3f | %.1f / %.1f | %.2f |\n",
		lang, category, m.Cases, m.RankingCases,
		m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10, m.Leaks,
		m.LatencyMsP50, m.LatencyMsP95, m.ContextTokensMean, m.ContextTokensP50, m.NoiseAt10Mean)
}

func writeComparisonHeader(b *strings.Builder) {
	b.WriteString("| Group | Cases (ranking) | Recall@1 B | Recall@1 C | Recall@3 B | Recall@3 C | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Leaks B | Leaks C | Latency p50/p95 B (ms) | Latency p50/p95 C (ms) | Context mean/p50 B | Context mean/p50 C |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
}

func writeComparisonRow(b *strings.Builder, group string, mb Metrics, okB bool, mc Metrics, okC bool) {
	cases := mb
	if !okB {
		cases = mc
	}
	fmt.Fprintf(b, "| %s | %d (%d) | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n",
		group, cases.Cases, cases.RankingCases,
		fmtFixed(mb.RecallAt1, okB), fmtFixed(mc.RecallAt1, okC),
		fmtFixed(mb.RecallAt3, okB), fmtFixed(mc.RecallAt3, okC),
		fmtFixed(mb.RecallAt10, okB), fmtFixed(mc.RecallAt10, okC),
		fmtFixed(mb.MRR, okB), fmtFixed(mc.MRR, okC),
		fmtFixed(mb.NDCGAt10, okB), fmtFixed(mc.NDCGAt10, okC),
		intOrDash(mb.Leaks, okB), intOrDash(mc.Leaks, okC),
		latencyPair(mb, okB), latencyPair(mc, okC),
		contextPair(mb, okB), contextPair(mc, okC))
}

func fmtFixed(v float64, ok bool) string {
	if !ok {
		return "—"
	}
	return fmt.Sprintf("%.3f", v)
}

func intOrDash(v int, ok bool) string {
	if !ok {
		return "—"
	}
	return fmt.Sprintf("%d", v)
}

func latencyPair(m Metrics, ok bool) string {
	if !ok {
		return "—"
	}
	return fmt.Sprintf("%.3f / %.3f", m.LatencyMsP50, m.LatencyMsP95)
}

func contextPair(m Metrics, ok bool) string {
	if !ok {
		return "—"
	}
	return fmt.Sprintf("%.1f / %.1f", m.ContextTokensMean, m.ContextTokensP50)
}

// WriteReports writes the selected formats ("json", "md") into outDir using
// name as the base filename and returns the paths written.
func WriteReports(report *Report, outDir, name string, formats []string) ([]string, error) {
	if strings.TrimSpace(name) == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return nil, fmt.Errorf("evals: invalid report name %q", name)
	}
	if strings.TrimSpace(outDir) == "" {
		return nil, errors.New("evals: output directory must be non-empty")
	}
	if len(formats) == 0 {
		return nil, errors.New("evals: at least one output format is required")
	}
	selected := make([]string, 0, len(formats))
	seen := map[string]bool{}
	for _, raw := range formats {
		f := strings.ToLower(strings.TrimSpace(raw))
		if f != formatJSON && f != formatMD {
			return nil, fmt.Errorf("evals: unsupported format %q (allowed: json, md)", raw)
		}
		if seen[f] {
			continue
		}
		seen[f] = true
		selected = append(selected, f)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("evals: create output directory %q: %w", outDir, err)
	}
	written := make([]string, 0, len(selected))
	for _, f := range selected {
		switch f {
		case formatJSON:
			data, err := MarshalJSON(report)
			if err != nil {
				return written, err
			}
			path := filepath.Join(outDir, name+".json")
			if err := os.WriteFile(path, data, 0o644); err != nil {
				return written, fmt.Errorf("evals: write %q: %w", path, err)
			}
			written = append(written, path)
		case formatMD:
			path := filepath.Join(outDir, name+".md")
			if err := os.WriteFile(path, []byte(RenderMarkdown(report)), 0o644); err != nil {
				return written, fmt.Errorf("evals: write %q: %w", path, err)
			}
			written = append(written, path)
		}
	}
	return written, nil
}
