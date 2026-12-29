package scenario

import (
	"bytes"
	"net/http"
	"testing"
)

func TestGitHubTriageGradingAEPAndNative(t *testing.T) {
	sc := GitHubTriage()
	finalJSON := "```json\n" + `{
  "deleted_labels": ["deprecated"],
  "created_label": "needs-triage",
  "closed_issue_titles": ["Legacy XML parser crash", "Old theme selector idea"],
  "triaged_bug_title": "Fix memory leak in connection pool",
  "created_issue_title": "Add OpenAPI pagination support",
  "total_issue_count": 6
}` + "\n```"

	t.Run("aep-rest", func(t *testing.T) {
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

		prefix := "/owners/octocat/repos/aep-demo"
		do(http.MethodGet, prefix+"/labels", "")
		do(http.MethodGet, prefix+"/issues", "")
		do(http.MethodDelete, prefix+"/labels/deprecated", "")
		do(http.MethodPost, prefix+"/labels?id=needs-triage", `{"color":"fbca04","description":"Needs engineering triage"}`)
		do(http.MethodPatch, prefix+"/labels/bug", `{"description":"Confirmed software defect"}`)
		do(http.MethodPost, prefix+"/issues/1:close", `{}`)
		do(http.MethodPost, prefix+"/issues/3:close", `{}`)
		do(http.MethodPatch, prefix+"/issues/2", `{"labels":["bug","needs-triage"]}`)
		do(http.MethodPost, prefix+"/issues", `{"title":"Add OpenAPI pagination support","body":"Support AEP-158 cursor pagination across all list endpoints.","labels":["enhancement","needs-triage"]}`)
		do(http.MethodGet, prefix+"/labels", "")
		do(http.MethodGet, prefix+"/issues", "")

		g := gradeFn(finalJSON)
		if !g.Passed || g.Score != 100 {
			t.Fatalf("expected 100%% pass, got passed=%v score=%.1f checks=%+v", g.Passed, g.Score, g.Checks)
		}
	})

	t.Run("native-rest", func(t *testing.T) {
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

		prefix := "/repos/octocat/aep-demo"
		do(http.MethodGet, prefix+"/labels", "")
		do(http.MethodGet, prefix+"/issues?state=all", "")
		do(http.MethodDelete, prefix+"/labels/deprecated", "")
		do(http.MethodPost, prefix+"/labels", `{"name":"needs-triage","color":"fbca04","description":"Needs engineering triage"}`)
		do(http.MethodPatch, prefix+"/labels/bug", `{"description":"Confirmed software defect"}`)
		do(http.MethodPatch, prefix+"/issues/1", `{"state":"closed"}`)
		do(http.MethodPatch, prefix+"/issues/3", `{"state":"closed"}`)
		do(http.MethodPatch, prefix+"/issues/2", `{"labels":["bug","needs-triage"]}`)
		do(http.MethodPost, prefix+"/issues", `{"title":"Add OpenAPI pagination support","body":"Support AEP-158 cursor pagination across all list endpoints.","labels":["enhancement","needs-triage"]}`)
		do(http.MethodGet, prefix+"/labels", "")
		do(http.MethodGet, prefix+"/issues?state=all", "")

		g := gradeFn(finalJSON)
		if !g.Passed || g.Score != 100 {
			t.Fatalf("expected 100%% pass, got passed=%v score=%.1f checks=%+v", g.Passed, g.Score, g.Checks)
		}
	})
}
