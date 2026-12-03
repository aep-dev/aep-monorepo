package golang

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/loader"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateStandaloneAndEmbeddedModes(t *testing.T) {
	oas := &openapi.OpenAPI{
		OpenAPI: "3.1.0",
		Info:    openapi.Info{Title: "Bookstore API", Version: "1.0.0"},
		Servers: []openapi.Server{{URL: "https://bookstore.example.com"}},
		Paths: map[string]*openapi.PathItem{
			"/publishers": {
				Post: &openapi.Operation{
					Parameters: []openapi.Parameter{
						{Name: "id", In: "query"},
						{Name: "request_id", In: "query"},
					},
					Responses: map[string]openapi.Response{
						"201": {
							Content: map[string]openapi.MediaType{
								"application/json": {Schema: &openapi.Schema{Ref: "#/components/schemas/publisher"}},
							},
						},
					},
				},
				Get: &openapi.Operation{
					Parameters: []openapi.Parameter{{Name: "filter", In: "query"}},
					Responses: map[string]openapi.Response{
						"200": {
							Content: map[string]openapi.MediaType{
								"application/json": {
									Schema: &openapi.Schema{
										Type: "object",
										Properties: map[string]openapi.Schema{
											"results":         {Type: "array", Items: &openapi.Schema{Ref: "#/components/schemas/publisher"}},
											"next_page_token": {Type: "string"},
										},
									},
								},
							},
						},
					},
				},
			},
			"/publishers/{publisher_id}": {
				Get: &openapi.Operation{
					Responses: map[string]openapi.Response{
						"200": {
							Content: map[string]openapi.MediaType{
								"application/json": {Schema: &openapi.Schema{Ref: "#/components/schemas/publisher"}},
							},
						},
					},
				},
				Patch: &openapi.Operation{
					Parameters: []openapi.Parameter{{Name: "If-Match", In: "header"}},
					Responses: map[string]openapi.Response{
						"200": {
							Content: map[string]openapi.MediaType{
								"application/json": {Schema: &openapi.Schema{Ref: "#/components/schemas/publisher"}},
							},
						},
					},
				},
				Delete: &openapi.Operation{
					Parameters: []openapi.Parameter{
						{Name: "force", In: "query"},
						{Name: "If-Match", In: "header"},
					},
					XAEPLongRunningOperation: &openapi.XAEPLongRunningOperation{
						Response: openapi.XAEPLongRunningOperationResponse{
							Schema: &openapi.Schema{Ref: "#/components/schemas/publisher"},
						},
					},
					Responses: map[string]openapi.Response{"200": {Description: "LRO"}},
				},
			},
		},
		Components: openapi.Components{
			SecuritySchemes: map[string]openapi.SecurityScheme{
				"apiKey": {Type: "apiKey", In: "header", Name: "X-API-Key"},
			},
			Schemas: map[string]openapi.Schema{
				"publisher": {
					Type:     "object",
					Required: []string{"name"},
					XAEPResource: &openapi.XAEPResource{
						Singular: "publisher",
						Plural:   "publishers",
						Patterns: []string{"/publishers/{publisher_id}"},
					},
					Properties: map[string]openapi.Schema{
						"path":   {Type: "string", ReadOnly: true},
						"etag":   {Type: "string", ReadOnly: true},
						"name":   {Type: "string"},
						"region": {Type: "string", XAEPField: &openapi.XAEPField{Behavior: []string{"IMMUTABLE"}}},
						"status": {Type: "string", Enum: []any{"ACTIVE", "INACTIVE"}},
					},
				},
			},
		},
	}

	apiSpec, err := api.GetAPI(oas, "", "")
	require.NoError(t, err)
	spec, err := model.Lower(apiSpec, oas)
	require.NoError(t, err)

	// Standalone generation.
	files, err := Generator{}.Generate(spec, gen.Options{
		Module: "github.com/acme/bookstore-go",
	})
	require.NoError(t, err)

	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = string(f.Content)
	}
	assert.Contains(t, byPath, "go.mod")
	assert.Contains(t, byPath, "internal/runtime/runtime.go")
	assert.Contains(t, byPath, "opt.go")
	assert.Contains(t, byPath, "errors.go")
	assert.Contains(t, byPath, "options.go")
	assert.Contains(t, byPath, "operation.go")
	assert.Contains(t, byPath, "types.go")
	assert.Contains(t, byPath, "client.go")
	assert.Contains(t, byPath, "publisher.go")
	assert.Contains(t, byPath, "README.md")
	assert.Contains(t, byPath, "SKILL.md")

	// Zero external deps in go.mod.
	assert.NotContains(t, byPath["go.mod"], "require")
	assert.Contains(t, byPath["go.mod"], "module github.com/acme/bookstore-go")

	// Verify immutable field excluded from UpdatePublisherInput, and Opt[T] with omitzero used.
	assert.Contains(t, byPath["publisher.go"], "type UpdatePublisherInput struct")
	assert.Contains(t, byPath["publisher.go"], "`json:\"name,omitzero\"`")
	assert.Contains(t, byPath["publisher.go"], "Opt[string]")
	assert.NotContains(t, byPath["publisher.go"], `json:"region,omitzero"`)
	assert.Contains(t, byPath["publisher.go"], "runtime.NewUUID()")
	assert.Contains(t, byPath["publisher.go"], "Operation[struct{}, any]")
	assert.Contains(t, byPath["options.go"], "func WithAPIKey(apiKey string) ClientOption")

	// Embedded mode (used by Terraform provider generator).
	embedded, err := GeneratePackage(spec, PackageOptions{
		PackageName:       "sdk",
		RuntimeImportPath: "github.com/acme/terraform-provider-bookstore/internal/sdk/internal/runtime",
		PathPrefix:        "internal/sdk",
		EmitGoMod:         false,
		EmitDocs:          false,
	})
	require.NoError(t, err)
	embPaths := map[string]string{}
	for _, f := range embedded {
		embPaths[f.Path] = string(f.Content)
	}
	assert.NotContains(t, embPaths, "internal/sdk/go.mod")
	assert.NotContains(t, embPaths, "internal/sdk/README.md")
	assert.Contains(t, embPaths, "internal/sdk/client.go")
	assert.Contains(t, embPaths["internal/sdk/client.go"], `"github.com/acme/terraform-provider-bookstore/internal/sdk/internal/runtime"`)
}

func TestGenerateDeterminismFromAEPCYAML(t *testing.T) {
	rawYAML := `
name: "bookstore.example.com"
server_url: "http://localhost:8081"
resources:
  publisher:
    singular: "publisher"
    plural: "publishers"
    schema:
      type: object
      properties:
        description:
          type: string
    methods:
      create:
        supports_user_settable_create: true
      get: {}
      list: {}
      update: {}
      delete: {}
  book:
    singular: "book"
    plural: "books"
    parents: ["publisher"]
    schema:
      type: object
      required: ["title", "published"]
      properties:
        title:
          type: string
        published:
          type: boolean
        authors:
          type: array
          items:
            type: object
            properties:
              given_name:
                type: string
              family_name:
                type: string
    methods:
      create:
        supports_user_settable_create: true
      get: {}
      list: {}
      update: {}
      delete: {}
`
	dir := t.TempDir()
	specFile := filepath.Join(dir, "bookstore.yaml")
	require.NoError(t, os.WriteFile(specFile, []byte(rawYAML), 0o644))

	loaded, err := loader.Load(specFile, loader.Options{})
	require.NoError(t, err)
	spec, err := model.Lower(loaded.API, loaded.OpenAPI)
	require.NoError(t, err)

	first, err := Generator{}.Generate(spec, gen.Options{Module: "example.com/bookstore"})
	require.NoError(t, err)
	second, err := Generator{}.Generate(spec, gen.Options{Module: "example.com/bookstore"})
	require.NoError(t, err)
	assert.Equal(t, first, second)
}

func TestGeneratePathFieldCollisionAndCustomHTTPVerbs(t *testing.T) {
	spec := &model.Spec{
		Name:      "test-api",
		ServerURL: "https://example.com",
		Resources: []*model.Resource{
			{
				Singular:       "item",
				Plural:         "items",
				SnakeSingular:  "item",
				SnakePlural:    "items",
				PascalSingular: "Item",
				PascalPlural:   "Items",
				Patterns: []model.Pattern{
					{
						Template:           "items/{item_id}",
						CollectionTemplate: "items",
						Segments:           []string{"items", "{item_id}"},
						CollectionSegment:  "items",
						IDParam:            &model.PathParam{RawName: "item_id", SnakeName: "item_id", CamelName: "itemID", PascalName: "ItemID"},
					},
				},
				// Non-"path" JSON property whose PascalCase name collides with synthesized "Path".
				ReadFields: []*model.Field{
					{JSONName: "path_", SnakeName: "path", PascalName: "Path", CamelName: "path", Type: &model.TypeRef{Kind: model.TypeString}},
				},
				Methods: model.ResourceMethods{Get: &model.GetMethod{}},
				CustomMethods: []*model.CustomMethod{
					{Name: "replace", PascalName: "Replace", HTTPMethod: "PUT"},
					{Name: "tweak", PascalName: "Tweak", HTTPMethod: "PATCH"},
					{Name: "purge", PascalName: "Purge", HTTPMethod: "DELETE"},
				},
			},
		},
	}

	files, err := Generator{}.Generate(spec, gen.Options{Module: "example.com/testapi"})
	require.NoError(t, err)

	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = string(f.Content)
	}
	assert.Contains(t, byPath["item.go"], `Path string `+"`json:\"path_,omitempty\"`")
	assert.Contains(t, byPath["item.go"], `Path2 string `+"`json:\"path,omitempty\"`")
	assert.Contains(t, byPath["item.go"], "http.MethodPut")
	assert.Contains(t, byPath["item.go"], "http.MethodPatch")
	assert.Contains(t, byPath["item.go"], "http.MethodDelete")
	assert.Contains(t, byPath["internal/runtime/runtime.go"], "math.IsInf(f, 0) || f >= float64(max)")

	// GET custom method with a non-nil RequestType should fail explicitly.
	spec.Resources[0].CustomMethods = []*model.CustomMethod{
		{
			Name:        "search",
			PascalName:  "Search",
			HTTPMethod:  "GET",
			RequestType: &model.TypeRef{Kind: model.TypeObject, RefName: "SearchRequest"},
		},
	}
	_, err = Generator{}.Generate(spec, gen.Options{Module: "example.com/testapi"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "GET with a request body schema")
}
