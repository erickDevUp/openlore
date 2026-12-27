package memoryagentbench

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"openlore/internal/modelregistry"
)

const (
	// CacheBaseName is the contract cache location relative to
	// $XDG_CACHE_HOME (contract.md:54-56).
	CacheBaseName = "openlore-bench/memoryagentbench"
	// TopK is the bank top_k recorded in metadata.
	TopK = 10
	// SearchLimit is the memory_search limit used for every query.
	SearchLimit = 10
)

// DefaultCacheDir resolves the ignored dataset cache from the contract cache
// root: $XDG_CACHE_HOME/openlore-bench/memoryagentbench when set, else
// os.UserCacheDir()/openlore-bench/memoryagentbench, else the OS temp dir.
func DefaultCacheDir() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
		return filepath.Join(xdg, filepath.FromSlash(CacheBaseName))
	}
	if cache, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cache) != "" {
		return filepath.Join(cache, filepath.FromSlash(CacheBaseName))
	}
	return filepath.Join(os.TempDir(), filepath.FromSlash(CacheBaseName))
}

// LegendText is the report legend required by the contract: it declares the
// retrieval-only adaptation and the shared-bank multi-agent semantics (one
// local shared bank for all agents, no per-agent ACLs/keys/private scopes;
// isolation only by separate/forbidden bank and record tags).
const LegendText = "retrieval-only adapted protocol (non-official); metrics deterministic; tokens/query estimated as chars/4; embeddings local granite fp32 (D2); shared-bank semantics: one local shared bank for all agents, no per-agent ACLs/keys/private scopes, isolation enforced at bank level only (separate/forbidden bank) and record tags (agent/session/project), every agent can read/write everything in the shared bank"

// CommonConfig holds configuration shared by the LME and FC runners.
type CommonConfig struct {
	OpenLoreBinary string
	BrokenBinary   string
	CacheDir       string
	WorkDir        string
	Systems        []string
	Repeats        int
	Limit          int
	Model          string
	Now            func() time.Time
}

func (c *CommonConfig) applyDefaults() error {
	if strings.TrimSpace(c.OpenLoreBinary) == "" {
		c.OpenLoreBinary = "openlore"
	}
	if strings.TrimSpace(c.CacheDir) == "" {
		c.CacheDir = DefaultCacheDir()
	}
	if len(c.Systems) == 0 {
		c.Systems = []string{SystemMainHybrid, SystemLexical, SystemBroken}
	}
	seen := map[string]bool{}
	for _, s := range c.Systems {
		if s != SystemMainHybrid && s != SystemLexical && s != SystemBroken {
			return fmt.Errorf("memoryagentbench: unknown system %q", s)
		}
		if seen[s] {
			return fmt.Errorf("memoryagentbench: duplicate system %q", s)
		}
		seen[s] = true
	}
	if c.Repeats <= 0 {
		c.Repeats = 2
	}
	if c.Limit <= 0 {
		c.Limit = SearchLimit
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return nil
}

func resolveBinary(name string) (string, error) {
	resolved, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("memoryagentbench: binary %q not found: %w", name, err)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return "", err
	}
	return abs, nil
}

func openloreVersion(binary string) (string, error) {
	cmd := exec.Command(binary, "--version")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("memoryagentbench: run %q --version: %w (stderr: %s)", binary, err, strings.TrimSpace(stderr.String()))
	}
	version := strings.TrimSpace(stdout.String())
	if version == "" {
		return "", fmt.Errorf("memoryagentbench: %q --version printed no version", binary)
	}
	return version, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func sha256Bytes(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func newTempDir(workDir, prefix string) (string, error) {
	base := ""
	if trimmed := strings.TrimSpace(workDir); trimmed != "" {
		abs, err := filepath.Abs(trimmed)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return "", err
		}
		base = abs
	}
	dir, err := os.MkdirTemp(base, prefix)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return abs, nil
}

func clearBankEmbedding(binary, dbPath, dir string) error {
	cmd := exec.Command(binary, "bank", "set-embedding", "--db", dbPath, "--bank", "default", "--clear")
	cmd.Dir = dir
	cmd.Env = os.Environ()
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("clear bank embedding: %w (output: %s)", err, strings.TrimSpace(out.String()))
	}
	return nil
}

func configureBankEmbedding(binary, dbPath, dir, modelID string) error {
	cmd := exec.Command(binary, "bank", "set-embedding", "--db", dbPath, "--bank", "default", "--model", modelID)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("configure bank embedding %q: %w (output: %s)", modelID, err, strings.TrimSpace(out.String()))
	}
	return nil
}

func effectiveModelID(modelID string) string {
	if strings.TrimSpace(modelID) == "" {
		return modelregistry.Default().ID
	}
	return modelID
}

func modelMeta(cacheDir, modelID string) (ModelMeta, error) {
	desc := modelregistry.Default()
	if strings.TrimSpace(modelID) != "" {
		var err error
		desc, err = modelregistry.Lookup(modelID)
		if err != nil {
			return ModelMeta{}, fmt.Errorf("memoryagentbench: %w", err)
		}
	}
	meta := ModelMeta{Name: desc.ID, Dims: desc.Dim}
	cache := strings.TrimSpace(os.Getenv("OPENLORE_MODEL_CACHE"))
	if cache == "" {
		cache = filepath.Join(cacheDir, "models")
	}
	modelDir := filepath.Join(cache, strings.ReplaceAll(desc.ID, "/", "_"))
	candidates := desc.ONNXCandidates
	for _, candidate := range candidates {
		full := filepath.Join(modelDir, filepath.FromSlash(candidate))
		info, err := os.Stat(full)
		if err != nil || info.IsDir() || info.Size() == 0 {
			continue
		}
		meta.ONNXFile = candidate
		meta.Precision = onnxPrecision(candidate)
		meta.ONNXBytes = info.Size()
		if sum, err := fileSHA256(full); err == nil {
			meta.ONNXSHA256 = sum
		}
		break
	}
	return meta, nil
}

func onnxPrecision(file string) string {
	lower := strings.ToLower(filepath.Base(file))
	switch {
	case strings.Contains(lower, "qint8"), strings.Contains(lower, "quint8"):
		return "qint8"
	case strings.Contains(lower, "fp16"):
		return "fp16"
	default:
		return "fp32"
	}
}

func campaignMetadata(cfg *CommonConfig, mainBin, brokenBin, datasetName string, files []FilePin, mquakeFiles []FilePin, notes []string) (Metadata, error) {
	version, err := openloreVersion(mainBin)
	if err != nil {
		return Metadata{}, err
	}
	mainSHA, err := fileSHA256(mainBin)
	if err != nil {
		return Metadata{}, fmt.Errorf("hash main binary: %w", err)
	}
	brokenSHA := ""
	if brokenBin != "" {
		brokenSHA, err = fileSHA256(brokenBin)
		if err != nil {
			return Metadata{}, fmt.Errorf("hash broken binary: %w", err)
		}
	}
	model, err := modelMeta(cfg.CacheDir, cfg.Model)
	if err != nil {
		return Metadata{}, err
	}
	meta := Metadata{
		GeneratedAt:          cfg.Now().UTC().Format(time.RFC3339),
		Dataset:              datasetName,
		DatasetSource:        DatasetSource,
		DatasetRevision:      DatasetRevision,
		DatasetLicense:       DatasetLicense,
		DatasetFiles:         files,
		ExtractCommand:       ExtractCommand,
		OpenLoreVersion:      version,
		OpenLoreBinarySHA256: mainSHA,
		BrokenBinarySHA256:   brokenSHA,
		Model:                model,
		TopK:                 TopK,
		Limit:                cfg.Limit,
		HostGOOS:             runtime.GOOS,
		HostGOARCH:           runtime.GOARCH,
		GOMAXPROCS:           os.Getenv("GOMAXPROCS"),
		CostUSD:              0,
		CostNote:             "US$0 retrieval-only (local embeddings; no reader LLM, no judge, no paid API)",
		RetrievalOnly:        true,
		Legend:               LegendText,
		Notes:                notes,
	}
	if len(mquakeFiles) > 0 {
		meta.MQuAKESource = MQuAKERepo + " @ " + MQuAKECommit
		meta.MQuAKECommit = MQuAKECommit
		meta.MQuAKEFiles = mquakeFiles
	}
	return meta, nil
}

func rawLMEFiles(cacheDir string) []FilePin {
	return []FilePin{
		{
			Path:   filepath.Join(cacheDir, "raw", "Accurate_Retrieval.parquet"),
			Source: DatasetSource + " " + LMEAccurateRetrievalFile,
			URL:    DatasetBaseURL + LMEAccurateRetrievalFile,
			SHA256: LMEAccurateRetrievalSHA256,
			Bytes:  LMEAccurateRetrievalBytes,
		},
		{
			Path:   filepath.Join(cacheDir, ExtractedLMEFile),
			Source: "extracted longmemeval_s* JSONL cache (see extract_command)",
			SHA256: ExtractedLMESHA256,
		},
	}
}

func rawFCFiles(cacheDir string) []FilePin {
	return []FilePin{
		{
			Path:   filepath.Join(cacheDir, "raw", "Conflict_Resolution.parquet"),
			Source: DatasetSource + " " + FCConflictResolutionFile,
			URL:    DatasetBaseURL + FCConflictResolutionFile,
			SHA256: FCConflictResolutionSHA256,
			Bytes:  FCConflictResolutionBytes,
		},
		{
			Path:   filepath.Join(cacheDir, ExtractedFCFile),
			Source: "extracted FactConsolidation JSONL cache (see extract_command)",
			SHA256: ExtractedFCSHA256,
		},
	}
}

func mquakePins(cacheDir string) []FilePin {
	return []FilePin{
		{
			Path:   filepath.Join(cacheDir, "raw", MQuAKEFile),
			Source: MQuAKERepo + " datasets/MQuAKE-CF.json",
			URL:    "https://raw.githubusercontent.com/princeton-nlp/MQuAKE/" + MQuAKECommit + "/datasets/MQuAKE-CF.json",
			SHA256: MQuAKEFileSHA256,
		},
		{
			Path:   filepath.Join(cacheDir, "raw", MQuAKE3KFile),
			Source: MQuAKERepo + " datasets/MQuAKE-CF-3k-v2.json",
			URL:    "https://raw.githubusercontent.com/princeton-nlp/MQuAKE/" + MQuAKECommit + "/datasets/MQuAKE-CF-3k-v2.json",
			SHA256: MQuAKE3KFileSHA256,
		},
	}
}
