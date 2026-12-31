package terraform_test

import (
	"testing"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/examples"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen/terraform"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/loader"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/ghodss/yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const terraformSnippetOpenAPI = `
openapi: "3.1.0"
info:
  title: Bookstore API
  version: "1.0.0"
servers:
  - url: https://bookstore.example.com
paths:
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
                    items: { $ref: "#/components/schemas/book" }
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
            schema: { $ref: "#/components/schemas/book" }
      responses:
        "201":
          description: Created
          content:
            application/json:
              schema: { $ref: "#/components/schemas/book" }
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
              schema: { $ref: "#/components/schemas/book" }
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
            schema: { $ref: "#/components/schemas/book" }
            example:
              price_cents: 1999
              subtitle: null
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/book" }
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
                reason: { type: string }
            example:
              reason: "Out of print"
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                type: object
                properties:
                  archived: { type: boolean }
  /audit-logs/{audit_log_id}:
    get:
      operationId: GetAuditLog
      parameters:
        - name: audit_log_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/audit_log" }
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
        description: { type: string }
      example:
        path: publishers/penguin
        description: "Penguin Random House"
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
      properties:
        path: { type: string, readOnly: true }
        title: { type: string }
        subtitle: { type: string }
        price_cents: { type: integer }
        tags:
          type: array
          items: { type: string }
        author:
          type: object
          properties:
            name: { type: string }
            born_year: { type: integer }
      examples:
        - path: publishers/penguin/books/dune
          title: "Dune"
          subtitle: "Deluxe Edition"
          price_cents: 2499
          tags: [sci-fi, classic]
          author:
            name: "Frank Herbert"
            born_year: 1920
    audit_log:
      type: object
      x-aep-resource:
        type: bookstore.example.com/audit-log
        singular: audit_log
        plural: audit_logs
        patterns:
          - audit-logs/{audit_log_id}
      properties:
        path: { type: string, readOnly: true }
        action: { type: string, readOnly: true }
      example:
        path: audit-logs/log-1
        action: "CREATE"
`

func TestTerraformRenderSnippet(t *testing.T) {
	jsonBytes, err := yaml.YAMLToJSON([]byte(terraformSnippetOpenAPI))
	require.NoError(t, err)
	loaded, err := loader.LoadBytes(jsonBytes, "bookstore.json", loader.Options{})
	require.NoError(t, err)
	spec, err := model.Lower(loaded.API, loaded.OpenAPI)
	require.NoError(t, err)
	oasDoc, err := loaded.OpenAPIDoc()
	require.NoError(t, err)

	catalog, err := examples.Build(spec, oasDoc, examples.BuildOptions{})
	require.NoError(t, err)

	g := terraform.Generator{}
	opts := examples.SnippetOptions{Provider: "bookstore"}

	bookRes := catalog.ForResource("book")
	require.NotNil(t, bookRes)

	// 1. Create -> managed resource block with parent + id + nested object + list.
	createSnip, err := g.RenderSnippet(spec, bookRes.Create, opts)
	require.NoError(t, err)
	require.NotNil(t, createSnip)
	assert.Equal(t, "hcl", createSnip.Lang)
	assert.Equal(t, "Terraform", createSnip.Label)
	assert.Contains(t, createSnip.Source, `resource "bookstore_book" "dune"`)
	assert.Contains(t, createSnip.Source, `publisher_id = "penguin"`)
	assert.Contains(t, createSnip.Source, `id           = "dune"`)
	assert.Contains(t, createSnip.Source, `title        = "Dune"`)
	assert.Contains(t, createSnip.Source, `price_cents  = 2499`)
	assert.Contains(t, createSnip.Source, `tags         = ["sci-fi", "classic"]`)
	assert.Contains(t, createSnip.Source, `name = "Frank Herbert"`)

	// 2. Update -> declarative HCL uses FullResource (complete desired state: updated price_cents,
	//    retained title/author, cleared subtitle omitted).
	updateSnip, err := g.RenderSnippet(spec, bookRes.Update, opts)
	require.NoError(t, err)
	require.NotNil(t, updateSnip)
	assert.Contains(t, updateSnip.Source, `resource "bookstore_book" "dune"`)
	assert.Contains(t, updateSnip.Source, `title        = "Dune"`)
	assert.Contains(t, updateSnip.Source, `price_cents  = 1999`)
	assert.NotContains(t, updateSnip.Source, `subtitle`)

	// 3. Get -> singular data source with canonical path.
	getSnip, err := g.RenderSnippet(spec, bookRes.Get, opts)
	require.NoError(t, err)
	require.NotNil(t, getSnip)
	assert.Contains(t, getSnip.Source, `data "bookstore_book" "dune"`)
	assert.Contains(t, getSnip.Source, `path = "publishers/penguin/books/dune"`)

	// 4. List -> collection data source with parent attribute.
	listSnip, err := g.RenderSnippet(spec, bookRes.List, opts)
	require.NoError(t, err)
	require.NotNil(t, listSnip)
	assert.Contains(t, listSnip.Source, `data "bookstore_books" "all"`)
	assert.Contains(t, listSnip.Source, `publisher_id = "penguin"`)

	// 5. Delete and custom :archive -> (nil, nil) because imperative operations aren't HCL blocks.
	delSnip, err := g.RenderSnippet(spec, bookRes.Delete, opts)
	require.NoError(t, err)
	assert.Nil(t, delSnip)

	archiveSnip, err := g.RenderSnippet(spec, bookRes.Custom["archive"], opts)
	require.NoError(t, err)
	assert.Nil(t, archiveSnip)

	// 6. Read-only resource Get still renders singular data source.
	auditRes := catalog.ForResource("audit_log")
	require.NotNil(t, auditRes)
	auditGet, err := g.RenderSnippet(spec, auditRes.Get, opts)
	require.NoError(t, err)
	require.NotNil(t, auditGet)
	assert.Contains(t, auditGet.Source, `data "bookstore_audit_log" "log_1"`)
	assert.Contains(t, auditGet.Source, `path = "audit-logs/log-1"`)
}

func TestTerraformSnippetReservedAttrsJSONEncodeAndHCLEscaping(t *testing.T) {
	specYAML := `
openapi: "3.1.0"
info:
  title: Edge Terraform API
  version: "1.0.0"
servers:
  - url: https://edge.example.com
paths:
  /configs:
    post:
      operationId: CreateTopConfig
      requestBody:
        required: true
        content:
          application/json:
            schema: { $ref: "#/components/schemas/config" }
      responses:
        "201":
          description: Created
          content:
            application/json:
              schema: { $ref: "#/components/schemas/config" }
  /configs/{config_id}:
    get:
      operationId: GetTopConfig
      parameters:
        - name: config_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/config" }
  /orgs/{org_id}/configs/{config_id}:
    get:
      operationId: GetOrgConfig
      parameters:
        - name: org_id
          in: path
          required: true
          schema: { type: string }
        - name: config_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/config" }
components:
  schemas:
    org:
      type: object
      x-aep-resource:
        type: edge.example.com/org
        singular: org
        plural: orgs
        patterns:
          - orgs/{org_id}
      properties:
        path: { type: string, readOnly: true }
      example:
        path: orgs/acme
    config:
      type: object
      x-aep-resource:
        type: edge.example.com/config
        singular: config
        plural: configs
        patterns:
          - configs/{config_id}
          - orgs/{org_id}/configs/{config_id}
      properties:
        path: { type: string, readOnly: true }
        timeouts: { type: string }
        parent: { type: string }
        template_str: { type: string }
        matrix:
          type: array
          items:
            type: array
            items: { type: string }
      examples:
        - path: configs/main
          timeouts: "should-be-filtered"
          parent: "should-be-filtered"
          template_str: "hello ${user} %{if ok}yes%{endif}"
          matrix: [["${a}", "b"], ["%{c}"]]
`
	jsonBytes, err := yaml.YAMLToJSON([]byte(specYAML))
	require.NoError(t, err)
	loaded, err := loader.LoadBytes(jsonBytes, "edge-tf.json", loader.Options{})
	require.NoError(t, err)
	spec, err := model.Lower(loaded.API, loaded.OpenAPI)
	require.NoError(t, err)
	oasDoc, err := loaded.OpenAPIDoc()
	require.NoError(t, err)

	catalog, err := examples.Build(spec, oasDoc, examples.BuildOptions{})
	require.NoError(t, err)

	createEx := catalog.ForOperation("/configs", "post")
	require.NotNil(t, createEx)

	g := terraform.Generator{}
	snip, err := g.RenderSnippet(spec, createEx, examples.SnippetOptions{Provider: "edge"})
	require.NoError(t, err)
	require.NotNil(t, snip)

	// 1. Multi-pattern required `parent` emitted as "" on top-level pattern.
	assert.Contains(t, snip.Source, `parent       = ""`)
	// 2. Reserved fields `timeouts` and writable `parent` filtered out.
	assert.NotContains(t, snip.Source, `should-be-filtered`)
	assert.NotContains(t, snip.Source, `timeouts`)
	// 3. HCL2 template interpolation and directive escaping in strings.
	assert.Contains(t, snip.Source, `template_str = "hello $${user} %%{if ok}yes%%{endif}"`)
	// 4. Nested array (`[][]string` -> tfKindJSON) rendered via jsonencode(...) with HCL2 escaping.
	assert.Contains(t, snip.Source, `matrix       = jsonencode([["$${a}","b"],["%%{c}"]])`)

	// 5. Generated Terraform provider parent regex accepts "" when a top-level pattern exists.
	files, err := g.Generate(spec, gen.Options{
		Provider: "edge",
		Module:   "example.com/terraform-provider-edge",
	})
	require.NoError(t, err)
	var resourceFile string
	for _, f := range files {
		if f.Path == "internal/provider/resource_config.go" {
			resourceFile = string(f.Content)
			break
		}
	}
	require.NotEmpty(t, resourceFile)
	assert.Contains(t, resourceFile, `^(?:|orgs/[^/]+)$`)

	// 6. Digit-prefixed and mixed-case resource IDs preserve leading digits and lowercase cleanly.
	for _, tc := range []struct {
		id        string
		wantLabel string
	}{
		{"123", "r_123"},
		{"9", "r_9"},
		{"1Abc", "r_1abc"},
	} {
		exCopy := *createEx
		exCopy.ResourceID = tc.id
		s, err := g.RenderSnippet(spec, &exCopy, examples.SnippetOptions{Provider: "edge"})
		require.NoError(t, err)
		require.NotNil(t, s)
		assert.Contains(t, s.Source, `resource "edge_config" "`+tc.wantLabel+`"`)
	}
}
