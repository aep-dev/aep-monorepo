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
	MedianHTTPCalls   int               `json:"median_http_calls"`
	MedianHTTPErrors  int               `json:"median_http_errors"`
	MedianDurationMs  int64             `json:"median_duration_ms"`
}

// EvalReport is the top-level report produced by an eval run.
type EvalReport struct {
	Timestamp      time.Time         `json:"timestamp"`
	Harness        string            `json:"harness"`
	HarnessVersion string            `json:"harness_version,omitempty"`
	Model          string            `json:"model"`
	Scenario       string            `json:"scenario"`
	Trials         int               `json:"trials_per_modality"`
	Summaries      []ModalitySummary `json:"summaries"`
	Results        []TrialResult     `json:"results"`
}

// Build aggregates raw trial results into an EvalReport.
func Build(harnessName, harnessVersion, requestedModel, scenarioName string, trialsPerModality int, modalities []scenario.Modality, results []TrialResult) EvalReport {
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
		Timestamp:      time.Now().UTC(),
		Harness:        harnessName,
		HarnessVersion: harnessVersion,
		Model:          resolvedModel,
		Scenario:       scenarioName,
		Trials:         trialsPerModality,
		Summaries:      summaries,
		Results:        results,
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
		MedianHTTPCalls:   medianInt(httpCalls),
		MedianHTTPErrors:  medianInt(httpErrs),
		MedianDurationMs:  medianInt64(durations),
	}
}

// RenderMarkdown formats the EvalReport as a Markdown summary table.
func RenderMarkdown(rep EvalReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## AEP Modality Eval Report\n\n")
	fmt.Fprintf(&b, "- **Model**: `%s`\n", rep.Model)
	if rep.HarnessVersion != "" {
		fmt.Fprintf(&b, "- **Harness**: `%s` (`%s`)\n", rep.Harness, rep.HarnessVersion)
	} else {
		fmt.Fprintf(&b, "- **Harness**: `%s`\n", rep.Harness)
	}
	fmt.Fprintf(&b, "- **Scenario**: `%s`\n", rep.Scenario)
	fmt.Fprintf(&b, "- **Trials per modality**: %d\n", rep.Trials)
	fmt.Fprintf(&b, "- **Timestamp**: %s\n\n", rep.Timestamp.Format(time.RFC3339))

	b.WriteString("| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Turns | HTTP Calls (Errors) | Latency |\n")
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
			s.MedianTurns,
			s.MedianHTTPCalls, s.MedianHTTPErrors,
			latency,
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
