package recalleval

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const scannerBufferBytes = 64 * 1024 * 1024

// Gold is one gold message reference (session_id and 0-based message position).
type Gold struct {
	SessionID string `json:"session_id"`
	Message   int    `json:"message"`
}

// Question is one line of a questions*.jsonl file.
type Question struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Question   string `json:"question"`
	QuestionEN string `json:"question_en,omitempty"`
	Gold       []Gold `json:"gold"`
	Quote      string `json:"quote,omitempty"`
}

// SessionEntry is one line of a sessions*.jsonl file.
type SessionEntry struct {
	Repo      string  `json:"repo"`
	Revision  *string `json:"revision"`
	Path      string  `json:"path"`
	SessionID string  `json:"session_id"`
}

// MessageRecord is one extracted non-empty message from the parquet traces.
type MessageRecord struct {
	SessionID string `json:"session_id"`
	Harness   string `json:"harness"`
	Message   int    `json:"message"`
	Text      string `json:"text"`
}

// ExtractedSummary is the loaded message set for one set.
type ExtractedSummary struct {
	Sessions  int
	Messages  int
	Harnesses map[string]int
}

// readJSONL decodes every non-empty line of path with decode.
func readJSONL(path string, decode func(line []byte) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), scannerBufferBytes)
	line := 0
	for scanner.Scan() {
		line++
		raw := scanner.Bytes()
		if len(strings.TrimSpace(string(raw))) == 0 {
			continue
		}
		if err := decode(raw); err != nil {
			return fmt.Errorf("%s:%d: %w", path, line, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// LoadQuestions loads and validates one questions JSONL file.
func LoadQuestions(path string) ([]Question, error) {
	var out []Question
	seen := map[string]bool{}
	err := readJSONL(path, func(raw []byte) error {
		var q Question
		if err := json.Unmarshal(raw, &q); err != nil {
			return err
		}
		if strings.TrimSpace(q.ID) == "" {
			return fmt.Errorf("question has empty id")
		}
		if seen[q.ID] {
			return fmt.Errorf("duplicate question id %q", q.ID)
		}
		seen[q.ID] = true
		if strings.TrimSpace(q.Question) == "" {
			return fmt.Errorf("question %q has empty text", q.ID)
		}
		if len(q.Gold) == 0 {
			return fmt.Errorf("question %q has empty gold", q.ID)
		}
		for _, g := range q.Gold {
			if strings.TrimSpace(g.SessionID) == "" || g.Message < 0 {
				return fmt.Errorf("question %q has invalid gold reference", q.ID)
			}
		}
		out = append(out, q)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("recall-eval: load questions %s: %w", path, err)
	}
	return out, nil
}

// LoadSessions loads one sessions JSONL file.
func LoadSessions(path string) ([]SessionEntry, error) {
	var out []SessionEntry
	seen := map[string]bool{}
	err := readJSONL(path, func(raw []byte) error {
		var e SessionEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			return err
		}
		if strings.TrimSpace(e.SessionID) == "" {
			return fmt.Errorf("session entry has empty session_id")
		}
		if seen[e.SessionID] {
			return fmt.Errorf("duplicate session_id %q", e.SessionID)
		}
		seen[e.SessionID] = true
		out = append(out, e)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("recall-eval: load sessions %s: %w", path, err)
	}
	return out, nil
}

// LoadExtractedMessages loads the extracted message JSONL for a set and
// verifies its counts against the pinned expectation when one exists.
func LoadExtractedMessages(path, set string, pins *Pins) ([]MessageRecord, ExtractedSummary, error) {
	var out []MessageRecord
	summary := ExtractedSummary{Harnesses: map[string]int{}}
	sessionSet := map[string]bool{}
	err := readJSONL(path, func(raw []byte) error {
		var rec MessageRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			return err
		}
		if strings.TrimSpace(rec.SessionID) == "" {
			return fmt.Errorf("message record has empty session_id")
		}
		if rec.Message < 0 {
			return fmt.Errorf("message record has negative message index")
		}
		if strings.TrimSpace(rec.Text) == "" {
			return fmt.Errorf("message record %s:%d has empty text", rec.SessionID, rec.Message)
		}
		sessionSet[rec.SessionID] = true
		harness := strings.TrimSpace(rec.Harness)
		if harness == "" {
			harness = "unknown"
			rec.Harness = harness
		}
		summary.Harnesses[harness]++
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, ExtractedSummary{}, fmt.Errorf("recall-eval: load extracted messages %s: %w", path, err)
	}
	summary.Sessions = len(sessionSet)
	summary.Messages = len(out)
	if pins != nil {
		if want, ok := pins.ExtractedCounts[set]; ok {
			if want.Sessions != 0 && want.Sessions != summary.Sessions {
				return nil, ExtractedSummary{}, fmt.Errorf("recall-eval: set %s extracted sessions = %d, want pinned %d", set, summary.Sessions, want.Sessions)
			}
			if want.Messages != 0 && want.Messages != summary.Messages {
				return nil, ExtractedSummary{}, fmt.Errorf("recall-eval: set %s extracted messages = %d, want pinned %d", set, summary.Messages, want.Messages)
			}
		}
	}
	return out, summary, nil
}

// QuestionsPath returns the questions file path for a set in the repo clone.
func (p Paths) QuestionsPath(set SetSpec) string {
	return joinSlash(p.RepoDir, set.Questions)
}

// SessionsPath returns the sessions file path for a set in the repo clone.
func (p Paths) SessionsPath(set SetSpec) string {
	return joinSlash(p.RepoDir, set.Sessions)
}

// ExtractedPath returns the extracted messages JSONL path for a set.
func (p Paths) ExtractedPath(set SetSpec) string {
	return joinSlash(p.ExtractedDir, set.Name+".jsonl")
}

func joinSlash(base, rel string) string {
	return base + string(os.PathSeparator) + strings.ReplaceAll(rel, "/", string(os.PathSeparator))
}
