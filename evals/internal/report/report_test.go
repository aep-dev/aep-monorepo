package report

import (
	"strings"
	"testing"
	"time"

	"github.com/aep-dev/aep-monorepo/evals/internal/harness"
	"github.com/aep-dev/aep-monorepo/evals/internal/scenario"
)

func TestBuildAndRenderMarkdown(t *testing.T) {
	results := []TrialResult{
		{
			Modality: scenario.ModalityREST,
			Trial:    1,
			Run: harness.RunResult{
				Harness:   "agy",
				Model:     "gemini-test",
				Turns:     6,
				ToolCalls: 3,
				Duration:  12500 * time.Millisecond,
				Usage: harness.TokenUsage{
					InputTokens:     10000,
					CacheReadTokens: 2000,
					OutputTokens:    800,
					TotalTokens:     12800,
				},
			},
			Grade: scenario.Grade{Passed: true, Score: 100, HTTPCalls: 7, HTTPErrorCalls: 1},
		},
		{
			Modality: scenario.ModalityCLI,
			Trial:    1,
			Run: harness.RunResult{
				Harness:   "agy",
				Model:     "gemini-test",
				Turns:     4,
				ToolCalls: 5,
				Duration:  8200 * time.Millisecond,
				Usage: harness.TokenUsage{
					InputTokens:     4000,
					CacheReadTokens: 1500,
					OutputTokens:    500,
					TotalTokens:     6000,
				},
			},
			Grade: scenario.Grade{Passed: true, Score: 100, HTTPCalls: 6, HTTPErrorCalls: 0},
		},
	}

	rep := Build("agy", "1.6.4", "", "book-crud", 1, 2500, []scenario.Modality{scenario.ModalityREST, scenario.ModalityCLI}, results)
	if rep.Model != "gemini-test" {
		t.Fatalf("model = %q, want gemini-test", rep.Model)
	}
	md := RenderMarkdown(rep)
	for _, want := range []string{
		"- **Model**: `gemini-test`",
		"- **Harness**: `agy` (`1.6.4`)",
		"| `rest` | 1/1 | 100.0% | 12,800 (10,000 / 2,000 / 800) | 3 | 7 (1) | 12.5s |",
		"| `aepcli` | 1/1 | 100.0% | 6,000 (4,000 / 1,500 / 500) | 5 | 6 (0) | 8.2s |",
		"### Token Usage Analysis",
		"Fixed harness baseline",
		"| `rest` | 10,000 | +7,500 | 2,000 | 800 | 3 |",
		"| `aepcli` | 4,000 | +1,500 | 1,500 | 500 | 5 |",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
}
