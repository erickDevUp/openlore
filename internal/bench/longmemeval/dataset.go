// Package longmemeval implements the additive retrieval-only LongMemEval-S
// cleaned diagnostic: it drives the installed openlore binary as an MCP stdio
// black box over a frozen 30-question subset.
package longmemeval

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

const (
	// DatasetName is the pinned LongMemEval-S cleaned dataset name.
	DatasetName = "longmemeval_s_cleaned"
	// DatasetSource is the upstream Hugging Face dataset repository.
	DatasetSource = "xiaowu0162/longmemeval-cleaned"
	// DatasetURL is the upstream dataset page.
	DatasetURL = "https://huggingface.co/datasets/xiaowu0162/longmemeval-cleaned"
	// DatasetFile is the upstream file name.
	DatasetFile = "longmemeval_s_cleaned.json"
	// DatasetLicense is the upstream license (English only).
	DatasetLicense = "MIT"
	// DatasetLanguage documents the dataset language.
	DatasetLanguage = "English only"

	// DatasetSourceSHA256 is the pinned SHA-256 of the full 500-question
	// source file. The full file is not kept on disk; only the subset is.
	DatasetSourceSHA256 = "d6f21ea9d60a0d56f34a05b609c79c88a451d2ae03597821ea3d5a9678c3a442"
	// DatasetSubsetSHA256 is the pinned SHA-256 of the frozen 30-question
	// subset file used by the benchmark. Never commit the dataset file.
	DatasetSubsetSHA256 = "a424bb884bc4e14d39ab49afb8a76e2e2a0d98a4192a72f328e3112ddbac76ae"

	// SourceQuestionCount is the full source question count.
	SourceQuestionCount = 500
	// SourceAbstentionCount is the full source abstention question count.
	SourceAbstentionCount = 30
	// PerTypeSelect is the number of questions kept per question_type.
	PerTypeSelect = 5
	// SelectionSalt is the prefix hashed with question_id for ranking.
	SelectionSalt = "openlore-lme-v1:"

	// ExcludedAbstentionSuffix marks abstention question_ids.
	ExcludedAbstentionSuffix = "_abs"

	// SelectionRule documents the frozen subset rule.
	SelectionRule = "exclude question_id ending in `_abs` (30 abstention questions in the 500-question source); for each of the six question_types rank non-abstention questions by sha256(\"openlore-lme-v1:\" + question_id) ascending (tie-break question_id ascending) and take the first 5 -> 30 questions total; frozen before any run"
)

// QuestionTypes lists the six scored LongMemEval question types in report order.
var QuestionTypes = []string{
	"single-session-user",
	"single-session-assistant",
	"single-session-preference",
	"temporal-reasoning",
	"knowledge-update",
	"multi-session",
}

// FrozenQuestionIDs is the exact 30-question subset frozen before any run,
// sorted ascending.
var FrozenQuestionIDs = []string{
	"07b6f563", "10d9b85a", "16c90bf4", "18bc8abd", "1c0ddc50",
	"1e043500", "26bdc477", "2ce6a0f2", "4388e9dd", "505af2f5",
	"50635ada", "54026fce", "5809eb10", "5d3d2817", "67e0d0f2",
	"681a1674", "6a27ffc2", "71017276", "75499fd8", "778164c6",
	"8e9d538c", "993da5e2", "ad7109d1", "b0479f84", "b46e15ed",
	"cc5ded98", "fca762bc", "gpt4_e05b82a6", "gpt4_e072b769", "gpt4_fa19884d",
}

// Dataset is the parsed and validated LongMemEval subset.
type Dataset struct {
	Path           string
	SHA256         string
	Bytes          int64
	Pinned         bool
	SourceSHA256   string
	SubsetSHA256   string
	AbstentionSeen int
	Questions      []Question
}

// Question is one LongMemEval question with its haystack sessions.
type Question struct {
	ID               string
	Type             string
	Question         string
	QuestionDate     string
	AnswerSessionIDs []string
	SessionIDs       []string
	Sessions         []Session
}

// Session is one haystack session with its id, date and ordered turns.
type Session struct {
	ID    string
	Date  string
	Turns []Turn
}

// Turn is one conversation turn; HasAnswer marks expected evidence turns.
type Turn struct {
	Role      string
	Content   string
	HasAnswer bool
}

// EvidenceTurn identifies one expected evidence turn.
type EvidenceTurn struct {
	SessionID string
	TurnID    string
	Content   string
}

// EvidenceTurns returns every turn with has_answer == true in session/turn order.
func (q Question) EvidenceTurns() []EvidenceTurn {
	var out []EvidenceTurn
	for _, session := range q.Sessions {
		for j, turn := range session.Turns {
			if !turn.HasAnswer {
				continue
			}
			out = append(out, EvidenceTurn{
				SessionID: session.ID,
				TurnID:    TurnTag(j),
				Content:   turn.Content,
			})
		}
	}
	return out
}

// TurnTag returns the turn_id tag for a zero-based turn index.
func TurnTag(j int) string {
	return fmt.Sprintf("turn-%d", j)
}

// IsAbstention reports whether the question_id is an abstention question.
func IsAbstention(id string) bool {
	return strings.HasSuffix(id, ExcludedAbstentionSuffix)
}

// Selection is the deterministic fixed subset chosen from a dataset.
type Selection struct {
	Questions          []Question
	QuestionIDs        []string
	ByType             map[string][]string
	AbstentionExcluded int
}

type rawQuestion struct {
	QuestionID        string      `json:"question_id"`
	QuestionType      string      `json:"question_type"`
	Question          string      `json:"question"`
	QuestionDate      string      `json:"question_date"`
	AnswerSessionIDs  []string    `json:"answer_session_ids"`
	HaystackSessionID []string    `json:"haystack_session_ids"`
	HaystackDates     []string    `json:"haystack_dates"`
	HaystackSessions  [][]rawTurn `json:"haystack_sessions"`
}

type rawTurn struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	HasAnswer *bool  `json:"has_answer"`
}

// LoadDataset reads a LongMemEval JSON file, verifies its SHA-256, and
// validates its shape. When expectedSHA256 is empty the file must match the
// pinned subset SHA-256 (or the pinned full source SHA-256); any mismatch
// fails loudly. expectedSHA256 exists so tests can load synthetic fixtures;
// the CLI never overrides it.
func LoadDataset(path, expectedSHA256 string) (*Dataset, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("longmemeval: read dataset %q: %w", path, err)
	}
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])

	ds := &Dataset{Path: path, SHA256: actual, Bytes: int64(len(data))}
	if strings.TrimSpace(expectedSHA256) != "" {
		if !strings.EqualFold(actual, expectedSHA256) {
			return nil, fmt.Errorf("longmemeval: dataset %q sha256 mismatch: got %s, want %s", path, actual, expectedSHA256)
		}
		if actual == DatasetSubsetSHA256 {
			ds.Pinned = true
			ds.SourceSHA256 = DatasetSourceSHA256
			ds.SubsetSHA256 = DatasetSubsetSHA256
		} else if actual == DatasetSourceSHA256 {
			ds.Pinned = true
			ds.SourceSHA256 = DatasetSourceSHA256
			ds.SubsetSHA256 = DatasetSubsetSHA256
		}
	} else {
		switch actual {
		case DatasetSubsetSHA256:
			ds.Pinned = true
			ds.SourceSHA256 = DatasetSourceSHA256
			ds.SubsetSHA256 = DatasetSubsetSHA256
		case DatasetSourceSHA256:
			ds.Pinned = true
			ds.SourceSHA256 = DatasetSourceSHA256
			ds.SubsetSHA256 = DatasetSubsetSHA256
		default:
			return nil, fmt.Errorf("longmemeval: dataset %q sha256 mismatch: got %s, want subset %s (or source %s)", path, actual, DatasetSubsetSHA256, DatasetSourceSHA256)
		}
	}

	var raw []rawQuestion
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("longmemeval: dataset %q: decode JSON: %w", path, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("longmemeval: dataset %q: no questions", path)
	}

	seenIDs := make(map[string]struct{}, len(raw))
	types := make(map[string]struct{}, len(QuestionTypes))
	for _, t := range QuestionTypes {
		types[t] = struct{}{}
	}
	questions := make([]Question, 0, len(raw))
	for i, rq := range raw {
		q, err := convertQuestion(rq, types)
		if err != nil {
			return nil, fmt.Errorf("longmemeval: dataset %q: question %d: %w", path, i, err)
		}
		if _, dup := seenIDs[q.ID]; dup {
			return nil, fmt.Errorf("longmemeval: dataset %q: duplicate question_id %q", path, q.ID)
		}
		seenIDs[q.ID] = struct{}{}
		if IsAbstention(q.ID) {
			ds.AbstentionSeen++
		} else if len(q.EvidenceTurns()) == 0 {
			return nil, fmt.Errorf("longmemeval: dataset %q: question %q: non-abstention question has no turn with has_answer == true", path, q.ID)
		}
		questions = append(questions, q)
	}
	ds.Questions = questions
	return ds, nil
}

func convertQuestion(rq rawQuestion, types map[string]struct{}) (Question, error) {
	if strings.TrimSpace(rq.QuestionID) == "" {
		return Question{}, fmt.Errorf("missing or empty question_id")
	}
	if _, ok := types[rq.QuestionType]; !ok {
		return Question{}, fmt.Errorf("question %q: unsupported question_type %q", rq.QuestionID, rq.QuestionType)
	}
	if strings.TrimSpace(rq.Question) == "" {
		return Question{}, fmt.Errorf("question %q: missing question text", rq.QuestionID)
	}
	if len(rq.HaystackSessions) == 0 {
		return Question{}, fmt.Errorf("question %q: no haystack_sessions", rq.QuestionID)
	}
	if len(rq.HaystackSessionID) != len(rq.HaystackSessions) {
		return Question{}, fmt.Errorf("question %q: haystack_session_ids length %d != haystack_sessions length %d", rq.QuestionID, len(rq.HaystackSessionID), len(rq.HaystackSessions))
	}
	if len(rq.HaystackDates) != 0 && len(rq.HaystackDates) != len(rq.HaystackSessions) {
		return Question{}, fmt.Errorf("question %q: haystack_dates length %d != haystack_sessions length %d", rq.QuestionID, len(rq.HaystackDates), len(rq.HaystackSessions))
	}

	sessions := make([]Session, 0, len(rq.HaystackSessions))
	for i, rawSession := range rq.HaystackSessions {
		sessionID := rq.HaystackSessionID[i]
		if strings.TrimSpace(sessionID) == "" {
			return Question{}, fmt.Errorf("question %q: session %d: missing haystack_session_ids entry", rq.QuestionID, i)
		}
		if len(rawSession) == 0 {
			return Question{}, fmt.Errorf("question %q: session %d (%s): no turns", rq.QuestionID, i, sessionID)
		}
		date := ""
		if i < len(rq.HaystackDates) {
			date = rq.HaystackDates[i]
		}
		turns := make([]Turn, 0, len(rawSession))
		for j, rt := range rawSession {
			if strings.TrimSpace(rt.Content) == "" {
				return Question{}, fmt.Errorf("question %q: session %d turn %d: missing content", rq.QuestionID, i, j)
			}
			if strings.TrimSpace(rt.Role) == "" {
				return Question{}, fmt.Errorf("question %q: session %d turn %d: missing role", rq.QuestionID, i, j)
			}
			turns = append(turns, Turn{
				Role:      rt.Role,
				Content:   rt.Content,
				HasAnswer: rt.HasAnswer != nil && *rt.HasAnswer,
			})
		}
		sessions = append(sessions, Session{ID: sessionID, Date: date, Turns: turns})
	}

	answerSessions := append([]string(nil), rq.AnswerSessionIDs...)
	return Question{
		ID:               rq.QuestionID,
		Type:             rq.QuestionType,
		Question:         rq.Question,
		QuestionDate:     rq.QuestionDate,
		AnswerSessionIDs: answerSessions,
		SessionIDs:       append([]string(nil), rq.HaystackSessionID...),
		Sessions:         sessions,
	}, nil
}

// SelectionHash returns the lowercase hex sha256 of SelectionSalt+question_id.
func SelectionHash(questionID string) string {
	sum := sha256.Sum256([]byte(SelectionSalt + questionID))
	return hex.EncodeToString(sum[:])
}

// SelectSubset applies the frozen selection rule to questions: abstention
// questions are excluded, then each question_type is ranked by selection hash
// (tie-break question_id) and the first PerTypeSelect are kept. It asserts
// that every selected non-abstention question has at least one has_answer
// turn and valid answer_session_ids.
func SelectSubset(questions []Question) (Selection, error) {
	byType := make(map[string][]Question, len(QuestionTypes))
	for _, questionType := range QuestionTypes {
		byType[questionType] = nil
	}
	abstention := 0
	for _, q := range questions {
		if IsAbstention(q.ID) {
			abstention++
			continue
		}
		if _, ok := byType[q.Type]; !ok {
			return Selection{}, fmt.Errorf("longmemeval: unsupported question_type %q", q.Type)
		}
		byType[q.Type] = append(byType[q.Type], q)
	}

	sel := Selection{
		ByType:             make(map[string][]string, len(QuestionTypes)),
		AbstentionExcluded: abstention,
	}
	for _, questionType := range QuestionTypes {
		candidates := byType[questionType]
		if len(candidates) < PerTypeSelect {
			return Selection{}, fmt.Errorf("longmemeval: question_type %q has %d non-abstention questions, need at least %d", questionType, len(candidates), PerTypeSelect)
		}
		sort.Slice(candidates, func(i, j int) bool {
			hi, hj := SelectionHash(candidates[i].ID), SelectionHash(candidates[j].ID)
			if hi != hj {
				return hi < hj
			}
			return candidates[i].ID < candidates[j].ID
		})
		picked := candidates[:PerTypeSelect]
		ids := make([]string, 0, PerTypeSelect)
		for _, q := range picked {
			if err := validateSelectedQuestion(q); err != nil {
				return Selection{}, err
			}
			ids = append(ids, q.ID)
			sel.Questions = append(sel.Questions, q)
			sel.QuestionIDs = append(sel.QuestionIDs, q.ID)
		}
		sel.ByType[questionType] = ids
	}
	return sel, nil
}

func validateSelectedQuestion(q Question) error {
	evidence := q.EvidenceTurns()
	if len(evidence) == 0 {
		return fmt.Errorf("longmemeval: selected question %q has no turn with has_answer == true", q.ID)
	}
	if len(q.AnswerSessionIDs) == 0 {
		return fmt.Errorf("longmemeval: selected question %q has no answer_session_ids", q.ID)
	}
	known := make(map[string]struct{}, len(q.SessionIDs))
	for _, id := range q.SessionIDs {
		known[id] = struct{}{}
	}
	for _, sessionID := range q.AnswerSessionIDs {
		if _, ok := known[sessionID]; !ok {
			return fmt.Errorf("longmemeval: selected question %q answer_session_id %q is not in haystack_session_ids", q.ID, sessionID)
		}
	}
	return nil
}

// VerifyFrozenSelection asserts that the selected question_ids are exactly the
// frozen 30-question subset (order-independent) and that each question_type
// contributed PerTypeSelect questions.
func VerifyFrozenSelection(sel Selection) error {
	want := make(map[string]struct{}, len(FrozenQuestionIDs))
	for _, id := range FrozenQuestionIDs {
		want[id] = struct{}{}
	}
	if len(sel.QuestionIDs) != len(FrozenQuestionIDs) {
		return fmt.Errorf("longmemeval: frozen subset mismatch: selected %d questions, want %d", len(sel.QuestionIDs), len(FrozenQuestionIDs))
	}
	got := make(map[string]struct{}, len(sel.QuestionIDs))
	for _, id := range sel.QuestionIDs {
		if _, dup := got[id]; dup {
			return fmt.Errorf("longmemeval: frozen subset mismatch: duplicate selected question_id %q", id)
		}
		got[id] = struct{}{}
		if _, ok := want[id]; !ok {
			return fmt.Errorf("longmemeval: frozen subset mismatch: unexpected selected question_id %q", id)
		}
	}
	for _, questionType := range QuestionTypes {
		ids := sel.ByType[questionType]
		if len(ids) != PerTypeSelect {
			return fmt.Errorf("longmemeval: frozen subset mismatch: question_type %q selected %d, want %d", questionType, len(ids), PerTypeSelect)
		}
	}
	return nil
}
