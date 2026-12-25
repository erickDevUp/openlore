package locomo

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"openlore/internal/modelregistry"
)

const peakRSSMethod = "max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown"

type runResources struct {
	peakRSSBytes  uint64
	ingestSeconds float64
	turnsIngested int
}

func (r *runResources) observeConversation(peakRSSBytes uint64, ingestSeconds float64, turns int) {
	if peakRSSBytes > r.peakRSSBytes {
		r.peakRSSBytes = peakRSSBytes
	}
	r.ingestSeconds += ingestSeconds
	r.turnsIngested += turns
}

func (r runResources) metadata() ResourcesMeta {
	meta := ResourcesMeta{
		PeakRSSMiB:    bytesToMiB(r.peakRSSBytes),
		PeakRSSMethod: peakRSSMethod,
		IngestSeconds: r.ingestSeconds,
	}
	if r.ingestSeconds > 0 {
		meta.IngestTurnsPerSecond = float64(r.turnsIngested) / r.ingestSeconds
	}
	return meta
}

func bytesToMiB(b uint64) float64 {
	return float64(b) / (1024 * 1024)
}

func resolveRunModel(modelID string) (modelregistry.Descriptor, bool, error) {
	if strings.TrimSpace(modelID) == "" {
		return modelregistry.Default(), false, nil
	}
	desc, err := modelregistry.Lookup(modelID)
	if err != nil {
		return modelregistry.Descriptor{}, false, fmt.Errorf("locomo: %w", err)
	}
	return desc, true, nil
}

// resolveModelFile validates an optional forced ONNX candidate against the
// descriptor's registered candidates. Empty keeps descriptor candidate order.
func resolveModelFile(desc modelregistry.Descriptor, modelFile string) (string, error) {
	override := strings.TrimSpace(modelFile)
	if override == "" {
		return "", nil
	}
	for _, candidate := range desc.ONNXCandidates {
		if candidate == override {
			return override, nil
		}
	}
	return "", fmt.Errorf("locomo: model %s: unknown ONNX candidate %q (candidates: %s)", desc.ID, override, strings.Join(desc.ONNXCandidates, ", "))
}

func withModelFileEnv(base []string, modelFile string) []string {
	if modelFile == "" {
		return base
	}
	out := make([]string, 0, len(base)+1)
	for _, kv := range base {
		if strings.HasPrefix(kv, "OPENLORE_MODEL_FILE=") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "OPENLORE_MODEL_FILE="+modelFile)
}

func modelCacheDirPath() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("OPENLORE_MODEL_CACHE")); dir != "" {
		return dir, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "openlore", "models"), nil
}

// modelArtifactMeta resolves the descriptor and, when the model is present in
// the cache, records the ONNX graph that the embedder selects (the forced
// candidate or first candidate present) and the cache directory size. It is
// best-effort so offline stub tests without a model cache keep working.
func modelArtifactMeta(desc modelregistry.Descriptor, explicit bool, modelFile string) ModelMeta {
	meta := ModelMeta{
		Name:     desc.ID,
		BankMode: ModelBankMode,
		Revision: desc.Revision,
		Dims:     desc.Dim,
	}
	if explicit {
		meta.BankMode = fmt.Sprintf("hybrid configured via 'bank set-embedding --db <tmp> --bank default --model %s' on fresh DB", desc.ID)
	}
	cacheDir, err := modelCacheDirPath()
	if err != nil {
		return meta
	}
	modelDir := filepath.Join(cacheDir, strings.ReplaceAll(desc.ID, "/", "_"))
	meta.ModelDiskBytes = dirSize(modelDir)
	candidates := desc.ONNXCandidates
	if modelFile != "" {
		candidates = []string{modelFile}
	}
	for _, candidate := range candidates {
		full := filepath.Join(modelDir, filepath.FromSlash(candidate))
		info, statErr := os.Stat(full)
		if statErr != nil || info.IsDir() || info.Size() == 0 {
			continue
		}
		meta.ONNXFile = candidate
		meta.Precision = onnxPrecision(candidate)
		meta.ONNXBytes = info.Size()
		if sum, hashErr := fileSHA256(full); hashErr == nil {
			meta.ONNXSHA256 = sum
		}
		break
	}
	return meta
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

func dirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if info, statErr := d.Info(); statErr == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// configureFreshBankModel preselects the embedding model on a fresh temp DB by
// calling the openlore binary's bank set-embedding command.
func configureFreshBankModel(binary, dbPath, dir, modelID, modelFile string) error {
	cmd := exec.Command(binary, "bank", "set-embedding", "--db", dbPath, "--bank", "default", "--model", modelID)
	cmd.Dir = dir
	cmd.Env = withModelFileEnv(os.Environ(), modelFile)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("configure bank model %q: %w (output: %s)", modelID, err, strings.TrimSpace(out.String()))
	}
	return nil
}

func parseVmHWM(status string) (uint64, error) {
	scanner := bufio.NewScanner(strings.NewReader(status))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && fields[0] == "VmHWM:" {
			kb, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil {
				return 0, fmt.Errorf("parse VmHWM %q: %w", fields[1], err)
			}
			return kb * 1024, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("VmHWM not found")
}

func readProcessPeakRSS(pid int) (uint64, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, err
	}
	return parseVmHWM(string(data))
}
