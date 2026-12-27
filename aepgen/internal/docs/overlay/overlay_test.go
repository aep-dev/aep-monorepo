package overlay

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/loader"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/ghodss/yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const richBookstoreOpenAPI = `
openapi: "3.1.0"
info:
  title: Bookstore API
  version: "2.0.0"
servers:
  - url: https://bookstore.example.com
tags:
  - name: health
    description: Service health endpoints.
paths:
  /health:
    get:
      summary: Health check
      tags:
        - health
      responses:
        "200":
          description: OK
  /publishers:
    get:
      operationId: ListPublishers
      parameters:
        - name: max_page_size
          in: query
          schema: { type: integer }
        - name: page_token
          in: query
          schema: { type: string }
        - name: filter
          in: query
          schema: { type: string }
        - name: order_by
          in: query
          schema: { type: string }
        - name: skip
          in: query
          schema: { type: integer }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                type: object
                properties:
                  results:
                    type: array
                    items:
                      $ref: "#/components/schemas/publisher"
                  next_page_token:
                    type: string
                  unreachable:
                    type: array
                    items: { type: string }
    post:
      operationId: CreatePublisher
      parameters:
        - name: id
          in: query
          schema: { type: string }
        - name: request_id
          in: query
          schema: { type: string }
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/publisher"
      responses:
        "201":
          description: Created
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/publisher"
  /publishers/{publisher_id}:
    get:
      summary: Custom Get Publisher Title
      description: Fetches a single publisher record.
      operationId: GetPublisher
      parameters:
        - name: publisher_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/publisher"
    patch:
      description: Updates a publisher.
      operationId: UpdatePublisher
      parameters:
        - name: publisher_id
          in: path
          required: true
          schema: { type: string }
        - name: If-Match
          in: header
          schema: { type: string }
      requestBody:
        required: true
        content:
          application/merge-patch+json:
            schema:
              $ref: "#/components/schemas/publisher"
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/publisher"
    put:
      operationId: ApplyPublisher
      parameters:
        - name: publisher_id
          in: path
          required: true
          schema: { type: string }
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/publisher"
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/publisher"
    delete:
      operationId: DeletePublisher
      parameters:
        - name: publisher_id
          in: path
          required: true
          schema: { type: string }
        - name: force
          in: query
          schema: { type: boolean }
      responses:
        "204":
          description: Deleted
  /publishers/{publisher_id}/books:
    post:
      operationId: CreateBook
      x-aep-long-running-operation:
        response:
          schema:
            $ref: "#/components/schemas/book"
        metadata:
          schema:
            $ref: "#/components/schemas/BookOperationMetadata"
      parameters:
        - name: publisher_id
          in: path
          required: true
          schema: { type: string }
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/book"
      responses:
        "200":
          description: LRO started
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/operation"
  /publishers/{publisher_id}/books/{book_id}:
    get:
      operationId: GetBook
      parameters:
        - name: publisher_id
          in: path
          required: true
          schema: { type: string }
        - name: book_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/book"
    patch:
      operationId: UpdateBook
      parameters:
        - name: publisher_id
          in: path
          required: true
          schema: { type: string }
        - name: book_id
          in: path
          required: true
          schema: { type: string }
      requestBody:
        required: true
        content:
          application/merge-patch+json:
            schema:
              $ref: "#/components/schemas/book"
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/book"
  /publishers/{publisher_id}/books/{book_id}:archive:
    post:
      operationId: ArchiveBook
      parameters:
        - name: publisher_id
          in: path
          required: true
          schema: { type: string }
        - name: book_id
          in: path
          required: true
          schema: { type: string }
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                reason:
                  type: string
      responses:
        "200":
          description: Archived
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/book"
  /publishers/{publisher_id}/books/{book_id}/editions/{book_edition_id}:
    get:
      operationId: GetBookEdition
      parameters:
        - name: publisher_id
          in: path
          required: true
          schema: { type: string }
        - name: book_id
          in: path
          required: true
          schema: { type: string }
        - name: book_edition_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/book-edition"
  /operations/{operation_id}:
    get:
      operationId: GetOperation
      parameters:
        - name: operation_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/operation"
components:
  schemas:
    publisher:
      description: A publishing house.
      type: object
      x-aep-resource:
        type: bookstore.example.com/publisher
        singular: publisher
        plural: publishers
        patterns:
          - publishers/{publisher_id}
      required:
        - display_name
      properties:
        path:
          type: string
          readOnly: true
        display_name:
          type: string
        slug:
          type: string
          x-aep-field:
            behavior:
              - IMMUTABLE
        api_secret:
          type: string
          x-aep-field:
            behavior:
              - INPUT_ONLY
        etag:
          type: string
          readOnly: true
    book:
      description: A published book.
      type: object
      x-aep-resource:
        type: bookstore.example.com/book
        singular: book
        plural: books
        parents:
          - publisher
        patterns:
          - publishers/{publisher_id}/books/{book_id}
      required:
        - title
      properties:
        path:
          type: string
          readOnly: true
        title:
          type: string
        isbn:
          type: string
          x-aep-field:
            behavior:
              - IMMUTABLE
        recommended_by:
          type: string
          x-aep-field:
            resource_reference:
              - bookstore.example.com/publisher
    book-edition:
      type: object
      x-aep-resource:
        type: bookstore.example.com/book-edition
        singular: book-edition
        plural: book-editions
        parents:
          - book
        patterns:
          - publishers/{publisher_id}/books/{book_id}/editions/{book_edition_id}
      properties:
        path:
          type: string
          readOnly: true
        display_name:
          type: string
    BookOperationMetadata:
      type: object
      properties:
        progress:
          type: integer
    operation:
      type: object
      x-aep-resource:
        type: aep.dev/operation
        singular: operation
        plural: operations
        patterns:
          - operations/{operation_id}
      properties:
        path:
          type: string
          readOnly: true
        done:
          type: boolean
`

func loadTestSpec(t *testing.T, rawYAML string, opts loader.Options) (*model.Spec, []byte) {
	t.Helper()
	loaded, err := loader.LoadBytes([]byte(rawYAML), "test.yaml", opts)
	require.NoError(t, err)
	spec, err := model.Lower(loaded.API, loaded.OpenAPI)
	require.NoError(t, err)
	rawJSON, err := loaded.OpenAPIJSON()
	require.NoError(t, err)
	return spec, rawJSON
}

func TestGenerateOAS32AndApply(t *testing.T) {
	spec, rawJSON := loadTestSpec(t, richBookstoreOpenAPI, loader.Options{})

	res, err := Generate(spec, rawJSON, Options{OASVersion: OASVersion32})
	require.NoError(t, err)
	require.NotNil(t, res.Overlay)
	assert.Equal(t, SpecVersion, res.Overlay.Overlay)
	assert.Equal(t, "Bookstore API — AEP Documentation Overlay", res.Overlay.Info.Title)
	assert.Equal(t, "2.0.0", res.Overlay.Info.Version)
	assert.NotEmpty(t, res.OverlayYAML)

	merged, err := ApplyToMap(rawJSON, res.Overlay)
	require.NoError(t, err)

	// 1. Verify root nested OAS 3.2 tags + custom "health" tag preserved.
	rawTags, ok := merged["tags"].([]any)
	require.True(t, ok)
	tagsByName := map[string]map[string]any{}
	for _, item := range rawTags {
		m := item.(map[string]any)
		tagsByName[m["name"].(string)] = m
	}

	require.Contains(t, tagsByName, "publisher")
	assert.Equal(t, "Publishers", tagsByName["publisher"]["summary"])
	assert.Equal(t, "Publishers", tagsByName["publisher"]["x-displayName"])
	assert.Equal(t, "nav", tagsByName["publisher"]["kind"])
	assert.NotContains(t, tagsByName["publisher"], "parent")
	assert.Contains(t, tagsByName["publisher"]["description"], "Resource pattern: `publishers/{publisher_id}`")

	require.Contains(t, tagsByName, "book")
	assert.Equal(t, "publisher", tagsByName["book"]["parent"])
	assert.Equal(t, "Books", tagsByName["book"]["summary"])
	assert.Contains(t, tagsByName["book"]["description"], "Parent resource: `publisher`")

	require.Contains(t, tagsByName, "book-edition")
	assert.Equal(t, "book", tagsByName["book-edition"]["parent"])
	assert.Equal(t, "Book Editions", tagsByName["book-edition"]["summary"])

	require.Contains(t, tagsByName, "operation")
	assert.Equal(t, "Long-Running Operations", tagsByName["operation"]["summary"])

	// Badge tags declared because used by operations.
	assert.Equal(t, "badge", tagsByName[badgeTagLongRunning]["kind"])
	assert.Equal(t, "badge", tagsByName[badgeTagCustomMethod]["kind"])
	assert.Equal(t, "badge", tagsByName[badgeTagIdempotent]["kind"])
	assert.Equal(t, "badge", tagsByName[badgeTagETag]["kind"])

	// Existing custom non-AEP tag preserved.
	require.Contains(t, tagsByName, "health")
	assert.Equal(t, "Service health endpoints.", tagsByName["health"]["description"])

	// OAS 3.2 mode does not emit x-tagGroups.
	assert.NotContains(t, merged, "x-tagGroups")

	// 2. Verify operation enrichments & non-destructive preservation.
	paths := merged["paths"].(map[string]any)

	// Author-written summary on GetPublisher must be preserved!
	getPub := paths["/publishers/{publisher_id}"].(map[string]any)["get"].(map[string]any)
	assert.Equal(t, "Custom Get Publisher Title", getPub["summary"])
	assert.Equal(t, "Fetches a single publisher record.", getPub["description"])
	assert.Equal(t, []any{"publisher"}, getPub["tags"])

	// Non-AEP /health operation untouched.
	healthOp := paths["/health"].(map[string]any)["get"].(map[string]any)
	assert.Equal(t, "Health check", healthOp["summary"])
	assert.Equal(t, []any{"health"}, healthOp["tags"])

	// ListPublishers: summary + pagination/filter/order_by/skip/unreachable callout.
	listPub := paths["/publishers"].(map[string]any)["get"].(map[string]any)
	assert.Equal(t, "List Publishers", listPub["summary"])
	assert.Contains(t, listPub["description"], "Pagination (AEP-158)")
	assert.Contains(t, listPub["description"], "`filter`")
	assert.Contains(t, listPub["description"], "`order_by`")
	assert.Contains(t, listPub["description"], "`skip`")
	assert.Contains(t, listPub["description"], "`unreachable`")

	// CreatePublisher: user-settable id + request_id idempotency callouts + Idempotent badge.
	createPub := paths["/publishers"].(map[string]any)["post"].(map[string]any)
	assert.Equal(t, "Create Publisher", createPub["summary"])
	assert.Contains(t, createPub["description"], "Client-Specified ID (AEP-133)")
	assert.Contains(t, createPub["description"], "Idempotency (AEP-155)")
	assert.Contains(t, createPub["tags"], badgeTagIdempotent)

	// UpdatePublisher: preserves original prose + Merge Patch + Immutable + If-Match callouts + ETag badge.
	patchPub := paths["/publishers/{publisher_id}"].(map[string]any)["patch"].(map[string]any)
	assert.Equal(t, "Update Publisher", patchPub["summary"])
	assert.True(t, strings.HasPrefix(patchPub["description"].(string), "Updates a publisher."))
	assert.Contains(t, patchPub["description"], "JSON Merge Patch (AEP-134)")
	assert.Contains(t, patchPub["description"], "`slug`")
	assert.Contains(t, patchPub["description"], "Optimistic Concurrency (AEP-154)")
	assert.Contains(t, patchPub["tags"], badgeTagETag)

	// DeletePublisher: Force delete callout.
	delPub := paths["/publishers/{publisher_id}"].(map[string]any)["delete"].(map[string]any)
	assert.Equal(t, "Delete Publisher", delPub["summary"])
	assert.Contains(t, delPub["description"], "Force Delete (AEP-135)")

	// CreateBook (LRO): resolves response & metadata types + Long-Running badge.
	createBook := paths["/publishers/{publisher_id}/books"].(map[string]any)["post"].(map[string]any)
	assert.Equal(t, "Create Book", createBook["summary"])
	assert.Contains(t, createBook["description"], "Long-Running Operation (AEP-151)")
	assert.Contains(t, createBook["description"], "GET /operations/{operation_id}")
	assert.Contains(t, createBook["description"], "Resolves to `book` (metadata: `BookOperationMetadata`)")
	assert.Contains(t, createBook["tags"], badgeTagLongRunning)

	// ArchiveBook (Custom method): summary + Custom Method badge.
	archiveBook := paths["/publishers/{publisher_id}/books/{book_id}:archive"].(map[string]any)["post"].(map[string]any)
	assert.Equal(t, "Archive Book", archiveBook["summary"])
	assert.Contains(t, archiveBook["tags"], badgeTagCustomMethod)

	// 3. Verify schema property annotations.
	schemas := merged["components"].(map[string]any)["schemas"].(map[string]any)
	pubProps := schemas["publisher"].(map[string]any)["properties"].(map[string]any)

	// Deterministic x-order: path (1) -> required display_name (2) -> optional api_secret (3), slug (4) -> etag (5).
	assert.Equal(t, float64(1), pubProps["path"].(map[string]any)["x-order"])
	assert.Equal(t, float64(2), pubProps["display_name"].(map[string]any)["x-order"])
	assert.Equal(t, float64(5), pubProps["etag"].(map[string]any)["x-order"])

	// INPUT_ONLY -> writeOnly + x-sensitive-data.
	assert.Equal(t, true, pubProps["api_secret"].(map[string]any)["writeOnly"])
	assert.Equal(t, true, pubProps["api_secret"].(map[string]any)["x-sensitive-data"])

	// IMMUTABLE -> description note + x-badges.
	assert.Contains(t, pubProps["slug"].(map[string]any)["description"], "Immutable after creation (AEP-203).")
	assert.NotEmpty(t, pubProps["slug"].(map[string]any)["x-badges"])

	// resource_reference -> cross-reference description with target pattern.
	bookProps := schemas["book"].(map[string]any)["properties"].(map[string]any)
	assert.Contains(t, bookProps["recommended_by"].(map[string]any)["description"], "`bookstore.example.com/publisher` (`publishers/{publisher_id}`)")
}

func TestGenerateOAS31CompatibilityMode(t *testing.T) {
	spec, rawJSON := loadTestSpec(t, richBookstoreOpenAPI, loader.Options{})

	res, err := Generate(spec, rawJSON, Options{OASVersion: OASVersion31})
	require.NoError(t, err)

	merged, err := ApplyToMap(rawJSON, res.Overlay)
	require.NoError(t, err)

	// Root tags must NOT include OAS 3.2-only fields (parent, summary, kind).
	rawTags := merged["tags"].([]any)
	for _, item := range rawTags {
		m := item.(map[string]any)
		assert.NotContains(t, m, "parent")
		assert.NotContains(t, m, "summary")
		assert.NotContains(t, m, "kind")
	}

	// Root x-tagGroups groups Publishers -> [publisher, book, book-edition] and Operations -> [operation].
	rawGroups, ok := merged["x-tagGroups"].([]any)
	require.True(t, ok)
	groupsByName := map[string][]any{}
	for _, item := range rawGroups {
		m := item.(map[string]any)
		groupsByName[m["name"].(string)] = m["tags"].([]any)
	}
	assert.Equal(t, []any{"publisher", "book", "book-edition"}, groupsByName["Publishers"])
	assert.Equal(t, []any{"operation"}, groupsByName["Operations"])

	// Operation tags in OAS 3.1 mode must NOT include OAS 3.2 badge tags,
	// while x-badges is still emitted.
	paths := merged["paths"].(map[string]any)
	createBook := paths["/publishers/{publisher_id}/books"].(map[string]any)["post"].(map[string]any)
	assert.Equal(t, []any{"book"}, createBook["tags"])
	assert.NotEmpty(t, createBook["x-badges"])
}

func TestGenerateIsIdempotentAfterApply(t *testing.T) {
	spec, rawJSON := loadTestSpec(t, richBookstoreOpenAPI, loader.Options{})

	first, err := Generate(spec, rawJSON, Options{OASVersion: OASVersion32})
	require.NoError(t, err)

	mergedMap, err := ApplyToMap(rawJSON, first.Overlay)
	require.NoError(t, err)
	mergedJSON, err := json.Marshal(mergedMap)
	require.NoError(t, err)

	// Re-run overlay generation against the already-enriched spec.
	second, err := Generate(spec, mergedJSON, Options{OASVersion: OASVersion32})
	require.NoError(t, err)

	// Only the root tags action should remain (no duplicate operation or schema actions!).
	for _, act := range second.Overlay.Actions {
		assert.Equal(t, "$", act.Target, "expected zero redundant operation/schema actions on second run, got %s", act.Target)
	}

	// Applying the second overlay yields identical merged YAML.
	mergedFirstYAML, err := Apply(rawJSON, first.Overlay)
	require.NoError(t, err)
	mergedSecondYAML, err := Apply(mergedJSON, second.Overlay)
	require.NoError(t, err)
	assert.Equal(t, string(mergedFirstYAML), string(mergedSecondYAML))
}

func TestDisableFlagsAndPathPrefix(t *testing.T) {
	prefixedYAML := strings.ReplaceAll(richBookstoreOpenAPI, "\n  /", "\n  /v1/")
	spec, rawJSON := loadTestSpec(t, prefixedYAML, loader.Options{PathPrefix: "/v1"})

	res, err := Generate(spec, rawJSON, Options{
		OASVersion:               OASVersion32,
		PathPrefix:               "/v1",
		DisableBadges:            true,
		DisableDescriptions:      true,
		DisableSchemaAnnotations: true,
	})
	require.NoError(t, err)

	merged, err := ApplyToMap(rawJSON, res.Overlay)
	require.NoError(t, err)

	paths := merged["paths"].(map[string]any)
	createBook := paths["/v1/publishers/{publisher_id}/books"].(map[string]any)["post"].(map[string]any)
	assert.Equal(t, "Create Book", createBook["summary"])
	assert.Equal(t, []any{"book"}, createBook["tags"])
	assert.NotContains(t, createBook, "x-badges")
	assert.NotContains(t, createBook, "description")

	// Schema properties untouched when DisableSchemaAnnotations is set.
	schemas := merged["components"].(map[string]any)["schemas"].(map[string]any)
	pubProps := schemas["publisher"].(map[string]any)["properties"].(map[string]any)
	assert.NotContains(t, pubProps["path"].(map[string]any), "x-order")
}

func TestApplyRemoveAndJSONPathParsing(t *testing.T) {
	segs, err := parseJSONPath("$['paths']['/publishers/{publisher_id}/books/{book_id}:archive']['post']")
	require.NoError(t, err)
	assert.Equal(t, []string{"paths", "/publishers/{publisher_id}/books/{book_id}:archive", "post"}, segs)

	dotSegs, err := parseJSONPath("$.info.title")
	require.NoError(t, err)
	assert.Equal(t, []string{"info", "title"}, dotSegs)

	_, err = parseJSONPath("paths.foo")
	assert.Error(t, err)

	base := []byte(`{"openapi":"3.1.0","info":{"title":"Test","x-drop":"bye"}}`)
	outYAML, err := Apply(base, &Document{
		Overlay: SpecVersion,
		Info:    Info{Title: "Drop", Version: "1.0.0"},
		Actions: []Action{
			{Target: "$['info']['x-drop']", Remove: true},
			{Target: "$['info']", Update: map[string]any{"summary": "Added"}},
		},
	})
	require.NoError(t, err)

	var roundTrip map[string]any
	jsonBytes, err := yaml.YAMLToJSON(outYAML)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(jsonBytes, &roundTrip))
	info := roundTrip["info"].(map[string]any)
	assert.NotContains(t, info, "x-drop")
	assert.Equal(t, "Added", info["summary"])
}

func TestInvalidOASVersionReturnsError(t *testing.T) {
	spec, rawJSON := loadTestSpec(t, richBookstoreOpenAPI, loader.Options{})
	_, err := Generate(spec, rawJSON, Options{OASVersion: "2.0"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported --oas-version")
}
