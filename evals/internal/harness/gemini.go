package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	defaultGeminiBaseURL = "https://generativelanguage.googleapis.com"
	defaultGeminiModel   = "gemini-4-hydrogen"
	defaultGeminiMaxTurn = 30
	maxShellOutputBytes  = 256 * 1024
)

// GeminiHarness runs evaluations directly against the Google Gemini Interactions API
// (`POST /v1/interactions`) using an API key (`GEMINI_API_KEY`).
//
// For `rest` and `aepcli` modalities it exposes a minimal `run_shell` function tool;
// for `aep-mcp` it bridges the configured stdio MCP server's tools directly as
// Gemini function declarations without exposing a shell tool.
type GeminiHarness struct {
	APIKey       string       // defaults to GEMINI_API_KEY / GOOGLE_API_KEY / GOOGLE_GENERATIVE_AI_API_KEY
	BaseURL      string       // defaults to https://generativelanguage.googleapis.com
	DefaultModel string       // defaults to gemini-4-hydrogen
	MaxTurns     int          // defaults to 30
	HTTPClient   *http.Client // defaults to http.DefaultClient
}

func (h *GeminiHarness) Name() string { return "gemini" }

func (h *GeminiHarness) resolveAPIKey() string {
	if h.APIKey != "" {
		return h.APIKey
	}
	for _, env := range []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GENERATIVE_AI_API_KEY"} {
		if v := os.Getenv(env); v != "" {
			return v
		}
	}
	return ""
}

type geminiInteractionRequest struct {
	Model                 string                   `json:"model"`
	Input                 any                      `json:"input"`
	PreviousInteractionID string                   `json:"previous_interaction_id,omitempty"`
	SystemInstruction     string                   `json:"system_instruction,omitempty"`
	Tools                 []geminiFunctionToolDecl `json:"tools,omitempty"`
}

type geminiFunctionToolDecl struct {
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type geminiFunctionResultInput struct {
	Type    string `json:"type"`
	CallID  string `json:"call_id"`
	Name    string `json:"name,omitempty"`
	Result  string `json:"result"`
	IsError bool   `json:"is_error,omitempty"`
}

type geminiInteractionResponse struct {
	ID     string               `json:"id"`
	Status string               `json:"status"`
	Model  string               `json:"model"`
	Steps  []geminiStep         `json:"steps"`
	Usage  geminiUsage          `json:"usage"`
	Errors []geminiAPIErrorItem `json:"errors,omitempty"`
}

type geminiStep struct {
	Type      string              `json:"type"`
	ID        string              `json:"id,omitempty"`
	Name      string              `json:"name,omitempty"`
	Arguments map[string]any      `json:"arguments,omitempty"`
	Content   []geminiContentPart `json:"content,omitempty"`
}

type geminiContentPart struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type geminiUsage struct {
	TotalInputTokens   int `json:"total_input_tokens"`
	TotalCachedTokens  int `json:"total_cached_tokens"`
	TotalOutputTokens  int `json:"total_output_tokens"`
	TotalThoughtTokens int `json:"total_thought_tokens"`
	TotalTokens        int `json:"total_tokens"`
}

type geminiAPIErrorItem struct {
	Code    any    `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

func (h *GeminiHarness) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	apiKey := h.resolveAPIKey()
	if apiKey == "" {
		return RunResult{}, fmt.Errorf("gemini harness requires GEMINI_API_KEY (or GOOGLE_API_KEY)")
	}

	baseURL := strings.TrimRight(h.BaseURL, "/")
	if baseURL == "" {
		baseURL = defaultGeminiBaseURL
	}
	model := req.Model
	if model == "" {
		model = h.DefaultModel
	}
	if model == "" {
		model = defaultGeminiModel
	}
	maxTurns := h.MaxTurns
	if maxTurns <= 0 {
		maxTurns = defaultGeminiMaxTurn
	}
	httpClient := h.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{}
	}

	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}

	var (
		tools     []geminiFunctionToolDecl
		mcpClient *mcpStdioClient
		err       error
	)

	if req.MCPServer != nil {
		mcpClient, err = startMCPStdioClient(ctx, *req.MCPServer, req.WorkDir, req.ExtraPATHDirs)
		if err != nil {
			return RunResult{}, err
		}
		defer mcpClient.Close()

		mcpTools, err := mcpClient.ListTools(ctx)
		if err != nil {
			return RunResult{}, err
		}
		for _, mt := range mcpTools {
			tools = append(tools, geminiFunctionToolDecl{
				Type:        "function",
				Name:        mt.Name,
				Description: mt.Description,
				Parameters:  sanitizeToolSchema(mt.InputSchema),
			})
		}
	} else {
		tools = []geminiFunctionToolDecl{
			{
				Type:        "function",
				Name:        "run_shell",
				Description: "Execute a shell command in the isolated working directory using /bin/sh -c and return exit code, stdout, and stderr.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"command": map[string]any{
							"type":        "string",
							"description": "Shell command to execute.",
						},
					},
					"required": []string{"command"},
				},
			},
		}
	}

	const systemInstruction = "You are a precise coding assistant executing API tasks using only the provided tools. Follow the user's instructions and output format exactly."

	res := RunResult{
		Harness: "gemini",
		Model:   model,
	}

	start := time.Now()
	var (
		prevID   string
		nextIn   any = req.Prompt
		lastText string
	)

	for turn := 1; turn <= maxTurns; turn++ {
		payload := geminiInteractionRequest{
			Model:                 model,
			Input:                 nextIn,
			PreviousInteractionID: prevID,
			SystemInstruction:     systemInstruction,
			Tools:                 tools,
		}

		resp, err := h.createInteraction(ctx, httpClient, baseURL, apiKey, payload)
		if err != nil {
			res.Duration = time.Since(start)
			res.ExitCode = 1
			res.RawStderr = err.Error()
			return res, err
		}

		res.Turns++
		if resp.Model != "" {
			res.Model = resp.Model
		}

		// Accumulate per-turn token usage.
		// In Gemini Interactions API, total_input_tokens includes total_cached_tokens,
		// and total_tokens = total_input_tokens + total_output_tokens + total_thought_tokens.
		uncachedIn := resp.Usage.TotalInputTokens - resp.Usage.TotalCachedTokens
		if uncachedIn < 0 {
			uncachedIn = 0
		}
		res.Usage.InputTokens += uncachedIn
		res.Usage.CacheReadTokens += resp.Usage.TotalCachedTokens
		res.Usage.OutputTokens += resp.Usage.TotalOutputTokens + resp.Usage.TotalThoughtTokens
		if resp.Usage.TotalTokens > 0 {
			res.Usage.TotalTokens += resp.Usage.TotalTokens
		} else {
			res.Usage.TotalTokens += uncachedIn + resp.Usage.TotalCachedTokens + resp.Usage.TotalOutputTokens + resp.Usage.TotalThoughtTokens
		}

		var calls []geminiStep
		var textParts []string
		for _, step := range resp.Steps {
			switch step.Type {
			case "function_call":
				calls = append(calls, step)
			case "model_output":
				for _, part := range step.Content {
					if part.Type == "text" && part.Text != "" {
						textParts = append(textParts, part.Text)
					}
				}
			}
		}
		if len(textParts) > 0 {
			lastText = strings.Join(textParts, "")
		}

		if len(calls) == 0 {
			break
		}

		results := make([]geminiFunctionResultInput, 0, len(calls))
		for _, call := range calls {
			res.ToolCalls++
			var out string
			var isErr bool
			if mcpClient != nil {
				out, isErr, err = mcpClient.CallTool(ctx, call.Name, call.Arguments)
				if err != nil {
					out = fmt.Sprintf("error calling MCP tool %s: %v", call.Name, err)
					isErr = true
				}
			} else if call.Name == "run_shell" {
				cmdStr, _ := call.Arguments["command"].(string)
				out, isErr = executeShellCommand(ctx, cmdStr, req.WorkDir, req.ExtraPATHDirs)
			} else {
				out = fmt.Sprintf("unknown tool: %s", call.Name)
				isErr = true
			}
			results = append(results, geminiFunctionResultInput{
				Type:    "function_result",
				CallID:  call.ID,
				Name:    call.Name,
				Result:  out,
				IsError: isErr,
			})
		}

		prevID = resp.ID
		nextIn = results
	}

	res.Duration = time.Since(start)
	res.FinalOutput = lastText
	res.Usage.Normalize()
	return res, nil
}

func (h *GeminiHarness) createInteraction(
	ctx context.Context,
	client *http.Client,
	baseURL, apiKey string,
	payload geminiInteractionRequest,
) (geminiInteractionResponse, error) {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return geminiInteractionResponse{}, fmt.Errorf("marshal gemini interaction request: %w", err)
	}

	endpoint := baseURL + "/v1/interactions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return geminiInteractionResponse{}, fmt.Errorf("build gemini request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", apiKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return geminiInteractionResponse{}, fmt.Errorf("gemini interactions request: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return geminiInteractionResponse{}, fmt.Errorf("read gemini response: %w", err)
	}

	if resp.StatusCode/100 != 2 {
		return geminiInteractionResponse{}, fmt.Errorf("gemini interactions API returned %s: %s", resp.Status, strings.TrimSpace(string(respBytes)))
	}

	var parsed geminiInteractionResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return geminiInteractionResponse{}, fmt.Errorf("unmarshal gemini interaction response: %w (body: %s)", err, string(respBytes))
	}
	if parsed.Status == "failed" {
		return parsed, fmt.Errorf("gemini interaction failed: %+v", parsed.Errors)
	}
	return parsed, nil
}

func executeShellCommand(ctx context.Context, command, workDir string, extraPATH []string) (string, bool) {
	if strings.TrimSpace(command) == "" {
		return "error: empty command", true
	}
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Dir = workDir
	cmd.Env = mergePATH(os.Environ(), extraPATH)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0
	isErr := false
	if err != nil {
		isErr = true
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	outStr := truncateOutput(stdout.String(), maxShellOutputBytes)
	errStr := truncateOutput(stderr.String(), maxShellOutputBytes/4)

	var b strings.Builder
	fmt.Fprintf(&b, "exit_code: %d\n", exitCode)
	if outStr != "" {
		fmt.Fprintf(&b, "stdout:\n%s\n", outStr)
	}
	if errStr != "" {
		fmt.Fprintf(&b, "stderr:\n%s\n", errStr)
	}
	return strings.TrimSpace(b.String()), isErr
}

func truncateOutput(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	return s[:maxBytes] + fmt.Sprintf("\n...[truncated %d bytes]", len(s)-maxBytes)
}

func sanitizeToolSchema(schema map[string]any) map[string]any {
	if len(schema) == 0 {
		return map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		}
	}
	out := cleanSchemaObject(schema)
	if _, ok := out["type"]; !ok {
		out["type"] = "object"
	}
	if out["type"] == "object" {
		if _, ok := out["properties"]; !ok {
			out["properties"] = map[string]any{}
		}
	}
	return out
}

func cleanSchemaObject(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		// Strip JSON Schema meta-keywords that some function-calling validators reject.
		if k == "$schema" {
			continue
		}
		if k == "properties" {
			if props, ok := v.(map[string]any); ok {
				cleanedProps := make(map[string]any, len(props))
				for pk, pv := range props {
					if propSchema, ok := pv.(map[string]any); ok {
						cleanedProps[pk] = cleanSchemaObject(propSchema)
					} else {
						cleanedProps[pk] = pv
					}
				}
				out[k] = cleanedProps
				continue
			}
		}
		switch typed := v.(type) {
		case map[string]any:
			out[k] = cleanSchemaObject(typed)
		case []any:
			cp := make([]any, len(typed))
			for i, item := range typed {
				if sub, ok := item.(map[string]any); ok {
					cp[i] = cleanSchemaObject(sub)
				} else {
					cp[i] = item
				}
			}
			out[k] = cp
		default:
			out[k] = v
		}
	}
	return out
}
