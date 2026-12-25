package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHelpAndUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--help exit = %d, want 0", code)
	}
	for _, want := range []string{"locomo", "openlore-bench"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("top-level help missing %q:\n%s", want, stdout.String())
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"locomo", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("locomo --help exit = %d, want 0", code)
	}
	help := stdout.String()
	for _, want := range []string{
		"--openlore", "--dataset", "--out-json", "--out-md", "--work-dir", "--model", "--model-file",
		"intfloat/multilingual-e5-small", "ibm-granite/granite-embedding-97m-multilingual-r2",
		"internal/bench/locomo/reports/locomo-retrieval.json",
		"internal/bench/locomo/reports/locomo-retrieval.md",
		DatasetSHAForTest,
		"OPENLORE_MODEL_CACHE",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("locomo help missing %q:\n%s", want, help)
		}
	}
}

// DatasetSHAForTest mirrors the pinned dataset hash shown in help.
const DatasetSHAForTest = "79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4"

func TestLocomoV2HelpAndRequiredFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--help exit = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "locomo-v2") {
		t.Errorf("top-level help missing locomo-v2:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"locomo-v2", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("locomo-v2 --help exit = %d, want 0", code)
	}
	help := stdout.String()
	for _, want := range []string{
		"--openlore", "--dataset", "--tokenizer", "--out-json", "--out-md", "--work-dir", "--model", "--model-file",
		"intfloat/multilingual-e5-small", "ibm-granite/granite-embedding-97m-multilingual-r2",
		"--no-neighbors", "--queries-json", "--lexical-only",
		"internal/bench/locomo/reports/locomo-retrieval-v2.json",
		"internal/bench/locomo/reports/locomo-retrieval-v2.md",
		DatasetSHAForTest,
		"Qwen/Qwen3-0.6B",
		"c1899de289a04d12100db370d81485cdf75e47ca",
		"OPENLORE_MODEL_CACHE",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("locomo-v2 help missing %q:\n%s", want, help)
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"locomo-v2"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing --dataset exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "--dataset is required") {
		t.Fatalf("stderr = %q, want --dataset is required", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"locomo-v2", "--dataset", "x.json"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing --tokenizer exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "--tokenizer is required") {
		t.Fatalf("stderr = %q, want --tokenizer is required", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"locomo-v2", "--dataset", "x.json", "--tokenizer", "t.json", "extra"}, &stdout, &stderr); code != 2 {
		t.Fatalf("extra arg exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), `unexpected argument "extra"`) {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestLocomoEngramHelpAndRequiredFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--help exit = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "locomo-engram") {
		t.Errorf("top-level help missing locomo-engram:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"locomo-engram", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("locomo-engram --help exit = %d, want 0", code)
	}
	help := stdout.String()
	for _, want := range []string{
		"--engram", "--dataset", "--tokenizer", "--out-json", "--out-md", "--work-dir",
		"internal/bench/locomo/reports/locomo-retrieval-engram-v2.json",
		"internal/bench/locomo/reports/locomo-retrieval-engram-v2.md",
		"v3.9.0",
		"relevance-ranked",
		DatasetSHAForTest,
		"Qwen/Qwen3-0.6B",
		"c1899de289a04d12100db370d81485cdf75e47ca",
		"ENGRAM_DATA_DIR",
		"ENGRAM_NO_UPDATE_CHECK",
		"engram serve",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("locomo-engram help missing %q:\n%s", want, help)
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"locomo-engram"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing --dataset exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "--dataset is required") {
		t.Fatalf("stderr = %q, want --dataset is required", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"locomo-engram", "--dataset", "x.json"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing --tokenizer exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "--tokenizer is required") {
		t.Fatalf("stderr = %q, want --tokenizer is required", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"locomo-engram", "--dataset", "x.json", "--tokenizer", "t.json", "extra"}, &stdout, &stderr); code != 2 {
		t.Fatalf("extra arg exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), `unexpected argument "extra"`) {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestLocomoEngramRejectsSyntheticDatasetAgainstPinnedSHA(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"locomo-engram",
		"--dataset", "../../internal/bench/locomo/testdata/synthetic.json",
		"--tokenizer", "missing-tokenizer.json",
		"--out-json", filepath.Join(t.TempDir(), "r.json"),
		"--out-md", filepath.Join(t.TempDir(), "r.md"),
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"sha256 mismatch", DatasetSHAForTest} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("stderr = %q, want substring %q", stderr.String(), want)
		}
	}
}

func TestUnknownModelFlagFailsClearly(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"locomo", []string{"locomo", "--dataset", "x.json", "--model", "nope/unknown"}},
		{"locomo-v2", []string{"locomo-v2", "--dataset", "x.json", "--tokenizer", "t.json", "--model", "nope/unknown"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(tc.args, &stdout, &stderr); code != 1 {
				t.Fatalf("exit = %d, want 1; stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			for _, want := range []string{"unknown embedding model", "nope/unknown", "intfloat/multilingual-e5-small"} {
				if !strings.Contains(stderr.String(), want) {
					t.Fatalf("stderr = %q, want substring %q", stderr.String(), want)
				}
			}
		})
	}
}

func TestUnknownModelFileFlagFailsClearly(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"locomo", []string{"locomo", "--dataset", "x.json", "--model-file", "onnx/nope.onnx"}},
		{"locomo-v2", []string{"locomo-v2", "--dataset", "x.json", "--tokenizer", "t.json", "--model-file", "onnx/nope.onnx"}},
		{"locomo-v2-granite", []string{"locomo-v2", "--dataset", "x.json", "--tokenizer", "t.json", "--model", "ibm-granite/granite-embedding-97m-multilingual-r2", "--model-file", "onnx/nope.onnx"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(tc.args, &stdout, &stderr); code != 1 {
				t.Fatalf("exit = %d, want 1; stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			for _, want := range []string{"unknown ONNX candidate", "onnx/nope.onnx", "candidates:"} {
				if !strings.Contains(stderr.String(), want) {
					t.Fatalf("stderr = %q, want substring %q", stderr.String(), want)
				}
			}
		})
	}
}

func TestMissingDatasetFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"locomo"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing --dataset exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "--dataset is required") {
		t.Fatalf("stderr = %q, want --dataset is required", stderr.String())
	}
}

func TestUnknownSubcommandAndExtraArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"nope"}, &stdout, &stderr); code != 2 {
		t.Fatalf("unknown subcommand exit = %d, want 2", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"locomo", "--dataset", "x.json", "extra"}, &stdout, &stderr); code != 2 {
		t.Fatalf("extra arg exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), `unexpected argument "extra"`) {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func buildStubForCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "openlore")
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if _, err := os.Stat(goBin); err != nil {
		goBin = "go"
	}
	cmd := exec.Command(goBin, "build", "-o", bin, "../../internal/bench/locomo/testdata/stub")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build stub: %v\n%s", err, out)
	}
	return bin
}

func TestLongMemEvalHelpAndRequiredFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--help exit = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "longmemeval") {
		t.Errorf("top-level help missing longmemeval:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"longmemeval", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("longmemeval --help exit = %d, want 0", code)
	}
	help := stdout.String()
	for _, want := range []string{
		"--openlore", "--dataset", "--tokenizer", "--out-json", "--out-md", "--work-dir",
		"--engine-label", "--engine-commit", "--lexical-only", "--no-neighbors",
		"internal/bench/longmemeval/reports/longmemeval-retrieval.json",
		"internal/bench/longmemeval/reports/longmemeval-retrieval.md",
		"a424bb884bc4e14d39ab49afb8a76e2e2a0d98a4192a72f328e3112ddbac76ae",
		"d6f21ea9d60a0d56f34a05b609c79c88a451d2ae03597821ea3d5a9678c3a442",
		"Qwen/Qwen3-0.6B",
		"c1899de289a04d12100db370d81485cdf75e47ca",
		"OPENLORE_MODEL_CACHE",
		"not comparable to official LongMemEval leaderboard numbers",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("longmemeval help missing %q:\n%s", want, help)
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"longmemeval"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing --dataset exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "--dataset is required") {
		t.Fatalf("stderr = %q, want --dataset is required", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"longmemeval", "--dataset", "x.json"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing --tokenizer exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "--tokenizer is required") {
		t.Fatalf("stderr = %q, want --tokenizer is required", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"longmemeval", "--dataset", "x.json", "--tokenizer", "t.json", "extra"}, &stdout, &stderr); code != 2 {
		t.Fatalf("extra arg exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), `unexpected argument "extra"`) {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestLongMemEvalRejectsSyntheticDatasetAgainstPinnedSHA(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"longmemeval",
		"--dataset", "../../internal/bench/locomo/testdata/synthetic.json",
		"--tokenizer", "missing-tokenizer.json",
		"--out-json", filepath.Join(t.TempDir(), "r.json"),
		"--out-md", filepath.Join(t.TempDir(), "r.md"),
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"sha256 mismatch", "a424bb884bc4e14d39ab49afb8a76e2e2a0d98a4192a72f328e3112ddbac76ae"} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("stderr = %q, want substring %q", stderr.String(), want)
		}
	}
}

func TestSyntheticDatasetRejectedAgainstPinnedSHA(t *testing.T) {
	stub := buildStubForCLI(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"locomo",
		"--openlore", stub,
		"--dataset", "../../internal/bench/locomo/testdata/synthetic.json",
		"--out-json", filepath.Join(t.TempDir(), "r.json"),
		"--out-md", filepath.Join(t.TempDir(), "r.md"),
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"sha256 mismatch", DatasetSHAForTest} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("stderr = %q, want substring %q", stderr.String(), want)
		}
	}
}
