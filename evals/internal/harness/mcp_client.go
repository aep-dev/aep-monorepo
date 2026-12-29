package harness

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
)

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"inputSchema,omitempty"`
}

type jsonRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      *int64 `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// mcpStdioClient is a lightweight JSON-RPC 2.0 MCP client over stdio pipes.
type mcpStdioClient struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Scanner
	stderr bytes.Buffer

	mu     sync.Mutex
	nextID atomic.Int64
}

func startMCPStdioClient(ctx context.Context, cfg MCPServerConfig, workDir string, extraPATH []string) (*mcpStdioClient, error) {
	cmd := exec.CommandContext(ctx, cfg.Command, cfg.Args...)
	cmd.Dir = workDir
	env := mergePATH(os.Environ(), extraPATH)
	for k, v := range cfg.Env {
		env = append(env, k+"="+v)
	}
	cmd.Env = env

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("mcp stdin pipe: %w", err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("mcp stdout pipe: %w", err)
	}

	c := &mcpStdioClient{
		cmd:   cmd,
		stdin: stdin,
	}
	cmd.Stderr = &c.stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start mcp server %s: %w", cfg.Command, err)
	}

	scanner := bufio.NewScanner(stdoutPipe)
	scanner.Buffer(make([]byte, 0, 1024*1024), 16*1024*1024)
	c.stdout = scanner

	if err := c.initialize(ctx); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// newMCPStdioClientFromPipes constructs an mcpStdioClient over arbitrary pipes (used in unit tests).
func newMCPStdioClientFromPipes(w io.WriteCloser, r io.Reader) *mcpStdioClient {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 1024*1024), 16*1024*1024)
	return &mcpStdioClient{
		stdin:  w,
		stdout: scanner,
	}
}

func (c *mcpStdioClient) initialize(ctx context.Context) error {
	params := map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    "aep-eval",
			"version": "0.1.0",
		},
	}
	if _, err := c.call(ctx, "initialize", params); err != nil {
		return fmt.Errorf("mcp initialize: %w (stderr: %s)", err, strings.TrimSpace(c.stderr.String()))
	}
	if err := c.notify("notifications/initialized", nil); err != nil {
		return fmt.Errorf("mcp notifications/initialized: %w", err)
	}
	return nil
}

func (c *mcpStdioClient) ListTools(ctx context.Context) ([]mcpTool, error) {
	raw, err := c.call(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, fmt.Errorf("mcp tools/list: %w", err)
	}
	var resp struct {
		Tools []mcpTool `json:"tools"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal mcp tools/list: %w", err)
	}
	return resp.Tools, nil
}

func (c *mcpStdioClient) CallTool(ctx context.Context, name string, args map[string]any) (string, bool, error) {
	if args == nil {
		args = map[string]any{}
	}
	raw, err := c.call(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": args,
	})
	if err != nil {
		return "", true, fmt.Errorf("mcp tools/call %s: %w", name, err)
	}
	var resp struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return string(raw), false, nil
	}
	var parts []string
	for _, item := range resp.Content {
		if item.Text != "" {
			parts = append(parts, item.Text)
		}
	}
	return strings.Join(parts, "\n"), resp.IsError, nil
}

func (c *mcpStdioClient) notify(method string, params any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	msg := jsonRPCRequest{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	}
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = c.stdin.Write(append(b, '\n'))
	return err
}

func (c *mcpStdioClient) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	id := c.nextID.Add(1)
	msg := jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      &id,
		Method:  method,
		Params:  params,
	}
	b, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	if _, err := c.stdin.Write(append(b, '\n')); err != nil {
		return nil, err
	}

	wantID := fmt.Sprintf("%d", id)
	type scanResult struct {
		line string
		ok   bool
		err  error
	}

	for {
		ch := make(chan scanResult, 1)
		go func() {
			ok := c.stdout.Scan()
			ch <- scanResult{line: c.stdout.Text(), ok: ok, err: c.stdout.Err()}
		}()

		var sr scanResult
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case sr = <-ch:
		}
		if !sr.ok {
			if sr.err != nil {
				return nil, sr.err
			}
			return nil, fmt.Errorf("unexpected EOF from mcp server (stderr: %s)", strings.TrimSpace(c.stderr.String()))
		}

		line := strings.TrimSpace(sr.line)
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var resp jsonRPCResponse
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			continue
		}
		// Ignore server-initiated notifications (e.g. notifications/message logging).
		if len(resp.ID) == 0 || string(resp.ID) == "null" {
			continue
		}
		gotID := strings.Trim(string(resp.ID), `"`)
		if gotID != wantID {
			continue
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("rpc error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		return resp.Result, nil
	}
}

func (c *mcpStdioClient) Close() error {
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
		_ = c.cmd.Wait()
	}
	return nil
}
