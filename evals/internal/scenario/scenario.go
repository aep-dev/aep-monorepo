package scenario

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/meta"
	"github.com/aep-dev/aep-monorepo/evals/internal/server"
)

// Modality identifies which AEP interaction surface the agent must use.
type Modality string

const (
	ModalityNativeREST Modality = "native-rest"
	ModalityREST       Modality = "rest"
	ModalityCLI        Modality = "aepcli"
	ModalityMCP        Modality = "aep-mcp"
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
	Name              string
	Description       string
	DefaultModalities []Modality
	Definitions       []meta.ResourceDefinition
	Seed              func(srv *server.EvalServer) error
	// StartTarget optionally overrides the default aepbase EvalServer startup
	// (e.g. for adapter scenarios comparing native upstream REST vs AEP adapter).
	StartTarget func(modality Modality) (srv *server.EvalServer, gradeFn func(agentOutput string) Grade, err error)
	BuildPrompt func(modality Modality, apiURL, openAPIURL, cliBin string) string
	Grade       func(srv *server.EvalServer, agentOutput string) Grade
}

// Registry returns all built-in eval scenarios keyed by name.
func Registry() map[string]Scenario {
	return map[string]Scenario{
		"book-crud":        BookCRUD(),
		"bookstore-nested": BookstoreNested(),
		"bookstore-triage": BookstoreTriage(),
		"github-triage":    GitHubTriage(),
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
	case ModalityNativeREST:
		return fmt.Sprintf(
			"Use the native GitHub REST HTTP API directly (e.g., via curl). The API base URL is %s and its OpenAPI specification is at %s. Do NOT use aepcli or any MCP tools.",
			apiURL, openAPIURL,
		)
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

// BookstoreTriage is a branching, data-dependent scenario with server-generated
// publisher IDs and pre-seeded books across multiple publishers. The agent must
// inspect live server responses before deciding which resources to delete,
// update, and create.
func BookstoreTriage() Scenario {
	return Scenario{
		Name:        "bookstore-triage",
		Description: "Branching data-dependent lifecycle with server-generated publisher IDs and conditional CRUD over pre-seeded books.",
		Definitions: []meta.ResourceDefinition{
			{
				Singular:       "publisher",
				Plural:         "publishers",
				UserSettableId: false,
				Description:    "A book publisher with a server-generated ID.",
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
				Description:    "A book belonging to a publisher.",
				Schema: openapi.Schema{
					Type: "object",
					Properties: map[string]openapi.Schema{
						"title":  {Type: "string", Description: "The book title."},
						"author": {Type: "string", Description: "The book author."},
						"pages":  {Type: "integer", Description: "Page count."},
						"status": {Type: "string", Description: "Catalog status: active, draft, or out_of_print."},
					},
				},
			},
		},
		Seed: func(srv *server.EvalServer) error {
			createPub := func(name, location string) (string, error) {
				payload, _ := json.Marshal(map[string]any{"name": name, "location": location})
				status, body, err := srv.DirectPost("/publishers", payload)
				if err != nil {
					return "", err
				}
				if status/100 != 2 {
					return "", fmt.Errorf("seed publisher %q: status %d: %s", name, status, string(body))
				}
				var m map[string]any
				if err := json.Unmarshal(body, &m); err != nil {
					return "", err
				}
				id, _ := m["id"].(string)
				if id == "" {
					if p, _ := m["path"].(string); p != "" {
						parts := strings.Split(p, "/")
						id = parts[len(parts)-1]
					}
				}
				if id == "" {
					return "", fmt.Errorf("seed publisher %q: missing id in %s", name, string(body))
				}
				return id, nil
			}
			createBook := func(pubID, id, title, author string, pages int, statusVal string) error {
				payload, _ := json.Marshal(map[string]any{
					"title":  title,
					"author": author,
					"pages":  pages,
					"status": statusVal,
				})
				status, body, err := srv.DirectPost(fmt.Sprintf("/publishers/%s/books?id=%s", pubID, id), payload)
				if err != nil {
					return err
				}
				if status/100 != 2 {
					return fmt.Errorf("seed book %q: status %d: %s", id, status, string(body))
				}
				return nil
			}

			orbitID, err := createPub("Orbit", "London")
			if err != nil {
				return err
			}
			torID, err := createPub("Tor", "New York")
			if err != nil {
				return err
			}

			seeds := []struct {
				pubID, id, title, author string
				pages                    int
				status                   string
			}{
				{orbitID, "old-pamphlet", "Old Pamphlet", "A. Author", 120, "out_of_print"},
				{orbitID, "classic-omnibus", "Classic Omnibus", "B. Author", 640, "out_of_print"},
				{orbitID, "short-draft", "Short Draft", "C. Author", 180, "draft"},
				{torID, "hyperion", "Hyperion", "Dan Simmons", 482, "draft"},
				{torID, "neuromancer", "Neuromancer", "William Gibson", 271, "active"},
				{torID, "lost-leaflet", "Lost Leaflet", "D. Author", 85, "out_of_print"},
			}
			for _, s := range seeds {
				if err := createBook(s.pubID, s.id, s.title, s.author, s.pages, s.status); err != nil {
					return err
				}
			}
			return nil
		},
		BuildPrompt: func(modality Modality, apiURL, openAPIURL, cliBin string) string {
			return fmt.Sprintf(`You are triaging an existing AEP-compliant bookstore API server with pre-seeded publishers (which use server-generated IDs) and nested books.
%s

Perform the following data-dependent triage workflow in order:
1. List all existing publishers, and list all books under every publisher to inspect the current catalog.
2. Delete every book whose status is "out_of_print" AND whose pages is strictly less than 200. Do NOT delete out_of_print books with 200 or more pages.
3. Among all books with status "draft", find the single book with the highest page count and update it so that status is "active" and " (2nd Ed)" is appended to its title (leave all other drafts unchanged).
4. Check whether any book by "Ursula K. Le Guin" exists across all publishers:
   - If NO book by "Ursula K. Le Guin" exists, create a new publisher with name "Gollancz" and location "London" (the server will generate its ID), then create a book under that new publisher with id "left-hand", title "The Left Hand of Darkness", author "Ursula K. Le Guin", pages 304, and status "active".
   - If a book by "Ursula K. Le Guin" already exists, update its status to "active".
5. List the publishers and books again to verify the final state.

In your final response, include a JSON code block in this exact shape:
`+"```json"+`
{
  "deleted_titles": ["<title1>", "<title2>"],
  "updated_title": "<updated book title>",
  "created_publisher": "<publisher name>",
  "created_book": "<book title>"
}
`+"```"+`
`, modalityInstruction(modality, apiURL, openAPIURL, cliBin))
		},
		Grade: gradeBookstoreTriage,
	}
}

func gradeBookstoreTriage(srv *server.EvalServer, agentOutput string) Grade {
	trace := srv.Trace()
	var checks []CheckResult

	// Inspect all publishers and all their books directly.
	pubStatus, pubBody, _ := srv.DirectGet("/publishers")
	type bookRec struct {
		PublisherName string
		Title         string
		Author        string
		Pages         int
		Status        string
	}
	var allBooks []bookRec
	pubNames := map[string]string{} // name -> location
	if pubStatus == http.StatusOK {
		var pubResp struct {
			Results []map[string]any `json:"results"`
		}
		if err := json.Unmarshal(pubBody, &pubResp); err == nil {
			for _, p := range pubResp.Results {
				name, _ := p["name"].(string)
				loc, _ := p["location"].(string)
				pubNames[name] = loc
				pubID, _ := p["id"].(string)
				if pubID == "" {
					if pathStr, _ := p["path"].(string); pathStr != "" {
						parts := strings.Split(pathStr, "/")
						pubID = parts[len(parts)-1]
					}
				}
				if pubID == "" {
					continue
				}
				bStatus, bBody, _ := srv.DirectGet("/publishers/" + pubID + "/books")
				if bStatus == http.StatusOK {
					var bResp struct {
						Results []map[string]any `json:"results"`
					}
					if err := json.Unmarshal(bBody, &bResp); err == nil {
						for _, b := range bResp.Results {
							title, _ := b["title"].(string)
							author, _ := b["author"].(string)
							pages, _ := b["pages"].(float64)
							st, _ := b["status"].(string)
							allBooks = append(allBooks, bookRec{
								PublisherName: name,
								Title:         title,
								Author:        author,
								Pages:         int(pages),
								Status:        st,
							})
						}
					}
				}
			}
		}
	}

	byTitle := map[string]bookRec{}
	for _, b := range allBooks {
		byTitle[b.Title] = b
	}

	// 1. Final DB State checks (55% total).
	_, hasOldPamphlet := byTitle["Old Pamphlet"]
	_, hasLostLeaflet := byTitle["Lost Leaflet"]
	_, hasClassic := byTitle["Classic Omnibus"]
	oopOK := !hasOldPamphlet && !hasLostLeaflet && hasClassic
	checks = append(checks, CheckResult{
		Name:   "state:oop_short_deleted",
		Weight: 15,
		Passed: oopOK,
		Detail: fmt.Sprintf("Old Pamphlet present=%v, Lost Leaflet present=%v, Classic Omnibus kept=%v", hasOldPamphlet, hasLostLeaflet, hasClassic),
	})

	hyp, hasHyp := byTitle["Hyperion (2nd Ed)"]
	sd, hasSD := byTitle["Short Draft"]
	draftOK := hasHyp && hyp.Status == "active" && hyp.Pages == 482 && hasSD && sd.Status == "draft"
	checks = append(checks, CheckResult{
		Name:   "state:longest_draft_updated",
		Weight: 15,
		Passed: draftOK,
		Detail: fmt.Sprintf("Hyperion (2nd Ed) ok=%v (status=%q), Short Draft still draft=%v", hasHyp, hyp.Status, hasSD && sd.Status == "draft"),
	})

	lh, hasLH := byTitle["The Left Hand of Darkness"]
	gollanczLoc, hasGollancz := pubNames["Gollancz"]
	createOK := hasGollancz && gollanczLoc == "London" && hasLH && lh.PublisherName == "Gollancz" && lh.Author == "Ursula K. Le Guin" && lh.Pages == 304 && lh.Status == "active"
	checks = append(checks, CheckResult{
		Name:   "state:gollancz_and_leguin_created",
		Weight: 15,
		Passed: createOK,
		Detail: fmt.Sprintf("Gollancz present=%v (loc=%q), Left Hand present=%v (pub=%q, status=%q)", hasGollancz, gollanczLoc, hasLH, lh.PublisherName, lh.Status),
	})

	totalsOK := len(pubNames) == 3 && len(allBooks) == 5
	checks = append(checks, CheckResult{
		Name:   "state:exact_totals",
		Weight: 10,
		Passed: totalsOK,
		Detail: fmt.Sprintf("publishers=%d (want 3), books=%d (want 5)", len(pubNames), len(allBooks)),
	})

	// 2. Lifecycle HTTP Trace checks (25% total).
	var pubLists, bookLists, bookDeletes, bookUpdates, pubCreates, bookCreates int
	var httpCalls, httpErrors int
	for _, entry := range trace {
		if entry.Path == "/openapi.json" {
			continue
		}
		httpCalls++
		if entry.StatusCode >= 400 {
			httpErrors++
			continue
		}
		switch {
		case entry.Path == "/publishers" && entry.Method == http.MethodGet:
			pubLists++
		case entry.Path == "/publishers" && entry.Method == http.MethodPost:
			pubCreates++
		case strings.HasPrefix(entry.Path, "/publishers/") && strings.HasSuffix(entry.Path, "/books") && entry.Method == http.MethodGet:
			bookLists++
		case strings.HasPrefix(entry.Path, "/publishers/") && strings.HasSuffix(entry.Path, "/books") && entry.Method == http.MethodPost:
			bookCreates++
		case strings.HasPrefix(entry.Path, "/publishers/") && strings.Contains(entry.Path, "/books/") && (entry.Method == http.MethodPatch || entry.Method == http.MethodPut):
			bookUpdates++
		case strings.HasPrefix(entry.Path, "/publishers/") && strings.Contains(entry.Path, "/books/") && entry.Method == http.MethodDelete:
			bookDeletes++
		}
	}

	checks = append(checks, CheckResult{
		Name:   "trace:list_publishers_and_books",
		Weight: 7,
		Passed: pubLists >= 1 && bookLists >= 2,
		Detail: fmt.Sprintf("publisher GET=%d (want >=1), book list GET=%d (want >=2)", pubLists, bookLists),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:delete_books",
		Weight: 6,
		Passed: bookDeletes >= 2,
		Detail: fmt.Sprintf("book DELETE=%d (want >=2)", bookDeletes),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:update_book",
		Weight: 6,
		Passed: bookUpdates >= 1,
		Detail: fmt.Sprintf("book PATCH/PUT=%d (want >=1)", bookUpdates),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:create_publisher_and_book",
		Weight: 6,
		Passed: pubCreates >= 1 && bookCreates >= 1,
		Detail: fmt.Sprintf("publisher POST=%d (want >=1), book POST=%d (want >=1)", pubCreates, bookCreates),
	})

	// 3. Final Agent Output check (20%).
	outOK, outDetail := verifyTriageOutput(agentOutput)
	checks = append(checks, CheckResult{
		Name:   "output:triage_summary",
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

func verifyTriageOutput(output string) (bool, string) {
	for _, cand := range extractJSONBlocks(output) {
		var parsed struct {
			DeletedTitles    []string `json:"deleted_titles"`
			UpdatedTitle     string   `json:"updated_title"`
			CreatedPublisher string   `json:"created_publisher"`
			CreatedBook      string   `json:"created_book"`
		}
		if err := json.Unmarshal([]byte(cand), &parsed); err != nil {
			continue
		}
		if len(parsed.DeletedTitles) == 0 && parsed.UpdatedTitle == "" {
			continue
		}
		deleted := append([]string(nil), parsed.DeletedTitles...)
		sort.Strings(deleted)
		wantDeleted := []string{"Lost Leaflet", "Old Pamphlet"}
		delMatch := len(deleted) == len(wantDeleted) && deleted[0] == wantDeleted[0] && deleted[1] == wantDeleted[1]
		if delMatch && parsed.UpdatedTitle == "Hyperion (2nd Ed)" && parsed.CreatedPublisher == "Gollancz" && parsed.CreatedBook == "The Left Hand of Darkness" {
			return true, "final triage JSON summary matches all expected mutations"
		}
		return false, fmt.Sprintf("triage JSON mismatch: %+v", parsed)
	}
	return false, "no valid triage summary JSON block found in final response"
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
