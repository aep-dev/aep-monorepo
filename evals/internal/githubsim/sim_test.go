package githubsim

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSimulatorGitHubRESTSemantics(t *testing.T) {
	sim := New()
	sim.SeedRepo("octocat", "demo", "Demo repo")
	sim.SeedLabel("octocat", "demo", "bug", "d73a4a", "Bug")
	sim.SeedLabel("octocat", "demo", "stale", "cccccc", "Stale")
	sim.SeedIssue("octocat", "demo", "Open issue", "", "open", []string{"bug"}, false)
	sim.SeedIssue("octocat", "demo", "Closed issue", "", "closed", []string{"bug"}, false)
	sim.SeedIssue("octocat", "demo", "PR item", "", "open", nil, true)

	ts := httptest.NewServer(sim.Handler())
	defer ts.Close()
	sim.SetBaseURL(ts.URL)

	// Default list issues returns only open items (including PR), paginated with Link header.
	resp, err := http.Get(ts.URL + "/repos/octocat/demo/issues?per_page=1&page=1")
	if err != nil {
		t.Fatalf("list issues: %v", err)
	}
	defer resp.Body.Close()
	if link := resp.Header.Get("Link"); !strings.Contains(link, `rel="next"`) {
		t.Fatalf("expected Link rel=next header, got %q", link)
	}
	var page1 []Issue
	if err := json.NewDecoder(resp.Body).Decode(&page1); err != nil {
		t.Fatalf("decode page1: %v", err)
	}
	if len(page1) != 1 || page1[0].Title != "Open issue" {
		t.Fatalf("unexpected page1: %+v", page1)
	}

	// state=all returns open, closed, and PR.
	respAll, err := http.Get(ts.URL + "/repos/octocat/demo/issues?state=all")
	if err != nil {
		t.Fatalf("list all issues: %v", err)
	}
	defer respAll.Body.Close()
	var all []Issue
	if err := json.NewDecoder(respAll.Body).Decode(&all); err != nil {
		t.Fatalf("decode all: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 items with state=all, got %d", len(all))
	}

	// Duplicate label create returns 422 Unprocessable Entity.
	dupResp, err := http.Post(ts.URL+"/repos/octocat/demo/labels", "application/json", bytes.NewBufferString(`{"name":"bug","color":"ffffff"}`))
	if err != nil {
		t.Fatalf("post duplicate label: %v", err)
	}
	dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate label status = %d, want 422", dupResp.StatusCode)
	}
}
