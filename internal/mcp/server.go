package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	codeParseError     = -32700
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
)

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type serverInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type initializeResult struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    map[string]any `json:"capabilities"`
	ServerInfo      serverInfo     `json:"serverInfo"`
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolCallResult struct {
	Content []toolContent `json:"content"`
	IsError bool          `json:"isError"`
}

// Server implements the MCP stdio transport (newline-delimited JSON-RPC 2.0).
type Server struct {
	handler ToolHandler
}

func NewServer(handler ToolHandler) *Server {
	return &Server{handler: handler}
}

// Serve reads one JSON-RPC message per line until EOF and writes protocol
// responses to out. Blank lines are ignored; clean EOF returns nil.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	if s.handler == nil {
		return errors.New("mcp: nil tool handler")
	}
	reader := bufio.NewReader(in)
	for {
		line, readErr := reader.ReadBytes('\n')
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
			if err := s.handleLine(ctx, trimmed, out); err != nil {
				return err
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return fmt.Errorf("mcp: read input: %w", readErr)
		}
	}
}

func (s *Server) handleLine(ctx context.Context, line []byte, out io.Writer) error {
	nullID := json.RawMessage("null")
	if !json.Valid(line) {
		return s.writeError(out, nullID, codeParseError, "Parse error")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(line, &fields); err != nil || fields == nil {
		return s.writeError(out, nullID, codeInvalidParams, "Invalid Request")
	}

	idRaw, hasID := fields["id"]
	if hasID && !isValidID(idRaw) {
		return s.writeError(out, nullID, codeInvalidParams, "Invalid Request: id must be a string or number")
	}
	errorID := nullID
	if hasID {
		errorID = idRaw
	}

	jsonrpcRaw, ok := fields["jsonrpc"]
	if !ok {
		return s.writeError(out, errorID, codeInvalidParams, "Invalid Request: missing jsonrpc")
	}
	version, err := decodeJSONString("jsonrpc", jsonrpcRaw)
	if err != nil || version != JSONRPCVersion {
		return s.writeError(out, errorID, codeInvalidParams, "Invalid Request: jsonrpc must be \"2.0\"")
	}
	methodRaw, ok := fields["method"]
	if !ok {
		return s.writeError(out, errorID, codeInvalidParams, "Invalid Request: missing method")
	}
	method, err := decodeJSONString("method", methodRaw)
	if err != nil || strings.TrimSpace(method) == "" {
		return s.writeError(out, errorID, codeInvalidParams, "Invalid Request: method must be a non-empty string")
	}
	if strings.HasPrefix(method, "notifications/") {
		return nil
	}
	if !hasID {
		return nil
	}

	params := fields["params"]
	switch method {
	case "initialize":
		return s.handleInitialize(params, idRaw, out)
	case "ping":
		return s.handlePing(params, idRaw, out)
	case "tools/list":
		return s.handleToolsList(params, idRaw, out)
	case "tools/call":
		return s.handleToolsCall(ctx, params, idRaw, out)
	default:
		return s.writeError(out, idRaw, codeMethodNotFound, "Method not found")
	}
}

func (s *Server) handleInitialize(params json.RawMessage, id json.RawMessage, out io.Writer) error {
	obj, err := parseJSONObject(params, true)
	if err != nil {
		return s.writeError(out, id, codeInvalidParams, "Invalid params: params must be an object")
	}
	requested := ""
	if raw, ok := obj["protocolVersion"]; ok {
		requested, err = decodeJSONString("protocolVersion", raw)
		if err != nil {
			return s.writeError(out, id, codeInvalidParams, "Invalid params: protocolVersion must be a string")
		}
	}
	result := initializeResult{
		ProtocolVersion: negotiateProtocolVersion(requested),
		Capabilities:    map[string]any{"tools": map[string]any{}},
		ServerInfo:      serverInfo{Name: ServerName, Version: ServerVersion},
	}
	return s.writeResult(out, id, result)
}

func (s *Server) handlePing(params json.RawMessage, id json.RawMessage, out io.Writer) error {
	if _, err := parseJSONObject(params, true); err != nil {
		return s.writeError(out, id, codeInvalidParams, "Invalid params: params must be an object")
	}
	return s.writeResult(out, id, struct{}{})
}

func (s *Server) handleToolsList(params json.RawMessage, id json.RawMessage, out io.Writer) error {
	if _, err := parseJSONObject(params, true); err != nil {
		return s.writeError(out, id, codeInvalidParams, "Invalid params: params must be an object")
	}
	tools := s.handler.Tools()
	if tools == nil {
		tools = []Tool{}
	}
	return s.writeResult(out, id, struct {
		Tools []Tool `json:"tools"`
	}{Tools: tools})
}

func (s *Server) handleToolsCall(ctx context.Context, params json.RawMessage, id json.RawMessage, out io.Writer) error {
	obj, err := parseJSONObject(params, false)
	if err != nil {
		return s.writeError(out, id, codeInvalidParams, "Invalid params: params must be an object")
	}
	nameRaw, ok := obj["name"]
	if !ok {
		return s.writeError(out, id, codeInvalidParams, "Invalid params: tool name is required")
	}
	name, err := decodeJSONString("name", nameRaw)
	if err != nil || strings.TrimSpace(name) == "" {
		return s.writeError(out, id, codeInvalidParams, "Invalid params: name must be a non-empty string")
	}
	argsRaw, ok := obj["arguments"]
	if !ok {
		argsRaw = json.RawMessage("{}")
	}
	payload, callErr := s.handler.CallTool(ctx, name, argsRaw)
	if callErr != nil {
		return s.writeResult(out, id, toolCallResult{
			Content: []toolContent{{Type: "text", Text: shortError(callErr)}},
			IsError: true,
		})
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return s.writeResult(out, id, toolCallResult{
			Content: []toolContent{{Type: "text", Text: "failed to encode tool result"}},
			IsError: true,
		})
	}
	return s.writeResult(out, id, toolCallResult{
		Content: []toolContent{{Type: "text", Text: string(data)}},
		IsError: false,
	})
}

func shortError(err error) string {
	msg := strings.TrimSpace(err.Error())
	if msg == "" {
		return "tool error"
	}
	return msg
}

func (s *Server) writeResult(out io.Writer, id json.RawMessage, result any) error {
	return writeJSON(out, rpcResponse{JSONRPC: JSONRPCVersion, ID: id, Result: result})
}

func (s *Server) writeError(out io.Writer, id json.RawMessage, code int, message string) error {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return writeJSON(out, rpcResponse{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Error:   &rpcError{Code: code, Message: message},
	})
}

func writeJSON(out io.Writer, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("mcp: encode response: %w", err)
	}
	data = append(data, '\n')
	if _, err := out.Write(data); err != nil {
		return fmt.Errorf("mcp: write response: %w", err)
	}
	return nil
}
