package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"openlore/internal/infra/sqlite"
	"openlore/internal/modelregistry"
)

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcErrorBody   `json:"error"`
}

type rpcErrorBody struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolResultBody struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

type mcpRun struct {
	stdout   string
	stderr   string
	exitCode int
}

func rpcID(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func rpcLine(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	return string(b)
}

func requestLine(t *testing.T, id any, method string, params any) string {
	t.Helper()
	req := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		req["params"] = params
	}
	return rpcLine(t, req)
}

func initializeLine(t *testing.T, id any, version string) string {
	t.Helper()
	return requestLine(t, id, "initialize", map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "test-client", "version": "1.0"},
	})
}

const initializedNotification = `{"jsonrpc":"2.0","method":"notifications/initialized"}`

func runMCPProcess(t *testing.T, bin, dir string, env, args, lines []string) mcpRun {
	t.Helper()
	cmd := exec.Command(bin, append([]string{"mcp"}, args...)...)
	cmd.Dir = dir
	filtered := make([]string, 0, len(os.Environ())+len(env))
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "OPENLORE_") {
			filtered = append(filtered, kv)
		}
	}
	cmd.Env = append(filtered, env...)
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run openlore mcp: %v", err)
		}
	}
	return mcpRun{stdout: stdout.String(), stderr: stderr.String(), exitCode: code}
}

func parseStdoutMessages(t *testing.T, stdout string) []rpcMessage {
	t.Helper()
	if stdout == "" {
		return nil
	}
	lines := strings.Split(stdout, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	msgs := make([]rpcMessage, 0, len(lines))
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			t.Fatalf("stdout line %d is blank; stdout must carry only protocol JSON:\n%s", i, stdout)
		}
		var msg rpcMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("stdout line %d is not JSON: %q: %v", i, line, err)
		}
		if msg.JSONRPC != "2.0" {
			t.Fatalf("stdout line %d jsonrpc = %q, want 2.0", i, msg.JSONRPC)
		}
		if len(bytes.TrimSpace(msg.ID)) == 0 {
			t.Fatalf("stdout line %d missing id: %q", i, line)
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

func findByID(t *testing.T, msgs []rpcMessage, id any) rpcMessage {
	t.Helper()
	want := rpcID(id)
	for _, msg := range msgs {
		if string(bytes.TrimSpace(msg.ID)) == want {
			return msg
		}
	}
	t.Fatalf("no response with id %s in %+v", want, msgs)
	return rpcMessage{}
}

func decodeToolResult(t *testing.T, msg rpcMessage) (toolResultBody, map[string]any, string) {
	t.Helper()
	if msg.Error != nil {
		t.Fatalf("unexpected JSON-RPC error: %+v", msg.Error)
	}
	var body toolResultBody
	if err := json.Unmarshal(msg.Result, &body); err != nil {
		t.Fatalf("decode tools/call result: %v (result %s)", err, msg.Result)
	}
	if len(body.Content) != 1 || body.Content[0].Type != "text" {
		t.Fatalf("tool result content = %+v, want one text item", body.Content)
	}
	if body.IsError {
		return body, nil, body.Content[0].Text
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(body.Content[0].Text), &payload); err != nil {
		t.Fatalf("tool text is not a JSON object: %q: %v", body.Content[0].Text, err)
	}
	return body, payload, ""
}

func toolCallLine(t *testing.T, id any, name string, args any) string {
	t.Helper()
	return requestLine(t, id, "tools/call", map[string]any{"name": name, "arguments": args})
}

func requireString(t *testing.T, m map[string]any, key string) string {
	t.Helper()
	v, ok := m[key]
	if !ok {
		t.Fatalf("missing key %q in %v", key, m)
	}
	s, ok := v.(string)
	if !ok || s == "" {
		t.Fatalf("key %q = %#v, want non-empty string", key, v)
	}
	return s
}

func TestMCPHelp(t *testing.T) {
	bin := buildBinary(t)
	helpOut, err := runCLI(t, bin, t.TempDir(), nil, "mcp", "--help")
	if err != nil {
		t.Fatalf("mcp --help failed: %v\n%s", err, helpOut)
	}
	for _, want := range []string{"--db", "--bank", "OPENLORE_DB", "OPENLORE_BANK", "openlore.db", "default", "stdio"} {
		if !strings.Contains(helpOut, want) {
			t.Errorf("mcp help missing %q:\n%s", want, helpOut)
		}
	}
	topHelp, err := runCLI(t, bin, t.TempDir(), nil, "--help")
	if err != nil || !strings.Contains(topHelp, "mcp") {
		t.Fatalf("top-level help = %q, %v", topHelp, err)
	}
}

func TestIsolateMCPStdout(t *testing.T) {
	origOut, origErr := os.Stdout, os.Stderr
	defer func() { os.Stdout, os.Stderr = origOut, origErr }()
	outFile, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatalf("create stdout temp: %v", err)
	}
	defer outFile.Close()
	errFile, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatalf("create stderr temp: %v", err)
	}
	defer errFile.Close()
	os.Stdout, os.Stderr = outFile, errFile

	isolateMCPStdout(outFile)
	if os.Stdout != errFile {
		t.Fatal("MCP protocol stdout was not redirected to stderr")
	}

	var buf bytes.Buffer
	os.Stdout = outFile
	isolateMCPStdout(&buf)
	if os.Stdout != outFile {
		t.Fatal("non-os.Stdout writer changed global os.Stdout")
	}
}

func TestMCPStdioLexicalToolsEndToEnd(t *testing.T) {
	bin := buildBinary(t)
	work := t.TempDir()
	dbPath := filepath.Join(work, "state.db")
	createLexicalBank(t, dbPath, "testbank")
	modelCache := filepath.Join(work, "model-cache-must-not-exist")
	env := []string{"OPENLORE_MODEL_CACHE=" + modelCache}
	args := []string{"--db", dbPath, "--bank", "testbank"}

	// Session 1: handshake, tools/list, remember, search, context.
	session1 := []string{
		initializeLine(t, 1, "2024-11-05"),
		initializedNotification,
		requestLine(t, "ping-abc", "ping", nil),
		requestLine(t, 2, "tools/list", map[string]any{}),
		toolCallLine(t, 3, "memory_remember", map[string]any{
			"content": "Prefiere café sin azúcar",
			"kind":    "preference",
			"tags":    map[string]string{"user": "u1"},
		}),
		toolCallLine(t, 4, "memory_remember", map[string]any{
			"content": "mensaje crudo evento",
			"tags":    map[string]string{"user": "u1"},
		}),
		toolCallLine(t, 5, "memory_search", map[string]any{"query": "café", "as_of": "2026-01-01T00:00:00Z"}),
		toolCallLine(t, 6, "memory_get_context", map[string]any{"query": "café", "tokens": 120}),
	}
	run1 := runMCPProcess(t, bin, work, env, args, session1)
	if run1.exitCode != 0 {
		t.Fatalf("session 1 exit = %d, stderr:\n%s\nstdout:\n%s", run1.exitCode, run1.stderr, run1.stdout)
	}
	if strings.TrimSpace(run1.stderr) != "" {
		t.Fatalf("session 1 stderr not empty:\n%s", run1.stderr)
	}
	msgs1 := parseStdoutMessages(t, run1.stdout)
	if len(msgs1) != 7 { // initialize + ping + tools/list + 4 tool calls
		t.Fatalf("session 1 responses = %d, want 7:\n%s", len(msgs1), run1.stdout)
	}

	initMsg := findByID(t, msgs1, 1)
	if initMsg.Error != nil {
		t.Fatalf("initialize error: %+v", initMsg.Error)
	}
	var initResult struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(initMsg.Result, &initResult); err != nil {
		t.Fatalf("decode initialize: %v", err)
	}
	if initResult.ProtocolVersion != "2024-11-05" {
		t.Fatalf("protocolVersion = %q, want echoed 2024-11-05", initResult.ProtocolVersion)
	}
	if _, ok := initResult.Capabilities["tools"]; !ok {
		t.Fatalf("capabilities = %v, want tools", initResult.Capabilities)
	}
	if initResult.ServerInfo.Name != "openlore" || initResult.ServerInfo.Version == "" {
		t.Fatalf("serverInfo = %+v", initResult.ServerInfo)
	}

	pingMsg := findByID(t, msgs1, "ping-abc")
	if pingMsg.Error != nil || string(bytes.TrimSpace(pingMsg.Result)) != "{}" {
		t.Fatalf("ping result = %s error=%+v, want {}", pingMsg.Result, pingMsg.Error)
	}

	toolsMsg := findByID(t, msgs1, 2)
	if toolsMsg.Error != nil {
		t.Fatalf("tools/list error: %+v", toolsMsg.Error)
	}
	var toolsList struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(toolsMsg.Result, &toolsList); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	wantNames := []string{
		"memory_remember", "memory_search", "memory_get_context", "memory_read",
		"memory_record_feedback", "kb_search", "kb_add", "kb_remove",
	}
	if len(toolsList.Tools) != len(wantNames) {
		t.Fatalf("tools count = %d, want %d", len(toolsList.Tools), len(wantNames))
	}
	for i, want := range wantNames {
		tool := toolsList.Tools[i]
		if tool.Name != want {
			t.Fatalf("tool[%d] name = %q, want %q", i, tool.Name, want)
		}
		if tool.Description == "" {
			t.Errorf("tool %q has empty description", want)
		}
		if tool.InputSchema["type"] != "object" {
			t.Errorf("tool %q inputSchema.type = %v, want object", want, tool.InputSchema["type"])
		}
		props, ok := tool.InputSchema["properties"].(map[string]any)
		if !ok || len(props) == 0 {
			t.Errorf("tool %q missing properties: %v", want, tool.InputSchema)
		}
		if _, hasBank := props["bank_id"]; hasBank {
			t.Errorf("tool %q inputSchema must not expose bank_id", want)
		}
		if tool.InputSchema["additionalProperties"] != false {
			t.Errorf("tool %q additionalProperties = %v, want false", want, tool.InputSchema["additionalProperties"])
		}
		if want != "kb_remove" {
			if _, ok := tool.InputSchema["required"].([]any); !ok {
				t.Errorf("tool %q missing required array", want)
			}
		}
	}
	feedbackTool := toolsList.Tools[4].InputSchema
	targetTypeProps := feedbackTool["properties"].(map[string]any)["target_type"].(map[string]any)
	if _, ok := targetTypeProps["enum"]; !ok {
		t.Errorf("memory_record_feedback target_type missing enum: %v", targetTypeProps)
	}

	_, remember1, errText := decodeToolResult(t, findByID(t, msgs1, 3))
	if errText != "" {
		t.Fatalf("memory_remember kind error: %s", errText)
	}
	eventIDs1, ok := remember1["event_ids"].([]any)
	if !ok || len(eventIDs1) != 1 {
		t.Fatalf("remember event_ids = %v", remember1)
	}
	eventID1 := eventIDs1[0].(string)

	_, remember2, errText := decodeToolResult(t, findByID(t, msgs1, 4))
	if errText != "" {
		t.Fatalf("memory_remember raw error: %s", errText)
	}
	eventIDs2, ok := remember2["event_ids"].([]any)
	if !ok || len(eventIDs2) != 1 {
		t.Fatalf("remember raw event_ids = %v", remember2)
	}
	eventID2 := eventIDs2[0].(string)

	_, searchPayload, errText := decodeToolResult(t, findByID(t, msgs1, 5))
	if errText != "" {
		t.Fatalf("memory_search error: %s", errText)
	}
	items, ok := searchPayload["items"].([]any)
	if !ok || len(items) == 0 {
		t.Fatalf("memory_search items = %v", searchPayload)
	}
	var memoryID string
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["kind"] == "memory" && item["content"] == "Prefiere café sin azúcar" {
			memoryID = requireString(t, item, "id")
			if item["memory_kind"] != "preference" {
				t.Fatalf("memory_kind = %v, want preference", item["memory_kind"])
			}
			sources, ok := item["sources"].([]any)
			if !ok || len(sources) != 1 {
				t.Fatalf("memory sources = %v, want 1", item["sources"])
			}
			src := sources[0].(map[string]any)
			if src["event_id"] != eventID1 || src["role"] != "evidence" {
				t.Fatalf("memory source = %v, want event %s evidence", src, eventID1)
			}
			if score, ok := item["score"].(float64); !ok || score <= 0 {
				t.Fatalf("memory score = %v, want >0", item["score"])
			}
		}
	}
	if memoryID == "" {
		t.Fatalf("memory search did not return the remembered memory: %v", items)
	}

	_, contextPayload, errText := decodeToolResult(t, findByID(t, msgs1, 6))
	if errText != "" {
		t.Fatalf("memory_get_context error: %s", errText)
	}
	contextText := requireString(t, contextPayload, "context")
	if !strings.Contains(contextText, "Prefiere café sin azúcar") || !strings.Contains(contextText, "(fuente: "+memoryID+")") {
		t.Fatalf("context = %q, missing memory line/source", contextText)
	}
	usedIDs, ok := contextPayload["used_ids"].([]any)
	if !ok || len(usedIDs) == 0 || usedIDs[0] != memoryID {
		t.Fatalf("used_ids = %v, want first %s", contextPayload["used_ids"], memoryID)
	}
	lineage, ok := contextPayload["lineage"].([]any)
	if !ok || len(lineage) != 1 {
		t.Fatalf("context lineage = %v, want 1 entry", contextPayload["lineage"])
	}
	lineageEntry := lineage[0].(map[string]any)
	if lineageEntry["id"] != memoryID {
		t.Fatalf("context lineage id = %v, want %s", lineageEntry["id"], memoryID)
	}
	if chain, ok := lineageEntry["supersedes_chain"].([]any); !ok || len(chain) != 0 {
		t.Fatalf("context lineage supersedes_chain = %v, want []", lineageEntry["supersedes_chain"])
	}

	// Session 2: read, feedback, KB add/search/remove.
	session2 := []string{
		initializeLine(t, 1, "2025-03-26"),
		toolCallLine(t, 10, "memory_read", map[string]any{"id": memoryID}),
		toolCallLine(t, 11, "memory_read", map[string]any{"id": eventID2}),
		toolCallLine(t, 12, "memory_record_feedback", map[string]any{
			"target_type": "memory",
			"target_id":   memoryID,
			"rating":      5,
			"comment":     "confirmado por el usuario",
		}),
		toolCallLine(t, 13, "kb_add", map[string]any{
			"source":  "docs/guia.md",
			"title":   "Guía",
			"content": "# Sección\ncontenido único de guía\n",
			"tags":    map[string]string{"topic": "docs"},
		}),
		toolCallLine(t, 14, "kb_search", map[string]any{
			"query": "unico",
			"tags":  map[string]string{"topic": "docs"},
		}),
		toolCallLine(t, 15, "kb_remove", map[string]any{"source": "docs/guia.md"}),
		toolCallLine(t, 16, "kb_search", map[string]any{"query": "unico"}),
	}
	run2 := runMCPProcess(t, bin, work, env, args, session2)
	if run2.exitCode != 0 {
		t.Fatalf("session 2 exit = %d, stderr:\n%s\nstdout:\n%s", run2.exitCode, run2.stderr, run2.stdout)
	}
	msgs2 := parseStdoutMessages(t, run2.stdout)
	if len(msgs2) != 8 {
		t.Fatalf("session 2 responses = %d, want 8:\n%s", len(msgs2), run2.stdout)
	}

	_, memRead, errText := decodeToolResult(t, findByID(t, msgs2, 10))
	if errText != "" {
		t.Fatalf("memory_read memory error: %s", errText)
	}
	if memRead["record_type"] != "memory" || memRead["id"] != memoryID ||
		memRead["content"] != "Prefiere café sin azúcar" || memRead["kind"] != "preference" {
		t.Fatalf("memory_read payload = %v", memRead)
	}
	tags, ok := memRead["tags"].(map[string]any)
	if !ok || tags["user"] != "u1" {
		t.Fatalf("memory_read tags = %v", memRead["tags"])
	}
	if sources, ok := memRead["sources"].([]any); !ok || len(sources) != 1 {
		t.Fatalf("memory_read sources = %v", memRead["sources"])
	}
	if chain, ok := memRead["supersedes_chain"].([]any); !ok || len(chain) != 0 {
		t.Fatalf("memory_read supersedes_chain = %v, want []", memRead["supersedes_chain"])
	}

	_, eventRead, errText := decodeToolResult(t, findByID(t, msgs2, 11))
	if errText != "" {
		t.Fatalf("memory_read event error: %s", errText)
	}
	if eventRead["record_type"] != "event" || eventRead["id"] != eventID2 || eventRead["content"] != "mensaje crudo evento" {
		t.Fatalf("memory_read event payload = %v", eventRead)
	}
	eventTags, ok := eventRead["tags"].(map[string]any)
	if !ok || eventTags["user"] != "u1" {
		t.Fatalf("event tags = %v", eventRead["tags"])
	}

	_, feedbackPayload, errText := decodeToolResult(t, findByID(t, msgs2, 12))
	if errText != "" {
		t.Fatalf("memory_record_feedback error: %s", errText)
	}
	_ = requireString(t, feedbackPayload, "event_id")

	_, kbAddPayload, errText := decodeToolResult(t, findByID(t, msgs2, 13))
	if errText != "" {
		t.Fatalf("kb_add error: %s", errText)
	}
	docID := requireString(t, kbAddPayload, "document_id")
	if kbAddPayload["chunks"].(float64) != 1 || kbAddPayload["status"] != "active" {
		t.Fatalf("kb_add payload = %v", kbAddPayload)
	}

	_, kbSearchPayload, errText := decodeToolResult(t, findByID(t, msgs2, 14))
	if errText != "" {
		t.Fatalf("kb_search error: %s", errText)
	}
	kbItems, ok := kbSearchPayload["items"].([]any)
	if !ok || len(kbItems) != 1 {
		t.Fatalf("kb_search items = %v", kbSearchPayload)
	}
	kbItem := kbItems[0].(map[string]any)
	if kbItem["document_id"] != docID || kbItem["source"] != "docs/guia.md" ||
		kbItem["title"] != "Guía" || kbItem["heading_path"] != "Sección" ||
		kbItem["text"] != "contenido único de guía" {
		t.Fatalf("kb_search item = %v", kbItem)
	}
	if score, ok := kbItem["score"].(float64); !ok || score <= 0 {
		t.Fatalf("kb_search score = %v", kbItem["score"])
	}

	_, removePayload, errText := decodeToolResult(t, findByID(t, msgs2, 15))
	if errText != "" {
		t.Fatalf("kb_remove error: %s", errText)
	}
	if removePayload["removed"] != true {
		t.Fatalf("kb_remove payload = %v", removePayload)
	}
	_, kbSearchAfter, errText := decodeToolResult(t, findByID(t, msgs2, 16))
	if errText != "" {
		t.Fatalf("kb_search after remove error: %s", errText)
	}
	if afterItems, ok := kbSearchAfter["items"].([]any); !ok || len(afterItems) != 0 {
		t.Fatalf("kb_search after remove = %v, want empty items", kbSearchAfter)
	}

	// Fresh lexical-only bank: never creates/loads the model cache.
	if _, err := os.Stat(modelCache); !os.IsNotExist(err) {
		t.Fatalf("lexical-only MCP server touched model cache %s: %v", modelCache, err)
	}
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open state db: %v", err)
	}
	defer db.Close()
	var bankCount, embeddingCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM banks WHERE name = 'testbank'`).Scan(&bankCount); err != nil {
		t.Fatalf("count bank: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM embeddings`).Scan(&embeddingCount); err != nil {
		t.Fatalf("count embeddings: %v", err)
	}
	if bankCount != 1 || embeddingCount != 0 {
		t.Fatalf("db state = banks %d embeddings %d, want 1/0", bankCount, embeddingCount)
	}
}

func TestMCPProtocolAndToolErrorsKeepServing(t *testing.T) {
	bin := buildBinary(t)
	work := t.TempDir()
	dbPath := filepath.Join(work, "errors.db")
	createLexicalBank(t, dbPath, "errbank")
	modelCache := filepath.Join(work, "model-cache-must-not-exist")
	env := []string{"OPENLORE_MODEL_CACHE=" + modelCache}
	args := []string{"--db", dbPath, "--bank", "errbank"}

	lines := []string{
		initializeLine(t, 1, "2025-06-18"),
		"{not json",
		"",
		"   ",
		`{"jsonrpc":"2.0","method":"notifications/cancelled"}`,
		`{"jsonrpc":"2.0","method":"does/not/exist"}`,
		requestLine(t, 2, "does/not/exist", map[string]any{}),
		`{"jsonrpc":"1.0","id":3,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":[]}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{}}`,
		toolCallLine(t, 6, "no_such_tool", map[string]any{}),
		toolCallLine(t, 7, "memory_search", map[string]any{}),
		toolCallLine(t, 8, "memory_remember", map[string]any{"content": 123}),
		toolCallLine(t, 9, "memory_search", map[string]any{"query": "x", "bank_id": "other"}),
		toolCallLine(t, 10, "kb_remove", map[string]any{"id": "a", "source": "b"}),
		toolCallLine(t, 11, "memory_record_feedback", map[string]any{
			"target_type": "bogus", "target_id": "x", "rating": "ok",
		}),
		toolCallLine(t, 12, "memory_record_feedback", map[string]any{
			"target_type": "memory", "target_id": "x", "rating": true,
		}),
		toolCallLine(t, 13, "memory_remember", map[string]any{"content": "ok", "tags": map[string]any{"k": 1}}),
		`{"jsonrpc":"2.0","id":14,"method":"tools/call","params":{"name":"memory_search","arguments":[]}}`,
		requestLine(t, 15, "ping", nil),
	}
	run := runMCPProcess(t, bin, work, env, args, lines)
	if run.exitCode != 0 {
		t.Fatalf("error session exit = %d, stderr:\n%s\nstdout:\n%s", run.exitCode, run.stderr, run.stdout)
	}
	msgs := parseStdoutMessages(t, run.stdout)

	// Malformed JSON -> -32700 with id null.
	var parseErr *rpcMessage
	for i := range msgs {
		if string(bytes.TrimSpace(msgs[i].ID)) == "null" {
			parseErr = &msgs[i]
			break
		}
	}
	if parseErr == nil || parseErr.Error == nil || parseErr.Error.Code != -32700 {
		t.Fatalf("malformed JSON response = %+v, want -32700 with id null", parseErr)
	}
	// Unknown method -> -32601.
	unknownMethod := findByID(t, msgs, 2)
	if unknownMethod.Error == nil || unknownMethod.Error.Code != -32601 {
		t.Fatalf("unknown method response = %+v", unknownMethod)
	}
	// Invalid JSON-RPC and invalid envelope params -> -32602.
	for _, id := range []int{3, 4, 5} {
		msg := findByID(t, msgs, id)
		if msg.Error == nil || msg.Error.Code != -32602 {
			t.Fatalf("id %d response = %+v, want -32602", id, msg)
		}
	}

	errorCases := []struct {
		id   int
		want string
	}{
		{6, "unknown tool"},
		{7, "query"},
		{8, "content"},
		{9, "bank_id"},
		{10, "exactly one"},
		{11, "target_type"},
		{12, "rating"},
		{13, "tags"},
		{14, "arguments"},
	}
	for _, tc := range errorCases {
		msg := findByID(t, msgs, tc.id)
		if msg.Error != nil {
			t.Fatalf("id %d returned JSON-RPC error %+v, want MCP isError result", tc.id, msg.Error)
		}
		body, _, errText := decodeToolResult(t, msg)
		if !body.IsError {
			t.Fatalf("id %d isError = false, want true", tc.id)
		}
		if errText == "" || !strings.Contains(errText, tc.want) {
			t.Fatalf("id %d error text = %q, want containing %q", tc.id, errText, tc.want)
		}
	}

	ping := findByID(t, msgs, 15)
	if ping.Error != nil || string(bytes.TrimSpace(ping.Result)) != "{}" {
		t.Fatalf("final ping = %+v, server did not keep serving", ping)
	}
	if _, err := os.Stat(modelCache); !os.IsNotExist(err) {
		t.Fatalf("error session touched model cache: %v", err)
	}
}

func TestMCPBankIdentityIsolationAndIdResolution(t *testing.T) {
	bin := buildBinary(t)
	work := t.TempDir()
	dbPath := filepath.Join(work, "isolation.db")
	createLexicalBank(t, dbPath, "bank-a")
	createLexicalBank(t, dbPath, "bank-b")
	modelCache := filepath.Join(work, "model-cache-must-not-exist")

	// Process A: bank by --bank flag.
	runA := runMCPProcess(t, bin, work,
		[]string{"OPENLORE_MODEL_CACHE=" + modelCache},
		[]string{"--db", dbPath, "--bank", "bank-a"},
		[]string{
			initializeLine(t, 1, "2024-11-05"),
			toolCallLine(t, 2, "memory_remember", map[string]any{
				"content": "secreto exclusivo de bank a",
				"kind":    "fact",
			}),
			toolCallLine(t, 3, "memory_search", map[string]any{"query": "secreto"}),
			toolCallLine(t, 4, "kb_add", map[string]any{
				"source": "a.md", "content": "# A\ncontenido exclusivo de bank a",
			}),
		})
	if runA.exitCode != 0 {
		t.Fatalf("run A exit = %d, stderr:\n%s\nstdout:\n%s", runA.exitCode, runA.stderr, runA.stdout)
	}
	msgsA := parseStdoutMessages(t, runA.stdout)
	_, searchA, errText := decodeToolResult(t, findByID(t, msgsA, 3))
	if errText != "" {
		t.Fatalf("A search error: %s", errText)
	}
	if items := searchA["items"].([]any); len(items) != 1 {
		t.Fatalf("A search items = %v, want 1", items)
	}

	// Process B: env bank-b on same DB sees no A data; attempts to pass bank_id
	// are rejected and never reach bank A.
	runB := runMCPProcess(t, bin, work,
		[]string{"OPENLORE_MODEL_CACHE=" + modelCache, "OPENLORE_DB=" + dbPath, "OPENLORE_BANK=bank-b"},
		nil,
		[]string{
			initializeLine(t, 1, "2024-11-05"),
			toolCallLine(t, 2, "memory_search", map[string]any{"query": "secreto"}),
			toolCallLine(t, 3, "kb_search", map[string]any{"query": "exclusivo"}),
			toolCallLine(t, 4, "memory_remember", map[string]any{
				"content": "intento cruzar bank", "kind": "fact", "bank_id": "bank-a",
			}),
			toolCallLine(t, 5, "kb_search", map[string]any{"query": "exclusivo", "bank_id": "bank-a"}),
			toolCallLine(t, 6, "memory_remember", map[string]any{
				"content": "propio de bank b", "kind": "fact",
			}),
			toolCallLine(t, 7, "memory_search", map[string]any{"query": "propio"}),
		})
	if runB.exitCode != 0 {
		t.Fatalf("run B exit = %d, stderr:\n%s\nstdout:\n%s", runB.exitCode, runB.stderr, runB.stdout)
	}
	msgsB := parseStdoutMessages(t, runB.stdout)
	for _, id := range []int{2, 3} {
		_, payload, errText := decodeToolResult(t, findByID(t, msgsB, id))
		if errText != "" {
			t.Fatalf("B isolation id %d error: %s", id, errText)
		}
		if items := payload["items"].([]any); len(items) != 0 {
			t.Fatalf("bank-b saw bank-a data (id %d): %v", id, items)
		}
	}
	for _, id := range []int{4, 5} {
		body, _, errText := decodeToolResult(t, findByID(t, msgsB, id))
		if !body.IsError || !strings.Contains(errText, "bank_id") {
			t.Fatalf("model bank_id id %d: isError=%v text=%q, want rejected", id, body.IsError, errText)
		}
	}
	_, searchB, errText := decodeToolResult(t, findByID(t, msgsB, 7))
	if errText != "" {
		t.Fatalf("B own search error: %s", errText)
	}
	if items := searchB["items"].([]any); len(items) != 1 {
		t.Fatalf("bank-b own search items = %v, want 1", items)
	}

	// Resolve bank by id through OPENLORE_BANK env.
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open isolation db: %v", err)
	}
	var bankAID string
	if err := db.QueryRow(`SELECT id FROM banks WHERE name = 'bank-a'`).Scan(&bankAID); err != nil {
		t.Fatalf("read bank-a id: %v", err)
	}
	db.Close()

	runByID := runMCPProcess(t, bin, work,
		[]string{"OPENLORE_MODEL_CACHE=" + modelCache, "OPENLORE_DB=" + dbPath, "OPENLORE_BANK=" + bankAID},
		nil,
		[]string{
			toolCallLine(t, 1, "memory_search", map[string]any{"query": "secreto"}),
			toolCallLine(t, 2, "kb_search", map[string]any{"query": "exclusivo"}),
		})
	if runByID.exitCode != 0 {
		t.Fatalf("run by id exit = %d, stderr:\n%s\nstdout:\n%s", runByID.exitCode, runByID.stderr, runByID.stdout)
	}
	msgsByID := parseStdoutMessages(t, runByID.stdout)
	for _, id := range []int{1, 2} {
		_, payload, errText := decodeToolResult(t, findByID(t, msgsByID, id))
		if errText != "" {
			t.Fatalf("by-id id %d error: %s", id, errText)
		}
		if items := payload["items"].([]any); len(items) != 1 {
			t.Fatalf("bank-a by id search items = %v, want 1", items)
		}
	}
	// A's search never saw the rejected cross-bank write.
	_, crossCheck, _ := decodeToolResult(t, findByID(t, msgsByID, 1))
	if items := crossCheck["items"].([]any); len(items) != 1 {
		t.Fatalf("bank-a items after rejected write = %v, want 1", items)
	}

	// Default DB/bank resolution.
	defaultDir := t.TempDir()
	createLexicalBank(t, filepath.Join(defaultDir, "openlore.db"), "default")
	runDefault := runMCPProcess(t, bin, defaultDir,
		[]string{"OPENLORE_MODEL_CACHE=" + modelCache},
		nil,
		[]string{
			toolCallLine(t, 1, "memory_remember", map[string]any{
				"content": "memoria default", "kind": "fact",
			}),
		})
	if runDefault.exitCode != 0 {
		t.Fatalf("default run exit = %d, stderr:\n%s", runDefault.exitCode, runDefault.stderr)
	}
	defaultDB, err := sqlite.Open(filepath.Join(defaultDir, "openlore.db"))
	if err != nil {
		t.Fatalf("open default db: %v", err)
	}
	defer defaultDB.Close()
	var defaultBankName string
	if err := defaultDB.QueryRow(`SELECT name FROM banks`).Scan(&defaultBankName); err != nil {
		t.Fatalf("read default bank: %v", err)
	}
	if defaultBankName != "default" {
		t.Fatalf("default bank name = %q, want default", defaultBankName)
	}
	if _, err := os.Stat(modelCache); !os.IsNotExist(err) {
		t.Fatalf("identity tests touched model cache: %v", err)
	}
}

func TestMCPUnsupportedEmbeddingModelFailsAtStartup(t *testing.T) {
	bin := buildBinary(t)
	work := t.TempDir()
	dbPath := filepath.Join(work, "embed.db")
	modelCache := filepath.Join(work, "model-cache-must-not-exist")

	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if _, err := sqlite.Migrate(context.Background(), db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := sqlite.NewStore(db)
	bankID, err := store.EnsureBank(context.Background(), "badbank")
	if err != nil {
		t.Fatalf("EnsureBank: %v", err)
	}
	if err := store.SetEmbeddingConfig(context.Background(), bankID, "other/model", 8); err != nil {
		t.Fatalf("SetEmbeddingConfig: %v", err)
	}
	db.Close()

	run := runMCPProcess(t, bin, work,
		[]string{"OPENLORE_MODEL_CACHE=" + modelCache},
		[]string{"--db", dbPath, "--bank", "badbank"},
		[]string{})
	if run.exitCode == 0 {
		t.Fatalf("unsupported embedding model exited 0, stdout=%q stderr=%q", run.stdout, run.stderr)
	}
	if strings.TrimSpace(run.stdout) != "" {
		t.Fatalf("startup failure wrote to stdout: %q", run.stdout)
	}
	if !strings.Contains(run.stderr, "unsupported embedding model") {
		t.Fatalf("startup stderr = %q, want unsupported embedding model", run.stderr)
	}
	if !strings.Contains(run.stderr, "openlore bank set-embedding --clear") {
		t.Fatalf("startup stderr = %q, want opt-out hint", run.stderr)
	}
	if _, err := os.Stat(modelCache); !os.IsNotExist(err) {
		t.Fatalf("startup failure touched model cache: %v", err)
	}
}

func TestMCPNewBankDefaultsHybridAndLoadFailureMentionsOptOut(t *testing.T) {
	bin := buildBinary(t)
	work := t.TempDir()
	dbPath := filepath.Join(work, "hybrid.db")
	// A regular file as the cache path makes the load fail deterministically
	// without network access or a real model download.
	notADir := filepath.Join(work, "model-cache-is-a-file")
	if err := os.WriteFile(notADir, []byte("x"), 0o600); err != nil {
		t.Fatalf("write cache file: %v", err)
	}

	run := runMCPProcess(t, bin, work,
		[]string{"OPENLORE_MODEL_CACHE=" + notADir},
		[]string{"--db", dbPath, "--bank", "hybridbank"},
		[]string{})
	if run.exitCode == 0 {
		t.Fatalf("hybrid startup without model exited 0, stdout=%q stderr=%q", run.stdout, run.stderr)
	}
	if strings.TrimSpace(run.stdout) != "" {
		t.Fatalf("startup failure wrote to stdout: %q", run.stdout)
	}
	for _, want := range []string{"load embeddings model", "openlore bank set-embedding --clear", "lexical-only (no model)"} {
		if !strings.Contains(run.stderr, want) {
			t.Errorf("startup stderr missing %q:\n%s", want, run.stderr)
		}
	}

	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open hybrid db: %v", err)
	}
	defer db.Close()
	store := sqlite.NewStore(db)
	bank, err := store.GetBank(context.Background(), mustBankID(t, store, "hybridbank"))
	if err != nil {
		t.Fatalf("get hybrid bank: %v", err)
	}
	defaultModel := modelregistry.Default()
	if active := bank.Config.ActiveEmbedding(); active == nil || active.Model != defaultModel.ID || active.Dim != defaultModel.Dim {
		t.Fatalf("new bank default embedding = %+v, want %s/%d", active, defaultModel.ID, defaultModel.Dim)
	}
}
