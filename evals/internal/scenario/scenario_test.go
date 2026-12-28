package scenario

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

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
