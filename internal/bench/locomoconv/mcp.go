package locomoconv

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	mcpProtocolVersion = "2024-11-05"
	stderrTailLimit    = 8 * 1024
	closeTimeout       = 15 * time.Second
	errorExitTimeout   = 5 * time.Second
)

type stderrTail struct {
	mu    sync.Mutex
	buf   []byte
	limit int
}

func (t *stderrTail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.limit {
		t.buf = t.buf[len(t.buf)-t.limit:]
	}
	return len(p), nil
}

func (t *stderrTail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

type rpcError struct {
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

// mcpClient is a black-box MCP stdio JSON-RPC 2.0 client for one openlore
// server process (one conversation at a time, sequential).
type mcpClient struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	stderr *stderrTail
	nextID int

	waitOnce sync.Once
	waitErr  error
}

// startMCPClient spawns "<binary> mcp --db <dbPath> --bank default" in dir,
// inheriting the process environment (incl. OPENLORE_MODEL_CACHE), and runs
// the initialize handshake. binary and dbPath must be absolute paths.
func startMCPClient(binary, dbPath, dir, modelFile string) (*mcpClient, error) {
	cmd := exec.Command(binary, "mcp", "--db", dbPath, "--bank", "default")
	cmd.Dir = dir
	cmd.Env = withModelFileEnv(os.Environ(), modelFile)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("create stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}
	tail := &stderrTail{limit: stderrTailLimit}
	cmd.Stderr = tail
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %q mcp: %w", binary, err)
	}
	client := &mcpClient{
		cmd:    cmd,
		stdin:  stdin,
		reader: bufio.NewReader(stdout),
		stderr: tail,
		nextID: 1,
	}
	if err := client.initialize(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("initialize MCP server: %w", err)
	}
	return client, nil
}

// peakRSSBytes reads the server process's VmHWM from /proc while it is alive.
// It returns 0 when the platform or process status is unavailable.
func (c *mcpClient) peakRSSBytes() uint64 {
	if c == nil || c.cmd == nil || c.cmd.Process == nil {
		return 0
	}
	bytes, err := readProcessPeakRSS(c.cmd.Process.Pid)
	if err != nil {
		return 0
	}
	return bytes
}

func (c *mcpClient) stderrTailText() string {
	tail := c.stderr.String()
	if tail == "" {
		return "<empty>"
	}
	return tail
}

func (c *mcpClient) send(message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode MCP request: %w", err)
	}
	data = append(data, '\n')
	if _, err := c.stdin.Write(data); err != nil {
		return fmt.Errorf("write MCP request: %w (stderr tail: %s)", err, c.stderrTailText())
	}
	return nil
}

func (c *mcpClient) initialize() error {
	id := c.nextID
	c.nextID++
	request := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": mcpProtocolVersion,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "openlore-bench", "version": "1.0"},
		},
	}
	if err := c.send(request); err != nil {
		return err
	}
	result, rpcErr, err := c.awaitResponse(id)
	if err != nil {
		return err
	}
	if rpcErr != nil {
		return fmt.Errorf("json-rpc error %d: %s", rpcErr.Code, rpcErr.Message)
	}
	if len(bytes.TrimSpace(result)) == 0 {
		return fmt.Errorf("empty initialize result")
	}
	notification := map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	}
	return c.send(notification)
}

// awaitResponse reads stdout lines until the JSON-RPC response with id arrives.
// Notifications without an id are ignored.
func (c *mcpClient) awaitResponse(id int) (json.RawMessage, *rpcError, error) {
	for {
		line, readErr := c.reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			var msg rpcResponse
			if err := json.Unmarshal(trimmed, &msg); err != nil {
				return nil, nil, fmt.Errorf("decode MCP response %q: %w (stderr tail: %s)", snippet(trimmed), err, c.stderrTailText())
			}
			if len(bytes.TrimSpace(msg.ID)) > 0 {
				var gotID int
				if err := json.Unmarshal(msg.ID, &gotID); err != nil || gotID != id {
					return nil, nil, fmt.Errorf("unexpected MCP response id %s (want %d) (stderr tail: %s)", string(msg.ID), id, c.stderrTailText())
				}
				return msg.Result, msg.Error, nil
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				waitErr := c.wait(errorExitTimeout)
				detail := "server closed stdout before responding"
				if waitErr != nil {
					detail = fmt.Sprintf("%s (%v)", detail, waitErr)
				} else {
					detail = detail + " (server exited)"
				}
				return nil, nil, fmt.Errorf("%s; stderr tail: %s", detail, c.stderrTailText())
			}
			return nil, nil, fmt.Errorf("read MCP response: %w (stderr tail: %s)", readErr, c.stderrTailText())
		}
	}
}

// callTool invokes one MCP tool and decodes its JSON payload into out when
// out is non-nil.
func (c *mcpClient) callTool(name string, args any, out any) error {
	id := c.nextID
	c.nextID++
	request := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  "tools/call",
		"params":  map[string]any{"name": name, "arguments": args},
	}
	if err := c.send(request); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	result, rpcErr, err := c.awaitResponse(id)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if rpcErr != nil {
		return fmt.Errorf("%s: json-rpc error %d: %s", name, rpcErr.Code, rpcErr.Message)
	}
	var body toolResultBody
	if err := json.Unmarshal(result, &body); err != nil {
		return fmt.Errorf("%s: decode tool result: %w", name, err)
	}
	if len(body.Content) != 1 || body.Content[0].Type != "text" {
		return fmt.Errorf("%s: unexpected tool result content", name)
	}
	if body.IsError {
		return fmt.Errorf("%s: %s", name, body.Content[0].Text)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal([]byte(body.Content[0].Text), out); err != nil {
		return fmt.Errorf("%s: decode tool payload: %w (%s)", name, err, snippet([]byte(body.Content[0].Text)))
	}
	return nil
}

func (c *mcpClient) wait(timeout time.Duration) error {
	c.waitOnce.Do(func() {
		done := make(chan error, 1)
		go func() { done <- c.cmd.Wait() }()
		select {
		case c.waitErr = <-done:
		case <-time.After(timeout):
			_ = c.cmd.Process.Kill()
			<-done
			c.waitErr = errors.New("timed out waiting for MCP server to exit")
		}
	})
	return c.waitErr
}

// Close closes stdin and waits for a clean server shutdown.
func (c *mcpClient) Close() error {
	_ = c.stdin.Close()
	if err := c.wait(closeTimeout); err != nil {
		return fmt.Errorf("MCP server shutdown: %w (stderr tail: %s)", err, c.stderrTailText())
	}
	return nil
}

func snippet(b []byte) string {
	const max = 200
	if len(b) > max {
		return string(b[:max]) + "..."
	}
	return string(b)
}
