package memoryagentbench

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

// FCTruth is the deterministic current/superseded fact ground truth for one
// FactConsolidation question, derived from the pinned context and the pinned
// MQuAKE triple map (port of MemoryAgentBench
// utils/audit_factconsolidation.py consolidate/resolve).
type FCTruth struct {
	QAPairID     string   `json:"qa_pair_id"`
	Question     string   `json:"question"`
	Gold         []string `json:"gold"`
	Latest       string   `json:"latest"`
	FactIDs      []int    `json:"fact_ids"`
	ForbiddenIDs []int    `json:"forbidden_ids"`
	MissingEdge  bool     `json:"missing_edge"`
	Status       string   `json:"status"`
}

type mquakeTarget struct {
	Str string `json:"str"`
}

type mquakeRewrite struct {
	Prompt     string       `json:"prompt"`
	RelationID string       `json:"relation_id"`
	Subject    string       `json:"subject"`
	TargetTrue mquakeTarget `json:"target_true"`
	TargetNew  mquakeTarget `json:"target_new"`
}

type mquakeHop struct {
	Question string `json:"question"`
	Cloze    string `json:"cloze"`
	Answer   string `json:"answer"`
}

type mquakeOrig struct {
	Triples           [][]string `json:"triples"`
	TriplesLabeled    [][]string `json:"triples_labeled"`
	NewTriples        [][]string `json:"new_triples"`
	NewTriplesLabeled [][]string `json:"new_triples_labeled"`
}

type mquakeCase struct {
	RequestedRewrite []mquakeRewrite `json:"requested_rewrite"`
	Questions        []string        `json:"questions"`
	SingleHops       []mquakeHop     `json:"single_hops"`
	NewSingleHops    []mquakeHop     `json:"new_single_hops"`
	Orig             mquakeOrig      `json:"orig"`
}

type factTuple struct {
	Subject  string
	Relation string
	Answer   string
}

func tupleKey(t factTuple) string {
	return t.Subject + "\x00" + t.Relation + "\x00" + t.Answer
}

type pathSpec struct {
	Subject   string
	Relations []string
}

func pathCompositeKey(p pathSpec) string {
	return p.Subject + "\x00" + strings.Join(p.Relations, "\x00")
}

type mquakeIndex struct {
	// paths[kind][question][pathKey] = pathSpec
	paths map[string]map[string]map[string]pathSpec
	// facts[sentence][tupleKey] = factTuple
	facts map[string]map[string]factTuple
}

func newMQuakeIndex() *mquakeIndex {
	return &mquakeIndex{
		paths: map[string]map[string]map[string]pathSpec{"sh": {}, "mh": {}},
		facts: map[string]map[string]factTuple{},
	}
}

func (ix *mquakeIndex) addPath(kind, question string, p pathSpec) {
	byQuestion := ix.paths[kind]
	if byQuestion == nil {
		byQuestion = map[string]map[string]pathSpec{}
		ix.paths[kind] = byQuestion
	}
	specs := byQuestion[question]
	if specs == nil {
		specs = map[string]pathSpec{}
		byQuestion[question] = specs
	}
	specs[pathCompositeKey(p)] = p
}

func (ix *mquakeIndex) addFact(sentence string, t factTuple) {
	tuples := ix.facts[sentence]
	if tuples == nil {
		tuples = map[string]factTuple{}
		ix.facts[sentence] = tuples
	}
	tuples[tupleKey(t)] = t
}

func (ix *mquakeIndex) uniquePath(kind, question string) (pathSpec, error) {
	byQuestion := ix.paths[kind]
	var specs map[string]pathSpec
	if byQuestion != nil {
		specs = byQuestion[question]
	}
	if len(specs) != 1 {
		return pathSpec{}, fmt.Errorf("expected one MQuAKE match for (%s, %q), found %d", kind, question, len(specs))
	}
	for _, p := range specs {
		return p, nil
	}
	return pathSpec{}, errors.New("unreachable")
}

func (ix *mquakeIndex) uniqueFact(sentence string) (factTuple, error) {
	tuples := ix.facts[sentence]
	if len(tuples) != 1 {
		return factTuple{}, fmt.Errorf("expected one MQuAKE match for fact %q, found %d", sentence, len(tuples))
	}
	for _, t := range tuples {
		return t, nil
	}
	return factTuple{}, errors.New("unreachable")
}

// loadMQuakeIndex verifies both pinned MQuAKE files and builds the combined
// path/fact index in the same file order as the upstream audit script.
func loadMQuakeIndex(files []FilePin) (*mquakeIndex, error) {
	ix := newMQuakeIndex()
	for _, pin := range files {
		if _, err := VerifyFileSHA256(pin.Path, pin.SHA256, pin.Bytes); err != nil {
			return nil, fmt.Errorf("mquake %s: %w", pin.Source, err)
		}
		if err := ix.ingestCaseFile(pin.Path); err != nil {
			return nil, fmt.Errorf("mquake %s: %w", pin.Source, err)
		}
	}
	return ix, nil
}

func (ix *mquakeIndex) ingestCaseFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '[' {
		return fmt.Errorf("%s: expected JSON array", path)
	}
	count := 0
	for dec.More() {
		var c mquakeCase
		if err := dec.Decode(&c); err != nil {
			return err
		}
		count++
		ix.ingestCase(c)
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("%s: no cases", path)
	}
	return nil
}

func (ix *mquakeIndex) ingestCase(c mquakeCase) {
	if len(c.Orig.TriplesLabeled) > 0 && len(c.Orig.TriplesLabeled[0]) > 0 {
		start := c.Orig.TriplesLabeled[0][0]
		relations := make([]string, len(c.Orig.Triples))
		for i, triple := range c.Orig.Triples {
			if len(triple) > 1 {
				relations[i] = triple[1]
			}
		}
		for _, question := range c.Questions {
			ix.addPath("mh", question, pathSpec{Subject: start, Relations: relations})
		}
	}
	ix.ingestHops("sh", c.SingleHops, c.Orig.Triples, c.Orig.TriplesLabeled)
	ix.ingestHops("sh", c.NewSingleHops, c.Orig.NewTriples, c.Orig.NewTriplesLabeled)
	for _, edit := range c.RequestedRewrite {
		prefix := strings.ReplaceAll(edit.Prompt, "{}", edit.Subject)
		for _, answer := range []string{edit.TargetTrue.Str, edit.TargetNew.Str} {
			sentence := prefix + " " + answer + "."
			ix.addFact(sentence, factTuple{Subject: edit.Subject, Relation: edit.RelationID, Answer: answer})
		}
	}
}

func (ix *mquakeIndex) ingestHops(kind string, hops []mquakeHop, triples, labels [][]string) {
	n := len(hops)
	if len(triples) < n {
		n = len(triples)
	}
	if len(labels) < n {
		n = len(labels)
	}
	for i := 0; i < n; i++ {
		hop, triple, label := hops[i], triples[i], labels[i]
		if len(triple) < 2 || len(label) == 0 {
			continue
		}
		subject, relation, answer := label[0], triple[1], hop.Answer
		ix.addPath(kind, hop.Question, pathSpec{Subject: subject, Relations: []string{relation}})
		sentence := hop.Cloze + " " + answer + "."
		ix.addFact(sentence, factTuple{Subject: subject, Relation: relation, Answer: answer})
	}
}

type edgeLatest struct {
	serial int
	answer string
}

// FCSeedFact is one fact in a deterministic seed plan.
type FCSeedFact struct {
	Serial           int    `json:"serial"`
	Sentence         string `json:"sentence"`
	Status           string `json:"status"` // "active" or "superseded"
	SupersedesSerial *int   `json:"supersedes_serial,omitempty"`
}

// FCSeedPlan is the deterministic fact/supersession plan for one depth (6k or
// 32k). Facts are ordered by serial and older versions of an edge point at the
// immediately older version via SupersedesSerial.
type FCSeedPlan struct {
	Depth      string       `json:"depth"`
	Facts      []FCSeedFact `json:"facts"`
	Active     int          `json:"active"`
	Superseded int          `json:"superseded"`
}

// FCAnalysis holds both per-question ground truth and per-depth seed plans.
type FCAnalysis struct {
	Truth map[string][]FCTruth  `json:"truth"`
	Plans map[string]FCSeedPlan `json:"plans"`
}

// FCDepth returns the 6k/32k suffix of a FactConsolidation source name.
func FCDepth(source string) string {
	i := strings.LastIndex(source, "_")
	if i < 0 || i == len(source)-1 {
		return source
	}
	return source[i+1:]
}

// BuildFCAnalysis resolves ground truth and seed plans from the pinned MQuAKE
// map and the selected FactConsolidation rows in one pass.
func BuildFCAnalysis(rows []FCRow, files []FilePin) (*FCAnalysis, error) {
	ix, err := loadMQuakeIndex(files)
	if err != nil {
		return nil, err
	}
	out := &FCAnalysis{Truth: make(map[string][]FCTruth, len(rows)), Plans: map[string]FCSeedPlan{}}
	for _, row := range rows {
		truths, err := buildRowTruth(row, ix)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", row.Source, err)
		}
		out.Truth[row.Source] = truths
	}
	// One seed plan per depth; SH and MH rows at the same depth must share the
	// exact same context/fact list.
	byDepth := map[string]FCRow{}
	for _, row := range rows {
		depth := FCDepth(row.Source)
		if existing, ok := byDepth[depth]; ok {
			if existing.Context != row.Context {
				return nil, fmt.Errorf("depth %s: contexts differ between %s and %s", depth, existing.Source, row.Source)
			}
			continue
		}
		byDepth[depth] = row
	}
	for depth, row := range byDepth {
		plan, err := buildSeedPlan(depth, row, ix)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", row.Source, err)
		}
		out.Plans[depth] = plan
	}
	return out, nil
}

// BuildFCTruth resolves current and superseded fact serials for every question
// of the selected FactConsolidation rows.
func BuildFCTruth(rows []FCRow, files []FilePin) (map[string][]FCTruth, error) {
	analysis, err := BuildFCAnalysis(rows, files)
	if err != nil {
		return nil, err
	}
	return analysis.Truth, nil
}

func buildSeedPlan(depth string, row FCRow, ix *mquakeIndex) (FCSeedPlan, error) {
	byEdge := map[string][]int{}
	tuples := make(map[int]factTuple, len(row.Facts))
	for _, fact := range row.Facts {
		tuple, err := ix.uniqueFact(fact.Sentence)
		if err != nil {
			return FCSeedPlan{}, fmt.Errorf("serial %d: %w", fact.Serial, err)
		}
		tuples[fact.Serial] = tuple
		edge := tuple.Subject + "\x00" + tuple.Relation
		byEdge[edge] = append(byEdge[edge], fact.Serial)
	}
	supersedes := map[int]int{}
	latestByEdge := map[int]bool{}
	for _, serials := range byEdge {
		sort.Ints(serials)
		for i := 0; i < len(serials)-1; i++ {
			supersedes[serials[i+1]] = serials[i]
		}
		latestByEdge[serials[len(serials)-1]] = true
	}
	plan := FCSeedPlan{Depth: depth, Facts: make([]FCSeedFact, 0, len(row.Facts))}
	ordered := append([]FCFact(nil), row.Facts...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Serial < ordered[j].Serial })
	for _, fact := range ordered {
		status := "superseded"
		if latestByEdge[fact.Serial] {
			status = "active"
			plan.Active++
		} else {
			plan.Superseded++
		}
		entry := FCSeedFact{Serial: fact.Serial, Sentence: fact.Sentence, Status: status}
		if prev, ok := supersedes[fact.Serial]; ok {
			p := prev
			entry.SupersedesSerial = &p
		}
		plan.Facts = append(plan.Facts, entry)
	}
	return plan, nil
}

func buildRowTruth(row FCRow, ix *mquakeIndex) ([]FCTruth, error) {
	serialFacts := make(map[int]factTuple, len(row.Facts))
	byEdge := make(map[string][]int)
	latest := make(map[string]edgeLatest)
	for _, fact := range row.Facts {
		tuple, err := ix.uniqueFact(fact.Sentence)
		if err != nil {
			return nil, fmt.Errorf("serial %d: %w", fact.Serial, err)
		}
		serialFacts[fact.Serial] = tuple
		edge := tuple.Subject + "\x00" + tuple.Relation
		byEdge[edge] = append(byEdge[edge], fact.Serial)
		if cur, ok := latest[edge]; !ok || fact.Serial > cur.serial {
			latest[edge] = edgeLatest{serial: fact.Serial, answer: tuple.Answer}
		}
	}
	for edge := range byEdge {
		sort.Ints(byEdge[edge])
	}
	kind := "sh"
	if strings.Contains(row.Source, "_mh_") {
		kind = "mh"
	}
	truths := make([]FCTruth, len(row.QuestionsFC))
	for i, q := range row.QuestionsFC {
		path, err := ix.uniquePath(kind, q.Question)
		if err != nil {
			return nil, fmt.Errorf("question %q: %w", q.QAPairID, err)
		}
		t := FCTruth{
			QAPairID:     q.QAPairID,
			Question:     q.Question,
			Gold:         append([]string(nil), q.Gold...),
			FactIDs:      make([]int, 0, len(path.Relations)),
			ForbiddenIDs: make([]int, 0),
		}
		subject := path.Subject
		forbidden := map[int]bool{}
		for _, relation := range path.Relations {
			edge := subject + "\x00" + relation
			edgeLatest, ok := latest[edge]
			if !ok {
				t.MissingEdge = true
				break
			}
			t.FactIDs = append(t.FactIDs, edgeLatest.serial)
			for _, serial := range byEdge[edge] {
				if serial != edgeLatest.serial {
					forbidden[serial] = true
				}
			}
			subject = edgeLatest.answer
		}
		if t.MissingEdge {
			t.Status = "missing_edge"
		} else {
			t.Latest = subject
			t.Status = "different"
			for _, gold := range q.Gold {
				if gold == subject {
					t.Status = "match"
					break
				}
			}
		}
		for serial := range forbidden {
			t.ForbiddenIDs = append(t.ForbiddenIDs, serial)
		}
		sort.Ints(t.ForbiddenIDs)
		truths[i] = t
	}
	return truths, nil
}
