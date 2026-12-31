package openapi

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizePathPrefix(t *testing.T) {
	assert.Equal(t, "", NormalizePathPrefix(""))
	assert.Equal(t, "", NormalizePathPrefix(" / "))
	assert.Equal(t, "/v1", NormalizePathPrefix("v1/"))
	assert.Equal(t, "/api/v2", NormalizePathPrefix("/api/v2/"))
}

func TestOpenAPIExampleExtractionAndHelpers(t *testing.T) {
	const raw = `{
		"openapi": "3.1.0",
		"info": { "title": "Test", "version": "1.0.0" },
		"paths": {
			"/books/{book_id}": {
				"patch": {
					"requestBody": {
						"content": {
							"application/merge-patch+json": {
								"schema": { "$ref": "#/components/schemas/book" },
								"examples": {
									"reprice": { "$ref": "#/components/examples/Reprice" }
								}
							}
						}
					},
					"responses": {
						"200": { "description": "OK" }
					}
				}
			}
		},
		"components": {
			"examples": {
				"Reprice": {
					"summary": "Update price",
					"value": { "price_cents": 1999000001 }
				}
			},
			"schemas": {
				"book_base": {
					"type": "object",
					"examples": [
						{ "path": "books/dune", "price_cents": 2499000001 }
					]
				},
				"book": {
					"allOf": [{ "$ref": "#/components/schemas/book_base" }],
					"x-aep-resource": { "singular": "book", "plural": "books" }
				}
			}
		}
	}`

	var doc OpenAPI
	require.NoError(t, json.Unmarshal([]byte(raw), &doc))

	name, schema := doc.FindResourceSchema("book", "Book", "book")
	assert.Equal(t, "book", name)
	require.NotNil(t, schema)

	schemaExs := doc.ExtractSchemaExamples(schema)
	require.Len(t, schemaExs, 1)
	decoded, err := DecodeJSONValue(schemaExs[0])
	require.NoError(t, err)
	assert.Equal(t, int64(2499000001), decoded.(map[string]any)["price_cents"])

	op := doc.GetOperation("/books/{book_id}", "PATCH")
	require.NotNil(t, op)
	assert.Equal(t, JSON_MERGE_PATCH, doc.PreferredRequestContentType(op, APPLICATION_JSON))
	assert.Equal(t, "200", doc.PreferredSuccessStatus(op, "204"))

	reqEx := doc.ExtractOperationRequestExample(op, false)
	require.NotEmpty(t, reqEx)
	decodedReq, err := DecodeJSONValue(reqEx)
	require.NoError(t, err)
	assert.Equal(t, int64(1999000001), decodedReq.(map[string]any)["price_cents"])

	multiOp := &Operation{
		RequestBody: &RequestBody{
			Content: map[string]MediaType{
				JSON_MERGE_PATCH: {},
				APPLICATION_JSON: {},
			},
		},
		Responses: map[string]Response{
			"200": {Description: "OK"},
			"201": {Description: "Created"},
		},
	}
	assert.Equal(t, APPLICATION_JSON, doc.PreferredRequestContentType(multiOp, APPLICATION_JSON))
	assert.Equal(t, JSON_MERGE_PATCH, doc.PreferredRequestContentType(multiOp, JSON_MERGE_PATCH))
	assert.Equal(t, "201", doc.PreferredSuccessStatus(multiOp, "201"))
	assert.Equal(t, "200", doc.PreferredSuccessStatus(multiOp, "200"))
}
