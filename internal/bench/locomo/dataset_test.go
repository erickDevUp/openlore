package locomo

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testFileSHA(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %q: %v", path, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestSplitAndCanonicalizeEvidenceTokens(t *testing.T) {
	cases := []struct {
		raw       string
		wantSplit []string
	}{
		{raw: "D8:6; D9:17", wantSplit: []string{"D8:6", "D9:17"}},
		{raw: "D9:1 D4:4 D4:6", wantSplit: []string{"D9:1", "D4:4", "D4:6"}},
		{raw: "D30:05", wantSplit: []string{"D30:05"}},
		{raw: " D1:1 ;; D2:2  ", wantSplit: []string{"D1:1", "D2:2"}},
		{raw: ";", wantSplit: nil},
	}
	for _, tc := range cases {
		got := SplitEvidenceTokens(tc.raw)
		if len(got) == 0 && len(tc.wantSplit) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.wantSplit) {
			t.Errorf("SplitEvidenceTokens(%q) = %v, want %v", tc.raw, got, tc.wantSplit)
		}
	}

	canonical := []struct {
		token string
		want  string
		ok    bool
	}{
		{token: "D1:1", want: "D1:1", ok: true},
		{token: "D30:05", want: "D30:5", ok: true},
		{token: "D02:01", want: "D2:1", ok: true},
		{token: "D10:19", want: "D10:19", ok: true},
		{token: "D", want: "D", ok: false},
		{token: "D:11:26", want: "D:11:26", ok: false},
		{token: "d1:1", want: "d1:1", ok: false},
		{token: "D1:1:1", want: "D1:1:1", ok: false},
	}
	for _, tc := range canonical {
		got, ok := CanonicalizeEvidenceToken(tc.token)
		if got != tc.want || ok != tc.ok {
			t.Errorf("CanonicalizeEvidenceToken(%q) = (%q, %t), want (%q, %t)", tc.token, got, ok, tc.want, tc.ok)
		}
	}
}

func TestResolveEvidence(t *testing.T) {
	diaIDs := map[string]struct{}{
		"D1:1": {}, "D1:2": {}, "D2:1": {}, "D4:4": {}, "D8:6": {}, "D9:1": {}, "D9:17": {}, "D30:5": {},
	}
	refs, unresolved := ResolveEvidence(
		[]string{"D8:6; D9:17", "D9:1 D4:4 D4:6", "D30:05", "D1:1", "D01:01"},
		diaIDs,
	)
	wantRefs := []string{"D8:6", "D9:17", "D9:1", "D4:4", "D30:5", "D1:1"}
	if !reflect.DeepEqual(refs, wantRefs) {
		t.Fatalf("refs = %v, want %v", refs, wantRefs)
	}
	wantUnresolved := []UnresolvedToken{
		{Token: "D4:6", Reason: "not found in conversation turns"},
	}
	if !reflect.DeepEqual(unresolved, wantUnresolved) {
		t.Fatalf("unresolved = %+v, want %+v", unresolved, wantUnresolved)
	}

	refs, unresolved = ResolveEvidence([]string{"D10:19", "D", "D:11:26", "D4:36", "D10:19"}, diaIDs)
	if len(refs) != 0 {
		t.Fatalf("refs = %v, want none", refs)
	}
	wantUnresolved = []UnresolvedToken{
		{Token: "D10:19", Reason: "not found in conversation turns"},
		{Token: "D", Reason: "malformed token"},
		{Token: "D:11:26", Reason: "malformed token"},
		{Token: "D4:36", Reason: "not found in conversation turns"},
	}
	if !reflect.DeepEqual(unresolved, wantUnresolved) {
		t.Fatalf("unresolved = %+v, want %+v", unresolved, wantUnresolved)
	}

	refs, unresolved = ResolveEvidence([]string{";", "  "}, diaIDs)
	if len(refs) != 0 || len(unresolved) != 0 {
		t.Fatalf("empty tokens = refs %v unresolved %v, want none", refs, unresolved)
	}
	refs, unresolved = ResolveEvidence(nil, diaIDs)
	if len(refs) != 0 || len(unresolved) != 0 {
		t.Fatalf("nil evidence = refs %v unresolved %v, want none", refs, unresolved)
	}
}

func TestLoadSyntheticFixture(t *testing.T) {
	path := filepath.Join("testdata", "synthetic.json")
	sha := testFileSHA(t, path)
	ds, err := LoadDataset(path, sha)
	if err != nil {
		t.Fatalf("LoadDataset: %v", err)
	}
	if ds.SHA256 != sha {
		t.Fatalf("dataset sha = %q, want %q", ds.SHA256, sha)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat fixture: %v", err)
	}
	if ds.Bytes != info.Size() {
		t.Fatalf("dataset bytes = %d, want %d", ds.Bytes, info.Size())
	}
	if len(ds.Conversations) != 1 {
		t.Fatalf("conversations = %d, want 1", len(ds.Conversations))
	}
	conv := ds.Conversations[0]
	if conv.SampleID != "conv-test" {
		t.Fatalf("sample_id = %q, want conv-test", conv.SampleID)
	}
	if len(conv.Sessions) != 2 {
		t.Fatalf("sessions = %d, want 2", len(conv.Sessions))
	}
	if conv.Sessions[0].Number != 1 || conv.Sessions[0].DateTime != "1:00 pm on 1 May, 2023" {
		t.Fatalf("session[0] = %+v", conv.Sessions[0])
	}
	if conv.Sessions[1].Number != 2 || len(conv.Sessions[1].Turns) != 2 {
		t.Fatalf("session[1] = %+v", conv.Sessions[1])
	}
	if len(conv.QA) != 7 {
		t.Fatalf("qa = %d, want 7", len(conv.QA))
	}
}

func TestLoadDatasetSessionNumericOrder(t *testing.T) {
	body := `[{"sample_id":"conv-order","conversation":{
		"session_10_date_time":"later",
		"session_10":[{"speaker":"A","dia_id":"D10:1","text":"ten"}],
		"session_2_date_time":"earlier",
		"session_2":[{"speaker":"A","dia_id":"D2:1","text":"two"}]
	},"qa":[]}]`
	path := filepath.Join(t.TempDir(), "order.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	ds, err := LoadDataset(path, testFileSHA(t, path))
	if err != nil {
		t.Fatalf("LoadDataset: %v", err)
	}
	sessions := ds.Conversations[0].Sessions
	if len(sessions) != 2 || sessions[0].Number != 2 || sessions[1].Number != 10 {
		t.Fatalf("sessions = %+v, want numeric order 2 then 10", sessions)
	}
}

func TestLoadDatasetValidationErrors(t *testing.T) {
	const goodSession = `"session_1_date_time":"t","session_1":[{"speaker":"A","dia_id":"D1:1","text":"hola"}]`
	cases := []struct {
		name string
		body string
		want string
	}{
		{name: "bad json", body: `{`, want: "decode JSON"},
		{name: "empty array", body: `[]`, want: "no conversations"},
		{name: "missing sample id", body: `[{"conversation":{` + goodSession + `},"qa":[]}]`, want: "sample_id"},
		{
			name: "duplicate sample id",
			body: `[{"sample_id":"dup","conversation":{` + goodSession + `},"qa":[]},` +
				`{"sample_id":"dup","conversation":{` + goodSession + `},"qa":[]}]`,
			want: "duplicate sample_id",
		},
		{
			name: "missing session date",
			body: `[{"sample_id":"s","conversation":{"session_1":[{"speaker":"A","dia_id":"D1:1","text":"hola"}]},"qa":[]}]`,
			want: "missing session_1_date_time",
		},
		{
			name: "no sessions",
			body: `[{"sample_id":"s","conversation":{"speaker_a":"A"},"qa":[]}]`,
			want: "no session_",
		},
		{
			name: "duplicate dia id",
			body: `[{"sample_id":"s","conversation":{"session_1_date_time":"t","session_1":[` +
				`{"speaker":"A","dia_id":"D1:1","text":"a"},{"speaker":"B","dia_id":"D1:1","text":"b"}]},"qa":[]}]`,
			want: "duplicate dia_id",
		},
		{
			name: "missing speaker",
			body: `[{"sample_id":"s","conversation":{"session_1_date_time":"t","session_1":[` +
				`{"speaker":"","dia_id":"D1:1","text":"a"}]},"qa":[]}]`,
			want: "missing speaker",
		},
		{
			name: "missing text",
			body: `[{"sample_id":"s","conversation":{"session_1_date_time":"t","session_1":[` +
				`{"speaker":"A","dia_id":"D1:1","text":"  "}]},"qa":[]}]`,
			want: "missing text",
		},
		{
			name: "missing dia id",
			body: `[{"sample_id":"s","conversation":{"session_1_date_time":"t","session_1":[` +
				`{"speaker":"A","dia_id":"","text":"a"}]},"qa":[]}]`,
			want: "missing dia_id",
		},
		{
			name: "invalid category",
			body: `[{"sample_id":"s","conversation":{` + goodSession + `},"qa":[` +
				`{"question":"q?","category":6,"evidence":["D1:1"]}]}]`,
			want: "invalid category",
		},
		{
			name: "empty question",
			body: `[{"sample_id":"s","conversation":{` + goodSession + `},"qa":[` +
				`{"question":"","category":1,"evidence":["D1:1"]}]}]`,
			want: "missing question",
		},
		{
			name: "evidence wrong type",
			body: `[{"sample_id":"s","conversation":{` + goodSession + `},"qa":[` +
				`{"question":"q?","category":1,"evidence":"D1:1"}]}]`,
			want: "decode JSON",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "dataset.json")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatalf("write fixture: %v", err)
			}
			_, err := LoadDataset(path, testFileSHA(t, path))
			if err == nil {
				t.Fatalf("LoadDataset succeeded, want error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestLoadDatasetSHA256Checks(t *testing.T) {
	path := filepath.Join("testdata", "synthetic.json")
	if _, err := LoadDataset(path, strings.Repeat("0", 64)); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("mismatched sha error = %v, want sha256 mismatch", err)
	}
	if _, err := LoadDataset(path, ""); err == nil || !strings.Contains(err.Error(), "sha256 is required") {
		t.Fatalf("empty sha error = %v, want sha256 required", err)
	}
	if _, err := LoadDataset(filepath.Join(t.TempDir(), "missing.json"), DatasetSHA256); err == nil {
		t.Fatal("missing file: want error")
	}
}
