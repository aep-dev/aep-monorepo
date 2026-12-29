package scenario

import (
	"bytes"
	"net/http"
	"testing"
)

func TestForgeTriageGradingBlindedAEPAndNonAEP(t *testing.T) {
	sc := ForgeTriage()
	finalJSON := "```json\n" + `{
  "deleted_tags": ["deprecated"],
  "created_tag": "needs-triage",
  "closed_ticket_titles": ["Legacy XML parser crash", "Old theme selector idea"],
  "triaged_bug_title": "Fix memory leak in connection pool",
  "created_ticket_title": "Add cursor pagination support",
  "total_ticket_count": 6
}` + "\n```"

	t.Run("blinded-aep-rest", func(t *testing.T) {
		srv, gradeFn, err := sc.StartTarget(ModalityREST)
		if err != nil {
			t.Fatalf("StartTarget(rest): %v", err)
		}
		defer srv.Close()

		do := func(method, path, body string) {
			t.Helper()
			req, _ := http.NewRequest(method, srv.URL+path, bytes.NewBufferString(body))
			if body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("%s %s: %v", method, path, err)
			}
			defer resp.Body.Close()
			if resp.StatusCode/100 != 2 {
				t.Fatalf("%s %s -> status %d", method, path, resp.StatusCode)
			}
		}

		prefix := "/orgs/acme/workspaces/core-api"
		do(http.MethodGet, prefix+"/tags", "")
		do(http.MethodGet, prefix+"/tickets", "")
		do(http.MethodDelete, prefix+"/tags/deprecated", "")
		do(http.MethodPost, prefix+"/tags?id=needs-triage", `{"color":"fbca04","description":"Needs engineering triage"}`)
		do(http.MethodPatch, prefix+"/tags/bug", `{"description":"Confirmed software defect"}`)
		do(http.MethodPost, prefix+"/tickets/1:close", `{}`)
		do(http.MethodPost, prefix+"/tickets/3:close", `{}`)
		do(http.MethodPatch, prefix+"/tickets/2", `{"tags":["bug","needs-triage"]}`)
		do(http.MethodPost, prefix+"/tickets", `{"title":"Add cursor pagination support","body":"Support opaque cursor pagination across all list endpoints.","tags":["enhancement","needs-triage"]}`)
		do(http.MethodGet, prefix+"/tags", "")
		do(http.MethodGet, prefix+"/tickets", "")

		g := gradeFn(finalJSON)
		if !g.Passed || g.Score != 100 {
			t.Fatalf("expected 100%% pass, got passed=%v score=%.1f checks=%+v", g.Passed, g.Score, g.Checks)
		}
	})

	t.Run("blinded-non-aep-rest", func(t *testing.T) {
		srv, gradeFn, err := sc.StartTarget(ModalityNativeREST)
		if err != nil {
			t.Fatalf("StartTarget(native-rest): %v", err)
		}
		defer srv.Close()

		do := func(method, path, body string) {
			t.Helper()
			req, _ := http.NewRequest(method, srv.URL+path, bytes.NewBufferString(body))
			if body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("%s %s: %v", method, path, err)
			}
			defer resp.Body.Close()
			if resp.StatusCode/100 != 2 {
				t.Fatalf("%s %s -> status %d", method, path, resp.StatusCode)
			}
		}

		prefix := "/projects/acme/core-api"
		do(http.MethodGet, prefix+"/tags", "")
		do(http.MethodGet, prefix+"/tickets?state=all", "")
		do(http.MethodDelete, prefix+"/tags/deprecated", "")
		do(http.MethodPost, prefix+"/tags", `{"name":"needs-triage","color":"fbca04","description":"Needs engineering triage"}`)
		do(http.MethodPatch, prefix+"/tags/bug", `{"description":"Confirmed software defect"}`)
		do(http.MethodPatch, prefix+"/tickets/1", `{"state":"closed"}`)
		do(http.MethodPatch, prefix+"/tickets/3", `{"state":"closed"}`)
		do(http.MethodPatch, prefix+"/tickets/2", `{"tags":["bug","needs-triage"]}`)
		do(http.MethodPost, prefix+"/tickets", `{"title":"Add cursor pagination support","body":"Support opaque cursor pagination across all list endpoints.","tags":["enhancement","needs-triage"]}`)
		do(http.MethodGet, prefix+"/tags", "")
		do(http.MethodGet, prefix+"/tickets?state=all", "")

		g := gradeFn(finalJSON)
		if !g.Passed || g.Score != 100 {
			t.Fatalf("expected 100%% pass, got passed=%v score=%.1f checks=%+v", g.Passed, g.Score, g.Checks)
		}
	})
}
