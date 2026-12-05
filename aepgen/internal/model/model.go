// Package model implements the thin deterministic lowering layer between
// aep-lib-go's canonical *api.API IR and target-language code generators.
package model

import (
	"encoding/json"
)

// Spec is the lowered, deterministic codegen IR consumed by all aepgen targets
// and exported by `aepgen ir`.
type Spec struct {
	// Name is the human-readable API title or service domain.
	Name string `json:"name"`
	// Description is the top-level API description from OpenAPI info.description.
	Description string `json:"description,omitempty"`
	// Version is the API specification version from OpenAPI info.version.
	Version string `json:"version,omitempty"`
	// ServerURL is the normalized base server URL without a trailing slash.
	ServerURL string `json:"server_url"`
	// Contact holds optional API maintainer contact details.
	Contact *Contact `json:"contact,omitempty"`
	// AuthSchemes lists normalized authentication schemes sorted by name.
	AuthSchemes []AuthScheme `json:"auth_schemes,omitempty"`
	// Resources lists all lowered AEP resources sorted by Singular.
	Resources []*Resource `json:"resources"`
	// Types lists all hoisted and referenced named schemas sorted by Name.
	Types []*NamedType `json:"types,omitempty"`
	// HasOperationsResource reports whether the API exposes AEP-151 long-running operations.
	HasOperationsResource bool `json:"has_operations_resource,omitempty"`
	// OperationsPattern is the resource path template for polling operations (e.g. "operations/{operation_id}").
	OperationsPattern string `json:"operations_pattern,omitempty"`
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
	// Name is the identifying name of the contact person or organization.
	Name string `json:"name,omitempty"`
	// Email is the contact email address.
	Email string `json:"email,omitempty"`
	// URL is the URL pointing to the contact information.
	URL string `json:"url,omitempty"`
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
	// Name is the scheme key from components.securitySchemes.
	Name string `json:"name"`
	// Kind is the normalized authentication mechanism category.
	Kind AuthKind `json:"kind"`
	// Description documents how to obtain or pass credentials for this scheme.
	Description string `json:"description,omitempty"`
	// In specifies where an API key is sent ("header", "query", or "cookie").
	In string `json:"in,omitempty"`
	// ParamName is the header or query parameter name for an API key scheme.
	ParamName string `json:"param_name,omitempty"`
	// BearerFormat hints at the bearer token format (for example "JWT").
	BearerFormat string `json:"bearer_format,omitempty"`
	// TokenURL is the OAuth2 token endpoint URL, if declared.
	TokenURL string `json:"token_url,omitempty"`
	// AuthorizationURL is the OAuth2 authorization endpoint URL, if declared.
	AuthorizationURL string `json:"authorization_url,omitempty"`
	// Scopes lists sorted OAuth2 scope names defined on the flow.
	Scopes []string `json:"scopes,omitempty"`
}

// Resource describes a lowered AEP resource.
type Resource struct {
	// Singular is the canonical kebab-case singular resource name (e.g. "book-edition").
	Singular string `json:"singular"`
	// Plural is the canonical kebab-case plural resource name (e.g. "book-editions").
	Plural string `json:"plural"`
	// SnakeSingular is the snake_case singular identifier (e.g. "book_edition").
	SnakeSingular string `json:"snake_singular"`
	// SnakePlural is the snake_case plural identifier (e.g. "book_editions").
	SnakePlural string `json:"snake_plural"`
	// PascalSingular is the PascalCase singular type name (e.g. "BookEdition").
	PascalSingular string `json:"pascal_singular"`
	// PascalPlural is the PascalCase plural service name (e.g. "BookEditions").
	PascalPlural string `json:"pascal_plural"`
	// CamelSingular is the lowerCamelCase singular identifier (e.g. "bookEdition").
	CamelSingular string `json:"camel_singular"`
	// CamelPlural is the lowerCamelCase plural identifier (e.g. "bookEditions").
	CamelPlural string `json:"camel_plural"`
	// Description is the resource schema description.
	Description string `json:"description,omitempty"`
	// Parents lists the singular names of parent resources.
	Parents []string `json:"parents,omitempty"`
	// Patterns lists all AEP-122 path patterns addressing this resource.
	Patterns []Pattern `json:"patterns"`
	// IsMultiPattern reports whether the resource has more than one path pattern.
	IsMultiPattern bool `json:"is_multi_pattern,omitempty"`
	// IsOperation reports whether this resource is the special AEP-151 "operation" resource.
	IsOperation bool `json:"is_operation,omitempty"`
	// HasETag reports whether the resource schema exposes an etag property (AEP-154).
	HasETag bool `json:"has_etag,omitempty"`
	// Fields lists all properties defined on the resource schema, sorted by JSONName.
	Fields []*Field `json:"fields,omitempty"`
	// ReadFields lists properties returned in API responses (excluding WriteOnly fields).
	ReadFields []*Field `json:"read_fields,omitempty"`
	// CreateFields lists writable properties accepted by Create/Apply (excluding ReadOnly, path, and etag).
	CreateFields []*Field `json:"create_fields,omitempty"`
	// UpdateFields lists mutable properties accepted by Update/PATCH (excluding ReadOnly, Immutable, path, and etag).
	UpdateFields []*Field `json:"update_fields,omitempty"`
	// Methods describes the standard AEP CRUD/List/Apply methods exposed on this resource.
	Methods ResourceMethods `json:"methods"`
	// CustomMethods lists AEP-136 custom methods (:action) sorted by Name and HTTPMethod.
	CustomMethods []*CustomMethod `json:"custom_methods,omitempty"`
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
	// Template is the full resource path template without a leading slash.
	Template string `json:"template"`
	// CollectionTemplate is the collection path template (Template without the trailing {id} segment).
	CollectionTemplate string `json:"collection_template"`
	// Segments is the slash-split list of literal and placeholder segments in Template.
	Segments []string `json:"segments"`
	// ParentParams lists the parent path placeholder parameters preceding the resource collection.
	ParentParams []PathParam `json:"parent_params,omitempty"`
	// IDParam is the trailing resource ID placeholder parameter, if present.
	IDParam *PathParam `json:"id_param,omitempty"`
	// ParentTemplate is the parent resource path template (for example "publishers/{publisher_id}").
	ParentTemplate string `json:"parent_template,omitempty"`
	// CollectionSegment is the final static collection segment (for example "books").
	CollectionSegment string `json:"collection_segment,omitempty"`
}

// PathParam describes a `{param}` placeholder within a resource pattern.
type PathParam struct {
	// RawName is the exact placeholder name inside braces, e.g. "publisher_id" or "publisher".
	RawName string `json:"raw_name"`
	// SnakeName is the snake_case form of RawName (matching Terraform attribute conventions).
	SnakeName string `json:"snake_name"`
	// CamelName is the lowerCamelCase form of RawName for parameter identifiers.
	CamelName string `json:"camel_name"`
	// PascalName is the PascalCase form of RawName for exported field names.
	PascalName string `json:"pascal_name"`
	// CollectionSegment is the literal collection path segment immediately preceding this placeholder.
	CollectionSegment string `json:"collection_segment,omitempty"`
}

// ResourceMethods describes standard AEP methods on a resource.
type ResourceMethods struct {
	// Get is non-nil when the resource supports AEP-131 Get.
	Get *GetMethod `json:"get,omitempty"`
	// List is non-nil when the resource supports AEP-132 List.
	List *ListMethod `json:"list,omitempty"`
	// Create is non-nil when the resource supports AEP-133 Create.
	Create *CreateMethod `json:"create,omitempty"`
	// Update is non-nil when the resource supports AEP-134 Update (PATCH).
	Update *UpdateMethod `json:"update,omitempty"`
	// Apply is non-nil when the resource supports AEP-134 Apply (PUT).
	Apply *ApplyMethod `json:"apply,omitempty"`
	// Delete is non-nil when the resource supports AEP-135 Delete.
	Delete *DeleteMethod `json:"delete,omitempty"`
}

// GetMethod represents an AEP-131 standard Get method.
type GetMethod struct{}

// ListMethod describes AEP-132 / AEP-158 List capabilities.
type ListMethod struct {
	// ItemsField is the JSON property holding the array of resources (default "results").
	ItemsField string `json:"items_field"`
	// NextPageTokenField is the JSON property holding the next page cursor (default "next_page_token").
	NextPageTokenField string `json:"next_page_token_field"`
	// HasUnreachable reports whether the response can contain an "unreachable" resource list.
	HasUnreachable bool `json:"has_unreachable,omitempty"`
	// SupportsFilter reports whether the List endpoint accepts a "filter" query parameter.
	SupportsFilter bool `json:"supports_filter,omitempty"`
	// SupportsOrderBy reports whether the List endpoint accepts an "order_by" query parameter.
	SupportsOrderBy bool `json:"supports_order_by,omitempty"`
	// SupportsSkip reports whether the List endpoint accepts a "skip" query parameter.
	SupportsSkip bool `json:"supports_skip,omitempty"`
}

// CreateMethod describes AEP-133 Create capabilities.
type CreateMethod struct {
	// SupportsUserSettableID reports whether callers may supply an explicit ?id= query parameter.
	SupportsUserSettableID bool `json:"supports_user_settable_id,omitempty"`
	// SupportsRequestID reports whether Create accepts an AEP-155 ?request_id= idempotency key.
	SupportsRequestID bool `json:"supports_request_id,omitempty"`
	// IsLongRunning reports whether Create returns an AEP-151 Operation.
	IsLongRunning bool `json:"is_long_running,omitempty"`
}

// UpdateMethod describes AEP-134 Update (PATCH) capabilities.
type UpdateMethod struct {
	// IsLongRunning reports whether Update returns an AEP-151 Operation.
	IsLongRunning bool `json:"is_long_running,omitempty"`
	// SupportsIfMatch reports whether Update accepts an AEP-154 If-Match header.
	SupportsIfMatch bool `json:"supports_if_match,omitempty"`
}

// ApplyMethod describes AEP-134 Apply (PUT) capabilities.
type ApplyMethod struct {
	// IsLongRunning reports whether Apply returns an AEP-151 Operation.
	IsLongRunning bool `json:"is_long_running,omitempty"`
	// SupportsIfMatch reports whether Apply accepts an AEP-154 If-Match header.
	SupportsIfMatch bool `json:"supports_if_match,omitempty"`
}

// DeleteMethod describes AEP-135 Delete capabilities.
type DeleteMethod struct {
	// IsLongRunning reports whether Delete returns an AEP-151 Operation.
	IsLongRunning bool `json:"is_long_running,omitempty"`
	// SupportsForce reports whether Delete accepts a ?force=true query parameter.
	SupportsForce bool `json:"supports_force,omitempty"`
	// SupportsIfMatch reports whether Delete accepts an AEP-154 If-Match header.
	SupportsIfMatch bool `json:"supports_if_match,omitempty"`
}

// CustomMethod describes an AEP-136 custom method (:action) on a resource or collection.
type CustomMethod struct {
	// Name is the raw action name following the colon in the path (e.g. "archive").
	Name string `json:"name"`
	// SnakeName is the snake_case form of Name.
	SnakeName string `json:"snake_name"`
	// PascalName is the PascalCase Go method name for this custom method.
	PascalName string `json:"pascal_name"`
	// CamelName is the lowerCamelCase identifier for this custom method.
	CamelName string `json:"camel_name"`
	// HTTPMethod is the uppercase HTTP verb (for example "POST" or "GET").
	HTTPMethod string `json:"http_method"`
	// IsCollection reports whether the custom method is invoked on the collection path rather than an individual resource.
	IsCollection bool `json:"is_collection,omitempty"`
	// IsLongRunning reports whether the custom method returns an AEP-151 Operation.
	IsLongRunning bool `json:"is_long_running,omitempty"`
	// RequestType is the lowered request payload type, or nil when no request body is required.
	RequestType *TypeRef `json:"request_type,omitempty"`
	// ResponseType is the lowered response payload type, or nil when no response body is returned.
	ResponseType *TypeRef `json:"response_type,omitempty"`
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
	// Name is the collision-safe PascalCase type name.
	Name string `json:"name"`
	// Kind classifies whether this named type is an object, enum, or union.
	Kind NamedTypeKind `json:"kind"`
	// Description is the schema description from OpenAPI.
	Description string `json:"description,omitempty"`
	// Fields lists the sorted properties when Kind is NamedTypeObject.
	Fields []*Field `json:"fields,omitempty"`
	// EnumValues lists the allowed literal constants when Kind is NamedTypeEnum.
	EnumValues []EnumValue `json:"enum_values,omitempty"`
	// EnumType is the underlying primitive kind (TypeString or TypeInt64) when Kind is NamedTypeEnum.
	EnumType TypeKind `json:"enum_type,omitempty"`
	// Variants lists the member branch types when Kind is NamedTypeUnion.
	Variants []*TypeRef `json:"variants,omitempty"`
}

// EnumValue represents a single allowed enum literal.
type EnumValue struct {
	// Name is the PascalCase constant identifier scoped with its enum type name.
	Name string `json:"name"`
	// Value is the raw wire literal (string or number) from OpenAPI.
	Value any `json:"value"`
}

// Field describes a property on a resource or named object type.
type Field struct {
	// JSONName is the exact wire JSON property key.
	JSONName string `json:"json_name"`
	// SnakeName is the normalized snake_case name (with '@' stripped).
	SnakeName string `json:"snake_name"`
	// PascalName is the exported PascalCase identifier for Go structs.
	PascalName string `json:"pascal_name"`
	// CamelName is the lowerCamelCase identifier.
	CamelName string `json:"camel_name"`
	// Description is the property description from OpenAPI.
	Description string `json:"description,omitempty"`
	// Type is the normalized schema type reference for this field.
	Type *TypeRef `json:"type"`
	// Required reports whether the field is required by schema.required or x-aep-field REQUIRED behavior.
	Required bool `json:"required,omitempty"`
	// ReadOnly reports whether the field is server-computed (readOnly or OUTPUT_ONLY behavior).
	ReadOnly bool `json:"read_only,omitempty"`
	// WriteOnly reports whether the field is write-only/sensitive (writeOnly or INPUT_ONLY behavior).
	WriteOnly bool `json:"write_only,omitempty"`
	// Immutable reports whether modifying this field after creation is disallowed (IMMUTABLE behavior).
	Immutable bool `json:"immutable,omitempty"`
	// Nullable reports whether the wire value may be JSON null.
	Nullable bool `json:"nullable,omitempty"`
	// Deprecated reports whether the property is marked deprecated in OpenAPI.
	Deprecated bool `json:"deprecated,omitempty"`
	// Default holds the raw JSON default value declared in OpenAPI, if any.
	Default json.RawMessage `json:"default,omitempty"`
	// Validation holds normalized OpenAPI validation constraints, or nil if none are declared.
	Validation *Validation `json:"validation,omitempty"`
	// ResourceReferences lists AEP resource types referenced by this field via x-aep-field.resource_reference.
	ResourceReferences []string `json:"resource_references,omitempty"`
}

// Validation holds OpenAPI validation constraints for a field.
type Validation struct {
	// MinLength is the minimum string length constraint.
	MinLength *int `json:"min_length,omitempty"`
	// MaxLength is the maximum string length constraint.
	MaxLength *int `json:"max_length,omitempty"`
	// Pattern is the regular expression pattern constraint for string values.
	Pattern string `json:"pattern,omitempty"`
	// Minimum is the inclusive lower bound for numeric values.
	Minimum *float64 `json:"minimum,omitempty"`
	// Maximum is the inclusive upper bound for numeric values.
	Maximum *float64 `json:"maximum,omitempty"`
	// MinItems is the minimum element count for array values.
	MinItems *int `json:"min_items,omitempty"`
	// MaxItems is the maximum element count for array values.
	MaxItems *int `json:"max_items,omitempty"`
	// UniqueItems reports whether array elements must be unique.
	UniqueItems bool `json:"unique_items,omitempty"`
	// Enum lists the raw allowed literal values from OpenAPI.
	Enum []any `json:"enum,omitempty"`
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
	// Kind is the normalized scalar, composite, or named type kind.
	Kind TypeKind `json:"kind"`
	// Format preserves the OpenAPI format hint (for example "date-time", "int32", "double").
	Format string `json:"format,omitempty"`
	// RefName is the PascalCase name of the target Resource or NamedType for object, enum, and union references.
	RefName string `json:"ref_name,omitempty"`
	// Elem is the element or value type reference when Kind is TypeArray or TypeMap.
	Elem *TypeRef `json:"elem,omitempty"`
	// UniqueItems reports whether a TypeArray represents a set of unique elements.
	UniqueItems bool `json:"unique_items,omitempty"`
	// IsFreeFormJSON reports whether this type represents arbitrary unstructured JSON.
	IsFreeFormJSON bool `json:"is_free_form_json,omitempty"`
	// Recursive reports whether this reference closes a self-referential schema cycle.
	Recursive bool `json:"recursive,omitempty"`
}
