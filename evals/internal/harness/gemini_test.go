package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aep-dev/aep-monorepo/evals/internal/scenario"
)

func TestGeminiHarnessMultiTurnShellLoop(t *testing.T) {
	var turn atomic.Int32
	var seenAPIKey string
	var secondPrevID string
	var secondResultText string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/interactions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		seenAPIKey = r.Header.Get("x-goog-api-key")

		var req geminiInteractionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		n := turn.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_ = json.NewEncoder(w).Encode(geminiInteractionResponse{
				ID:     "int-1",
				Status: "requires_action",
				Model:  "gemini-4-hydrogen",
				Steps: []geminiStep{
					{
						Type:      "function_call",
						ID:        "call-1",
						Name:      "run_shell",
						Arguments: map[string]any{"command": "echo hello-from-shell"},
					},
				},
				Usage: geminiUsage{
					TotalInputTokens:   200,
					TotalCachedTokens:  0,
					TotalOutputTokens:  20,
					TotalThoughtTokens: 30,
					TotalTokens:        250,
				},
			})
			return
		}

		secondPrevID = req.PreviousInteractionID
		rawIn, _ := json.Marshal(req.Input)
		secondResultText = string(rawIn)

		_ = json.NewEncoder(w).Encode(geminiInteractionResponse{
			ID:     "int-2",
			Status: "completed",
			Model:  "gemini-4-hydrogen",
			Steps: []geminiStep{
				{
					Type: "model_output",
					Content: []geminiContentPart{
						{Type: "text", Text: `{"remaining_books":[]}`},
					},
				},
			},
			Usage: geminiUsage{
				TotalInputTokens:   300,
				TotalCachedTokens:  150,
				TotalOutputTokens:  15,
				TotalThoughtTokens: 10,
				TotalTokens:        325,
			},
		})
	}))
	defer srv.Close()

	h := &GeminiHarness{
		APIKey:  "test-key",
		BaseURL: srv.URL,
	}

	res, err := h.Run(context.Background(), RunRequest{
		Prompt:   "Run a shell check.",
		WorkDir:  t.TempDir(),
		Modality: scenario.ModalityREST,
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if seenAPIKey != "test-key" {
		t.Fatalf("api key = %q, want test-key", seenAPIKey)
	}
	if secondPrevID != "int-1" {
		t.Fatalf("previous_interaction_id = %q, want int-1", secondPrevID)
	}
	if !strings.Contains(secondResultText, "hello-from-shell") {
		t.Fatalf("expected shell output in second turn input, got %s", secondResultText)
	}
	if res.Model != "gemini-4-hydrogen" {
		t.Fatalf("model = %q, want gemini-4-hydrogen", res.Model)
	}
	if res.Turns != 2 || res.ToolCalls != 1 {
		t.Fatalf("turns=%d toolCalls=%d, want 2/1", res.Turns, res.ToolCalls)
	}
	// Turn 1: 200 uncached, 0 cached, 50 out+thought, 250 total
	// Turn 2: 150 uncached, 150 cached, 25 out+thought, 325 total
	if res.Usage.InputTokens != 350 || res.Usage.CacheReadTokens != 150 || res.Usage.OutputTokens != 75 || res.Usage.TotalTokens != 575 {
		t.Fatalf("unexpected usage: %+v", res.Usage)
	}
	if res.FinalOutput != `{"remaining_books":[]}` {
		t.Fatalf("final output = %q", res.FinalOutput)
	}
}

func TestMCPStdioClientIgnoresNotifications(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	defer c2sR.Close()
	defer c2sW.Close()
	defer s2cR.Close()
	defer s2cW.Close()

	// Simulated MCP server writing logging notifications before responses.
	go func() {
		dec := json.NewDecoder(c2sR)
		enc := json.NewEncoder(s2cW)
		for {
			var req map[string]any
			if err := dec.Decode(&req); err != nil {
				return
			}
			method, _ := req["method"].(string)
			id := req["id"]
			if id == nil {
				continue
			}
			// Emit a server log notification first (no id).
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0",
				"method":  "notifications/message",
				"params":  map[string]any{"level": "info", "data": "log noise"},
			})
			switch method {
			case "initialize":
				_ = enc.Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      id,
					"result":  map[string]any{"protocolVersion": "2024-11-05"},
				})
			case "tools/list":
				_ = enc.Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      id,
					"result": map[string]any{
						"tools": []map[string]any{
							{
								"name":        "list-book",
								"description": "List books",
								"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
							},
						},
					},
				})
			case "tools/call":
				_ = enc.Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      id,
					"result": map[string]any{
						"content": []map[string]any{{"type": "text", "text": `{"results":[]}`}},
						"isError": false,
					},
				})
			}
		}
	}()

	client := newMCPStdioClientFromPipes(c2sW, s2cR)
	ctx := context.Background()
	if err := client.initialize(ctx); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "list-book" {
		t.Fatalf("unexpected tools: %+v", tools)
	}
	text, isErr, err := client.CallTool(ctx, "list-book", nil)
	if err != nil || isErr || text != `{"results":[]}` {
		t.Fatalf("CallTool = (%q, %v, %v)", text, isErr, err)
	}
}

func TestByNameGemini(t *testing.T) {
	h, err := ByName("gemini")
	if err != nil {
		t.Fatalf("ByName(gemini): %v", err)
	}
	if h.Name() != "gemini" {
		t.Fatalf("Name = %q, want gemini", h.Name())
	}
	if v := DetectVersion(context.Background(), h); v != "interactions-v1" {
		t.Fatalf("DetectVersion = %q, want interactions-v1", v)
	}
	if got := truncateOutput(bytes.NewBufferString("abcdef").String(), 4); !strings.HasPrefix(got, "abcd") {
		t.Fatalf("unexpected truncateOutput: %q", got)
	}
	cleaned := sanitizeToolSchema(map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type":    "object",
		"properties": map[string]any{
			"title": map[string]any{"type": "string"},
		},
	})
	if _, hasDollar := cleaned["$schema"]; hasDollar {
		t.Fatalf("expected $schema stripped: %+v", cleaned)
	}
	props, ok := cleaned["properties"].(map[string]any)
	if !ok {
		t.Fatalf("expected properties map: %+v", cleaned)
	}
	if _, hasBogusType := props["type"]; hasBogusType {
		t.Fatalf("properties map must not receive injected type field: %+v", props)
	}
}
