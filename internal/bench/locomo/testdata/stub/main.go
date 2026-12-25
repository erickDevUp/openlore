// Stub MCP stdio server for deterministic openlore-bench tests.
// It implements --version and the subset of MCP tools used by the LoCoMo
// harness: initialize, notifications/initialized, memory_remember,
// memory_search and memory_read over the synthetic fixture conversation.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const versionOutput = "openlore stub-0.1"

// rankMap maps synthetic fixture questions to turn_id rankings. Duplicate
// turn ids exercise result dedupe keeping first.
var rankMap = map[string][]string{
	"Where did Alice meet Bob?":                          {"D1:2", "D1:1"},
	"What did Alice buy?":                                {"D2:1", "D2:1"},
	"When did Alice buy the bicycle?":                    {"D2:2", "D2:1"},
	"What is Alice's cat called?":                        {"D1:1"},
	"Who said goodbye at the end of the second session?": {"D2:2"},
}

type record struct {
	ID      string
	Content string
	Tags    map[string]string
}

type state struct {
	nextID   int
	records  []*record
	byID     map[string]*record
	byTurnID map[string]*record
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "stub: missing subcommand")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "--version", "-version":
		fmt.Println(versionOutput)
	case "bank":
		clear := false
		for _, arg := range os.Args[2:] {
			if arg == "--clear" {
				clear = true
			}
		}
		if clear {
			if len(os.Args) < 3 || os.Args[2] != "set-embedding" {
				fmt.Fprintln(os.Stderr, "stub: expected bank set-embedding --db <path> --bank default --clear")
				os.Exit(2)
			}
			if err := runBankSetEmbedding(os.Args[3:]); err != nil {
				fmt.Fprintf(os.Stderr, "stub: %v\n", err)
				os.Exit(1)
			}
		} else if err := runBank(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "stub: %v\n", err)
			os.Exit(2)
		}
	case "mcp":
		dbPath, ok := parseMCPFlags(os.Args[2:])
		if !ok {
			fmt.Fprintln(os.Stderr, "stub: expected mcp --db <path> --bank default")
			os.Exit(2)
		}
		if failMsg := os.Getenv("STUB_MCP_FAIL"); failMsg != "" {
			fmt.Fprintln(os.Stderr, failMsg)
			os.Exit(1)
		}
		if logPath := os.Getenv("STUB_MCP_ENV_LOG"); logPath != "" {
			if err := os.WriteFile(logPath, []byte(fmt.Sprintf("model_file=%s\n", os.Getenv("OPENLORE_MODEL_FILE"))), 0o644); err != nil {
				fmt.Fprintf(os.Stderr, "stub: write STUB_MCP_ENV_LOG %q: %v\n", logPath, err)
				os.Exit(1)
			}
		}
		if err := openDB(dbPath); err != nil {
			fmt.Fprintf(os.Stderr, "stub: %v\n", err)
			os.Exit(1)
		}
		serve()
	default:
		fmt.Fprintf(os.Stderr, "stub: unknown subcommand %q\n", os.Args[1])
		os.Exit(2)
	}
}

// runBank implements the subset of "openlore bank set-embedding" used by the
// benchmark harness: create/open the temp DB and record the selected model.
func runBank(args []string) error {
	if len(args) == 0 || args[0] != "set-embedding" {
		return fmt.Errorf("expected 'bank set-embedding --db <path> --bank default --model <id>'")
	}
	dbPath, bank, modelID := "", "", ""
	for i := 1; i < len(args); i++ {
		if i+1 >= len(args) {
			return fmt.Errorf("missing value for %s", args[i])
		}
		switch args[i] {
		case "--db":
			dbPath = args[i+1]
		case "--bank":
			bank = args[i+1]
		case "--model":
			modelID = args[i+1]
		default:
			return fmt.Errorf("unknown flag %q", args[i])
		}
		i++
	}
	if strings.TrimSpace(dbPath) == "" || bank != "default" || strings.TrimSpace(modelID) == "" {
		return fmt.Errorf("expected --db <path> --bank default --model <id>, got db=%q bank=%q model=%q", dbPath, bank, modelID)
	}
	if err := openDB(dbPath); err != nil {
		return err
	}
	if logPath := os.Getenv("STUB_BANK_EMBEDDING_LOG"); logPath != "" {
		lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return fmt.Errorf("open STUB_BANK_EMBEDDING_LOG %q: %w", logPath, err)
		}
		if _, err := fmt.Fprintf(lf, "bank=%s model=%s model_file=%s db=%s\n", bank, modelID, os.Getenv("OPENLORE_MODEL_FILE"), dbPath); err != nil {
			_ = lf.Close()
			return fmt.Errorf("write STUB_BANK_EMBEDDING_LOG %q: %w", logPath, err)
		}
		if err := lf.Close(); err != nil {
			return fmt.Errorf("close STUB_BANK_EMBEDDING_LOG %q: %w", logPath, err)
		}
	}
	return nil
}

func parseMCPFlags(args []string) (string, bool) {
	dbPath := ""
	bank := false
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "--db":
			dbPath = args[i+1]
		case "--bank":
			bank = args[i+1] == "default"
		}
	}
	return dbPath, strings.TrimSpace(dbPath) != "" && bank
}

// openDB simulates sqlite opening --db as passed: relative paths resolve
// against the child's cwd and a missing parent directory is an error.
func runBankSetEmbedding(args []string) error {
	dbPath := ""
	bank := ""
	clear := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--db":
			if i+1 >= len(args) {
				return fmt.Errorf("bank set-embedding: --db needs a value")
			}
			dbPath = args[i+1]
			i++
		case "--bank":
			if i+1 >= len(args) {
				return fmt.Errorf("bank set-embedding: --bank needs a value")
			}
			bank = args[i+1]
			i++
		case "--clear":
			clear = true
		default:
			return fmt.Errorf("bank set-embedding: unexpected argument %q", args[i])
		}
	}
	if strings.TrimSpace(dbPath) == "" || bank != "default" || !clear {
		return fmt.Errorf("bank set-embedding: want --db <path> --bank default --clear, got --db %q --bank %q --clear %t", dbPath, bank, clear)
	}
	resolved := dbPath
	if !filepath.IsAbs(resolved) {
		abs, err := filepath.Abs(resolved)
		if err != nil {
			return fmt.Errorf("resolve --db %q: %w", dbPath, err)
		}
		resolved = abs
	}
	if info, err := os.Stat(filepath.Dir(resolved)); err != nil || !info.IsDir() {
		return fmt.Errorf("open --db %q: parent directory missing", dbPath)
	}
	f, err := os.OpenFile(resolved, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("open --db %q: %w", dbPath, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close --db %q: %w", dbPath, err)
	}
	if logPath := os.Getenv("STUB_CLEAR_LOG"); logPath != "" {
		lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return fmt.Errorf("open STUB_CLEAR_LOG %q: %w", logPath, err)
		}
		if _, err := fmt.Fprintln(lf, resolved); err != nil {
			_ = lf.Close()
			return fmt.Errorf("write STUB_CLEAR_LOG %q: %w", logPath, err)
		}
		if err := lf.Close(); err != nil {
			return fmt.Errorf("close STUB_CLEAR_LOG %q: %w", logPath, err)
		}
	}
	fmt.Println(`openlore: bank "default": embeddings disabled; search is lexical-only (no model)`)
	return nil
}

func openDB(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("empty --db path")
	}
	resolved := path
	if !filepath.IsAbs(resolved) {
		abs, err := filepath.Abs(resolved)
		if err != nil {
			return fmt.Errorf("resolve --db %q: %w", path, err)
		}
		resolved = abs
	}
	if info, err := os.Stat(filepath.Dir(resolved)); err != nil || !info.IsDir() {
		return fmt.Errorf("open --db %q: parent directory missing", path)
	}
	f, err := os.OpenFile(resolved, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("open --db %q: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close --db %q: %w", path, err)
	}
	if logPath := os.Getenv("STUB_DB_LOG"); logPath != "" {
		lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return fmt.Errorf("open STUB_DB_LOG %q: %w", logPath, err)
		}
		if _, err := fmt.Fprintln(lf, resolved); err != nil {
			_ = lf.Close()
			return fmt.Errorf("write STUB_DB_LOG %q: %w", logPath, err)
		}
		if err := lf.Close(); err != nil {
			return fmt.Errorf("close STUB_DB_LOG %q: %w", logPath, err)
		}
	}
	return nil
}

func serve() {
	st := &state{
		byID:     make(map[string]*record),
		byTurnID: make(map[string]*record),
	}
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			writeResponse(nil, nil, &rpcError{Code: -32700, Message: "parse error"})
			continue
		}
		if len(strings.TrimSpace(string(req.ID))) == 0 {
			continue // notification
		}
		result, rpcErr := st.handle(req.Method, req.Params)
		writeResponse(req.ID, result, rpcErr)
	}
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func writeResponse(id json.RawMessage, result any, rpcErr *rpcError) {
	resp := map[string]any{"jsonrpc": "2.0"}
	if id != nil {
		resp["id"] = id
	}
	if rpcErr != nil {
		resp["error"] = rpcErr
	} else {
		resp["result"] = result
	}
	data, err := json.Marshal(resp)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stub: marshal response: %v\n", err)
		return
	}
	fmt.Println(string(data))
}

func (st *state) handle(method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "initialize":
		return map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "stub", "version": "0.1"},
		}, nil
	case "tools/call":
		var call struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(params, &call); err != nil {
			return nil, &rpcError{Code: -32602, Message: "invalid tools/call params"}
		}
		payload, toolErr := st.callTool(call.Name, call.Arguments)
		if toolErr != "" {
			return toolResult(toolErr, true), nil
		}
		text, err := json.Marshal(payload)
		if err != nil {
			return toolResult("stub: encode payload: "+err.Error(), true), nil
		}
		return toolResult(string(text), false), nil
	default:
		return nil, &rpcError{Code: -32601, Message: "method not found: " + method}
	}
}

func toolResult(text string, isError bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isError,
	}
}

func (st *state) callTool(name string, rawArgs json.RawMessage) (any, string) {
	switch name {
	case "memory_remember":
		var args struct {
			Content string            `json:"content"`
			Kind    string            `json:"kind"`
			Tags    map[string]string `json:"tags"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, "memory_remember: invalid arguments"
		}
		if args.Kind != "turn" {
			return nil, fmt.Sprintf("memory_remember: kind = %q, want %q", args.Kind, "turn")
		}
		if strings.TrimSpace(args.Content) == "" {
			return nil, "memory_remember: content must be non-empty"
		}
		for _, key := range []string{"session", "speaker", "session_date"} {
			if strings.TrimSpace(args.Tags[key]) == "" {
				return nil, fmt.Sprintf("memory_remember: missing tag %q", key)
			}
		}
		turnID := args.Tags["turn_id"]
		if os.Getenv("STUB_REQUIRE_NO_TURN_ID") == "1" && turnID != "" {
			return nil, fmt.Sprintf("memory_remember: turn_id %q present, want omitted for no-neighbors ablation", turnID)
		}
		if turnID == "" {
			if os.Getenv("STUB_ALLOW_NO_TURN_ID") != "1" {
				return nil, `memory_remember: missing tag "turn_id"`
			}
			diaID := args.Tags["dia_id"]
			if strings.TrimSpace(diaID) == "" {
				return nil, `memory_remember: missing tag "dia_id"`
			}
			turnID = diaID
		}
		st.nextID++
		rec := &record{
			ID:      fmt.Sprintf("mem-%d", st.nextID),
			Content: args.Content,
			Tags:    args.Tags,
		}
		st.records = append(st.records, rec)
		st.byID[rec.ID] = rec
		st.byTurnID[turnID] = rec
		return map[string]any{"event_ids": []string{fmt.Sprintf("evt-%d", st.nextID)}}, ""

	case "memory_search":
		var args struct {
			Query string `json:"query"`
			Limit *int   `json:"limit"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, "memory_search: invalid arguments"
		}
		if args.Limit == nil || (*args.Limit != 10 && *args.Limit != 100) {
			return nil, fmt.Sprintf("memory_search: limit = %v, want 10 or 100", args.Limit)
		}
		if logPath := os.Getenv("STUB_QUERY_LOG"); logPath != "" {
			lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
			if err != nil {
				return nil, fmt.Sprintf("memory_search: open STUB_QUERY_LOG: %v", err)
			}
			if _, err := fmt.Fprintln(lf, args.Query); err != nil {
				_ = lf.Close()
				return nil, fmt.Sprintf("memory_search: write STUB_QUERY_LOG: %v", err)
			}
			if err := lf.Close(); err != nil {
				return nil, fmt.Sprintf("memory_search: close STUB_QUERY_LOG: %v", err)
			}
		}
		items := make([]map[string]any, 0)
		for _, turnID := range rankMap[args.Query] {
			rec, ok := st.byTurnID[turnID]
			if !ok {
				return nil, fmt.Sprintf("memory_search: unknown turn %q", turnID)
			}
			items = append(items, map[string]any{
				"id":      rec.ID,
				"kind":    "memory",
				"content": rec.Content,
				"score":   1.0,
			})
		}
		return map[string]any{"items": items}, ""

	case "memory_read":
		var args struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, "memory_read: invalid arguments"
		}
		rec, ok := st.byID[args.ID]
		if !ok {
			return nil, fmt.Sprintf("memory_read: unknown id %q", args.ID)
		}
		return map[string]any{
			"record_type": "memory",
			"id":          rec.ID,
			"content":     rec.Content,
			"tags":        rec.Tags,
		}, ""

	default:
		return nil, "unknown tool: " + name
	}
}
