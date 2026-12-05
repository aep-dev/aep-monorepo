package aepbase_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/aep-dev/aep-monorepo/aepbase/pkg/aepbase"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/db"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/meta"
)

func TestLoadOpenAPI_RoundTripFromAepbaseOpenAPI(t *testing.T) {
	src := newTestState(t)
	srcH := src.Handler()

	createResource(t, srcH, "publisher", "publisher", "publishers", nil, map[string]any{
		"display_name": map[string]any{"type": "string"},
	})
	bookDef := `{
		"singular": "book",
		"plural": "books",
		"description": "A published book.",
		"parents": ["publisher"],
		"user_settable_create": true,
		"schema": {
			"type": "object",
			"required": ["title"],
			"properties": {
				"title": {"type": "string"},
				"author": {"type": "string"}
			}
		}
	}`
	resp := doRequest(t, srcH, "POST", "/aep-resource-definitions?id=book", bookDef)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create book def: %d %v", resp.StatusCode, readJSON(t, resp))
	}

	// Fetch /openapi.json from the source server (which includes built-in /aep-resource-definitions).
	oasResp := doRequest(t, srcH, "GET", "/openapi.json", "")
	if oasResp.StatusCode != http.StatusOK {
		t.Fatalf("source /openapi.json: %d", oasResp.StatusCode)
	}
	oasBytes, err := io.ReadAll(oasResp.Body)
	oasResp.Body.Close()
	if err != nil {
		t.Fatalf("reading source openapi: %v", err)
	}

	// Boot a fresh aepbase server from that exported OpenAPI spec.
	dst := newTestState(t)
	if err := dst.LoadOpenAPIBytes(oasBytes, ""); err != nil {
		t.Fatalf("dst.LoadOpenAPIBytes: %v", err)
	}
	dstH := dst.Handler()

	resp = doRequest(t, dstH, "POST", "/publishers?id=acme", `{"display_name":"Acme"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create publisher: %d %v", resp.StatusCode, readJSON(t, resp))
	}
	resp = doRequest(t, dstH, "POST", "/publishers/acme/books?id=b1", `{"title":"1984","author":"George Orwell"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create book: %d %v", resp.StatusCode, readJSON(t, resp))
	}
	book := readJSON(t, resp)
	if book["path"] != "publishers/acme/books/b1" || book["title"] != "1984" {
		t.Fatalf("unexpected book: %v", book)
	}

	// Missing required field should still be validated.
	resp = doRequest(t, dstH, "POST", "/publishers/acme/books?id=b2", `{"author":"Anonymous"}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing required field title, got %d", resp.StatusCode)
	}
}

func TestLoadOpenAPI_YAMLWithPathPrefixAndEnums(t *testing.T) {
	specYAML := `
openapi: "3.1.0"
info:
  title: Bookstore API
  version: "1.0.0"
paths:
  /v1/publishers:
    get:
      responses:
        "200":
          content:
            application/json:
              schema:
                type: object
                properties:
                  results:
                    type: array
                    items:
                      $ref: "#/components/schemas/publisher"
    post:
      parameters:
        - name: id
          in: query
          schema:
            type: string
      requestBody:
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/publisher"
      responses:
        "200":
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/publisher"
  /v1/publishers/{publisher_id}:
    get:
      responses:
        "200":
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/publisher"
  /v1/publishers/{publisher_id}/books:
    get:
      responses:
        "200":
          content:
            application/json:
              schema:
                type: object
                properties:
                  results:
                    type: array
                    items:
                      $ref: "#/components/schemas/book"
    post:
      parameters:
        - name: id
          in: query
          schema:
            type: string
      requestBody:
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/book"
      responses:
        "200":
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/book"
  /v1/publishers/{publisher_id}/books/{book_id}:
    get:
      responses:
        "200":
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/book"
components:
  schemas:
    publisher:
      type: object
      x-aep-resource:
        singular: publisher
        plural: publishers
      properties:
        display_name:
          type: string
    book:
      type: object
      description: A book published by a publisher.
      x-aep-resource:
        singular: book
        plural: books
        parents:
          - publisher
      required:
        - title
      properties:
        title:
          type: string
        state:
          type: string
          enum:
            - DRAFT
            - PUBLISHED
`

	state := newTestState(t)
	if err := state.LoadOpenAPIBytes([]byte(specYAML), "/v1"); err != nil {
		t.Fatalf("LoadOpenAPIBytes: %v", err)
	}
	h := state.Handler()

	// Enum constraint from OpenAPI is enforced.
	resp := doRequest(t, h, "POST", "/publishers?id=acme", `{"display_name":"Acme"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create publisher: %d", resp.StatusCode)
	}
	resp = doRequest(t, h, "POST", "/publishers/acme/books?id=b1", `{"title":"Dune","state":"INVALID"}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid enum value, got %d", resp.StatusCode)
	}
	resp = doRequest(t, h, "POST", "/publishers/acme/books?id=b1", `{"title":"Dune","state":"PUBLISHED"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create book: %d %v", resp.StatusCode, readJSON(t, resp))
	}

	// API title is reflected in /openapi.json.
	spec := readJSON(t, doRequest(t, h, "GET", "/openapi.json", ""))
	if title := spec["info"].(map[string]any)["title"]; title != "Bookstore API" {
		t.Errorf("expected title Bookstore API, got %v", title)
	}
}

func TestLoadOpenAPI_FileURLAndIdempotentRestart(t *testing.T) {
	spec := `
openapi: "3.1.0"
info:
  title: Tasks API
  version: "1.0.0"
paths:
  /tasks:
    post:
      responses:
        "200":
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/task"
  /tasks/{task_id}:
    get:
      responses:
        "200":
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/task"
components:
  schemas:
    task:
      type: object
      x-aep-resource:
        singular: task
        plural: tasks
      properties:
        title:
          type: string
`
	tmpDir := t.TempDir()
	specPath := filepath.Join(tmpDir, "tasks.yaml")
	if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Boot #1 against a persistent SQLite file.
	dbPath := filepath.Join(tmpDir, "aepbase.db")
	d1, err := db.Init(dbPath)
	if err != nil {
		t.Fatalf("db.Init #1: %v", err)
	}
	s1 := aepbase.NewState(d1, "http://localhost:8080")
	if err := s1.LoadOpenAPI(specPath, ""); err != nil {
		t.Fatalf("LoadOpenAPI #1: %v", err)
	}
	resp := doRequest(t, s1.Handler(), "POST", "/tasks?id=t1", `{"title":"Ship it"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create task: %d", resp.StatusCode)
	}
	d1.Close()

	// Boot #2 against the same SQLite DB (simulating restart with -openapi).
	d2, err := db.Init(dbPath)
	if err != nil {
		t.Fatalf("db.Init #2: %v", err)
	}
	defer d2.Close()
	s2 := aepbase.NewState(d2, "http://localhost:8080")
	defs, err := meta.LoadAll(d2)
	if err != nil {
		t.Fatalf("meta.LoadAll: %v", err)
	}
	for _, def := range defs {
		if err := s2.AddResource(def); err != nil {
			t.Fatalf("restore resource: %v", err)
		}
	}
	if err := s2.LoadOpenAPI(specPath, ""); err != nil {
		t.Fatalf("LoadOpenAPI #2 (idempotent): %v", err)
	}
	resp = doRequest(t, s2.Handler(), "GET", "/tasks/t1", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /tasks/t1 after restart: %d", resp.StatusCode)
	}
	if task := readJSON(t, resp); task["title"] != "Ship it" {
		t.Errorf("expected persisted title='Ship it', got %v", task)
	}

	// Loading over HTTP URL.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(spec))
	}))
	defer ts.Close()

	s3 := newTestState(t)
	if err := s3.LoadOpenAPI(ts.URL+"/tasks.yaml", ""); err != nil {
		t.Fatalf("LoadOpenAPI(URL): %v", err)
	}
	if !s3.HasResource("task") {
		t.Fatal("expected task resource loaded from HTTP URL")
	}
}

func TestLoadOpenAPI_Errors(t *testing.T) {
	state := newTestState(t)

	if err := state.LoadOpenAPI("/nonexistent/path/spec.yaml", ""); err == nil {
		t.Error("expected error for nonexistent file")
	}
	if err := state.LoadOpenAPIBytes([]byte(""), ""); err == nil {
		t.Error("expected error for empty document")
	}
	if err := state.LoadOpenAPIBytes([]byte(`{"not":"openapi"}`), ""); err == nil {
		t.Error("expected error for invalid OpenAPI document")
	}
	if err := state.LoadOpenAPIBytes([]byte(`{"openapi":"3.1.0","info":{"title":"Empty"},"paths":{}}`), ""); err == nil {
		t.Error("expected error when no resources are found")
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer ts.Close()
	if err := state.LoadOpenAPI(ts.URL+"/missing.json", ""); err == nil {
		t.Error("expected error for HTTP 404 response")
	}
}

func TestLoadOpenAPI_AddResourceFailureDoesNotPersistDefinition(t *testing.T) {
	// A resource with a binary field fails AddResource when file fields are disabled;
	// verify no broken definition is left in _aep_resource_definitions.
	spec := `
openapi: "3.1.0"
info:
  title: Files API
  version: "1.0.0"
paths:
  /documents:
    post:
      responses:
        "200":
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/document"
  /documents/{document_id}:
    get:
      responses:
        "200":
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/document"
components:
  schemas:
    document:
      type: object
      x-aep-resource:
        singular: document
        plural: documents
      properties:
        content:
          type: binary
`
	state := newTestState(t)
	if err := state.LoadOpenAPIBytes([]byte(spec), ""); err == nil {
		t.Fatal("expected LoadOpenAPIBytes to fail when file fields are disabled")
	}
	defs, err := meta.LoadAll(state.DB)
	if err != nil {
		t.Fatalf("meta.LoadAll: %v", err)
	}
	if len(defs) != 0 {
		t.Fatalf("expected no persisted definitions after AddResource failure, got %d: %+v", len(defs), defs)
	}
}
