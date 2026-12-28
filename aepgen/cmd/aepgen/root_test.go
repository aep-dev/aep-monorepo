package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/docs/overlay"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/manifest"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const testSpecYAML = `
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
      list:
        supports_filter: true
      delete: {}
`

type stubGenerator struct{}

func (stubGenerator) Name() string { return "stub" }

func (stubGenerator) Generate(spec *model.Spec, opts gen.Options) ([]manifest.File, error) {
	return []manifest.File{
		{Path: "hello.txt", Content: []byte("api=" + spec.Name + "\n")},
	}, nil
}

func TestCLIInspectAndIR(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "bookstore.yaml")
	require.NoError(t, os.WriteFile(specPath, []byte(testSpecYAML), 0o644))

	// inspect text output
	var buf bytes.Buffer
	cmd := NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"inspect", specPath})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "bookstore.example.com")
	assert.Contains(t, buf.String(), "publisher")
	assert.Contains(t, buf.String(), "publishers/{publisher_id}")

	// ir JSON output
	buf.Reset()
	cmd = NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"ir", specPath})
	require.NoError(t, cmd.Execute())
	var parsed model.Spec
	require.NoError(t, json.Unmarshal(buf.Bytes(), &parsed))
	assert.Equal(t, "bookstore.example.com", parsed.Name)
	require.Len(t, parsed.Resources, 1)
	assert.Equal(t, "publisher", parsed.Resources[0].Singular)
}

func TestCLIGenerateWithStubTargetAndConfig(t *testing.T) {
	gen.Register(stubGenerator{})

	dir := t.TempDir()
	specPath := filepath.Join(dir, "bookstore.yaml")
	require.NoError(t, os.WriteFile(specPath, []byte(testSpecYAML), 0o644))

	outDir := filepath.Join(dir, "out")
	var buf bytes.Buffer
	cmd := NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"generate", "--lang", "stub", "-o", outDir, specPath})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "1 created")

	data, err := os.ReadFile(filepath.Join(outDir, "hello.txt"))
	require.NoError(t, err)
	assert.Equal(t, "api=bookstore.example.com\n", string(data))

	// Config-driven generation.
	cfgPath := filepath.Join(dir, "aepgen.yaml")
	cfgYAML := "spec: ./bookstore.yaml\ntargets:\n  - lang: stub\n    out: ./cfg-out\n"
	require.NoError(t, os.WriteFile(cfgPath, []byte(cfgYAML), 0o644))

	buf.Reset()
	cmd = NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"generate", "-c", cfgPath})
	require.NoError(t, cmd.Execute())
	data, err = os.ReadFile(filepath.Join(dir, "cfg-out", "hello.txt"))
	require.NoError(t, err)
	assert.Equal(t, "api=bookstore.example.com\n", string(data))
}

func TestCLIGenerateGoSDK(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "bookstore.yaml")
	require.NoError(t, os.WriteFile(specPath, []byte(testSpecYAML), 0o644))

	outDir := filepath.Join(dir, "sdk-go")
	var buf bytes.Buffer
	cmd := NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{
		"generate",
		"--lang", "go",
		"--module", "example.com/bookstore",
		"-o", outDir,
		specPath,
	})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "Generated go target")

	for _, rel := range []string{
		"go.mod",
		"client.go",
		"opt.go",
		"errors.go",
		"options.go",
		"publisher.go",
		"internal/runtime/runtime.go",
		"README.md",
		"SKILL.md",
		manifest.FileName,
	} {
		_, err := os.Stat(filepath.Join(outDir, rel))
		assert.NoError(t, err, "expected generated file %s to exist", rel)
	}
}

func TestCLIGenerateTerraformProvider(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "bookstore.yaml")
	require.NoError(t, os.WriteFile(specPath, []byte(testSpecYAML), 0o644))

	outDir := filepath.Join(dir, "terraform-provider-bookstore")
	var buf bytes.Buffer
	cmd := NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{
		"generate",
		"--lang", "terraform",
		"--provider", "bookstore",
		"--module", "example.com/terraform-provider-bookstore",
		"--registry-address", "registry.terraform.io/aep-dev/bookstore",
		"-o", outDir,
		specPath,
	})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "Generated terraform target")

	for _, rel := range []string{
		"main.go",
		"go.mod",
		"terraform-registry-manifest.json",
		".goreleaser.yml",
		"GNUmakefile",
		"README.md",
		"SKILL.md",
		"docs/index.md",
		"docs/resources/publisher.md",
		"docs/data-sources/publisher.md",
		"docs/data-sources/publishers.md",
		"examples/provider/provider.tf",
		"examples/resources/bookstore_publisher/resource.tf",
		"examples/resources/bookstore_publisher/import.sh",
		"internal/sdk/client.go",
		"internal/provider/provider.go",
		"internal/provider/helpers.go",
		"internal/provider/resource_publisher.go",
		"internal/provider/data_source_publisher.go",
		"internal/provider/data_source_publishers.go",
		manifest.FileName,
	} {
		_, err := os.Stat(filepath.Join(outDir, rel))
		assert.NoError(t, err, "expected generated file %s to exist", rel)
	}
}

func TestCLIDocsOverlay(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "bookstore.yaml")
	require.NoError(t, os.WriteFile(specPath, []byte(testSpecYAML), 0o644))

	// 1. Default stdout output parsed structurally as an OpenAPI Overlay v1.0.0 document.
	var buf bytes.Buffer
	cmd := NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"docs", "overlay", specPath})
	require.NoError(t, cmd.Execute())

	var parsedOverlay overlay.Document
	require.NoError(t, yaml.Unmarshal(buf.Bytes(), &parsedOverlay))
	assert.Equal(t, overlay.SpecVersion, parsedOverlay.Overlay)
	assert.NotEmpty(t, parsedOverlay.Actions)

	// 2. Write overlay + pre-merged OpenAPI YAML in OAS 3.1 mode, also verifying
	// that passing --path-prefix with an aepc YAML input does not break path lookups.
	overlayPath := filepath.Join(dir, "docs", "openapi.overlay.yaml")
	mergedPath := filepath.Join(dir, "docs", "openapi.docs.yaml")
	buf.Reset()
	cmd = NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{
		"docs", "overlay",
		"--oas-version", "3.1",
		"--path-prefix", "v1/",
		"-o", overlayPath,
		"--merged", mergedPath,
		specPath,
	})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "Wrote OpenAPI overlay")
	assert.Contains(t, buf.String(), "Wrote merged OpenAPI spec")

	overlayData, err := os.ReadFile(overlayPath)
	require.NoError(t, err)
	var oas31Overlay overlay.Document
	require.NoError(t, yaml.Unmarshal(overlayData, &oas31Overlay))
	assert.Equal(t, overlay.SpecVersion, oas31Overlay.Overlay)

	mergedData, err := os.ReadFile(mergedPath)
	require.NoError(t, err)
	var mergedDoc map[string]any
	require.NoError(t, yaml.Unmarshal(mergedData, &mergedDoc))
	assert.Contains(t, mergedDoc, "x-tagGroups")
	paths := mergedDoc["paths"].(map[string]any)
	createPub := paths["/publishers"].(map[string]any)["post"].(map[string]any)
	assert.Equal(t, "Create Publisher", createPub["summary"])
	assert.Contains(t, createPub["description"], "Client-Specified ID (AEP-133)")

	// 3. Unnormalized --path-prefix ("v1/") against a prefixed OpenAPI input matches both loader and overlay.
	prefixedOpenAPI := `
openapi: "3.1.0"
info:
  title: Prefixed Bookstore
  version: "1.0.0"
servers:
  - url: https://api.example.com
paths:
  /v1/publishers/{publisher_id}:
    get:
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
`
	prefixedSpecPath := filepath.Join(dir, "prefixed.yaml")
	prefixedMergedPath := filepath.Join(dir, "prefixed.docs.yaml")
	require.NoError(t, os.WriteFile(prefixedSpecPath, []byte(prefixedOpenAPI), 0o644))

	buf.Reset()
	cmd = NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{
		"docs", "overlay",
		"--path-prefix", "v1/",
		"--merged", prefixedMergedPath,
		prefixedSpecPath,
	})
	require.NoError(t, cmd.Execute())

	prefixedMergedData, err := os.ReadFile(prefixedMergedPath)
	require.NoError(t, err)
	var prefixedDoc map[string]any
	require.NoError(t, yaml.Unmarshal(prefixedMergedData, &prefixedDoc))
	getPrefixed := prefixedDoc["paths"].(map[string]any)["/v1/publishers/{publisher_id}"].(map[string]any)["get"].(map[string]any)
	assert.Equal(t, "Get Publisher", getPrefixed["summary"])
	assert.Equal(t, []any{"publisher"}, getPrefixed["tags"])

	// 4. Re-running on an already-enriched spec skips writing an invalid empty `actions: []` file.
	noopOverlayPath := filepath.Join(dir, "noop.overlay.yaml")
	buf.Reset()
	cmd = NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{
		"docs", "overlay",
		"--path-prefix", "v1/",
		"-o", noopOverlayPath,
		prefixedMergedPath,
	})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "No overlay actions needed")
	_, err = os.Stat(noopOverlayPath)
	assert.True(t, os.IsNotExist(err), "empty overlay file must not be written")
}
