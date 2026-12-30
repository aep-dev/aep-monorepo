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

// StepTrace records per-step telemetry (tool call or LLM response) emitted by a harness.
type StepTrace struct {
	Index       int        `json:"index"`
	Type        string     `json:"type"`            // "tool" or "llm"
	Phase       string     `json:"phase,omitempty"` // "init", "discovery", "execution", "synthesis"
	ToolName    string     `json:"tool_name,omitempty"`
	Summary     string     `json:"summary,omitempty"`
	OutputBytes int        `json:"output_bytes,omitempty"`
	Usage       TokenUsage `json:"usage,omitempty"`
}

// PhaseTokens aggregates token usage and step counts for one lifecycle phase.
type PhaseTokens struct {
	Phase        string `json:"phase"`
	LLMSteps     int    `json:"llm_steps"`
	ToolCalls    int    `json:"tool_calls"`
	InputTokens  int    `json:"input_tokens"`
	CacheTokens  int    `json:"cache_tokens"`
	OutputTokens int    `json:"output_tokens"`
	TotalTokens  int    `json:"total_tokens"`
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
	Steps       []StepTrace   `json:"steps,omitempty"`
	Phases      []PhaseTokens `json:"phases,omitempty"`
}

// Harness executes an agent prompt using a locally authenticated coding-agent CLI.
type Harness interface {
	Name() string
	Run(ctx context.Context, req RunRequest) (RunResult, error)
}

// ByName returns a harness adapter for the given name ("agy", "claude", "codex", "pi").
func ByName(name string) (Harness, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "agy", "antigravity":
		return &AgyHarness{}, nil
	case "claude", "claude-code":
		return &ClaudeHarness{}, nil
	case "codex":
		return &CodexHarness{}, nil
	case "pi":
		return &PiHarness{}, nil
	default:
		return nil, fmt.Errorf("unknown harness %q (supported: agy, claude, codex, pi)", name)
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

// ClassifyPhases assigns each step to a lifecycle phase ("init", "discovery",
// "execution", "synthesis") and returns aggregated per-phase token totals.
//
// Attribution rules:
//   - The first LLM step (before any tool call) is "init".
//   - A tool step that fetches /openapi.json or /aep.yaml, runs --help, or reads
//     a schema file (view_file / read_file) without executing data API mutations
//     is "discovery"; all other tool steps are "execution".
//   - Each subsequent LLM step is attributed to the phase of the tool batch
//     immediately preceding it (since that LLM call pays the input/cache tokens
//     to digest those tool outputs), except the final LLM step after execution
//     tools, which is attributed to "synthesis".
func ClassifyPhases(steps []StepTrace) []PhaseTokens {
	if len(steps) == 0 {
		return nil
	}

	// First pass: tag tool steps and locate the last LLM step.
	lastLLMIdx := -1
	for i := range steps {
		switch steps[i].Type {
		case "tool":
			if isDiscoveryToolStep(steps[i].ToolName, steps[i].Summary) {
				steps[i].Phase = "discovery"
			} else {
				steps[i].Phase = "execution"
			}
		case "llm":
			lastLLMIdx = i
		}
	}

	// Second pass: attribute each LLM step based on preceding tool batch.
	seenLLM := false
	batchHasTool := false
	batchHasExecution := false
	for i := range steps {
		if steps[i].Type == "tool" {
			batchHasTool = true
			if steps[i].Phase == "execution" {
				batchHasExecution = true
			}
			continue
		}
		if steps[i].Type != "llm" {
			continue
		}
		switch {
		case !seenLLM && !batchHasTool:
			steps[i].Phase = "init"
		case batchHasTool && !batchHasExecution:
			steps[i].Phase = "discovery"
		case i == lastLLMIdx && batchHasExecution:
			steps[i].Phase = "synthesis"
		default:
			steps[i].Phase = "execution"
		}
		seenLLM = true
		batchHasTool = false
		batchHasExecution = false
	}

	order := []string{"init", "discovery", "execution", "synthesis"}
	byPhase := map[string]*PhaseTokens{}
	for _, p := range order {
		byPhase[p] = &PhaseTokens{Phase: p}
	}

	for _, s := range steps {
		pt := byPhase[s.Phase]
		if pt == nil {
			continue
		}
		switch s.Type {
		case "tool":
			pt.ToolCalls++
		case "llm":
			pt.LLMSteps++
			pt.InputTokens += s.Usage.InputTokens
			pt.CacheTokens += s.Usage.CacheReadTokens + s.Usage.CacheWriteTokens
			pt.OutputTokens += s.Usage.OutputTokens
			pt.TotalTokens += s.Usage.TotalTokens
		}
	}

	out := make([]PhaseTokens, 0, len(order))
	for _, p := range order {
		pt := byPhase[p]
		if pt.LLMSteps > 0 || pt.ToolCalls > 0 {
			out = append(out, *pt)
		}
	}
	return out
}

func isDiscoveryToolStep(toolName, summary string) bool {
	tn := strings.ToLower(toolName)
	if tn == "view_file" || tn == "read_file" || tn == "list_dir" {
		return true
	}
	if tn == "call_mcp_tool" {
		return false
	}
	cmd := strings.ToLower(summary)
	if cmd == "" {
		return false
	}
	hasDataOps := strings.Contains(cmd, "post") ||
		strings.Contains(cmd, "patch") ||
		strings.Contains(cmd, "delete") ||
		strings.Contains(cmd, "/books") ||
		strings.Contains(cmd, "/publishers") ||
		strings.Contains(cmd, "/labels") ||
		strings.Contains(cmd, "/issues") ||
		strings.Contains(cmd, "/tags") ||
		strings.Contains(cmd, "/tickets") ||
		strings.Contains(cmd, " list") ||
		strings.Contains(cmd, " get ") ||
		strings.Contains(cmd, " create ") ||
		strings.Contains(cmd, " update ") ||
		strings.Contains(cmd, " delete ")

	if strings.Contains(cmd, "--help") || strings.HasSuffix(strings.TrimSpace(cmd), " -h") {
		return !hasDataOps
	}
	if strings.Contains(cmd, "/openapi.json") || strings.Contains(cmd, "/aep.yaml") || strings.Contains(cmd, "/aep.json") {
		return !hasDataOps
	}
	return false
}
