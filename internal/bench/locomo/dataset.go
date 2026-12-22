// Package locomo implements the retrieval-only LoCoMo external benchmark:
// it drives the installed openlore binary as an MCP stdio black box.
package locomo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const (
	// DatasetName is the pinned LoCoMo dataset name.
	DatasetName = "locomo10"
	// DatasetSource is the upstream repository holding the dataset.
	DatasetSource = "snap-research/locomo"
	// DatasetCommit is the pinned upstream commit.
	DatasetCommit = "cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc"
	// DatasetURL is the pinned raw dataset URL.
	DatasetURL = "https://raw.githubusercontent.com/snap-research/locomo/cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc/data/locomo10.json"
	// DatasetSHA256 is the pinned SHA-256 of locomo10.json; never commit the file.
	DatasetSHA256 = "79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4"

	// CategoryAdversarial is excluded from scoring and is never queried.
	CategoryAdversarial = 5
)

// ScoredCategories lists the LoCoMo categories scored by the benchmark.
var ScoredCategories = []int{1, 2, 3, 4}

// CategoryName returns the LoCoMo category name for a category number.
func CategoryName(category int) string {
	switch category {
	case 1:
		return "multi-hop"
	case 2:
		return "temporal"
	case 3:
		return "open-domain"
	case 4:
		return "single-hop"
	case 5:
		return "adversarial"
	default:
		return fmt.Sprintf("category-%d", category)
	}
}

// Dataset is the parsed and validated LoCoMo dataset.
type Dataset struct {
	Path          string
	SHA256        string
	Bytes         int64
	Conversations []Conversation
}

// Conversation is one LoCoMo conversation with sessions in numeric order.
type Conversation struct {
	SampleID string
	Sessions []Session
	QA       []QA
}

// Session is one session's date_time and ordered turns.
type Session struct {
	Number   int
	DateTime string
	Turns    []Turn
}

// Turn is one conversation turn with its LoCoMo dia_id.
type Turn struct {
	Speaker string
	DiaID   string
	Text    string
}

// QA is one LoCoMo question with its evidence strings.
type QA struct {
	Question string
	Category int
	Evidence []string
}

type rawConversation struct {
	SampleID     string                     `json:"sample_id"`
	Conversation map[string]json.RawMessage `json:"conversation"`
	QA           []rawQA                    `json:"qa"`
}

type rawQA struct {
	Question string   `json:"question"`
	Category int      `json:"category"`
	Evidence []string `json:"evidence"`
}

type rawTurn struct {
	Speaker string `json:"speaker"`
	DiaID   string `json:"dia_id"`
	Text    string `json:"text"`
}

var (
	sessionKeyRe     = regexp.MustCompile(`^session_(\d+)$`)
	sessionDateKeyRe = regexp.MustCompile(`^session_(\d+)_date_time$`)
	canonicalDiaRe   = regexp.MustCompile(`^D(\d+):(\d+)$`)
)

// LoadDataset reads a LoCoMo JSON file, verifies its SHA-256 against
// expectedSHA256 (the harness pins DatasetSHA256), and validates its shape.
func LoadDataset(path, expectedSHA256 string) (*Dataset, error) {
	if strings.TrimSpace(expectedSHA256) == "" {
		return nil, fmt.Errorf("locomo: expected sha256 is required for dataset verification")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("locomo: read dataset %q: %w", path, err)
	}
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if !strings.EqualFold(actual, expectedSHA256) {
		return nil, fmt.Errorf("locomo: dataset %q sha256 mismatch: got %s, want %s", path, actual, expectedSHA256)
	}

	var raw []rawConversation
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("locomo: dataset %q: decode JSON: %w", path, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("locomo: dataset %q: no conversations", path)
	}

	seenSamples := make(map[string]struct{}, len(raw))
	conversations := make([]Conversation, 0, len(raw))
	for i, rc := range raw {
		conv, err := convertConversation(rc)
		if err != nil {
			return nil, fmt.Errorf("locomo: dataset %q: conversation %d: %w", path, i, err)
		}
		if _, dup := seenSamples[conv.SampleID]; dup {
			return nil, fmt.Errorf("locomo: dataset %q: duplicate sample_id %q", path, conv.SampleID)
		}
		seenSamples[conv.SampleID] = struct{}{}
		conversations = append(conversations, conv)
	}
	return &Dataset{
		Path:          path,
		SHA256:        actual,
		Bytes:         int64(len(data)),
		Conversations: conversations,
	}, nil
}

func convertConversation(rc rawConversation) (Conversation, error) {
	if strings.TrimSpace(rc.SampleID) == "" {
		return Conversation{}, fmt.Errorf("missing or empty sample_id")
	}
	if len(rc.Conversation) == 0 {
		return Conversation{}, fmt.Errorf("sample %q: missing conversation object", rc.SampleID)
	}

	turnsBySession := make(map[int]json.RawMessage)
	dates := make(map[int]string)
	for key, rawValue := range rc.Conversation {
		if m := sessionKeyRe.FindStringSubmatch(key); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil || n <= 0 {
				return Conversation{}, fmt.Errorf("sample %q: invalid session key %q", rc.SampleID, key)
			}
			turnsBySession[n] = rawValue
			continue
		}
		if m := sessionDateKeyRe.FindStringSubmatch(key); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil || n <= 0 {
				return Conversation{}, fmt.Errorf("sample %q: invalid session date key %q", rc.SampleID, key)
			}
			var date string
			if err := json.Unmarshal(rawValue, &date); err != nil {
				return Conversation{}, fmt.Errorf("sample %q: %s must be a string: %w", rc.SampleID, key, err)
			}
			dates[n] = date
		}
	}
	if len(turnsBySession) == 0 {
		return Conversation{}, fmt.Errorf("sample %q: no session_<n> keys", rc.SampleID)
	}

	numbers := make([]int, 0, len(turnsBySession))
	for n := range turnsBySession {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)

	seenDiaIDs := make(map[string]struct{})
	sessions := make([]Session, 0, len(numbers))
	for _, n := range numbers {
		dateTime, ok := dates[n]
		if !ok || strings.TrimSpace(dateTime) == "" {
			return Conversation{}, fmt.Errorf("sample %q: session_%d missing session_%d_date_time", rc.SampleID, n, n)
		}
		var rawTurns []rawTurn
		if err := json.Unmarshal(turnsBySession[n], &rawTurns); err != nil {
			return Conversation{}, fmt.Errorf("sample %q: session_%d: decode turns: %w", rc.SampleID, n, err)
		}
		if len(rawTurns) == 0 {
			return Conversation{}, fmt.Errorf("sample %q: session_%d has no turns", rc.SampleID, n)
		}
		turns := make([]Turn, 0, len(rawTurns))
		for j, rt := range rawTurns {
			if strings.TrimSpace(rt.Speaker) == "" {
				return Conversation{}, fmt.Errorf("sample %q: session_%d turn %d: missing speaker", rc.SampleID, n, j)
			}
			if strings.TrimSpace(rt.DiaID) == "" {
				return Conversation{}, fmt.Errorf("sample %q: session_%d turn %d: missing dia_id", rc.SampleID, n, j)
			}
			if strings.TrimSpace(rt.Text) == "" {
				return Conversation{}, fmt.Errorf("sample %q: session_%d turn %d (%s): missing text", rc.SampleID, n, j, rt.DiaID)
			}
			if _, dup := seenDiaIDs[rt.DiaID]; dup {
				return Conversation{}, fmt.Errorf("sample %q: duplicate dia_id %q", rc.SampleID, rt.DiaID)
			}
			seenDiaIDs[rt.DiaID] = struct{}{}
			turns = append(turns, Turn{Speaker: rt.Speaker, DiaID: rt.DiaID, Text: rt.Text})
		}
		sessions = append(sessions, Session{Number: n, DateTime: dateTime, Turns: turns})
	}

	qa := make([]QA, 0, len(rc.QA))
	for i, rq := range rc.QA {
		if strings.TrimSpace(rq.Question) == "" {
			return Conversation{}, fmt.Errorf("sample %q: qa %d: missing question", rc.SampleID, i)
		}
		if rq.Category < 1 || rq.Category > 5 {
			return Conversation{}, fmt.Errorf("sample %q: qa %d: invalid category %d (want 1-5)", rc.SampleID, i, rq.Category)
		}
		qa = append(qa, QA{Question: rq.Question, Category: rq.Category, Evidence: rq.Evidence})
	}
	return Conversation{SampleID: rc.SampleID, Sessions: sessions, QA: qa}, nil
}

// DiaIDSet returns the set of dia_ids in the conversation's turns.
func (c Conversation) DiaIDSet() map[string]struct{} {
	ids := make(map[string]struct{})
	for _, session := range c.Sessions {
		for _, turn := range session.Turns {
			ids[turn.DiaID] = struct{}{}
		}
	}
	return ids
}

// UnresolvedToken is one evidence token that could not be resolved.
type UnresolvedToken struct {
	Token  string
	Reason string
}

// SplitEvidenceTokens splits one raw evidence string on ';' and whitespace.
func SplitEvidenceTokens(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool {
		return r == ';' || unicode.IsSpace(r)
	})
}

// CanonicalizeEvidenceToken canonicalizes tokens like D30:05 to D30:5.
// Tokens that do not match ^D(\d+):(\d+)$ are returned unchanged with ok=false.
func CanonicalizeEvidenceToken(token string) (string, bool) {
	m := canonicalDiaRe.FindStringSubmatch(token)
	if m == nil {
		return token, false
	}
	day, err := strconv.Atoi(m[1])
	if err != nil {
		return token, false
	}
	turn, err := strconv.Atoi(m[2])
	if err != nil {
		return token, false
	}
	return fmt.Sprintf("D%d:%d", day, turn), true
}

// ResolveEvidence normalizes raw evidence strings and resolves the canonical
// tokens against the conversation's ingested dia_ids. It returns deduplicated
// resolved refs (first occurrence order) and unresolved tokens (malformed or
// not present in diaIDs).
func ResolveEvidence(rawEvidence []string, diaIDs map[string]struct{}) (refs []string, unresolved []UnresolvedToken) {
	seenRef := make(map[string]struct{})
	seenUnresolved := make(map[string]struct{})
	for _, raw := range rawEvidence {
		for _, token := range SplitEvidenceTokens(raw) {
			canonical, ok := CanonicalizeEvidenceToken(token)
			if !ok {
				if _, dup := seenUnresolved[token]; !dup {
					seenUnresolved[token] = struct{}{}
					unresolved = append(unresolved, UnresolvedToken{Token: token, Reason: "malformed token"})
				}
				continue
			}
			if _, exists := diaIDs[canonical]; !exists {
				if _, dup := seenUnresolved[canonical]; !dup {
					seenUnresolved[canonical] = struct{}{}
					unresolved = append(unresolved, UnresolvedToken{Token: canonical, Reason: "not found in conversation turns"})
				}
				continue
			}
			if _, dup := seenRef[canonical]; dup {
				continue
			}
			seenRef[canonical] = struct{}{}
			refs = append(refs, canonical)
		}
	}
	return refs, unresolved
}
