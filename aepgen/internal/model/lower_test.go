package model

import (
	"encoding/json"
	"testing"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLowerFullFeaturesAndDeterminism(t *testing.T) {
	minLen := 2
	maxLen := 100
	minPrice := 0.0

	oas := &openapi.OpenAPI{
		OpenAPI: "3.1.0",
		Info: openapi.Info{
			Title:       "Bookstore API",
			Description: "AEP Bookstore",
			Version:     "2.0.0",
			Contact:     openapi.Contact{Name: "AEP", Email: "aep@example.com"},
		},
		Servers: []openapi.Server{{URL: "https://api.bookstore.example.com/"}},
		Paths: map[string]*openapi.PathItem{
			"/publishers": {
				Get: &openapi.Operation{
					Parameters: []openapi.Parameter{
						{Name: "filter", In: "query"},
						{Name: "order_by", In: "query"},
						{Name: "skip", In: "query"},
					},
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
				Post: &openapi.Operation{
					Parameters: []openapi.Parameter{
						{Name: "id", In: "query"},
						{Name: "request_id", In: "query"},
					},
					Responses: map[string]openapi.Response{
						"201": {
							Content: map[string]openapi.MediaType{
								"application/json": {
									Schema: &openapi.Schema{Ref: "#/components/schemas/publisher"},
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
								"application/json": {
									Schema: &openapi.Schema{Ref: "#/components/schemas/publisher"},
								},
							},
						},
					},
				},
				Patch: &openapi.Operation{
					Parameters: []openapi.Parameter{{Name: "If-Match", In: "header"}},
					Responses: map[string]openapi.Response{
						"200": {
							Content: map[string]openapi.MediaType{
								"application/json": {
									Schema: &openapi.Schema{Ref: "#/components/schemas/publisher"},
								},
							},
						},
					},
				},
				Delete: &openapi.Operation{
					Parameters: []openapi.Parameter{
						{Name: "force", In: "query"},
						{Name: "If-Match", In: "header"},
					},
					Responses: map[string]openapi.Response{"204": {Description: "Deleted"}},
				},
			},
			"/publishers/{publisher_id}/books": {
				Post: &openapi.Operation{
					Parameters: []openapi.Parameter{{Name: "id", In: "query"}},
					Responses: map[string]openapi.Response{
						"201": {
							Content: map[string]openapi.MediaType{
								"application/json": {
									Schema: &openapi.Schema{Ref: "#/components/schemas/book"},
								},
							},
						},
					},
				},
				Get: &openapi.Operation{
					Responses: map[string]openapi.Response{
						"200": {
							Content: map[string]openapi.MediaType{
								"application/json": {
									Schema: &openapi.Schema{
										Type: "object",
										Properties: map[string]openapi.Schema{
											"results":         {Type: "array", Items: &openapi.Schema{Ref: "#/components/schemas/book"}},
											"next_page_token": {Type: "string"},
											"unreachable":     {Type: "array", Items: &openapi.Schema{Type: "string"}},
										},
									},
								},
							},
						},
					},
				},
			},
			"/publishers/{publisher_id}/books/{book_id}": {
				Get: &openapi.Operation{
					Responses: map[string]openapi.Response{
						"200": {
							Content: map[string]openapi.MediaType{
								"application/json": {
									Schema: &openapi.Schema{Ref: "#/components/schemas/book"},
								},
							},
						},
					},
				},
			},
			"/publishers/{publisher_id}/books/{book_id}:archive": {
				Post: &openapi.Operation{
					XAEPLongRunningOperation: &openapi.XAEPLongRunningOperation{
						Response: openapi.XAEPLongRunningOperationResponse{
							Schema: &openapi.Schema{
								Type: "object",
								Properties: map[string]openapi.Schema{
									"archived": {Type: "boolean"},
								},
							},
						},
					},
					RequestBody: &openapi.RequestBody{
						Content: map[string]openapi.MediaType{
							"application/json": {Schema: &openapi.Schema{Type: "object"}},
						},
					},
					Responses: map[string]openapi.Response{
						"200": {
							Content: map[string]openapi.MediaType{
								"application/json": {Schema: &openapi.Schema{Type: "object"}},
							},
						},
					},
				},
			},
		},
		Components: openapi.Components{
			SecuritySchemes: map[string]openapi.SecurityScheme{
				"bearerAuth": {Type: "http", Scheme: "bearer", BearerFormat: "JWT"},
				"apiKeyAuth": {Type: "apiKey", In: "header", Name: "X-API-Key"},
			},
			Schemas: map[string]openapi.Schema{
				"publisher": {
					Type:     "object",
					Required: []string{"display_name"},
					XAEPResource: &openapi.XAEPResource{
						Singular: "publisher",
						Plural:   "publishers",
						Patterns: []string{"/publishers/{publisher_id}"},
					},
					Properties: map[string]openapi.Schema{
						"path": {Type: "string", ReadOnly: true},
						"etag": {Type: "string", ReadOnly: true},
						"display_name": {
							Type:      "string",
							MinLength: &minLen,
							MaxLength: &maxLen,
						},
						"region": {
							Type:      "string",
							XAEPField: &openapi.XAEPField{Behavior: []string{"IMMUTABLE", "REQUIRED"}},
						},
						"create_time": {
							Type:      "string",
							Format:    "date-time",
							XAEPField: &openapi.XAEPField{Behavior: []string{"OUTPUT_ONLY"}},
						},
						"secret_key": {
							Type:      "string",
							WriteOnly: true,
						},
					},
				},
				"book": {
					Type:     "object",
					Required: []string{"title"},
					XAEPResource: &openapi.XAEPResource{
						Singular: "book",
						Plural:   "books",
						Parents:  []string{"publisher"},
						Patterns: []string{"/publishers/{publisher_id}/books/{book_id}"},
					},
					Properties: map[string]openapi.Schema{
						"path":  {Type: "string", ReadOnly: true},
						"title": {Type: "string"},
						"price": {Type: "number", Format: "double", Minimum: &minPrice},
						"status": {
							Type: "string",
							Enum: []any{"DRAFT", "PUBLISHED", "ARCHIVED"},
						},
						"tags": {
							Type:        "array",
							UniqueItems: true,
							Items:       &openapi.Schema{Type: "string"},
						},
						"authors": {
							Type: "array",
							Items: &openapi.Schema{
								Type: "object",
								Properties: map[string]openapi.Schema{
									"given_name":  {Type: "string"},
									"family_name": {Type: "string"},
								},
							},
						},
						"labels": {
							Type:                 "object",
							AdditionalProperties: json.RawMessage(`{"type":"string"}`),
						},
						"metadata": {
							Ref: "#/components/schemas/GoogleProtobufValue",
						},
						"related": {
							Ref: "#/components/schemas/book",
						},
					},
				},
			},
		},
	}

	apiSpec, err := api.GetAPI(oas, "", "")
	require.NoError(t, err)

	spec, err := Lower(apiSpec, oas)
	require.NoError(t, err)

	assert.Equal(t, "Bookstore API", spec.Name)
	assert.Equal(t, "https://api.bookstore.example.com", spec.ServerURL)
	assert.True(t, spec.HasOperationsResource)
	assert.Equal(t, "operations/{operation_id}", spec.OperationsPattern)

	// Auth schemes sorted by name.
	require.Len(t, spec.AuthSchemes, 2)
	assert.Equal(t, AuthKindAPIKey, spec.AuthSchemes[0].Kind)
	assert.Equal(t, "X-API-Key", spec.AuthSchemes[0].ParamName)
	assert.Equal(t, AuthKindBearer, spec.AuthSchemes[1].Kind)

	// Resources sorted by singular: book, publisher.
	require.Len(t, spec.Resources, 2)
	book := spec.Resources[0]
	pub := spec.Resources[1]
	assert.Equal(t, "book", book.Singular)
	assert.Equal(t, "publisher", pub.Singular)

	// Publisher field views (Read / Create / Update).
	assert.True(t, pub.HasETag)
	readNames := fieldJSONNames(pub.ReadFields)
	createNames := fieldJSONNames(pub.CreateFields)
	updateNames := fieldJSONNames(pub.UpdateFields)
	assert.Equal(t, []string{"create_time", "display_name", "etag", "path", "region"}, readNames)
	assert.Equal(t, []string{"display_name", "region", "secret_key"}, createNames)
	assert.Equal(t, []string{"display_name", "secret_key"}, updateNames)

	// Book parent params and hoisted inline types.
	pat := book.PrimaryPattern()
	assert.Equal(t, "publishers/{publisher_id}/books/{book_id}", pat.Template)
	assert.Equal(t, "publishers/{publisher_id}/books", pat.CollectionTemplate)
	require.Len(t, pat.ParentParams, 1)
	assert.Equal(t, "publisher_id", pat.ParentParams[0].RawName)
	require.NotNil(t, pat.IDParam)
	assert.Equal(t, "book_id", pat.IDParam.RawName)

	// Check hoisted types (BookAuthor, BookStatus, ArchiveBookResponse).
	typeByName := map[string]*NamedType{}
	for _, nt := range spec.Types {
		typeByName[nt.Name] = nt
	}
	require.Contains(t, typeByName, "BookAuthor")
	assert.Equal(t, NamedTypeObject, typeByName["BookAuthor"].Kind)
	require.Contains(t, typeByName, "BookStatus")
	assert.Equal(t, NamedTypeEnum, typeByName["BookStatus"].Kind)
	assert.Len(t, typeByName["BookStatus"].EnumValues, 3)
	require.Contains(t, typeByName, "ArchiveBookResponse")

	// Check special field types on book: recursive ref, free-form JSON, map, uniqueItems array.
	fieldByName := map[string]*Field{}
	for _, f := range book.Fields {
		fieldByName[f.JSONName] = f
	}
	assert.True(t, fieldByName["related"].Type.Recursive)
	assert.Equal(t, "Book", fieldByName["related"].Type.RefName)
	assert.True(t, fieldByName["metadata"].Type.IsFreeFormJSON)
	assert.Equal(t, TypeMap, fieldByName["labels"].Type.Kind)
	assert.Equal(t, TypeString, fieldByName["labels"].Type.Elem.Kind)
	assert.True(t, fieldByName["tags"].Type.UniqueItems)

	// Check custom method on book.
	require.Len(t, book.CustomMethods, 1)
	assert.Equal(t, "archive", book.CustomMethods[0].Name)
	assert.True(t, book.CustomMethods[0].IsLongRunning)
	assert.Nil(t, book.CustomMethods[0].RequestType)
	require.NotNil(t, book.CustomMethods[0].ResponseType)
	assert.Equal(t, "ArchiveBookResponse", book.CustomMethods[0].ResponseType.RefName)

	// Determinism check across repeated lowerings + JSON IR serialization.
	firstJSON, err := spec.ToJSON()
	require.NoError(t, err)
	for range 5 {
		again, err := Lower(apiSpec, oas)
		require.NoError(t, err)
		nextJSON, err := again.ToJSON()
		require.NoError(t, err)
		assert.Equal(t, string(firstJSON), string(nextJSON))
	}
}

func TestToSnakeAndPascalNaming(t *testing.T) {
	assert.Equal(t, "display_name", ToSnakeCase("displayName"))
	assert.Equal(t, "book_edition", ToSnakeCase("book-edition"))
	assert.Equal(t, "type", ToSnakeCase("@type"))
	assert.Equal(t, "BookEdition", ToPascalCase("book-edition"))
	assert.Equal(t, "PublisherID", ToPascalCase("publisher_id"))
	assert.Equal(t, "ISBN", ToPascalCase("isbn"))
	assert.Equal(t, "publisherID", ToCamelCase("publisher_id"))
}

func TestLowerRecursiveCompositionAndRefCycles(t *testing.T) {
	oas := &openapi.OpenAPI{
		OpenAPI: "3.1.0",
		Servers: []openapi.Server{{URL: "https://example.com"}},
		Paths: map[string]*openapi.PathItem{
			"/nodes/{node_id}": {
				Get: &openapi.Operation{
					Responses: map[string]openapi.Response{
						"200": {
							Content: map[string]openapi.MediaType{
								"application/json": {
									Schema: &openapi.Schema{Ref: "#/components/schemas/node"},
								},
							},
						},
					},
				},
			},
		},
		Components: openapi.Components{
			Schemas: map[string]openapi.Schema{
				"node": {
					Type: "object",
					XAEPResource: &openapi.XAEPResource{
						Singular: "node",
						Plural:   "nodes",
						Patterns: []string{"/nodes/{node_id}"},
					},
					Properties: map[string]openapi.Schema{
						"path":   {Type: "string", ReadOnly: true},
						"expr":   {Ref: "#/components/schemas/Expr"},
						"nested": {Ref: "#/components/schemas/Composite"},
						"loop":   {Ref: "#/components/schemas/AliasA"},
					},
				},
				// Self-referential oneOf component schema.
				"Expr": {
					OneOf: []openapi.Schema{
						{Type: "string"},
						{
							Type: "object",
							Properties: map[string]openapi.Schema{
								"child": {Ref: "#/components/schemas/Expr"},
							},
						},
					},
				},
				// Self-referential allOf component schema.
				"Composite": {
					AllOf: []openapi.Schema{
						{
							Type: "object",
							Properties: map[string]openapi.Schema{
								"label": {Type: "string"},
								"self":  {Ref: "#/components/schemas/Composite"},
							},
						},
					},
				},
				// Direct $ref -> $ref cycle.
				"AliasA": {Ref: "#/components/schemas/AliasB"},
				"AliasB": {Ref: "#/components/schemas/AliasA"},
			},
		},
	}

	apiSpec, err := api.GetAPI(oas, "", "")
	require.NoError(t, err)

	spec, err := Lower(apiSpec, oas)
	require.NoError(t, err)

	typeByName := map[string]*NamedType{}
	for _, nt := range spec.Types {
		typeByName[nt.Name] = nt
	}
	require.Contains(t, typeByName, "Expr")
	assert.Equal(t, NamedTypeUnion, typeByName["Expr"].Kind)
	assert.NotContains(t, typeByName, "Expr2", "self-referential oneOf must reuse Expr instead of allocating Expr2")

	require.Contains(t, typeByName, "Composite")
	assert.Equal(t, NamedTypeObject, typeByName["Composite"].Kind)
	assert.NotContains(t, typeByName, "Composite2", "self-referential allOf must reuse Composite instead of allocating Composite2")

	var loopField *Field
	for _, f := range spec.Resources[0].Fields {
		if f.JSONName == "loop" {
			loopField = f
		}
	}
	require.NotNil(t, loopField)
	assert.True(t, loopField.Type.Recursive)
	assert.True(t, loopField.Type.IsFreeFormJSON)
}

func fieldJSONNames(fields []*Field) []string {
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.JSONName)
	}
	return out
}
