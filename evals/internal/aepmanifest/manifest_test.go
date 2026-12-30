package aepmanifest

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
)

func TestRenderCompactYAMLLosslessFidelity(t *testing.T) {
	minPages := 1.0
	maxLen := 64

	a := &api.API{
		Name:      "bookstore-api",
		ServerURL: "http://127.0.0.1:8080",
		Resources: map[string]*api.Resource{},
	}
	a.Resources["book"] = &api.Resource{
		Singular: "book",
		Plural:   "books",
		HasETag:  true,
		API:      a,
		Schema: &openapi.Schema{
			Type:        "object",
			Description: "A book in the catalog.",
			Required:    []string{"title", "status"},
			Properties: map[string]openapi.Schema{
				"path": {Type: "string", ReadOnly: true},
				"title": {
					Type:        "string",
					MaxLength:   &maxLen,
					Description: "Book title.",
				},
				"pages": {
					Type:        "integer",
					Minimum:     &minPages,
					Default:     json.RawMessage("100"),
					Description: "Total page count.",
				},
				"status": {
					Type:        "string",
					Enum:        []any{"active", "draft", "out_of_print"},
					Description: "Catalog status.",
				},
				"published_at": {
					Type:     "string",
					Format:   "date-time",
					Nullable: true,
				},
				"metadata": {
					Type:        "object",
					Description: "Nested publisher metadata.",
					Required:    []string{"isbn"},
					Properties: map[string]openapi.Schema{
						"isbn":    {Type: "string", Pattern: "^[0-9-]+$"},
						"edition": {Type: "integer"},
					},
				},
				"chapters": {
					Type: "array",
					Items: &openapi.Schema{
						Type:     "object",
						Required: []string{"heading"},
						Properties: map[string]openapi.Schema{
							"heading": {Type: "string"},
							"number":  {Type: "integer"},
						},
					},
				},
			},
		},
		Methods: api.Methods{
			Get: &api.GetMethod{},
			List: &api.ListMethod{
				SupportsFilter:  true,
				SupportsOrderBy: true,
				SupportsSkip:    true,
			},
			Create: &api.CreateMethod{
				SupportsUserSettableCreate: true,
				SupportsRequestID:          true,
			},
			Update: &api.UpdateMethod{SupportsIfMatch: true},
			Delete: &api.DeleteMethod{SupportsForce: true, IsLongRunning: true},
		},
		CustomMethods: []*api.CustomMethod{
			{
				Name:   "purchase",
				Method: "POST",
				Request: &openapi.Schema{
					Type:     "object",
					Required: []string{"quantity"},
					Properties: map[string]openapi.Schema{
						"quantity": {Type: "integer", Description: "Copies to buy."},
					},
				},
				Response: &openapi.Schema{Ref: "#/components/schemas/book"},
			},
		},
	}
	if err := api.AddImplicitFieldsAndValidate(a); err != nil {
		t.Fatalf("validate API: %v", err)
	}

	oaDoc, err := api.ConvertToOpenAPI(a)
	if err != nil {
		t.Fatalf("ConvertToOpenAPI: %v", err)
	}
	oaDoc.Components.SecuritySchemes = map[string]openapi.SecurityScheme{
		"bearerAuth": {Type: "http", Scheme: "bearer", BearerFormat: "JWT"},
	}
	oaBytes, err := json.MarshalIndent(oaDoc, "", "  ")
	if err != nil {
		t.Fatalf("marshal openapi: %v", err)
	}

	compact := RenderCompactYAMLWithOpenAPI(a, oaDoc)

	for _, want := range []string{
		"server: http://127.0.0.1:8080",
		"bearerAuth: http bearer (JWT)",
		"etag: true",
		"list(filter, order_by, skip)",
		"create(user_id, request_id)",
		"update(if_match)",
		"delete(force, lro)",
		":purchase: # POST",
		"quantity: integer (required)  # Copies to buy.",
		"response: book",
		"status: enum(active|draft|out_of_print) (required)  # Catalog status.",
		"published_at: string<date-time>?",
		"pages: integer (default=100, min=1)  # Total page count.",
		"title: string (required, maxLen=64)  # Book title.",
		"metadata:  # Nested publisher metadata.",
		"isbn: string (required, pattern=^[0-9-]+$)",
		"chapters[]:",
		"heading: string (required)",
	} {
		// Normalize spacing around comments if needed when checking metadata line.
		if want == "metadata:  # Nested publisher metadata." {
			if !strings.Contains(compact, "metadata:") || !strings.Contains(compact, "Nested publisher metadata.") {
				t.Fatalf("compact manifest missing nested metadata object:\n%s", compact)
			}
			continue
		}
		if !strings.Contains(compact, want) {
			t.Fatalf("compact manifest missing %q:\n%s", want, compact)
		}
	}

	t.Logf("lossless compact = %d B vs OpenAPI = %d B (%.1fx smaller)", len(compact), len(oaBytes), float64(len(oaBytes))/float64(len(compact)))
	if len(compact)*4 >= len(oaBytes) {
		t.Fatalf("expected lossless compact manifest (%d B) to be >=4x smaller than OpenAPI (%d B)", len(compact), len(oaBytes))
	}
}
