package golang_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/aepbase"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/aepbasetest"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen/golang"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/loader"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/manifest"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/stretchr/testify/require"
)

func findGoBinary(t *testing.T) string {
	t.Helper()
	if envGo := os.Getenv("GO_BINARY"); envGo != "" {
		candidates := []string{envGo}
		if srcDir := os.Getenv("TEST_SRCDIR"); srcDir != "" {
			if ws := os.Getenv("TEST_WORKSPACE"); ws != "" {
				candidates = append(candidates, filepath.Join(srcDir, ws, envGo))
			}
			candidates = append(candidates, filepath.Join(srcDir, envGo))
		}
		for _, c := range candidates {
			if abs, err := filepath.Abs(c); err == nil {
				if info, err := os.Stat(abs); err == nil && !info.IsDir() {
					return abs
				}
			}
		}
	}
	if p, err := exec.LookPath("go"); err == nil {
		return p
	}
	for _, candidate := range []string{"/usr/local/go/bin/go", "/usr/bin/go"} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	t.Fatalf("unable to locate go binary for generated SDK E2E test")
	return ""
}

// TestGeneratedGoSDKLiveBookstoreE2E spins up an in-memory aepbase bookstore
// server, fetches its live OpenAPI specification, generates a zero-dependency
// Go SDK, compiles it offline, and executes a comprehensive live CRUD,
// pagination, Merge Patch, custom method, LRO .Wait(ctx), retry, raw-response,
// and 404 test suite against the running server.
func TestGeneratedGoSDKLiveBookstoreE2E(t *testing.T) {
	srv := aepbasetest.NewServer(t, aepbasetest.Bookstore()...)

	// Register a synchronous custom method (:archive) on book.
	require.NoError(t, srv.State.AddCustomMethod("book", "archive", aepbase.CustomMethodConfig{
		Method: "POST",
		RequestSchema: &openapi.Schema{
			Type: "object",
			Properties: map[string]openapi.Schema{
				"reason": {Type: "string"},
			},
		},
		ResponseSchema: &openapi.Schema{
			Type: "object",
			Properties: map[string]openapi.Schema{
				"archived": {Type: "boolean"},
				"reason":   {Type: "string"},
			},
		},
		Handler: func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Reason string `json:"reason"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"archived": true,
				"reason":   req.Reason,
			})
		},
	}))

	// Register an async long-running custom method (:publish) on book (AEP-151).
	require.NoError(t, srv.State.AddCustomMethod("book", "publish", aepbase.CustomMethodConfig{
		Method: "POST",
		Async:  true,
		RequestSchema: &openapi.Schema{
			Type: "object",
			Properties: map[string]openapi.Schema{
				"channel": {Type: "string"},
			},
		},
		ResponseSchema: &openapi.Schema{
			Type: "object",
			Properties: map[string]openapi.Schema{
				"published": {Type: "boolean"},
				"channel":   {Type: "string"},
			},
		},
		Handler: func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Channel string `json:"channel"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"published": true,
				"channel":   req.Channel,
			})
		},
	}))

	// Also wrap the server with a tiny proxy that injects one 429 + Retry-After: 0
	// on requests bearing X-Trigger-Retry: 1 to verify built-in retry/backoff.
	var attempts atomic.Int32
	flakyProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.Header.Get("X-Trigger-Retry") == "1" {
			if attempts.Add(1) == 1 {
				w.Header().Set("Retry-After", "0")
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"title":"Too Many Requests","status":429,"detail":"slow down"}`))
				return
			}
		}
		srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer flakyProxy.Close()

	// 1. Load live OpenAPI from aepbase and lower to codegen model.
	loaded, err := loader.Load(srv.OpenAPIURL(), loader.Options{HTTPClient: srv.Client()})
	require.NoError(t, err)

	// Mark :publish as an AEP-151 long-running operation with its unwrapped response
	// schema (aepbase wraps async custom method responses in an inline Operation
	// schema without emitting x-aep-long-running-operation).
	if bookRes, ok := loaded.API.Resources["book"]; ok {
		for _, cm := range bookRes.CustomMethods {
			if cm.Name == "publish" {
				cm.IsLongRunning = true
				if cm.Response != nil {
					if inner, hasResp := cm.Response.Properties["response"]; hasResp {
						innerCopy := inner
						cm.Response = &innerCopy
					}
				}
			}
		}
	}

	spec, err := model.Lower(loaded.API, loaded.OpenAPI)
	require.NoError(t, err)

	// 2. Generate standalone zero-dep Go SDK into a temp directory.
	outDir := t.TempDir()
	files, err := golang.Generator{}.Generate(spec, gen.Options{
		Module:  "example.com/bookstore",
		Package: "bookstore",
	})
	require.NoError(t, err)

	_, err = manifest.Write(outDir, files, manifest.WriteOptions{Target: "go"})
	require.NoError(t, err)

	// 3. Write a live E2E test file inside the generated SDK module.
	liveTestSrc := `package bookstore_test

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	bookstore "example.com/bookstore"
)

func TestLiveBookstoreCRUDPaginationMergePatchLROAndRetries(t *testing.T) {
	ctx := context.Background()
	baseURL := os.Getenv("BOOKSTORE_URL")
	if baseURL == "" {
		t.Fatal("BOOKSTORE_URL not set")
	}

	client := bookstore.NewClient(
		bookstore.WithBaseURL(baseURL),
		bookstore.WithMaxRetries(2),
		bookstore.WithRetryBackoff(10*time.Millisecond, 50*time.Millisecond),
	)

	// Create publisher with user-settable ID + raw response inspection.
	var rawResp *http.Response
	pub, err := client.Publishers.Create(ctx, &bookstore.CreatePublisherInput{
		Name:     bookstore.Ptr("Acme Press"),
		Location: bookstore.Ptr("New York"),
	}, bookstore.WithCreateID("acme"), bookstore.WithRawResponse(&rawResp))
	if err != nil {
		t.Fatalf("Publishers.Create failed: %v", err)
	}
	if pub.Path != "publishers/acme" {
		t.Fatalf("unexpected publisher path: %q", pub.Path)
	}
	if rawResp == nil || (rawResp.StatusCode != http.StatusOK && rawResp.StatusCode != http.StatusCreated) {
		t.Fatalf("expected 200/201 raw response, got %#v", rawResp)
	}

	// Get publisher by canonical path and by ID.
	gotPub, err := client.Publishers.Get(ctx, pub.Path)
	if err != nil {
		t.Fatalf("Publishers.Get failed: %v", err)
	}
	if gotPub.Name != "Acme Press" {
		t.Fatalf("unexpected publisher name: %q", gotPub.Name)
	}
	gotPubByID, err := client.Publishers.GetByID(ctx, "acme")
	if err != nil {
		t.Fatalf("Publishers.GetByID failed: %v", err)
	}
	if gotPubByID.Path != pub.Path {
		t.Fatalf("GetByID path mismatch: %q != %q", gotPubByID.Path, pub.Path)
	}

	// Automatic retry on 429 with Retry-After: 0.
	retriedPub, err := client.Publishers.Get(ctx, pub.Path, bookstore.WithRequestHeader("X-Trigger-Retry", "1"))
	if err != nil {
		t.Fatalf("retried Publishers.Get failed: %v", err)
	}
	if retriedPub.Path != pub.Path {
		t.Fatalf("unexpected retried publisher path: %q", retriedPub.Path)
	}

	// Create multiple books under publisher "acme" to exercise multi-page iter.Seq2 pagination.
	booksToCreate := []struct {
		id     string
		title  string
		author string
	}{
		{"gatsby", "The Great Gatsby", ""},
		{"dune", "Dune", "Frank Herbert"},
		{"neuromancer", "Neuromancer", "William Gibson"},
	}
	for _, b := range booksToCreate {
		in := &bookstore.CreateBookInput{Title: bookstore.Ptr(b.title)}
		if b.author != "" {
			in.Author = bookstore.Ptr(b.author)
		}
		created, err := client.Books.Create(ctx, "acme", in, bookstore.WithCreateID(b.id))
		if err != nil {
			t.Fatalf("Books.Create(%s) failed: %v", b.id, err)
		}
		if created.Path != "publishers/acme/books/"+b.id {
			t.Fatalf("unexpected book path: %q", created.Path)
		}
	}

	// Merge Patch Update (AEP-134): set author while leaving title Unset.
	updated, err := client.Books.Update(ctx, "publishers/acme/books/gatsby", &bookstore.UpdateBookInput{
		Author: bookstore.Set("F. Scott Fitzgerald"),
	})
	if err != nil {
		t.Fatalf("Books.Update failed: %v", err)
	}
	if updated.Title != "The Great Gatsby" || updated.Author != "F. Scott Fitzgerald" {
		t.Fatalf("unexpected updated book: %+v", updated)
	}

	// Merge Patch Update with Null[string]() to clear optional author field.
	cleared, err := client.Books.Update(ctx, "publishers/acme/books/gatsby", &bookstore.UpdateBookInput{
		Author: bookstore.Null[string](),
	})
	if err != nil {
		t.Fatalf("Books.Update(Null) failed: %v", err)
	}
	if cleared.Title != "The Great Gatsby" {
		t.Fatalf("title should remain unchanged after clearing author, got %q", cleared.Title)
	}

	// Auto-pagination via Go 1.24 iter.Seq2 with MaxPageSize=1 across 3 books.
	var listedPaths []string
	for b, err := range client.Books.List(ctx, "acme", &bookstore.ListBooksParams{MaxPageSize: 1}) {
		if err != nil {
			t.Fatalf("Books.List iteration failed: %v", err)
		}
		listedPaths = append(listedPaths, b.Path)
	}
	if len(listedPaths) != 3 {
		t.Fatalf("expected 3 books across paginated List, got %d: %v", len(listedPaths), listedPaths)
	}

	// Page-by-page iteration via ListPages.
	pageCount := 0
	for page, err := range client.Books.ListPages(ctx, "acme", &bookstore.ListBooksParams{MaxPageSize: 2}) {
		if err != nil {
			t.Fatalf("Books.ListPages failed: %v", err)
		}
		pageCount++
		if len(page.Items) == 0 {
			t.Fatalf("expected non-empty page %d", pageCount)
		}
	}
	if pageCount < 2 {
		t.Fatalf("expected at least 2 pages for 3 books with MaxPageSize=2, got %d", pageCount)
	}

	// Synchronous custom method (:archive).
	archiveResp, err := client.Books.Archive(ctx, "publishers/acme/books/gatsby", &bookstore.ArchiveBookRequest{
		Reason: "out of print",
	})
	if err != nil {
		t.Fatalf("Books.Archive failed: %v", err)
	}
	if !archiveResp.Archived || archiveResp.Reason != "out of print" {
		t.Fatalf("unexpected Archive response: %+v", archiveResp)
	}

	// Long-running custom method (:publish) with Operation.Wait(ctx) polling (AEP-151).
	op, err := client.Books.Publish(ctx, "publishers/acme/books/gatsby", &bookstore.PublishBookRequest{
		Channel: "hardcover",
	})
	if err != nil {
		t.Fatalf("Books.Publish failed: %v", err)
	}
	pubResp, err := op.Wait(ctx, bookstore.WithPollInterval(10*time.Millisecond))
	if err != nil {
		t.Fatalf("Books.Publish Operation.Wait failed: %v", err)
	}
	if pubResp == nil || !pubResp.Published || pubResp.Channel != "hardcover" {
		t.Fatalf("unexpected Publish LRO response: %+v", pubResp)
	}

	// Delete book and verify 404 ProblemError + IsNotFound helper.
	if err := client.Books.Delete(ctx, "publishers/acme/books/gatsby"); err != nil {
		t.Fatalf("Books.Delete failed: %v", err)
	}
	_, err = client.Books.Get(ctx, "publishers/acme/books/gatsby")
	if err == nil {
		t.Fatalf("expected 404 after delete, got nil")
	}
	if !bookstore.IsNotFound(err) {
		t.Fatalf("expected IsNotFound(err) == true, got error: %v", err)
	}
}
`
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "live_e2e_test.go"), []byte(liveTestSrc), 0o644))

	// 4. Compile & execute the generated zero-dep SDK test completely offline (GOWORK=off).
	goBin := findGoBinary(t)
	cmd := exec.Command(goBin, "test", "-v", "./...")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(),
		"GOWORK=off",
		"GOPROXY=off",
		"GOCACHE="+t.TempDir(),
		"GOPATH="+t.TempDir(),
		"BOOKSTORE_URL="+flakyProxy.URL,
	)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "generated Go SDK E2E test failed:\n%s", string(output))
	require.GreaterOrEqual(t, int(attempts.Load()), 2, "expected flaky proxy to observe at least 2 attempts (429 + retry)")
}
