package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aep-dev/aep-monorepo/evals/internal/harness"
	"github.com/aep-dev/aep-monorepo/evals/internal/scenario"
)

// TrialResult holds the full telemetry and grading outcome of a single trial.
type TrialResult struct {
	Modality scenario.Modality `json:"modality"`
	Trial    int               `json:"trial"`
	Run      harness.RunResult `json:"run"`
	Grade    scenario.Grade    `json:"grade"`
	Error    string            `json:"error,omitempty"`
}

// ModalitySummary aggregates metrics across all trials for one modality.
type ModalitySummary struct {
	Modality          scenario.Modality `json:"modality"`
	Trials            int               `json:"trials"`
	Passed            int               `json:"passed"`
	MeanAccuracy      float64           `json:"mean_accuracy"`
	MedianTotalTokens int               `json:"median_total_tokens"`
	MedianInputTokens int               `json:"median_input_tokens"`
	MedianCacheTokens int               `json:"median_cache_tokens"`
	MedianOutTokens   int               `json:"median_output_tokens"`
	MedianTurns       int               `json:"median_turns"`
	MedianToolCalls   int               `json:"median_tool_calls"`
	MedianHTTPCalls   int               `json:"median_http_calls"`
	MedianHTTPErrors  int               `json:"median_http_errors"`
	MedianDurationMs  int64             `json:"median_duration_ms"`
}

// EvalReport is the top-level report produced by an eval run.
type EvalReport struct {
	Timestamp           time.Time         `json:"timestamp"`
	Harness             string            `json:"harness"`
	HarnessVersion      string            `json:"harness_version,omitempty"`
	Model               string            `json:"model"`
	Scenario            string            `json:"scenario"`
	Trials              int               `json:"trials_per_modality"`
	BaselineInputTokens int               `json:"baseline_input_tokens,omitempty"`
	Summaries           []ModalitySummary `json:"summaries"`
	Results             []TrialResult     `json:"results"`
}

// Build aggregates raw trial results into an EvalReport.
func Build(harnessName, harnessVersion, requestedModel, scenarioName string, trialsPerModality, baselineInputTokens int, modalities []scenario.Modality, results []TrialResult) EvalReport {
	resolvedModel := requestedModel
	for _, r := range results {
		if r.Run.Model != "" {
			resolvedModel = r.Run.Model
			break
		}
	}
	if resolvedModel == "" {
		resolvedModel = "default"
	}

	byModality := make(map[scenario.Modality][]TrialResult)
	for _, r := range results {
		byModality[r.Modality] = append(byModality[r.Modality], r)
	}

	summaries := make([]ModalitySummary, 0, len(modalities))
	for _, mod := range modalities {
		trs := byModality[mod]
		if len(trs) == 0 {
			continue
		}
		summaries = append(summaries, summarizeModality(mod, trs))
	}

	return EvalReport{
		Timestamp:           time.Now().UTC(),
		Harness:             harnessName,
		HarnessVersion:      harnessVersion,
		Model:               resolvedModel,
		Scenario:            scenarioName,
		Trials:              trialsPerModality,
		BaselineInputTokens: baselineInputTokens,
		Summaries:           summaries,
		Results:             results,
	}
}

func summarizeModality(mod scenario.Modality, trs []TrialResult) ModalitySummary {
	var passed int
	var accSum float64
	totals := make([]int, 0, len(trs))
	inputs := make([]int, 0, len(trs))
	caches := make([]int, 0, len(trs))
	outputs := make([]int, 0, len(trs))
	turns := make([]int, 0, len(trs))
	toolCalls := make([]int, 0, len(trs))
	httpCalls := make([]int, 0, len(trs))
	httpErrs := make([]int, 0, len(trs))
	durations := make([]int64, 0, len(trs))

	for _, t := range trs {
		if t.Grade.Passed && t.Error == "" {
			passed++
		}
		accSum += t.Grade.Score
		totals = append(totals, t.Run.Usage.TotalTokens)
		inputs = append(inputs, t.Run.Usage.InputTokens)
		caches = append(caches, t.Run.Usage.CacheReadTokens+t.Run.Usage.CacheWriteTokens)
		outputs = append(outputs, t.Run.Usage.OutputTokens)
		turns = append(turns, t.Run.Turns)
		toolCalls = append(toolCalls, t.Run.ToolCalls)
		httpCalls = append(httpCalls, t.Grade.HTTPCalls)
		httpErrs = append(httpErrs, t.Grade.HTTPErrorCalls)
		durations = append(durations, t.Run.Duration.Milliseconds())
	}

	return ModalitySummary{
		Modality:          mod,
		Trials:            len(trs),
		Passed:            passed,
		MeanAccuracy:      accSum / float64(len(trs)),
		MedianTotalTokens: medianInt(totals),
		MedianInputTokens: medianInt(inputs),
		MedianCacheTokens: medianInt(caches),
		MedianOutTokens:   medianInt(outputs),
		MedianTurns:       medianInt(turns),
		MedianToolCalls:   medianInt(toolCalls),
		MedianHTTPCalls:   medianInt(httpCalls),
		MedianHTTPErrors:  medianInt(httpErrs),
		MedianDurationMs:  medianInt64(durations),
	}
}

// RenderMarkdown formats the EvalReport as a Markdown summary table with a
// token usage breakdown and analysis section.
func RenderMarkdown(rep EvalReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## AEP Modality Eval Report\n\n")
	fmt.Fprintf(&b, "- **Date**: `%s`\n", rep.Timestamp.Format("2006-01-02"))
	fmt.Fprintf(&b, "- **Model**: `%s`\n", rep.Model)
	if rep.HarnessVersion != "" {
		fmt.Fprintf(&b, "- **Harness**: `%s` (`%s`)\n", rep.Harness, rep.HarnessVersion)
	} else {
		fmt.Fprintf(&b, "- **Harness**: `%s`\n", rep.Harness)
	}
	fmt.Fprintf(&b, "- **Scenario**: `%s`\n", rep.Scenario)
	fmt.Fprintf(&b, "- **Trials per modality**: %d\n", rep.Trials)
	fmt.Fprintf(&b, "- **Timestamp**: %s\n\n", rep.Timestamp.Format(time.RFC3339))

	b.WriteString("| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |\n")
	b.WriteString("| :--- | :---: | :---: | :---: | :---: | :---: | :---: |\n")
	for _, s := range rep.Summaries {
		tokenStr := fmt.Sprintf("%s (%s / %s / %s)",
			formatInt(s.MedianTotalTokens),
			formatInt(s.MedianInputTokens),
			formatInt(s.MedianCacheTokens),
			formatInt(s.MedianOutTokens),
		)
		latency := fmt.Sprintf("%.1fs", float64(s.MedianDurationMs)/1000.0)
		fmt.Fprintf(&b, "| `%s` | %d/%d | %.1f%% | %s | %d | %d (%d) | %s |\n",
			s.Modality,
			s.Passed, s.Trials,
			s.MeanAccuracy,
			tokenStr,
			s.MedianToolCalls,
			s.MedianHTTPCalls, s.MedianHTTPErrors,
			latency,
		)
	}

	if len(rep.Summaries) > 0 {
		b.WriteString("\n### Token Usage Analysis\n\n")
		if rep.BaselineInputTokens > 0 {
			fmt.Fprintf(&b, "- **Fixed harness baseline** (bare no-tool prompt): `%s` input tokens (system prompt + built-in tool declarations).\n\n", formatInt(rep.BaselineInputTokens))
		}
		b.WriteString("| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |\n")
		b.WriteString("| :--- | :---: | :---: | :---: | :---: | :---: |\n")
		for _, s := range rep.Summaries {
			deltaStr := "n/a"
			if rep.BaselineInputTokens > 0 {
				delta := s.MedianInputTokens - rep.BaselineInputTokens
				sign := "+"
				if delta < 0 {
					sign = ""
				}
				deltaStr = fmt.Sprintf("%s%s", sign, formatInt(delta))
			}
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s | %d |\n",
				s.Modality,
				formatInt(s.MedianInputTokens),
				deltaStr,
				formatInt(s.MedianCacheTokens),
				formatInt(s.MedianOutTokens),
				s.MedianToolCalls,
			)
		}

		if len(rep.Summaries) >= 2 {
			minTok, maxTok := rep.Summaries[0], rep.Summaries[0]
			for _, s := range rep.Summaries[1:] {
				if s.MedianTotalTokens < minTok.MedianTotalTokens {
					minTok = s
				}
				if s.MedianTotalTokens > maxTok.MedianTotalTokens {
					maxTok = s
				}
			}
			b.WriteString("\n**Observations:**\n")
			if minTok.MedianTotalTokens > 0 && maxTok.Modality != minTok.Modality {
				pct := float64(maxTok.MedianTotalTokens-minTok.MedianTotalTokens) / float64(minTok.MedianTotalTokens) * 100
				fmt.Fprintf(&b, "- Lowest total tokens: `%s` (%s); highest: `%s` (%s, +%.1f%%).\n",
					minTok.Modality, formatInt(minTok.MedianTotalTokens),
					maxTok.Modality, formatInt(maxTok.MedianTotalTokens), pct)
			}
			fmt.Fprintf(&b, "- Tool-call round-trips (`%s`: %d vs `%s`: %d) directly drive cache-token re-reads as the system prefix is resent each step.\n",
				minTok.Modality, minTok.MedianToolCalls, maxTok.Modality, maxTok.MedianToolCalls)
		}

		if phaseTable := renderPhaseBreakdown(rep); phaseTable != "" {
			b.WriteString("\n### Phase Token Breakdown\n\n")
			b.WriteString(phaseTable)
		}
	}
	return b.String()
}

func renderPhaseBreakdown(rep EvalReport) string {
	byMod := map[scenario.Modality]map[string]harness.PhaseTokens{}
	hasAny := false
	for _, tr := range rep.Results {
		if len(tr.Run.Phases) == 0 {
			continue
		}
		hasAny = true
		if _, ok := byMod[tr.Modality]; !ok {
			byMod[tr.Modality] = map[string]harness.PhaseTokens{}
		}
		for _, p := range tr.Run.Phases {
			cur := byMod[tr.Modality][p.Phase]
			cur.Phase = p.Phase
			cur.LLMSteps += p.LLMSteps
			cur.ToolCalls += p.ToolCalls
			cur.InputTokens += p.InputTokens
			cur.CacheTokens += p.CacheTokens
			cur.OutputTokens += p.OutputTokens
			cur.TotalTokens += p.TotalTokens
			byMod[tr.Modality][p.Phase] = cur
		}
	}
	if !hasAny {
		return ""
	}

	var b strings.Builder
	b.WriteString("Per-phase token breakdown (`In / Cache / Out`, plus tool calls where applicable; aggregated across trials):\n\n")
	b.WriteString("| Modality | Init | Discovery | Execution | Synthesis |\n")
	b.WriteString("| :--- | :---: | :---: | :---: | :---: |\n")

	fmtPhase := func(pt harness.PhaseTokens, showCalls bool) string {
		if pt.LLMSteps == 0 && pt.ToolCalls == 0 {
			return "—"
		}
		base := fmt.Sprintf("%s / %s / %s", formatInt(pt.InputTokens), formatInt(pt.CacheTokens), formatInt(pt.OutputTokens))
		if showCalls {
			return fmt.Sprintf("%s (%d calls)", base, pt.ToolCalls)
		}
		return base
	}

	for _, s := range rep.Summaries {
		pm := byMod[s.Modality]
		if len(pm) == 0 {
			continue
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s |\n",
			s.Modality,
			fmtPhase(pm["init"], false),
			fmtPhase(pm["discovery"], true),
			fmtPhase(pm["execution"], true),
			fmtPhase(pm["synthesis"], false),
		)
	}
	return b.String()
}

// WriteJSON writes the full EvalReport to disk as indented JSON.
func WriteJSON(path string, rep EvalReport) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func medianInt(vals []int) int {
	if len(vals) == 0 {
		return 0
	}
	cp := make([]int, len(vals))
	copy(cp, vals)
	sort.Ints(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2
}

func medianInt64(vals []int64) int64 {
	if len(vals) == 0 {
		return 0
	}
	cp := make([]int64, len(vals))
	copy(cp, vals)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2
}

func formatInt(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
	}
	for i := rem; i < len(s); i += 3 {
		if len(out) > 0 {
			out = append(out, ',')
		}
		out = append(out, s[i:i+3]...)
	}
	return string(out)
}
