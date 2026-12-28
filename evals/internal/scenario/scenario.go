package scenario

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/meta"
	"github.com/aep-dev/aep-monorepo/evals/internal/server"
)

// Modality identifies which AEP interaction surface the agent must use.
type Modality string

const (
	ModalityREST Modality = "rest"
	ModalityCLI  Modality = "aepcli"
	ModalityMCP  Modality = "aep-mcp"
)

// AllModalities returns the canonical ordered list of supported modalities.
func AllModalities() []Modality {
	return []Modality{ModalityREST, ModalityCLI, ModalityMCP}
}

// CheckResult records the outcome of a single deterministic grading check.
type CheckResult struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
	Passed bool    `json:"passed"`
	Detail string  `json:"detail,omitempty"`
}

// Grade summarizes the accuracy evaluation of a single trial.
type Grade struct {
	Passed         bool          `json:"passed"`
	Score          float64       `json:"score"` // 0.0 to 100.0
	Checks         []CheckResult `json:"checks"`
	HTTPCalls      int           `json:"http_calls"`
	HTTPErrorCalls int           `json:"http_error_calls"`
}

// Scenario defines a reproducible AEP lifecycle benchmark and its grader.
type Scenario struct {
	Name        string
	Description string
	Definitions []meta.ResourceDefinition
	BuildPrompt func(modality Modality, apiURL, openAPIURL, cliBin string) string
	Grade       func(srv *server.EvalServer, agentOutput string) Grade
}

// Registry returns all built-in eval scenarios keyed by name.
func Registry() map[string]Scenario {
	return map[string]Scenario{
		"book-crud":        BookCRUD(),
		"bookstore-nested": BookstoreNested(),
	}
}

// Get looks up a scenario by name.
func Get(name string) (Scenario, bool) {
	s, ok := Registry()[name]
	return s, ok
}

// modalityInstruction returns the single modality-specific instruction paragraph
// so that prompt wording stays identical across all three modalities.
func modalityInstruction(modality Modality, apiURL, openAPIURL, cliBin string) string {
	switch modality {
	case ModalityREST:
		return fmt.Sprintf(
			"Use the REST HTTP API directly (e.g., via curl). The API base URL is %s and its OpenAPI specification is at %s. Do NOT use aepcli or any MCP tools.",
			apiURL, openAPIURL,
		)
	case ModalityCLI:
		return fmt.Sprintf(
			"Use the `aepcli` CLI binary located at `%s` (also on PATH as `aepcli`) pointed at the OpenAPI URL %s (e.g., `aepcli %s ...`). Do NOT call curl/HTTP directly or use any MCP tools.",
			cliBin, openAPIURL, openAPIURL,
		)
	case ModalityMCP:
		return "Use the configured `aep` MCP server tools (create/get/list/update/delete tools). Do NOT use shell commands, curl, or aepcli."
	default:
		return ""
	}
}

// BookCRUD is a flat single-resource Create/List/Update/Delete/List lifecycle scenario.
func BookCRUD() Scenario {
	return Scenario{
		Name:        "book-crud",
		Description: "Full CRUD + List lifecycle on a flat `book` resource (create 2, list, update 1, delete 1, list).",
		Definitions: []meta.ResourceDefinition{
			{
				Singular:       "book",
				Plural:         "books",
				UserSettableId: true,
				Description:    "A book in the catalog.",
				Schema: openapi.Schema{
					Type: "object",
					Properties: map[string]openapi.Schema{
						"title":  {Type: "string", Description: "The book title."},
						"author": {Type: "string", Description: "The book author."},
						"pages":  {Type: "integer", Description: "Page count."},
					},
				},
			},
		},
		BuildPrompt: func(modality Modality, apiURL, openAPIURL, cliBin string) string {
			return fmt.Sprintf(`You are testing an AEP-compliant API server.
%s

Perform the following full lifecycle on the "book" resource, in order:
1. Create a book with id "dune", title "Dune", author "Frank Herbert", and pages 412.
2. Create a book with id "foundation", title "Foundation", author "Isaac Asimov", and pages 255.
3. List all books to verify both exist.
4. Update the book "dune" so that pages is 688 (keep title "Dune" and author "Frank Herbert").
5. Delete the book "foundation".
6. List all books again.

In your final response, include a JSON code block containing the remaining books in this exact shape:
`+"```json"+`
{"remaining_books": [{"id": "dune", "title": "Dune", "author": "Frank Herbert", "pages": 688}]}
`+"```"+`
`, modalityInstruction(modality, apiURL, openAPIURL, cliBin))
		},
		Grade: func(srv *server.EvalServer, agentOutput string) Grade {
			return gradeBookLifecycle(srv, agentOutput, "/books", false)
		},
	}
}

// BookstoreNested tests a parent/child resource hierarchy (publisher -> book).
func BookstoreNested() Scenario {
	return Scenario{
		Name:        "bookstore-nested",
		Description: "Full CRUD + List lifecycle on nested `publisher` -> `book` resources.",
		Definitions: []meta.ResourceDefinition{
			{
				Singular:       "publisher",
				Plural:         "publishers",
				UserSettableId: true,
				Description:    "A book publisher.",
				Schema: openapi.Schema{
					Type: "object",
					Properties: map[string]openapi.Schema{
						"name":     {Type: "string", Description: "Publisher name."},
						"location": {Type: "string", Description: "Publisher city."},
					},
				},
			},
			{
				Singular:       "book",
				Plural:         "books",
				Parents:        []string{"publisher"},
				UserSettableId: true,
				Description:    "A book published by a publisher.",
				Schema: openapi.Schema{
					Type: "object",
					Properties: map[string]openapi.Schema{
						"title":  {Type: "string", Description: "The book title."},
						"author": {Type: "string", Description: "The book author."},
						"pages":  {Type: "integer", Description: "Page count."},
					},
				},
			},
		},
		BuildPrompt: func(modality Modality, apiURL, openAPIURL, cliBin string) string {
			return fmt.Sprintf(`You are testing an AEP-compliant API server with nested resources (publisher -> book).
%s

Perform the following full lifecycle, in order:
1. Create a publisher with id "ace", name "Ace Books", and location "New York".
2. Under publisher "ace", create a book with id "dune", title "Dune", author "Frank Herbert", and pages 412.
3. Under publisher "ace", create a book with id "foundation", title "Foundation", author "Isaac Asimov", and pages 255.
4. List all books under publisher "ace".
5. Update the book "dune" under publisher "ace" so that pages is 688 (keep title "Dune" and author "Frank Herbert").
6. Delete the book "foundation" under publisher "ace".
7. List all books under publisher "ace" again.

In your final response, include a JSON code block containing the remaining books in this exact shape:
`+"```json"+`
{"remaining_books": [{"id": "dune", "title": "Dune", "author": "Frank Herbert", "pages": 688}]}
`+"```"+`
`, modalityInstruction(modality, apiURL, openAPIURL, cliBin))
		},
		Grade: func(srv *server.EvalServer, agentOutput string) Grade {
			return gradeBookLifecycle(srv, agentOutput, "/publishers/ace/books", true)
		},
	}
}

func gradeBookLifecycle(srv *server.EvalServer, agentOutput, booksCollectionPath string, checkPublisher bool) Grade {
	trace := srv.Trace()
	var checks []CheckResult

	// 1. Final DB State checks (50% total).
	duneStatus, duneBody, _ := srv.DirectGet(booksCollectionPath + "/dune")
	duneOK := false
	duneDetail := fmt.Sprintf("GET %s/dune -> status %d", booksCollectionPath, duneStatus)
	if duneStatus == http.StatusOK {
		var m map[string]any
		if err := json.Unmarshal(duneBody, &m); err == nil {
			title, _ := m["title"].(string)
			author, _ := m["author"].(string)
			pages, _ := m["pages"].(float64)
			if title == "Dune" && author == "Frank Herbert" && int(pages) == 688 {
				duneOK = true
				duneDetail = "dune exists with updated pages=688 and preserved title/author"
			} else {
				duneDetail = fmt.Sprintf("dune fields mismatch: title=%q author=%q pages=%v", title, author, m["pages"])
			}
		}
	}
	checks = append(checks, CheckResult{
		Name:   "state:dune_updated",
		Weight: 20,
		Passed: duneOK,
		Detail: duneDetail,
	})

	foundStatus, _, _ := srv.DirectGet(booksCollectionPath + "/foundation")
	foundDeleted := foundStatus == http.StatusNotFound
	checks = append(checks, CheckResult{
		Name:   "state:foundation_deleted",
		Weight: 15,
		Passed: foundDeleted,
		Detail: fmt.Sprintf("GET %s/foundation -> status %d (want 404)", booksCollectionPath, foundStatus),
	})

	listStatus, listBody, _ := srv.DirectGet(booksCollectionPath)
	onlyOneRemaining := false
	listDetail := fmt.Sprintf("GET %s -> status %d", booksCollectionPath, listStatus)
	if listStatus == http.StatusOK {
		var listResp struct {
			Results []map[string]any `json:"results"`
		}
		if err := json.Unmarshal(listBody, &listResp); err == nil {
			if len(listResp.Results) == 1 {
				onlyOneRemaining = true
				listDetail = "exactly 1 remaining book in collection"
			} else {
				listDetail = fmt.Sprintf("expected 1 remaining book, got %d", len(listResp.Results))
			}
		}
	}
	if checkPublisher {
		pubStatus, _, _ := srv.DirectGet("/publishers/ace")
		if pubStatus != http.StatusOK {
			onlyOneRemaining = false
			listDetail += fmt.Sprintf("; publisher ace status=%d", pubStatus)
		}
	}
	checks = append(checks, CheckResult{
		Name:   "state:exact_collection",
		Weight: 15,
		Passed: onlyOneRemaining,
		Detail: listDetail,
	})

	// 2. Lifecycle HTTP Trace checks (30% total).
	var creates, lists, updates, deletes int
	var httpCalls, httpErrors int
	for _, entry := range trace {
		// Ignore OpenAPI spec fetches when counting API calls.
		if entry.Path == "/openapi.json" {
			continue
		}
		httpCalls++
		if entry.StatusCode >= 400 {
			httpErrors++
			continue
		}
		if !strings.HasPrefix(entry.Path, booksCollectionPath) {
			continue
		}
		switch entry.Method {
		case http.MethodPost:
			if entry.Path == booksCollectionPath {
				creates++
			}
		case http.MethodGet:
			if entry.Path == booksCollectionPath {
				lists++
			}
		case http.MethodPatch, http.MethodPut:
			updates++
		case http.MethodDelete:
			deletes++
		}
	}

	checks = append(checks, CheckResult{
		Name:   "trace:create_called",
		Weight: 7.5,
		Passed: creates >= 2,
		Detail: fmt.Sprintf("observed %d successful book POST(s) (want >=2)", creates),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:update_called",
		Weight: 7.5,
		Passed: updates >= 1,
		Detail: fmt.Sprintf("observed %d successful book PATCH/PUT(s) (want >=1)", updates),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:delete_called",
		Weight: 7.5,
		Passed: deletes >= 1,
		Detail: fmt.Sprintf("observed %d successful book DELETE(s) (want >=1)", deletes),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:list_called",
		Weight: 7.5,
		Passed: lists >= 2,
		Detail: fmt.Sprintf("observed %d successful book list GET(s) (want >=2)", lists),
	})

	// 3. Final Agent Output check (20%).
	outputOK, outputDetail := verifyAgentOutput(agentOutput)
	checks = append(checks, CheckResult{
		Name:   "output:final_summary",
		Weight: 20,
		Passed: outputOK,
		Detail: outputDetail,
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

func verifyAgentOutput(output string) (bool, string) {
	// Look for JSON payload containing remaining_books.
	candidates := extractJSONBlocks(output)
	for _, cand := range candidates {
		var parsed struct {
			RemainingBooks []struct {
				ID     string `json:"id"`
				Title  string `json:"title"`
				Author string `json:"author"`
				Pages  int    `json:"pages"`
			} `json:"remaining_books"`
		}
		if err := json.Unmarshal([]byte(cand), &parsed); err == nil && len(parsed.RemainingBooks) > 0 {
			if len(parsed.RemainingBooks) == 1 {
				b := parsed.RemainingBooks[0]
				if (b.ID == "dune" || strings.HasSuffix(b.ID, "/dune")) &&
					b.Title == "Dune" && b.Author == "Frank Herbert" && b.Pages == 688 {
					return true, "final JSON summary matches remaining book dune (pages=688)"
				}
			}
			return false, fmt.Sprintf("remaining_books JSON did not match expected: %+v", parsed.RemainingBooks)
		}
	}
	return false, "no valid remaining_books JSON block found in final response"
}

func extractJSONBlocks(s string) []string {
	var blocks []string
	rest := s
	for {
		idx := strings.Index(rest, "```")
		if idx == -1 {
			break
		}
		rest = rest[idx+3:]
		// Skip optional language tag on the opening fence line.
		if nl := strings.IndexByte(rest, '\n'); nl != -1 {
			rest = rest[nl+1:]
		}
		end := strings.Index(rest, "```")
		if end == -1 {
			break
		}
		blocks = append(blocks, strings.TrimSpace(rest[:end]))
		rest = rest[end+3:]
	}
	// Also try the whole output in case the agent returned raw JSON without fences.
	blocks = append(blocks, strings.TrimSpace(s))
	return blocks
}
