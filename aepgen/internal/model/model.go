// Package model implements the thin deterministic lowering layer between
// aep-lib-go's canonical *api.API IR and target-language code generators.
package model

import (
	"encoding/json"
)

// Spec is the lowered, deterministic codegen IR consumed by all aepgen targets
// and exported by `aepgen ir`.
type Spec struct {
	Name                  string       `json:"name"`
	Description           string       `json:"description,omitempty"`
	Version               string       `json:"version,omitempty"`
	ServerURL             string       `json:"server_url"`
	Contact               *Contact     `json:"contact,omitempty"`
	AuthSchemes           []AuthScheme `json:"auth_schemes,omitempty"`
	Resources             []*Resource  `json:"resources"`
	Types                 []*NamedType `json:"types,omitempty"`
	HasOperationsResource bool         `json:"has_operations_resource,omitempty"`
	OperationsPattern     string       `json:"operations_pattern,omitempty"`
}

// ToJSON serializes Spec to deterministic indented JSON.
func (s *Spec) ToJSON() ([]byte, error) {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Contact holds API maintainer contact information.
type Contact struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
	URL   string `json:"url,omitempty"`
}

// AuthKind identifies the normalized OpenAPI security scheme kind.
type AuthKind string

const (
	AuthKindBearer AuthKind = "bearer"
	AuthKindAPIKey AuthKind = "api_key"
	AuthKindBasic  AuthKind = "basic"
	AuthKindOAuth2 AuthKind = "oauth2"
	AuthKindOIDC   AuthKind = "oidc"
)

// AuthScheme describes an authentication scheme derived from OpenAPI securitySchemes.
type AuthScheme struct {
	Name             string   `json:"name"`
	Kind             AuthKind `json:"kind"`
	Description      string   `json:"description,omitempty"`
	In               string   `json:"in,omitempty"`
	ParamName        string   `json:"param_name,omitempty"`
	BearerFormat     string   `json:"bearer_format,omitempty"`
	TokenURL         string   `json:"token_url,omitempty"`
	AuthorizationURL string   `json:"authorization_url,omitempty"`
	Scopes           []string `json:"scopes,omitempty"`
}

// Resource describes a lowered AEP resource.
type Resource struct {
	Singular       string          `json:"singular"`
	Plural         string          `json:"plural"`
	SnakeSingular  string          `json:"snake_singular"`
	SnakePlural    string          `json:"snake_plural"`
	PascalSingular string          `json:"pascal_singular"`
	PascalPlural   string          `json:"pascal_plural"`
	CamelSingular  string          `json:"camel_singular"`
	CamelPlural    string          `json:"camel_plural"`
	Description    string          `json:"description,omitempty"`
	Parents        []string        `json:"parents,omitempty"`
	Patterns       []Pattern       `json:"patterns"`
	IsMultiPattern bool            `json:"is_multi_pattern,omitempty"`
	IsOperation    bool            `json:"is_operation,omitempty"`
	HasETag        bool            `json:"has_etag,omitempty"`
	Fields         []*Field        `json:"fields,omitempty"`
	ReadFields     []*Field        `json:"read_fields,omitempty"`
	CreateFields   []*Field        `json:"create_fields,omitempty"`
	UpdateFields   []*Field        `json:"update_fields,omitempty"`
	Methods        ResourceMethods `json:"methods"`
	CustomMethods  []*CustomMethod `json:"custom_methods,omitempty"`
}

// PrimaryPattern returns the first (canonical) resource pattern.
func (r *Resource) PrimaryPattern() Pattern {
	if len(r.Patterns) == 0 {
		return Pattern{}
	}
	return r.Patterns[0]
}

// HasAnyLRO reports whether any standard or custom method on r is long-running.
func (r *Resource) HasAnyLRO() bool {
	if r.Methods.Create != nil && r.Methods.Create.IsLongRunning {
		return true
	}
	if r.Methods.Update != nil && r.Methods.Update.IsLongRunning {
		return true
	}
	if r.Methods.Apply != nil && r.Methods.Apply.IsLongRunning {
		return true
	}
	if r.Methods.Delete != nil && r.Methods.Delete.IsLongRunning {
		return true
	}
	for _, cm := range r.CustomMethods {
		if cm.IsLongRunning {
			return true
		}
	}
	return false
}

// Pattern describes a single AEP resource path pattern such as
// "publishers/{publisher_id}/books/{book_id}".
type Pattern struct {
	Template           string      `json:"template"`
	CollectionTemplate string      `json:"collection_template"`
	Segments           []string    `json:"segments"`
	ParentParams       []PathParam `json:"parent_params,omitempty"`
	IDParam            *PathParam  `json:"id_param,omitempty"`
	ParentTemplate     string      `json:"parent_template,omitempty"`
	CollectionSegment  string      `json:"collection_segment,omitempty"`
}

// PathParam describes a `{param}` placeholder within a resource pattern.
type PathParam struct {
	// RawName is the exact placeholder name inside braces, e.g. "publisher_id" or "publisher".
	RawName           string `json:"raw_name"`
	SnakeName         string `json:"snake_name"`
	CamelName         string `json:"camel_name"`
	PascalName        string `json:"pascal_name"`
	CollectionSegment string `json:"collection_segment,omitempty"`
}

// ResourceMethods describes standard AEP methods on a resource.
type ResourceMethods struct {
	Get    *GetMethod    `json:"get,omitempty"`
	List   *ListMethod   `json:"list,omitempty"`
	Create *CreateMethod `json:"create,omitempty"`
	Update *UpdateMethod `json:"update,omitempty"`
	Apply  *ApplyMethod  `json:"apply,omitempty"`
	Delete *DeleteMethod `json:"delete,omitempty"`
}

type GetMethod struct{}

type ListMethod struct {
	ItemsField         string `json:"items_field"`
	NextPageTokenField string `json:"next_page_token_field"`
	HasUnreachable     bool   `json:"has_unreachable,omitempty"`
	SupportsFilter     bool   `json:"supports_filter,omitempty"`
	SupportsOrderBy    bool   `json:"supports_order_by,omitempty"`
	SupportsSkip       bool   `json:"supports_skip,omitempty"`
}

type CreateMethod struct {
	SupportsUserSettableID bool `json:"supports_user_settable_id,omitempty"`
	SupportsRequestID      bool `json:"supports_request_id,omitempty"`
	IsLongRunning          bool `json:"is_long_running,omitempty"`
}

type UpdateMethod struct {
	IsLongRunning   bool `json:"is_long_running,omitempty"`
	SupportsIfMatch bool `json:"supports_if_match,omitempty"`
}

type ApplyMethod struct {
	IsLongRunning   bool `json:"is_long_running,omitempty"`
	SupportsIfMatch bool `json:"supports_if_match,omitempty"`
}

type DeleteMethod struct {
	IsLongRunning   bool `json:"is_long_running,omitempty"`
	SupportsForce   bool `json:"supports_force,omitempty"`
	SupportsIfMatch bool `json:"supports_if_match,omitempty"`
}

// CustomMethod describes an AEP-136 custom method (:action) on a resource or collection.
type CustomMethod struct {
	Name          string   `json:"name"`
	SnakeName     string   `json:"snake_name"`
	PascalName    string   `json:"pascal_name"`
	CamelName     string   `json:"camel_name"`
	HTTPMethod    string   `json:"http_method"`
	IsCollection  bool     `json:"is_collection,omitempty"`
	IsLongRunning bool     `json:"is_long_running,omitempty"`
	RequestType   *TypeRef `json:"request_type,omitempty"`
	ResponseType  *TypeRef `json:"response_type,omitempty"`
}

// NamedTypeKind identifies the category of a hoisted or component NamedType.
type NamedTypeKind string

const (
	NamedTypeObject NamedTypeKind = "object"
	NamedTypeEnum   NamedTypeKind = "enum"
	NamedTypeUnion  NamedTypeKind = "union"
)

// NamedType represents a top-level named object, enum, or union schema.
type NamedType struct {
	Name        string        `json:"name"`
	Kind        NamedTypeKind `json:"kind"`
	Description string        `json:"description,omitempty"`
	Fields      []*Field      `json:"fields,omitempty"`
	EnumValues  []EnumValue   `json:"enum_values,omitempty"`
	EnumType    TypeKind      `json:"enum_type,omitempty"`
	Variants    []*TypeRef    `json:"variants,omitempty"`
}

// EnumValue represents a single allowed enum literal.
type EnumValue struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

// Field describes a property on a resource or named object type.
type Field struct {
	JSONName           string          `json:"json_name"`
	SnakeName          string          `json:"snake_name"`
	PascalName         string          `json:"pascal_name"`
	CamelName          string          `json:"camel_name"`
	Description        string          `json:"description,omitempty"`
	Type               *TypeRef        `json:"type"`
	Required           bool            `json:"required,omitempty"`
	ReadOnly           bool            `json:"read_only,omitempty"`
	WriteOnly          bool            `json:"write_only,omitempty"`
	Immutable          bool            `json:"immutable,omitempty"`
	Nullable           bool            `json:"nullable,omitempty"`
	Deprecated         bool            `json:"deprecated,omitempty"`
	Default            json.RawMessage `json:"default,omitempty"`
	Validation         *Validation     `json:"validation,omitempty"`
	ResourceReferences []string        `json:"resource_references,omitempty"`
}

// Validation holds OpenAPI validation constraints for a field.
type Validation struct {
	MinLength   *int     `json:"min_length,omitempty"`
	MaxLength   *int     `json:"max_length,omitempty"`
	Pattern     string   `json:"pattern,omitempty"`
	Minimum     *float64 `json:"minimum,omitempty"`
	Maximum     *float64 `json:"maximum,omitempty"`
	MinItems    *int     `json:"min_items,omitempty"`
	MaxItems    *int     `json:"max_items,omitempty"`
	UniqueItems bool     `json:"unique_items,omitempty"`
	Enum        []any    `json:"enum,omitempty"`
}

// TypeKind enumerates normalized scalar and composite types.
type TypeKind string

const (
	TypeString  TypeKind = "string"
	TypeInt32   TypeKind = "int32"
	TypeInt64   TypeKind = "int64"
	TypeFloat32 TypeKind = "float32"
	TypeFloat64 TypeKind = "float64"
	TypeBool    TypeKind = "bool"
	TypeArray   TypeKind = "array"
	TypeMap     TypeKind = "map"
	TypeObject  TypeKind = "object"
	TypeEnum    TypeKind = "enum"
	TypeUnion   TypeKind = "union"
	TypeAny     TypeKind = "any"
)

// TypeRef is a normalized reference to a scalar, composite, or named type.
type TypeRef struct {
	Kind           TypeKind `json:"kind"`
	Format         string   `json:"format,omitempty"`
	RefName        string   `json:"ref_name,omitempty"`
	Elem           *TypeRef `json:"elem,omitempty"`
	UniqueItems    bool     `json:"unique_items,omitempty"`
	IsFreeFormJSON bool     `json:"is_free_form_json,omitempty"`
	Recursive      bool     `json:"recursive,omitempty"`
}
