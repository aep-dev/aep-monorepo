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
	ServerURL  string
	PathPrefix string
	HTTPClient *http.Client
}

// LoadedSpec holds the canonical *api.API alongside the original *openapi.OpenAPI
// (when the input was an OpenAPI document).
type LoadedSpec struct {
	API        *api.API
	OpenAPI    *openapi.OpenAPI
	Source     string
	SourceKind SourceKind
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
	return &LoadedSpec{
		API:        parsed,
		OpenAPI:    &oas,
		Source:     source,
		SourceKind: SourceKindOpenAPI,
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
