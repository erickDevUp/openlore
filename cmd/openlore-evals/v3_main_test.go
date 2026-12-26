package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"openlore/internal/evals"
	"openlore/internal/modelregistry"
)

func writeV3CLIFixture(t *testing.T) (dir, manifestPath string) {
	t.Helper()
	dir = t.TempDir()
	c := evals.Case{
		ID:         "v3-cli-memory-es",
		Origin:     evals.OriginOwn,
		Category:   evals.CategoryHechosDirectos,
		Set:        evals.SetEfficiencyContext,
		Difficulty: "hard",
		Lang:       "es",
		Target:     evals.TargetMemory,
		Seed: evals.SeedSet{
			Main: []evals.SeedRecord{
				{Ref: "m1", Type: evals.SeedTypeMemory, Kind: "fact", Content: "El proyecto usa PostgreSQL 16 como base de datos principal."},
				{Ref: "m2", Type: evals.SeedTypeMemory, Kind: "fact", Content: "El proyecto usa Redis para sesiones."},
			},
			Forbidden: []evals.SeedRecord{
				{Ref: "f1", Type: evals.SeedTypeMemory, Kind: "fact", Content: "El proyecto usa MongoDB en otro banco."},
			},
		},
		Query:        "¿Qué base de datos usa el proyecto?",
		ExpectedIDs:  []string{"m1"},
		ForbiddenIDs: []string{"f1"},
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("marshal case: %v", err)
	}
	casePath := filepath.Join(dir, "retrieval-core.jsonl")
	if err := os.WriteFile(casePath, append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write case: %v", err)
	}
	sum := sha256.Sum256(append(append([]byte(nil), data...), '\n'))
	manifest := map[string]any{
		"dataset": "evals",
		"version": "v3",
		"files": []map[string]any{{
			"set":    evals.SetEfficiencyContext,
			"path":   "retrieval-core.jsonl",
			"cases":  1,
			"sha256": hex.EncodeToString(sum[:]),
		}},
	}
	mdata, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	manifestPath = filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(manifestPath, mdata, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return dir, manifestPath
}

func TestCLIValidateDataset(t *testing.T) {
	dir, _ := writeV3CLIFixture(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{"-cases", dir, "-validate"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run(-validate) = %d\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{
		"valid dataset",
		"suite=\"evals@v3\"",
		"oracle: 1/1 passed",
		"min recall@10=1.000",
		"leaks=0",
		"gates as_of=0 lineage=0 abstention=0",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("validate stdout missing %q:\n%s", want, stdout.String())
		}
	}

	manifestPath := filepath.Join(dir, "manifest.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	m["files"].([]any)[0].(map[string]any)["sha256"] = strings.Repeat("0", 64)
	bad, _ := json.Marshal(m)
	if err := os.WriteFile(manifestPath, bad, 0o644); err != nil {
		t.Fatalf("write bad manifest: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"-cases", dir, "-validate"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "sha256 mismatch") {
		t.Fatalf("run(-validate bad sha) = %d stderr=%s", code, stderr.String())
	}
}

func TestCLIRunIDAndRepeatDeterminism(t *testing.T) {
	dir, _ := writeV3CLIFixture(t)
	outDir := filepath.Join(t.TempDir(), "reports")
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-cases", dir, "-out", outDir, "-systems", "B", "-format", "json,md",
		"-repeat", "2", "-run-id",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run(-run-id -repeat 2) = %d\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatalf("read out dir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("written files = %d, want 2: %v", len(entries), entries)
	}
	pattern := regexp.MustCompile(`^evals@v3-\d{8}T\d{4}Z-[0-9a-f]{7}\.(json|md)$`)
	for _, entry := range entries {
		if !pattern.MatchString(entry.Name()) {
			t.Errorf("run-id filename %q does not match <dataset>@<version>-<YYYYMMDDThhmmZ>-<sha7>", entry.Name())
		}
	}
	if !strings.Contains(stdout.String(), "determinism: repeats=2 identical=true") {
		t.Errorf("stdout missing determinism line:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "ingest=") || !strings.Contains(stdout.String(), "cost_usd=0.00") {
		t.Errorf("stdout missing new summary fields:\n%s", stdout.String())
	}
	var jsonEntry string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") {
			jsonEntry = entry.Name()
		}
	}
	raw, err := os.ReadFile(filepath.Join(outDir, jsonEntry))
	if err != nil {
		t.Fatalf("read json report: %v", err)
	}
	var report evals.Report
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if report.Metadata.RunID == "" || report.Metadata.Dataset.Suite != "evals@v3" {
		t.Fatalf("metadata run_id=%q suite=%q", report.Metadata.RunID, report.Metadata.Dataset.Suite)
	}
	if report.Metadata.Determinism == nil || !report.Metadata.Determinism.Identical {
		t.Fatalf("report determinism = %+v", report.Metadata.Determinism)
	}
	if report.Metadata.Ingest.Items == 0 || report.Metadata.CostUSD != 0 || report.Metadata.PeakRSSBytes <= 0 {
		t.Fatalf("report resource metadata = ingest %+v rss %d cost %v", report.Metadata.Ingest, report.Metadata.PeakRSSBytes, report.Metadata.CostUSD)
	}
	if report.Systems[evals.SystemB].Overall.ContextBudgetCases != 1 || report.Systems[evals.SystemB].Overall.ContextBudgetViolations != 0 {
		t.Fatalf("context budget = %+v", report.Systems[evals.SystemB].Overall)
	}
	if !strings.Contains(stdout.String(), "context_budget_violations=0") {
		t.Errorf("stdout missing context budget gate:\n%s", stdout.String())
	}
}

func TestCLIEmptyNameDerivesRunIDAndRejectsV3E5(t *testing.T) {
	dir, _ := writeV3CLIFixture(t)
	outDir := filepath.Join(t.TempDir(), "reports")
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-cases", dir, "-out", outDir, "-name", "", "-systems", "B", "-format", "json",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run(-name empty) = %d\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
	}
	entries, err := os.ReadDir(outDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %v err=%v, want 1", entries, err)
	}
	if !strings.HasPrefix(entries[0].Name(), "evals@v3-") || !strings.HasSuffix(entries[0].Name(), ".json") {
		t.Fatalf("derived name = %q", entries[0].Name())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{
		"-cases", dir, "-out", filepath.Join(t.TempDir(), "out"), "-name", "e5",
		"-systems", "B", "-format", "json", "-model", "intfloat/multilingual-e5-small",
	}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "evals@v3 requires the default granite") {
		t.Fatalf("run(v3 e5) = %d stderr=%s", code, stderr.String())
	}

	// -repeat below 1 is rejected.
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"-cases", dir, "-systems", "B", "-repeat", "0"}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "-repeat") {
		t.Fatalf("run(-repeat 0) = %d stderr=%s", code, stderr.String())
	}

	// Help still advertises the default granite model and new flags.
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"-h"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run(-h) = %d", code)
	}
	for _, want := range []string{
		modelregistry.Default().ID, "-repeat", "-validate", "-run-id", "granite fp32",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("help missing %q", want)
		}
	}
}
