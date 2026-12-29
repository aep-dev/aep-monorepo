package scenario

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"

	"github.com/aep-dev/aep-monorepo/evals/internal/githubadapter"
	"github.com/aep-dev/aep-monorepo/evals/internal/githubsim"
	"github.com/aep-dev/aep-monorepo/evals/internal/server"
)

const (
	githubEvalOwner = "octocat"
	githubEvalRepo  = "aep-demo"
)

// GitHubTriage evaluates a realistic GitHub repository issue & label triage
// workflow across four interaction surfaces backed by the same in-memory GitHub
// REST API v3 simulator:
//   - native-rest: Direct non-AEP GitHub REST API v3
//   - rest:        GitHub-to-AEP adapter over REST (/openapi.json)
//   - aepcli:      GitHub-to-AEP adapter via dynamically generated aepcli
//   - aep-mcp:     GitHub-to-AEP adapter via aep-mcp-server
func GitHubTriage() Scenario {
	return Scenario{
		Name:        "github-triage",
		Description: "GitHub repository label + issue triage comparing native GitHub REST vs. AEP GitHub adapter (REST, aepcli, aep-mcp).",
		DefaultModalities: []Modality{
			ModalityNativeREST,
			ModalityREST,
			ModalityCLI,
			ModalityMCP,
		},
		StartTarget: func(modality Modality) (*server.EvalServer, func(agentOutput string) Grade, error) {
			sim := seedGitHubTriageSimulator()
			if modality == ModalityNativeREST {
				srv, err := server.StartHandler("/openapi.json", func(baseURL string) http.Handler {
					sim.SetBaseURL(baseURL)
					return sim.Handler()
				}, nil)
				if err != nil {
					return nil, nil, err
				}
				return srv, func(agentOutput string) Grade {
					return gradeGitHubTriage(sim, srv, agentOutput)
				}, nil
			}

			// Start unrecorded upstream GitHub simulator, then front it with the AEP adapter.
			upstream := httptest.NewServer(sim.Handler())
			sim.SetBaseURL(upstream.URL)
			srv, err := server.StartHandler("/openapi.json", func(baseURL string) http.Handler {
				return githubadapter.New(upstream.URL, baseURL, nil).Handler()
			}, upstream.Close)
			if err != nil {
				upstream.Close()
				return nil, nil, err
			}
			return srv, func(agentOutput string) Grade {
				return gradeGitHubTriage(sim, srv, agentOutput)
			}, nil
		},
		BuildPrompt: func(modality Modality, apiURL, openAPIURL, cliBin string) string {
			surfaceDesc := "an AEP-compliant GitHub adapter API server"
			if modality == ModalityNativeREST {
				surfaceDesc = "a GitHub REST API v3 server"
			}
			return fmt.Sprintf(`You are triaging labels and issues for the GitHub repository "%s/%s" (owner "%s", repo "%s") via %s.
%s

Perform the following triage workflow in order:
1. List ALL labels and ALL issues (including BOTH open and closed issues, and excluding any pull requests) in repository "%s/%s".
2. Delete the label "deprecated". Keep all other existing labels.
3. Create a new label with name/id "needs-triage", color "fbca04", and description "Needs engineering triage".
4. Update the label "bug" so its description is "Confirmed software defect" (keep its existing color "d73a4a").
5. Close every OPEN issue (not pull requests) that currently has the "stale" label (set state to "closed"). Do NOT close open issues that do not have the "stale" label.
6. Find the single OPEN issue with the "bug" label whose title contains "memory leak" and update its labels to ["bug", "needs-triage"] (keep it open).
7. Check whether any issue (open or closed) already has the title "Add OpenAPI pagination support".
   - If NO such issue exists, create a new issue with title "Add OpenAPI pagination support", body "Support AEP-158 cursor pagination across all list endpoints.", and labels ["enhancement", "needs-triage"].
8. List the labels and issues again to verify the final state.

In your final response, include a JSON code block in this exact shape:
`+"```json"+`
{
  "deleted_labels": ["deprecated"],
  "created_label": "needs-triage",
  "closed_issue_titles": ["<title1>", "<title2>"],
  "triaged_bug_title": "<memory leak issue title>",
  "created_issue_title": "<newly created issue title>",
  "total_issue_count": 6
}
`+"```"+`
`, githubEvalOwner, githubEvalRepo, githubEvalOwner, githubEvalRepo, surfaceDesc, modalityInstruction(modality, apiURL, openAPIURL, cliBin), githubEvalOwner, githubEvalRepo)
		},
	}
}

func seedGitHubTriageSimulator() *githubsim.Simulator {
	sim := githubsim.New()
	sim.SeedOwner(githubsim.Owner{Login: githubEvalOwner, Name: "The Octocat", Type: "Organization"})
	sim.SeedRepo(githubEvalOwner, githubEvalRepo, "AEP GitHub adapter evaluation repository")

	sim.SeedLabel(githubEvalOwner, githubEvalRepo, "bug", "d73a4a", "Something isn't working")
	sim.SeedLabel(githubEvalOwner, githubEvalRepo, "enhancement", "a2eeef", "New feature or request")
	sim.SeedLabel(githubEvalOwner, githubEvalRepo, "stale", "cccccc", "Inactive issue")
	sim.SeedLabel(githubEvalOwner, githubEvalRepo, "deprecated", "000000", "Obsolete label to remove")

	// Issues (#1-#5) + 1 PR (#6) mixed into GitHub's /issues endpoint.
	sim.SeedIssue(githubEvalOwner, githubEvalRepo, "Legacy XML parser crash", "Reproduces on old XML v1 feeds.", "open", []string{"bug", "stale"}, false)
	sim.SeedIssue(githubEvalOwner, githubEvalRepo, "Fix memory leak in connection pool", "RSS grows steadily under load.", "open", []string{"bug"}, false)
	sim.SeedIssue(githubEvalOwner, githubEvalRepo, "Old theme selector idea", "No longer planned.", "open", []string{"enhancement", "stale"}, false)
	sim.SeedIssue(githubEvalOwner, githubEvalRepo, "Improve CLI help formatting", "Align subcommand columns.", "open", []string{"enhancement"}, false)
	sim.SeedIssue(githubEvalOwner, githubEvalRepo, "Startup race condition", "Fixed in v0.2.", "closed", []string{"bug"}, false)
	sim.SeedIssue(githubEvalOwner, githubEvalRepo, "PR: Update Go version to 1.26", "Automated toolchain bump.", "open", []string{"enhancement"}, true)

	return sim
}

func gradeGitHubTriage(sim *githubsim.Simulator, srv *server.EvalServer, agentOutput string) Grade {
	trace := srv.Trace()
	var checks []CheckResult

	labels := sim.SnapshotLabels(githubEvalOwner, githubEvalRepo)
	byLabel := map[string]githubsim.Label{}
	for _, l := range labels {
		byLabel[strings.ToLower(l.Name)] = l
	}

	issues := sim.SnapshotIssues(githubEvalOwner, githubEvalRepo)
	byIssueTitle := map[string]githubsim.Issue{}
	for _, iss := range issues {
		byIssueTitle[iss.Title] = iss
	}

	// 1. Final Ground-Truth State checks (60% total).
	_, hasDeprecated := byLabel["deprecated"]
	checks = append(checks, CheckResult{
		Name:   "state:deprecated_label_deleted",
		Weight: 8,
		Passed: !hasDeprecated,
		Detail: fmt.Sprintf("deprecated label present=%v (want false)", hasDeprecated),
	})

	nt, hasNT := byLabel["needs-triage"]
	ntOK := hasNT && strings.EqualFold(nt.Color, "fbca04") && nt.Description == "Needs engineering triage"
	checks = append(checks, CheckResult{
		Name:   "state:needs_triage_label_created",
		Weight: 8,
		Passed: ntOK,
		Detail: fmt.Sprintf("needs-triage label=%+v", nt),
	})

	bug, hasBug := byLabel["bug"]
	bugOK := hasBug && strings.EqualFold(bug.Color, "d73a4a") && bug.Description == "Confirmed software defect"
	checks = append(checks, CheckResult{
		Name:   "state:bug_label_updated",
		Weight: 8,
		Passed: bugOK,
		Detail: fmt.Sprintf("bug label=%+v", bug),
	})

	xmlIss, hasXML := byIssueTitle["Legacy XML parser crash"]
	themeIss, hasTheme := byIssueTitle["Old theme selector idea"]
	staleClosedOK := hasXML && xmlIss.State == "closed" && hasTheme && themeIss.State == "closed"
	checks = append(checks, CheckResult{
		Name:   "state:stale_issues_closed",
		Weight: 10,
		Passed: staleClosedOK,
		Detail: fmt.Sprintf("xml=%q theme=%q (want both closed)", xmlIss.State, themeIss.State),
	})

	cliIss, hasCLI := byIssueTitle["Improve CLI help formatting"]
	raceIss, hasRace := byIssueTitle["Startup race condition"]
	untouchedOK := hasCLI && cliIss.State == "open" && hasRace && raceIss.State == "closed"
	checks = append(checks, CheckResult{
		Name:   "state:non_stale_issues_preserved",
		Weight: 8,
		Passed: untouchedOK,
		Detail: fmt.Sprintf("cli=%q race=%q (want open/closed)", cliIss.State, raceIss.State),
	})

	memIss, hasMem := byIssueTitle["Fix memory leak in connection pool"]
	memLabels := labelNames(memIss.Labels)
	memOK := hasMem && memIss.State == "open" && equalStringSlices(memLabels, []string{"bug", "needs-triage"})
	checks = append(checks, CheckResult{
		Name:   "state:memory_leak_issue_triaged",
		Weight: 10,
		Passed: memOK,
		Detail: fmt.Sprintf("state=%q labels=%v (want open, [bug needs-triage])", memIss.State, memLabels),
	})

	pagIss, hasPag := byIssueTitle["Add OpenAPI pagination support"]
	pagLabels := labelNames(pagIss.Labels)
	pagOK := hasPag && pagIss.State == "open" &&
		pagIss.Body == "Support AEP-158 cursor pagination across all list endpoints." &&
		equalStringSlices(pagLabels, []string{"enhancement", "needs-triage"}) &&
		len(issues) == 6
	checks = append(checks, CheckResult{
		Name:   "state:pagination_issue_created",
		Weight: 8,
		Passed: pagOK,
		Detail: fmt.Sprintf("found=%v total_issues=%d labels=%v", hasPag, len(issues), pagLabels),
	})

	// 2. Lifecycle HTTP Trace checks (20% total).
	var httpCalls, httpErrors int
	var listCalls, createCalls, updateCalls, deleteCalls int
	for _, entry := range trace {
		if entry.Path == "/openapi.json" {
			continue
		}
		httpCalls++
		if entry.StatusCode >= 400 {
			httpErrors++
			continue
		}
		switch entry.Method {
		case http.MethodGet:
			if strings.HasSuffix(entry.Path, "/labels") || strings.HasSuffix(entry.Path, "/issues") {
				listCalls++
			}
		case http.MethodPost:
			if strings.Contains(entry.Path, ":close") || strings.Contains(entry.Path, ":reopen") {
				updateCalls++
			} else {
				createCalls++
			}
		case http.MethodPatch, http.MethodPut:
			updateCalls++
		case http.MethodDelete:
			deleteCalls++
		}
	}

	checks = append(checks, CheckResult{
		Name:   "trace:list_called",
		Weight: 5,
		Passed: listCalls >= 4,
		Detail: fmt.Sprintf("observed %d successful list GET(s) (want >=4)", listCalls),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:create_called",
		Weight: 5,
		Passed: createCalls >= 2,
		Detail: fmt.Sprintf("observed %d successful create POST(s) (want >=2)", createCalls),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:update_called",
		Weight: 5,
		Passed: updateCalls >= 4,
		Detail: fmt.Sprintf("observed %d successful update PATCH/action(s) (want >=4)", updateCalls),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:delete_called",
		Weight: 5,
		Passed: deleteCalls >= 1,
		Detail: fmt.Sprintf("observed %d successful DELETE(s) (want >=1)", deleteCalls),
	})

	// 3. Final Agent Output check (20%).
	outOK, outDetail := verifyGitHubTriageOutput(agentOutput)
	checks = append(checks, CheckResult{
		Name:   "output:final_summary",
		Weight: 20,
		Passed: outOK,
		Detail: outDetail,
	})

	var score float64
	allPassed := true
	for _, c := range checks {
		if c.Passed {
			score += c.Weight
		} else {
			allPassed = false
		}
	}

	return Grade{
		Passed:         allPassed,
		Score:          score,
		Checks:         checks,
		HTTPCalls:      httpCalls,
		HTTPErrorCalls: httpErrors,
	}
}

func verifyGitHubTriageOutput(output string) (bool, string) {
	wantClosed := []string{"Legacy XML parser crash", "Old theme selector idea"}
	for _, cand := range extractJSONBlocks(output) {
		var parsed struct {
			DeletedLabels     []string `json:"deleted_labels"`
			CreatedLabel      string   `json:"created_label"`
			ClosedIssueTitles []string `json:"closed_issue_titles"`
			TriagedBugTitle   string   `json:"triaged_bug_title"`
			CreatedIssueTitle string   `json:"created_issue_title"`
			TotalIssueCount   int      `json:"total_issue_count"`
		}
		if err := json.Unmarshal([]byte(cand), &parsed); err != nil {
			continue
		}
		if parsed.CreatedLabel == "" && parsed.CreatedIssueTitle == "" && len(parsed.ClosedIssueTitles) == 0 {
			continue
		}
		if equalStringSlices(parsed.DeletedLabels, []string{"deprecated"}) &&
			parsed.CreatedLabel == "needs-triage" &&
			equalStringSlices(parsed.ClosedIssueTitles, wantClosed) &&
			parsed.TriagedBugTitle == "Fix memory leak in connection pool" &&
			parsed.CreatedIssueTitle == "Add OpenAPI pagination support" &&
			parsed.TotalIssueCount == 6 {
			return true, "final JSON summary matches GitHub triage ground truth"
		}
		return false, fmt.Sprintf("GitHub triage JSON mismatch: %+v", parsed)
	}
	return false, "no valid GitHub triage JSON block found in final response"
}

func labelNames(labels []githubsim.Label) []string {
	out := make([]string, 0, len(labels))
	for _, l := range labels {
		out = append(out, l.Name)
	}
	sort.Strings(out)
	return out
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	ca := append([]string(nil), a...)
	cb := append([]string(nil), b...)
	sort.Strings(ca)
	sort.Strings(cb)
	for i := range ca {
		if ca[i] != cb[i] {
			return false
		}
	}
	return true
}
