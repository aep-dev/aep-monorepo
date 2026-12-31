package overlay_test

import (
	"testing"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/docs/overlay"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/examples"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen/golang"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen/terraform"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/loader"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/ghodss/yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const overlayExamplesOpenAPI = `
openapi: "3.1.0"
info:
  title: Bookstore Examples API
  version: "1.0.0"
servers:
  - url: https://bookstore.example.com
paths:
  /publishers:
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
      x-codeSamples:
        - lang: python
          label: Python
          source: "client.publishers.create(id='penguin')"
          x-custom: keep-me
        - lang: go
          label: Go
          source: "// hand-written Go sample must win"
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
              example:
                path: publishers/hand-authored
                description: "Must not be overwritten"
    patch:
      operationId: UpdatePublisher
      parameters:
        - name: publisher_id
          in: path
          required: true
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
        founded_year: { type: integer, format: int64 }
      examples:
        - path: publishers/penguin
          description: "Penguin Random House"
          founded_year: 1935000001
        - path: publishers/penguin
          description: "Penguin Random House Global"
          founded_year: 1935000001
`

func TestOverlayPasses4And5AndIdempotency(t *testing.T) {
	jsonBytes, err := yaml.YAMLToJSON([]byte(overlayExamplesOpenAPI))
	require.NoError(t, err)
	loaded, err := loader.LoadBytes(jsonBytes, "bookstore.json", loader.Options{})
	require.NoError(t, err)
	spec, err := model.Lower(loaded.API, loaded.OpenAPI)
	require.NoError(t, err)
	rawJSON, err := loaded.OpenAPIJSON()
	require.NoError(t, err)

	opts := overlay.Options{
		CodeSamples: []overlay.SnippetTarget{
			{Renderer: examples.CurlRenderer{}},
			{
				Renderer: golang.Generator{},
				Options: examples.SnippetOptions{
					Module:  "github.com/acme/bookstore-go",
					Package: "bookstore",
					Mode:    examples.SnippetModeCall,
				},
			},
			{
				Renderer: examples.AEPCLIRenderer{},
				Options:  examples.SnippetOptions{CLI: "aepcli bookstore"},
			},
			{
				Renderer: terraform.Generator{},
				Options:  examples.SnippetOptions{Provider: "bookstore"},
			},
		},
	}

	res, err := overlay.Generate(spec, rawJSON, opts)
	require.NoError(t, err)
	assert.Empty(t, res.Diagnostics)
	require.True(t, res.HasActions())

	// Verify Overlay 1.0.0 array-rewrite safety: rewriting CreatePublisher's existing
	// x-codeSamples must emit a preceding `remove: true` on `$['paths']['/publishers']['post']['x-codeSamples']`.
	var sawRemoveCodeSamples bool
	for _, a := range res.Overlay.Actions {
		if a.Remove && a.Target == "$['paths']['/publishers']['post']['x-codeSamples']" {
			sawRemoveCodeSamples = true
			break
		}
	}
	assert.True(t, sawRemoveCodeSamples, "expected remove: true before rewriting existing x-codeSamples array")

	// Apply the overlay and inspect merged document.
	mergedYAML, err := overlay.Apply(rawJSON, res.Overlay)
	require.NoError(t, err)
	var merged map[string]any
	require.NoError(t, yaml.Unmarshal(mergedYAML, &merged))

	paths := merged["paths"].(map[string]any)
	createOp := paths["/publishers"].(map[string]any)["post"].(map[string]any)
	getOp := paths["/publishers/{publisher_id}"].(map[string]any)["get"].(map[string]any)
	patchOp := paths["/publishers/{publisher_id}"].(map[string]any)["patch"].(map[string]any)
	deleteOp := paths["/publishers/{publisher_id}"].(map[string]any)["delete"].(map[string]any)

	// Pass 4: CreatePublisher requestBody & 201 response examples projected accurately.
	createReqMedia := createOp["requestBody"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)
	createReqEx := createReqMedia["example"].(map[string]any)
	assert.NotContains(t, createReqEx, "path")
	assert.Equal(t, "Penguin Random House", createReqEx["description"])

	createRespMedia := createOp["responses"].(map[string]any)["201"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)
	createRespEx := createRespMedia["example"].(map[string]any)
	assert.Equal(t, "publishers/penguin", createRespEx["path"])

	// Pass 4 non-destructive: GetPublisher already had an author `example`, which must be preserved verbatim.
	getRespEx := getOp["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["example"].(map[string]any)
	assert.Equal(t, "publishers/hand-authored", getRespEx["path"])
	assert.Equal(t, "Must not be overwritten", getRespEx["description"])

	// Pass 4: UpdatePublisher PATCH example contains diff only.
	patchReqEx := patchOp["requestBody"].(map[string]any)["content"].(map[string]any)["application/merge-patch+json"].(map[string]any)["example"].(map[string]any)
	assert.Equal(t, "Penguin Random House Global", patchReqEx["description"])
	assert.NotContains(t, patchReqEx, "founded_year")

	// Pass 5: CreatePublisher preserves author Python (with unknown x-custom) and author Go sample,
	// and appends generated cURL, aepcli, and Terraform tabs.
	createSamples := createOp["x-codeSamples"].([]any)
	labels := make([]string, 0, len(createSamples))
	byLabel := make(map[string]map[string]any, len(createSamples))
	for _, raw := range createSamples {
		m := raw.(map[string]any)
		lbl := m["label"].(string)
		labels = append(labels, lbl)
		byLabel[lbl] = m
	}
	assert.Equal(t, []string{"Python", "Go", "cURL", "aepcli", "Terraform"}, labels)
	assert.Equal(t, "keep-me", byLabel["Python"]["x-custom"])
	assert.Equal(t, "// hand-written Go sample must win", byLabel["Go"]["source"])
	assert.Contains(t, byLabel["cURL"]["source"], "curl -X POST")
	assert.Contains(t, byLabel["aepcli"]["source"], "aepcli bookstore publisher create penguin")
	assert.Contains(t, byLabel["Terraform"]["source"], `resource "bookstore_publisher" "penguin"`)

	// Pass 5: DeletePublisher omits Terraform (declarative renderer returns nil), keeps cURL, Go, aepcli.
	delSamples := deleteOp["x-codeSamples"].([]any)
	delLabels := make([]string, 0, len(delSamples))
	for _, raw := range delSamples {
		delLabels = append(delLabels, raw.(map[string]any)["label"].(string))
	}
	assert.Equal(t, []string{"cURL", "Go", "aepcli"}, delLabels)

	// Strict idempotency: re-running Generate on the merged OpenAPI produces zero actions.
	mergedJSON, err := yaml.YAMLToJSON(mergedYAML)
	require.NoError(t, err)
	loaded2, err := loader.LoadBytes(mergedJSON, "merged.json", loader.Options{})
	require.NoError(t, err)
	spec2, err := model.Lower(loaded2.API, loaded2.OpenAPI)
	require.NoError(t, err)
	rawJSON2, err := loaded2.OpenAPIJSON()
	require.NoError(t, err)

	res2, err := overlay.Generate(spec2, rawJSON2, opts)
	require.NoError(t, err)
	assert.False(t, res2.HasActions(), "expected zero overlay actions on second pass, got %d: %+v", len(res2.Overlay.Actions), res2.Overlay.Actions)
	assert.Nil(t, res2.OverlayYAML)
}
