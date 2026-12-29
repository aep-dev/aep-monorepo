package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/aep-dev/aep-monorepo/evals/internal/scenario"
)

// MCPServerConfig describes a stdio MCP server attached for an MCP modality run.
type MCPServerConfig struct {
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env,omitempty"`
}

// RunRequest contains all inputs needed by a harness adapter to run one trial.
type RunRequest struct {
	Prompt   string
	Model    string
	WorkDir  string
	Modality scenario.Modality
	// ExtraPATHDirs are prepended to PATH for the subprocess (e.g. directory containing aepcli).
	ExtraPATHDirs []string
	// MCPServer is non-nil only when Modality == scenario.ModalityMCP.
	MCPServer *MCPServerConfig
	Timeout   time.Duration
}

// TokenUsage captures token accounting reported by the harness.
type TokenUsage struct {
	InputTokens      int `json:"input_tokens"`
	OutputTokens     int `json:"output_tokens"`
	CacheReadTokens  int `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int `json:"cache_write_tokens,omitempty"`
	TotalTokens      int `json:"total_tokens"`
}

// Normalize ensures TotalTokens is populated if only component counts were reported.
func (u *TokenUsage) Normalize() {
	if u.TotalTokens == 0 {
		u.TotalTokens = u.InputTokens + u.OutputTokens + u.CacheReadTokens + u.CacheWriteTokens
	}
}

// RunResult holds the parsed output and telemetry of a single harness invocation.
type RunResult struct {
	Harness     string        `json:"harness"`
	Model       string        `json:"model"`
	FinalOutput string        `json:"final_output"`
	Usage       TokenUsage    `json:"usage"`
	Turns       int           `json:"turns"`
	ToolCalls   int           `json:"tool_calls"`
	Duration    time.Duration `json:"duration_ns"`
	ExitCode    int           `json:"exit_code"`
	RawStderr   string        `json:"raw_stderr,omitempty"`
}

// Harness executes an agent prompt using a locally authenticated coding-agent CLI.
type Harness interface {
	Name() string
	Run(ctx context.Context, req RunRequest) (RunResult, error)
}

// ByName returns a harness adapter for the given name ("agy", "claude", "codex", "gemini", "pi").
func ByName(name string) (Harness, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "agy", "antigravity":
		return &AgyHarness{}, nil
	case "claude", "claude-code":
		return &ClaudeHarness{}, nil
	case "codex":
		return &CodexHarness{}, nil
	case "gemini", "gemini-api":
		return &GeminiHarness{}, nil
	case "pi":
		return &PiHarness{}, nil
	default:
		return nil, fmt.Errorf("unknown harness %q (supported: agy, claude, codex, gemini, pi)", name)
	}
}

// DetectVersion runs `<harness> --version` to record the installed CLI version.
func DetectVersion(ctx context.Context, h Harness) string {
	var bin string
	switch v := h.(type) {
	case *AgyHarness:
		bin = v.Binary
		if bin == "" {
			bin = "agy"
		}
	case *ClaudeHarness:
		bin = v.Binary
		if bin == "" {
			bin = "claude"
		}
	case *CodexHarness:
		bin = v.Binary
		if bin == "" {
			bin = "codex"
		}
	case *GeminiHarness:
		return "interactions-v1"
	case *PiHarness:
		bin = v.Binary
		if bin == "" {
			bin = "pi"
		}
	default:
		return ""
	}
	vCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(vCtx, bin, "--version").CombinedOutput()
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(out))
	if nl := strings.IndexByte(line, '\n'); nl != -1 {
		line = strings.TrimSpace(line[:nl])
	}
	return line
}

// extractInt tries several candidate JSON keys and returns the first integer value found.
func extractInt(m map[string]any, keys ...string) int {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch n := v.(type) {
			case float64:
				return int(n)
			case int:
				return n
			case json.Number:
				if i, err := n.Int64(); err == nil {
					return int(i)
				}
			}
		}
	}
	return 0
}

// extractUsageFromMap reads common token usage schemas (Anthropic, OpenAI, Gemini, generic).
func extractUsageFromMap(m map[string]any) TokenUsage {
	u := TokenUsage{
		InputTokens:      extractInt(m, "input_tokens", "prompt_tokens", "inputTokens", "promptTokenCount", "input"),
		OutputTokens:     extractInt(m, "output_tokens", "completion_tokens", "outputTokens", "candidatesTokenCount", "output"),
		CacheReadTokens:  extractInt(m, "cache_read_input_tokens", "cache_read_tokens", "cached_input_tokens", "cachedContentTokenCount", "cacheRead"),
		CacheWriteTokens: extractInt(m, "cache_creation_input_tokens", "cache_write_tokens", "cacheWrite"),
		TotalTokens:      extractInt(m, "total_tokens", "totalTokens", "totalTokenCount", "total"),
	}
	u.Normalize()
	return u
}

func mergePATH(baseEnv []string, extraDirs []string) []string {
	if len(extraDirs) == 0 {
		return baseEnv
	}
	prefix := strings.Join(extraDirs, ":")
	out := make([]string, 0, len(baseEnv)+1)
	found := false
	for _, kv := range baseEnv {
		if strings.HasPrefix(kv, "PATH=") {
			out = append(out, "PATH="+prefix+":"+strings.TrimPrefix(kv, "PATH="))
			found = true
		} else {
			out = append(out, kv)
		}
	}
	if !found {
		out = append(out, "PATH="+prefix)
	}
	return out
}
