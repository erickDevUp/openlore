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
		"--openlore", "--dataset", "--out-json", "--out-md", "--work-dir",
		"bench/locomo/reports/locomo-retrieval.json",
		"bench/locomo/reports/locomo-retrieval.md",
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
