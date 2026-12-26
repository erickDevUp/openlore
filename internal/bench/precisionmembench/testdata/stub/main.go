// Stub openlore binary for deterministic PrecisionMemBench harness tests.
// Implements --version, bank set-embedding --clear, and the MCP stdio subset:
// initialize, notifications/initialized, memory_remember, memory_read and
// memory_search over an in-memory store. STUB_IGNORE_TAGS disables tag
// filtering to simulate a broken scope-filter build.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode"
)

const versionOutput = "openlore stub-0.1"

type record struct {
	ID      string
	Kind    string
	Content string
	Tags    map[string]string
}

type state struct {
	nextEvent  int
	nextMemory int
	byID       map[string]*record
	memories   []*record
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
		if len(os.Args) < 3 || os.Args[2] != "set-embedding" {
			fmt.Fprintln(os.Stderr, "stub: expected bank set-embedding --db <path> --bank default --clear")
			os.Exit(2)
		}
		runBank(os.Args[3:])
	case "mcp":
		dbPath, ok := parseMCPFlags(os.Args[2:])
		if !ok {
			fmt.Fprintln(os.Stderr, "stub: expected mcp --db <path> --bank default")
			os.Exit(2)
		}
		if err := os.WriteFile(dbPath, []byte("stub-db"), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "stub: create db: %v\n", err)
			os.Exit(1)
		}
		serve()
	default:
		fmt.Fprintf(os.Stderr, "stub: unknown subcommand %q\n", os.Args[1])
		os.Exit(2)
	}
}

func parseMCPFlags(args []string) (string, bool) {
	dbPath, bank := "", ""
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "--db":
			dbPath = args[i+1]
		case "--bank":
			bank = args[i+1]
		}
	}
	return dbPath, strings.TrimSpace(dbPath) != "" && bank == "default"
}

func runBank(args []string) {
	dbPath, bank, clear := "", "", false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--db":
			if i+1 < len(args) {
				dbPath = args[i+1]
				i++
			}
		case "--bank":
			if i+1 < len(args) {
				bank = args[i+1]
				i++
			}
		case "--clear":
			clear = true
		}
	}
	if strings.TrimSpace(dbPath) == "" || bank != "default" || !clear {
		fmt.Fprintln(os.Stderr, "stub: bank set-embedding wants --db <path> --bank default --clear")
		os.Exit(2)
	}
	_ = os.WriteFile(dbPath, []byte("stub-lexical"), 0o644)
	if log := os.Getenv("STUB_CLEAR_LOG"); log != "" {
		if f, err := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			_, _ = fmt.Fprintln(f, dbPath)
			_ = f.Close()
		}
	}
	fmt.Println("openlore: bank \"default\": embeddings disabled; search is lexical-only (no model)")
}

func serve() {
	st := &state{byID: map[string]*record{}}
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		if len(req.ID) == 0 {
			continue // notification
		}
		switch req.Method {
		case "initialize":
			reply(req.ID, map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "openlore-stub", "version": "0.1"},
			})
		case "tools/call":
			var params struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			if err := json.Unmarshal(req.Params, &params); err != nil {
				toolError(req.ID, "bad params")
				continue
			}
			out, err := st.callTool(params.Name, params.Arguments)
			if err != nil {
				toolError(req.ID, err.Error())
				continue
			}
			data, _ := json.Marshal(out)
			reply(req.ID, map[string]any{
				"content": []map[string]any{{"type": "text", "text": string(data)}},
				"isError": false,
			})
		default:
			reply(req.ID, map[string]any{})
		}
	}
}

func reply(id json.RawMessage, result any) {
	msg := map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(id), "result": result}
	data, _ := json.Marshal(msg)
	fmt.Println(string(data))
}

func toolError(id json.RawMessage, msg string) {
	reply(id, map[string]any{
		"content": []map[string]any{{"type": "text", "text": msg}},
		"isError": true,
	})
}

func (st *state) callTool(name string, raw json.RawMessage) (any, error) {
	switch name {
	case "memory_remember":
		var args struct {
			Content string            `json:"content"`
			Kind    string            `json:"kind"`
			Tags    map[string]string `json:"tags"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, err
		}
		if strings.TrimSpace(args.Content) == "" {
			return nil, fmt.Errorf("content must be non-empty")
		}
		st.nextEvent++
		eventID := fmt.Sprintf("e-%d", st.nextEvent)
		tags := make(map[string]string, len(args.Tags))
		for k, v := range args.Tags {
			tags[k] = v
		}
		st.byID[eventID] = &record{ID: eventID, Content: args.Content, Tags: tags}
		if args.Kind != "" {
			st.nextMemory++
			memID := fmt.Sprintf("m-%d", st.nextMemory)
			rec := &record{ID: memID, Kind: args.Kind, Content: args.Content, Tags: tags}
			st.byID[memID] = rec
			st.memories = append(st.memories, rec)
		}
		return map[string]any{"event_ids": []string{eventID}}, nil
	case "memory_read":
		var args struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, err
		}
		rec, ok := st.byID[args.ID]
		if !ok {
			return nil, fmt.Errorf("memory not found: %q", args.ID)
		}
		recordType := "event"
		if strings.HasPrefix(args.ID, "m-") {
			recordType = "memory"
		}
		return map[string]any{
			"record_type": recordType,
			"id":          rec.ID,
			"content":     rec.Content,
			"tags":        rec.Tags,
		}, nil
	case "memory_search":
		var args struct {
			Query string            `json:"query"`
			Limit int               `json:"limit"`
			Tags  map[string]string `json:"tags"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, err
		}
		limit := args.Limit
		if limit <= 0 {
			limit = 10
		}
		query := strings.TrimSpace(args.Query)
		if query == "" {
			return map[string]any{"items": []any{}}, nil
		}
		qTokens := tokenize(query)
		ignoreTags := os.Getenv("STUB_IGNORE_TAGS") == "true"
		type scored struct {
			rec   *record
			score int
		}
		var hits []scored
		for _, rec := range st.memories {
			if !ignoreTags && !tagsMatch(rec.Tags, args.Tags) {
				continue
			}
			contentTokens := tokenize(rec.Content)
			score := 0
			for _, qt := range qTokens {
				for _, ct := range contentTokens {
					if qt == ct {
						score++
						break
					}
				}
			}
			if score > 0 {
				hits = append(hits, scored{rec: rec, score: score})
			}
		}
		sort.SliceStable(hits, func(i, j int) bool {
			if hits[i].score != hits[j].score {
				return hits[i].score > hits[j].score
			}
			return hits[i].rec.ID < hits[j].rec.ID
		})
		if len(hits) > limit {
			hits = hits[:limit]
		}
		items := make([]map[string]any, 0, len(hits))
		for _, h := range hits {
			items = append(items, map[string]any{
				"id":      h.rec.ID,
				"kind":    "memory",
				"content": h.rec.Content,
				"score":   float64(h.score),
			})
		}
		return map[string]any{"items": items}, nil
	default:
		return nil, fmt.Errorf("unknown tool %q", name)
	}
}

func tokenize(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func tagsMatch(recordTags, filter map[string]string) bool {
	for k, v := range filter {
		if recordTags[k] != v {
			return false
		}
	}
	return true
}
