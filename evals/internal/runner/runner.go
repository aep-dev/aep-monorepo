package runner

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/aep-dev/aep-monorepo/evals/internal/harness"
	"github.com/aep-dev/aep-monorepo/evals/internal/report"
	"github.com/aep-dev/aep-monorepo/evals/internal/scenario"
	"github.com/aep-dev/aep-monorepo/evals/internal/server"
)

// Config controls an eval suite execution.
type Config struct {
	Scenario        scenario.Scenario
	Modalities      []scenario.Modality
	Trials          int
	Harness         harness.Harness
	Model           string
	AepCLIBin       string
	MCPServerBin    string
	NodeBin         string
	Timeout         time.Duration
	MeasureBaseline bool
	ProgressWriter  io.Writer
}

// Run executes all configured modalities and trials and returns the aggregated EvalReport.
func Run(ctx context.Context, cfg Config) (report.EvalReport, error) {
	if cfg.Trials <= 0 {
		cfg.Trials = 1
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 3 * time.Minute
	}
	if cfg.NodeBin == "" {
		cfg.NodeBin = "node"
	}
	if len(cfg.Modalities) == 0 {
		if len(cfg.Scenario.DefaultModalities) > 0 {
			cfg.Modalities = cfg.Scenario.DefaultModalities
		} else {
			cfg.Modalities = scenario.AllModalities()
		}
	}

	var baselineInputTokens int
	if cfg.MeasureBaseline {
		if cfg.ProgressWriter != nil {
			fmt.Fprintf(cfg.ProgressWriter, "[aep-eval] Measuring fixed harness baseline prompt tokens (%s)...\n", cfg.Harness.Name())
		}
		baselineInputTokens = measureHarnessBaseline(ctx, cfg)
		if cfg.ProgressWriter != nil && baselineInputTokens > 0 {
			fmt.Fprintf(cfg.ProgressWriter, "[aep-eval] Fixed harness baseline: %d input tokens\n", baselineInputTokens)
		}
	}

	var results []report.TrialResult
	for _, mod := range cfg.Modalities {
		for trial := 1; trial <= cfg.Trials; trial++ {
			if cfg.ProgressWriter != nil {
				fmt.Fprintf(cfg.ProgressWriter, "[aep-eval] Running scenario=%s modality=%s trial=%d/%d harness=%s...\n",
					cfg.Scenario.Name, mod, trial, cfg.Trials, cfg.Harness.Name())
			}

			tr, err := runSingleTrial(ctx, cfg, mod, trial)
			if err != nil {
				tr.Error = err.Error()
			}
			results = append(results, tr)

			if cfg.ProgressWriter != nil {
				fmt.Fprintf(cfg.ProgressWriter, "[aep-eval] Finished modality=%s trial=%d/%d passed=%v score=%.1f%% tokens=%d http=%d(err=%d) time=%.1fs\n",
					mod, trial, cfg.Trials, tr.Grade.Passed, tr.Grade.Score,
					tr.Run.Usage.TotalTokens, tr.Grade.HTTPCalls, tr.Grade.HTTPErrorCalls,
					tr.Run.Duration.Seconds())
			}
		}
	}

	return report.Build(cfg.Harness.Name(), harness.DetectVersion(ctx, cfg.Harness), cfg.Model, cfg.Scenario.Name, cfg.Trials, baselineInputTokens, cfg.Modalities, results), nil
}

func measureHarnessBaseline(ctx context.Context, cfg Config) int {
	workDir, err := os.MkdirTemp("", "aep-eval-baseline-*")
	if err != nil {
		return 0
	}
	defer os.RemoveAll(workDir)

	res, err := cfg.Harness.Run(ctx, harness.RunRequest{
		Prompt:   "Reply with just the word OK.",
		Model:    cfg.Model,
		WorkDir:  workDir,
		Modality: scenario.ModalityREST,
		Timeout:  cfg.Timeout,
	})
	if err != nil {
		return 0
	}
	return res.Usage.InputTokens
}

func runSingleTrial(ctx context.Context, cfg Config, mod scenario.Modality, trial int) (report.TrialResult, error) {
	tr := report.TrialResult{
		Modality: mod,
		Trial:    trial,
	}

	var (
		srv     *server.EvalServer
		gradeFn func(string) scenario.Grade
		err     error
	)
	if cfg.Scenario.StartTarget != nil {
		srv, gradeFn, err = cfg.Scenario.StartTarget(mod)
		if err != nil {
			return tr, fmt.Errorf("start eval target: %w", err)
		}
	} else {
		srv, err = server.Start(cfg.Scenario.Definitions...)
		if err != nil {
			return tr, fmt.Errorf("start eval server: %w", err)
		}
		if cfg.Scenario.Seed != nil {
			if err := cfg.Scenario.Seed(srv); err != nil {
				srv.Close()
				return tr, fmt.Errorf("seed scenario state: %w", err)
			}
		}
		gradeFn = func(out string) scenario.Grade {
			return cfg.Scenario.Grade(srv, out)
		}
	}
	defer srv.Close()

	workDir, err := os.MkdirTemp("", fmt.Sprintf("aep-eval-%s-%d-*", mod, trial))
	if err != nil {
		return tr, fmt.Errorf("create temp workdir: %w", err)
	}
	defer os.RemoveAll(workDir)

	req := harness.RunRequest{
		Prompt:   cfg.Scenario.BuildPrompt(mod, srv.URL, srv.OpenAPIURL, cfg.AepCLIBin),
		Model:    cfg.Model,
		WorkDir:  workDir,
		Modality: mod,
		Timeout:  cfg.Timeout,
	}

	switch mod {
	case scenario.ModalityCLI:
		if cfg.AepCLIBin != "" {
			req.ExtraPATHDirs = []string{filepath.Dir(cfg.AepCLIBin)}
		}
	case scenario.ModalityMCP:
		if cfg.MCPServerBin == "" {
			return tr, fmt.Errorf("mcp modality requires --mcp-server path to aep-mcp-server/src/bin.js")
		}
		req.MCPServer = &harness.MCPServerConfig{
			Name:    "aep",
			Command: cfg.NodeBin,
			Args:    []string{cfg.MCPServerBin, "--openapi-url=" + srv.OpenAPIURL},
		}
	}

	runRes, runErr := cfg.Harness.Run(ctx, req)
	tr.Run = runRes
	tr.Grade = gradeFn(runRes.FinalOutput)
	return tr, runErr
}
