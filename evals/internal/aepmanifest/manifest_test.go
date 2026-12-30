package aepmanifest

import (
	"strings"
	"testing"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
)

func TestRenderCompactYAMLSizeAndContent(t *testing.T) {
	a := &api.API{
		Name:      "test-api",
		ServerURL: "http://127.0.0.1:8080",
		Resources: map[string]*api.Resource{},
	}
	a.Resources["tag"] = &api.Resource{
		Singular: "tag",
		Plural:   "tags",
		API:      a,
		Schema: &openapi.Schema{
			Type:        "object",
			Description: "A tag.",
			Required:    []string{"color"},
			Properties: map[string]openapi.Schema{
				"path":  {Type: "string", ReadOnly: true},
				"color": {Type: "string"},
				"items": {Type: "array", Items: &openapi.Schema{Type: "string"}},
			},
		},
		Methods: api.Methods{
			Get:    &api.GetMethod{},
			List:   &api.ListMethod{},
			Create: &api.CreateMethod{SupportsUserSettableCreate: true},
			Update: &api.UpdateMethod{},
			Delete: &api.DeleteMethod{},
		},
		CustomMethods: []*api.CustomMethod{
			{Name: "archive", Method: "POST"},
		},
	}
	if err := api.AddImplicitFieldsAndValidate(a); err != nil {
		t.Fatalf("validate API: %v", err)
	}

	oaBytes, err := a.ConvertToOpenAPIBytes()
	if err != nil {
		t.Fatalf("ConvertToOpenAPIBytes: %v", err)
	}
	compact := RenderCompactYAML(a)

	for _, want := range []string{
		"server: http://127.0.0.1:8080",
		"pattern: tags/{tag_id}",
		"methods: [get, list, create(user_id), update, delete, :archive]",
		"color: string (required)",
		"items: string[]",
	} {
		if !strings.Contains(compact, want) {
			t.Fatalf("compact manifest missing %q:\n%s", want, compact)
		}
	}
	if len(compact)*5 >= len(oaBytes) {
		t.Fatalf("expected compact manifest (%d B) to be at least 5x smaller than OpenAPI (%d B)", len(compact), len(oaBytes))
	}
}
