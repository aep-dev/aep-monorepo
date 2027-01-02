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

// AgyHarness runs evaluations using the Antigravity CLI (`agy`).
type AgyHarness struct {
	Binary string // defaults to "agy"
}

func (h *AgyHarness) Name() string { return "agy" }

func (h *AgyHarness) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	bin := h.Binary
	if bin == "" {
		bin = "agy"
	}

	args := []string{
		"-p", req.Prompt,
		"--output-format", "stream-json",
		"--dangerously-skip-permissions",
		"--disable-slash-commands",
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}

	if req.MCPServer != nil {
		// Register ephemeral MCP server via `agy mcp add` and remove it when done.
		serverName := fmt.Sprintf("%s-eval-%d", req.MCPServer.Name, time.Now().UnixNano())
		addArgs := append([]string{"mcp", "add", serverName, "--", req.MCPServer.Command}, req.MCPServer.Args...)
		addCmd := exec.CommandContext(ctx, bin, addArgs...)
		if out, err := addCmd.CombinedOutput(); err != nil {
			return RunResult{}, fmt.Errorf("agy mcp add %s: %w (%s)", serverName, err, strings.TrimSpace(string(out)))
		}
		defer func() {
			rmCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = exec.CommandContext(rmCtx, bin, "mcp", "remove", serverName).Run()
		}()
	}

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

	res := parseStreamJSON("agy", req.Model, stdout.Bytes())
	res.Duration = elapsed
	res.RawStderr = strings.TrimSpace(stderr.String())
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			res.ExitCode = exitErr.ExitCode()
		} else {
			return res, fmt.Errorf("run agy: %w (stderr: %s)", err, res.RawStderr)
		}
	}
	return res, nil
}

// parseStreamJSON parses NDJSON stream output shared by `agy --output-format stream-json`
// and `claude --output-format stream-json --verbose`.
func parseStreamJSON(harnessName, requestedModel string, data []byte) RunResult {
	res := RunResult{
		Harness: harnessName,
		Model:   requestedModel,
	}

	var assistantChunks []string
	var finalResultText string
	var cumulativeUsage TokenUsage
	var resultUsage TokenUsage
	hasResultUsage := false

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

		// Capture resolved model name if reported.
		if m, ok := evt["model"].(string); ok && m != "" {
			res.Model = m
		}
		if msg, ok := evt["message"].(map[string]any); ok {
			if m, ok := msg["model"].(string); ok && m != "" {
				res.Model = m
			}
			if u, ok := msg["usage"].(map[string]any); ok {
				parsed := extractUsageFromMap(u)
				cumulativeUsage.InputTokens += parsed.InputTokens
				cumulativeUsage.OutputTokens += parsed.OutputTokens
				cumulativeUsage.CacheReadTokens += parsed.CacheReadTokens
				cumulativeUsage.CacheWriteTokens += parsed.CacheWriteTokens
			}
			if content, ok := msg["content"].([]any); ok {
				for _, item := range content {
					block, ok := item.(map[string]any)
					if !ok {
						continue
					}
					bType, _ := block["type"].(string)
					switch bType {
					case "text":
						if txt, ok := block["text"].(string); ok && txt != "" {
							assistantChunks = append(assistantChunks, txt)
						}
					case "tool_use":
						res.ToolCalls++
					}
				}
			}
		}

		// Handle Antigravity (`agy`) stream-json events: {"event":"step_update"|"result", ...}
		if agyEvent, ok := evt["event"].(string); ok {
			switch agyEvent {
			case "step_update":
				if su, ok := evt["step_update"].(map[string]any); ok {
					state, _ := su["state"].(string)
					stepType, _ := su["step_type"].(string)
					stepIdx := extractInt(su, "step_index")
					if state == "DONE" && stepType != "" && stepType != "user_input" && stepType != "agent_response" {
						res.ToolCalls++
						toolName, _ := su["tool_name"].(string)
						if toolName == "" {
							toolName = stepType
						}
						summary, outBytes := extractAgyToolMeta(su)
						res.Steps = append(res.Steps, StepTrace{
							Index:       stepIdx,
							Type:        "tool",
							ToolName:    toolName,
							Summary:     summary,
							OutputBytes: outBytes,
						})
					}
					if state == "DONE" {
						if u, ok := su["usage"].(map[string]any); ok {
							parsed := extractUsageFromMap(u)
							cumulativeUsage.InputTokens += parsed.InputTokens
							cumulativeUsage.OutputTokens += parsed.OutputTokens
							cumulativeUsage.CacheReadTokens += parsed.CacheReadTokens
							cumulativeUsage.CacheWriteTokens += parsed.CacheWriteTokens
							res.Steps = append(res.Steps, StepTrace{
								Index: stepIdx,
								Type:  "llm",
								Usage: parsed,
							})
						}
					}
				}
			case "result":
				if rObj, ok := evt["result"].(map[string]any); ok {
					if m, ok := rObj["model"].(string); ok && m != "" {
						res.Model = m
					}
					if txt, ok := rObj["response"].(string); ok && txt != "" {
						finalResultText = txt
					}
					if turns := extractInt(rObj, "num_turns", "turns"); turns > 0 {
						res.Turns = turns
					}
					if u, ok := rObj["usage"].(map[string]any); ok {
						resultUsage = extractUsageFromMap(u)
						hasResultUsage = true
					}
				}
			}
			continue
		}

		evtType, _ := evt["type"].(string)
		switch evtType {
		case "assistant":
			res.Turns++
			if txt, ok := evt["text"].(string); ok && txt != "" {
				assistantChunks = append(assistantChunks, txt)
			}
		case "tool_use", "tool_call":
			res.ToolCalls++
		case "result":
			if txt, ok := evt["result"].(string); ok && txt != "" {
				finalResultText = txt
			}
			if turns := extractInt(evt, "num_turns", "turns"); turns > 0 {
				res.Turns = turns
			}
			if u, ok := evt["usage"].(map[string]any); ok {
				resultUsage = extractUsageFromMap(u)
				hasResultUsage = true
			}
			// Claude stream-json also includes modelUsage map keyed by exact model name.
			if mu, ok := evt["modelUsage"].(map[string]any); ok {
				for modelName, raw := range mu {
					if res.Model == "" || res.Model == requestedModel {
						res.Model = modelName
					}
					if mMap, ok := raw.(map[string]any); ok && !hasResultUsage {
						parsed := extractUsageFromMap(mMap)
						resultUsage.InputTokens += parsed.InputTokens
						resultUsage.OutputTokens += parsed.OutputTokens
						resultUsage.CacheReadTokens += parsed.CacheReadTokens
						resultUsage.CacheWriteTokens += parsed.CacheWriteTokens
						hasResultUsage = true
					}
				}
			}
		}
	}

	if hasResultUsage && resultUsage.TotalTokens > 0 {
		resultUsage.Normalize()
		res.Usage = resultUsage
	} else {
		cumulativeUsage.Normalize()
		res.Usage = cumulativeUsage
	}

	if finalResultText != "" {
		res.FinalOutput = finalResultText
	} else if len(assistantChunks) > 0 {
		res.FinalOutput = assistantChunks[len(assistantChunks)-1]
	} else {
		res.FinalOutput = strings.TrimSpace(string(data))
	}
	if len(res.Steps) > 0 {
		res.Phases = ClassifyPhases(res.Steps)
	}
	return res
}

func extractAgyToolMeta(su map[string]any) (summary string, outputBytes int) {
	ti, ok := su["tool_info"].(map[string]any)
	if !ok {
		return "", 0
	}
	if out, ok := ti["output"].(string); ok {
		outputBytes = len(out)
	}
	if params, ok := ti["parameters"].(map[string]any); ok {
		for _, k := range []string{"CommandLine", "command", "ToolName", "tool_name", "AbsolutePath", "Path", "path"} {
			if v, ok := params[k].(string); ok && v != "" {
				if len(v) > 200 {
					v = v[:200] + "..."
				}
				return v, outputBytes
			}
		}
	}
	if name, ok := ti["name"].(string); ok {
		return name, outputBytes
	}
	return "", outputBytes
}
