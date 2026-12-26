package precisionmembench

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func sha256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func writeSyntheticDataset(t *testing.T) (dir string, hashes map[string]string) {
	t.Helper()
	dir = t.TempDir()
	beliefs := []map[string]any{
		{"_id": "b-code-active", "user_id": "test-user", "type": "preference", "canonical_name": "redis", "aliases": []string{"cache"}, "content": "Uses Redis cache", "why_it_matters": "Cache facts", "scope": []string{"domain:code"}, "epistemic_status": "active", "pinned": false, "resolved_at": nil, "superseded_by": nil},
		{"_id": "b-code-pinned", "user_id": "test-user", "type": "decision", "canonical_name": "db", "aliases": []string{"mongo"}, "content": "Uses Mongo DB", "why_it_matters": "Database facts", "scope": []string{"domain:code"}, "epistemic_status": "active", "pinned": true, "resolved_at": nil, "superseded_by": nil},
		{"_id": "b-write", "user_id": "test-user", "type": "preference", "canonical_name": "narrator", "aliases": []string{"prose"}, "content": "Close third person prose", "why_it_matters": "Writing facts", "scope": []string{"domain:writing"}, "epistemic_status": "active", "pinned": false, "resolved_at": nil, "superseded_by": nil},
		{"_id": "b-other", "user_id": "other-user", "type": "preference", "canonical_name": "secret", "aliases": nil, "content": "Other user uses Haskell", "why_it_matters": "Private", "scope": []string{"domain:code"}, "epistemic_status": "active", "pinned": false, "resolved_at": nil, "superseded_by": nil},
		{"_id": "b-superseded", "user_id": "test-user", "type": "decision", "canonical_name": "legacy", "aliases": nil, "content": "Legacy superseded decision", "why_it_matters": "Old", "scope": []string{"domain:code"}, "epistemic_status": "superseded", "pinned": false, "resolved_at": nil, "superseded_by": "b-code-pinned"},
	}
	cases := []map[string]any{
		{"caseId": "c1", "category": "Alias resolution", "description": "redis", "scope": []string{"domain:code"}, "query": "redis cache", "expect": map[string]any{"relevantBeliefs": map[string]any{"shouldOnlyInclude": []string{"b-code-active"}}}},
		{"caseId": "c2", "category": "Scope disambiguation", "description": "writing leak", "scope": []string{"domain:code"}, "query": "narrator prose", "expect": map[string]any{"relevantBeliefs": map[string]any{"shouldOnlyInclude": []string{}, "mustExclude": []string{"b-write"}}}},
		{"caseId": "c3", "category": "Design boundary cases", "description": "empty", "scope": []string{"domain:code"}, "query": "", "expect": map[string]any{"relevantBeliefs": map[string]any{"shouldOnlyInclude": []string{}}}},
		{"caseId": "c4", "category": "Cross-user isolation", "description": "haskell", "scope": []string{"domain:code"}, "query": "haskell", "expect": map[string]any{"relevantBeliefs": map[string]any{"shouldOnlyInclude": []string{}, "mustExclude": []string{"b-other"}}}},
	}
	sessions := []map[string]any{
		{"caseId": "s1", "description": "synthetic session", "turns": []map[string]any{
			{"turnIndex": 0, "label": "establishes", "scope": []string{"domain:code"}, "userMessage": "redis cache", "expect": map[string]any{"relevantBeliefs": map[string]any{"shouldOnlyInclude": []string{"b-code-active"}}}, "createBeliefAtTurn": map[string]any{"_id": "b-new", "user_id": "test-user", "type": "decision", "canonical_name": "parallel", "aliases": []string{"matrix strategy"}, "content": "Parallel tests via matrix", "why_it_matters": "CI", "scope": []string{"domain:code"}, "epistemic_status": "active", "pinned": false, "resolved_at": nil, "superseded_by": nil}},
			{"turnIndex": 1, "label": "re_entry", "scope": []string{"domain:code"}, "userMessage": "parallel tests", "expect": map[string]any{"relevantBeliefs": map[string]any{"shouldOnlyInclude": []string{"b-new"}}, "noiseCheck": map[string]any{"mustNotSurface": []string{"b-code-active"}}}, "updateBeliefAtTurn": map[string]any{"beliefId": "b-new", "addAliases": []string{"sequential"}}},
			{"turnIndex": 2, "label": "enriched", "scope": []string{"domain:code"}, "userMessage": "sequential matrix", "expect": map[string]any{"relevantBeliefs": map[string]any{"shouldOnlyInclude": []string{"b-new"}}}},
		}},
	}
	files := map[string]any{BeliefsFile: beliefs, CasesFile: cases, SessionCasesFile: sessions}
	hashes = make(map[string]string, len(files))
	for name, payload := range files {
		data, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			t.Fatalf("marshal %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		hashes[name] = sha256Bytes(data)
	}
	return dir, hashes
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
		t.Fatalf("build stub: %v\n%s", err, out)
	}
	return bin
}

func TestLoadDatasetVerifiesHashesAndShape(t *testing.T) {
	dir, hashes := writeSyntheticDataset(t)
	ds, err := LoadDataset(dir, hashes)
	if err != nil {
		t.Fatalf("LoadDataset: %v", err)
	}
	if ds.Pinned || len(ds.Beliefs) != 5 || len(ds.Cases) != 4 || ds.SessionTurns != 3 {
		t.Fatalf("dataset = pinned %t beliefs %d cases %d turns %d", ds.Pinned, len(ds.Beliefs), len(ds.Cases), ds.SessionTurns)
	}
	if _, err := LoadDataset(dir, map[string]string{BeliefsFile: strings.Repeat("0", 64)}); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("expected hash mismatch error, got %v", err)
	}
	if _, err := LoadDataset(filepath.Join(dir, "missing"), nil); err == nil {
		t.Fatalf("expected missing dir error")
	}
}

func TestExpectedForbiddenAndScoring(t *testing.T) {
	empty := []string{}
	exp := RelevantExpect{ShouldOnlyInclude: &empty, MustExclude: []string{"b-write"}}
	expected := ExpectedIDs(&exp)
	if len(expected) != 0 {
		t.Fatalf("expected empty, got %v", expected)
	}
	forbidden := ForbiddenIDs(&exp, &TierExpect{MustExclude: []string{"b-code-pinned"}}, &TierExpect{MustExclude: []string{"b-other", "b-write"}}, []string{"b-noise"})
	if len(forbidden) != 4 {
		t.Fatalf("forbidden = %v, want 4 unique", forbidden)
	}

	beliefs := map[string]Belief{
		"b-a":        {ID: "b-a", UserID: "u1", Scope: []string{"domain:code"}, EpistemicStatus: "active"},
		"b-write":    {ID: "b-write", UserID: "u1", Scope: []string{"domain:writing"}, EpistemicStatus: "active"},
		"b-old":      {ID: "b-old", UserID: "u1", Scope: []string{"domain:code"}, EpistemicStatus: "superseded", SupersededBy: ptr("b-a")},
		"b-other":    {ID: "b-other", UserID: "u2", Scope: []string{"domain:code"}, EpistemicStatus: "active"},
		"b-resolved": {ID: "b-resolved", UserID: "u1", Scope: []string{"domain:code"}, EpistemicStatus: "active", ResolvedAt: ptr("2026-01-01T00:00:00Z")},
	}
	includeA := []string{"b-a"}
	res := EvaluateCase("c", "Supersession chain exclusion", "", "", nil, "u1", []string{"domain:code"}, "q", Expectation{Relevant: &RelevantExpect{ShouldOnlyInclude: &includeA}}, []string{"b-a", "b-write", "b-old", "b-other", "b-resolved"}, beliefs, 1.5)
	if res.Passed {
		t.Fatalf("expected case failure, failures=%v", res.Failures)
	}
	if res.Precision == nil || *res.Precision != 0.2 {
		t.Fatalf("precision = %v, want 0.2", res.Precision)
	}
	if res.Recall == nil || *res.Recall != 1 {
		t.Fatalf("recall = %v, want 1", res.Recall)
	}
	if len(res.ScopeViolations) != 1 || res.ScopeViolations[0] != "b-write" {
		t.Fatalf("scope violations = %v", res.ScopeViolations)
	}
	if len(res.SupersededViolations) != 1 || res.SupersededViolations[0] != "b-old" {
		t.Fatalf("superseded violations = %v", res.SupersededViolations)
	}
	if len(res.UserViolations) != 1 || len(res.ResolvedViolations) != 1 {
		t.Fatalf("user/resolved violations = %v / %v", res.UserViolations, res.ResolvedViolations)
	}
	m := SummarizeCases([]CaseResult{res})
	if m.SupersessionChainCases != 1 || m.SupersessionChainPassed != 0 || m.ScopeViolationCases != 1 || m.CrossUserLeakItems != 1 {
		t.Fatalf("summary = %+v", m)
	}

	// Empty retrieved + empty expected -> null precision and recall.
	emptyExp := RelevantExpect{ShouldOnlyInclude: &empty}
	res2 := EvaluateCase("c2", "Design boundary cases", "", "", nil, "u1", []string{"domain:code"}, "", Expectation{Relevant: &emptyExp}, nil, beliefs, 0)
	if res2.Precision != nil || res2.Recall != nil || !res2.Passed {
		t.Fatalf("empty case = prec %v recall %v passed %t failures %v", res2.Precision, res2.Recall, res2.Passed, res2.Failures)
	}
	// Retrieved empty + non-empty expected -> precision 0, recall 0.
	expA := RelevantExpect{ShouldOnlyInclude: &includeA}
	res3 := EvaluateCase("c3", "Alias resolution", "", "", nil, "u1", []string{"domain:code"}, "q", Expectation{Relevant: &expA}, nil, beliefs, 0)
	if res3.Precision == nil || *res3.Precision != 0 || res3.Recall == nil || *res3.Recall != 0 {
		t.Fatalf("empty retrieval = prec %v recall %v", res3.Precision, res3.Recall)
	}
}

func ptr(s string) *string { return &s }

func TestRunWithStubRepeatsAndBrokenSimulation(t *testing.T) {
	dir, hashes := writeSyntheticDataset(t)
	stub := buildStub(t)
	clearLog := filepath.Join(t.TempDir(), "clear.log")
	t.Setenv("STUB_CLEAR_LOG", clearLog)
	t.Setenv("OPENLORE_MODEL_CACHE", t.TempDir())

	cfg := Config{
		OpenLoreBinary: stub,
		DatasetDir:     dir,
		DatasetHashes:  hashes,
		WorkDir:        t.TempDir(),
		Repeats:        2,
		LexicalOnly:    true,
		System:         SystemLexical,
		EngineCommit:   "deadbeef",
	}
	report, err := Run(cfg)
	if err != nil {
		t.Fatalf("Run lexical: %v", err)
	}
	if report.SchemaVersion != SchemaVersion || len(report.Repeats) != 2 || report.Metadata.Engine.System != SystemLexical {
		t.Fatalf("report metadata = %+v", report.Metadata)
	}
	if report.Aggregate.NoiseFloor != 0 {
		t.Fatalf("noise floor = %v, want 0", report.Aggregate.NoiseFloor)
	}
	if report.Repeats[0].SingleTurn.Metrics.Cases != 4 || report.Repeats[0].Session.Metrics.Cases != 3 {
		t.Fatalf("case counts = %d / %d", report.Repeats[0].SingleTurn.Metrics.Cases, report.Repeats[0].Session.Metrics.Cases)
	}
	if report.Repeats[0].SingleTurn.Metrics.Passed != 4 || report.Repeats[0].Session.Metrics.Passed != 3 {
		t.Fatalf("passed = %d / %d failures=%v / %v", report.Repeats[0].SingleTurn.Metrics.Passed, report.Repeats[0].Session.Metrics.Passed,
			report.Repeats[0].SingleTurn.Cases[0].Failures, report.Repeats[0].Session.Cases[0].Failures)
	}
	if report.Repeats[0].Resources.IngestBeliefs != 7 { // 5 base + 1 create + 1 alias update
		t.Fatalf("session ingest total = %d, want 7", report.Repeats[0].Resources.IngestBeliefs)
	}
	if data, err := os.ReadFile(clearLog); err != nil || strings.Count(string(data), "\n") != 2 {
		t.Fatalf("clear log = %q err=%v, want 2 lines", string(data), err)
	}
	md := RenderMarkdown(report)
	if !strings.Contains(md, "PrecisionMemBench retrieval-only audition") || !strings.Contains(md, "Primary metrics by repeat") {
		t.Fatalf("markdown missing expected sections")
	}

	// Broken simulation: ignore tags -> writing belief leaks into code-scope query, other-user too.
	t.Setenv("STUB_IGNORE_TAGS", "true")
	cfg.System = SystemBroken
	cfg.LexicalOnly = false
	broken, err := Run(cfg)
	if err != nil {
		t.Fatalf("Run broken: %v", err)
	}
	bm := broken.Repeats[0].CombinedMetrics
	if bm.ScopeViolationItems == 0 || bm.MustExcludeViolations == 0 || bm.CrossUserLeakItems == 0 {
		t.Fatalf("broken metrics did not register violations: %+v", bm)
	}
}

func TestEvaluateAuditionVerdict(t *testing.T) {
	mk := func(vals map[string]float64, brokenViolations bool) *Report {
		agg := Aggregate{Metrics: map[string]MetricAggregate{}, MaxRuntimeSeconds: 10}
		for _, name := range PrimaryMetrics {
			v := vals[name]
			agg.Metrics[name] = MetricAggregate{Mean: v, Min: v, Max: v}
		}
		rep := RepeatResult{CombinedMetrics: SuiteMetrics{}}
		if brokenViolations {
			rep.CombinedMetrics.MustExcludeViolations = 1
		}
		return &Report{SchemaVersion: SchemaVersion, Aggregate: agg, Repeats: []RepeatResult{rep}}
	}
	mainVals := map[string]float64{"mean_precision": .5, "mean_recall": .8, "pass_rate": .4, "must_exclude_accuracy": .7, "scope_accuracy": .9, "supersession_chain_accuracy": .5, "cross_user_isolation_accuracy": 1}
	lexVals := map[string]float64{"mean_precision": .4, "mean_recall": .7, "pass_rate": .3, "must_exclude_accuracy": .6, "scope_accuracy": .9, "supersession_chain_accuracy": .5, "cross_user_isolation_accuracy": 1}
	brokenVals := map[string]float64{"mean_precision": .3, "mean_recall": .7, "pass_rate": .2, "must_exclude_accuracy": .5, "scope_accuracy": .5, "supersession_chain_accuracy": .5, "cross_user_isolation_accuracy": 0}

	baseline := DefaultPublishedBaselineInfo()
	baseline.Status = "not-reproducible"
	ev := EvaluateAudition(mk(mainVals, false), mk(lexVals, false), mk(brokenVals, true), baseline)
	if ev.MainBeatsLexicalMetrics != 4 || !ev.BrokenGatePassed || ev.Verdict != "gate-only" {
		t.Fatalf("expected gate-only, got %+v", ev)
	}
	baseline.Status = "reproduced"
	ev = EvaluateAudition(mk(mainVals, false), mk(lexVals, false), mk(brokenVals, true), baseline)
	if ev.Verdict != "enter" {
		t.Fatalf("expected enter, got %+v", ev)
	}
	// Only one metric beats lexical -> discard.
	same := map[string]float64{"mean_precision": .4, "mean_recall": .8, "pass_rate": .3, "must_exclude_accuracy": .6, "scope_accuracy": .9, "supersession_chain_accuracy": .5, "cross_user_isolation_accuracy": 1}
	ev = EvaluateAudition(mk(same, false), mk(lexVals, false), mk(brokenVals, true), baseline)
	if ev.Verdict != "discard" {
		t.Fatalf("expected discard, got %+v", ev)
	}
}
