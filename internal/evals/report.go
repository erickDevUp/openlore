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

// DatasetInfo describes the evaluated dataset file and its composition.
type DatasetInfo struct {
	Path         string         `json:"path"`
	SHA256       string         `json:"sha256"`
	Cases        int            `json:"cases"`
	ByOrigin     map[string]int `json:"by_origin"`
	ByLanguage   map[string]int `json:"by_language"`
	ByCategory   map[string]int `json:"by_category"`
	CrossLingual int            `json:"cross_lingual"`
	OutOfCorpus  int            `json:"out_of_corpus"`
}

// RetrievalConfig is the bank retrieval config shared by systems B and C.
type RetrievalConfig struct {
	TopK          int `json:"top_k"`
	ContextTokens int `json:"context_tokens"`
}

// ReportMetadata is the reproducibility metadata attached to each report.
type ReportMetadata struct {
	GeneratedAt    string          `json:"generated_at"`
	OpenLoreCommit string          `json:"openlore_commit"`
	OpenLoreDirty  bool            `json:"openlore_dirty"`
	Model          ModelInfo       `json:"model"`
	Dataset        DatasetInfo     `json:"dataset"`
	Systems        []string        `json:"systems"`
	Retrieval      RetrievalConfig `json:"retrieval"`
	RuntimeSeconds float64         `json:"runtime_seconds"`
}

// Report is the top-level JSON report payload.
type Report struct {
	SchemaVersion int                     `json:"schema_version"`
	Metadata      ReportMetadata          `json:"metadata"`
	Systems       map[string]SystemReport `json:"systems"`
}

func buildDatasetInfo(path string, cases []Case) (DatasetInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return DatasetInfo{}, fmt.Errorf("evals: open dataset for sha256: %w", err)
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return DatasetInfo{}, fmt.Errorf("evals: hash dataset: %w", err)
	}
	info := DatasetInfo{
		Path:       filepath.ToSlash(path),
		SHA256:     hex.EncodeToString(hash.Sum(nil)),
		Cases:      len(cases),
		ByOrigin:   make(map[string]int),
		ByLanguage: make(map[string]int),
		ByCategory: make(map[string]int),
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
	b.WriteString("# OpenLore V1 evals — retrieval-only\n\n")
	fmt.Fprintf(&b, "- Generated (UTC): `%s`\n", meta.GeneratedAt)
	fmt.Fprintf(&b, "- OpenLore commit: `%s` (dirty: %t)\n", meta.OpenLoreCommit, meta.OpenLoreDirty)
	if meta.Model.File != "" {
		fmt.Fprintf(&b, "- Model: `%s` (dim %d, file `%s`)\n", meta.Model.Name, meta.Model.Dim, meta.Model.File)
	} else {
		fmt.Fprintf(&b, "- Model: `%s` (dim %d, file: n/a)\n", meta.Model.Name, meta.Model.Dim)
	}
	ds := meta.Dataset
	fmt.Fprintf(&b, "- Dataset: `%s` sha256 `%s` — %d cases (origin: %s; language: %s; category: %s; cross-lingual: %d; out-of-corpus: %d)\n",
		ds.Path, ds.SHA256, ds.Cases,
		formatCountMap(ds.ByOrigin),
		formatCountMap(ds.ByLanguage),
		formatCategoryCounts(ds.ByCategory),
		ds.CrossLingual, ds.OutOfCorpus)
	modelLabel := shortModelName(meta.Model.Name)
	fmt.Fprintf(&b, "- Systems: %s\n", formatSystems(meta.Systems, modelLabel))
	fmt.Fprintf(&b, "- Retrieval config (B/C main banks): top_k=%d, context_tokens=%d (identical for B and C; only C configures embeddings)\n",
		meta.Retrieval.TopK, meta.Retrieval.ContextTokens)
	fmt.Fprintf(&b, "- Runtime: %.2f s\n\n", meta.RuntimeSeconds)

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
		b.WriteString("| Language | Category | Cases (ranking) | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50/p95 (ms) | Context mean/p50 |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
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
			b.WriteString("| — | — | 0 (0) | — | — | — | — | — | 0 | — | — |\n")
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
	b.WriteString("- Leaks count cases where at least one returned identity (memory ID/source event ID or KB document/chunk ID) belongs to the forbidden bank; leaks must be 0.\n")
	fmt.Fprintf(&b, "- Systems: A = no memory (empty results); B = FTS5-only lexical; C = hybrid FTS5 + %s + RRF.\n", modelLabel)
	b.WriteString("- B and C use identical bank retrieval config (same top_k and context_tokens); only C configures an embedding model.\n")
	b.WriteString("- Out-of-corpus rule: ranking metrics ignore these cases; no pass/fail score is invented for them.\n")
	return b.String()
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
	fmt.Fprintf(b, "| %s | %s | %d (%d) | %.3f | %.3f | %.3f | %.3f | %.3f | %d | %.3f / %.3f | %.1f / %.1f |\n",
		lang, category, m.Cases, m.RankingCases,
		m.RecallAt1, m.RecallAt3, m.RecallAt10, m.MRR, m.NDCGAt10, m.Leaks,
		m.LatencyMsP50, m.LatencyMsP95, m.ContextTokensMean, m.ContextTokensP50)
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
