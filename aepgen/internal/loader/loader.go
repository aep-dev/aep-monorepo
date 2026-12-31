// Package loader reads OpenAPI 3.x / Swagger 2.0 documents or aepc resource
// YAML/JSON definitions into the canonical aep-lib-go *api.API representation.
package loader

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/ghodss/yaml"
)

// SourceKind identifies the input format loaded by Load.
type SourceKind string

const (
	SourceKindOpenAPI SourceKind = "openapi"
	SourceKindAEPYAML SourceKind = "aepc"
)

// Options configures spec loading.
type Options struct {
	// ServerURL optionally overrides the server URL declared in the input spec.
	ServerURL string
	// PathPrefix optionally strips a leading path prefix from OpenAPI paths.
	PathPrefix string
	// HTTPClient is used when fetching remote HTTP(S) specifications; defaults to a 30s timeout client.
	HTTPClient *http.Client
}

// LoadedSpec holds the canonical *api.API alongside the original *openapi.OpenAPI
// (when the input was an OpenAPI document).
type LoadedSpec struct {
	// API is the canonical AEP API representation parsed by aep-lib-go.
	API *api.API
	// OpenAPI is the original OpenAPI document when SourceKind is SourceKindOpenAPI, or nil for aepc inputs.
	OpenAPI *openapi.OpenAPI
	// RawOpenAPIJSON holds the original JSON bytes (converted from YAML when needed)
	// for OpenAPI inputs so downstream tools such as overlay generators can inspect
	// and merge unmodeled OpenAPI fields losslessly.
	RawOpenAPIJSON []byte
	// Source is the file path, URL, or label passed to Load or LoadBytes.
	Source string
	// SourceKind identifies whether the input was parsed as OpenAPI or aepc YAML.
	SourceKind SourceKind
}

// OpenAPIDoc returns the parsed *openapi.OpenAPI document. For OpenAPI inputs
// this returns l.OpenAPI directly; for aepc definitions it converts l.API.
func (l *LoadedSpec) OpenAPIDoc() (*openapi.OpenAPI, error) {
	if l == nil {
		return nil, fmt.Errorf("loaded spec must not be nil")
	}
	if l.OpenAPI != nil {
		return l.OpenAPI, nil
	}
	if l.API == nil {
		return nil, fmt.Errorf("loaded spec has no API definition")
	}
	return api.ConvertToOpenAPI(l.API)
}

// OpenAPIJSON returns the source OpenAPI document as JSON bytes. For OpenAPI
// inputs this returns RawOpenAPIJSON verbatim; for aepc definitions it converts
// the loaded *api.API to OpenAPI JSON.
func (l *LoadedSpec) OpenAPIJSON() ([]byte, error) {
	if l == nil {
		return nil, fmt.Errorf("loaded spec must not be nil")
	}
	if len(l.RawOpenAPIJSON) > 0 {
		out := make([]byte, len(l.RawOpenAPIJSON))
		copy(out, l.RawOpenAPIJSON)
		return out, nil
	}
	if l.API == nil {
		return nil, fmt.Errorf("loaded spec has no API definition")
	}
	return l.API.ConvertToOpenAPIBytes()
}

// Load reads a local file path or HTTP(S) URL containing either an OpenAPI
// specification (JSON or YAML) or an aepc resource definition (JSON or YAML).
func Load(pathOrURL string, opts Options) (*LoadedSpec, error) {
	if strings.TrimSpace(pathOrURL) == "" {
		return nil, fmt.Errorf("spec path or URL must not be empty")
	}
	raw, err := readSource(pathOrURL, opts.HTTPClient)
	if err != nil {
		return nil, fmt.Errorf("reading %q: %w", pathOrURL, err)
	}
	return LoadBytes(raw, pathOrURL, opts)
}

// LoadBytes parses raw JSON or YAML bytes into a LoadedSpec.
func LoadBytes(raw []byte, source string, opts Options) (*LoadedSpec, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("input %q is empty", source)
	}

	jsonBytes := trimmed
	if trimmed[0] != '{' {
		converted, err := yaml.YAMLToJSON(trimmed)
		if err != nil {
			return nil, fmt.Errorf("converting YAML %q to JSON: %w", source, err)
		}
		jsonBytes = converted
	}

	var probe map[string]json.RawMessage
	if err := json.Unmarshal(jsonBytes, &probe); err != nil {
		return nil, fmt.Errorf("parsing %q as JSON object: %w", source, err)
	}

	if _, hasOAS := probe["openapi"]; hasOAS {
		return loadOpenAPI(jsonBytes, source, opts)
	}
	if _, hasSwagger := probe["swagger"]; hasSwagger {
		return loadOpenAPI(jsonBytes, source, opts)
	}
	if _, hasResources := probe["resources"]; hasResources {
		return loadAEPDefinition(jsonBytes, source, opts)
	}

	return nil, fmt.Errorf("unable to detect input format for %q: expected OpenAPI (openapi/swagger) or aepc resource definition (resources)", source)
}

func loadOpenAPI(jsonBytes []byte, source string, opts Options) (*LoadedSpec, error) {
	var oas openapi.OpenAPI
	if err := json.Unmarshal(jsonBytes, &oas); err != nil {
		return nil, fmt.Errorf("unmarshaling OpenAPI %q: %w", source, err)
	}
	parsed, err := api.GetAPI(&oas, opts.ServerURL, opts.PathPrefix)
	if err != nil {
		return nil, fmt.Errorf("parsing OpenAPI %q into AEP API: %w", source, err)
	}
	rawCopy := make([]byte, len(jsonBytes))
	copy(rawCopy, jsonBytes)
	return &LoadedSpec{
		API:            parsed,
		OpenAPI:        &oas,
		RawOpenAPIJSON: rawCopy,
		Source:         source,
		SourceKind:     SourceKindOpenAPI,
	}, nil
}

func loadAEPDefinition(jsonBytes []byte, source string, opts Options) (*LoadedSpec, error) {
	parsed, err := api.LoadAPIFromJson(jsonBytes)
	if err != nil {
		return nil, fmt.Errorf("loading aepc definition %q: %w", source, err)
	}
	if opts.ServerURL != "" {
		parsed.ServerURL = opts.ServerURL
	}
	return &LoadedSpec{
		API:        parsed,
		Source:     source,
		SourceKind: SourceKindAEPYAML,
	}, nil
}

func readSource(pathOrURL string, client *http.Client) ([]byte, error) {
	if strings.HasPrefix(pathOrURL, "http://") || strings.HasPrefix(pathOrURL, "https://") {
		if client == nil {
			client = &http.Client{Timeout: 30 * time.Second}
		}
		resp, err := client.Get(pathOrURL)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, pathOrURL)
		}
		return io.ReadAll(resp.Body)
	}
	return os.ReadFile(pathOrURL)
}
