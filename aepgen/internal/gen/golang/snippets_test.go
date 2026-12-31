package golang_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/examples"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen/golang"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/loader"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/manifest"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/ghodss/yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const snippetBookstoreOpenAPI = `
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
                    items: { $ref: "#/components/schemas/publisher" }
                  next_page_token: { type: string }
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
            schema: { $ref: "#/components/schemas/publisher" }
      responses:
        "201":
          description: Created
          content:
            application/json:
              schema: { $ref: "#/components/schemas/publisher" }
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
              schema: { $ref: "#/components/schemas/publisher" }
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
            schema: { $ref: "#/components/schemas/publisher" }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/publisher" }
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
                    items: { $ref: "#/components/schemas/book" }
                  next_page_token: { type: string }
    post:
      operationId: CreateBook
      x-aep-long-running-operation:
        response:
          $ref: "#/components/schemas/book"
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
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/operation" }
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
            schema: { $ref: "#/components/schemas/book" }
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
              schema: { $ref: "#/components/schemas/operation" }
components:
  securitySchemes:
    bearerAuth:
      type: http
      scheme: bearer
  schemas:
    operation:
      type: object
      x-aep-resource:
        type: bookstore.example.com/operation
        singular: operation
        plural: operations
        patterns:
          - operations/{operation_id}
      properties:
        path: { type: string, readOnly: true }
        done: { type: boolean, readOnly: true }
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
        etag: { type: string, readOnly: true }
        description: { type: string }
        tagline: { type: string }
      examples:
        - path: publishers/penguin
          etag: 'W/"pub-1"'
          description: "Penguin Random House"
          tagline: "Books for everyone"
        - path: publishers/penguin
          etag: 'W/"pub-2"'
          description: "Penguin Random House Global"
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
        path: { type: string, readOnly: true }
        title: { type: string }
        subtitle: { type: string }
        price_cents: { type: integer, format: int32 }
        status:
          type: string
          enum: [ACTIVE, ARCHIVED]
        tags:
          type: array
          items: { type: string }
        metadata:
          type: object
          additionalProperties: { type: string }
        author:
          type: object
          properties:
            name: { type: string }
            born_year: { type: integer, format: int32 }
      examples:
        - path: publishers/penguin/books/dune
          title: "Dune"
          subtitle: "Deluxe Edition"
          price_cents: 2499
          status: ACTIVE
          tags: [sci-fi, classic]
          metadata:
            isbn: "978-0441172719"
          author:
            name: "Frank Herbert"
            born_year: 1920
`

func TestGoRenderSnippetAndCompileAgainstGeneratedSDK(t *testing.T) {
	jsonBytes, err := yaml.YAMLToJSON([]byte(snippetBookstoreOpenAPI))
	require.NoError(t, err)
	loaded, err := loader.LoadBytes(jsonBytes, "bookstore.json", loader.Options{})
	require.NoError(t, err)
	spec, err := model.Lower(loaded.API, loaded.OpenAPI)
	require.NoError(t, err)
	oasDoc, err := loaded.OpenAPIDoc()
	require.NoError(t, err)

	catalog, err := examples.Build(spec, oasDoc, examples.BuildOptions{})
	require.NoError(t, err)
	require.NotEmpty(t, catalog.Operations)

	// 1. Generate the actual Go SDK for this spec.
	const modPath = "example.com/bookstore"
	outDir := t.TempDir()
	g := golang.Generator{}
	files, err := g.Generate(spec, gen.Options{
		Module:  modPath,
		Package: "bookstore",
	})
	require.NoError(t, err)
	_, err = manifest.Write(outDir, files, manifest.WriteOptions{Target: "go"})
	require.NoError(t, err)

	// 2. Render every OperationExample in both Call and Standalone modes, assert key idioms,
	//    and emit a compiling Go program for every standalone snippet inside the module.
	renderedCount := 0
	for i, op := range catalog.Operations {
		callSnip, err := g.RenderSnippet(spec, op, examples.SnippetOptions{
			Module:  modPath,
			Package: "bookstore",
			Mode:    examples.SnippetModeCall,
		})
		require.NoError(t, err)
		if op.Resource.IsOperation {
			assert.Nil(t, callSnip)
			continue
		}
		require.NotNil(t, callSnip, "expected Go snippet for %s %s", op.HTTPMethod, op.PathKey)
		assert.Equal(t, "go", callSnip.Lang)
		assert.Equal(t, "Go", callSnip.Label)

		// Spot-check key idioms per operation.
		switch {
		case op.Resource.Singular == "book" && op.MethodKind == examples.MethodCreate:
			assert.Contains(t, callSnip.Source, `client.Books.Create(ctx, "penguin"`)
			assert.Contains(t, callSnip.Source, `bookstore.Ptr[int32](2499)`)
			assert.Contains(t, callSnip.Source, `bookstore.WithCreateID("dune")`)
			assert.Contains(t, callSnip.Source, `op.Wait(ctx)`)
		case op.Resource.Singular == "book" && op.MethodKind == examples.MethodUpdate:
			assert.Contains(t, callSnip.Source, `bookstore.Set[int32](1999)`)
			assert.Contains(t, callSnip.Source, `bookstore.Null[string]()`)
		case op.Resource.Singular == "publisher" && op.MethodKind == examples.MethodUpdate:
			assert.Contains(t, callSnip.Source, `bookstore.WithIfMatch`)
			assert.Contains(t, callSnip.Source, `bookstore.Null[string]()`)
		case op.Resource.Singular == "book" && op.MethodKind == examples.MethodCustom:
			assert.Contains(t, callSnip.Source, `client.Books.Archive(ctx, "publishers/penguin/books/dune"`)
			assert.Contains(t, callSnip.Source, `"Out of print"`)
		}

		standaloneSnip, err := g.RenderSnippet(spec, op, examples.SnippetOptions{
			Module:  modPath,
			Package: "bookstore",
			Mode:    examples.SnippetModeStandalone,
		})
		require.NoError(t, err)
		require.NotNil(t, standaloneSnip)
		assert.Contains(t, standaloneSnip.Source, "package main")
		assert.Contains(t, standaloneSnip.Source, `bookstore "example.com/bookstore"`)
		assert.Contains(t, standaloneSnip.Source, "bookstore.NewClient(")

		cmdDir := filepath.Join(outDir, "cmd", fmt.Sprintf("ex%02d", i))
		require.NoError(t, os.MkdirAll(cmdDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(cmdDir, "main.go"), []byte(standaloneSnip.Source), 0o644))
		renderedCount++
	}
	require.GreaterOrEqual(t, renderedCount, 10, "expected snippets for publisher + book operations")

	// 3. Compile the generated SDK and ALL rendered standalone snippets offline.
	goBin := findGoBinary(t)
	cmd := exec.Command(goBin, "build", "./...")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(),
		"GOWORK=off",
		"GOPROXY=off",
		"GOCACHE="+t.TempDir(),
		"GOPATH="+t.TempDir(),
	)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "compiled Go snippets failed to build against generated SDK:\n%s", string(output))
}

func TestGoSnippetEdgeCasesCompile(t *testing.T) {
	// Exercises:
	// 1. Resource singular colliding with stdlib import `log` (must use `res` local var).
	// 2. Multi-pattern resource with a top-level pattern (`ParentPath == ""` -> must pass `""`).
	// 3. Array/map examples containing JSON `null` elements (must skip non-nillable `nil`).
	edgeSpec := `
openapi: "3.1.0"
info:
  title: Edge Case API
  version: "1.0.0"
servers:
  - url: https://edge.example.com
paths:
  /logs:
    get:
      operationId: ListTopLogs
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
                    items: { $ref: "#/components/schemas/log" }
    post:
      operationId: CreateTopLog
      requestBody:
        required: true
        content:
          application/json:
            schema: { $ref: "#/components/schemas/log" }
      responses:
        "201":
          description: Created
          content:
            application/json:
              schema: { $ref: "#/components/schemas/log" }
  /logs/{log_id}:
    get:
      operationId: GetTopLog
      parameters:
        - name: log_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/log" }
  /projects/{project_id}/logs:
    post:
      operationId: CreateProjectLog
      parameters:
        - name: project_id
          in: path
          required: true
          schema: { type: string }
      requestBody:
        required: true
        content:
          application/json:
            schema: { $ref: "#/components/schemas/log" }
      responses:
        "201":
          description: Created
          content:
            application/json:
              schema: { $ref: "#/components/schemas/log" }
  /projects/{project_id}/logs/{log_id}:
    get:
      operationId: GetProjectLog
      parameters:
        - name: project_id
          in: path
          required: true
          schema: { type: string }
        - name: log_id
          in: path
          required: true
          schema: { type: string }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { $ref: "#/components/schemas/log" }
components:
  schemas:
    project:
      type: object
      x-aep-resource:
        type: edge.example.com/project
        singular: project
        plural: projects
        patterns:
          - projects/{project_id}
      properties:
        path: { type: string, readOnly: true }
      example:
        path: projects/alpha
    log:
      type: object
      x-aep-resource:
        type: edge.example.com/log
        singular: log
        plural: logs
        patterns:
          - logs/{log_id}
          - projects/{project_id}/logs/{log_id}
      properties:
        path: { type: string, readOnly: true }
        labels:
          type: array
          items: { type: string }
        counts:
          type: object
          additionalProperties: { type: integer, format: int32 }
      examples:
        - path: logs/root-1
          labels: ["prod", null, "edge"]
          counts:
            errors: 2
            empty: null
        - path: projects/alpha/logs/p-1
          labels: ["alpha"]
`
	jsonBytes, err := yaml.YAMLToJSON([]byte(edgeSpec))
	require.NoError(t, err)
	loaded, err := loader.LoadBytes(jsonBytes, "edge.json", loader.Options{})
	require.NoError(t, err)
	spec, err := model.Lower(loaded.API, loaded.OpenAPI)
	require.NoError(t, err)
	oasDoc, err := loaded.OpenAPIDoc()
	require.NoError(t, err)

	catalog, err := examples.Build(spec, oasDoc, examples.BuildOptions{})
	require.NoError(t, err)

	// Verify both patterns were projected.
	topCreate := catalog.ForOperation("/logs", "post")
	projCreate := catalog.ForOperation("/projects/{project_id}/logs", "post")
	require.NotNil(t, topCreate)
	require.NotNil(t, projCreate)

	const modPath = "example.com/edgeapi"
	outDir := t.TempDir()
	g := golang.Generator{}
	files, err := g.Generate(spec, gen.Options{Module: modPath, Package: "edgeapi"})
	require.NoError(t, err)
	_, err = manifest.Write(outDir, files, manifest.WriteOptions{Target: "go"})
	require.NoError(t, err)

	// Spot-check top-level multi-pattern Create uses safe var name `res`, passes `""` parent, and skips nil elements.
	topSnip, err := g.RenderSnippet(spec, topCreate, examples.SnippetOptions{
		Module:  modPath,
		Package: "edgeapi",
		Mode:    examples.SnippetModeCall,
	})
	require.NoError(t, err)
	require.NotNil(t, topSnip)
	assert.Contains(t, topSnip.Source, `res, err := client.Logs.Create(ctx, ""`)
	assert.NotContains(t, topSnip.Source, "log, err :=")
	assert.Contains(t, topSnip.Source, `[]string{"prod", "edge"}`)
	assert.Contains(t, topSnip.Source, `map[string]int32{"errors": 2}`)
	assert.NotContains(t, topSnip.Source, `"empty"`)

	for i, op := range catalog.Operations {
		snip, err := g.RenderSnippet(spec, op, examples.SnippetOptions{
			Module:  modPath,
			Package: "edgeapi",
			Mode:    examples.SnippetModeStandalone,
		})
		require.NoError(t, err)
		if snip == nil {
			continue
		}
		cmdDir := filepath.Join(outDir, "cmd", fmt.Sprintf("edge%02d", i))
		require.NoError(t, os.MkdirAll(cmdDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(cmdDir, "main.go"), []byte(snip.Source), 0o644))
	}

	goBin := findGoBinary(t)
	cmd := exec.Command(goBin, "build", "./...")
	cmd.Dir = outDir
	cmd.Env = append(os.Environ(),
		"GOWORK=off",
		"GOPROXY=off",
		"GOCACHE="+t.TempDir(),
		"GOPATH="+t.TempDir(),
	)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "edge-case Go snippets failed to compile:\n%s", string(output))
}
