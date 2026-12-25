package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"openlore/internal/features/knowledge"
	"openlore/internal/features/memory"
)

// Backend is the feature surface required by the V1 tools. All calls are
// scoped to the handler's resolved bankID.
type Backend interface {
	memory.Service
	knowledge.Service
}

// ServiceHandler implements ToolHandler over the OpenLore feature services.
type ServiceHandler struct {
	bankID  string
	backend Backend
}

var _ ToolHandler = (*ServiceHandler)(nil)

func NewServiceHandler(bankID string, backend Backend) *ServiceHandler {
	return &ServiceHandler{bankID: bankID, backend: backend}
}

func (h *ServiceHandler) Tools() []Tool {
	return []Tool{
		{
			Name:        "memory_remember",
			Description: "Store a raw event and, when kind is provided, derive a memory from it.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"content": {"type": "string"},
					"kind": {"type": "string"},
					"tags": {"type": "object", "additionalProperties": {"type": "string"}}
				},
				"required": ["content"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "memory_search",
			Description: "Search current memories and events by relevant keywords, hybrid lexical+semantic when the bank has an active embedding model. Pass 2-3 distinctive keywords in the language of the memories (translate the user's question if needed), not the full question. Results may be partial: returned items may not include everything; search again with different keywords if needed. Optional as_of (RFC3339) returns memories valid at that instant instead of now.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {"type": "string"},
					"tags": {"type": "object", "additionalProperties": {"type": "string"}},
					"limit": {"type": "integer", "minimum": 1},
					"as_of": {"type": "string", "description": "RFC3339 timestamp for historical validity-window filtering"}
				},
				"required": ["query"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "memory_get_context",
			Description: "Build a token-budgeted context block from matching current memories and events, including provenance lineage for memories. Optional as_of (RFC3339) filters at that instant.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {"type": "string"},
					"tokens": {"type": "integer", "minimum": 1},
					"as_of": {"type": "string", "description": "RFC3339 timestamp for historical validity-window filtering"}
				},
				"required": ["query"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "memory_read",
			Description: "Read a memory or event with its tags, provenance sources and supersedes chain.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"id": {"type": "string"}
				},
				"required": ["id"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "memory_record_feedback",
			Description: "Record feedback on a memory or event as a feedback event.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"target_type": {"type": "string", "enum": ["memory", "event"]},
					"target_id": {"type": "string"},
					"rating": {"anyOf": [{"type": "string"}, {"type": "number"}]},
					"comment": {"type": "string"}
				},
				"required": ["target_type", "target_id", "rating"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "kb_search",
			Description: "Search curated knowledge-base chunks, hybrid when the bank has an active embedding model.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {"type": "string"},
					"tags": {"type": "object", "additionalProperties": {"type": "string"}},
					"limit": {"type": "integer", "minimum": 1}
				},
				"required": ["query"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "kb_add",
			Description: "Add or replace a knowledge-base document and its chunks.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"source": {"type": "string"},
					"title": {"type": "string"},
					"content": {"type": "string"},
					"tags": {"type": "object", "additionalProperties": {"type": "string"}}
				},
				"required": ["source", "content"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "kb_remove",
			Description: "Remove a knowledge-base document by source or id.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"id": {"type": "string"},
					"source": {"type": "string"}
				},
				"anyOf": [{"required": ["id"]}, {"required": ["source"]}],
				"additionalProperties": false
			}`),
		},
	}
}

func (h *ServiceHandler) CallTool(ctx context.Context, name string, rawArgs json.RawMessage) (any, error) {
	args, err := parseArguments(rawArgs)
	if err != nil {
		return nil, err
	}
	switch name {
	case "memory_remember":
		if err := args.only("content", "kind", "tags"); err != nil {
			return nil, err
		}
		content, err := args.requiredString("content")
		if err != nil {
			return nil, err
		}
		kind, _, err := args.optionalString("kind")
		if err != nil {
			return nil, err
		}
		tagMap, err := args.optionalTags("tags")
		if err != nil {
			return nil, err
		}
		return h.backend.Remember(ctx, h.bankID, memory.RememberInput{Content: content, Kind: kind, Tags: tagMap})

	case "memory_search":
		if err := args.only("query", "tags", "limit", "as_of"); err != nil {
			return nil, err
		}
		query, err := args.requiredString("query")
		if err != nil {
			return nil, err
		}
		tagMap, err := args.optionalTags("tags")
		if err != nil {
			return nil, err
		}
		limit, err := args.optionalInt("limit")
		if err != nil {
			return nil, err
		}
		asOf, err := args.optionalTime("as_of")
		if err != nil {
			return nil, err
		}
		return h.backend.Search(ctx, h.bankID, memory.SearchInput{Query: query, Tags: tagMap, Limit: limit, AsOf: asOf})

	case "memory_get_context":
		if err := args.only("query", "tokens", "as_of"); err != nil {
			return nil, err
		}
		query, err := args.requiredString("query")
		if err != nil {
			return nil, err
		}
		tokens, err := args.optionalInt("tokens")
		if err != nil {
			return nil, err
		}
		asOf, err := args.optionalTime("as_of")
		if err != nil {
			return nil, err
		}
		return h.backend.GetContext(ctx, h.bankID, memory.ContextInput{Query: query, Tokens: tokens, AsOf: asOf})

	case "memory_read":
		if err := args.only("id"); err != nil {
			return nil, err
		}
		id, err := args.requiredString("id")
		if err != nil {
			return nil, err
		}
		return h.backend.Read(ctx, h.bankID, id)

	case "memory_record_feedback":
		if err := args.only("target_type", "target_id", "rating", "comment"); err != nil {
			return nil, err
		}
		targetType, err := args.requiredString("target_type")
		if err != nil {
			return nil, err
		}
		if targetType != memory.TargetMemory && targetType != memory.TargetEvent {
			return nil, errors.New(`target_type must be "memory" or "event"`)
		}
		targetID, err := args.requiredString("target_id")
		if err != nil {
			return nil, err
		}
		rating, err := args.requiredRating("rating")
		if err != nil {
			return nil, err
		}
		comment, _, err := args.optionalString("comment")
		if err != nil {
			return nil, err
		}
		return h.backend.RecordFeedback(ctx, h.bankID, memory.FeedbackInput{
			TargetType: targetType,
			TargetID:   targetID,
			Rating:     rating,
			Comment:    comment,
		})

	case "kb_search":
		if err := args.only("query", "tags", "limit"); err != nil {
			return nil, err
		}
		query, err := args.requiredString("query")
		if err != nil {
			return nil, err
		}
		tagMap, err := args.optionalTags("tags")
		if err != nil {
			return nil, err
		}
		limit, err := args.optionalInt("limit")
		if err != nil {
			return nil, err
		}
		return h.backend.SearchKB(ctx, h.bankID, knowledge.SearchInput{Query: query, Tags: tagMap, Limit: limit})

	case "kb_add":
		if err := args.only("source", "title", "content", "tags"); err != nil {
			return nil, err
		}
		source, err := args.requiredString("source")
		if err != nil {
			return nil, err
		}
		content, err := args.requiredString("content")
		if err != nil {
			return nil, err
		}
		var titlePtr *string
		if title, present, err := args.optionalString("title"); err != nil {
			return nil, err
		} else if present {
			titlePtr = &title
		}
		tagMap, err := args.optionalTags("tags")
		if err != nil {
			return nil, err
		}
		return h.backend.AddDocument(ctx, h.bankID, knowledge.AddInput{
			Source:  source,
			Title:   titlePtr,
			Content: content,
			Tags:    tagMap,
		})

	case "kb_remove":
		if err := args.only("id", "source"); err != nil {
			return nil, err
		}
		id, idPresent, err := args.optionalString("id")
		if err != nil {
			return nil, err
		}
		source, sourcePresent, err := args.optionalString("source")
		if err != nil {
			return nil, err
		}
		hasID := idPresent && strings.TrimSpace(id) != ""
		hasSource := sourcePresent && strings.TrimSpace(source) != ""
		if hasID == hasSource {
			return nil, errors.New("exactly one of id or source is required")
		}
		if !hasID {
			id = ""
		}
		if !hasSource {
			source = ""
		}
		return h.backend.RemoveDocument(ctx, h.bankID, knowledge.RemoveInput{ID: id, Source: source})

	default:
		return nil, fmt.Errorf("unknown tool %q", name)
	}
}

type arguments map[string]json.RawMessage

func parseArguments(raw json.RawMessage) (arguments, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return arguments{}, nil
	}
	if trimmed[0] != '{' {
		return nil, errors.New("arguments must be a JSON object")
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &values); err != nil {
		return nil, errors.New("arguments must be a JSON object")
	}
	if values == nil {
		values = map[string]json.RawMessage{}
	}
	return arguments(values), nil
}

func (a arguments) only(allowed ...string) error {
	set := make(map[string]bool, len(allowed))
	for _, name := range allowed {
		set[name] = true
	}
	var unknown []string
	for name := range a {
		if !set[name] {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	if len(unknown) == 1 {
		return fmt.Errorf("unknown field %q", unknown[0])
	}
	return fmt.Errorf("unknown fields %q", unknown)
}

func (a arguments) requiredString(name string) (string, error) {
	raw, ok := a[name]
	if !ok {
		return "", fmt.Errorf("%s is required", name)
	}
	value, err := decodeJSONString(name, raw)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%s must be non-empty", name)
	}
	return value, nil
}

func (a arguments) optionalString(name string) (string, bool, error) {
	raw, ok := a[name]
	if !ok {
		return "", false, nil
	}
	value, err := decodeJSONString(name, raw)
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (a arguments) optionalInt(name string) (*int, error) {
	raw, ok := a[name]
	if !ok {
		return nil, nil
	}
	value, err := decodeJSONInt(name, raw)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func (a arguments) optionalTime(name string) (*time.Time, error) {
	raw, ok := a[name]
	if !ok {
		return nil, nil
	}
	value, err := decodeJSONString(name, raw)
	if err != nil {
		return nil, err
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, fmt.Errorf("%s must be an RFC3339 timestamp", name)
	}
	return &parsed, nil
}

func (a arguments) optionalTags(name string) (map[string]string, error) {
	raw, ok := a[name]
	if !ok {
		return nil, nil
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, fmt.Errorf("%s must be an object of strings", name)
	}
	var tags map[string]string
	if err := json.Unmarshal(trimmed, &tags); err != nil {
		return nil, fmt.Errorf("%s must be an object of strings", name)
	}
	if tags == nil {
		tags = map[string]string{}
	}
	return tags, nil
}

func (a arguments) requiredRating(name string) (memory.Rating, error) {
	raw, ok := a[name]
	if !ok {
		return "", fmt.Errorf("%s is required", name)
	}
	var rating memory.Rating
	if err := json.Unmarshal(raw, &rating); err != nil {
		return "", fmt.Errorf("%s must be a non-empty string or number", name)
	}
	return rating, nil
}
