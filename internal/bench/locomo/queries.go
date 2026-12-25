package locomo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// FrozenQueriesSchemaVersion is the schema version of the frozen query file.
const FrozenQueriesSchemaVersion = 1

// FrozenQueryGenerator records how the frozen query file was produced.
type FrozenQueryGenerator struct {
	Tool          string `json:"tool"`
	KiloVersion   string `json:"kilo_version,omitempty"`
	Model         string `json:"model"`
	PromptSHA256  string `json:"prompt_sha256"`
	GeneratedAt   string `json:"generated_at"`
	FallbackCount int    `json:"fallback_count"`
	Note          string `json:"note,omitempty"`
}

// FrozenQueryEntry is one frozen query for a non-adversarial LoCoMo question.
type FrozenQueryEntry struct {
	SampleID       string `json:"sample_id"`
	QAIndex        int    `json:"qa_index"`
	QuestionSHA256 string `json:"question_sha256"`
	Query          string `json:"query"`
	Fallback       bool   `json:"fallback,omitempty"`
	FallbackReason string `json:"fallback_reason,omitempty"`
}

// FrozenQueriesFile is the on-disk frozen query JSON document.
type FrozenQueriesFile struct {
	SchemaVersion int                  `json:"schema_version"`
	DatasetSHA256 string               `json:"dataset_sha256"`
	Generator     FrozenQueryGenerator `json:"generator"`
	Queries       []FrozenQueryEntry   `json:"queries"`
}

// QueriesJSONMeta is the frozen query metadata recorded in a v2 report.
type QueriesJSONMeta struct {
	Path          string `json:"path"`
	SHA256        string `json:"sha256"`
	Entries       int    `json:"entries"`
	Tool          string `json:"tool"`
	KiloVersion   string `json:"kilo_version,omitempty"`
	Model         string `json:"model"`
	PromptSHA256  string `json:"prompt_sha256"`
	GeneratedAt   string `json:"generated_at"`
	FallbackCount int    `json:"fallback_count"`
	Note          string `json:"note,omitempty"`
}

type frozenQueryKey struct {
	SampleID string
	QAIndex  int
}

type frozenQueryValue struct {
	query       string
	questionSHA string
}

// FrozenQueries is a validated frozen query set ready for the harness.
type FrozenQueries struct {
	meta  QueriesJSONMeta
	byKey map[frozenQueryKey]frozenQueryValue
}

// Meta returns report metadata for the loaded frozen query file.
func (q *FrozenQueries) Meta() QueriesJSONMeta {
	return q.meta
}

// Query returns the frozen query for one question, verifying the question hash.
func (q *FrozenQueries) Query(sampleID string, qaIndex int, question string) (string, error) {
	key := frozenQueryKey{SampleID: sampleID, QAIndex: qaIndex}
	value, ok := q.byKey[key]
	if !ok {
		return "", fmt.Errorf("frozen queries: missing entry for %s qa_index %d", sampleID, qaIndex)
	}
	if value.questionSHA != questionSHA256(question) {
		return "", fmt.Errorf("frozen queries: question_sha256 mismatch for %s qa_index %d", sampleID, qaIndex)
	}
	return value.query, nil
}

func questionSHA256(question string) string {
	sum := sha256.Sum256([]byte(question))
	return hex.EncodeToString(sum[:])
}

// LoadFrozenQueries reads and validates a frozen query JSON file against the
// loaded dataset: exact coverage of every non-adversarial question, matching
// question hashes, no duplicates, and non-empty single-line queries.
func LoadFrozenQueries(path, datasetSHA256 string, dataset *Dataset) (*FrozenQueries, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("locomo v2: read queries json %q: %w", path, err)
	}
	sum := sha256.Sum256(data)
	fileSHA := hex.EncodeToString(sum[:])
	var file FrozenQueriesFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("locomo v2: decode queries json %q: %w", path, err)
	}
	if file.SchemaVersion != FrozenQueriesSchemaVersion {
		return nil, fmt.Errorf("locomo v2: queries json schema_version = %d, want %d", file.SchemaVersion, FrozenQueriesSchemaVersion)
	}
	if !strings.EqualFold(file.DatasetSHA256, datasetSHA256) {
		return nil, fmt.Errorf("locomo v2: queries json dataset_sha256 = %q, want %q", file.DatasetSHA256, datasetSHA256)
	}
	if strings.TrimSpace(file.Generator.Tool) == "" || strings.TrimSpace(file.Generator.Model) == "" ||
		strings.TrimSpace(file.Generator.PromptSHA256) == "" || strings.TrimSpace(file.Generator.GeneratedAt) == "" {
		return nil, fmt.Errorf("locomo v2: queries json generator metadata incomplete: %+v", file.Generator)
	}
	byKey := make(map[frozenQueryKey]frozenQueryValue, len(file.Queries))
	fallbacks := 0
	for i, entry := range file.Queries {
		key := frozenQueryKey{SampleID: entry.SampleID, QAIndex: entry.QAIndex}
		if _, dup := byKey[key]; dup {
			return nil, fmt.Errorf("locomo v2: queries json duplicate entry for %s qa_index %d", entry.SampleID, entry.QAIndex)
		}
		if strings.TrimSpace(entry.Query) == "" || strings.TrimSpace(entry.Query) != entry.Query || strings.ContainsAny(entry.Query, "\r\n") {
			return nil, fmt.Errorf("locomo v2: queries json entry %d (%s qa_index %d): query must be non-empty single-line trimmed text", i, entry.SampleID, entry.QAIndex)
		}
		if !isHexSHA256(entry.QuestionSHA256) {
			return nil, fmt.Errorf("locomo v2: queries json entry %d (%s qa_index %d): invalid question_sha256", i, entry.SampleID, entry.QAIndex)
		}
		if entry.Fallback {
			fallbacks++
			if strings.TrimSpace(entry.FallbackReason) == "" {
				return nil, fmt.Errorf("locomo v2: queries json entry %d (%s qa_index %d): fallback entry needs fallback_reason", i, entry.SampleID, entry.QAIndex)
			}
		}
		byKey[key] = frozenQueryValue{query: entry.Query, questionSHA: entry.QuestionSHA256}
	}
	if file.Generator.FallbackCount != fallbacks {
		return nil, fmt.Errorf("locomo v2: queries json fallback_count = %d, want %d from entries", file.Generator.FallbackCount, fallbacks)
	}

	expected := 0
	for _, conv := range dataset.Conversations {
		for i, qa := range conv.QA {
			if qa.Category == CategoryAdversarial {
				continue
			}
			expected++
			key := frozenQueryKey{SampleID: conv.SampleID, QAIndex: i}
			value, ok := byKey[key]
			if !ok {
				return nil, fmt.Errorf("locomo v2: queries json missing entry for %s qa_index %d", conv.SampleID, i)
			}
			if value.questionSHA != questionSHA256(qa.Question) {
				return nil, fmt.Errorf("locomo v2: queries json question_sha256 mismatch for %s qa_index %d", conv.SampleID, i)
			}
		}
	}
	if len(byKey) != expected {
		return nil, fmt.Errorf("locomo v2: queries json has %d entries, want exactly %d non-adversarial questions", len(byKey), expected)
	}
	meta := QueriesJSONMeta{
		Path:          path,
		SHA256:        fileSHA,
		Entries:       len(byKey),
		Tool:          file.Generator.Tool,
		KiloVersion:   file.Generator.KiloVersion,
		Model:         file.Generator.Model,
		PromptSHA256:  file.Generator.PromptSHA256,
		GeneratedAt:   file.Generator.GeneratedAt,
		FallbackCount: fallbacks,
		Note:          file.Generator.Note,
	}
	return &FrozenQueries{meta: meta, byKey: byKey}, nil
}

func isHexSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
