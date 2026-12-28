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

	// Because the source spec already defines root `tags`, the overlay must emit
	// a preceding `remove: true` action on `$['tags']` before updating `$`.
	require.GreaterOrEqual(t, len(res.Overlay.Actions), 2)
	assert.Equal(t, "$['tags']", res.Overlay.Actions[0].Target)
	assert.True(t, res.Overlay.Actions[0].Remove)
	assert.Equal(t, "$", res.Overlay.Actions[1].Target)

	merged, err := ApplyToMap(rawJSON, res.Overlay)
	require.NoError(t, err)

	// 1. Verify root nested OAS 3.2 tags + custom "health" tag preserved without duplication.
	rawTags, ok := merged["tags"].([]any)
	require.True(t, ok)
	tagsByName := map[string]map[string]any{}
	healthCount := 0
	for _, item := range rawTags {
		m := item.(map[string]any)
		name := m["name"].(string)
		if name == "health" {
			healthCount++
		}
		tagsByName[name] = m
	}
	assert.Equal(t, 1, healthCount, "existing custom tag must not be duplicated")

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

	// Deterministic x-order decoded as exact int64: path (1) -> required display_name (2) -> optional api_secret (3), slug (4) -> etag (5).
	assert.Equal(t, int64(1), pubProps["path"].(map[string]any)["x-order"])
	assert.Equal(t, int64(2), pubProps["display_name"].(map[string]any)["x-order"])
	assert.Equal(t, int64(5), pubProps["etag"].(map[string]any)["x-order"])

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

	// Root x-tagGroups groups Publishers -> [publisher, book, book-edition],
	// Operations -> [operation], and preserves non-AEP custom tags in "Other".
	rawGroups, ok := merged["x-tagGroups"].([]any)
	require.True(t, ok)
	groupsByName := map[string][]any{}
	for _, item := range rawGroups {
		m := item.(map[string]any)
		groupsByName[m["name"].(string)] = m["tags"].([]any)
	}
	assert.Equal(t, []any{"publisher", "book", "book-edition"}, groupsByName["Publishers"])
	assert.Equal(t, []any{"operation"}, groupsByName["Operations"])
	assert.Equal(t, []any{"health"}, groupsByName["Other"])

	// Operation tags in OAS 3.1 mode must NOT include OAS 3.2 badge tags,
	// while x-badges is still emitted.
	paths := merged["paths"].(map[string]any)
	createBook := paths["/publishers/{publisher_id}/books"].(map[string]any)["post"].(map[string]any)
	assert.Equal(t, []any{"book"}, createBook["tags"])
	assert.NotEmpty(t, createBook["x-badges"])
}

func TestOAS31OperationParentedResourceNotDropped(t *testing.T) {
	spec := &model.Spec{
		Name:    "Test API",
		Version: "1.0.0",
		Resources: []*model.Resource{
			{
				Singular:    "operation",
				Plural:      "operations",
				IsOperation: true,
				Patterns:    []model.Pattern{{Template: "operations/{operation_id}"}},
			},
			{
				Singular: "audit-log",
				Plural:   "audit-logs",
				Parents:  []string{"operation"},
				Patterns: []model.Pattern{{Template: "operations/{operation_id}/audit-logs/{audit_log_id}"}},
			},
		},
	}
	rawJSON := []byte(`{"openapi":"3.1.0","info":{"title":"Test API","version":"1.0.0"},"paths":{}}`)

	res, err := Generate(spec, rawJSON, Options{OASVersion: OASVersion31})
	require.NoError(t, err)

	merged, err := ApplyToMap(rawJSON, res.Overlay)
	require.NoError(t, err)

	rawGroups := merged["x-tagGroups"].([]any)
	var allGrouped []string
	for _, g := range rawGroups {
		for _, tag := range g.(map[string]any)["tags"].([]any) {
			allGrouped = append(allGrouped, tag.(string))
		}
	}
	assert.Contains(t, allGrouped, "audit-log", "operation-parented resource must remain visible in x-tagGroups")
	assert.Contains(t, allGrouped, "operation")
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

	// True idempotency: zero actions emitted and no invalid `actions: []` YAML serialized.
	assert.Empty(t, second.Overlay.Actions)
	assert.False(t, second.HasActions())
	assert.Nil(t, second.OverlayYAML)

	// Applying the second overlay yields identical merged YAML.
	mergedFirstYAML, err := Apply(rawJSON, first.Overlay)
	require.NoError(t, err)
	mergedSecondYAML, err := Apply(mergedJSON, second.Overlay)
	require.NoError(t, err)
	assert.Equal(t, string(mergedFirstYAML), string(mergedSecondYAML))
}

func TestPreservesAuthorTagMetadataBadgeExtraFieldsAndPropertyAnnotations(t *testing.T) {
	customSpec := `
openapi: "3.1.0"
info:
  title: Custom API
  version: "1.0.0"
servers:
  - url: https://api.example.com
tags:
  - name: publisher
    x-displayName: Author Publishers
    summary: Author Publishers Summary
    externalDocs:
      url: https://docs.example.com/publishers
      description: Publisher guide
    x-custom-tag-ext: keep-me
paths:
  /publishers/{publisher_id}:
    patch:
      tags:
        - custom-group
      x-badges:
        - name: Beta
          color: gray
          x-tooltip: Early access endpoint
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
components:
  schemas:
    publisher:
      type: object
      x-aep-resource:
        type: bookstore.example.com/publisher
        singular: publisher
        plural: publishers
        patterns:
          - publishers/{publisher_id}
      properties:
        path:
          type: string
          readOnly: true
          x-order: 99
        slug:
          type: string
          x-order: 50
          x-badges:
            - name: Indexed
              color: teal
              x-icon: search
          x-aep-field:
            behavior:
              - IMMUTABLE
        created_at:
          type: string
          readOnly: true
          x-aep-field:
            behavior:
              - OUTPUT_ONLY
              - IMMUTABLE
        api_secret:
          type: string
          x-sensitive-data: false
          x-aep-field:
            behavior:
              - INPUT_ONLY
        internal_note:
          type: string
          readOnly: false
          x-aep-field:
            behavior:
              - OUTPUT_ONLY
`
	spec, rawJSON := loadTestSpec(t, customSpec, loader.Options{})
	res, err := Generate(spec, rawJSON, Options{OASVersion: OASVersion32})
	require.NoError(t, err)

	// Preceding `remove: true` actions must exist for rewritten existing arrays.
	targetsRemoved := map[string]bool{}
	for _, act := range res.Overlay.Actions {
		if act.Remove {
			targetsRemoved[act.Target] = true
		}
	}
	assert.True(t, targetsRemoved["$['tags']"])
	assert.True(t, targetsRemoved["$['paths']['/publishers/{publisher_id}']['patch']['tags']"])
	assert.True(t, targetsRemoved["$['paths']['/publishers/{publisher_id}']['patch']['x-badges']"])
	assert.True(t, targetsRemoved["$['components']['schemas']['publisher']['properties']['slug']['x-badges']"])

	merged, err := ApplyToMap(rawJSON, res.Overlay)
	require.NoError(t, err)

	// Author metadata on existing `publisher` root tag is preserved.
	var pubTag map[string]any
	for _, item := range merged["tags"].([]any) {
		m := item.(map[string]any)
		if m["name"] == "publisher" {
			pubTag = m
		}
	}
	require.NotNil(t, pubTag)
	assert.Equal(t, "Author Publishers", pubTag["x-displayName"])
	assert.Equal(t, "Author Publishers Summary", pubTag["summary"])
	assert.Equal(t, "keep-me", pubTag["x-custom-tag-ext"])
	extDocs := pubTag["externalDocs"].(map[string]any)
	assert.Equal(t, "https://docs.example.com/publishers", extDocs["url"])

	// Operation tags preserved without duplication; existing x-badges extra fields preserved.
	patchOp := merged["paths"].(map[string]any)["/publishers/{publisher_id}"].(map[string]any)["patch"].(map[string]any)
	assert.Equal(t, []any{"custom-group", "publisher", badgeTagETag}, patchOp["tags"])
	// PATCH with application/json (not application/merge-patch+json) uses accurate callout.
	assert.Contains(t, patchOp["description"], "Partial Update (AEP-134)")
	assert.NotContains(t, patchOp["description"], "application/merge-patch+json")

	opBadges := patchOp["x-badges"].([]any)
	require.Len(t, opBadges, 2)
	assert.Equal(t, "Beta", opBadges[0].(map[string]any)["name"])
	assert.Equal(t, "Early access endpoint", opBadges[0].(map[string]any)["x-tooltip"])
	assert.Equal(t, "ETag", opBadges[1].(map[string]any)["name"])

	// Explicit author property annotations preserved.
	props := merged["components"].(map[string]any)["schemas"].(map[string]any)["publisher"].(map[string]any)["properties"].(map[string]any)
	assert.Equal(t, int64(99), props["path"].(map[string]any)["x-order"])
	assert.Equal(t, int64(50), props["slug"].(map[string]any)["x-order"])
	assert.Equal(t, false, props["api_secret"].(map[string]any)["x-sensitive-data"])
	assert.Equal(t, false, props["internal_note"].(map[string]any)["readOnly"])

	// Existing property x-badges extra fields preserved alongside Immutable badge.
	slugBadges := props["slug"].(map[string]any)["x-badges"].([]any)
	require.Len(t, slugBadges, 2)
	assert.Equal(t, "Indexed", slugBadges[0].(map[string]any)["name"])
	assert.Equal(t, "search", slugBadges[0].(map[string]any)["x-icon"])
	assert.Equal(t, "Immutable", slugBadges[1].(map[string]any)["name"])

	// ReadOnly + Immutable field (`created_at`) does not receive Immutable badge or note.
	assert.NotContains(t, props["created_at"].(map[string]any), "x-badges")
	assert.NotContains(t, stringVal(props["created_at"].(map[string]any)["description"]), "Immutable after creation")
}

func TestResolveResourceReferenceVariantsAndCrossService(t *testing.T) {
	refSpec := `
openapi: "3.1.0"
info:
  title: Bookstore API
  version: "1.0.0"
servers:
  - url: https://bookstore.example.com
paths:
  /publishers/{publisher_id}:
    get:
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/publisher"
  /publishers/{publisher_id}/books/{book_id}/editions/{book_edition_id}:
    get:
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/book_edition"
components:
  schemas:
    publisher:
      type: object
      x-aep-resource:
        type: bookstore.example.com/publisher
        singular: publisher
        plural: publishers
        patterns:
          - publishers/{publisher_id}
      properties:
        path: { type: string, readOnly: true }
        pascal_edition_ref:
          type: string
          x-aep-field:
            resource_reference:
              - bookstore.example.com/BookEdition
        snake_edition_ref:
          type: string
          x-aep-field:
            resource_reference:
              - bookstore.example.com/book_edition
        external_publisher_ref:
          type: string
          x-aep-field:
            resource_reference:
              - other-service.example.com/publisher
    book_edition:
      type: object
      x-aep-resource:
        type: bookstore.example.com/book-edition
        singular: book-edition
        plural: book-editions
        patterns:
          - publishers/{publisher_id}/books/{book_id}/editions/{book_edition_id}
      properties:
        path: { type: string, readOnly: true }
`
	spec, rawJSON := loadTestSpec(t, refSpec, loader.Options{})
	res, err := Generate(spec, rawJSON, Options{OASVersion: OASVersion32})
	require.NoError(t, err)

	merged, err := ApplyToMap(rawJSON, res.Overlay)
	require.NoError(t, err)

	props := merged["components"].(map[string]any)["schemas"].(map[string]any)["publisher"].(map[string]any)["properties"].(map[string]any)
	// PascalCase and snake_case local references resolve to local book-edition pattern.
	assert.Contains(t, props["pascal_edition_ref"].(map[string]any)["description"], "`bookstore.example.com/BookEdition` (`publishers/{publisher_id}/books/{book_id}/editions/{book_edition_id}`)")
	assert.Contains(t, props["snake_edition_ref"].(map[string]any)["description"], "`bookstore.example.com/book_edition` (`publishers/{publisher_id}/books/{book_id}/editions/{book_edition_id}`)")
	// Cross-service reference does NOT falsely resolve to local publishers/{publisher_id}.
	extDesc := props["external_publisher_ref"].(map[string]any)["description"].(string)
	assert.Contains(t, extDesc, "`other-service.example.com/publisher`")
	assert.NotContains(t, extDesc, "publishers/{publisher_id}")
}

func TestDisableFlagsAndPathPrefix(t *testing.T) {
	prefixedYAML := strings.ReplaceAll(richBookstoreOpenAPI, "\n  /", "\n  /v1/")
	spec, rawJSON := loadTestSpec(t, prefixedYAML, loader.Options{PathPrefix: "/v1"})

	res, err := Generate(spec, rawJSON, Options{
		OASVersion:               OASVersion32,
		PathPrefix:               "v1/", // unnormalized input should normalize cleanly to "/v1"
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

func TestApplyUnmatchedTargetsAreNoOpAndLargeIntsPreserved(t *testing.T) {
	base := []byte(`{
		"openapi": "3.1.0",
		"info": {"title": "Numeric Test", "version": "1.0.0"},
		"components": {
			"schemas": {
				"limit": {
					"type": "integer",
					"maximum": 1000000,
					"x-big-id": 9007199254740993
				}
			}
		}
	}`)

	doc := &Document{
		Overlay: SpecVersion,
		Info:    Info{Title: "No-op & Int Test", Version: "1.0.0"},
		Actions: []Action{
			// Unmatched target must be a no-op and must NOT fabricate ghost paths/objects.
			{
				Target: "$['paths']['/does/not/exist']['get']",
				Update: map[string]any{"summary": "Should not appear"},
			},
			{
				Target: "$['info']",
				Update: map[string]any{"x-count": int64(2000000)},
			},
		},
	}

	mergedMap, err := ApplyToMap(base, doc)
	require.NoError(t, err)
	assert.NotContains(t, mergedMap, "paths", "unmatched target must not fabricate missing objects")

	limitSchema := mergedMap["components"].(map[string]any)["schemas"].(map[string]any)["limit"].(map[string]any)
	assert.Equal(t, int64(1000000), limitSchema["maximum"])
	assert.Equal(t, int64(9007199254740993), limitSchema["x-big-id"])

	outYAML, err := Apply(base, doc)
	require.NoError(t, err)
	yamlStr := string(outYAML)
	assert.Contains(t, yamlStr, "maximum: 1000000")
	assert.Contains(t, yamlStr, "x-big-id: 9007199254740993")
	assert.Contains(t, yamlStr, "x-count: 2000000")
	assert.NotContains(t, yamlStr, "e+06")
}

func TestApplyRemoveAndRFC9535JSONPathParsing(t *testing.T) {
	segs, err := parseJSONPath("$['paths']['/publishers/{publisher_id}/books/{book_id}:archive']['post']")
	require.NoError(t, err)
	assert.Equal(t, []pathSegment{
		keySeg("paths"),
		keySeg("/publishers/{publisher_id}/books/{book_id}:archive"),
		keySeg("post"),
	}, segs)

	dotSegs, err := parseJSONPath("$.info.title")
	require.NoError(t, err)
	assert.Equal(t, []pathSegment{keySeg("info"), keySeg("title")}, dotSegs)

	// Array index selectors (used for inline allOf branches).
	idxSegs, err := parseJSONPath("$['components']['schemas']['book']['allOf'][1]['properties']['title']")
	require.NoError(t, err)
	assert.Equal(t, []pathSegment{
		keySeg("components"),
		keySeg("schemas"),
		keySeg("book"),
		keySeg("allOf"),
		indexSeg(1),
		keySeg("properties"),
		keySeg("title"),
	}, idxSegs)

	// RFC 9535 control character escaping round-trip.
	weirdKey := "line1\nline2\tcol\r\b\f\x07'slash\\"
	encoded := jsonPath("paths", weirdKey)
	assert.NotContains(t, encoded, "\n")
	assert.NotContains(t, encoded, "\t")
	assert.Contains(t, encoded, `\u0007`)
	decoded, err := parseJSONPath(encoded)
	require.NoError(t, err)
	assert.Equal(t, []pathSegment{keySeg("paths"), keySeg(weirdKey)}, decoded)

	// RFC 9535 \uXXXX and UTF-16 surrogate pair unescaping.
	unicodeSegs, err := parseJSONPath(`$['\u002frocket']['\ud83d\ude80']`)
	require.NoError(t, err)
	assert.Equal(t, []pathSegment{keySeg("/rocket"), keySeg("🚀")}, unicodeSegs)

	// Strict dot-member and index validation rejects invalid expressions.
	for _, bad := range []string{
		"paths.foo",
		"$.x-badges",
		"$.123abc",
		"$['unterminated",
		"$['bad\\qescape']",
		"$['raw\nnewline']",
		"$['unpaired\\ud83d']",
		"$[01]",
		"$[-1]",
	} {
		_, err := parseJSONPath(bad)
		assert.Error(t, err, "expected error for invalid JSONPath %q", bad)
	}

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

func TestAllOfSchemaPropertyAnnotations(t *testing.T) {
	allOfSpec := `
openapi: "3.1.0"
info:
  title: Composed Bookstore
  version: "1.0.0"
servers:
  - url: https://bookstore.example.com
paths:
  /publishers/{publisher_id}:
    get:
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/publisher"
  /publishers/{publisher_id}/books/{book_id}:
    get:
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/book"
components:
  schemas:
    BaseResource:
      type: object
      properties:
        path:
          type: string
          x-aep-field:
            behavior:
              - OUTPUT_ONLY
    BookExtra:
      type: object
      properties:
        secret_key:
          type: string
          x-aep-field:
            behavior:
              - INPUT_ONLY
    publisher:
      x-aep-resource:
        type: bookstore.example.com/publisher
        singular: publisher
        plural: publishers
        patterns:
          - publishers/{publisher_id}
      allOf:
        - $ref: "#/components/schemas/BaseResource"
        - type: object
          properties:
            display_name:
              type: string
    book:
      x-aep-resource:
        type: bookstore.example.com/book
        singular: book
        plural: books
        parents:
          - publisher
        patterns:
          - publishers/{publisher_id}/books/{book_id}
      allOf:
        - $ref: "#/components/schemas/BaseResource"
        - $ref: "#/components/schemas/BookExtra"
        - type: object
          properties:
            slug:
              type: string
              x-aep-field:
                behavior:
                  - IMMUTABLE
`
	spec, rawJSON := loadTestSpec(t, allOfSpec, loader.Options{})
	res, err := Generate(spec, rawJSON, Options{OASVersion: OASVersion32})
	require.NoError(t, err)
	require.True(t, res.HasActions())

	// Shared BaseResource.path should only be targeted once (deduplicated).
	basePathCount := 0
	for _, act := range res.Overlay.Actions {
		if act.Target == "$['components']['schemas']['BaseResource']['properties']['path']" {
			basePathCount++
		}
	}
	assert.Equal(t, 1, basePathCount)

	merged, err := ApplyToMap(rawJSON, res.Overlay)
	require.NoError(t, err)

	schemas := merged["components"].(map[string]any)["schemas"].(map[string]any)

	// Shared BaseResource gets behavior annotation (readOnly) without conflicting resource-specific x-order.
	basePathProp := schemas["BaseResource"].(map[string]any)["properties"].(map[string]any)["path"].(map[string]any)
	assert.Equal(t, true, basePathProp["readOnly"])
	assert.NotContains(t, basePathProp, "x-order")

	// Non-shared $ref schema (BookExtra) gets both behavior annotations AND x-order.
	secretProp := schemas["BookExtra"].(map[string]any)["properties"].(map[string]any)["secret_key"].(map[string]any)
	assert.Equal(t, true, secretProp["writeOnly"])
	assert.Equal(t, true, secretProp["x-sensitive-data"])
	assert.Contains(t, secretProp, "x-order")

	// Inline allOf[2] property on book (`slug`) gets Immutable badge, note, and x-order.
	bookAllOf := schemas["book"].(map[string]any)["allOf"].([]any)
	slugProp := bookAllOf[2].(map[string]any)["properties"].(map[string]any)["slug"].(map[string]any)
	assert.Contains(t, slugProp["description"], "Immutable after creation (AEP-203).")
	assert.NotEmpty(t, slugProp["x-badges"])
	assert.Contains(t, slugProp, "x-order")

	// Re-running on merged spec is idempotent (0 actions, nil OverlayYAML).
	mergedJSON, err := json.Marshal(merged)
	require.NoError(t, err)
	second, err := Generate(spec, mergedJSON, Options{OASVersion: OASVersion32})
	require.NoError(t, err)
	assert.False(t, second.HasActions())
	assert.Nil(t, second.OverlayYAML)
}

func TestInvalidOASVersionReturnsError(t *testing.T) {
	spec, rawJSON := loadTestSpec(t, richBookstoreOpenAPI, loader.Options{})
	_, err := Generate(spec, rawJSON, Options{OASVersion: "2.0"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported --oas-version")
}
