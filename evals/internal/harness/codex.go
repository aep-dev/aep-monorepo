package harness

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// CodexHarness runs evaluations using the OpenAI Codex CLI (`codex exec --json`).
type CodexHarness struct {
	Binary string // defaults to "codex"
}

func (h *CodexHarness) Name() string { return "codex" }

func (h *CodexHarness) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	bin := h.Binary
	if bin == "" {
		bin = "codex"
	}

	args := []string{
		"exec",
		"--json",
		"--full-auto",
		"--skip-git-repo-check",
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.MCPServer != nil {
		argsJSON, err := json.Marshal(req.MCPServer.Args)
		if err != nil {
			return RunResult{}, fmt.Errorf("marshal codex mcp args: %w", err)
		}
		args = append(args,
			"-c", fmt.Sprintf("mcp_servers.%s.command=%q", req.MCPServer.Name, req.MCPServer.Command),
			"-c", fmt.Sprintf("mcp_servers.%s.args=%s", req.MCPServer.Name, string(argsJSON)),
		)
	}
	args = append(args, req.Prompt)

	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = req.WorkDir
	cmd.Env = mergePATH(os.Environ(), req.ExtraPATHDirs)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	err := cmd.Run()
	elapsed := time.Since(start)

	res := parseCodexJSON(req.Model, stdout.Bytes())
	res.Duration = elapsed
	res.RawStderr = strings.TrimSpace(stderr.String())
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			res.ExitCode = exitErr.ExitCode()
		} else {
			return res, fmt.Errorf("run codex: %w (stderr: %s)", err, res.RawStderr)
		}
	}
	return res, nil
}

func parseCodexJSON(requestedModel string, data []byte) RunResult {
	res := RunResult{
		Harness: "codex",
		Model:   requestedModel,
	}

	var lastMessage string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 1024*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var evt map[string]any
		if err := json.Unmarshal([]byte(line), &evt); err != nil {
			continue
		}

		if m, ok := evt["model"].(string); ok && m != "" {
			res.Model = m
		}
		evtType, _ := evt["type"].(string)
		switch evtType {
		case "turn.completed":
			res.Turns++
			if u, ok := evt["usage"].(map[string]any); ok {
				parsed := extractUsageFromMap(u)
				res.Usage.InputTokens += parsed.InputTokens
				res.Usage.OutputTokens += parsed.OutputTokens
				res.Usage.CacheReadTokens += parsed.CacheReadTokens
				res.Usage.CacheWriteTokens += parsed.CacheWriteTokens
			}
		case "item.completed":
			if item, ok := evt["item"].(map[string]any); ok {
				itemType, _ := item["type"].(string)
				switch itemType {
				case "agent_message":
					if txt, ok := item["text"].(string); ok && txt != "" {
						lastMessage = txt
					}
				case "command_execution", "mcp_tool_call":
					res.ToolCalls++
				}
			}
		}
	}
	res.Usage.Normalize()
	res.FinalOutput = lastMessage
	return res
}
