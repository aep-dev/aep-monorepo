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

// PiHarness runs evaluations using the Pi coding agent CLI (`pi -p --mode json`).
type PiHarness struct {
	Binary string // defaults to "pi"
}

func (h *PiHarness) Name() string { return "pi" }

func (h *PiHarness) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	bin := h.Binary
	if bin == "" {
		bin = "pi"
	}

	args := []string{
		"-p",
		"--mode", "json",
		"--no-session",
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.MCPServer != nil {
		args = append(args, "--no-builtin-tools")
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

	res := parsePiJSON(req.Model, stdout.Bytes())
	res.Duration = elapsed
	res.RawStderr = strings.TrimSpace(stderr.String())
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			res.ExitCode = exitErr.ExitCode()
		} else {
			return res, fmt.Errorf("run pi: %w (stderr: %s)", err, res.RawStderr)
		}
	}
	return res, nil
}

func parsePiJSON(requestedModel string, data []byte) RunResult {
	res := RunResult{
		Harness: "pi",
		Model:   requestedModel,
	}

	var lastText string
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

		evtType, _ := evt["type"].(string)
		if evtType == "message_end" || evtType == "turn_end" {
			if msg, ok := evt["message"].(map[string]any); ok {
				role, _ := msg["role"].(string)
				if role == "assistant" {
					res.Turns++
					if m, ok := msg["model"].(string); ok && m != "" {
						res.Model = m
					}
					if u, ok := msg["usage"].(map[string]any); ok {
						parsed := extractUsageFromMap(u)
						res.Usage.InputTokens += parsed.InputTokens
						res.Usage.OutputTokens += parsed.OutputTokens
						res.Usage.CacheReadTokens += parsed.CacheReadTokens
						res.Usage.CacheWriteTokens += parsed.CacheWriteTokens
					}
					if content, ok := msg["content"].([]any); ok {
						for _, item := range content {
							block, ok := item.(map[string]any)
							if !ok {
								continue
							}
							switch block["type"] {
							case "text":
								if txt, ok := block["text"].(string); ok && txt != "" {
									lastText = txt
								}
							case "toolCall", "tool_use":
								res.ToolCalls++
							}
						}
					}
				}
			}
		}
	}
	res.Usage.Normalize()
	res.FinalOutput = lastText
	return res
}
