package precisionmembench

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Pinned PrecisionMemBench dataset identity. The dataset lives in the vendor's
// MIT-licensed repository; files are never committed to OpenLore and are
// verified by SHA-256 on load.
const (
	DatasetName    = "PrecisionMemBench"
	DatasetSource  = "github.com/tenurehq/precisionMemBench"
	DatasetURL     = "https://github.com/tenurehq/precisionMemBench/tree/61a712a1754e7d27b6dee42da32a2c214b003ece/fixtures"
	DatasetCommit  = "61a712a1754e7d27b6dee42da32a2c214b003ece"
	DatasetLicense = "MIT"
	DatasetAuthor  = "Jeffrey Flynt / Tenure"

	BeliefsFile        = "beliefs.seed.json"
	CasesFile          = "retrieval.cases.json"
	SessionCasesFile   = "session-retrieval.cases.json"
	BeliefsSHA256      = "35659b3b9a581b644fc6746e1b4e902c3e7b56c0973b546bf7b0816a69e3de98"
	CasesSHA256        = "09e99f0852280538abe34b03570f65583fdb10df3c554b7150f0f665d5db709c"
	SessionCasesSHA256 = "f24a359cdb2bf50237e1ab463af938cd54a81917f64c8d97304de318aed4cc1c"

	ExpectedBeliefs      = 35
	ExpectedCases        = 77
	ExpectedSessionCases = 2
	ExpectedSessionTurns = 12
)

// Belief mirrors the fixture fields used by the retrieval-only adaptation.
type Belief struct {
	ID              string   `json:"_id"`
	UserID          string   `json:"user_id"`
	Type            string   `json:"type"`
	CanonicalName   string   `json:"canonical_name"`
	Aliases         []string `json:"aliases"`
	Content         string   `json:"content"`
	WhyItMatters    string   `json:"why_it_matters"`
	Scope           []string `json:"scope"`
	EpistemicStatus string   `json:"epistemic_status"`
	Confidence      float64  `json:"confidence"`
	Pinned          bool     `json:"pinned"`
	ResolvedAt      *string  `json:"resolved_at"`
	SupersededBy    *string  `json:"superseded_by"`
	Participants    []string `json:"participants,omitempty"`
}

// Text is the vendor BaseAdapter.beliefToText serialization: canonical name,
// aliases, content and why_it_matters joined with single spaces.
func (b Belief) Text() string {
	parts := make([]string, 0, len(b.Aliases)+3)
	if strings.TrimSpace(b.CanonicalName) != "" {
		parts = append(parts, strings.TrimSpace(b.CanonicalName))
	}
	for _, alias := range b.Aliases {
		if strings.TrimSpace(alias) != "" {
			parts = append(parts, alias)
		}
	}
	if strings.TrimSpace(b.Content) != "" {
		parts = append(parts, strings.TrimSpace(b.Content))
	}
	if strings.TrimSpace(b.WhyItMatters) != "" {
		parts = append(parts, strings.TrimSpace(b.WhyItMatters))
	}
	return strings.Join(parts, " ")
}

// TierExpect is the mustInclude/mustExclude shape of pinnedFacts, openQuestions
// and session expectation tiers.
type TierExpect struct {
	MustInclude []string `json:"mustInclude"`
	MustExclude []string `json:"mustExclude"`
}

// RelevantExpect is the relevantBeliefs expectation shape. ShouldOnlyInclude
// is a pointer so a present empty array is distinguishable from absent.
type RelevantExpect struct {
	MustInclude       []string   `json:"mustInclude"`
	MustExclude       []string   `json:"mustExclude"`
	ShouldInclude     []string   `json:"shouldInclude"`
	ShouldOnlyInclude *[]string  `json:"shouldOnlyInclude"`
	OrderedBefore     [][]string `json:"orderedBefore"`
	MaxCount          *int       `json:"maxCount"`
	MinCount          *int       `json:"minCount"`
}

// CaseExpect is the expectation block of a single-turn case.
type CaseExpect struct {
	RelevantBeliefs *RelevantExpect `json:"relevantBeliefs"`
	PinnedFacts     *TierExpect     `json:"pinnedFacts"`
	OpenQuestions   *TierExpect     `json:"openQuestions"`
}

// Budget mirrors the vendor context budget fields used by the retrieval-only
// adaptation (maxBeliefs caps the relevant search limit).
type Budget struct {
	MaxBeliefs *int `json:"maxBeliefs"`
}

// RetrievalCase is one of the 77 single-turn fixture cases.
type RetrievalCase struct {
	CaseID      string     `json:"caseId"`
	Category    string     `json:"category"`
	Description string     `json:"description"`
	UserID      string     `json:"userId"`
	Scope       []string   `json:"scope"`
	Query       string     `json:"query"`
	Budget      *Budget    `json:"budget"`
	Expect      CaseExpect `json:"expect"`
	Notes       string     `json:"notes"`
}

// SessionTurnExpect is one session turn's expectation block.
type SessionTurnExpect struct {
	RelevantBeliefs *RelevantExpect `json:"relevantBeliefs"`
	PinnedFacts     *TierExpect     `json:"pinnedFacts"`
	OpenQuestions   *TierExpect     `json:"openQuestions"`
	NoiseCheck      *struct {
		MustNotSurface []string `json:"mustNotSurface"`
	} `json:"noiseCheck"`
}

// SessionUpdate aliases is the vendor mid-session alias enrichment step.
type SessionUpdate struct {
	BeliefID   string   `json:"beliefId"`
	AddAliases []string `json:"addAliases"`
}

// SessionTurn is one scored turn-level assertion.
type SessionTurn struct {
	TurnIndex          int               `json:"turnIndex"`
	Label              string            `json:"label"`
	Scope              []string          `json:"scope"`
	UserMessage        string            `json:"userMessage"`
	Expect             SessionTurnExpect `json:"expect"`
	CreateBeliefAtTurn *Belief           `json:"createBeliefAtTurn"`
	UpdateBeliefAtTurn *SessionUpdate    `json:"updateBeliefAtTurn"`
}

// SessionCase is one multi-turn session fixture (2 sessions, 12 assertions).
type SessionCase struct {
	CaseID      string        `json:"caseId"`
	Description string        `json:"description"`
	Turns       []SessionTurn `json:"turns"`
}

// FileMeta records one verified fixture file.
type FileMeta struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// Dataset is the loaded, hash-verified PrecisionMemBench fixture snapshot.
type Dataset struct {
	Dir          string
	Pinned       bool
	Beliefs      []Belief
	Cases        []RetrievalCase
	SessionCases []SessionCase
	Files        []FileMeta
	BeliefsSHA   string
	CasesSHA     string
	SessionSHA   string
	BeliefsBytes int64
	CasesBytes   int64
	SessionBytes int64
	SessionTurns int
}

// LoadDataset reads and verifies the three pinned fixture files from dir.
// overrides exists for synthetic tests only: filename -> expected sha256.
func LoadDataset(dir string, overrides map[string]string) (*Dataset, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, fmt.Errorf("precisionmembench: dataset dir is required")
	}
	load := func(name, pinned string) ([]byte, string, int64, error) {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", 0, fmt.Errorf("precisionmembench: read %s: %w", path, err)
		}
		sum := sha256.Sum256(data)
		got := hex.EncodeToString(sum[:])
		want := pinned
		if override := overrides[name]; override != "" {
			want = override
		}
		if got != want {
			return nil, "", 0, fmt.Errorf("precisionmembench: %s sha256 mismatch: got %s, want %s", name, got, want)
		}
		return data, got, int64(len(data)), nil
	}

	beliefsData, beliefsSHA, beliefsBytes, err := load(BeliefsFile, BeliefsSHA256)
	if err != nil {
		return nil, err
	}
	casesData, casesSHA, casesBytes, err := load(CasesFile, CasesSHA256)
	if err != nil {
		return nil, err
	}
	sessionData, sessionSHA, sessionBytes, err := load(SessionCasesFile, SessionCasesSHA256)
	if err != nil {
		return nil, err
	}

	var beliefs []Belief
	if err := json.Unmarshal(beliefsData, &beliefs); err != nil {
		return nil, fmt.Errorf("precisionmembench: decode %s: %w", BeliefsFile, err)
	}
	var cases []RetrievalCase
	if err := json.Unmarshal(casesData, &cases); err != nil {
		return nil, fmt.Errorf("precisionmembench: decode %s: %w", CasesFile, err)
	}
	var sessions []SessionCase
	if err := json.Unmarshal(sessionData, &sessions); err != nil {
		return nil, fmt.Errorf("precisionmembench: decode %s: %w", SessionCasesFile, err)
	}

	ds := &Dataset{
		Dir:          dir,
		Pinned:       overrides == nil && beliefsSHA == BeliefsSHA256 && casesSHA == CasesSHA256 && sessionSHA == SessionCasesSHA256,
		Beliefs:      beliefs,
		Cases:        cases,
		SessionCases: sessions,
		Files: []FileMeta{
			{Name: BeliefsFile, SHA256: beliefsSHA, Bytes: beliefsBytes},
			{Name: CasesFile, SHA256: casesSHA, Bytes: casesBytes},
			{Name: SessionCasesFile, SHA256: sessionSHA, Bytes: sessionBytes},
		},
		BeliefsSHA:   beliefsSHA,
		CasesSHA:     casesSHA,
		SessionSHA:   sessionSHA,
		BeliefsBytes: beliefsBytes,
		CasesBytes:   casesBytes,
		SessionBytes: sessionBytes,
	}
	for _, sc := range sessions {
		ds.SessionTurns += len(sc.Turns)
	}
	if err := ds.validate(); err != nil {
		return nil, err
	}
	return ds, nil
}

func (d *Dataset) validate() error {
	if len(d.Beliefs) == 0 {
		return fmt.Errorf("precisionmembench: %s has no beliefs", BeliefsFile)
	}
	if len(d.Cases) == 0 {
		return fmt.Errorf("precisionmembench: %s has no cases", CasesFile)
	}
	seenBelief := make(map[string]struct{}, len(d.Beliefs))
	for _, b := range d.Beliefs {
		if strings.TrimSpace(b.ID) == "" {
			return fmt.Errorf("precisionmembench: belief missing _id")
		}
		if _, dup := seenBelief[b.ID]; dup {
			return fmt.Errorf("precisionmembench: duplicate belief _id %q", b.ID)
		}
		seenBelief[b.ID] = struct{}{}
		if strings.TrimSpace(b.UserID) == "" {
			return fmt.Errorf("precisionmembench: belief %q missing user_id", b.ID)
		}
		if len(b.Scope) == 0 || strings.TrimSpace(b.Scope[0]) == "" {
			return fmt.Errorf("precisionmembench: belief %q missing scope", b.ID)
		}
	}
	seenCase := make(map[string]struct{}, len(d.Cases))
	for _, c := range d.Cases {
		if strings.TrimSpace(c.CaseID) == "" {
			return fmt.Errorf("precisionmembench: case missing caseId")
		}
		if _, dup := seenCase[c.CaseID]; dup {
			return fmt.Errorf("precisionmembench: duplicate caseId %q", c.CaseID)
		}
		seenCase[c.CaseID] = struct{}{}
		if len(c.Scope) == 0 {
			return fmt.Errorf("precisionmembench: case %q missing scope", c.CaseID)
		}
	}
	for _, sc := range d.SessionCases {
		if len(sc.Turns) == 0 {
			return fmt.Errorf("precisionmembench: session case %q has no turns", sc.CaseID)
		}
		for _, t := range sc.Turns {
			if len(t.Scope) == 0 {
				return fmt.Errorf("precisionmembench: session case %q turn %d missing scope", sc.CaseID, t.TurnIndex)
			}
		}
	}
	if d.Pinned {
		if len(d.Beliefs) != ExpectedBeliefs {
			return fmt.Errorf("precisionmembench: pinned beliefs count = %d, want %d", len(d.Beliefs), ExpectedBeliefs)
		}
		if len(d.Cases) != ExpectedCases {
			return fmt.Errorf("precisionmembench: pinned cases count = %d, want %d", len(d.Cases), ExpectedCases)
		}
		if len(d.SessionCases) != ExpectedSessionCases || d.SessionTurns != ExpectedSessionTurns {
			return fmt.Errorf("precisionmembench: pinned sessions/turns = %d/%d, want %d/%d", len(d.SessionCases), d.SessionTurns, ExpectedSessionCases, ExpectedSessionTurns)
		}
	}
	return nil
}

// BeliefIndex maps belief id -> belief metadata (seed order preserved in
// BeliefOrder).
func (d *Dataset) BeliefIndex() (map[string]Belief, []string) {
	idx := make(map[string]Belief, len(d.Beliefs))
	order := make([]string, 0, len(d.Beliefs))
	for _, b := range d.Beliefs {
		idx[b.ID] = b
		order = append(order, b.ID)
	}
	return idx, order
}

// ExpectedIDs returns the relevant-tier expected set for a case, matching the
// vendor adapter rule: shouldOnlyInclude when present, else mustInclude.
func ExpectedIDs(rb *RelevantExpect) []string {
	if rb == nil {
		return []string{}
	}
	if rb.ShouldOnlyInclude != nil {
		return append([]string(nil), (*rb.ShouldOnlyInclude)...)
	}
	return append([]string(nil), rb.MustInclude...)
}

// ForbiddenIDs returns the union of explicit mustExclude IDs across all
// expectation tiers (relevantBeliefs, pinnedFacts, openQuestions), plus the
// session noiseCheck.mustNotSurface set when present.
func ForbiddenIDs(rb *RelevantExpect, pf, oq *TierExpect, noiseMustNotSurface []string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0)
	add := func(ids []string) {
		for _, id := range ids {
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	if rb != nil {
		add(rb.MustExclude)
	}
	if pf != nil {
		add(pf.MustExclude)
	}
	if oq != nil {
		add(oq.MustExclude)
	}
	add(noiseMustNotSurface)
	return out
}
