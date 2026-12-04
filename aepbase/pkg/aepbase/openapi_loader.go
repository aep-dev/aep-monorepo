package aepbase

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/cases"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/meta"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/user"
	"github.com/ghodss/yaml"
)

// LoadOpenAPI reads an AEP-compliant OpenAPI specification (JSON or YAML) from
// a local file path or HTTP(S) URL and registers all discovered resources on
// the State using aep-lib-go's api.GetAPI parser.
//
// Resources are persisted to _aep_resource_definitions and registered in
// topological parent-first order. Any resource that already exists on State
// (including built-in resources and definitions restored from SQLite on
// restart) is skipped so booting with -openapi is idempotent.
func (s *State) LoadOpenAPI(pathOrURL, pathPrefix string) error {
	data, err := readOpenAPIBytes(pathOrURL)
	if err != nil {
		return fmt.Errorf("loading OpenAPI spec %q: %w", pathOrURL, err)
	}
	return s.LoadOpenAPIBytes(data, pathPrefix)
}

// LoadOpenAPIBytes parses an AEP-compliant OpenAPI specification (JSON or YAML)
// from raw bytes using aep-lib-go's api.GetAPI and registers all discovered
// resources on the State.
func (s *State) LoadOpenAPIBytes(data []byte, pathPrefix string) error {
	jsonBytes, err := openAPIToJSON(data)
	if err != nil {
		return fmt.Errorf("decoding OpenAPI document: %w", err)
	}

	var oas openapi.OpenAPI
	if err := json.Unmarshal(jsonBytes, &oas); err != nil {
		return fmt.Errorf("parsing OpenAPI JSON: %w", err)
	}

	// Filter paths to those matching pathPrefix before passing to api.GetAPI,
	// which slices each path by len(pathPrefix).
	normalizedPrefix := strings.TrimRight(pathPrefix, "/")
	if normalizedPrefix != "" {
		if !strings.HasPrefix(normalizedPrefix, "/") {
			normalizedPrefix = "/" + normalizedPrefix
		}
		filtered := make(map[string]*openapi.PathItem, len(oas.Paths))
		for p, item := range oas.Paths {
			if strings.HasPrefix(p, normalizedPrefix+"/") {
				filtered[p] = item
			}
		}
		oas.Paths = filtered
	}

	parsedAPI, err := api.GetAPI(&oas, s.ServerURL, normalizedPrefix)
	if err != nil {
		return fmt.Errorf("parsing AEP API from OpenAPI: %w", err)
	}

	defs := resourceDefinitionsFromAPI(parsedAPI, &oas)
	if len(defs) == 0 {
		return fmt.Errorf("no resources discovered in OpenAPI document")
	}

	if parsedAPI.Name != "" {
		s.mu.Lock()
		if s.API.Name == "" || s.API.Name == "aepbase" {
			s.API.Name = parsedAPI.Name
		}
		s.mu.Unlock()
	}

	for _, def := range defs {
		if def.Singular == metaResourceSingular || def.Singular == operationResourceSingular {
			continue
		}
		if def.Singular == user.UserResourceSingular && s.UsersEnabled() {
			continue
		}
		if s.HasResource(def.Singular) {
			continue
		}

		defCopy := def
		if err := meta.SaveDefinition(s.DB, &defCopy); err != nil {
			return fmt.Errorf("saving resource definition %q: %w", def.Singular, err)
		}
		if err := s.AddResource(defCopy); err != nil {
			return fmt.Errorf("registering resource %q from OpenAPI: %w", def.Singular, err)
		}
	}

	return nil
}

func resourceDefinitionsFromAPI(a *api.API, oas *openapi.OpenAPI) []meta.ResourceDefinition {
	defs := make([]meta.ResourceDefinition, 0, len(a.Resources))
	for _, r := range a.Resources {
		singular := cases.SnakeToKebabCase(r.Singular)
		plural := cases.SnakeToKebabCase(r.Plural)
		if singular == "" || plural == "" {
			continue
		}
		if singular == metaResourceSingular || singular == operationResourceSingular {
			continue
		}

		parents := make([]string, 0, len(r.Parents))
		for _, p := range r.Parents {
			parents = append(parents, cases.SnakeToKebabCase(p))
		}

		props := make(openapi.Properties)
		var enums map[string][]string
		var required []string
		description := ""
		if r.Schema != nil {
			description = r.Schema.Description
			readOnly := make(map[string]bool)
			for name, prop := range r.Schema.Properties {
				if standardFields[name] {
					continue
				}
				if prop.Ref != "" {
					if resolved, err := oas.DereferenceSchema(prop); err == nil && resolved != nil {
						prop = *resolved
					}
				}
				if prop.ReadOnly {
					readOnly[name] = true
				}
				if len(prop.Enum) > 0 && (prop.Type == "" || prop.Type == "string") {
					if vals, ok := stringEnumValues(prop.Enum); ok {
						if enums == nil {
							enums = make(map[string][]string)
						}
						enums[name] = vals
						if prop.Type == "" {
							prop.Type = "string"
						}
					}
				}
				props[name] = prop
			}
			for _, req := range r.Schema.Required {
				if standardFields[req] || readOnly[req] {
					continue
				}
				if _, ok := props[req]; ok {
					required = append(required, req)
				}
			}
			sort.Strings(required)
		}

		userSettable := r.Methods.Create != nil && r.Methods.Create.SupportsUserSettableCreate

		defs = append(defs, meta.ResourceDefinition{
			ID:             singular,
			Singular:       singular,
			Plural:         plural,
			Description:    description,
			Schema:         openapi.Schema{Type: "object", Description: description, Properties: props, Required: required},
			Enums:          enums,
			Parents:        parents,
			UserSettableId: userSettable,
		})
	}

	sort.Slice(defs, func(i, j int) bool {
		return defs[i].Singular < defs[j].Singular
	})
	return topoSortDefs(defs)
}

func stringEnumValues(raw []any) ([]string, bool) {
	vals := make([]string, 0, len(raw))
	for _, v := range raw {
		s, ok := v.(string)
		if !ok {
			return nil, false
		}
		vals = append(vals, s)
	}
	return vals, len(vals) > 0
}

func openAPIToJSON(data []byte) ([]byte, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil, fmt.Errorf("empty document")
	}
	if strings.HasPrefix(trimmed, "{") {
		return []byte(trimmed), nil
	}
	return yaml.YAMLToJSON(data)
}

func readOpenAPIBytes(pathOrURL string) ([]byte, error) {
	if isHTTPURL(pathOrURL) {
		client := &http.Client{Timeout: 30 * time.Second}
		resp, err := client.Get(pathOrURL)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("HTTP %d fetching %q", resp.StatusCode, pathOrURL)
		}
		return io.ReadAll(resp.Body)
	}
	return os.ReadFile(pathOrURL)
}

func isHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https")
}
