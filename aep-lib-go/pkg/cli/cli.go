// Package cli consolidates shared AEP CLI gating, flag naming, schema-to-flag
// classification, and CSV array encoding/decoding rules so aepcli and code
// sample renderers (such as aepgen's AEPCLIRenderer) stay strictly in sync.
package cli

import (
	"bytes"
	"encoding/csv"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
)

// FlagKind classifies how an OpenAPI property schema maps to an aepcli flag parser.
type FlagKind string

const (
	FlagString FlagKind = "string"
	FlagInt    FlagKind = "int"
	FlagFloat  FlagKind = "float"
	FlagBool   FlagKind = "bool"
	FlagArray  FlagKind = "array"
	FlagJSON   FlagKind = "json"
)

// ParentFlagName derives the aepcli persistent flag name for a parent path
// parameter (stripping optional braces and any trailing "_id" suffix).
func ParentFlagName(paramName string) string {
	name := strings.TrimSpace(paramName)
	name = strings.TrimPrefix(name, "{")
	name = strings.TrimSuffix(name, "}")
	return strings.TrimSuffix(name, "_id")
}

// SupportsMethod reports whether aepcli exposes a subcommand for the given AEP
// method kind ("create", "get", "list", "update", "apply", "delete", "custom").
//
// In particular:
//   - "apply" (PUT) is not exposed by aepcli.
//   - Collection-level custom methods are not exposed by aepcli.
//   - Instance operations ("get", "update", "delete", "custom") require a
//     non-empty resource ID (singletons with no resource ID are not supported).
func SupportsMethod(method string, isCollectionCustom bool, hasResourceID bool) bool {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "create", "list":
		return true
	case "get", "update", "delete":
		return hasResourceID
	case "custom":
		return !isCollectionCustom && hasResourceID
	case "apply":
		return false
	default:
		return false
	}
}

// CustomMethodSupportsBodyFlags reports whether aepcli registers request body
// flags for a custom method with the given HTTP method. Currently only POST
// custom methods register body flags.
func CustomMethodSupportsBodyFlags(httpMethod string) bool {
	return strings.EqualFold(strings.TrimSpace(httpMethod), "POST")
}

// IsScalarSchemaType reports whether an OpenAPI schema type is a primitive scalar
// supported by CSV array flags.
func IsScalarSchemaType(schemaType string) bool {
	switch schemaType {
	case "string", "integer", "number", "boolean":
		return true
	default:
		return false
	}
}

// SchemaFieldFlagKind determines which flag parser aepcli uses for a writable
// schema property. Scalar arrays use CSV (FlagArray), while objects and arrays
// of objects/nested arrays use JSON (FlagJSON).
func SchemaFieldFlagKind(prop openapi.Schema) FlagKind {
	switch prop.Type {
	case "string":
		return FlagString
	case "integer":
		return FlagInt
	case "number":
		return FlagFloat
	case "boolean":
		return FlagBool
	case "array":
		if prop.Items != nil && IsScalarSchemaType(prop.Items.Type) {
			return FlagArray
		}
		return FlagJSON
	case "object":
		return FlagJSON
	default:
		return FlagJSON
	}
}

// FormatCSVArray encodes scalar array elements into a single RFC 4180 CSV line
// suitable for aepcli's ArrayFlag. Returns ok=false for empty slices because
// csv.NewReader treats an empty string as io.EOF.
func FormatCSVArray(items []string) (encoded string, ok bool, err error) {
	if len(items) == 0 {
		return "", false, nil
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(items); err != nil {
		return "", false, err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", false, err
	}
	return strings.TrimRight(buf.String(), "\r\n"), true, nil
}

// ParseCSVArray parses a single RFC 4180 CSV line into slice elements matching
// FormatCSVArray.
func ParseCSVArray(raw string) ([]string, error) {
	r := csv.NewReader(strings.NewReader(raw))
	return r.Read()
}
