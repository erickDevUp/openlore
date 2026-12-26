package recalleval

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// ScoreMetrics are the headline metrics printed by score.py for one hits file.
type ScoreMetrics struct {
	Questions    int     `json:"questions"`
	Hit1         int     `json:"hit1"`
	Hit5         int     `json:"hit5"`
	Found8       int     `json:"found8"`
	MRR          float64 `json:"mrr"`
	ReplyMedian  float64 `json:"reply_median_chars"`
	NoHits       int     `json:"no_hits_questions"`
}

// ScorePyOutput is the parsed output of running score.py.
type ScorePyOutput struct {
	Metrics ScoreMetrics `json:"metrics"`
	Stdout  string       `json:"stdout"`
}

var noHitsRe = regexp.MustCompile(`(\d+) got no hits`)

// RunScorePy invokes the dataset's score.py (stdlib Python) on a hits file and
// parses its headline row and reply-size median.
func RunScorePy(ctx context.Context, python, scorePy, questionsPath, hitsPath string) (*ScorePyOutput, error) {
	if strings.TrimSpace(python) == "" {
		python = "python3"
	}
	cmd := exec.CommandContext(ctx, python, scorePy, questionsPath, hitsPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("recall-eval: score.py failed for %s: %v: %s", hitsPath, err, strings.TrimSpace(stderr.String()))
	}
	out := stdout.String()
	metrics, err := parseScorePyOutput(out)
	if err != nil {
		return nil, fmt.Errorf("recall-eval: parse score.py output for %s: %w", hitsPath, err)
	}
	return &ScorePyOutput{Metrics: metrics, Stdout: out}, nil
}

func parseScorePyOutput(out string) (ScoreMetrics, error) {
	var m ScoreMetrics
	lines := strings.Split(out, "\n")
	foundAll := false
	foundReply := false
	for _, line := range lines {
		if match := noHitsRe.FindStringSubmatch(line); len(match) == 2 {
			if n, err := strconv.Atoi(match[1]); err == nil {
				m.NoHits = n
			}
		}
		fields := strings.Fields(strings.TrimSpace(line))
		if !foundAll && len(fields) >= 6 && fields[0] == "all" {
			hit1, err1 := strconv.Atoi(fields[1])
			hit5, err5 := strconv.Atoi(fields[2])
			found8, err8 := strconv.Atoi(fields[3])
			mrr, errMRR := strconv.ParseFloat(fields[4], 64)
			questions, errQ := strconv.Atoi(fields[5])
			if err1 == nil && err5 == nil && err8 == nil && errMRR == nil && errQ == nil {
				m.Hit1 = hit1
				m.Hit5 = hit5
				m.Found8 = found8
				m.MRR = mrr
				m.Questions = questions
				foundAll = true
			}
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "reply size: median ") {
			val := strings.TrimPrefix(trimmed, "reply size: median ")
			val = strings.TrimSuffix(val, " chars")
			val = strings.ReplaceAll(val, ",", "")
			if median, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
				m.ReplyMedian = median
				foundReply = true
			}
		}
	}
	if !foundAll {
		return ScoreMetrics{}, fmt.Errorf("no 'all' metrics row found")
	}
	if !foundReply {
		return ScoreMetrics{}, fmt.Errorf("no reply size median found")
	}
	return m, nil
}

// GoScore is an independent Go computation of the score.py metrics, used to
// cross-check the official scorer and to compute percentiles it does not print.
type GoScore struct {
	Questions int     `json:"questions"`
	Hit1      int     `json:"hit1"`
	Hit5      int     `json:"hit5"`
	Found8    int     `json:"found8"`
	MRR       float64 `json:"mrr"`
	CharStats CharStats `json:"char_stats"`
}

// ComputeMetrics computes hit@1, hit@5, found@8, MRR and char stats directly
// from questions and hits, validating hits shape and listed sessions.
func ComputeMetrics(questions []Question, hits []HitLine, listedSessions map[string]bool) (*GoScore, error) {
	byID := make(map[string]HitLine, len(hits))
	for _, h := range hits {
		if _, dup := byID[h.ID]; dup {
			return nil, fmt.Errorf("duplicate hits line for question %q", h.ID)
		}
		byID[h.ID] = h
	}
	qIDs := make(map[string]bool, len(questions))
	chars := make([]int, 0, len(questions))
	hit1, hit5, found8 := 0, 0, 0
	mrrSum := 0.0
	for _, q := range questions {
		qIDs[q.ID] = true
		line, ok := byID[q.ID]
		if !ok {
			return nil, fmt.Errorf("missing hits line for question %q", q.ID)
		}
		chars = append(chars, line.Chars)
		gold := make(map[MessageRef]bool, len(q.Gold))
		for _, g := range q.Gold {
			gold[MessageRef{SessionID: g.SessionID, Message: g.Message}] = true
		}
		rank := -1
		for i, hit := range line.Hits {
			if i >= 8 {
				break
			}
			for _, ref := range hit {
				if listedSessions != nil && !listedSessions[ref.SessionID] {
					return nil, fmt.Errorf("question %q hit names session %q outside the session list", q.ID, ref.SessionID)
				}
				if gold[ref] {
					rank = i
					break
				}
			}
			if rank >= 0 {
				break
			}
		}
		if rank == 0 {
			hit1++
		}
		if rank >= 0 && rank < 5 {
			hit5++
		}
		if rank >= 0 {
			found8++
			mrrSum += 1.0 / float64(rank+1)
		}
	}
	for id := range byID {
		if !qIDs[id] {
			return nil, fmt.Errorf("hits line for unknown question %q", id)
		}
	}
	n := len(questions)
	mrr := 0.0
	if n > 0 {
		mrr = mrrSum / float64(n)
	}
	return &GoScore{
		Questions: n,
		Hit1:      hit1,
		Hit5:      hit5,
		Found8:    found8,
		MRR:       mrr,
		CharStats: CharStatsFromValues(chars),
	}, nil
}

// CheckScoreMatch verifies that Go-computed metrics agree with score.py.
func CheckScoreMatch(py ScoreMetrics, goScore *GoScore) error {
	if py.Questions != goScore.Questions || py.Hit1 != goScore.Hit1 || py.Hit5 != goScore.Hit5 || py.Found8 != goScore.Found8 {
		return fmt.Errorf("score.py counts (hit1=%d hit5=%d found8=%d n=%d) differ from Go (hit1=%d hit5=%d found8=%d n=%d)",
			py.Hit1, py.Hit5, py.Found8, py.Questions,
			goScore.Hit1, goScore.Hit5, goScore.Found8, goScore.Questions)
	}
	if math.Abs(py.MRR-goScore.MRR) > 6e-4 {
		return fmt.Errorf("score.py MRR %.3f differs from Go %.6f", py.MRR, goScore.MRR)
	}
	if math.Abs(py.ReplyMedian-goScore.CharStats.P50) > 0.5 {
		return fmt.Errorf("score.py reply median %.1f differs from Go p50 %.1f", py.ReplyMedian, goScore.CharStats.P50)
	}
	return nil
}

// ReproduceResult compares one set's score.py output on the published BM25
// hits against the README's published table row.
type ReproduceResult struct {
	Set        string          `json:"set"`
	HitsFile   string          `json:"hits_file"`
	HitsSHA256 string          `json:"hits_sha256"`
	Expected   PublishedBM25   `json:"expected"`
	Observed   ScoreMetrics    `json:"observed"`
	Match      bool            `json:"match"`
	Mismatches []string        `json:"mismatches,omitempty"`
}

func round1(x float64) float64 {
	return math.Round(x*10) / 10
}

// ComparePublished checks observed score.py metrics against the published row.
func ComparePublished(observed ScoreMetrics, expected PublishedBM25) (bool, []string) {
	var mismatches []string
	if observed.Questions != expected.Questions {
		mismatches = append(mismatches, fmt.Sprintf("questions %d != %d", observed.Questions, expected.Questions))
	}
	if observed.Hit1 != expected.Hit1 {
		mismatches = append(mismatches, fmt.Sprintf("hit@1 %d != %d", observed.Hit1, expected.Hit1))
	}
	if observed.Hit5 != expected.Hit5 {
		mismatches = append(mismatches, fmt.Sprintf("hit@5 %d != %d", observed.Hit5, expected.Hit5))
	}
	if observed.Found8 != expected.Found8 {
		mismatches = append(mismatches, fmt.Sprintf("found@8 %d != %d", observed.Found8, expected.Found8))
	}
	if round3(observed.MRR) != round3(expected.MRR) {
		mismatches = append(mismatches, fmt.Sprintf("MRR %.3f != %.3f", observed.MRR, expected.MRR))
	}
	if round1(observed.ReplyMedian/1000) != round1(float64(expected.ReplyMedianChars)/1000) {
		mismatches = append(mismatches, fmt.Sprintf("reply median %.1fk != %.1fk", observed.ReplyMedian/1000, float64(expected.ReplyMedianChars)/1000))
	}
	return len(mismatches) == 0, mismatches
}

func round3(x float64) float64 {
	return math.Round(x*1000) / 1000
}

// ReproducePublishedBM25 runs score.py over the pinned published BM25 hits for
// every requested set and compares each observed row with the README table.
func ReproducePublishedBM25(ctx context.Context, python, scorePy string, paths Paths, pins *Pins, sets []SetSpec) ([]ReproduceResult, bool, error) {
	results := make([]ReproduceResult, 0, len(sets))
	allMatch := true
	for _, set := range sets {
		hitsPath := paths.PublishedHitsDir + "/" + set.Name + "/bm25.jsonl"
		sha, _, err := FileSHA256(hitsPath)
		if err != nil {
			return nil, false, fmt.Errorf("recall-eval: hash published BM25 hits for %s: %w", set.Name, err)
		}
		out, err := RunScorePy(ctx, python, scorePy, paths.QuestionsPath(set), hitsPath)
		if err != nil {
			return nil, false, err
		}
		expected, ok := pins.PublishedBM25[set.Name]
		if !ok {
			return nil, false, fmt.Errorf("recall-eval: no published BM25 row pinned for set %s", set.Name)
		}
		match, mismatches := ComparePublished(out.Metrics, expected)
		if !match {
			allMatch = false
		}
		results = append(results, ReproduceResult{
			Set:        set.Name,
			HitsFile:   "published-hits/" + pins.PublishedHitsRevision + "/" + set.Name + "/bm25.jsonl",
			HitsSHA256: sha,
			Expected:   expected,
			Observed:   out.Metrics,
			Match:      match,
			Mismatches: mismatches,
		})
	}
	return results, allMatch, nil
}
