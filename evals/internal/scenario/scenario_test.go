package scenario

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/aep-dev/aep-monorepo/evals/internal/server"
)

func TestBookCRUDGraderFullPass(t *testing.T) {
	sc := BookCRUD()
	srv, err := server.Start(sc.Definitions...)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	client := &http.Client{}
	mustReq := func(method, path, body string) {
		t.Helper()
		var r *bytes.Buffer
		if body != "" {
			r = bytes.NewBufferString(body)
		} else {
			r = &bytes.Buffer{}
		}
		req, err := http.NewRequest(method, srv.URL+path, r)
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			t.Fatalf("%s %s: got %d", method, path, resp.StatusCode)
		}
	}

	mustReq(http.MethodPost, "/books?id=dune", `{"title":"Dune","author":"Frank Herbert","pages":412}`)
	mustReq(http.MethodPost, "/books?id=foundation", `{"title":"Foundation","author":"Isaac Asimov","pages":255}`)
	mustReq(http.MethodGet, "/books", "")
	mustReq(http.MethodPatch, "/books/dune", `{"pages":688}`)
	mustReq(http.MethodDelete, "/books/foundation", "")
	mustReq(http.MethodGet, "/books", "")

	agentOut := "Done!\n```json\n{\"remaining_books\": [{\"id\": \"dune\", \"title\": \"Dune\", \"author\": \"Frank Herbert\", \"pages\": 688}]}\n```"
	grade := sc.Grade(srv, agentOut)
	if !grade.Passed || grade.Score != 100 {
		t.Fatalf("expected 100%% pass, got passed=%v score=%.1f checks=%+v", grade.Passed, grade.Score, grade.Checks)
	}
	if grade.HTTPCalls != 6 || grade.HTTPErrorCalls != 0 {
		t.Fatalf("expected 6 calls / 0 errors, got %d / %d", grade.HTTPCalls, grade.HTTPErrorCalls)
	}
}

func TestBookCRUDGraderPartialFailure(t *testing.T) {
	sc := BookCRUD()
	srv, err := server.Start(sc.Definitions...)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	// Only create dune, never update or delete or list.
	resp, err := http.Post(srv.URL+"/books?id=dune", "application/json", bytes.NewBufferString(`{"title":"Dune","author":"Frank Herbert","pages":412}`))
	if err != nil {
		t.Fatalf("POST failed: %v", err)
	}
	resp.Body.Close()

	grade := sc.Grade(srv, "no json here")
	if grade.Passed {
		t.Fatalf("expected failure, got pass")
	}
	if grade.Score >= 50 {
		t.Fatalf("expected low score, got %.1f", grade.Score)
	}
}

func TestBookstoreTriageGraderFullPass(t *testing.T) {
	sc := BookstoreTriage()
	srv, err := server.Start(sc.Definitions...)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	if err := sc.Seed(srv); err != nil {
		t.Fatalf("Seed failed: %v", err)
	}
	if len(srv.Trace()) != 0 {
		t.Fatalf("expected 0 recorded calls after Seed, got %d", len(srv.Trace()))
	}

	client := &http.Client{}
	doJSON := func(method, path, body string) []byte {
		t.Helper()
		var buf *bytes.Buffer
		if body != "" {
			buf = bytes.NewBufferString(body)
		} else {
			buf = &bytes.Buffer{}
		}
		req, _ := http.NewRequest(method, srv.URL+path, buf)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out bytes.Buffer
		_, _ = out.ReadFrom(resp.Body)
		if resp.StatusCode/100 != 2 {
			t.Fatalf("%s %s: status %d: %s", method, path, resp.StatusCode, out.String())
		}
		return out.Bytes()
	}

	// 1. Discover publishers and books.
	var pubs struct {
		Results []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"results"`
	}
	_ = json.Unmarshal(doJSON(http.MethodGet, "/publishers", ""), &pubs)
	pubByName := map[string]string{}
	for _, p := range pubs.Results {
		pubByName[p.Name] = p.ID
		doJSON(http.MethodGet, "/publishers/"+p.ID+"/books", "")
	}

	// 2. Delete short out_of_print books.
	doJSON(http.MethodDelete, "/publishers/"+pubByName["Orbit"]+"/books/old-pamphlet", "")
	doJSON(http.MethodDelete, "/publishers/"+pubByName["Tor"]+"/books/lost-leaflet", "")

	// 3. Update longest draft.
	doJSON(http.MethodPatch, "/publishers/"+pubByName["Tor"]+"/books/hyperion", `{"title":"Hyperion (2nd Ed)","status":"active"}`)

	// 4. Create Gollancz publisher and Left Hand of Darkness under its server-generated ID.
	var createdPub struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(doJSON(http.MethodPost, "/publishers", `{"name":"Gollancz","location":"London"}`), &createdPub)
	doJSON(http.MethodPost, "/publishers/"+createdPub.ID+"/books?id=left-hand", `{"title":"The Left Hand of Darkness","author":"Ursula K. Le Guin","pages":304,"status":"active"}`)

	// 5. Final verification list.
	doJSON(http.MethodGet, "/publishers", "")

	agentOut := "```json\n{\"deleted_titles\":[\"Old Pamphlet\",\"Lost Leaflet\"],\"updated_title\":\"Hyperion (2nd Ed)\",\"created_publisher\":\"Gollancz\",\"created_book\":\"The Left Hand of Darkness\"}\n```"
	grade := sc.Grade(srv, agentOut)
	if !grade.Passed || grade.Score != 100 {
		t.Fatalf("expected 100%% pass, got passed=%v score=%.1f checks=%+v", grade.Passed, grade.Score, grade.Checks)
	}
}

func TestAEPAssertionsGraderFullPass(t *testing.T) {
	sc := AEPAssertions()
	srv, err := server.Start(sc.Definitions...)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	if err := sc.Seed(srv); err != nil {
		t.Fatalf("Seed failed: %v", err)
	}
	if len(srv.Trace()) != 0 {
		t.Fatalf("expected 0 recorded calls after Seed, got %d", len(srv.Trace()))
	}

	client := &http.Client{}
	doJSON := func(method, path, ct, body string) (int, []byte) {
		t.Helper()
		var buf *bytes.Buffer
		if body != "" {
			buf = bytes.NewBufferString(body)
		} else {
			buf = &bytes.Buffer{}
		}
		req, _ := http.NewRequest(method, srv.URL+path, buf)
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out bytes.Buffer
		_, _ = out.ReadFrom(resp.Body)
		if resp.StatusCode/100 != 2 {
			t.Fatalf("%s %s: status %d: %s", method, path, resp.StatusCode, out.String())
		}
		return resp.StatusCode, out.Bytes()
	}

	// 1. Discover publishers.
	_, pubBytes := doJSON(http.MethodGet, "/publishers", "", "")
	var pubs struct {
		Results []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"results"`
	}
	_ = json.Unmarshal(pubBytes, &pubs)
	pubByName := map[string]string{}
	for _, p := range pubs.Results {
		pubByName[p.Name] = p.ID
	}
	orbitID := pubByName["Orbit"]
	legacyID := pubByName["Legacy Press"]

	// 2. Paginate filtered drafts (max_page_size=3, CEL filter).
	draftCount := 0
	pageToken := ""
	for {
		u := "/publishers/" + orbitID + "/books?max_page_size=3&filter=" + url.QueryEscape(`status=="draft"`)
		if pageToken != "" {
			u += "&page_token=" + url.QueryEscape(pageToken)
		}
		_, pageBytes := doJSON(http.MethodGet, u, "", "")
		var page struct {
			Results       []map[string]any `json:"results"`
			NextPageToken string           `json:"next_page_token"`
		}
		_ = json.Unmarshal(pageBytes, &page)
		draftCount += len(page.Results)
		if page.NextPageToken == "" {
			break
		}
		pageToken = page.NextPageToken
	}
	if draftCount != 6 {
		t.Fatalf("expected 6 filtered drafts across pages, got %d", draftCount)
	}

	// 3. Merge-patch dune-messiah + clear notes with null.
	doJSON(http.MethodPatch, "/publishers/"+orbitID+"/books/dune-messiah", "application/merge-patch+json", `{"status":"active","notes":null}`)

	// 4. Patch singleton setting.
	doJSON(http.MethodPatch, "/publishers/"+orbitID+"/setting", "application/merge-patch+json", `{"allow_backorders":true}`)

	// 5. Async custom method :archive + poll Operation.
	statusCode, opBytes := doJSON(http.MethodPost, "/publishers/"+orbitID+"/books/children-of-dune:archive", "application/json", `{"reason":"outdated edition"}`)
	if statusCode != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted for async :archive, got %d", statusCode)
	}
	var op struct {
		Path string `json:"path"`
		Done bool   `json:"done"`
	}
	_ = json.Unmarshal(opBytes, &op)
	for i := 0; i < 20 && !op.Done; i++ {
		time.Sleep(25 * time.Millisecond)
		_, pollBytes := doJSON(http.MethodGet, "/"+op.Path, "", "")
		_ = json.Unmarshal(pollBytes, &op)
	}
	if !op.Done {
		t.Fatalf("operation %s did not finish in time", op.Path)
	}

	// 6. Force cascade delete Legacy Press.
	doJSON(http.MethodDelete, "/publishers/"+legacyID+"?force=true", "", "")

	agentOut := "```json\n{\"initial_orbit_draft_count\":6,\"dune_messiah_notes_cleared\":true,\"orbit_allow_backorders\":true,\"archive_operation_done\":true,\"archived_book_id\":\"children-of-dune\",\"deleted_publisher\":\"Legacy Press\"}\n```"
	grade := sc.Grade(srv, agentOut)
	if !grade.Passed || grade.Score != 100 {
		t.Fatalf("expected 100%% pass, got passed=%v score=%.1f checks=%+v", grade.Passed, grade.Score, grade.Checks)
	}
}

func TestEnterpriseCatalogGraderFullPass(t *testing.T) {
	sc := EnterpriseCatalog()
	srv, err := server.Start(sc.Definitions...)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	if err := sc.Seed(srv); err != nil {
		t.Fatalf("Seed failed: %v", err)
	}

	client := &http.Client{}
	must := func(method, path, ct, body string) {
		t.Helper()
		var buf *bytes.Buffer
		if body != "" {
			buf = bytes.NewBufferString(body)
		} else {
			buf = &bytes.Buffer{}
		}
		req, _ := http.NewRequest(method, srv.URL+path, buf)
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			var out bytes.Buffer
			_, _ = out.ReadFrom(resp.Body)
			t.Fatalf("%s %s: status %d: %s", method, path, resp.StatusCode, out.String())
		}
	}

	must(http.MethodGet, "/warehouses", "", "")
	must(http.MethodGet, "/warehouses/us-east/inventory-items", "", "")
	must(http.MethodGet, "/warehouses/eu-west/inventory-items", "", "")
	must(http.MethodGet, "/orders", "", "")
	must(http.MethodPost, "/orders/ord-1001/shipments?id=ship-1001", "application/json", `{"warehouse_id":"us-east","tracking_code":"TRK-9901","status":"in_transit"}`)
	must(http.MethodPatch, "/orders/ord-1001", "application/merge-patch+json", `{"status":"shipped"}`)

	agentOut := "```json\n{\"low_stock_skus\":[\"sensor-mini\",\"widget-pro\"],\"created_shipment_id\":\"ship-1001\",\"updated_order_id\":\"ord-1001\",\"updated_order_status\":\"shipped\"}\n```"
	grade := sc.Grade(srv, agentOut)
	if !grade.Passed || grade.Score != 100 {
		t.Fatalf("expected 100%% pass, got passed=%v score=%.1f checks=%+v", grade.Passed, grade.Score, grade.Checks)
	}
}
