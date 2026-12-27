// Package memoryagentbench implements the retrieval-only MemoryAgentBench
// audition harness (LME(S*) and FactConsolidation SH/MH).
package memoryagentbench

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const (
	// DatasetSource is the upstream Hugging Face dataset repository.
	DatasetSource = "ai-hyz/MemoryAgentBench"
	// DatasetRevision is the pinned Hugging Face repository revision.
	DatasetRevision = "7ea066982b140a19337e17e60d45d4076e042faf"
	// DatasetLicense is the dataset license declared on Hugging Face.
	DatasetLicense = "MIT"
	// DatasetBaseURL is the pinned raw file base URL.
	DatasetBaseURL = "https://huggingface.co/datasets/ai-hyz/MemoryAgentBench/resolve/" + DatasetRevision + "/"

	// LMEAccurateRetrievalFile is the split file holding longmemeval_s*.
	LMEAccurateRetrievalFile = "data/Accurate_Retrieval-00000-of-00001.parquet"
	// LMEAccurateRetrievalSHA256 is the pinned SHA-256 of that parquet file.
	LMEAccurateRetrievalSHA256 = "56c3cd80fb6731a3e53cd1a6be3148f54df60ff2d290ee50e28f8acebf9655c1"
	// LMEAccurateRetrievalBytes is the pinned byte size of that parquet file.
	LMEAccurateRetrievalBytes = 20024386

	// FCConflictResolutionFile is the split file holding FactConsolidation.
	FCConflictResolutionFile = "data/Conflict_Resolution-00000-of-00001.parquet"
	// FCConflictResolutionSHA256 is the pinned SHA-256 of that parquet file.
	FCConflictResolutionSHA256 = "24d5c3f09ce0ce15625cb9f8a98f44f0d864ca6c94d7b4ad04eb697ca3a5ff45"
	// FCConflictResolutionBytes is the pinned byte size of that parquet file.
	FCConflictResolutionBytes = 1491588

	// ExtractedLMEFile is the deterministic stdlib-readable cache extracted from
	// the Accurate_Retrieval parquet (longmemeval_s* rows).
	ExtractedLMEFile = "extracted/lme_s_star.jsonl"
	// ExtractedLMESHA256 is the pinned SHA-256 of the extracted LME cache.
	ExtractedLMESHA256 = "dfc4448f305edf941d36dd7e40739dbfa8691fa06ff6620423618fdb00093f7b"

	// ExtractedFCFile is the deterministic stdlib-readable cache extracted from
	// the Conflict_Resolution parquet (6k/32k SH/MH rows).
	ExtractedFCFile = "extracted/factconsolidation.jsonl"
	// ExtractedFCSHA256 is the pinned SHA-256 of the extracted FC cache.
	ExtractedFCSHA256 = "2dd6abe188e48e63439da1d60471f969189d511132dbac2f37272531cf9bc89e"

	// MQuAKERepo is the upstream MQuAKE repository used only for deterministic
	// FactConsolidation ground-truth resolution.
	MQuAKERepo = "princeton-nlp/MQuAKE"
	// MQuAKECommit is the pinned MQuAKE commit.
	MQuAKECommit = "fb43dadc2d8cd19d08ce81c63d957b59deb3f3cd"
	// MQuAKEFile is one of the two pinned MQuAKE files.
	MQuAKEFile = "MQuAKE-CF.json"
	// MQuAKEFileSHA256 is the pinned SHA-256 of MQuAKE-CF.json.
	MQuAKEFileSHA256 = "fbf1ab9e5243e52da429f7636990096ae0b5f8fbf60f1d4d3a4bf0c9214cd6ea"
	// MQuAKE3KFile is the second pinned MQuAKE file.
	MQuAKE3KFile = "MQuAKE-CF-3k-v2.json"
	// MQuAKE3KFileSHA256 is the pinned SHA-256 of MQuAKE-CF-3k-v2.json.
	MQuAKE3KFileSHA256 = "f82091cbb668cef8f2537f79f1768af1840184450b347ff8c344336090ddc71e"
)

// FilePin identifies one pinned input file.
type FilePin struct {
	Path   string `json:"path"`
	Source string `json:"source"`
	URL    string `json:"url,omitempty"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// LMETurn is one turn in a longmemeval_s* session.
type LMETurn struct {
	Content   string `json:"content"`
	HasAnswer bool   `json:"has_answer"`
	Role      string `json:"role"`
}

// LMESession is one shared dialogue session from the row's full context.
type LMESession struct {
	Date  string    `json:"date"`
	Turns []LMETurn `json:"turns"`
}

// LMERow is one longmemeval_s* dialogue row. ContextSessions is the full
// shared dialogue (including distractors) ingested once per dialogue;
// HaystackSessions is indexed by question and lists the question's gold
// sessions (subsets of the full context).
type LMERow struct {
	Source           string        `json:"source"`
	QAPairIDs        []string      `json:"qa_pair_ids"`
	QuestionIDs      []string      `json:"question_ids"`
	QuestionTypes    []string      `json:"question_types"`
	Questions        []string      `json:"questions"`
	Answers          [][]string    `json:"answers"`
	HaystackSessions [][][]LMETurn `json:"haystack_sessions"`
	ContextSessions  []LMESession  `json:"context_sessions"`
}

// LMEGoldMap maps each question's gold sessions to indices in the shared
// ContextSessions and lists the gold turn identities (has_answer=true).
type LMEGoldMap struct {
	Sessions [][]int
	Turns    [][]string
}

func lmeSessionKey(turns []LMETurn) string {
	var b strings.Builder
	for _, t := range turns {
		b.WriteString(strconv.Itoa(len(t.Role)))
		b.WriteByte(':')
		b.WriteString(t.Role)
		b.WriteString(strconv.Itoa(len(t.Content)))
		b.WriteByte(':')
		b.WriteString(t.Content)
	}
	return b.String()
}

// BuildLMEGoldMap maps every answer-bearing gold session to its unique shared
// context session and emits stable lme-r<row>-s<session>-t<turn> identities.
func BuildLMEGoldMap(rowIdx int, row LMERow) (LMEGoldMap, error) {
	ctxIndex := make(map[string][]int, len(row.ContextSessions))
	for si, sess := range row.ContextSessions {
		key := lmeSessionKey(sess.Turns)
		ctxIndex[key] = append(ctxIndex[key], si)
	}
	out := LMEGoldMap{
		Sessions: make([][]int, len(row.Questions)),
		Turns:    make([][]string, len(row.Questions)),
	}
	for g := range row.Questions {
		if g >= len(row.HaystackSessions) {
			return LMEGoldMap{}, fmt.Errorf("row %d group %d missing haystack sessions", rowIdx, g)
		}
		for _, gs := range row.HaystackSessions[g] {
			hasAnswer := false
			for _, t := range gs {
				if t.HasAnswer {
					hasAnswer = true
					break
				}
			}
			if !hasAnswer {
				continue
			}
			hits := ctxIndex[lmeSessionKey(gs)]
			if len(hits) != 1 {
				return LMEGoldMap{}, fmt.Errorf("row %d group %d gold session maps to %d context sessions", rowIdx, g, len(hits))
			}
			si := hits[0]
			out.Sessions[g] = append(out.Sessions[g], si)
			for ti, t := range gs {
				if !t.HasAnswer {
					continue
				}
				if ti >= len(row.ContextSessions[si].Turns) || row.ContextSessions[si].Turns[ti].Content != t.Content || row.ContextSessions[si].Turns[ti].Role != t.Role {
					return LMEGoldMap{}, fmt.Errorf("row %d group %d gold turn %d does not match context session %d", rowIdx, g, ti, si)
				}
				out.Turns[g] = append(out.Turns[g], LMETurnID(rowIdx, si, ti))
			}
		}
	}
	return out, nil
}

// LMETurnID is the stable identity assigned to one ingested context turn.
func LMETurnID(rowIdx, sessionIdx, turnIdx int) string {
	return fmt.Sprintf("lme-r%d-s%d-t%d", rowIdx, sessionIdx, turnIdx)
}

// FCQuestion is one question from a FactConsolidation row.
type FCQuestion struct {
	QAPairID string   `json:"qa_pair_id"`
	Question string   `json:"question"`
	Gold     []string `json:"gold"`
}

// FCFact is one numbered fact in a FactConsolidation context.
type FCFact struct {
	Serial   int    `json:"serial"`
	Sentence string `json:"sentence"`
}

// FCRow is one FactConsolidation row (6k or 32k, SH or MH).
type FCRow struct {
	Source      string       `json:"source"`
	QAPairIDs   []string     `json:"qa_pair_ids"`
	Questions   []string     `json:"questions"`
	Answers     [][]string   `json:"answers"`
	Context     string       `json:"context"`
	Facts       []FCFact     `json:"-"`
	QuestionsFC []FCQuestion `json:"-"`
}

// ParseFacts parses a FactConsolidation context into numbered facts.
func ParseFacts(context string) ([]FCFact, error) {
	lines := strings.Split(strings.ReplaceAll(context, "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "Here is a list of facts:" {
		return nil, errors.New("factconsolidation: context must start with 'Here is a list of facts:'")
	}
	facts := make([]FCFact, 0, len(lines)-1)
	seen := make(map[int]bool, len(lines)-1)
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		dot := strings.Index(trimmed, ". ")
		if dot <= 0 {
			return nil, fmt.Errorf("factconsolidation: malformed fact line %q", trimmed)
		}
		serial, err := strconv.Atoi(trimmed[:dot])
		if err != nil {
			return nil, fmt.Errorf("factconsolidation: invalid serial in %q: %w", trimmed, err)
		}
		if seen[serial] {
			return nil, fmt.Errorf("factconsolidation: duplicate fact serial %d", serial)
		}
		seen[serial] = true
		facts = append(facts, FCFact{Serial: serial, Sentence: strings.TrimSpace(trimmed[dot+2:])})
	}
	return facts, nil
}

// VerifyFileSHA256 checks one file's size and SHA-256 against the pinned pin.
func VerifyFileSHA256(path, expectedSHA string, expectedBytes int64) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, err
	}
	if expectedBytes > 0 && n != expectedBytes {
		return n, fmt.Errorf("%s: size %d bytes, want %d", path, n, expectedBytes)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != expectedSHA {
		return n, fmt.Errorf("%s: sha256 %s, want %s", path, got, expectedSHA)
	}
	return n, nil
}

// LoadLMERows verifies the extracted longmemeval_s* JSONL SHA-256 and decodes
// its rows.
func LoadLMERows(path, expectedSHA string) ([]LMERow, error) {
	if _, err := VerifyFileSHA256(path, expectedSHA, 0); err != nil {
		return nil, fmt.Errorf("memoryagentbench: lme dataset: %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows := make([]LMERow, 0, 5)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 64*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var row LMERow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, fmt.Errorf("memoryagentbench: lme line %d: %w", lineNo, err)
		}
		if err := validateLMERow(row); err != nil {
			return nil, fmt.Errorf("memoryagentbench: lme line %d: %w", lineNo, err)
		}
		rows = append(rows, row)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("memoryagentbench: lme dataset is empty")
	}
	return rows, nil
}

func validateLMERow(row LMERow) error {
	n := len(row.Questions)
	if n == 0 {
		return errors.New("row has no questions")
	}
	if len(row.Answers) != n || len(row.QAPairIDs) != n || len(row.QuestionIDs) != n || len(row.QuestionTypes) != n {
		return errors.New("question metadata arrays have inconsistent lengths")
	}
	if len(row.HaystackSessions) != n {
		return fmt.Errorf("haystack_sessions groups %d, want %d (one per question)", len(row.HaystackSessions), n)
	}
	if len(row.ContextSessions) == 0 {
		return errors.New("context_sessions is empty")
	}
	return nil
}

// LoadFCRows verifies the extracted FactConsolidation JSONL SHA-256 and
// decodes its rows, parsing facts and question records.
func LoadFCRows(path, expectedSHA string) ([]FCRow, error) {
	if _, err := VerifyFileSHA256(path, expectedSHA, 0); err != nil {
		return nil, fmt.Errorf("memoryagentbench: fc dataset: %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows := make([]FCRow, 0, 4)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var row FCRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, fmt.Errorf("memoryagentbench: fc line %d: %w", lineNo, err)
		}
		if err := finalizeFCRow(&row); err != nil {
			return nil, fmt.Errorf("memoryagentbench: fc line %d: %w", lineNo, err)
		}
		rows = append(rows, row)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("memoryagentbench: fc dataset is empty")
	}
	return rows, nil
}

func finalizeFCRow(row *FCRow) error {
	n := len(row.Questions)
	if n == 0 {
		return errors.New("row has no questions")
	}
	if len(row.Answers) != n || len(row.QAPairIDs) != n {
		return errors.New("question metadata arrays have inconsistent lengths")
	}
	facts, err := ParseFacts(row.Context)
	if err != nil {
		return err
	}
	row.Facts = facts
	row.QuestionsFC = make([]FCQuestion, n)
	for i := 0; i < n; i++ {
		row.QuestionsFC[i] = FCQuestion{QAPairID: row.QAPairIDs[i], Question: row.Questions[i], Gold: row.Answers[i]}
	}
	return nil
}

// ExtractCommand documents the exact one-time extraction of the parquet rows
// into the stdlib-readable JSONL caches. It operates outside the repository.
const ExtractCommand = `python3 -m venv /tmp/opencode/memoryagentbench/venv &&
/tmp/opencode/memoryagentbench/venv/bin/pip install pyarrow &&
/tmp/opencode/memoryagentbench/venv/bin/python - <<'PY'
import pyarrow.parquet as pq, json
raw='/tmp/opencode/openlore-bench/memoryagentbench/raw/'
out='/tmp/opencode/openlore-bench/memoryagentbench/extracted/'
t=pq.read_table(raw+'Accurate_Retrieval.parquet')
with open(out+'lme_s_star.jsonl','w',encoding='utf-8') as f:
    for r in t.to_pylist():
        md=r['metadata'] or {}
        if md.get('source')!='longmemeval_s*': continue
        import ast
        ctx=ast.literal_eval(r['context'])
        context_sessions=[{'date':ctx[i],'turns':[{'role':t['role'],'content':t['content']} for t in ctx[i+1]]} for i in range(0,len(ctx),2)]
        f.write(json.dumps({'source':md['source'],'qa_pair_ids':md['qa_pair_ids'],
            'question_ids':md['question_ids'],'question_types':md['question_types'],
            'questions':r['questions'],'answers':r['answers'],
            'haystack_sessions':md['haystack_sessions'],
            'context_sessions':context_sessions}, ensure_ascii=False)+'\n')
t=pq.read_table(raw+'Conflict_Resolution.parquet')
with open(out+'factconsolidation.jsonl','w',encoding='utf-8') as f:
    for r in t.to_pylist():
        md=r['metadata'] or {}; src=md.get('source','')
        if src not in ('factconsolidation_sh_6k','factconsolidation_sh_32k',
                       'factconsolidation_mh_6k','factconsolidation_mh_32k'): continue
        f.write(json.dumps({'source':src,'qa_pair_ids':md['qa_pair_ids'],
            'questions':r['questions'],'answers':r['answers'],
            'context':r['context']}, ensure_ascii=False)+'\n')
PY`
