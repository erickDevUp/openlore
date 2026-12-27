package memoryagentbench

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseFacts(t *testing.T) {
	facts, err := ParseFacts("Here is a list of facts:\n0. A is B.\n2. C is D.\n")
	if err != nil {
		t.Fatalf("ParseFacts: %v", err)
	}
	if len(facts) != 2 || facts[0].Serial != 0 || facts[0].Sentence != "A is B." || facts[1].Serial != 2 || facts[1].Sentence != "C is D." {
		t.Fatalf("unexpected facts: %+v", facts)
	}
	if _, err := ParseFacts("0. A is B.\n"); err == nil {
		t.Fatal("expected error without heading")
	}
	if _, err := ParseFacts("Here is a list of facts:\nx. A is B.\n"); err == nil {
		t.Fatal("expected error for invalid serial")
	}
	if _, err := ParseFacts("Here is a list of facts:\n1. A.\n1. B.\n"); err == nil {
		t.Fatal("expected error for duplicate serial")
	}
}

func TestLMEGoldTurnIDs(t *testing.T) {
	row := LMERow{
		Questions:     []string{"q0", "q1"},
		Answers:       [][]string{{"a0"}, {"a1"}},
		QAPairIDs:     []string{"p0", "p1"},
		QuestionIDs:   []string{"i0", "i1"},
		QuestionTypes: []string{"t0", "t1"},
		HaystackSessions: [][][]LMETurn{
			{{{Content: "a", HasAnswer: true}, {Content: "b", HasAnswer: false}}, {{Content: "c", HasAnswer: true}}},
			{{{Content: "d", HasAnswer: false}}},
		},
		ContextSessions: []LMESession{
			{Turns: []LMETurn{{Content: "a"}, {Content: "b"}}},
			{Turns: []LMETurn{{Content: "c"}}},
			{Turns: []LMETurn{{Content: "d"}}},
		},
	}
	if err := validateLMERow(row); err != nil {
		t.Fatalf("validateLMERow: %v", err)
	}
	gold, err := BuildLMEGoldMap(0, row)
	if err != nil {
		t.Fatalf("BuildLMEGoldMap: %v", err)
	}
	got := gold.Turns[0]
	want := []string{"lme-r0-s0-t0", "lme-r0-s1-t0"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("gold turns = %v, want %v", got, want)
	}
	if ids := gold.Turns[1]; len(ids) != 0 {
		t.Fatalf("gold turns group1 = %v, want empty", ids)
	}
	full := lmeIngestedSessions(row, gold, 2, 0, 0)
	for i, ok := range full {
		if !ok {
			t.Fatalf("full run should ingest session %d", i)
		}
	}
	goldOnly := lmeIngestedSessions(row, gold, 1, 1, 0)
	if !goldOnly[0] || !goldOnly[1] || goldOnly[2] {
		t.Fatalf("gold-only ingest selection = %v, want sessions 0 and 1", goldOnly)
	}
	prefixOnly := lmeIngestedSessions(row, gold, 3, 0, 1)
	if !prefixOnly[0] || prefixOnly[1] || prefixOnly[2] {
		t.Fatalf("prefix-only ingest selection = %v, want session 0", prefixOnly)
	}
	if !lmeGoldIngested(gold, 0, goldOnly) || lmeGoldIngested(gold, 0, prefixOnly) {
		t.Fatal("gold ingestion check wrong")
	}
	// Missing answer-bearing gold session must fail loudly.
	row.HaystackSessions[0][0][0].Content = "missing"
	if _, err := BuildLMEGoldMap(0, row); err == nil {
		t.Fatal("expected error for unmapped answer-bearing gold session")
	}
}

func TestFCTruthAndSeedPlan(t *testing.T) {
	dir := t.TempDir()
	mqFile := filepath.Join(dir, "MQuAKE-CF.json")
	mq := []map[string]any{
		{
			"requested_rewrite": []map[string]any{{
				"prompt":      "{} is married to",
				"relation_id": "P1",
				"subject":     "Alice",
				"target_true": map[string]any{"str": "Bob"},
				"target_new":  map[string]any{"str": "Carol"},
			}},
			"questions": []string{"Who is Alice married to?"},
			"single_hops": []map[string]any{{
				"question": "Who is Alice married to?",
				"cloze":    "Alice is married to",
				"answer":   "Bob",
			}},
			"new_single_hops": []map[string]any{{
				"question": "Who is Alice married to?",
				"cloze":    "Alice is married to",
				"answer":   "Carol",
			}},
			"orig": map[string]any{
				"triples":             [][]string{{"Q1", "P1", "Q2"}},
				"triples_labeled":     [][]string{{"Alice", "married to", "Bob"}},
				"new_triples":         [][]string{{"Q1", "P1", "Q3"}},
				"new_triples_labeled": [][]string{{"Alice", "married to", "Carol"}},
			},
		},
	}
	data, err := json.Marshal(mq)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mqFile, data, 0o644); err != nil {
		t.Fatal(err)
	}
	pin := FilePin{Path: mqFile, Source: "test", SHA256: sha256Hex(data)}

	row := FCRow{
		Source:    "factconsolidation_sh_6k",
		QAPairIDs: []string{"q0"},
		Questions: []string{"Who is Alice married to?"},
		Answers:   [][]string{{"Carol"}},
		Context:   "Here is a list of facts:\n0. Alice is married to Bob.\n1. Alice is married to Carol.\n",
	}
	if err := finalizeFCRow(&row); err != nil {
		t.Fatalf("finalizeFCRow: %v", err)
	}
	analysis, err := BuildFCAnalysis([]FCRow{row}, []FilePin{pin})
	if err != nil {
		t.Fatalf("BuildFCAnalysis: %v", err)
	}
	truth := analysis.Truth[row.Source][0]
	if truth.Latest != "Carol" || truth.Status != "match" {
		t.Fatalf("truth = %+v", truth)
	}
	if len(truth.FactIDs) != 1 || truth.FactIDs[0] != 1 {
		t.Fatalf("fact ids = %v, want [1]", truth.FactIDs)
	}
	if len(truth.ForbiddenIDs) != 1 || truth.ForbiddenIDs[0] != 0 {
		t.Fatalf("forbidden ids = %v, want [0]", truth.ForbiddenIDs)
	}
	plan := analysis.Plans["6k"]
	if len(plan.Facts) != 2 || plan.Active != 1 || plan.Superseded != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Facts[0].Status != "superseded" || plan.Facts[0].SupersedesSerial != nil {
		t.Fatalf("plan fact0 = %+v", plan.Facts[0])
	}
	if plan.Facts[1].Status != "active" || plan.Facts[1].SupersedesSerial == nil || *plan.Facts[1].SupersedesSerial != 0 {
		t.Fatalf("plan fact1 = %+v", plan.Facts[1])
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestMetricHelpers(t *testing.T) {
	expected := [][]string{{"a"}, {"b"}}
	returned := [][]string{{""}, {"a"}, {"x"}, {"b"}}
	if got := recallAt(expected, returned, 5); got != 1 {
		t.Fatalf("recallAt(5) = %v, want 1", got)
	}
	if got := recallAt(expected, returned, 2); got != 0.5 {
		t.Fatalf("recallAt(2) = %v, want 0.5", got)
	}
	if allExpectedPresent(expected, returned, 2) {
		t.Fatal("allExpectedPresent(2) should be false")
	}
	if !allExpectedPresent(expected, returned, 10) {
		t.Fatal("allExpectedPresent(10) should be true")
	}
	set := map[string]struct{}{"b": {}}
	if !containsAny(set, []string{"a", "b"}) {
		t.Fatal("containsAny should match")
	}
	if containsAny(set, []string{"a", ""}) {
		t.Fatal("containsAny should not match")
	}
}

func TestDefaultCacheDir(t *testing.T) {
	xdg := filepath.Join(t.TempDir(), "cache")
	t.Setenv("XDG_CACHE_HOME", xdg)
	if got, want := DefaultCacheDir(), filepath.Join(xdg, "openlore-bench", "memoryagentbench"); got != want {
		t.Fatalf("DefaultCacheDir with XDG_CACHE_HOME = %q, want %q", got, want)
	}
	t.Setenv("XDG_CACHE_HOME", "")
	userCache, err := os.UserCacheDir()
	if err == nil && strings.TrimSpace(userCache) != "" {
		want := filepath.Join(userCache, "openlore-bench", "memoryagentbench")
		if got := DefaultCacheDir(); got != want {
			t.Fatalf("DefaultCacheDir without XDG_CACHE_HOME = %q, want %q", got, want)
		}
	}
}

func TestVerifyFileSHA256(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	data := []byte("hello")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if n, err := VerifyFileSHA256(path, sha256Hex(data), int64(len(data))); err != nil || n != int64(len(data)) {
		t.Fatalf("VerifyFileSHA256: n=%d err=%v", n, err)
	}
	if _, err := VerifyFileSHA256(path, "deadbeef", int64(len(data))); err == nil {
		t.Fatal("expected sha mismatch error")
	}
	if _, err := VerifyFileSHA256(path, sha256Hex(data), int64(len(data)+1)); err == nil {
		t.Fatal("expected size mismatch error")
	}
}

func TestLoadFCRows(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fc.jsonl")
	row := map[string]any{
		"source":      "factconsolidation_sh_6k",
		"qa_pair_ids": []string{"q0"},
		"questions":   []string{"Q?"},
		"answers":     [][]string{{"A"}},
		"context":     "Here is a list of facts:\n0. S is A.\n",
	}
	line, _ := json.Marshal(row)
	if err := os.WriteFile(path, append(line, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	rows, err := LoadFCRows(path, sha256Hex(append(line, '\n')))
	if err != nil {
		t.Fatalf("LoadFCRows: %v", err)
	}
	if len(rows) != 1 || len(rows[0].Facts) != 1 || rows[0].Facts[0].Sentence != "S is A." || len(rows[0].QuestionsFC) != 1 {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}
