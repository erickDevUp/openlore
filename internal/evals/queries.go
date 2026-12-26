package evals

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// QueryModeFrozenJSON marks report metadata for runs whose evaluated queries
// came from a frozen queries JSON file instead of the dataset.
const QueryModeFrozenJSON = "frozen-json"

// QueriesJSONMetadata records the frozen query override input in report metadata.
type QueriesJSONMetadata struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Model  string `json:"model,omitempty"`
}

type frozenQueriesFile struct {
	Generator *struct {
		Model string `json:"model"`
	} `json:"generator"`
	Queries map[string]string `json:"queries"`
}

// loadFrozenQueries reads and validates a frozen queries JSON file against the
// loaded cases. It returns the validated id->query map and its metadata copy.
func loadFrozenQueries(path string, cases []Case) (map[string]string, *QueriesJSONMetadata, error) {
	queryPath := strings.TrimSpace(path)
	if queryPath == "" {
		return nil, nil, errors.New("evals: queries JSON path must be non-empty")
	}
	data, err := os.ReadFile(queryPath)
	if err != nil {
		return nil, nil, fmt.Errorf("evals: read queries JSON %q: %w", queryPath, err)
	}
	var file frozenQueriesFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, nil, fmt.Errorf("evals: decode queries JSON %q: %w", queryPath, err)
	}
	if file.Queries == nil {
		return nil, nil, fmt.Errorf("evals: queries JSON %q: missing non-null \"queries\" object", queryPath)
	}
	caseIDs := make(map[string]bool, len(cases))
	for _, c := range cases {
		caseIDs[c.ID] = true
	}
	var missing, unknown, empty []string
	for _, c := range cases {
		q, ok := file.Queries[c.ID]
		if !ok {
			missing = append(missing, c.ID)
			continue
		}
		if strings.TrimSpace(q) == "" {
			empty = append(empty, c.ID)
		}
	}
	for id := range file.Queries {
		if !caseIDs[id] {
			unknown = append(unknown, id)
		}
	}
	sort.Strings(missing)
	sort.Strings(unknown)
	sort.Strings(empty)
	problems := make([]string, 0, 3)
	if len(missing) > 0 {
		problems = append(problems, "missing query overrides for case ids: "+quoteIDs(missing))
	}
	if len(unknown) > 0 {
		problems = append(problems, "unknown query override case ids: "+quoteIDs(unknown))
	}
	if len(empty) > 0 {
		problems = append(problems, "empty query overrides for case ids: "+quoteIDs(empty))
	}
	if len(problems) > 0 {
		return nil, nil, fmt.Errorf("evals: queries JSON %q: %s", queryPath, strings.Join(problems, "; "))
	}
	queries := make(map[string]string, len(file.Queries))
	for id, q := range file.Queries {
		queries[id] = q
	}
	sum := sha256.Sum256(data)
	meta := &QueriesJSONMetadata{
		Path:   filepath.ToSlash(queryPath),
		SHA256: hex.EncodeToString(sum[:]),
	}
	if file.Generator != nil {
		meta.Model = file.Generator.Model
	}
	return queries, meta, nil
}

func quoteIDs(ids []string) string {
	quoted := make([]string, len(ids))
	for i, id := range ids {
		quoted[i] = fmt.Sprintf("%q", id)
	}
	return strings.Join(quoted, ", ")
}
