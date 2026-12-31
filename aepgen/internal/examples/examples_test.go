package examples_test

import (
	"encoding/json"
	"testing"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/diagnostics"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/examples"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/loader"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/ghodss/yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const bookstoreWithExamplesYAML = `
openapi: "3.1.0"
info:
  title: Bookstore API
  version: "1.0.0"
servers:
  - url: https://bookstore.example.com
security:
  - bearerAuth: []
paths:
  /publishers:
    get:
      operationId: ListPublishers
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
    post:
      operationId: CreatePublisher
      parameters:
        - name: id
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
    delete:
      operationId: DeletePublisher
      parameters:
        - name: publisher_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "204":
          description: No Content
  /publishers/{publisher_id}/books:
    get:
      operationId: ListBooks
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
                type: object
                properties:
                  results:
                    type: array
                    items:
                      $ref: "#/components/schemas/book"
                  next_page_token:
                    type: string
    post:
      operationId: CreateBook
      parameters:
        - name: publisher_id
          in: path
          required: true
          schema: { type: string }
        - name: id
          in: query
          schema: { type: string }
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/book"
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/book"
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
            examples:
              reprice:
                $ref: "#/components/examples/BookRepricePatch"
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/book"
    put:
      operationId: ApplyBook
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
          application/json:
            schema:
              $ref: "#/components/schemas/book"
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/book"
    delete:
      operationId: DeleteBook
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
        "204":
          description: No Content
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
        required: true
        content:
          application/json:
            schema:
              type: object
              properties:
                reason:
                  type: string
                force:
                  type: boolean
            examples:
              outOfPrint:
                $ref: "#/components/examples/ArchiveBookRequest"
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                type: object
                properties:
                  archived:
                    type: boolean
components:
  securitySchemes:
    bearerAuth:
      type: http
      scheme: bearer
  examples:
    BookRepricePatch:
      value:
        price_cents: 1999
        subtitle: null
    ArchiveBookRequest:
      value:
        reason: "Out of print"
        force: true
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
        etag:
          type: string
          readOnly: true
        description:
          type: string
        founded_year:
          type: integer
          format: int64
          x-aep-field:
            behavior:
              - IMMUTABLE
        tagline:
          type: string
      examples:
        - path: publishers/penguin
          etag: 'W/"pub-1"'
          description: "Penguin Random House"
          founded_year: 1935000001
          tagline: "Books for everyone"
        - path: publishers/penguin
          etag: 'W/"pub-2"'
          description: "Penguin Random House Global"
          founded_year: 1935000001
          tagline: null
    book:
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
        subtitle:
          type: string
        price_cents:
          type: integer
          format: int32
        status:
          type: string
          enum:
            - ACTIVE
            - ARCHIVED
        tags:
          type: array
          items:
            type: string
        metadata:
          type: object
          additionalProperties:
            type: string
        author:
          type: object
          properties:
            name:
              type: string
            born_year:
              type: integer
              format: int32
      examples:
        - path: publishers/penguin/books/dune
          title: "Dune"
          subtitle: "Deluxe Edition"
          price_cents: 2499
          status: ACTIVE
          tags:
            - sci-fi
            - classic
          metadata:
            isbn: "978-0441172719"
          author:
            name: "Frank Herbert"
            born_year: 1920
        - path: publishers/penguin/books/foundation
          title: "Foundation"
          price_cents: 1899
          status: ACTIVE
`

func loadSpecAndOpenAPI(t *testing.T, yamlSpec string, opts loader.Options) (*model.Spec, *openapi.OpenAPI) {
	t.Helper()
	jsonBytes, err := yaml.YAMLToJSON([]byte(yamlSpec))
	require.NoError(t, err)
	loaded, err := loader.LoadBytes(jsonBytes, "test-spec.json", opts)
	require.NoError(t, err)
	spec, err := model.Lower(loaded.API, loaded.OpenAPI)
	require.NoError(t, err)
	oasDoc, err := loaded.OpenAPIDoc()
	require.NoError(t, err)
	return spec, oasDoc
}

func TestBuildBookstoreCatalogAndProjections(t *testing.T) {
	spec, oasDoc := loadSpecAndOpenAPI(t, bookstoreWithExamplesYAML, loader.Options{})
	catalog, err := examples.Build(spec, oasDoc, examples.BuildOptions{})
	require.NoError(t, err)
	assert.Empty(t, catalog.Diagnostics)

	// Publisher: 2-example same-path RFC 7396 diff + int64 precision + If-Match from etag.
	pubRes := catalog.ForResource("publisher")
	require.NotNil(t, pubRes)
	assert.Equal(t, "publishers/penguin", pubRes.PrimaryResourcePath)

	// ListPublishers deduplicates same-path Tier-2 PATCH example pairs.
	require.NotNil(t, pubRes.List)
	pubListResp := pubRes.List.ResponseBody.ToJSONValue().(map[string]any)
	pubResults := pubListResp["results"].([]any)
	require.Len(t, pubResults, 1, "expected ListPublishers to deduplicate same-path PATCH examples")
	assert.Equal(t, "publishers/penguin", pubResults[0].(map[string]any)["path"])

	// CreatePublisher: excludes readOnly (path, etag), includes ?id=penguin, preserves int64 >= 1e9.
	require.NotNil(t, pubRes.Create)
	assert.Equal(t, "/publishers", pubRes.Create.PathKey)
	assert.Equal(t, "post", pubRes.Create.HTTPMethod)
	assert.Equal(t, "201", pubRes.Create.ResponseStatus)
	require.Len(t, pubRes.Create.QueryArgs, 1)
	assert.Equal(t, "id", pubRes.Create.QueryArgs[0].Name)
	assert.Equal(t, "penguin", pubRes.Create.QueryArgs[0].Value.StringVal)

	createJSON := pubRes.Create.RequestBody.ToJSONValue().(map[string]any)
	assert.NotContains(t, createJSON, "path")
	assert.NotContains(t, createJSON, "etag")
	assert.Equal(t, "Penguin Random House", createJSON["description"])
	assert.Equal(t, int64(1935000001), createJSON["founded_year"])

	// UpdatePublisher: 2-example diff computes description update + tagline null clear,
	// omits immutable founded_year, sets If-Match header from etag, and merges FullResource.
	require.NotNil(t, pubRes.Update)
	assert.Equal(t, "application/merge-patch+json", pubRes.Update.ContentType)
	require.Len(t, pubRes.Update.Headers, 1)
	assert.Equal(t, "If-Match", pubRes.Update.Headers[0].Name)
	assert.Equal(t, `W/"pub-1"`, pubRes.Update.Headers[0].Value)

	patchJSON := pubRes.Update.RequestBody.ToJSONValue().(map[string]any)
	assert.Equal(t, "Penguin Random House Global", patchJSON["description"])
	assert.Contains(t, patchJSON, "tagline")
	assert.Nil(t, patchJSON["tagline"])
	assert.NotContains(t, patchJSON, "founded_year")

	// FullResource on UpdatePublisher has merged desired state (updated description, tagline cleared, immutable preserved).
	require.NotNil(t, pubRes.Update.FullResource)
	fullPubJSON := pubRes.Update.FullResource.ToJSONValue().(map[string]any)
	assert.Equal(t, "Penguin Random House Global", fullPubJSON["description"])
	assert.Equal(t, int64(1935000001), fullPubJSON["founded_year"])
	assert.NotContains(t, fullPubJSON, "tagline")

	// Book: nested parent path, explicit $ref PATCH example, enum, map, nested object, List multi-example.
	bookRes := catalog.ForResource("book")
	require.NotNil(t, bookRes)
	assert.Equal(t, "publishers/penguin/books/dune", bookRes.PrimaryResourcePath)

	// GetBook
	require.NotNil(t, bookRes.Get)
	assert.Equal(t, "publishers/penguin", bookRes.Get.ParentPath)
	assert.Equal(t, "dune", bookRes.Get.ResourceID)
	require.Len(t, bookRes.Get.ParentArgs, 1)
	assert.Equal(t, "publisher_id", bookRes.Get.ParentArgs[0].Param.RawName)
	assert.Equal(t, "penguin", bookRes.Get.ParentArgs[0].Value)

	// ListBooks includes both distinct book examples in results array.
	require.NotNil(t, bookRes.List)
	listResp := bookRes.List.ResponseBody.ToJSONValue().(map[string]any)
	results := listResp["results"].([]any)
	require.Len(t, results, 2)
	assert.Equal(t, "publishers/penguin/books/dune", results[0].(map[string]any)["path"])
	assert.Equal(t, "publishers/penguin/books/foundation", results[1].(map[string]any)["path"])

	// UpdateBook uses Tier 1 explicit $ref BookRepricePatch example + FullResource merge.
	require.NotNil(t, bookRes.Update)
	bookPatch := bookRes.Update.RequestBody.ToJSONValue().(map[string]any)
	assert.Equal(t, int64(1999), bookPatch["price_cents"])
	assert.Contains(t, bookPatch, "subtitle")
	assert.Nil(t, bookPatch["subtitle"])
	assert.NotContains(t, bookPatch, "title")

	fullBook := bookRes.Update.FullResource.ToJSONValue().(map[string]any)
	assert.Equal(t, "Dune", fullBook["title"])
	assert.Equal(t, int64(1999), fullBook["price_cents"])
	assert.NotContains(t, fullBook, "subtitle")

	// Enum resolution on CreateBook.
	require.NotNil(t, bookRes.Create)
	var statusVal *examples.Value
	for _, fv := range bookRes.Create.RequestBody.Fields {
		if fv.Field.JSONName == "status" {
			statusVal = fv.Value
		}
	}
	require.NotNil(t, statusVal)
	assert.Equal(t, examples.ValueEnum, statusVal.Kind)
	assert.Equal(t, "ACTIVE", statusVal.EnumRaw)
	assert.NotEmpty(t, statusVal.EnumName)

	// Custom method :archive uses explicit $ref ArchiveBookRequest.
	archiveEx := bookRes.Custom["archive"]
	require.NotNil(t, archiveEx)
	assert.Equal(t, examples.MethodCustom, archiveEx.MethodKind)
	require.NotNil(t, archiveEx.RequestBody)
	archiveJSON := archiveEx.RequestBody.ToJSONValue().(map[string]any)
	assert.Equal(t, "Out of print", archiveJSON["reason"])
	assert.Equal(t, true, archiveJSON["force"])

	// Catalog lookup helpers and JSON serialization.
	assert.Equal(t, bookRes.Get, catalog.ForOperation("/publishers/{publisher_id}/books/{book_id}", "GET"))
	assert.Equal(t, bookRes.Create, catalog.FirstExample(examples.MethodCreate, examples.MethodGet))
	irJSON, err := catalog.ToJSON()
	require.NoError(t, err)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal(irJSON, &parsed))
	assert.NotEmpty(t, parsed["operations"])
}

func TestBuildDiagnosticsInt32StrictEnumAndDedup(t *testing.T) {
	specYAML := `
openapi: "3.1.0"
info:
  title: Diagnostics API
  version: "1.0.0"
servers:
  - url: https://api.example.com
paths:
  /items:
    post:
      requestBody:
        content:
          application/json:
            schema: { $ref: "#/components/schemas/item" }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/item" }
  /items/{item_id}:
    get:
      parameters:
        - name: item_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/item" }
  /widgets/{widget_id}:
    get:
      parameters:
        - name: widget_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/widget" }
  /gadgets:
    get:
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
                    items: { $ref: "#/components/schemas/gadget" }
    post:
      requestBody:
        content:
          application/json:
            schema: { $ref: "#/components/schemas/gadget" }
      responses:
        "201":
          description: Created
          content:
            application/json:
              schema: { $ref: "#/components/schemas/gadget" }
  /gadgets/{gadget_id}:
    get:
      parameters:
        - name: gadget_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/gadget" }
components:
  schemas:
    item:
      type: object
      x-aep-resource:
        type: test.example.com/item
        singular: item
        plural: items
        patterns:
          - items/{item_id}
      properties:
        path: { type: string, readOnly: true }
        name: { type: string }
    widget:
      type: object
      x-aep-resource:
        type: test.example.com/widget
        singular: widget
        plural: widgets
        patterns:
          - widgets/{widget_id}
      properties:
        path: { type: string, readOnly: true }
        count: { type: integer }
      example:
        path: wrong-prefix/w1
        count: 5
    gadget:
      type: object
      x-aep-resource:
        type: test.example.com/gadget
        singular: gadget
        plural: gadgets
        patterns:
          - gadgets/{gadget_id}
      properties:
        path: { type: string, readOnly: true }
        count: { type: integer }
        small_count: { type: integer, format: int32 }
        state:
          type: string
          enum: ["1", "true", "ON"]
      example:
        path: gadgets/g1
        count: "not-an-int"
        small_count: 3000000000
        state: 1
`
	spec, oasDoc := loadSpecAndOpenAPI(t, specYAML, loader.Options{})
	catalog, err := examples.Build(spec, oasDoc, examples.BuildOptions{})
	require.NoError(t, err)

	// item has no example -> omitted cleanly (never fabricated) + warning diagnostic.
	assert.Nil(t, catalog.ForResource("item"))
	// widget has mismatched path -> omitted + error diagnostic.
	assert.Nil(t, catalog.ForResource("widget"))
	// gadget has valid path -> built, with deduplicated diagnostics for count, small_count overflow, and strict enum mismatch (int 1 != string "1").
	assert.NotNil(t, catalog.ForResource("gadget"))

	diagCounts := make(map[string]int)
	var hasMissingItem, hasBadWidgetPath bool
	for _, d := range catalog.Diagnostics {
		if d.Resource == "item" && d.Severity == diagnostics.SeverityWarning {
			hasMissingItem = true
		}
		if d.Resource == "widget" && d.Severity == diagnostics.SeverityError {
			hasBadWidgetPath = true
		}
		if d.Resource == "gadget" {
			diagCounts[d.Path]++
		}
	}
	assert.True(t, hasMissingItem, "expected missing-example warning for item")
	assert.True(t, hasBadWidgetPath, "expected mismatched-path error for widget")
	assert.Equal(t, 1, diagCounts["count"], "expected deduplicated diagnostic for gadget.count")
	assert.Equal(t, 1, diagCounts["small_count"], "expected int32 range overflow diagnostic for gadget.small_count")
	assert.Equal(t, 1, diagCounts["state"], "expected strict cross-type enum diagnostic for gadget.state")
}

func TestBuildRecursiveRFC7396DiffAndMerge(t *testing.T) {
	specYAML := `
openapi: "3.1.0"
info:
  title: Nested Patch API
  version: "1.0.0"
servers:
  - url: https://api.example.com
paths:
  /profiles/{profile_id}:
    get:
      parameters:
        - name: profile_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/profile" }
    patch:
      parameters:
        - name: profile_id
          in: path
          required: true
          schema: { type: string }
      requestBody:
        required: true
        content:
          application/merge-patch+json:
            schema: { $ref: "#/components/schemas/profile" }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/profile" }
components:
  schemas:
    profile:
      type: object
      x-aep-resource:
        type: test.example.com/profile
        singular: profile
        plural: profiles
        patterns:
          - profiles/{profile_id}
      properties:
        path: { type: string, readOnly: true }
        untouched_nil: { type: string }
        address:
          type: object
          properties:
            city: { type: string }
            zip: { type: string }
            apt: { type: string }
        labels:
          type: object
          additionalProperties: { type: string }
        noop_nested:
          type: object
          properties:
            note: { type: string }
      examples:
        - path: profiles/alice
          untouched_nil: null
          noop_nested:
            note: null
          address:
            city: "Seattle"
            zip: "98101"
            apt: "4B"
          labels:
            env: "prod"
            tier: "gold"
        - path: profiles/alice
          untouched_nil: null
          noop_nested: {}
          address:
            city: "Portland"
            zip: "98101"
            apt: null
          labels:
            env: "staging"
            tier: "gold"
`
	spec, oasDoc := loadSpecAndOpenAPI(t, specYAML, loader.Options{})
	catalog, err := examples.Build(spec, oasDoc, examples.BuildOptions{})
	require.NoError(t, err)
	assert.Empty(t, catalog.Diagnostics)

	prof := catalog.ForResource("profile")
	require.NotNil(t, prof)
	require.NotNil(t, prof.Update)

	patchJSON := prof.Update.RequestBody.ToJSONValue().(map[string]any)
	// No spurious null clear when untouched_nil was nil on both sides, and no
	// fallthrough full-object emission when a nested object differs only on null-vs-absent.
	assert.NotContains(t, patchJSON, "untouched_nil")
	assert.NotContains(t, patchJSON, "noop_nested")
	// Nested object diff only contains changed/cleared subfields (city, apt), not unchanged zip.
	addrPatch := patchJSON["address"].(map[string]any)
	assert.Equal(t, "Portland", addrPatch["city"])
	assert.Contains(t, addrPatch, "apt")
	assert.Nil(t, addrPatch["apt"])
	assert.NotContains(t, addrPatch, "zip")

	// Nested map diff only contains changed key (env), not unchanged tier.
	labelsPatch := patchJSON["labels"].(map[string]any)
	assert.Equal(t, "staging", labelsPatch["env"])
	assert.NotContains(t, labelsPatch, "tier")

	// Recursive merge preserves untouched sibling fields (zip, tier) and drops cleared apt.
	fullJSON := prof.Update.FullResource.ToJSONValue().(map[string]any)
	addrFull := fullJSON["address"].(map[string]any)
	assert.Equal(t, "Portland", addrFull["city"])
	assert.Equal(t, "98101", addrFull["zip"])
	assert.NotContains(t, addrFull, "apt")

	labelsFull := fullJSON["labels"].(map[string]any)
	assert.Equal(t, "staging", labelsFull["env"])
	assert.Equal(t, "gold", labelsFull["tier"])
}

func TestBuildPatchTier3FallbackAndAllOfSchema(t *testing.T) {
	specYAML := `
openapi: "3.1.0"
info:
  title: AllOf API
  version: "1.0.0"
servers:
  - url: https://api.example.com
paths:
  /v1/notes/{note_id}:
    get:
      parameters:
        - name: note_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/note" }
    patch:
      parameters:
        - name: note_id
          in: path
          required: true
          schema: { type: string }
      requestBody:
        required: true
        content:
          application/merge-patch+json:
            schema: { $ref: "#/components/schemas/note" }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/note" }
components:
  schemas:
    note_base:
      type: object
      properties:
        path: { type: string, readOnly: true }
        title: { type: string }
        body: { type: string }
        extra: { type: string }
      example:
        path: notes/welcome
        title: "Welcome"
        body: "Hello world"
        extra: "Third mutable field"
    note:
      allOf:
        - $ref: "#/components/schemas/note_base"
      x-aep-resource:
        type: test.example.com/note
        singular: note
        plural: notes
        patterns:
          - notes/{note_id}
`
	spec, oasDoc := loadSpecAndOpenAPI(t, specYAML, loader.Options{PathPrefix: "/v1"})
	catalog, err := examples.Build(spec, oasDoc, examples.BuildOptions{PathPrefix: "v1/"})
	require.NoError(t, err)
	assert.Empty(t, catalog.Diagnostics)

	noteRes := catalog.ForResource("note")
	require.NotNil(t, noteRes)
	require.NotNil(t, noteRes.Update)
	assert.Equal(t, "/v1/notes/{note_id}", noteRes.Update.PathKey)

	// Tier 3 fallback selects at most 2 mutable fields in deterministic order.
	require.NotNil(t, noteRes.Update.RequestBody)
	assert.Len(t, noteRes.Update.RequestBody.Fields, 2)
}

func TestCurlAndAEPCLIRenderersAndPOSIXQuoting(t *testing.T) {
	spec, oasDoc := loadSpecAndOpenAPI(t, bookstoreWithExamplesYAML, loader.Options{})
	catalog, err := examples.Build(spec, oasDoc, examples.BuildOptions{})
	require.NoError(t, err)

	curlR := examples.CurlRenderer{}
	cliR := examples.AEPCLIRenderer{}
	cliOpts := examples.SnippetOptions{CLI: "aepcli bookstore"}

	bookRes := catalog.ForResource("book")
	require.NotNil(t, bookRes)

	// 1. CreateBook -> cURL uses POSIX single-quoting for literal URL/headers and double-quotes for $TOKEN.
	curlCreate, err := curlR.RenderSnippet(spec, bookRes.Create, examples.SnippetOptions{})
	require.NoError(t, err)
	require.NotNil(t, curlCreate)
	assert.Equal(t, "shell", curlCreate.Lang)
	assert.Equal(t, "cURL", curlCreate.Label)
	assert.Contains(t, curlCreate.Source, `curl -X POST 'https://bookstore.example.com/publishers/penguin/books?id=dune'`)
	assert.Contains(t, curlCreate.Source, `-H "Authorization: Bearer $TOKEN"`)
	assert.Contains(t, curlCreate.Source, `-H 'Content-Type: application/json'`)
	assert.Contains(t, curlCreate.Source, `"title": "Dune"`)

	cliCreate, err := cliR.RenderSnippet(spec, bookRes.Create, cliOpts)
	require.NoError(t, err)
	require.NotNil(t, cliCreate)
	assert.Equal(t, "shell", cliCreate.Lang)
	assert.Equal(t, "aepcli", cliCreate.Label)
	assert.Contains(t, cliCreate.Source, "aepcli bookstore book create dune")
	assert.Contains(t, cliCreate.Source, "--publisher penguin")
	assert.Contains(t, cliCreate.Source, "--title Dune")
	assert.Contains(t, cliCreate.Source, "--tags sci-fi,classic")
	assert.Contains(t, cliCreate.Source, `--author '{"born_year":1920,"name":"Frank Herbert"}'`)

	// 2. UpdatePublisher -> cURL single-quotes If-Match cleanly without double-quote expansion.
	pubRes := catalog.ForResource("publisher")
	curlPatch, err := curlR.RenderSnippet(spec, pubRes.Update, examples.SnippetOptions{})
	require.NoError(t, err)
	assert.Contains(t, curlPatch.Source, `curl -X PATCH 'https://bookstore.example.com/publishers/penguin'`)
	assert.Contains(t, curlPatch.Source, `-H 'Content-Type: application/merge-patch+json'`)
	assert.Contains(t, curlPatch.Source, `-H 'If-Match: W/"pub-1"'`)
	assert.Contains(t, curlPatch.Source, `"tagline": null`)

	// 3. ApplyBook -> aepcli returns (nil, nil) since aepcli does not expose PUT apply.
	cliApply, err := cliR.RenderSnippet(spec, bookRes.Apply, cliOpts)
	require.NoError(t, err)
	assert.Nil(t, cliApply)

	// 4. Custom method :archive -> aepcli renders :archive subcommand + single-quoted arg.
	cliArchive, err := cliR.RenderSnippet(spec, bookRes.Custom["archive"], cliOpts)
	require.NoError(t, err)
	require.NotNil(t, cliArchive)
	assert.Contains(t, cliArchive.Source, "aepcli bookstore book :archive dune")
	assert.Contains(t, cliArchive.Source, "--publisher penguin")
	assert.Contains(t, cliArchive.Source, "--force")
	assert.Contains(t, cliArchive.Source, `--reason 'Out of print'`)

	// 5. POSIX shell quoting protects `$`, backticks, and single quotes; CSV quotes commas; empty arrays omitted.
	trickyEx := &examples.OperationExample{
		PathKey:    "/publishers/{publisher_id}/books",
		HTTPMethod: "post",
		MethodKind: examples.MethodCreate,
		Resource:   bookRes.Create.Resource,
		ResourceID: "it's-$19",
		RequestBody: &examples.Value{
			Kind: examples.ValueObject,
			Fields: []examples.FieldValue{
				{
					Field: &model.Field{JSONName: "title"},
					Value: &examples.Value{Kind: examples.ValueString, StringVal: "Cost $19.99 `now` & O'Neil"},
				},
				{
					Field: &model.Field{JSONName: "tags"},
					Value: &examples.Value{
						Kind: examples.ValueArray,
						Elements: []*examples.Value{
							{Kind: examples.ValueString, StringVal: "sci-fi"},
							{Kind: examples.ValueString, StringVal: "space, opera"},
						},
					},
				},
				{
					Field: &model.Field{JSONName: "empty_tags"},
					Value: &examples.Value{Kind: examples.ValueArray},
				},
			},
		},
	}
	trickyCLI, err := cliR.RenderSnippet(spec, trickyEx, cliOpts)
	require.NoError(t, err)
	require.NotNil(t, trickyCLI)
	assert.Contains(t, trickyCLI.Source, `--title 'Cost $19.99 `+"`now`"+` & O'\''Neil'`)
	assert.Contains(t, trickyCLI.Source, `--tags 'sci-fi,"space, opera"'`)
	assert.NotContains(t, trickyCLI.Source, `--empty_tags`)

	// 6. Singleton (empty ResourceID) returns (nil, nil) for instance operations in aepcli.
	singletonGet := &examples.OperationExample{
		PathKey:    "/settings",
		HTTPMethod: "get",
		MethodKind: examples.MethodGet,
		Resource:   bookRes.Get.Resource,
		ResourceID: "",
	}
	singCLI, err := cliR.RenderSnippet(spec, singletonGet, cliOpts)
	require.NoError(t, err)
	assert.Nil(t, singCLI)

	// 7. Non-POST custom method suppresses body flags in aepcli.
	putCustom := &examples.OperationExample{
		PathKey:      "/publishers/{publisher_id}/books/{book_id}:sync",
		HTTPMethod:   "put",
		MethodKind:   examples.MethodCustom,
		Resource:     bookRes.Get.Resource,
		ResourceID:   "dune",
		CustomMethod: &model.CustomMethod{Name: "sync", HTTPMethod: "PUT"},
		RequestBody:  bookRes.Custom["archive"].RequestBody,
	}
	putCustomCLI, err := cliR.RenderSnippet(spec, putCustom, cliOpts)
	require.NoError(t, err)
	require.NotNil(t, putCustomCLI)
	assert.NotContains(t, putCustomCLI.Source, "--reason")
}
