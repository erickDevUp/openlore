package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"openlore/internal/evals"
)

func writeCLIFixture(t *testing.T) string {
	t.Helper()
	c := evals.Case{
		ID:       "cli-memory-es",
		Origin:   evals.OriginOwn,
		Category: evals.CategoryHechosDirectos,
		Lang:     "es",
		Target:   evals.TargetMemory,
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
	path := filepath.Join(t.TempDir(), "cases.jsonl")
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

func TestHelpListsFlagsAndDefaults(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-h"}, &stdout, &stderr); code != 0 {
		t.Fatalf("run(-h) = %d, want 0 (stderr=%s)", code, stderr.String())
	}
	help := stdout.String()
	for _, want := range []string{
		"openlore-evals", "Systems:", "A  no memory", "B  FTS5-only", "C  hybrid",
		"-cases", "-out", "-name", "-systems", "-model", "-model-cache", "-format", "-queries-json",
		"intfloat/multilingual-e5-small", "ibm-granite/granite-embedding-97m-multilingual-r2",
		"internal/evals/datasets/v1.1/cases.jsonl", "internal/evals/reports", "v1.1-baseline",
		"json,md", "OPENLORE_MODEL_CACHE",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("help missing %q:\n%s", want, help)
		}
	}
}

func TestCLIRunsSystemBWithoutModelAndWritesReports(t *testing.T) {
	casesPath := writeCLIFixture(t)
	outDir := filepath.Join(t.TempDir(), "reports")
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-cases", casesPath,
		"-out", outDir,
		"-name", "cli-smoke",
		"-systems", "b",
		"-format", "json,md",
		"-model-cache", filepath.Join(t.TempDir(), "unused-cache"),
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run = %d, want 0\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{
		"openlore-evals: 1 cases, systems B, runtime ",
		"  B: recall@1=",
		"leaks=0",
		"wrote " + filepath.Join(outDir, "cli-smoke.json"),
		"wrote " + filepath.Join(outDir, "cli-smoke.md"),
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
	raw, err := os.ReadFile(filepath.Join(outDir, "cli-smoke.json"))
	if err != nil {
		t.Fatalf("read json report: %v", err)
	}
	var report evals.Report
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode json report: %v", err)
	}
	if report.Metadata.Dataset.Cases != 1 || len(report.Metadata.Systems) != 1 || report.Metadata.Systems[0] != evals.SystemB {
		t.Fatalf("report metadata = %+v", report.Metadata)
	}
	if report.Metadata.Model.Name == "" || report.Metadata.Model.Dim == 0 {
		t.Fatalf("report model metadata = %+v", report.Metadata.Model)
	}
	b := report.Systems[evals.SystemB].Overall
	if b.Cases != 1 || b.RankingCases != 1 || b.Leaks != 0 || b.RecallAt1 != 1 || b.RecallAt3 != 1 || b.RecallAt10 != 1 {
		t.Fatalf("B overall = %+v", b)
	}
	md, err := os.ReadFile(filepath.Join(outDir, "cli-smoke.md"))
	if err != nil {
		t.Fatalf("read md report: %v", err)
	}
	for _, want := range []string{"# OpenLore V1 evals", "Isolation leaks (must be 0): B=0.", "| B | 1 | 1 | 0 |"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestCLIValidationErrors(t *testing.T) {
	casesPath := writeCLIFixture(t)
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantErr  string
	}{
		{"bad name", []string{"-cases", casesPath, "-name", "../x"}, 2, "invalid -name"},
		{"no systems", []string{"-cases", casesPath, "-systems", ","}, 2, "-systems"},
		{"bad format", []string{"-cases", casesPath, "-format", "xml"}, 2, "unsupported -format"},
		{"unexpected arg", []string{"-cases", casesPath, "extra"}, 2, "unexpected argument"},
		{"unknown system", []string{"-cases", casesPath, "-systems", "Z"}, 1, "unknown system"},
		{"unknown model", []string{"-cases", casesPath, "-systems", "B", "-model", "nope/unknown"}, 2, "unknown embedding model"},
		{"missing cases", []string{"-cases", filepath.Join(t.TempDir(), "missing.jsonl"), "-systems", "B"}, 1, "cases"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("run(%v) = %d, want %d\nstdout=%s\nstderr=%s", tc.args, code, tc.wantCode, stdout.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.wantErr) {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tc.wantErr)
			}
		})
	}
}

func writeCLICaseFile(t *testing.T, dir, name, id, content string) {
	t.Helper()
	c := evals.Case{
		ID:       id,
		Origin:   evals.OriginOwn,
		Category: evals.CategoryHechosDirectos,
		Lang:     "es",
		Target:   evals.TargetMemory,
		Seed: evals.SeedSet{
			Main:      []evals.SeedRecord{{Ref: "m1", Type: evals.SeedTypeMemory, Kind: "fact", Content: content}},
			Forbidden: []evals.SeedRecord{{Ref: "f1", Type: evals.SeedTypeMemory, Kind: "fact", Content: "Otro banco."}},
		},
		Query:        "¿Qué usa el proyecto?",
		ExpectedIDs:  []string{"m1"},
		ForbiddenIDs: []string{"f1"},
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("marshal case: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestCLIDirectoryManifestAndCommaCases(t *testing.T) {
	dir := t.TempDir()
	writeCLICaseFile(t, dir, "a.jsonl", "cli-a", "El proyecto usa PostgreSQL 16.")
	writeCLICaseFile(t, dir, "b.jsonl", "cli-b", "El proyecto usa Redis para sesiones.")
	manifest := `{"files":[{"path":"a.jsonl"},{"path":"b.jsonl"}]}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	for _, tc := range []struct {
		name   string
		cases  string
		report string
	}{
		{"directory", dir, "dir-report"},
		{"comma", filepath.Join(dir, "a.jsonl") + "," + filepath.Join(dir, "b.jsonl"), "comma-report"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), "out")
			var stdout, stderr bytes.Buffer
			code := run([]string{
				"-cases", tc.cases, "-out", outDir, "-name", tc.report,
				"-systems", "B", "-format", "json,md",
			}, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("run = %d\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
			}
			raw, err := os.ReadFile(filepath.Join(outDir, tc.report+".json"))
			if err != nil {
				t.Fatalf("read json report: %v", err)
			}
			var report evals.Report
			if err := json.Unmarshal(raw, &report); err != nil {
				t.Fatalf("decode report: %v", err)
			}
			if report.Metadata.Dataset.Cases != 2 || len(report.Metadata.Dataset.Files) != 2 {
				t.Fatalf("dataset metadata = %+v", report.Metadata.Dataset)
			}
		})
	}
}

func TestCLIQueriesJSONOverrideAndValidation(t *testing.T) {
	casesPath := writeCLIFixture(t)
	queriesPath := filepath.Join(t.TempDir(), "queries.json")
	if err := os.WriteFile(queriesPath, []byte(`{"generator":{"model":"generator-model"},"queries":{"cli-memory-es":"PostgreSQL"}}`), 0o644); err != nil {
		t.Fatalf("write queries file: %v", err)
	}
	outDir := filepath.Join(t.TempDir(), "reports")
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-cases", casesPath, "-out", outDir, "-name", "frozen-smoke",
		"-systems", "B", "-format", "json,md", "-queries-json", queriesPath,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run(queries-json) = %d\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{
		"query_mode=frozen-json",
		"evaluated queries are NOT dataset queries",
		"wrote " + filepath.Join(outDir, "frozen-smoke.json"),
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
	raw, err := os.ReadFile(filepath.Join(outDir, "frozen-smoke.json"))
	if err != nil {
		t.Fatalf("read json report: %v", err)
	}
	var report evals.Report
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode json report: %v", err)
	}
	if report.Metadata.QueryMode != evals.QueryModeFrozenJSON || report.Metadata.QueriesJSON == nil {
		t.Fatalf("metadata query override = %+v / %+v", report.Metadata.QueryMode, report.Metadata.QueriesJSON)
	}
	if report.Metadata.QueriesJSON.Model != "generator-model" || report.Metadata.QueriesJSON.Path != queriesPath || report.Metadata.QueriesJSON.SHA256 == "" {
		t.Fatalf("queries_json metadata = %+v", report.Metadata.QueriesJSON)
	}
	md, err := os.ReadFile(filepath.Join(outDir, "frozen-smoke.md"))
	if err != nil {
		t.Fatalf("read md report: %v", err)
	}
	for _, want := range []string{"frozen JSON override", "query_mode=frozen-json", "evaluated queries are NOT the dataset queries"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}

	// Without the flag the metadata keeps the pre-existing shape.
	plainOut := filepath.Join(t.TempDir(), "plain")
	stdout.Reset()
	stderr.Reset()
	code = run([]string{
		"-cases", casesPath, "-out", plainOut, "-name", "plain-smoke",
		"-systems", "B", "-format", "json",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run(no override) = %d\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
	}
	plainRaw, err := os.ReadFile(filepath.Join(plainOut, "plain-smoke.json"))
	if err != nil {
		t.Fatalf("read plain json report: %v", err)
	}
	if strings.Contains(string(plainRaw), `"query_mode"`) || strings.Contains(string(plainRaw), `"queries_json"`) {
		t.Fatalf("plain report unexpectedly contains query override metadata:\n%s", plainRaw)
	}

	for _, tc := range []struct {
		name    string
		content string
		wantErr string
	}{
		{"invalid json", `{"queries":`, "decode queries JSON"},
		{"missing case", `{"queries":{"other":"PostgreSQL"}}`, "missing query overrides"},
		{"unknown case", `{"queries":{"cli-memory-es":"PostgreSQL","extra":"x"}}`, "unknown query override case ids"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			badPath := filepath.Join(t.TempDir(), "bad.json")
			if err := os.WriteFile(badPath, []byte(tc.content), 0o644); err != nil {
				t.Fatalf("write bad queries file: %v", err)
			}
			var out, errBuf bytes.Buffer
			code := run([]string{
				"-cases", casesPath, "-out", filepath.Join(t.TempDir(), "out"), "-name", "bad",
				"-systems", "B", "-format", "json", "-queries-json", badPath,
			}, &out, &errBuf)
			if code == 0 {
				t.Fatalf("run(bad queries) = 0, want nonzero\nstdout=%s", out.String())
			}
			if !strings.Contains(errBuf.String(), tc.wantErr) {
				t.Fatalf("stderr = %q, want substring %q", errBuf.String(), tc.wantErr)
			}
		})
	}
}
