// Package overlay generates standard OpenAPI Overlay v1.0.0 documents that
// enrich AEP-compliant OpenAPI specifications for downstream documentation
// platforms such as Scalar, Mintlify, Redocly, ReadMe, Fern, and Bump.sh.
package overlay

import (
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/diagnostics"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/examples"
)

// Supported target OpenAPI versions for emitted overlay metadata.
const (
	// OASVersion32 emits native OpenAPI 3.2 Tag fields (parent, summary, kind)
	// alongside x-displayName fallbacks for maximal compatibility.
	OASVersion32 = "3.2"
	// OASVersion31 emits strictly OpenAPI 3.1-compatible metadata using
	// x-displayName and x-tagGroups instead of OpenAPI 3.2 Tag fields.
	OASVersion31 = "3.1"

	// SpecVersion is the OpenAPI Overlay Specification version emitted by this package.
	SpecVersion = "1.0.0"
)

// Document represents a standard OpenAPI Overlay v1.0.0 document.
type Document struct {
	// Overlay is the OpenAPI Overlay Specification version (always "1.0.0").
	Overlay string `yaml:"overlay" json:"overlay"`
	// Info holds human-readable metadata describing the overlay.
	Info Info `yaml:"info" json:"info"`
	// Actions lists the ordered JSONPath transformation actions to apply.
	Actions []Action `yaml:"actions" json:"actions"`
}

// Info describes the generated OpenAPI Overlay document.
type Info struct {
	// Title is the human-readable title of the overlay.
	Title string `yaml:"title" json:"title"`
	// Version is the overlay version string (mirrors the source OpenAPI info.version when available).
	Version string `yaml:"version" json:"version"`
}

// Action represents a single OpenAPI Overlay action targeting a JSONPath expression.
type Action struct {
	// Target is a JSONPath expression selecting the OpenAPI node(s) to update.
	Target string `yaml:"target" json:"target"`
	// Description optionally documents the purpose of this action.
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	// Update holds the fields to merge into the target object.
	Update map[string]any `yaml:"update,omitempty" json:"update,omitempty"`
	// Remove deletes the targeted node when true.
	Remove bool `yaml:"remove,omitempty" json:"remove,omitempty"`
}

// Badge represents a visual badge entry for the x-badges extension supported by
// Scalar and Redocly.
type Badge struct {
	// Name is the visible text shown inside the badge pill.
	Name string `yaml:"name" json:"name"`
	// Color is an optional CSS color name or hex value for the badge.
	Color string `yaml:"color,omitempty" json:"color,omitempty"`
	// Position controls whether the badge appears "before" or "after" the heading/property.
	Position string `yaml:"position,omitempty" json:"position,omitempty"`
}

// SnippetTarget pairs a target examples.SnippetRenderer with its rendering options
// for Pass 5 x-codeSamples emission.
type SnippetTarget struct {
	Renderer examples.SnippetRenderer
	Options  examples.SnippetOptions
}

// Options configures OpenAPI documentation overlay generation.
type Options struct {
	// OASVersion selects whether to emit OpenAPI 3.2 enhanced tag fields ("3.2", default)
	// or strictly OpenAPI 3.1-compatible extensions ("3.1").
	OASVersion string
	// PathPrefix is the optional leading path prefix present on paths in the raw OpenAPI
	// document (matching loader.Options.PathPrefix when paths are prefixed, e.g. "/v1").
	PathPrefix string
	// OpenAPI optionally supplies the parsed *openapi.OpenAPI document so
	// Generate does not need to unmarshal rawOpenAPIJSON when auto-building Examples.
	OpenAPI *openapi.OpenAPI
	// DisableBadges suppresses x-badges and OAS 3.2 kind:badge tag generation.
	DisableBadges bool
	// DisableDescriptions suppresses appended AEP Markdown behavioral callouts on operations and fields.
	DisableDescriptions bool
	// DisableSchemaAnnotations suppresses schema property enrichments (x-order, readOnly/writeOnly,
	// x-sensitive-data, Immutable notes, and resource reference notes).
	DisableSchemaAnnotations bool
	// Examples optionally supplies a pre-built *examples.Catalog. When nil and
	// Pass 4 or Pass 5 is enabled, Generate builds a catalog automatically.
	Examples *examples.Catalog
	// CodeSamples lists ordered snippet targets rendered into operation x-codeSamples (Pass 5).
	CodeSamples []SnippetTarget
	// DisableExamples suppresses Pass 4 projected operation request/response `example` payloads.
	DisableExamples bool
	// DisableCodeSamples suppresses Pass 5 operation `x-codeSamples` generation.
	DisableCodeSamples bool
}

// Result holds the generated OpenAPI Overlay and its serialized YAML representation.
type Result struct {
	// Overlay is the structured OpenAPI Overlay v1.0.0 document.
	Overlay *Document
	// OverlayYAML is the deterministic YAML encoding of Overlay, or nil when
	// Overlay.Actions is empty (OpenAPI Overlay 1.0.0 requires actions minItems: 1).
	OverlayYAML []byte
	// Diagnostics reports any warnings or errors encountered while extracting examples.
	Diagnostics []diagnostics.Diagnostic
}

// HasActions reports whether the generated overlay contains at least one action.
func (r *Result) HasActions() bool {
	return r != nil && r.Overlay != nil && len(r.Overlay.Actions) > 0
}
