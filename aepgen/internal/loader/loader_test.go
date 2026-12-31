package loader

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sampleOpenAPIYAML = `
openapi: "3.1.0"
info:
  title: Bookstore API
  version: "1.0.0"
servers:
  - url: https://bookstore.example.com
paths:
  /publishers:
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
                    items:
                      $ref: "#/components/schemas/Publisher"
                  next_page_token:
                    type: string
    post:
      parameters:
        - name: id
          in: query
          schema:
            type: string
      responses:
        "201":
          description: Created
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Publisher"
  /publishers/{publisher_id}:
    get:
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Publisher"
components:
  schemas:
    Publisher:
      type: object
      properties:
        path:
          type: string
          readOnly: true
        description:
          type: string
`

const sampleAEPCYAML = `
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
`

func TestLoadOpenAPIYAMLAndJSON(t *testing.T) {
	dir := t.TempDir()
	yamlPath := filepath.Join(dir, "openapi.yaml")
	require.NoError(t, os.WriteFile(yamlPath, []byte(sampleOpenAPIYAML), 0o644))

	loaded, err := Load(yamlPath, Options{})
	require.NoError(t, err)
	assert.Equal(t, SourceKindOpenAPI, loaded.SourceKind)
	assert.Equal(t, "Bookstore API", loaded.API.Name)
	assert.Equal(t, "https://bookstore.example.com", loaded.API.ServerURL)
	require.Contains(t, loaded.API.Resources, "publisher")
	assert.NotNil(t, loaded.OpenAPI)
	assert.NotEmpty(t, loaded.RawOpenAPIJSON)
	rawJSON, err := loaded.OpenAPIJSON()
	require.NoError(t, err)
	assert.Contains(t, string(rawJSON), `"Bookstore API"`)

	// Override server URL
	loadedOverride, err := Load(yamlPath, Options{ServerURL: "http://127.0.0.1:9999"})
	require.NoError(t, err)
	assert.Equal(t, "http://127.0.0.1:9999", loadedOverride.API.ServerURL)
}

func TestLoadAEPCYAML(t *testing.T) {
	dir := t.TempDir()
	aepPath := filepath.Join(dir, "bookstore.yaml")
	require.NoError(t, os.WriteFile(aepPath, []byte(sampleAEPCYAML), 0o644))

	loaded, err := Load(aepPath, Options{})
	require.NoError(t, err)
	assert.Equal(t, SourceKindAEPYAML, loaded.SourceKind)
	assert.Equal(t, "bookstore.example.com", loaded.API.Name)
	assert.Equal(t, "http://localhost:8081", loaded.API.ServerURL)
	require.Contains(t, loaded.API.Resources, "publisher")
	assert.Nil(t, loaded.OpenAPI)
	convertedJSON, err := loaded.OpenAPIJSON()
	require.NoError(t, err)
	assert.Contains(t, string(convertedJSON), `"/publishers"`)
}

func TestLoadFromHTTPURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write([]byte(sampleOpenAPIYAML))
	}))
	defer srv.Close()

	loaded, err := Load(srv.URL+"/openapi.yaml", Options{HTTPClient: srv.Client()})
	require.NoError(t, err)
	assert.Equal(t, SourceKindOpenAPI, loaded.SourceKind)
	assert.Contains(t, loaded.API.Resources, "publisher")
}

func TestLoadInvalidInput(t *testing.T) {
	_, err := LoadBytes([]byte(`{"hello": "world"}`), "unknown.json", Options{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unable to detect input format")
}
