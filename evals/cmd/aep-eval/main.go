package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aep-dev/aep-monorepo/evals/internal/harness"
	"github.com/aep-dev/aep-monorepo/evals/internal/report"
	"github.com/aep-dev/aep-monorepo/evals/internal/runner"
	"github.com/aep-dev/aep-monorepo/evals/internal/scenario"
)

func main() {
	var (
		harnessName   = flag.String("harness", "agy", "Agent harness CLI to invoke (agy, claude, codex, pi)")
		modelName     = flag.String("model", "", "Optional model identifier passed to the harness")
		scenarioName  = flag.String("scenario", "book-crud", "Eval scenario name (use --list-scenarios to see all)")
		modalitiesRaw = flag.String("modalities", "", "Comma-separated modalities to evaluate (defaults to scenario's default modalities)")
		trials        = flag.Int("trials", 1, "Number of trials to run per modality")
		timeout       = flag.Duration("timeout", 3*time.Minute, "Timeout per trial")
		aepcliBin     = flag.String("aepcli", "", "Path to compiled aepcli binary (defaults to bazel-bin or PATH)")
		mcpServerBin  = flag.String("mcp-server", "", "Path to aep-mcp-server/src/bin.js (auto-detected from repo root)")
		nodeBin       = flag.String("node", "node", "Path to node binary for launching aep-mcp-server")
		outJSON         = flag.String("out-json", "", "Optional path to write detailed JSON report")
		outMD           = flag.String("out-md", "", "Optional path to write Markdown report")
		measureBaseline = flag.Bool("measure-baseline", true, "Run a bare no-tool probe to measure fixed harness system-prompt input tokens")
		listScenarios   = flag.Bool("list-scenarios", false, "List available scenarios and exit")
	)
	flag.Parse()

	if *listScenarios {
		reg := scenario.Registry()
		names := make([]string, 0, len(reg))
		for k := range reg {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Printf("%-20s %s\n", name, reg[name].Description)
		}
		return
	}

	sc, ok := scenario.Get(*scenarioName)
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown scenario %q (run with --list-scenarios)\n", *scenarioName)
		os.Exit(2)
	}

	h, err := harness.ByName(*harnessName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(2)
	}

	var modalities []scenario.Modality
	if strings.TrimSpace(*modalitiesRaw) != "" {
		var err error
		modalities, err = parseModalities(*modalitiesRaw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			os.Exit(2)
		}
	} else if len(sc.DefaultModalities) > 0 {
		modalities = sc.DefaultModalities
	} else {
		modalities = scenario.AllModalities()
	}

	repoRoot := findRepoRoot()
	resolvedCLI := resolveAepCLI(*aepcliBin, repoRoot)
	resolvedMCP := resolveMCPServer(*mcpServerBin, repoRoot)

	rep, err := runner.Run(context.Background(), runner.Config{
		Scenario:       sc,
		Modalities:     modalities,
		Trials:         *trials,
		Harness:        h,
		Model:          *modelName,
		AepCLIBin:      resolvedCLI,
		MCPServerBin:   resolvedMCP,
		NodeBin:         *nodeBin,
		Timeout:         *timeout,
		MeasureBaseline: *measureBaseline,
		ProgressWriter:  os.Stderr,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "eval failed: %v\n", err)
		os.Exit(1)
	}

	md := report.RenderMarkdown(rep)
	fmt.Println()
	fmt.Print(md)

	if *outJSON != "" {
		jsonPath := resolveOutputPath(*outJSON, repoRoot)
		if err := report.WriteJSON(jsonPath, rep); err != nil {
			fmt.Fprintf(os.Stderr, "write json report: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "[aep-eval] Wrote JSON report to %s\n", jsonPath)
	}
	if *outMD != "" {
		mdPath := resolveOutputPath(*outMD, repoRoot)
		if err := os.MkdirAll(filepath.Dir(mdPath), 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "mkdir for md report: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(mdPath, []byte(md), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "write md report: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "[aep-eval] Wrote Markdown report to %s\n", mdPath)
	}
}

func resolveOutputPath(p, repoRoot string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(repoRoot, p)
}

func parseModalities(raw string) ([]scenario.Modality, error) {
	var out []scenario.Modality
	for _, part := range strings.Split(raw, ",") {
		p := scenario.Modality(strings.TrimSpace(part))
		switch p {
		case scenario.ModalityNativeREST, scenario.ModalityREST, scenario.ModalityCLI, scenario.ModalityMCP:
			out = append(out, p)
		case "":
			continue
		default:
			return nil, fmt.Errorf("unknown modality %q (supported: native-rest, rest, aepcli, aep-mcp)", p)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("at least one modality must be specified")
	}
	return out, nil
}

func findRepoRoot() string {
	if ws := os.Getenv("BUILD_WORKSPACE_DIRECTORY"); ws != "" {
		return ws
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "MODULE.bazel")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return wd
		}
		dir = parent
	}
}

func resolveAepCLI(explicit, repoRoot string) string {
	if explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err == nil {
			return abs
		}
		return explicit
	}
	candidates := []string{
		filepath.Join(repoRoot, "bazel-bin", "aepcli", "cmd", "aepcli", "aepcli_", "aepcli"),
		filepath.Join(repoRoot, "bazel-bin", "aepcli", "cmd", "aepcli", "aepcli"),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return "aepcli"
}

func resolveMCPServer(explicit, repoRoot string) string {
	if explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err == nil {
			return abs
		}
		return explicit
	}
	candidate := filepath.Join(repoRoot, "aep-mcp-server", "src", "bin.js")
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}
	return ""
}
