package locomoconv

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, name string, v any) (string, string) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	sum := sha256.Sum256(data)
	return path, hex.EncodeToString(sum[:])
}

func syntheticDialog() []map[string]any {
	conv := map[string]any{
		"session_1_date_time": "1:00 pm on 1 May 2023",
		"session_1": []map[string]any{
			{"speaker": "A", "dia_id": "D1:1", "text": "alpha turn one"},
			{"speaker": "B", "dia_id": "D1:2", "text": "beta turn two"},
		},
		"session_2_date_time": "2:00 pm on 2 May 2023",
		"session_2": []map[string]any{
			{"speaker": "A", "dia_id": "D2:1", "text": "gamma turn one"},
		},
	}
	qa := []map[string]any{
		{
			"question": "base q1", "category": 1, "evidence": []string{"D1:1", "D1:2"},
			"dialog_query": "dialog q1", "implicit_query": "implicit q1",
			"counterfactual_query": "counterfactual q1",
			"supportive_memory":    []map[string]any{{"dia_id": "D2:1"}},
		},
		{
			"question": "base q2", "category": 2, "evidence": []string{"D30:05"},
			"dialog_query": "dialog q2", "implicit_query": "implicit q2",
			"counterfactual_query": "counterfactual q2",
		},
		{
			"question": "adversarial q", "category": 5, "evidence": []string{},
			"dialog_query": "dialog q3", "implicit_query": "implicit q3",
		},
	}
	return []map[string]any{{"sample_id": "conv-1", "conversation": conv, "qa": qa}}
}

func syntheticClusters() []map[string]any {
	return []map[string]any{
		{
			"sample_idx": 0, "cluster_id": "S0_C0", "member_q_idxs": []int{0, 1},
			"gold_dia_ids": []string{"D1:1", "D2:1"}, "composed_query": "composed q1",
		},
	}
}

func TestLoadDatasetSyntheticSelectionAndResolution(t *testing.T) {
	dialogPath, dialogSHA := writeFixture(t, "locomo10_dialog.json", syntheticDialog())
	multimemPath, multimemSHA := writeFixture(t, "locomo10_multimem_full.json", syntheticClusters())

	ds, err := LoadDataset(dialogPath, multimemPath, dialogSHA, multimemSHA)
	if err != nil {
		t.Fatalf("LoadDataset: %v", err)
	}
	if len(ds.Conversations) != 1 || len(ds.Clusters) != 1 {
		t.Fatalf("loaded conversations=%d clusters=%d, want 1/1", len(ds.Conversations), len(ds.Clusters))
	}
	conv := ds.Conversations[0]
	if conv.SampleID != "conv-1" || len(conv.Sessions) != 2 {
		t.Fatalf("unexpected conversation: %+v", conv)
	}
	if conv.Sessions[0].Turns[0].DiaID != "D1:1" || conv.Sessions[1].Turns[0].DiaID != "D2:1" {
		t.Fatalf("unexpected turn order: %+v", conv.Sessions)
	}
	// Expected query counts: dialog 3 (including category 5), implicit 3,
	// counterfactual 2 (category 5 has no counterfactual rewrite), composed 1.
	byStyle := map[string][]Query{}
	for _, q := range ds.Queries {
		byStyle[q.Style] = append(byStyle[q.Style], q)
	}
	wantCounts := map[string]int{StyleDialog: 3, StyleImplicit: 3, StyleCounterfactual: 2, StyleComposed: 1}
	for style, want := range wantCounts {
		if got := len(byStyle[style]); got != want {
			t.Fatalf("style %s queries = %d, want %d", style, got, want)
		}
	}
	if byStyle[StyleComposed][0].QueryID != "S0_C0" || byStyle[StyleComposed][0].Text != "composed q1" {
		t.Fatalf("unexpected composed query: %+v", byStyle[StyleComposed][0])
	}
	if byStyle[StyleDialog][0].SampleID != "conv-1" || byStyle[StyleDialog][0].Category != 1 {
		t.Fatalf("unexpected dialog query: %+v", byStyle[StyleDialog][0])
	}
	if len(conv.QA[0].SupportiveMemory) != 1 || conv.QA[0].SupportiveMemory[0].DiaID != "D2:1" {
		t.Fatalf("supportive_memory not parsed: %+v", conv.QA[0].SupportiveMemory)
	}
	diaIDs := conv.DiaIDSet()
	if _, ok := diaIDs["D1:2"]; !ok {
		t.Fatalf("DiaIDSet missing D1:2: %v", diaIDs)
	}
	if _, ok := diaIDs["D30:5"]; ok {
		t.Fatalf("DiaIDSet unexpectedly has D30:5")
	}
}

func TestLoadDatasetRejectsSHAMismatchAndBadShape(t *testing.T) {
	dialogPath, _ := writeFixture(t, "locomo10_dialog.json", syntheticDialog())
	multimemPath, multimemSHA := writeFixture(t, "locomo10_multimem_full.json", syntheticClusters())
	if _, err := LoadDataset(dialogPath, multimemPath, strings.Repeat("0", 64), multimemSHA); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("expected sha256 mismatch error, got %v", err)
	}

	bad := []map[string]any{{"sample_id": "", "conversation": map[string]any{}, "qa": []any{}}}
	badPath, badSHA := writeFixture(t, "bad.json", bad)
	goodMulti, goodMultiSHA := writeFixture(t, "multi.json", syntheticClusters())
	if _, err := LoadDataset(badPath, goodMulti, badSHA, goodMultiSHA); err == nil {
		t.Fatalf("expected bad shape error")
	}

	badClusters := []map[string]any{{"sample_idx": 9, "cluster_id": "S9_C0", "gold_dia_ids": []string{"D1:1"}, "composed_query": "x"}}
	badMultiPath, badMultiSHA := writeFixture(t, "bad_multi.json", badClusters)
	if _, err := LoadDataset(dialogPath, badMultiPath, shaOfFile(t, dialogPath), badMultiSHA); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("expected out-of-range cluster error, got %v", err)
	}
}

func shaOfFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
