package githubadapter

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/evals/internal/githubsim"
)

func TestOpenAPISpecParsesWithAEPLibGo(t *testing.T) {
	specBytes, err := BuildOpenAPIBytes("http://localhost:8080")
	if err != nil {
		t.Fatalf("BuildOpenAPIBytes: %v", err)
	}
	var doc openapi.OpenAPI
	if err := json.Unmarshal(specBytes, &doc); err != nil {
		t.Fatalf("unmarshal openapi: %v", err)
	}
	parsed, err := api.GetAPI(&doc, "", "")
	if err != nil {
		t.Fatalf("api.GetAPI failed on generated GitHub adapter spec: %v", err)
	}
	for _, want := range []string{"owner", "repo", "label", "issue"} {
		if _, ok := parsed.Resources[want]; !ok {
			t.Fatalf("parsed API missing resource %q", want)
		}
	}
	if parsed.Resources["label"].Methods.Delete == nil {
		t.Fatalf("expected label resource to support Delete")
	}
	if len(parsed.Resources["issue"].CustomMethods) != 2 {
		t.Fatalf("expected 2 custom methods on issue, got %d", len(parsed.Resources["issue"].CustomMethods))
	}
}

func TestAdapterEndToEndAgainstSimulator(t *testing.T) {
	sim := githubsim.New()
	sim.SeedRepo("octocat", "demo", "Demo repo")
	sim.SeedLabel("octocat", "demo", "bug", "d73a4a", "Bug")
	sim.SeedLabel("octocat", "demo", "stale", "cccccc", "Stale")
	sim.SeedIssue("octocat", "demo", "First bug", "details", "open", []string{"bug"}, false)
	sim.SeedIssue("octocat", "demo", "Closed bug", "", "closed", []string{"bug"}, false)
	sim.SeedIssue("octocat", "demo", "A pull request", "", "open", nil, true)

	var seenAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		sim.Handler().ServeHTTP(w, r)
	}))
	defer upstream.Close()
	sim.SetBaseURL(upstream.URL)

	var adapterSrv *httptest.Server
	adapter := New(upstream.URL, "", nil)
	adapterSrv = httptest.NewServer(adapter.Handler())
	defer adapterSrv.Close()
	adapter.BaseURL = adapterSrv.URL

	// 1. Auth passthrough + List labels with max_page_size=1 and page_token pagination.
	req, _ := http.NewRequest(http.MethodGet, adapterSrv.URL+"/owners/octocat/repos/demo/labels?max_page_size=1", nil)
	req.Header.Set("Authorization", "Bearer ghp_test123")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("list labels p1: %v", err)
	}
	var listP1 struct {
		Results       []map[string]any `json:"results"`
		NextPageToken string           `json:"next_page_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listP1)
	resp.Body.Close()
	if seenAuth != "Bearer ghp_test123" {
		t.Fatalf("expected auth passthrough, got %q", seenAuth)
	}
	if len(listP1.Results) != 1 || listP1.NextPageToken == "" {
		t.Fatalf("expected 1 label + next_page_token, got %+v", listP1)
	}
	if listP1.Results[0]["path"] != "owners/octocat/repos/demo/labels/bug" {
		t.Fatalf("unexpected label path: %v", listP1.Results[0]["path"])
	}

	// Page 2 using opaque page_token.
	resp2, err := http.Get(adapterSrv.URL + "/owners/octocat/repos/demo/labels?max_page_size=1&page_token=" + listP1.NextPageToken)
	if err != nil {
		t.Fatalf("list labels p2: %v", err)
	}
	var listP2 struct {
		Results       []map[string]any `json:"results"`
		NextPageToken string           `json:"next_page_token"`
	}
	_ = json.NewDecoder(resp2.Body).Decode(&listP2)
	resp2.Body.Close()
	if len(listP2.Results) != 1 || listP2.Results[0]["id"] != "stale" || listP2.NextPageToken != "" {
		t.Fatalf("unexpected page 2: %+v", listP2)
	}

	// 2. Duplicate label create translates GitHub 422 -> AEP 409 Conflict.
	dupResp, err := http.Post(adapterSrv.URL+"/owners/octocat/repos/demo/labels?id=bug", "application/json", bytes.NewBufferString(`{"color":"ffffff"}`))
	if err != nil {
		t.Fatalf("dup create: %v", err)
	}
	dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate create status = %d, want 409", dupResp.StatusCode)
	}

	// 3. Create, Update (merge-patch+json), and Delete label.
	cResp, err := http.Post(adapterSrv.URL+"/owners/octocat/repos/demo/labels?id=triage", "application/json", bytes.NewBufferString(`{"color":"#fbca04","description":"Needs triage"}`))
	if err != nil || cResp.StatusCode != http.StatusCreated {
		t.Fatalf("create label failed: err=%v status=%v", err, cResp)
	}
	cResp.Body.Close()

	patchReq, _ := http.NewRequest(http.MethodPatch, adapterSrv.URL+"/owners/octocat/repos/demo/labels/triage", bytes.NewBufferString(`{"description":"Updated"}`))
	patchReq.Header.Set("Content-Type", "application/merge-patch+json")
	pResp, err := http.DefaultClient.Do(patchReq)
	if err != nil || pResp.StatusCode != http.StatusOK {
		t.Fatalf("patch label failed: err=%v status=%v", err, pResp)
	}
	pResp.Body.Close()

	delReq, _ := http.NewRequest(http.MethodDelete, adapterSrv.URL+"/owners/octocat/repos/demo/labels/triage", nil)
	dResp, err := http.DefaultClient.Do(delReq)
	if err != nil || dResp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete label failed: err=%v status=%v", err, dResp)
	}
	dResp.Body.Close()

	// 4. List issues returns BOTH open and closed issues, excludes PRs, and flattens labels to []string.
	iResp, err := http.Get(adapterSrv.URL + "/owners/octocat/repos/demo/issues")
	if err != nil {
		t.Fatalf("list issues: %v", err)
	}
	var issueList struct {
		Results []map[string]any `json:"results"`
	}
	_ = json.NewDecoder(iResp.Body).Decode(&issueList)
	iResp.Body.Close()
	if len(issueList.Results) != 2 {
		t.Fatalf("expected 2 issues (open + closed, excluding PR), got %d: %+v", len(issueList.Results), issueList.Results)
	}

	// 5. Custom method :close transitions issue #1 to closed.
	closeResp, err := http.Post(adapterSrv.URL+"/owners/octocat/repos/demo/issues/1:close", "application/json", bytes.NewBufferString(`{}`))
	if err != nil {
		t.Fatalf("close issue: %v", err)
	}
	rawClose, _ := io.ReadAll(closeResp.Body)
	closeResp.Body.Close()
	if closeResp.StatusCode != http.StatusOK {
		t.Fatalf(":close status = %d: %s", closeResp.StatusCode, string(rawClose))
	}
	var closedIssue map[string]any
	_ = json.Unmarshal(rawClose, &closedIssue)
	if closedIssue["state"] != "closed" {
		t.Fatalf("expected state=closed after :close, got %+v", closedIssue)
	}
}
