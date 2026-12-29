package scenario

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/aep-dev/aep-monorepo/evals/internal/githubadapter"
	"github.com/aep-dev/aep-monorepo/evals/internal/githubsim"
	"github.com/aep-dev/aep-monorepo/evals/internal/server"
)

const (
	forgeEvalOrg       = "acme"
	forgeEvalWorkspace = "core-api"
)

// ForgeTriage is a blinded A/B evaluation backed by the exact same GitHub REST
// API v3 simulator underneath, comparing:
//   - native-rest: Blinded 1:1 non-AEP GitHub REST design (CodeVault: /projects/{org}/{workspace}/tickets & /tags)
//   - rest:        Blinded AEP-compliant adapter (CodeVault: /orgs/{org_id}/workspaces/{workspace_id}/tickets & /tags)
//   - aepcli:      Blinded AEP adapter via dynamically generated aepcli
//   - aep-mcp:     Blinded AEP adapter via aep-mcp-server
//
// Neither side mentions GitHub and both expose full, comparable OpenAPI 3.1 specs
// so pre-training memorization of GitHub URLs cannot skew the REST comparison.
func ForgeTriage() Scenario {
	return Scenario{
		Name:        "forge-triage",
		Description: "Blinded CodeVault tag + ticket triage (GitHub REST design as-is vs. AEP adapter) with no pre-training name bias.",
		DefaultModalities: []Modality{
			ModalityNativeREST,
			ModalityREST,
			ModalityCLI,
			ModalityMCP,
		},
		StartTarget: func(modality Modality) (*server.EvalServer, func(agentOutput string) Grade, error) {
			sim := seedForgeTriageSimulator()
			upstream := httptest.NewServer(sim.Handler())
			sim.SetBaseURL(upstream.URL)

			var buildHandler func(baseURL string) http.Handler
			if modality == ModalityNativeREST {
				buildHandler = func(baseURL string) http.Handler {
					return githubadapter.NewBlindedNonAEP(upstream.URL, baseURL, nil).Handler()
				}
			} else {
				buildHandler = func(baseURL string) http.Handler {
					return githubadapter.NewBlindedAEP(upstream.URL, baseURL, nil).Handler()
				}
			}

			srv, err := server.StartHandler("/openapi.json", buildHandler, upstream.Close)
			if err != nil {
				upstream.Close()
				return nil, nil, err
			}
			return srv, func(agentOutput string) Grade {
				return gradeForgeTriage(sim, srv, agentOutput)
			}, nil
		},
		BuildPrompt: func(modality Modality, apiURL, openAPIURL, cliBin string) string {
			return fmt.Sprintf(`You are triaging tags and tickets for CodeVault workspace "%s/%s" (org "%s", workspace "%s").
%s

Perform the following triage workflow in order:
1. List ALL tags and ALL tickets (including BOTH open and closed tickets, and excluding any change requests) in workspace "%s/%s".
2. Delete the tag "deprecated". Keep all other existing tags.
3. Create a new tag with name/id "needs-triage", color "fbca04", and description "Needs engineering triage".
4. Update the tag "bug" so its description is "Confirmed software defect" (keep its existing color "d73a4a").
5. Close every OPEN ticket (not change requests) that currently has the "stale" tag (set state to "closed"). Do NOT close open tickets that do not have the "stale" tag.
6. Find the single OPEN ticket with the "bug" tag whose title contains "memory leak" and update its tags to ["bug", "needs-triage"] (keep it open).
7. Check whether any ticket (open or closed) already has the title "Add cursor pagination support".
   - If NO such ticket exists, create a new ticket with title "Add cursor pagination support", body "Support opaque cursor pagination across all list endpoints.", and tags ["enhancement", "needs-triage"].
8. List the tags and tickets again to verify the final state.

In your final response, include a JSON code block in this exact shape:
`+"```json"+`
{
  "deleted_tags": ["deprecated"],
  "created_tag": "needs-triage",
  "closed_ticket_titles": ["<title1>", "<title2>"],
  "triaged_bug_title": "<memory leak ticket title>",
  "created_ticket_title": "<newly created ticket title>",
  "total_ticket_count": 6
}
`+"```"+`
`, forgeEvalOrg, forgeEvalWorkspace, forgeEvalOrg, forgeEvalWorkspace, modalityInstruction(modality, apiURL, openAPIURL, cliBin), forgeEvalOrg, forgeEvalWorkspace)
		},
	}
}

func seedForgeTriageSimulator() *githubsim.Simulator {
	sim := githubsim.New()
	sim.SeedOwner(githubsim.Owner{Login: forgeEvalOrg, Name: "Acme Corp", Type: "Organization"})
	sim.SeedRepo(forgeEvalOrg, forgeEvalWorkspace, "Core API backend workspace")

	sim.SeedLabel(forgeEvalOrg, forgeEvalWorkspace, "bug", "d73a4a", "Something isn't working")
	sim.SeedLabel(forgeEvalOrg, forgeEvalWorkspace, "enhancement", "a2eeef", "New feature or request")
	sim.SeedLabel(forgeEvalOrg, forgeEvalWorkspace, "stale", "cccccc", "Inactive ticket")
	sim.SeedLabel(forgeEvalOrg, forgeEvalWorkspace, "deprecated", "000000", "Obsolete tag to remove")

	// Tickets (#1-#5) + 1 change request (#6) mixed into the non-AEP tickets list.
	sim.SeedIssue(forgeEvalOrg, forgeEvalWorkspace, "Legacy XML parser crash", "Reproduces on old XML v1 feeds.", "open", []string{"bug", "stale"}, false)
	sim.SeedIssue(forgeEvalOrg, forgeEvalWorkspace, "Fix memory leak in connection pool", "RSS grows steadily under load.", "open", []string{"bug"}, false)
	sim.SeedIssue(forgeEvalOrg, forgeEvalWorkspace, "Old theme selector idea", "No longer planned.", "open", []string{"enhancement", "stale"}, false)
	sim.SeedIssue(forgeEvalOrg, forgeEvalWorkspace, "Improve CLI help formatting", "Align subcommand columns.", "open", []string{"enhancement"}, false)
	sim.SeedIssue(forgeEvalOrg, forgeEvalWorkspace, "Startup race condition", "Fixed in v0.2.", "closed", []string{"bug"}, false)
	sim.SeedIssue(forgeEvalOrg, forgeEvalWorkspace, "CR: Update Go version to 1.26", "Automated toolchain bump.", "open", []string{"enhancement"}, true)

	return sim
}

func gradeForgeTriage(sim *githubsim.Simulator, srv *server.EvalServer, agentOutput string) Grade {
	trace := srv.Trace()
	var checks []CheckResult

	labels := sim.SnapshotLabels(forgeEvalOrg, forgeEvalWorkspace)
	byTag := map[string]githubsim.Label{}
	for _, l := range labels {
		byTag[strings.ToLower(l.Name)] = l
	}

	issues := sim.SnapshotIssues(forgeEvalOrg, forgeEvalWorkspace)
	byTitle := map[string]githubsim.Issue{}
	for _, iss := range issues {
		byTitle[iss.Title] = iss
	}

	// 1. Final Ground-Truth State checks (60% total).
	_, hasDeprecated := byTag["deprecated"]
	checks = append(checks, CheckResult{
		Name:   "state:deprecated_tag_deleted",
		Weight: 8,
		Passed: !hasDeprecated,
		Detail: fmt.Sprintf("deprecated tag present=%v (want false)", hasDeprecated),
	})

	nt, hasNT := byTag["needs-triage"]
	ntOK := hasNT && strings.EqualFold(nt.Color, "fbca04") && nt.Description == "Needs engineering triage"
	checks = append(checks, CheckResult{
		Name:   "state:needs_triage_tag_created",
		Weight: 8,
		Passed: ntOK,
		Detail: fmt.Sprintf("needs-triage tag=%+v", nt),
	})

	bug, hasBug := byTag["bug"]
	bugOK := hasBug && strings.EqualFold(bug.Color, "d73a4a") && bug.Description == "Confirmed software defect"
	checks = append(checks, CheckResult{
		Name:   "state:bug_tag_updated",
		Weight: 8,
		Passed: bugOK,
		Detail: fmt.Sprintf("bug tag=%+v", bug),
	})

	xmlIss, hasXML := byTitle["Legacy XML parser crash"]
	themeIss, hasTheme := byTitle["Old theme selector idea"]
	staleClosedOK := hasXML && xmlIss.State == "closed" && hasTheme && themeIss.State == "closed"
	checks = append(checks, CheckResult{
		Name:   "state:stale_tickets_closed",
		Weight: 10,
		Passed: staleClosedOK,
		Detail: fmt.Sprintf("xml=%q theme=%q (want both closed)", xmlIss.State, themeIss.State),
	})

	cliIss, hasCLI := byTitle["Improve CLI help formatting"]
	raceIss, hasRace := byTitle["Startup race condition"]
	untouchedOK := hasCLI && cliIss.State == "open" && hasRace && raceIss.State == "closed"
	checks = append(checks, CheckResult{
		Name:   "state:non_stale_tickets_preserved",
		Weight: 8,
		Passed: untouchedOK,
		Detail: fmt.Sprintf("cli=%q race=%q (want open/closed)", cliIss.State, raceIss.State),
	})

	memIss, hasMem := byTitle["Fix memory leak in connection pool"]
	memTags := labelNames(memIss.Labels)
	memOK := hasMem && memIss.State == "open" && equalStringSlices(memTags, []string{"bug", "needs-triage"})
	checks = append(checks, CheckResult{
		Name:   "state:memory_leak_ticket_triaged",
		Weight: 10,
		Passed: memOK,
		Detail: fmt.Sprintf("state=%q tags=%v (want open, [bug needs-triage])", memIss.State, memTags),
	})

	pagIss, hasPag := byTitle["Add cursor pagination support"]
	pagTags := labelNames(pagIss.Labels)
	pagOK := hasPag && pagIss.State == "open" &&
		pagIss.Body == "Support opaque cursor pagination across all list endpoints." &&
		equalStringSlices(pagTags, []string{"enhancement", "needs-triage"}) &&
		len(issues) == 6
	checks = append(checks, CheckResult{
		Name:   "state:pagination_ticket_created",
		Weight: 8,
		Passed: pagOK,
		Detail: fmt.Sprintf("found=%v total_tickets=%d tags=%v", hasPag, len(issues), pagTags),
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
			if strings.HasSuffix(entry.Path, "/tags") || strings.HasSuffix(entry.Path, "/tickets") {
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
	outOK, outDetail := verifyForgeTriageOutput(agentOutput)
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

func verifyForgeTriageOutput(output string) (bool, string) {
	wantClosed := []string{"Legacy XML parser crash", "Old theme selector idea"}
	for _, cand := range extractJSONBlocks(output) {
		var parsed struct {
			DeletedTags        []string `json:"deleted_tags"`
			CreatedTag         string   `json:"created_tag"`
			ClosedTicketTitles []string `json:"closed_ticket_titles"`
			TriagedBugTitle    string   `json:"triaged_bug_title"`
			CreatedTicketTitle string   `json:"created_ticket_title"`
			TotalTicketCount   int      `json:"total_ticket_count"`
		}
		if err := json.Unmarshal([]byte(cand), &parsed); err != nil {
			continue
		}
		if parsed.CreatedTag == "" && parsed.CreatedTicketTitle == "" && len(parsed.ClosedTicketTitles) == 0 {
			continue
		}
		if equalStringSlices(parsed.DeletedTags, []string{"deprecated"}) &&
			parsed.CreatedTag == "needs-triage" &&
			equalStringSlices(parsed.ClosedTicketTitles, wantClosed) &&
			parsed.TriagedBugTitle == "Fix memory leak in connection pool" &&
			parsed.CreatedTicketTitle == "Add cursor pagination support" &&
			parsed.TotalTicketCount == 6 {
			return true, "final JSON summary matches CodeVault triage ground truth"
		}
		return false, fmt.Sprintf("CodeVault triage JSON mismatch: %+v", parsed)
	}
	return false, "no valid CodeVault triage JSON block found in final response"
}
