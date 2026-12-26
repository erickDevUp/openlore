package precisionmembench

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"openlore/internal/modelregistry"
)

const (
	peakRSSMethod   = "max VmHWM from /proc/<pid>/status across openlore mcp server processes, read before shutdown"
	diskUsageMethod = "size of the fresh SQLite DB directory after ingest/search and before removal"
)

func (c *mcpClient) peakRSSBytes() uint64 {
	if c == nil || c.cmd == nil || c.cmd.Process == nil {
		return 0
	}
	bytes, err := readProcessPeakRSS(c.cmd.Process.Pid)
	if err != nil {
		return 0
	}
	return bytes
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

func bytesToMiB(b int64) float64 { return float64(b) / (1024 * 1024) }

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

func resolveBinary(name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		name = "openlore"
	}
	resolved, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("precisionmembench: openlore binary %q not found: %w", name, err)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return "", fmt.Errorf("precisionmembench: resolve openlore binary %q: %w", name, err)
	}
	return abs, nil
}

func openloreVersion(binary string) (string, error) {
	cmd := exec.Command(binary, "--version")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("precisionmembench: run %q --version: %w (stderr: %s)", binary, err, strings.TrimSpace(stderr.String()))
	}
	version := strings.TrimSpace(stdout.String())
	if version == "" {
		return "", fmt.Errorf("precisionmembench: %q --version printed no version", binary)
	}
	return version, nil
}

func harnessBinarySHA() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	sha, err := fileSHA256(exe)
	if err != nil {
		return ""
	}
	return sha
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func clearBankEmbedding(binary, dbPath, dir string) error {
	cmd := exec.Command(binary, "bank", "set-embedding", "--db", dbPath, "--bank", "default", "--clear")
	cmd.Dir = dir
	cmd.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("clear bank embedding (lexical-only): %w (stderr: %s)", err, strings.TrimSpace(stderr.String()))
	}
	return nil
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

// modelArtifactMeta records the descriptor and, when present in the model
// cache, the selected ONNX graph identity. Best-effort for stub tests.
func modelArtifactMeta(lexicalOnly bool) ModelMeta {
	if lexicalOnly {
		return ModelMeta{
			Name:     "none (lexical-only; no embedding model loaded)",
			BankMode: "lexical-only (fresh bank embedding config cleared via `openlore bank set-embedding --db <tmp> --bank default --clear` before ingest/search)",
		}
	}
	desc := modelregistry.Default()
	meta := ModelMeta{
		Name:     desc.ID,
		BankMode: "hybrid default (new bank on fresh DB; ibm-granite/granite-embedding-97m-multilingual-r2 fp32 onnx/model.onnx; no explicit config)",
		Revision: desc.Revision,
		Dims:     desc.Dim,
	}
	cacheDir, err := modelCacheDirPath()
	if err != nil {
		return meta
	}
	modelDir := filepath.Join(cacheDir, strings.ReplaceAll(desc.ID, "/", "_"))
	meta.ModelDiskBytes = dirSize(modelDir)
	for _, candidate := range desc.ONNXCandidates {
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

func newWorkDir(workDir string) (string, error) {
	base := ""
	if trimmed := strings.TrimSpace(workDir); trimmed != "" {
		absBase, err := filepath.Abs(trimmed)
		if err != nil {
			return "", fmt.Errorf("resolve work dir %q: %w", workDir, err)
		}
		if err := os.MkdirAll(absBase, 0o755); err != nil {
			return "", fmt.Errorf("create work dir %q: %w", absBase, err)
		}
		base = absBase
	}
	dir, err := os.MkdirTemp(base, "openlore-precbench-")
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("resolve work dir %q: %w", dir, err)
	}
	return abs, nil
}
