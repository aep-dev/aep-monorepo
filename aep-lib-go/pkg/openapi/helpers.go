package openapi

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
)

// NormalizePathPrefix canonicalizes an optional OpenAPI path prefix to "" or
// "/<trimmed>" with no trailing slash.
func NormalizePathPrefix(prefix string) string {
	trimmed := strings.Trim(strings.TrimSpace(prefix), "/")
	if trimmed == "" {
		return ""
	}
	return "/" + trimmed
}

// Schemas returns the document's schema map (components.schemas for OAS 3.x or
// definitions for OAS 2.0).
func (o *OpenAPI) Schemas() map[string]Schema {
	if o == nil {
		return nil
	}
	if len(o.Components.Schemas) > 0 {
		return o.Components.Schemas
	}
	if len(o.Definitions) > 0 {
		return o.Definitions
	}
	return nil
}

// GetOperation returns the Operation at the given path and HTTP method (case-insensitive),
// or nil if not found.
func (o *OpenAPI) GetOperation(path, method string) *Operation {
	if o == nil || o.Paths == nil {
		return nil
	}
	pi := o.Paths[path]
	if pi == nil {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "get":
		return pi.Get
	case "post":
		return pi.Post
	case "patch":
		return pi.Patch
	case "put":
		return pi.Put
	case "delete":
		return pi.Delete
	default:
		return nil
	}
}

// ResolveLocalSchema resolves a local JSON pointer reference
// (#/components/schemas/<name> or #/definitions/<name>) against o.
func (o *OpenAPI) ResolveLocalSchema(ref string) *Schema {
	if o == nil || ref == "" {
		return nil
	}
	var key string
	switch {
	case strings.HasPrefix(ref, "#/components/schemas/"):
		key = strings.TrimPrefix(ref, "#/components/schemas/")
		if s, ok := o.Components.Schemas[key]; ok {
			return &s
		}
	case strings.HasPrefix(ref, "#/definitions/"):
		key = strings.TrimPrefix(ref, "#/definitions/")
		if s, ok := o.Definitions[key]; ok {
			return &s
		}
	}
	if key != "" {
		if schemas := o.Schemas(); schemas != nil {
			if s, ok := schemas[key]; ok {
				return &s
			}
		}
	}
	return nil
}

// FindResourceSchema deterministically locates the schema defining an AEP
// resource by matching x-aep-resource.singular first, then exact candidate
// names (singular, pascalSingular, snakeSingular), then case-insensitive match.
func (o *OpenAPI) FindResourceSchema(singular, pascalSingular, snakeSingular string) (string, *Schema) {
	schemas := o.Schemas()
	if len(schemas) == 0 {
		return "", nil
	}
	keys := make([]string, 0, len(schemas))
	for k := range schemas {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		s := schemas[k]
		if s.XAEPResource != nil && s.XAEPResource.Singular == singular {
			return k, &s
		}
	}
	for _, candidate := range []string{singular, pascalSingular, snakeSingular} {
		if candidate == "" {
			continue
		}
		if s, ok := schemas[candidate]; ok {
			return candidate, &s
		}
	}
	for _, k := range keys {
		if (singular != "" && strings.EqualFold(k, singular)) ||
			(pascalSingular != "" && strings.EqualFold(k, pascalSingular)) ||
			(snakeSingular != "" && strings.EqualFold(k, snakeSingular)) {
			s := schemas[k]
			return k, &s
		}
	}
	return "", nil
}

// ResolveExample resolves an OpenAPI Example Object, following local
// #/components/examples/<name> references with cycle protection.
func (o *OpenAPI) ResolveExample(ex Example) (*Example, bool) {
	visited := make(map[string]bool)
	cur := ex
	for cur.Ref != "" {
		if !strings.HasPrefix(cur.Ref, "#/components/examples/") || visited[cur.Ref] {
			return nil, false
		}
		visited[cur.Ref] = true
		key := strings.TrimPrefix(cur.Ref, "#/components/examples/")
		if o == nil || o.Components.Examples == nil {
			return nil, false
		}
		target, ok := o.Components.Examples[key]
		if !ok {
			return nil, false
		}
		cur = target
	}
	return &cur, true
}

// ExtractSchemaExamples extracts raw JSON examples from a Schema, checking
// OAS 3.1 `examples`, OAS 3.0 `example`, local `$ref`, and `allOf` branches
// with cycle protection.
func (o *OpenAPI) ExtractSchemaExamples(s *Schema) []json.RawMessage {
	return o.extractSchemaExamplesVisited(s, nil)
}

func (o *OpenAPI) extractSchemaExamplesVisited(s *Schema, visited map[string]bool) []json.RawMessage {
	if s == nil {
		return nil
	}
	var out []json.RawMessage
	for _, item := range s.Examples {
		if trimmed := bytes.TrimSpace(item); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		if trimmed := bytes.TrimSpace(s.Example); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 && s.Ref != "" {
		if visited == nil {
			visited = make(map[string]bool)
		}
		if !visited[s.Ref] {
			visited[s.Ref] = true
			if target := o.ResolveLocalSchema(s.Ref); target != nil {
				out = append(out, o.extractSchemaExamplesVisited(target, visited)...)
			}
		}
	}
	if len(out) == 0 && len(s.AllOf) > 0 {
		for i := range s.AllOf {
			out = append(out, o.extractSchemaExamplesVisited(&s.AllOf[i], visited)...)
		}
	}
	return out
}

// OrderedMediaTypes returns the keys of content sorted with
// application/merge-patch+json and application/json preferred first, followed
// by remaining media types in alphabetical order.
func OrderedMediaTypes(content map[string]MediaType) []string {
	if len(content) == 0 {
		return nil
	}
	all := make([]string, 0, len(content))
	for mt := range content {
		all = append(all, mt)
	}
	sort.Strings(all)

	preferred := make([]string, 0, len(all))
	for _, p := range []string{JSON_MERGE_PATCH, APPLICATION_JSON} {
		if _, ok := content[p]; ok {
			preferred = append(preferred, p)
		}
	}
	for _, mt := range all {
		if mt != JSON_MERGE_PATCH && mt != APPLICATION_JSON {
			preferred = append(preferred, mt)
		}
	}
	return preferred
}

// ExtractOperationRequestExample returns the first raw JSON example declared on
// an Operation's requestBody (checking media.Example and sorted media.Examples
// with #/components/examples/$ref resolution). When allowSchemaFallback is true,
// it also falls back to ExtractSchemaExamples on the request schema.
func (o *OpenAPI) ExtractOperationRequestExample(op *Operation, allowSchemaFallback bool) json.RawMessage {
	if op == nil || op.RequestBody == nil {
		return nil
	}
	for _, mt := range OrderedMediaTypes(op.RequestBody.Content) {
		media := op.RequestBody.Content[mt]
		if trimmed := bytes.TrimSpace(media.Example); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			return trimmed
		}
		if len(media.Examples) > 0 {
			names := make([]string, 0, len(media.Examples))
			for name := range media.Examples {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				if resolved, ok := o.ResolveExample(media.Examples[name]); ok && resolved != nil {
					if trimmed := bytes.TrimSpace(resolved.Value); len(trimmed) > 0 {
						return trimmed
					}
				}
			}
		}
		if allowSchemaFallback && media.Schema != nil {
			if exs := o.ExtractSchemaExamples(media.Schema); len(exs) > 0 {
				return exs[0]
			}
		}
	}
	if allowSchemaFallback && op.RequestBody.Schema != nil {
		if exs := o.ExtractSchemaExamples(op.RequestBody.Schema); len(exs) > 0 {
			return exs[0]
		}
	}
	return nil
}

// PreferredRequestContentType returns the preferred media type on op.RequestBody,
// preferring fallback when it is explicitly declared on op, then falling back
// to OrderedMediaTypes (application/merge-patch+json, application/json, sorted
// others), or fallback when none is declared.
func (o *OpenAPI) PreferredRequestContentType(op *Operation, fallback string) string {
	if op == nil || op.RequestBody == nil || len(op.RequestBody.Content) == 0 {
		return fallback
	}
	if fallback != "" {
		if _, ok := op.RequestBody.Content[fallback]; ok {
			return fallback
		}
	}
	ordered := OrderedMediaTypes(op.RequestBody.Content)
	if len(ordered) == 0 {
		return fallback
	}
	return ordered[0]
}

// PreferredSuccessStatus returns a deterministic 2xx response status code
// declared on op, preferring fallback when it is explicitly declared on op,
// then favoring 200, 201, 202, 204, then sorted 2xx keys, or fallback when none
// is present.
func (o *OpenAPI) PreferredSuccessStatus(op *Operation, fallback string) string {
	if op == nil || len(op.Responses) == 0 {
		return fallback
	}
	if fallback != "" {
		if _, ok := op.Responses[fallback]; ok {
			return fallback
		}
	}
	for _, preferred := range []string{"200", "201", "202", "204"} {
		if _, ok := op.Responses[preferred]; ok {
			return preferred
		}
	}
	codes := make([]string, 0, len(op.Responses))
	for code := range op.Responses {
		if strings.HasPrefix(code, "2") {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	if len(codes) > 0 {
		return codes[0]
	}
	return fallback
}

// DecodeJSONValue decodes raw JSON bytes using json.Decoder.UseNumber() and
// converts integer numbers into exact int64 values (falling back to float64 for
// non-integer or out-of-int64-range numbers).
func DecodeJSONValue(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return normalizeJSONNumbers(v), nil
}

func normalizeJSONNumbers(v any) any {
	switch tv := v.(type) {
	case json.Number:
		s := tv.String()
		if !strings.ContainsAny(s, ".eE") {
			if i, err := tv.Int64(); err == nil {
				return i
			}
		}
		if f, err := tv.Float64(); err == nil {
			return f
		}
		return s
	case []any:
		out := make([]any, len(tv))
		for i, el := range tv {
			out[i] = normalizeJSONNumbers(el)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(tv))
		for k, el := range tv {
			out[k] = normalizeJSONNumbers(el)
		}
		return out
	default:
		return v
	}
}
