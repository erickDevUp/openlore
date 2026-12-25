package longmemeval

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"openlore/internal/evals"
)

func makeQuestion(id, questionType string, withEvidence bool) Question {
	sessionID := "s-" + id
	var turns []Turn
	if withEvidence {
		turns = []Turn{{Role: "user", Content: "evidence-" + id, HasAnswer: true}}
	} else {
		turns = []Turn{{Role: "assistant", Content: "filler-" + id}}
	}
	return Question{
		ID:               id,
		Type:             questionType,
		Question:         "Question for " + id,
		QuestionDate:     "2023/05/20 (Sat) 02:21",
		AnswerSessionIDs: []string{sessionID},
		SessionIDs:       []string{sessionID},
		Sessions:         []Session{{ID: sessionID, Date: "2023/05/20", Turns: turns}},
	}
}

func makeFixture(t *testing.T) (path, sha string) {
	t.Helper()
	var questions []rawQuestion
	for ti, questionType := range QuestionTypes {
		for k := 0; k <= 5; k++ {
			id := "test-" + itoa(ti) + "-" + itoa(k)
			if k == 5 {
				id += "_abs"
			}
			sessionIDs := make([]string, 0, 6)
			dates := make([]string, 0, 6)
			sessions := make([][]rawTurn, 0, 6)
			for s := 0; s < 6; s++ {
				sid := id + "-session-" + itoa(s+1)
				sessionIDs = append(sessionIDs, sid)
				dates = append(dates, "2023/05/20")
				content := "filler " + id + " session " + itoa(s+1)
				var has *bool
				if k < 5 {
					marked := false
					switch k {
					case 0, 1, 2:
						if s == 0 {
							content = "evidence-" + id
							marked = true
						}
					case 3:
						if s == 5 {
							content = "evidence-" + id
							marked = true
						}
					case 4:
						if s == 1 || s == 2 {
							content = "evidence-double-" + id
							marked = true
						}
					}
					if marked {
						b := true
						has = &b
					} else {
						b := false
						has = &b
					}
				}
				role := "user"
				if s%2 == 1 {
					role = "assistant"
				}
				sessions = append(sessions, []rawTurn{{Role: role, Content: content, HasAnswer: has}})
			}
			answerSessions := []string{}
			if k < 5 {
				switch k {
				case 0, 1, 2:
					answerSessions = []string{id + "-session-1"}
				case 3:
					answerSessions = []string{id + "-session-6"}
				case 4:
					answerSessions = []string{id + "-session-2"}
				}
			}
			questions = append(questions, rawQuestion{
				QuestionID:        id,
				QuestionType:      questionType,
				Question:          "Question for " + id,
				QuestionDate:      "2023/05/20 (Sat) 02:21",
				AnswerSessionIDs:  answerSessions,
				HaystackSessionID: sessionIDs,
				HaystackDates:     dates,
				HaystackSessions:  sessions,
			})
		}
	}
	data, err := json.MarshalIndent(questions, "", "  ")
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	path = filepath.Join(t.TempDir(), "longmemeval-fixture.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path, sha256Hex(data)
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func testFileSHA(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %q: %v", path, err)
	}
	return sha256Hex(data)
}

func buildStub(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "openlore")
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if _, err := os.Stat(goBin); err != nil {
		goBin = "go"
	}
	cmd := exec.Command(goBin, "build", "-o", bin, "./testdata/stub")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build stub MCP server: %v\n%s", err, out)
	}
	return bin
}

func TestLoadDatasetPinnedHashAndValidation(t *testing.T) {
	fixture, sha := makeFixture(t)

	ds, err := LoadDataset(fixture, sha)
	if err != nil {
		t.Fatalf("LoadDataset: %v", err)
	}
	if len(ds.Questions) != 36 || ds.AbstentionSeen != 6 || ds.SHA256 != sha {
		t.Fatalf("dataset = len %d abstention %d sha %s", len(ds.Questions), ds.AbstentionSeen, ds.SHA256)
	}
	if ds.Pinned {
		t.Fatalf("synthetic override should not mark dataset pinned")
	}

	if _, err := LoadDataset(fixture, strings.Repeat("0", 64)); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("sha mismatch error = %v", err)
	}
	if _, err := LoadDataset(fixture, ""); err == nil || !strings.Contains(err.Error(), DatasetSubsetSHA256) || !strings.Contains(err.Error(), DatasetSourceSHA256) {
		t.Fatalf("pinned mismatch error = %v", err)
	}

	bad := filepath.Join(t.TempDir(), "bad.json")
	badData := []byte(`[{"question_id":"q1","question_type":"single-session-user","question":"q?","answer_session_ids":["s1"],"haystack_session_ids":["s1","s2"],"haystack_dates":["d"],"haystack_sessions":[[{"role":"user","content":"hi"}]]}]`)
	if err := os.WriteFile(bad, badData, 0o644); err != nil {
		t.Fatalf("write bad fixture: %v", err)
	}
	if _, err := LoadDataset(bad, sha256Hex(badData)); err == nil || !strings.Contains(err.Error(), "haystack_session_ids length") {
		t.Fatalf("bad shape error = %v", err)
	}
}

func TestSelectSubsetHashOrderAndValidation(t *testing.T) {
	var questions []Question
	for _, questionType := range QuestionTypes {
		for i := 0; i < 7; i++ {
			questions = append(questions, makeQuestion("id-"+itoa(i)+"-"+questionType, questionType, true))
		}
		questions = append(questions, makeQuestion("abs-"+questionType+"_abs", questionType, false))
	}
	sel, err := SelectSubset(questions)
	if err != nil {
		t.Fatalf("SelectSubset: %v", err)
	}
	if len(sel.Questions) != 30 || sel.AbstentionExcluded != 6 {
		t.Fatalf("selected=%d abstention=%d, want 30/6", len(sel.Questions), sel.AbstentionExcluded)
	}
	for _, questionType := range QuestionTypes {
		var ids []string
		for _, q := range questions {
			if q.Type == questionType && !IsAbstention(q.ID) {
				ids = append(ids, q.ID)
			}
		}
		sort.Slice(ids, func(i, j int) bool {
			hi, hj := SelectionHash(ids[i]), SelectionHash(ids[j])
			if hi != hj {
				return hi < hj
			}
			return ids[i] < ids[j]
		})
		if !reflect.DeepEqual(sel.ByType[questionType], ids[:PerTypeSelect]) {
			t.Fatalf("%s selection = %v, want %v", questionType, sel.ByType[questionType], ids[:PerTypeSelect])
		}
	}

	// A selected non-abstention question without has_answer fails loudly.
	noEvidence := make([]Question, 0, 30)
	for _, questionType := range QuestionTypes {
		for i := 0; i < PerTypeSelect; i++ {
			noEvidence = append(noEvidence, makeQuestion("noev-"+itoa(i)+"-"+questionType, questionType, false))
		}
	}
	if _, err := SelectSubset(noEvidence); err == nil || !strings.Contains(err.Error(), "has_answer == true") {
		t.Fatalf("missing evidence error = %v", err)
	}

	// Fewer than PerTypeSelect candidates fails loudly.
	short := make([]Question, 0, 4)
	for i := 0; i < PerTypeSelect-1; i++ {
		short = append(short, makeQuestion("short-"+itoa(i), QuestionTypes[0], true))
	}
	if _, err := SelectSubset(short); err == nil || !strings.Contains(err.Error(), "non-abstention questions") {
		t.Fatalf("short type error = %v", err)
	}
}

func TestFrozenSelectionVerification(t *testing.T) {
	var questions []Question
	for i, id := range FrozenQuestionIDs {
		questionType := QuestionTypes[i/PerTypeSelect]
		questions = append(questions, makeQuestion(id, questionType, true))
	}
	sel, err := SelectSubset(questions)
	if err != nil {
		t.Fatalf("SelectSubset: %v", err)
	}
	if err := VerifyFrozenSelection(sel); err != nil {
		t.Fatalf("VerifyFrozenSelection: %v", err)
	}
	sel.QuestionIDs[0] = "other"
	if err := VerifyFrozenSelection(sel); err == nil || !strings.Contains(err.Error(), "frozen subset mismatch") {
		t.Fatalf("mutated frozen selection error = %v", err)
	}
}

func TestStubEndToEndAndReports(t *testing.T) {
	stub := buildStub(t)
	fixture, fixtureSHA := makeFixture(t)
	tokenizerPath := filepath.Join("..", "locomo", "testdata", "tiny-qwen-tokenizer.json")
	tokenizerSHA := testFileSHA(t, tokenizerPath)
	workDir := t.TempDir()
	dbLog := filepath.Join(t.TempDir(), "dbs.log")
	t.Setenv("STUB_DB_LOG", dbLog)
	fixedNow := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	report, err := Run(Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  fixtureSHA,
		TokenizerPath:  tokenizerPath,
		WorkDir:        workDir,
		EngineLabel:    "v2-test",
		EngineCommit:   "abc123",
		Now:            func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	entries, err := os.ReadDir(workDir)
	if err != nil {
		t.Fatalf("read work dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("work dir not empty after run: %v", entries)
	}
	dbData, err := os.ReadFile(dbLog)
	if err != nil {
		t.Fatalf("read db log: %v", err)
	}
	dbLines := strings.Fields(strings.TrimSpace(string(dbData)))
	if len(dbLines) != 30 {
		t.Fatalf("db log lines = %d, want 30", len(dbLines))
	}
	seenDB := make(map[string]struct{}, len(dbLines))
	for _, line := range dbLines {
		if !strings.HasPrefix(line, workDir) {
			t.Errorf("db path %q not under work dir %q", line, workDir)
		}
		if _, dup := seenDB[line]; dup {
			t.Errorf("duplicate per-question db path %q", line)
		}
		seenDB[line] = struct{}{}
	}

	if report.SchemaVersion != SchemaVersion {
		t.Fatalf("schema_version = %d, want %d", report.SchemaVersion, SchemaVersion)
	}
	meta := report.Metadata
	if meta.GeneratedAt != "2026-12-23T12:00:00Z" || meta.EngineLabel != "v2-test" || meta.EngineCommit != "abc123" {
		t.Fatalf("metadata label/commit/time = %+v", meta)
	}
	if meta.Caveat != Caveat {
		t.Fatalf("caveat = %q", meta.Caveat)
	}
	if meta.RetrievalMode != RetrievalModeHybrid || meta.LexicalOnly || meta.NoNeighbors || meta.Ablation != "" || meta.ModeNote != HybridModeNote {
		t.Fatalf("retrieval mode metadata = mode %q lexical %t no_neighbors %t ablation %q note %q", meta.RetrievalMode, meta.LexicalOnly, meta.NoNeighbors, meta.Ablation, meta.ModeNote)
	}
	if meta.OpenLoreVersion != "openlore stub-0.1" {
		t.Fatalf("openlore_version = %q", meta.OpenLoreVersion)
	}
	if meta.OpenLoreBinarySHA256 != testFileSHA(t, stub) || len(meta.HarnessBinarySHA256) != 64 {
		t.Fatalf("binary shas = %q / %q", meta.OpenLoreBinarySHA256, meta.HarnessBinarySHA256)
	}
	if meta.Dataset.SHA256 != fixtureSHA || meta.Dataset.Bytes != fileSize(t, fixture) {
		t.Fatalf("dataset metadata = %+v", meta.Dataset)
	}
	if meta.Dataset.Name != DatasetName || meta.Dataset.Source != DatasetSource || meta.Dataset.URL != DatasetURL ||
		meta.Dataset.File != DatasetFile || meta.Dataset.License != DatasetLicense || meta.Dataset.Language != DatasetLanguage {
		t.Fatalf("dataset metadata = %+v", meta.Dataset)
	}
	if meta.TopK != 10 || meta.Limit != 100 || meta.Model.Name != "ibm-granite/granite-embedding-97m-multilingual-r2" {
		t.Fatalf("retrieval metadata = topk %d limit %d model %+v", meta.TopK, meta.Limit, meta.Model)
	}
	if meta.Tokenizer.SHA256 != tokenizerSHA || meta.Tokenizer.Mode != "exact" || meta.Tokenizer.SpecialTokens || meta.Tokenizer.Separator != "newline" {
		t.Fatalf("tokenizer metadata = %+v", meta.Tokenizer)
	}
	wantCounts := Counts{
		QuestionsLoaded:           36,
		QuestionsSelected:         30,
		QuestionTypes:             6,
		SessionsIngested:          180,
		TurnsIngested:             180,
		ExpectedEvidenceTurns:     36,
		CompleteEvidenceQuestions: 30,
		RankingQuestionsScored:    30,
	}
	if meta.Counts != wantCounts {
		t.Fatalf("counts = %+v, want %+v", meta.Counts, wantCounts)
	}
	if meta.Selection.Rule != SelectionRule || meta.Selection.Salt != SelectionSalt ||
		meta.Selection.PerQuestionType != 5 || meta.Selection.QuestionsSelected != 30 ||
		meta.Selection.ExcludedAbstentionCount != 6 || len(meta.Selection.QuestionIDs) != 30 {
		t.Fatalf("selection metadata = %+v", meta.Selection)
	}
	for _, questionType := range QuestionTypes {
		if len(meta.Selection.ByQuestionType[questionType]) != 5 {
			t.Fatalf("selection %s = %v", questionType, meta.Selection.ByQuestionType[questionType])
		}
	}
	if meta.Host.GOOS != runtime.GOOS || meta.Host.GOARCH != runtime.GOARCH {
		t.Fatalf("host = %+v", meta.Host)
	}

	ce := report.CompleteEvidence.Overall
	if ce.Questions != 30 || ce.Five.Hits != 24 || math.Abs(ce.Five.Percent-80) > 1e-9 ||
		ce.Short.Hits != 30 || ce.Short.Percent != 100 || ce.Long.Hits != 30 || ce.Long.Percent != 100 {
		t.Fatalf("complete evidence overall = %+v", ce)
	}
	wantNDCG := (3 + 1/math.Log2(7) + 1/math.Log2(3)) / 5
	wantMRR := (3 + 1.0/6 + 0.5) / 5
	wantRanking := evals.RankingScore{
		RecallAt1:  0.6,
		RecallAt3:  0.8,
		RecallAt10: 1,
		MRR:        wantMRR,
		NDCGAt10:   wantNDCG,
	}
	if !rankingsClose(report.Ranking.Overall.RankingScore, wantRanking) {
		t.Fatalf("ranking overall = %+v, want %+v", report.Ranking.Overall, wantRanking)
	}
	for _, questionType := range QuestionTypes {
		cat, ok := report.CompleteEvidence.ByCategory[questionType]
		if !ok {
			t.Fatalf("missing complete evidence type %s", questionType)
		}
		if cat.Questions != 5 || cat.Five.Hits != 4 || cat.Short.Hits != 5 || cat.Long.Hits != 5 {
			t.Fatalf("complete evidence %s = %+v", questionType, cat)
		}
		rr, ok := report.Ranking.ByQuestionType[questionType]
		if !ok || rr.Questions != 5 || !rankingsClose(rr.RankingMetrics.RankingScore, wantRanking) {
			t.Fatalf("ranking %s = %+v", questionType, rr)
		}
	}
	if report.Latency.Queries != 30 || len(report.Questions) != 30 {
		t.Fatalf("latency queries=%d questions=%d", report.Latency.Queries, len(report.Questions))
	}
	for _, q := range report.Questions {
		switch {
		case strings.HasSuffix(q.QuestionID, "-3"):
			if q.CompleteEvidence.Five || !q.CompleteEvidence.Short || !q.CompleteEvidence.Long {
				t.Fatalf("question %s complete evidence = %+v", q.QuestionID, q.CompleteEvidence)
			}
			if len(q.ExpectedEvidenceTurns) != 1 || len(q.ExpectedEvidenceSessions) != 1 || q.SearchResultsReturned != 6 {
				t.Fatalf("question %s refs=%d/%d returned=%d", q.QuestionID, len(q.ExpectedEvidenceTurns), len(q.ExpectedEvidenceSessions), q.SearchResultsReturned)
			}
		case strings.HasSuffix(q.QuestionID, "-4"):
			if !q.CompleteEvidence.Five || !q.CompleteEvidence.Short || !q.CompleteEvidence.Long {
				t.Fatalf("question %s complete evidence = %+v", q.QuestionID, q.CompleteEvidence)
			}
			if len(q.ExpectedEvidenceTurns) != 2 {
				t.Fatalf("question %s expected evidence turns = %d, want 2", q.QuestionID, len(q.ExpectedEvidenceTurns))
			}
		default:
			if !q.CompleteEvidence.Five || !q.CompleteEvidence.Short || !q.CompleteEvidence.Long {
				t.Fatalf("question %s complete evidence = %+v", q.QuestionID, q.CompleteEvidence)
			}
			if len(q.ExpectedEvidenceTurns) != 1 {
				t.Fatalf("question %s expected evidence turns = %d", q.QuestionID, len(q.ExpectedEvidenceTurns))
			}
		}
		if len(q.ReturnedTop) != 6 || q.ReturnedTop[0].Session == "" || q.ReturnedTop[0].TurnID != "turn-0" || q.ReturnedTop[0].Kind != "memory" {
			t.Fatalf("question %s returned_top10 = %+v", q.QuestionID, q.ReturnedTop)
		}
	}

	jsonPath := filepath.Join(t.TempDir(), "reports", "out.json")
	mdPath := filepath.Join(t.TempDir(), "reports", "out.md")
	if err := WriteReports(report, jsonPath, mdPath); err != nil {
		t.Fatalf("WriteReports: %v", err)
	}
	jsonData, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json report: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(jsonData, &decoded); err != nil {
		t.Fatalf("json report invalid: %v", err)
	}
	for _, key := range []string{"schema_version", "metadata", "complete_evidence", "ranking", "latency", "questions"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("json report missing key %q", key)
		}
	}
	mdData, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read md report: %v", err)
	}
	md := string(mdData)
	for _, want := range []string{
		"# OpenLore LongMemEval-S cleaned retrieval-only diagnostic — v2-test",
		Caveat,
		"abc123",
		meta.OpenLoreBinarySHA256,
		meta.HarnessBinarySHA256,
		"## Fixed subset selection",
		"Selected question_ids:",
		"## Complete evidence — overall",
		"## Complete evidence — by question_type",
		"## Ranking metrics (v1-compatible top-10)",
		"## Latency (`memory_search`)",
		"## Per-question results",
		"single-session-preference",
		"temporal-reasoning",
		"knowledge-update",
		"multi-session",
		"internal/bench/longmemeval/README.md",
		"| five (first 5 results) | 24 | 30 | 80.00% |",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown report missing %q", want)
		}
	}
}

func TestLexicalOnlyStubEndToEnd(t *testing.T) {
	stub := buildStub(t)
	fixture, fixtureSHA := makeFixture(t)
	tokenizerPath := filepath.Join("..", "locomo", "testdata", "tiny-qwen-tokenizer.json")
	workDir := t.TempDir()
	dbLog := filepath.Join(t.TempDir(), "dbs.log")
	clearLog := filepath.Join(t.TempDir(), "clears.log")
	t.Setenv("STUB_DB_LOG", dbLog)
	t.Setenv("STUB_CLEAR_LOG", clearLog)

	report, err := Run(Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  fixtureSHA,
		TokenizerPath:  tokenizerPath,
		WorkDir:        workDir,
		EngineLabel:    "lexical-test",
		LexicalOnly:    true,
	})
	if err != nil {
		t.Fatalf("Run lexical-only: %v", err)
	}
	meta := report.Metadata
	if !meta.LexicalOnly || meta.RetrievalMode != RetrievalModeLexicalOnly || meta.ModeNote != LexicalModeNote {
		t.Fatalf("lexical mode metadata = lexical %t mode %q note %q", meta.LexicalOnly, meta.RetrievalMode, meta.ModeNote)
	}
	if !strings.Contains(meta.Model.Name, "lexical-only") || !strings.Contains(meta.Model.BankMode, "lexical-only") {
		t.Fatalf("lexical model metadata = %+v", meta.Model)
	}
	if report.CompleteEvidence.Overall.Five.Hits != 24 || report.Ranking.Overall.Questions != 30 {
		t.Fatalf("lexical metrics = complete %+v ranking %+v", report.CompleteEvidence.Overall, report.Ranking.Overall)
	}
	clearData, err := os.ReadFile(clearLog)
	if err != nil {
		t.Fatalf("read clear log: %v", err)
	}
	dbData, err := os.ReadFile(dbLog)
	if err != nil {
		t.Fatalf("read db log: %v", err)
	}
	clearLines := strings.Fields(strings.TrimSpace(string(clearData)))
	dbLines := strings.Fields(strings.TrimSpace(string(dbData)))
	if len(clearLines) != 30 || len(dbLines) != 30 {
		t.Fatalf("clear log lines = %d, db log lines = %d, want 30/30", len(clearLines), len(dbLines))
	}
	if !reflect.DeepEqual(clearLines, dbLines) {
		t.Fatalf("clear paths != mcp db paths:\nclear=%v\ndb=%v", clearLines, dbLines)
	}
	mdPath := filepath.Join(t.TempDir(), "lexical.md")
	if err := WriteReports(report, filepath.Join(t.TempDir(), "lexical.json"), mdPath); err != nil {
		t.Fatalf("WriteReports: %v", err)
	}
	mdData, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read lexical md: %v", err)
	}
	md := string(mdData)
	for _, want := range []string{
		"# OpenLore LongMemEval-S cleaned retrieval-only diagnostic — lexical-test",
		"**Mode:** " + LexicalModeNote,
		"Retrieval mode: `lexical-only`",
		"not the hybrid benchmark",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("lexical markdown missing %q", want)
		}
	}
}

func TestNoNeighborsAblationStub(t *testing.T) {
	stub := buildStub(t)
	fixture, fixtureSHA := makeFixture(t)
	tokenizerPath := filepath.Join("..", "locomo", "testdata", "tiny-qwen-tokenizer.json")
	workDir := t.TempDir()
	t.Setenv("STUB_ALLOW_NO_TURN_ID", "1")
	t.Setenv("STUB_REQUIRE_NO_TURN_ID", "1")

	report, err := Run(Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  fixtureSHA,
		TokenizerPath:  tokenizerPath,
		WorkDir:        workDir,
		EngineLabel:    "lexical-no-neighbors-test",
		LexicalOnly:    true,
		NoNeighbors:    true,
	})
	if err != nil {
		t.Fatalf("Run no-neighbors: %v", err)
	}
	meta := report.Metadata
	if !meta.LexicalOnly || !meta.NoNeighbors || meta.Ablation != AblationNoNeighbors || meta.ModeNote != LexicalNoNeighborsModeNote {
		t.Fatalf("ablation metadata = lexical %t no_neighbors %t ablation %q note %q", meta.LexicalOnly, meta.NoNeighbors, meta.Ablation, meta.ModeNote)
	}
	if meta.Rules.IngestMapping != IngestMappingNoNeighbors {
		t.Fatalf("ingest mapping = %q, want no-neighbors mapping", meta.Rules.IngestMapping)
	}
	if report.CompleteEvidence.Overall.Five.Hits != 24 || report.Ranking.Overall.Questions != 30 {
		t.Fatalf("ablation metrics = complete %+v ranking %+v", report.CompleteEvidence.Overall, report.Ranking.Overall)
	}
	for _, q := range report.Questions {
		if len(q.ReturnedTop) == 0 || q.ReturnedTop[0].Session == "" || q.ReturnedTop[0].TurnID != "" {
			t.Fatalf("question %s returned_top10 = %+v, want session with empty turn_id", q.QuestionID, q.ReturnedTop)
		}
	}
	mdPath := filepath.Join(t.TempDir(), "no-neighbors.md")
	if err := WriteReports(report, filepath.Join(t.TempDir(), "no-neighbors.json"), mdPath); err != nil {
		t.Fatalf("WriteReports: %v", err)
	}
	mdData, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read no-neighbors md: %v", err)
	}
	md := string(mdData)
	for _, want := range []string{
		"# OpenLore LongMemEval-S cleaned retrieval-only diagnostic — lexical-no-neighbors-test",
		"**Ablation:** no-neighbors",
		"Ablation: `no-neighbors`",
		"not a normal configuration",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("ablation markdown missing %q", want)
		}
	}
}

func TestHybridNoNeighborsAblationStub(t *testing.T) {
	stub := buildStub(t)
	fixture, fixtureSHA := makeFixture(t)
	tokenizerPath := filepath.Join("..", "locomo", "testdata", "tiny-qwen-tokenizer.json")
	workDir := t.TempDir()
	t.Setenv("STUB_ALLOW_NO_TURN_ID", "1")
	t.Setenv("STUB_REQUIRE_NO_TURN_ID", "1")

	report, err := Run(Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  fixtureSHA,
		TokenizerPath:  tokenizerPath,
		WorkDir:        workDir,
		EngineLabel:    "hybrid-no-neighbors-test",
		NoNeighbors:    true,
	})
	if err != nil {
		t.Fatalf("Run hybrid no-neighbors: %v", err)
	}
	meta := report.Metadata
	if meta.RetrievalMode != RetrievalModeHybrid || meta.LexicalOnly || !meta.NoNeighbors || meta.Ablation != AblationNoNeighbors || meta.ModeNote != NoNeighborsModeNote {
		t.Fatalf("hybrid ablation metadata = mode %q lexical %t no_neighbors %t ablation %q note %q", meta.RetrievalMode, meta.LexicalOnly, meta.NoNeighbors, meta.Ablation, meta.ModeNote)
	}
	if meta.Model.Name != "ibm-granite/granite-embedding-97m-multilingual-r2" || meta.Rules.IngestMapping != IngestMappingNoNeighbors {
		t.Fatalf("hybrid ablation model/mapping = %+v / %q", meta.Model, meta.Rules.IngestMapping)
	}
	if report.CompleteEvidence.Overall.Five.Hits != 24 || report.Ranking.Overall.Questions != 30 {
		t.Fatalf("ablation metrics = complete %+v ranking %+v", report.CompleteEvidence.Overall, report.Ranking.Overall)
	}
	for _, q := range report.Questions {
		if len(q.ReturnedTop) == 0 || q.ReturnedTop[0].Session == "" || q.ReturnedTop[0].TurnID != "" {
			t.Fatalf("question %s returned_top10 = %+v, want session with empty turn_id", q.QuestionID, q.ReturnedTop)
		}
	}
	mdPath := filepath.Join(t.TempDir(), "hybrid-no-neighbors.md")
	if err := WriteReports(report, filepath.Join(t.TempDir(), "hybrid-no-neighbors.json"), mdPath); err != nil {
		t.Fatalf("WriteReports: %v", err)
	}
	mdData, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read hybrid no-neighbors md: %v", err)
	}
	md := string(mdData)
	for _, want := range []string{
		"# OpenLore LongMemEval-S cleaned retrieval-only diagnostic — hybrid-no-neighbors-test",
		"**Ablation:** no-neighbors",
		"Ablation: `no-neighbors`",
		"not a normal configuration",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("hybrid ablation markdown missing %q", want)
		}
	}
}

func TestReadBackMismatchFailsLoudly(t *testing.T) {
	stub := buildStub(t)
	fixture, fixtureSHA := makeFixture(t)
	tokenizerPath := filepath.Join("..", "locomo", "testdata", "tiny-qwen-tokenizer.json")
	t.Setenv("STUB_CORRUPT_READBACK", "1")
	workDir := t.TempDir()
	_, err := Run(Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  fixtureSHA,
		TokenizerPath:  tokenizerPath,
		WorkDir:        workDir,
	})
	if err == nil || !strings.Contains(err.Error(), "read-back content mismatch") {
		t.Fatalf("Run error = %v, want read-back mismatch", err)
	}
	entries, readErr := os.ReadDir(workDir)
	if readErr != nil {
		t.Fatalf("read work dir: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("work dir not cleaned after failed question: %v", entries)
	}
}

func rankingsClose(got, want evals.RankingScore) bool {
	const eps = 1e-9
	return math.Abs(got.RecallAt1-want.RecallAt1) < eps &&
		math.Abs(got.RecallAt3-want.RecallAt3) < eps &&
		math.Abs(got.RecallAt10-want.RecallAt10) < eps &&
		math.Abs(got.MRR-want.MRR) < eps &&
		math.Abs(got.NDCGAt10-want.NDCGAt10) < eps
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %q: %v", path, err)
	}
	return info.Size()
}

func TestPinnedSubsetSelectionWhenConfigured(t *testing.T) {
	dataset := os.Getenv("OPENLORE_BENCH_LONGMEVAL_DATASET")
	if strings.TrimSpace(dataset) == "" {
		t.Skip("set OPENLORE_BENCH_LONGMEVAL_DATASET to verify the pinned 30-question subset selection")
	}
	ds, err := LoadDataset(dataset, "")
	if err != nil {
		t.Fatalf("LoadDataset: %v", err)
	}
	if !ds.Pinned || ds.SHA256 != DatasetSubsetSHA256 || ds.SourceSHA256 != DatasetSourceSHA256 || ds.SubsetSHA256 != DatasetSubsetSHA256 {
		t.Fatalf("pinned metadata = pinned %t sha %s source %s subset %s", ds.Pinned, ds.SHA256, ds.SourceSHA256, ds.SubsetSHA256)
	}
	sel, err := SelectSubset(ds.Questions)
	if err != nil {
		t.Fatalf("SelectSubset: %v", err)
	}
	if err := VerifyFrozenSelection(sel); err != nil {
		t.Fatalf("VerifyFrozenSelection: %v", err)
	}
	if len(ds.Questions) != 30 || sel.AbstentionExcluded != 0 {
		t.Fatalf("questions=%d abstention=%d", len(ds.Questions), sel.AbstentionExcluded)
	}
	sessions, turns, evidence := 0, 0, 0
	for _, q := range sel.Questions {
		sessions += len(q.Sessions)
		for _, session := range q.Sessions {
			turns += len(session.Turns)
		}
		evidence += len(q.EvidenceTurns())
	}
	if sessions != 1463 || turns != 15061 || evidence != 52 {
		t.Fatalf("sessions=%d turns=%d evidence=%d, want 1463/15061/52", sessions, turns, evidence)
	}
}

// Gated real smoke: OPENLORE_BENCH_LONGMEVAL=1 with OPENLORE_BENCH_DATASET,
// OPENLORE_BENCH_TOKENIZER, OPENLORE_BENCH_OPENLORE and a pre-populated
// OPENLORE_MODEL_CACHE. Skipped by default (slow, real model, 15k turns).
func TestRealOpenLoreSmoke(t *testing.T) {
	if os.Getenv("OPENLORE_BENCH_LONGMEVAL") != "1" {
		t.Skip("set OPENLORE_BENCH_LONGMEVAL=1 to run the real LongMemEval smoke test")
	}
	dataset := os.Getenv("OPENLORE_BENCH_DATASET")
	if strings.TrimSpace(dataset) == "" {
		t.Skip("set OPENLORE_BENCH_DATASET to the LongMemEval subset JSON path")
	}
	tokenizer := os.Getenv("OPENLORE_BENCH_TOKENIZER")
	if strings.TrimSpace(tokenizer) == "" {
		t.Skip("set OPENLORE_BENCH_TOKENIZER to the Qwen3-0.6B tokenizer.json path")
	}
	binary := os.Getenv("OPENLORE_BENCH_OPENLORE")
	if strings.TrimSpace(binary) == "" {
		binary = "openlore"
	}
	report, err := Run(Config{
		OpenLoreBinary: binary,
		DatasetPath:    dataset,
		TokenizerPath:  tokenizer,
		EngineLabel:    "real-smoke",
	})
	if err != nil {
		t.Fatalf("real LongMemEval run: %v", err)
	}
	counts := report.Metadata.Counts
	if counts.QuestionsSelected != 30 || counts.SessionsIngested != 1463 || counts.TurnsIngested != 15061 || counts.ExpectedEvidenceTurns != 52 {
		t.Fatalf("unexpected counts: %+v", counts)
	}
	for _, questionType := range QuestionTypes {
		if got := report.CompleteEvidence.ByCategory[questionType].Questions; got != PerTypeSelect {
			t.Fatalf("question_type %s questions = %d, want %d", questionType, got, PerTypeSelect)
		}
	}
}
