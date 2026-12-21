package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
)

const (
	JSONRPCVersion     = "2.0"
	ServerName         = "openlore"
	ServerVersion      = "0.1.0"
	DefaultProtocolVer = "2025-06-18"
)

var supportedProtocolVersions = map[string]bool{
	"2024-11-05": true,
	"2025-03-26": true,
	"2025-06-18": true,
	"2025-11-25": true,
}

func negotiateProtocolVersion(requested string) string {
	if supportedProtocolVersions[requested] {
		return requested
	}
	return DefaultProtocolVer
}

// Tool is a tools/list entry.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// ToolHandler exposes the V1 tools to the JSON-RPC server. The handler owns
// bank identity; tool arguments never carry or override bank_id.
type ToolHandler interface {
	Tools() []Tool
	CallTool(ctx context.Context, name string, arguments json.RawMessage) (any, error)
}

func parseJSONObject(raw json.RawMessage, allowEmpty bool) (map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		if allowEmpty {
			return map[string]json.RawMessage{}, nil
		}
		return nil, fmt.Errorf("expected a JSON object")
	}
	if trimmed[0] != '{' {
		return nil, fmt.Errorf("expected a JSON object")
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return nil, fmt.Errorf("expected a JSON object")
	}
	if obj == nil {
		obj = map[string]json.RawMessage{}
	}
	return obj, nil
}

func decodeJSONString(field string, raw json.RawMessage) (string, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return "", fmt.Errorf("%s must be a string", field)
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", fmt.Errorf("%s must be a string", field)
	}
	return s, nil
}

func decodeJSONInt(field string, raw json.RawMessage) (int, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return 0, fmt.Errorf("%s must be an integer", field)
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, fmt.Errorf("%s must be an integer", field)
	}
	return n, nil
}

func isValidID(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	if trimmed[0] == '"' {
		return true
	}
	return trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9')
}
