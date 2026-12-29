package server

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/meta"
)

func TestEvalServerRecordsAgentTrafficAndExcludesSetupAndDirectGet(t *testing.T) {
	srv, err := Start(meta.ResourceDefinition{
		Singular:       "book",
		Plural:         "books",
		UserSettableId: true,
		Schema: openapi.Schema{
			Type: "object",
			Properties: map[string]openapi.Schema{
				"title": {Type: "string"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	// Setup should not have been recorded.
	if got := len(srv.Trace()); got != 0 {
		t.Fatalf("expected 0 trace entries after setup, got %d", got)
	}

	// Perform a real HTTP POST as an agent would.
	resp, err := http.Post(srv.URL+"/books?id=dune", "application/json", bytes.NewBufferString(`{"title":"Dune"}`))
	if err != nil {
		t.Fatalf("POST /books failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("expected 2xx status, got %d", resp.StatusCode)
	}

	// DirectGet should return the created resource without adding to trace.
	status, body, err := srv.DirectGet("/books/dune")
	if err != nil {
		t.Fatalf("DirectGet failed: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("DirectGet expected 200, got %d: %s", status, string(body))
	}

	trace := srv.Trace()
	if len(trace) != 1 {
		t.Fatalf("expected 1 trace entry, got %d", len(trace))
	}
	if trace[0].Method != http.MethodPost || trace[0].Path != "/books" {
		t.Fatalf("unexpected trace entry: %+v", trace[0])
	}
}
