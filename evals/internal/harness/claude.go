package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/aep-dev/aep-monorepo/evals/internal/scenario"
)

// ClaudeHarness runs evaluations using the Claude Code CLI (`claude`).
type ClaudeHarness struct {
	Binary string // defaults to "claude"
}

func (h *ClaudeHarness) Name() string { return "claude" }

func (h *ClaudeHarness) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	bin := h.Binary
	if bin == "" {
		bin = "claude"
	}

	args := []string{
		"-p", req.Prompt,
		"--output-format", "stream-json",
		"--verbose",
		"--dangerously-skip-permissions",
		"--strict-mcp-config",
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}

	mcpConfigPath := filepath.Join(req.WorkDir, "claude-mcp.json")
	mcpServers := map[string]any{}
	if req.MCPServer != nil {
		mcpServers[req.MCPServer.Name] = map[string]any{
			"command": req.MCPServer.Command,
			"args":    req.MCPServer.Args,
		}
		// Prevent fallback to Bash/curl in MCP modality.
		args = append(args, "--disallowedTools", "Bash")
	} else if req.Modality == scenario.ModalityREST || req.Modality == scenario.ModalityAEPCompact || req.Modality == scenario.ModalityCLI {
		args = append(args, "--allowedTools", "Bash")
	}

	b, err := json.MarshalIndent(map[string]any{"mcpServers": mcpServers}, "", "  ")
	if err != nil {
		return RunResult{}, fmt.Errorf("marshal claude mcp config: %w", err)
	}
	if err := os.WriteFile(mcpConfigPath, b, 0o600); err != nil {
		return RunResult{}, fmt.Errorf("write claude mcp config: %w", err)
	}
	args = append(args, "--mcp-config", mcpConfigPath)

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
	err = cmd.Run()
	elapsed := time.Since(start)

	res := parseStreamJSON("claude", req.Model, stdout.Bytes())
	res.Duration = elapsed
	res.RawStderr = strings.TrimSpace(stderr.String())
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			res.ExitCode = exitErr.ExitCode()
		} else {
			return res, fmt.Errorf("run claude: %w (stderr: %s)", err, res.RawStderr)
		}
	}
	return res, nil
}
