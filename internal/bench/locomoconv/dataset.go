// Package locomoconv implements the retrieval-only LoCoMo-Conv audition
// benchmark: it drives an openlore binary as an MCP stdio black box over the
// MiuLab/LoCoMo-Conv conversational rewrite dataset.
package locomoconv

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
)

const (
	// DatasetName is the pinned LoCoMo-Conv QA rewrite dataset name.
	DatasetName = "locomo10_dialog"
	// MultimemName is the pinned composed multi-memory cluster dataset name.
	MultimemName = "locomo10_multimem_full"
	// DatasetSource is the upstream repository holding the datasets.
	DatasetSource = "MiuLab/LoCoMo-Conv"
	// DatasetCommit is the pinned upstream commit.
	DatasetCommit = "1925e924c36e632283ea91f2212157829f4e0e45"
	// DatasetURL is the pinned locomo10_dialog.json raw URL.
	DatasetURL = "https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_dialog.json"
	// DatasetSHA256 is the pinned SHA-256 of locomo10_dialog.json; never commit the file.
	DatasetSHA256 = "d23f955e103d7cc670bda28795bfc8a08968010f7962d643d8c3380bd2511dbc"
	// MultimemURL is the pinned locomo10_multimem_full.json raw URL.
	MultimemURL = "https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_multimem_full.json"
	// MultimemSHA256 is the pinned SHA-256 of locomo10_multimem_full.json.
	MultimemSHA256 = "4e9f1771d7a916fa7f55fb56fc4aeae6e2f4afc196de22ff5170f147f3531e95"
	// LicenseNote records the upstream attribution/license situation.
	LicenseNote = "no LICENSE file in MiuLab/LoCoMo-Conv @ 1925e924 (owner should confirm use of this unlicensed derivative); underlying conversations/QA from snap-research/locomo (Maharana et al., 2024, LoCoMo) under CC BY-NC 4.0 https://creativecommons.org/licenses/by-nc/4.0/; cite both papers; dataset never committed"
)

// Style names, in report order.
const (
	StyleDialog         = "dialog"
	StyleImplicit       = "implicit"
	StyleCounterfactual = "counterfactual"
	StyleComposed       = "composed"
)

// ScoredStyles lists every LoCoMo-Conv style in canonical order.
var ScoredStyles = []string{StyleDialog, StyleImplicit, StyleCounterfactual, StyleComposed}

// Dataset is the parsed and validated LoCoMo-Conv dataset pair.
type Dataset struct {
	DialogPath     string
	DialogSHA256   string
	DialogBytes    int64
	MultimemPath   string
	MultimemSHA256 string
	MultimemBytes  int64
	Conversations  []Conversation
	Clusters       []ComposedCluster
	Queries        []Query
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

// SupportiveRef is one auxiliary supportive_memory annotation.
type SupportiveRef struct {
	DiaID string `json:"dia_id"`
}

// QA is one LoCoMo QA row plus its conversational rewrites.
type QA struct {
	Question            string
	Category            int
	Evidence            []string
	DialogQuery         string
	ImplicitQuery       string
	CounterfactualQuery string
	SupportiveMemory    []SupportiveRef
}

// ComposedCluster is one composed multi-memory query cluster.
type ComposedCluster struct {
	SampleIdx     int      `json:"sample_idx"`
	ClusterID     string   `json:"cluster_id"`
	MemberQIdxs   []int    `json:"member_q_idxs"`
	GoldDiaIDs    []string `json:"gold_dia_ids"`
	ComposedQuery string   `json:"composed_query"`
}

// Query is one style-specific retrieval query with its gold evidence tokens.
type Query struct {
	SampleIndex int
	SampleID    string
	Style       string
	QueryID     string
	Category    int
	Text        string
	Evidence    []string
}

type rawConversation struct {
	SampleID     string                     `json:"sample_id"`
	Conversation map[string]json.RawMessage `json:"conversation"`
	QA           []rawQA                    `json:"qa"`
}

type rawQA struct {
	Question            string          `json:"question"`
	Category            int             `json:"category"`
	Evidence            []string        `json:"evidence"`
	DialogQuery         string          `json:"dialog_query"`
	ImplicitQuery       string          `json:"implicit_query"`
	CounterfactualQuery string          `json:"counterfactual_query"`
	SupportiveMemory    []SupportiveRef `json:"supportive_memory"`
}

type rawTurn struct {
	Speaker string `json:"speaker"`
	DiaID   string `json:"dia_id"`
	Text    string `json:"text"`
}

var (
	sessionKeyRe     = regexp.MustCompile(`^session_(\d+)$`)
	sessionDateKeyRe = regexp.MustCompile(`^session_(\d+)_date_time$`)
)

// LoadDataset reads and SHA-256-verifies the LoCoMo-Conv dialog and composed
// cluster files, validates their shape, and builds the per-style query list.
func LoadDataset(dialogPath, multimemPath, expectedDialogSHA, expectedMultimemSHA string) (*Dataset, error) {
	if strings.TrimSpace(expectedDialogSHA) == "" || strings.TrimSpace(expectedMultimemSHA) == "" {
		return nil, fmt.Errorf("locomoconv: expected sha256 is required for both dataset files")
	}
	dialogData, dialogSHA, err := readVerifiedFile(dialogPath, expectedDialogSHA, "locomo10_dialog.json")
	if err != nil {
		return nil, err
	}
	multimemData, multimemSHA, err := readVerifiedFile(multimemPath, expectedMultimemSHA, "locomo10_multimem_full.json")
	if err != nil {
		return nil, err
	}

	var raw []rawConversation
	if err := json.Unmarshal(dialogData, &raw); err != nil {
		return nil, fmt.Errorf("locomoconv: decode %q: %w", dialogPath, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("locomoconv: %q: no conversations", dialogPath)
	}
	seenSamples := make(map[string]struct{}, len(raw))
	conversations := make([]Conversation, 0, len(raw))
	for i, rc := range raw {
		conv, err := convertConversation(rc)
		if err != nil {
			return nil, fmt.Errorf("locomoconv: %q: conversation %d: %w", dialogPath, i, err)
		}
		if _, dup := seenSamples[conv.SampleID]; dup {
			return nil, fmt.Errorf("locomoconv: %q: duplicate sample_id %q", dialogPath, conv.SampleID)
		}
		seenSamples[conv.SampleID] = struct{}{}
		conversations = append(conversations, conv)
	}

	var clusters []ComposedCluster
	if err := json.Unmarshal(multimemData, &clusters); err != nil {
		return nil, fmt.Errorf("locomoconv: decode %q: %w", multimemPath, err)
	}
	if len(clusters) == 0 {
		return nil, fmt.Errorf("locomoconv: %q: no composed clusters", multimemPath)
	}
	for i, cluster := range clusters {
		if cluster.SampleIdx < 0 || cluster.SampleIdx >= len(conversations) {
			return nil, fmt.Errorf("locomoconv: %q: cluster %d: sample_idx %d out of range 0..%d", multimemPath, i, cluster.SampleIdx, len(conversations)-1)
		}
		if strings.TrimSpace(cluster.ClusterID) == "" {
			return nil, fmt.Errorf("locomoconv: %q: cluster %d: empty cluster_id", multimemPath, i)
		}
		if strings.TrimSpace(cluster.ComposedQuery) == "" {
			return nil, fmt.Errorf("locomoconv: %q: cluster %q: empty composed_query", multimemPath, cluster.ClusterID)
		}
	}

	ds := &Dataset{
		DialogPath:     dialogPath,
		DialogSHA256:   dialogSHA,
		DialogBytes:    int64(len(dialogData)),
		MultimemPath:   multimemPath,
		MultimemSHA256: multimemSHA,
		MultimemBytes:  int64(len(multimemData)),
		Conversations:  conversations,
		Clusters:       clusters,
	}
	ds.Queries = buildQueries(conversations, clusters)
	return ds, nil
}

func readVerifiedFile(path, expectedSHA, label string) ([]byte, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("locomoconv: read %s %q: %w", label, path, err)
	}
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if !strings.EqualFold(actual, expectedSHA) {
		return nil, "", fmt.Errorf("locomoconv: %s %q sha256 mismatch: got %s, want %s", label, path, actual, expectedSHA)
	}
	return data, actual, nil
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
		qa = append(qa, QA{
			Question:            rq.Question,
			Category:            rq.Category,
			Evidence:            rq.Evidence,
			DialogQuery:         rq.DialogQuery,
			ImplicitQuery:       rq.ImplicitQuery,
			CounterfactualQuery: rq.CounterfactualQuery,
			SupportiveMemory:    rq.SupportiveMemory,
		})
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

// TurnTexts returns dia_id -> turn text for the conversation.
func (c Conversation) TurnTexts() map[string]string {
	out := make(map[string]string)
	for _, session := range c.Sessions {
		for _, turn := range session.Turns {
			out[turn.DiaID] = turn.Text
		}
	}
	return out
}

// buildQueries selects the same style query sets as the upstream LoCoMo-Conv
// evaluation script: every non-empty dialog/implicit rewrite (including
// category 5), every non-empty counterfactual rewrite (category 5 has none),
// and every composed cluster with a non-empty composed_query.
func buildQueries(conversations []Conversation, clusters []ComposedCluster) []Query {
	queries := make([]Query, 0)
	for sIdx, conv := range conversations {
		for qIdx, qa := range conv.QA {
			add := func(style, text string) {
				if strings.TrimSpace(text) == "" {
					return
				}
				queries = append(queries, Query{
					SampleIndex: sIdx,
					SampleID:    conv.SampleID,
					Style:       style,
					QueryID:     strconv.Itoa(qIdx),
					Category:    qa.Category,
					Text:        text,
					Evidence:    qa.Evidence,
				})
			}
			add(StyleDialog, qa.DialogQuery)
			add(StyleImplicit, qa.ImplicitQuery)
			add(StyleCounterfactual, qa.CounterfactualQuery)
		}
	}
	for _, cluster := range clusters {
		if strings.TrimSpace(cluster.ComposedQuery) == "" {
			continue
		}
		queries = append(queries, Query{
			SampleIndex: cluster.SampleIdx,
			SampleID:    conversations[cluster.SampleIdx].SampleID,
			Style:       StyleComposed,
			QueryID:     cluster.ClusterID,
			Category:    0,
			Text:        cluster.ComposedQuery,
			Evidence:    cluster.GoldDiaIDs,
		})
	}
	return queries
}
