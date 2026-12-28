// Package examples defines the canonical, typed Example IR (*Catalog,
// *OperationExample, *Value) extracted from human-authored OpenAPI examples,
// along with the SnippetRenderer interface implemented by target generators
// (Go, Terraform, aepcli, cURL, and future SDKs).
package examples

import (
	"encoding/json"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

// ValueKind identifies the concrete kind of a typed Value node.
type ValueKind string

const (
	ValueNull    ValueKind = "null"
	ValueString  ValueKind = "string"
	ValueInt     ValueKind = "int"
	ValueFloat   ValueKind = "float"
	ValueBool    ValueKind = "bool"
	ValueEnum    ValueKind = "enum"
	ValueArray   ValueKind = "array"
	ValueMap     ValueKind = "map"
	ValueObject  ValueKind = "object"
	ValueRawJSON ValueKind = "raw_json"
)

// Value is a typed, language-neutral example value bound to a *model.TypeRef.
type Value struct {
	// Kind classifies which value field below is populated.
	Kind ValueKind `json:"kind"`
	// Type is the normalized model.TypeRef this value was bound against, if known.
	Type *model.TypeRef `json:"type,omitempty"`
	// StringVal holds the string literal when Kind is ValueString.
	StringVal string `json:"string_val,omitempty"`
	// IntVal holds the exact int64 literal when Kind is ValueInt.
	IntVal int64 `json:"int_val,omitempty"`
	// FloatVal holds the float64 literal when Kind is ValueFloat.
	FloatVal float64 `json:"float_val,omitempty"`
	// BoolVal holds the boolean literal when Kind is ValueBool.
	BoolVal bool `json:"bool_val,omitempty"`
	// EnumName holds the resolved model.EnumValue.Name when Kind is ValueEnum (e.g. "BookStatusActive").
	EnumName string `json:"enum_name,omitempty"`
	// EnumRaw holds the raw wire literal (string or int64) when Kind is ValueEnum.
	EnumRaw any `json:"enum_raw,omitempty"`
	// Elements holds ordered array items when Kind is ValueArray.
	Elements []*Value `json:"elements,omitempty"`
	// Entries holds key-sorted map entries when Kind is ValueMap.
	Entries []MapEntry `json:"entries,omitempty"`
	// Fields holds Field.JSONName-sorted object fields when Kind is ValueObject.
	Fields []FieldValue `json:"fields,omitempty"`
	// RawJSON holds canonical JSON bytes when Kind is ValueRawJSON.
	RawJSON json.RawMessage `json:"raw_json,omitempty"`
}

// MapEntry represents one key-value pair inside a ValueMap.
type MapEntry struct {
	Key   string `json:"key"`
	Value *Value `json:"value"`
}

// FieldValue pairs a *model.Field definition with its typed example *Value.
type FieldValue struct {
	Field *model.Field `json:"field"`
	Value *Value       `json:"value"`
}

// ToJSONValue converts a typed *Value back into a plain JSON/YAML-compatible
// Go value preserving exact int64 numbers.
func (v *Value) ToJSONValue() any {
	if v == nil {
		return nil
	}
	switch v.Kind {
	case ValueNull:
		return nil
	case ValueString:
		return v.StringVal
	case ValueInt:
		return v.IntVal
	case ValueFloat:
		return v.FloatVal
	case ValueBool:
		return v.BoolVal
	case ValueEnum:
		return v.EnumRaw
	case ValueArray:
		out := make([]any, 0, len(v.Elements))
		for _, elem := range v.Elements {
			out = append(out, elem.ToJSONValue())
		}
		return out
	case ValueMap:
		out := make(map[string]any, len(v.Entries))
		for _, entry := range v.Entries {
			out[entry.Key] = entry.Value.ToJSONValue()
		}
		return out
	case ValueObject:
		out := make(map[string]any, len(v.Fields))
		for _, fv := range v.Fields {
			if fv.Field == nil {
				continue
			}
			out[fv.Field.JSONName] = fv.Value.ToJSONValue()
		}
		return out
	case ValueRawJSON:
		if len(v.RawJSON) == 0 {
			return nil
		}
		val, err := decodeJSONValue(v.RawJSON)
		if err != nil {
			return string(v.RawJSON)
		}
		return val
	default:
		return nil
	}
}

// MarshalPrettyJSON serializes a typed *Value as deterministic indented JSON.
func (v *Value) MarshalPrettyJSON() (string, error) {
	b, err := json.MarshalIndent(v.ToJSONValue(), "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// MethodKind identifies the AEP standard or custom method kind of an OperationExample.
type MethodKind string

const (
	MethodGet    MethodKind = "get"
	MethodList   MethodKind = "list"
	MethodCreate MethodKind = "create"
	MethodUpdate MethodKind = "update"
	MethodApply  MethodKind = "apply"
	MethodDelete MethodKind = "delete"
	MethodCustom MethodKind = "custom"
)

// PathArg pairs a resource pattern path placeholder with its concrete example value.
type PathArg struct {
	Param model.PathParam `json:"param"`
	Value string          `json:"value"`
}

// QueryArg represents one concrete query parameter included in an example call.
type QueryArg struct {
	Name  string `json:"name"`
	Value *Value `json:"value"`
}

// HeaderArg represents one concrete HTTP header included in an example call.
type HeaderArg struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// OperationExample is the canonical, language-neutral example invocation for
// one OpenAPI operation, derived from human-authored OpenAPI examples.
type OperationExample struct {
	// PathKey is the exact OpenAPI paths key (including any PathPrefix).
	PathKey string `json:"path_key"`
	// HTTPMethod is the lowercase HTTP verb ("get", "post", "patch", "put", "delete").
	HTTPMethod string `json:"http_method"`
	// MethodKind classifies the AEP method kind.
	MethodKind MethodKind `json:"method_kind"`

	// Resource is the AEP resource targeted by this operation.
	Resource *model.Resource `json:"resource"`
	// CustomMethod is non-nil when MethodKind is MethodCustom.
	CustomMethod *model.CustomMethod `json:"custom_method,omitempty"`
	// Pattern is the specific AEP-122 pattern matched by this example's path.
	Pattern model.Pattern `json:"pattern"`

	// ResourcePath is the full canonical AEP resource path (e.g. "publishers/penguin/books/dune").
	ResourcePath string `json:"resource_path,omitempty"`
	// ParentPath is the parent resource path (e.g. "publishers/penguin"), empty for top-level resources.
	ParentPath string `json:"parent_path,omitempty"`
	// ParentArgs lists parsed parent path parameters in pattern order.
	ParentArgs []PathArg `json:"parent_args,omitempty"`
	// ResourceID is the trailing resource ID parsed from ResourcePath (e.g. "dune").
	ResourceID string `json:"resource_id,omitempty"`

	// QueryArgs lists concrete query parameters (e.g. ?id=dune).
	QueryArgs []QueryArg `json:"query_args,omitempty"`
	// Headers lists concrete request headers (e.g. If-Match).
	Headers []HeaderArg `json:"headers,omitempty"`
	// ContentType is the request body media type ("application/json" or "application/merge-patch+json").
	ContentType string `json:"content_type,omitempty"`
	// RequestBody is the method-projected request payload (CreateFields, PATCH delta, or Custom request).
	RequestBody *Value `json:"request_body,omitempty"`
	// FullResource holds the complete desired writable resource state (with any
	// Update delta applied), used by declarative renderers such as Terraform.
	FullResource *Value `json:"full_resource,omitempty"`
	// ResponseBody is the projected response payload (ReadFields or List response envelope).
	ResponseBody *Value `json:"response_body,omitempty"`
	// ResponseStatus is the 2xx OpenAPI response code associated with ResponseBody (e.g. "200", "201").
	ResponseStatus string `json:"response_status,omitempty"`
	// IsLongRunning reports whether this operation returns an AEP-151 Operation.
	IsLongRunning bool `json:"is_long_running,omitempty"`
}

// ResourceExamples groups all projected OperationExamples for a single AEP resource,
// providing ergonomic lookups for SDK and Terraform documentation generators.
type ResourceExamples struct {
	Resource            *model.Resource
	PrimaryResourcePath string
	Get                 *OperationExample
	List                *OperationExample
	Create              *OperationExample
	Update              *OperationExample
	Apply               *OperationExample
	Delete              *OperationExample
	Custom              map[string]*OperationExample
}

// DiagnosticSeverity classifies a Catalog diagnostic.
type DiagnosticSeverity string

const (
	SeverityWarning DiagnosticSeverity = "warning"
	SeverityError   DiagnosticSeverity = "error"
)

// Diagnostic reports a missing, invalid, or mismatched human-authored example.
type Diagnostic struct {
	Severity DiagnosticSeverity `json:"severity"`
	Resource string             `json:"resource,omitempty"`
	Path     string             `json:"path,omitempty"`
	Message  string             `json:"message"`
}

// Catalog is the complete, deterministic Example IR produced by Build.
type Catalog struct {
	// Spec is the lowered *model.Spec the examples were bound against.
	Spec *model.Spec `json:"-"`
	// Operations lists all projected OperationExamples in deterministic order.
	Operations []*OperationExample `json:"operations"`
	// Diagnostics lists any warnings or errors encountered while extracting or validating examples.
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`

	byOp       map[string]*OperationExample
	byResource map[string]*ResourceExamples
}

// ForOperation returns the OperationExample matching an OpenAPI path key and
// HTTP method, or nil if none was built.
func (c *Catalog) ForOperation(pathKey, httpMethod string) *OperationExample {
	if c == nil || c.byOp == nil {
		return nil
	}
	return c.byOp[opLookupKey(pathKey, httpMethod)]
}

// ForResource returns all projected examples for the given singular resource
// name, or nil if that resource had no valid human-authored examples.
func (c *Catalog) ForResource(singular string) *ResourceExamples {
	if c == nil || c.byResource == nil {
		return nil
	}
	return c.byResource[singular]
}

// FirstExample returns the first non-operation OperationExample matching any
// of the preferred MethodKinds (checked in preference order). If no kinds are
// specified, returns the first non-operation example in deterministic order.
func (c *Catalog) FirstExample(kinds ...MethodKind) *OperationExample {
	if c == nil || len(c.Operations) == 0 {
		return nil
	}
	if len(kinds) == 0 {
		for _, op := range c.Operations {
			if op.Resource != nil && !op.Resource.IsOperation {
				return op
			}
		}
		return c.Operations[0]
	}
	for _, want := range kinds {
		for _, op := range c.Operations {
			if op.Resource != nil && op.Resource.IsOperation {
				continue
			}
			if op.MethodKind == want {
				return op
			}
		}
	}
	return nil
}

// ToJSON serializes Catalog to deterministic indented JSON.
func (c *Catalog) ToJSON() ([]byte, error) {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func opLookupKey(pathKey, httpMethod string) string {
	return pathKey + " " + strings.ToLower(strings.TrimSpace(httpMethod))
}

// SnippetMode selects between a concise per-operation call and a complete
// runnable snippet.
type SnippetMode string

const (
	// SnippetModeCall renders a concise operation invocation assuming an initialized client/context.
	SnippetModeCall SnippetMode = "call"
	// SnippetModeStandalone renders a complete runnable snippet including imports and client setup.
	SnippetModeStandalone SnippetMode = "standalone"
)

// SnippetOptions configures target-specific code snippet rendering.
type SnippetOptions struct {
	// Module is the Go module import path (e.g. "github.com/acme/bookstore-go").
	Module string
	// Package overrides the target package name (e.g. "bookstore").
	Package string
	// Provider is the Terraform provider short name (e.g. "bookstore").
	Provider string
	// CLI is the CLI binary/service prefix for aepcli snippets (e.g. "aepcli bookstore").
	CLI string
	// Mode selects concise call-only vs standalone runnable output (defaults to SnippetModeCall).
	Mode SnippetMode
}

// Snippet is a single rendered code example ready for OpenAPI x-codeSamples or
// client library documentation.
type Snippet struct {
	// Lang is the syntax-highlighting language identifier (e.g. "go", "hcl", "shell").
	Lang string `json:"lang" yaml:"lang"`
	// Label is the human-readable tab label (e.g. "Go", "Terraform", "aepcli", "cURL").
	Label string `json:"label" yaml:"label"`
	// Source is the formatted code snippet body.
	Source string `json:"source" yaml:"source"`
}

// SnippetRenderer translates a single OperationExample into a target-specific
// Snippet. Returning (nil, nil) signals that this target intentionally omits a
// sample for the given operation (for example, Terraform on imperative Delete
// or custom :action operations).
type SnippetRenderer interface {
	Name() string
	RenderSnippet(spec *model.Spec, ex *OperationExample, opts SnippetOptions) (*Snippet, error)
}
