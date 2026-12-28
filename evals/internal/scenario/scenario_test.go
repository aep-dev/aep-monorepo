package scenario

import (
	"bytes"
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
