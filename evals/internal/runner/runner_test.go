package runner

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/aep-dev/aep-monorepo/evals/internal/harness"
	"github.com/aep-dev/aep-monorepo/evals/internal/report"
	"github.com/aep-dev/aep-monorepo/evals/internal/scenario"
)

func TestRunnerEndToEndWithMockHarness(t *testing.T) {
	urlRe := regexp.MustCompile(`http://127\.0\.0\.1:\d+`)

	mock := &harness.MockHarness{
		ModelName: "mock-model-v1",
		RunFunc: func(ctx context.Context, req harness.RunRequest) (harness.RunResult, error) {
			baseURL := urlRe.FindString(req.Prompt)
			if baseURL == "" && req.MCPServer != nil {
				for _, arg := range req.MCPServer.Args {
					if m := urlRe.FindString(arg); m != "" {
						baseURL = m
					}
				}
			}
			if baseURL == "" {
				t.Fatalf("could not locate eval server URL for modality %s", req.Modality)
			}

			do := func(method, path, body string) {
				var r *bytes.Buffer
				if body != "" {
					r = bytes.NewBufferString(body)
				} else {
					r = &bytes.Buffer{}
				}
				httpReq, _ := http.NewRequestWithContext(ctx, method, baseURL+path, r)
				if body != "" {
					httpReq.Header.Set("Content-Type", "application/json")
				}
				resp, err := http.DefaultClient.Do(httpReq)
				if err != nil {
					t.Fatalf("%s %s: %v", method, path, err)
				}
				resp.Body.Close()
			}

			do(http.MethodPost, "/books?id=dune", `{"title":"Dune","author":"Frank Herbert","pages":412}`)
			do(http.MethodPost, "/books?id=foundation", `{"title":"Foundation","author":"Isaac Asimov","pages":255}`)
			do(http.MethodGet, "/books", "")
			do(http.MethodPatch, "/books/dune", `{"pages":688}`)
			do(http.MethodDelete, "/books/foundation", "")
			do(http.MethodGet, "/books", "")

			return harness.RunResult{
				Harness:     "mock",
				Model:       "mock-model-v1",
				Turns:       4,
				ToolCalls:   6,
				Duration:    1500 * time.Millisecond,
				FinalOutput: "```json\n{\"remaining_books\": [{\"id\": \"dune\", \"title\": \"Dune\", \"author\": \"Frank Herbert\", \"pages\": 688}]}\n```",
				Usage: harness.TokenUsage{
					InputTokens:  1000,
					OutputTokens: 200,
					TotalTokens:  1200,
				},
			}, nil
		},
	}

	rep, err := Run(context.Background(), Config{
		Scenario:     scenario.BookCRUD(),
		Modalities:   scenario.AllModalities(),
		Trials:       1,
		Harness:      mock,
		AepCLIBin:    "/usr/local/bin/aepcli",
		MCPServerBin: "/tmp/aep-mcp-server/src/bin.js",
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(rep.Summaries) != 3 {
		t.Fatalf("expected 3 modality summaries, got %d", len(rep.Summaries))
	}
	for _, s := range rep.Summaries {
		if s.Passed != 1 || s.MeanAccuracy != 100 {
			t.Fatalf("modality %s failed: %+v", s.Modality, s)
		}
	}
	md := report.RenderMarkdown(rep)
	if !strings.Contains(md, "mock-model-v1") {
		t.Fatalf("expected model in markdown:\n%s", md)
	}
}
