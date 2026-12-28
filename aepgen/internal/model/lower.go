package model

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/constants"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
)

// Lower transforms a canonical *api.API (and optional source *openapi.OpenAPI
// for security schemes, info metadata, and $ref resolution) into a
// deterministic, language-neutral *Spec.
func Lower(apiSpec *api.API, oas *openapi.OpenAPI) (*Spec, error) {
	if apiSpec == nil {
		return nil, fmt.Errorf("api spec must not be nil")
	}

	l := &lowerer{
		apiSpec:        apiSpec,
		oas:            oas,
		reservedNames:  make(map[string]bool),
		namedTypes:     make(map[string]*NamedType),
		refToTypeName:  make(map[string]string),
		resourceByKey:  make(map[string]*Resource),
		resourceByRefK: make(map[string]string),
	}

	return l.lower()
}

type lowerer struct {
	apiSpec        *api.API
	oas            *openapi.OpenAPI
	reservedNames  map[string]bool
	namedTypes     map[string]*NamedType
	refToTypeName  map[string]string
	resourceByKey  map[string]*Resource
	resourceByRefK map[string]string
}

func (l *lowerer) lower() (*Spec, error) {
	name := strings.TrimSpace(l.apiSpec.Name)
	if name == "" && l.oas != nil {
		name = strings.TrimSpace(l.oas.Info.Title)
	}
	if name == "" {
		name = "api"
	}

	spec := &Spec{
		Name:      name,
		ServerURL: strings.TrimRight(l.apiSpec.ServerURL, "/"),
		Resources: []*Resource{},
	}
	if l.oas != nil {
		spec.Description = l.oas.Info.Description
		spec.Version = l.oas.Info.Version
	}
	if l.apiSpec.Contact != nil {
		spec.Contact = &Contact{
			Name:  l.apiSpec.Contact.Name,
			Email: l.apiSpec.Contact.Email,
			URL:   l.apiSpec.Contact.URL,
		}
	}

	spec.AuthSchemes = l.lowerAuthSchemes()

	// Sort resource keys deterministically.
	resKeys := make([]string, 0, len(l.apiSpec.Resources))
	for k := range l.apiSpec.Resources {
		resKeys = append(resKeys, k)
	}
	sort.Strings(resKeys)

	// Pass 1: Reserve PascalCase names for all resources so hoisted inline types
	// never collide with resource structs, and map schema ref keys to resources.
	for _, key := range resKeys {
		r := l.apiSpec.Resources[key]
		if r == nil {
			continue
		}
		singular := r.Singular
		if singular == "" {
			singular = key
		}
		pascal := ToPascalCase(singular)
		l.reservedNames[pascal] = true
		l.resourceByRefK[strings.ToLower(singular)] = pascal
		l.resourceByRefK[strings.ToLower(ToSnakeCase(singular))] = pascal
		l.resourceByRefK[strings.ToLower(pascal)] = pascal
	}

	// Pass 2: Lower each resource.
	for _, key := range resKeys {
		r := l.apiSpec.Resources[key]
		if r == nil {
			continue
		}
		lowered, err := l.lowerResource(key, r)
		if err != nil {
			return nil, fmt.Errorf("lowering resource %q: %w", key, err)
		}
		spec.Resources = append(spec.Resources, lowered)
		l.resourceByKey[key] = lowered
		if lowered.IsOperation {
			spec.HasOperationsResource = true
			if p := lowered.PrimaryPattern(); p.Template != "" {
				spec.OperationsPattern = p.Template
			}
		}
		if lowered.HasAnyLRO() {
			spec.HasOperationsResource = true
		}
	}

	if spec.HasOperationsResource && spec.OperationsPattern == "" {
		spec.OperationsPattern = "operations/{operation_id}"
	}

	// Collect named types in deterministic sorted order.
	typeNames := make([]string, 0, len(l.namedTypes))
	for n := range l.namedTypes {
		typeNames = append(typeNames, n)
	}
	sort.Strings(typeNames)
	for _, n := range typeNames {
		spec.Types = append(spec.Types, l.namedTypes[n])
	}

	return spec, nil
}

func (l *lowerer) lowerAuthSchemes() []AuthScheme {
	if l.oas == nil || len(l.oas.Components.SecuritySchemes) == 0 {
		return nil
	}
	keys := make([]string, 0, len(l.oas.Components.SecuritySchemes))
	for k := range l.oas.Components.SecuritySchemes {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var schemes []AuthScheme
	for _, name := range keys {
		s := l.oas.Components.SecuritySchemes[name]
		scheme := AuthScheme{
			Name:        name,
			Description: s.Description,
		}
		switch strings.ToLower(s.Type) {
		case "http":
			switch strings.ToLower(s.Scheme) {
			case "bearer":
				scheme.Kind = AuthKindBearer
				scheme.BearerFormat = s.BearerFormat
			case "basic":
				scheme.Kind = AuthKindBasic
			default:
				scheme.Kind = AuthKindBearer
			}
		case "apikey":
			scheme.Kind = AuthKindAPIKey
			scheme.In = strings.ToLower(s.In)
			scheme.ParamName = s.Name
		case "oauth2":
			scheme.Kind = AuthKindOAuth2
			if s.Flows != nil {
				var flow *openapi.OAuthFlow
				switch {
				case s.Flows.ClientCredentials != nil:
					flow = s.Flows.ClientCredentials
				case s.Flows.AuthorizationCode != nil:
					flow = s.Flows.AuthorizationCode
				case s.Flows.Implicit != nil:
					flow = s.Flows.Implicit
				case s.Flows.Password != nil:
					flow = s.Flows.Password
				}
				if flow != nil {
					scheme.TokenURL = flow.TokenURL
					scheme.AuthorizationURL = flow.AuthorizationURL
					if len(flow.Scopes) > 0 {
						scopes := make([]string, 0, len(flow.Scopes))
						for sc := range flow.Scopes {
							scopes = append(scopes, sc)
						}
						sort.Strings(scopes)
						scheme.Scopes = scopes
					}
				}
			}
		case "openidconnect":
			scheme.Kind = AuthKindOIDC
		default:
			continue
		}
		schemes = append(schemes, scheme)
	}
	return schemes
}

func (l *lowerer) lowerResource(key string, r *api.Resource) (*Resource, error) {
	singular := r.Singular
	if singular == "" {
		singular = key
	}
	plural := r.Plural
	if plural == "" {
		plural = singular + "s"
	}

	pascalSingular := ToPascalCase(singular)
	pascalPlural := ToPascalCase(plural)

	allElems := r.AllPatternElems()
	patterns := make([]Pattern, 0, len(allElems))
	for _, elems := range allElems {
		if len(elems) == 0 {
			continue
		}
		patterns = append(patterns, lowerPattern(elems))
	}

	res := &Resource{
		Singular:       singular,
		Plural:         plural,
		SnakeSingular:  ToSnakeCase(singular),
		SnakePlural:    ToSnakeCase(plural),
		PascalSingular: pascalSingular,
		PascalPlural:   pascalPlural,
		CamelSingular:  ToCamelCase(singular),
		CamelPlural:    ToCamelCase(plural),
		Parents:        append([]string(nil), r.Parents...),
		Patterns:       patterns,
		IsMultiPattern: len(patterns) > 1,
		IsOperation:    singular == "operation",
		HasETag:        r.HasETag,
	}

	if r.Schema != nil {
		res.Description = r.Schema.Description
		resourceSchema := r.Schema
		stack := map[string]bool{pascalSingular: true}
		if len(resourceSchema.AllOf) > 0 {
			merged, err := l.mergeAllOf(resourceSchema, stack)
			if err != nil {
				return nil, err
			}
			resourceSchema = merged
		}
		fields, err := l.lowerObjectFields(resourceSchema, pascalSingular, stack, true)
		if err != nil {
			return nil, err
		}
		res.Fields = fields
		for _, f := range fields {
			if f.JSONName == constants.FIELD_ETAG_NAME {
				res.HasETag = true
			}
			if !f.WriteOnly {
				res.ReadFields = append(res.ReadFields, f)
			}
			if !f.ReadOnly && f.JSONName != constants.FIELD_PATH_NAME && f.JSONName != constants.FIELD_ETAG_NAME {
				res.CreateFields = append(res.CreateFields, f)
				if !f.Immutable {
					res.UpdateFields = append(res.UpdateFields, f)
				}
			}
		}
	}

	// Standard methods.
	if r.Methods.Get != nil {
		res.Methods.Get = &GetMethod{}
	}
	if r.Methods.List != nil {
		itemsField := r.Methods.List.ItemsField
		if itemsField == "" {
			itemsField = constants.FIELD_RESULTS_NAME
		}
		nextTokenField := r.Methods.List.NextPageTokenField
		if nextTokenField == "" {
			nextTokenField = constants.FIELD_NEXT_PAGE_TOKEN_NAME
		}
		res.Methods.List = &ListMethod{
			ItemsField:         itemsField,
			NextPageTokenField: nextTokenField,
			HasUnreachable:     r.Methods.List.HasUnreachableResources,
			SupportsFilter:     r.Methods.List.SupportsFilter,
			SupportsOrderBy:    r.Methods.List.SupportsOrderBy,
			SupportsSkip:       r.Methods.List.SupportsSkip,
		}
	}
	if r.Methods.Create != nil {
		res.Methods.Create = &CreateMethod{
			SupportsUserSettableID: r.Methods.Create.SupportsUserSettableCreate,
			SupportsRequestID:      r.Methods.Create.SupportsRequestID,
			IsLongRunning:          r.Methods.Create.IsLongRunning,
		}
	}
	if r.Methods.Update != nil {
		res.Methods.Update = &UpdateMethod{
			IsLongRunning:   r.Methods.Update.IsLongRunning,
			SupportsIfMatch: r.Methods.Update.SupportsIfMatch,
		}
	}
	if r.Methods.Apply != nil {
		res.Methods.Apply = &ApplyMethod{
			IsLongRunning:   r.Methods.Apply.IsLongRunning,
			SupportsIfMatch: r.Methods.Apply.SupportsIfMatch,
		}
	}
	if r.Methods.Delete != nil {
		res.Methods.Delete = &DeleteMethod{
			IsLongRunning:   r.Methods.Delete.IsLongRunning,
			SupportsForce:   r.Methods.Delete.SupportsForce,
			SupportsIfMatch: r.Methods.Delete.SupportsIfMatch,
		}
	}

	// Custom methods (sorted deterministically).
	if len(r.CustomMethods) > 0 {
		cms := make([]*api.CustomMethod, len(r.CustomMethods))
		copy(cms, r.CustomMethods)
		sort.Slice(cms, func(i, j int) bool {
			if cms[i].Name != cms[j].Name {
				return cms[i].Name < cms[j].Name
			}
			return cms[i].Method < cms[j].Method
		})
		for _, cm := range cms {
			lcm, err := l.lowerCustomMethod(pascalSingular, cm)
			if err != nil {
				return nil, fmt.Errorf("custom method %q: %w", cm.Name, err)
			}
			res.CustomMethods = append(res.CustomMethods, lcm)
		}
	}

	return res, nil
}

func (l *lowerer) lowerCustomMethod(resourcePascal string, cm *api.CustomMethod) (*CustomMethod, error) {
	httpMethod := strings.ToUpper(strings.TrimSpace(cm.Method))
	if httpMethod == "" {
		httpMethod = "POST"
	}
	pascalName := ToPascalCase(cm.Name)
	out := &CustomMethod{
		Name:          cm.Name,
		SnakeName:     ToSnakeCase(cm.Name),
		PascalName:    pascalName,
		CamelName:     ToCamelCase(cm.Name),
		HTTPMethod:    httpMethod,
		IsCollection:  cm.IsCollectionMethod,
		IsLongRunning: cm.IsLongRunning,
	}

	if cm.Request != nil && !isEmptyObjectSchema(cm.Request) {
		reqType, err := l.lowerSchema(cm.Request, pascalName+resourcePascal+"Request", map[string]bool{})
		if err != nil {
			return nil, fmt.Errorf("request schema: %w", err)
		}
		out.RequestType = reqType
	}
	if cm.Response != nil && !isEmptyObjectSchema(cm.Response) {
		respType, err := l.lowerSchema(cm.Response, pascalName+resourcePascal+"Response", map[string]bool{})
		if err != nil {
			return nil, fmt.Errorf("response schema: %w", err)
		}
		out.ResponseType = respType
	}
	return out, nil
}

func isEmptyObjectSchema(s *openapi.Schema) bool {
	if s == nil {
		return true
	}
	if s.Ref != "" || len(s.OneOf) > 0 || len(s.AnyOf) > 0 || len(s.AllOf) > 0 || len(s.Enum) > 0 {
		return false
	}
	if s.Type == "" && len(s.Properties) == 0 && len(s.AdditionalProperties) == 0 {
		return true
	}
	if s.Type == "object" && len(s.Properties) == 0 && len(s.AdditionalProperties) == 0 {
		return true
	}
	return false
}

func lowerPattern(elems []string) Pattern {
	p := Pattern{
		Template: strings.Join(elems, "/"),
		Segments: append([]string(nil), elems...),
	}
	if len(elems) == 0 {
		return p
	}

	last := elems[len(elems)-1]
	hasTrailingID := strings.HasPrefix(last, "{") && strings.HasSuffix(last, "}")
	if hasTrailingID {
		p.CollectionTemplate = strings.Join(elems[:len(elems)-1], "/")
		raw := last[1 : len(last)-1]
		collSeg := ""
		if len(elems) >= 2 {
			collSeg = elems[len(elems)-2]
			p.CollectionSegment = collSeg
		}
		p.IDParam = &PathParam{
			RawName:           raw,
			SnakeName:         strings.ReplaceAll(raw, "-", "_"),
			CamelName:         ToCamelCase(raw),
			PascalName:        ToPascalCase(raw),
			CollectionSegment: collSeg,
		}
		if len(elems) >= 4 {
			p.ParentTemplate = strings.Join(elems[:len(elems)-2], "/")
		}
	} else {
		p.CollectionTemplate = p.Template
		p.CollectionSegment = last
	}

	limit := len(elems)
	if hasTrailingID {
		limit = len(elems) - 1
	}
	for i := 0; i < limit; i++ {
		seg := elems[i]
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			raw := seg[1 : len(seg)-1]
			collSeg := ""
			if i > 0 {
				collSeg = elems[i-1]
			}
			p.ParentParams = append(p.ParentParams, PathParam{
				RawName:           raw,
				SnakeName:         strings.ReplaceAll(raw, "-", "_"),
				CamelName:         ToCamelCase(raw),
				PascalName:        ToPascalCase(raw),
				CollectionSegment: collSeg,
			})
		}
	}

	return p
}

func (l *lowerer) lowerObjectFields(schema *openapi.Schema, ownerName string, stack map[string]bool, isResource bool) ([]*Field, error) {
	if schema == nil || len(schema.Properties) == 0 {
		return nil, nil
	}

	requiredSet := make(map[string]bool, len(schema.Required))
	for _, req := range schema.Required {
		requiredSet[req] = true
	}

	propNames := make([]string, 0, len(schema.Properties))
	for name := range schema.Properties {
		propNames = append(propNames, name)
	}
	sort.Strings(propNames)

	fields := make([]*Field, 0, len(propNames))
	for _, propName := range propNames {
		prop := schema.Properties[propName]
		propCopy := prop

		fieldPascal := ToPascalCase(propName)
		if fieldPascal == "" {
			fieldPascal = "Field"
		}
		suggestedTypeName := ownerName + fieldPascal
		typeRef, err := l.lowerSchema(&propCopy, suggestedTypeName, stack)
		if err != nil {
			return nil, fmt.Errorf("property %q: %w", propName, err)
		}

		f := &Field{
			JSONName:    propName,
			SnakeName:   ToSnakeCase(propName),
			PascalName:  fieldPascal,
			CamelName:   ToCamelCase(propName),
			Description: propCopy.Description,
			Type:        typeRef,
			Required:    requiredSet[propName],
			ReadOnly:    propCopy.ReadOnly,
			WriteOnly:   propCopy.WriteOnly,
			Nullable:    propCopy.Nullable,
			Deprecated:  propCopy.Deprecated,
			Default:     propCopy.Default,
			Validation:  extractValidation(&propCopy),
		}

		if propCopy.XAEPField != nil {
			for _, b := range propCopy.XAEPField.Behavior {
				switch strings.ToUpper(strings.TrimSpace(b)) {
				case "REQUIRED":
					f.Required = true
				case "OUTPUT_ONLY":
					f.ReadOnly = true
				case "IMMUTABLE":
					f.Immutable = true
				case "INPUT_ONLY":
					f.WriteOnly = true
				}
			}
			if len(propCopy.XAEPField.ResourceReference) > 0 {
				f.ResourceReferences = append([]string(nil), propCopy.XAEPField.ResourceReference...)
			}
		}

		if isResource && (propName == constants.FIELD_PATH_NAME || propName == constants.FIELD_ETAG_NAME) {
			f.ReadOnly = true
			f.Required = false
		}
		if f.ReadOnly {
			f.Required = false
		}

		fields = append(fields, f)
	}
	return fields, nil
}

func (l *lowerer) lowerSchema(schema *openapi.Schema, suggestedName string, stack map[string]bool) (*TypeRef, error) {
	if schema == nil {
		return &TypeRef{Kind: TypeAny, IsFreeFormJSON: true}, nil
	}

	// GoogleProtobufValue stands in for arbitrary JSON (matching terraform-provider-aep).
	if schema.Ref == "#/components/schemas/GoogleProtobufValue" {
		return &TypeRef{Kind: TypeAny, IsFreeFormJSON: true}, nil
	}

	// Resolve $ref.
	if schema.Ref != "" {
		return l.lowerRef(schema, stack)
	}

	// Handle allOf by merging properties and required fields across branches.
	if len(schema.AllOf) > 0 {
		merged, err := l.mergeAllOf(schema, stack)
		if err != nil {
			return nil, err
		}
		return l.lowerSchema(merged, suggestedName, stack)
	}

	// Handle oneOf / anyOf.
	if len(schema.OneOf) > 0 || len(schema.AnyOf) > 0 {
		branches := schema.OneOf
		if len(branches) == 0 {
			branches = schema.AnyOf
		}
		var nonNull []openapi.Schema
		for _, br := range branches {
			if br.Type == "null" && br.Ref == "" && len(br.Properties) == 0 {
				continue
			}
			nonNull = append(nonNull, br)
		}
		if len(nonNull) == 1 {
			only := nonNull[0]
			return l.lowerSchema(&only, suggestedName, stack)
		}
		if len(nonNull) > 1 {
			unionName := l.allocateTypeName(suggestedName)
			nt := &NamedType{
				Name:        unionName,
				Kind:        NamedTypeUnion,
				Description: schema.Description,
			}
			l.namedTypes[unionName] = nt
			for i, br := range nonNull {
				brCopy := br
				vRef, err := l.lowerSchema(&brCopy, fmt.Sprintf("%sVariant%d", unionName, i+1), stack)
				if err != nil {
					return nil, err
				}
				nt.Variants = append(nt.Variants, vRef)
			}
			return &TypeRef{Kind: TypeUnion, RefName: unionName}, nil
		}
	}

	// Hoist string/integer enums into named types.
	if len(schema.Enum) > 0 && (schema.Type == "string" || schema.Type == "integer" || schema.Type == "") {
		enumBase := TypeString
		if schema.Type == "integer" {
			enumBase = TypeInt64
		}
		enumName := l.allocateTypeName(suggestedName)
		vals := make([]EnumValue, 0, len(schema.Enum))
		for i, raw := range schema.Enum {
			label := ToPascalCase(fmt.Sprintf("%v", raw))
			if label == "" {
				label = fmt.Sprintf("Value%d", i+1)
			}
			vals = append(vals, EnumValue{
				Name:  enumName + label,
				Value: raw,
			})
		}
		l.namedTypes[enumName] = &NamedType{
			Name:        enumName,
			Kind:        NamedTypeEnum,
			Description: schema.Description,
			EnumType:    enumBase,
			EnumValues:  vals,
		}
		return &TypeRef{Kind: TypeEnum, RefName: enumName, Format: schema.Format}, nil
	}

	switch schema.Type {
	case "string":
		return &TypeRef{Kind: TypeString, Format: schema.Format}, nil
	case "integer":
		if schema.Format == "int32" {
			return &TypeRef{Kind: TypeInt32, Format: schema.Format}, nil
		}
		return &TypeRef{Kind: TypeInt64, Format: schema.Format}, nil
	case "number":
		if schema.Format == "float" {
			return &TypeRef{Kind: TypeFloat32, Format: schema.Format}, nil
		}
		return &TypeRef{Kind: TypeFloat64, Format: schema.Format}, nil
	case "boolean":
		return &TypeRef{Kind: TypeBool}, nil
	case "array":
		itemName := singularizeTypeName(suggestedName)
		elem, err := l.lowerSchema(schema.Items, itemName, stack)
		if err != nil {
			return nil, err
		}
		return &TypeRef{
			Kind:        TypeArray,
			Elem:        elem,
			UniqueItems: schema.UniqueItems,
		}, nil
	case "object", "":
		if len(schema.Properties) > 0 {
			typeName := l.allocateTypeName(suggestedName)
			nextStack := cloneStack(stack)
			nextStack[typeName] = true
			nt := &NamedType{
				Name:        typeName,
				Kind:        NamedTypeObject,
				Description: schema.Description,
			}
			l.namedTypes[typeName] = nt
			fields, err := l.lowerObjectFields(schema, typeName, nextStack, false)
			if err != nil {
				return nil, err
			}
			nt.Fields = fields
			return &TypeRef{Kind: TypeObject, RefName: typeName}, nil
		}
		if len(schema.AdditionalProperties) > 0 {
			raw := strings.TrimSpace(string(schema.AdditionalProperties))
			if raw != "" && raw != "true" && raw != "false" && raw != "null" {
				var valSchema openapi.Schema
				if err := json.Unmarshal(schema.AdditionalProperties, &valSchema); err == nil {
					valRef, err := l.lowerSchema(&valSchema, suggestedName+"Value", stack)
					if err != nil {
						return nil, err
					}
					return &TypeRef{Kind: TypeMap, Elem: valRef}, nil
				}
			}
		}
		return &TypeRef{Kind: TypeAny, IsFreeFormJSON: true}, nil
	default:
		return &TypeRef{Kind: TypeAny, IsFreeFormJSON: true}, nil
	}
}

func (l *lowerer) lowerRef(schema *openapi.Schema, stack map[string]bool) (*TypeRef, error) {
	refKey := refBaseName(schema.Ref)
	if resName, isRes := l.resourceByRefK[strings.ToLower(refKey)]; isRes {
		if stack[resName] {
			return &TypeRef{Kind: TypeObject, RefName: resName, Recursive: true}, nil
		}
		return &TypeRef{Kind: TypeObject, RefName: resName}, nil
	}

	if existingName, ok := l.refToTypeName[schema.Ref]; ok {
		nt := l.namedTypes[existingName]
		kind := TypeObject
		if nt != nil {
			switch nt.Kind {
			case NamedTypeEnum:
				kind = TypeEnum
			case NamedTypeUnion:
				kind = TypeUnion
			}
		}
		return &TypeRef{
			Kind:      kind,
			RefName:   existingName,
			Recursive: stack[existingName] || stack[schema.Ref],
		}, nil
	}

	if stack[schema.Ref] {
		return &TypeRef{Kind: TypeAny, IsFreeFormJSON: true, Recursive: true}, nil
	}

	resolved, err := l.resolveRefOneHop(schema)
	if err != nil || resolved == nil {
		// External or unresolvable ref (e.g. remote aep.dev schema) falls back cleanly.
		return &TypeRef{Kind: TypeAny, IsFreeFormJSON: true}, nil
	}

	// Follow $ref -> $ref chains with cycle tracking.
	if resolved.Ref != "" {
		next := cloneStack(stack)
		next[schema.Ref] = true
		return l.lowerSchema(resolved, ToPascalCase(refKey), next)
	}

	// If the referenced schema is a primitive/array/map without properties/enum/composition, lower inline.
	if resolved.Type != "object" && len(resolved.Properties) == 0 && len(resolved.Enum) == 0 && len(resolved.OneOf) == 0 && len(resolved.AnyOf) == 0 && len(resolved.AllOf) == 0 {
		next := cloneStack(stack)
		next[schema.Ref] = true
		return l.lowerSchema(resolved, ToPascalCase(refKey), next)
	}

	typeName := l.allocateTypeName(ToPascalCase(refKey))
	l.refToTypeName[schema.Ref] = typeName
	nextStack := cloneStack(stack)
	nextStack[typeName] = true
	nextStack[schema.Ref] = true

	// Merge allOf component schemas while keeping refToTypeName registered for self-references.
	if len(resolved.AllOf) > 0 {
		merged, err := l.mergeAllOf(resolved, nextStack)
		if err != nil {
			return nil, err
		}
		resolved = merged
	}

	// Named object component schema.
	if len(resolved.Properties) > 0 {
		nt := &NamedType{
			Name:        typeName,
			Kind:        NamedTypeObject,
			Description: resolved.Description,
		}
		l.namedTypes[typeName] = nt
		fields, err := l.lowerObjectFields(resolved, typeName, nextStack, false)
		if err != nil {
			return nil, err
		}
		nt.Fields = fields
		return &TypeRef{Kind: TypeObject, RefName: typeName}, nil
	}

	// Named union component schema (oneOf / anyOf) with cycle-safe pre-registration.
	if len(resolved.OneOf) > 0 || len(resolved.AnyOf) > 0 {
		branches := resolved.OneOf
		if len(branches) == 0 {
			branches = resolved.AnyOf
		}
		var nonNull []openapi.Schema
		for _, br := range branches {
			if br.Type == "null" && br.Ref == "" && len(br.Properties) == 0 {
				continue
			}
			nonNull = append(nonNull, br)
		}
		if len(nonNull) == 1 {
			delete(l.reservedNames, typeName)
			delete(l.refToTypeName, schema.Ref)
			only := nonNull[0]
			return l.lowerSchema(&only, ToPascalCase(refKey), nextStack)
		}
		if len(nonNull) > 1 {
			nt := &NamedType{
				Name:        typeName,
				Kind:        NamedTypeUnion,
				Description: resolved.Description,
			}
			l.namedTypes[typeName] = nt
			for i, br := range nonNull {
				brCopy := br
				vRef, err := l.lowerSchema(&brCopy, fmt.Sprintf("%sVariant%d", typeName, i+1), nextStack)
				if err != nil {
					return nil, err
				}
				nt.Variants = append(nt.Variants, vRef)
			}
			return &TypeRef{Kind: TypeUnion, RefName: typeName}, nil
		}
	}

	// Named enum component schema.
	if len(resolved.Enum) > 0 && (resolved.Type == "string" || resolved.Type == "integer" || resolved.Type == "") {
		enumBase := TypeString
		if resolved.Type == "integer" {
			enumBase = TypeInt64
		}
		vals := make([]EnumValue, 0, len(resolved.Enum))
		for i, raw := range resolved.Enum {
			label := ToPascalCase(fmt.Sprintf("%v", raw))
			if label == "" {
				label = fmt.Sprintf("Value%d", i+1)
			}
			vals = append(vals, EnumValue{
				Name:  typeName + label,
				Value: raw,
			})
		}
		l.namedTypes[typeName] = &NamedType{
			Name:        typeName,
			Kind:        NamedTypeEnum,
			Description: resolved.Description,
			EnumType:    enumBase,
			EnumValues:  vals,
		}
		return &TypeRef{Kind: TypeEnum, RefName: typeName, Format: resolved.Format}, nil
	}

	// Pure map / free-form object component schema: release reserved name and lower inline.
	delete(l.reservedNames, typeName)
	delete(l.refToTypeName, schema.Ref)
	return l.lowerSchema(resolved, ToPascalCase(refKey), nextStack)
}

// resolveRefOneHop looks up a single local #$ref hop without recursively
// following chained $refs, allowing lowerRef to detect and break cycles.
func (l *lowerer) resolveRefOneHop(schema *openapi.Schema) (*openapi.Schema, error) {
	if !strings.HasPrefix(schema.Ref, "#/") {
		return nil, fmt.Errorf("external ref %q skipped", schema.Ref)
	}
	key := refBaseName(schema.Ref)
	if l.oas != nil {
		if l.oas.OASVersion() == openapi.OAS2 {
			if s, ok := l.oas.Definitions[key]; ok {
				sCopy := s
				return &sCopy, nil
			}
		} else {
			if s, ok := l.oas.Components.Schemas[key]; ok {
				sCopy := s
				return &sCopy, nil
			}
		}
		return nil, fmt.Errorf("schema %q not found", schema.Ref)
	}
	if s, ok := l.apiSpec.Schemas[key]; ok {
		return s, nil
	}
	return nil, fmt.Errorf("schema %q not found", schema.Ref)
}

func (l *lowerer) mergeAllOf(schema *openapi.Schema, stack map[string]bool) (*openapi.Schema, error) {
	merged := &openapi.Schema{
		Type:        "object",
		Description: schema.Description,
		Properties:  make(openapi.Properties),
	}
	reqSet := map[string]bool{}
	for _, r := range schema.Required {
		reqSet[r] = true
	}
	for _, part := range schema.AllOf {
		p := &part
		seenRefs := cloneStack(stack)
		for p.Ref != "" {
			if seenRefs[p.Ref] {
				p = nil
				break
			}
			seenRefs[p.Ref] = true
			resolved, err := l.resolveRefOneHop(p)
			if err != nil {
				return nil, err
			}
			p = resolved
		}
		if p == nil {
			continue
		}
		if len(p.AllOf) > 0 {
			sub, err := l.mergeAllOf(p, seenRefs)
			if err != nil {
				return nil, err
			}
			p = sub
		}
		for k, v := range p.Properties {
			merged.Properties[k] = v
		}
		for _, r := range p.Required {
			reqSet[r] = true
		}
	}
	for k, v := range schema.Properties {
		merged.Properties[k] = v
	}
	for r := range reqSet {
		merged.Required = append(merged.Required, r)
	}
	sort.Strings(merged.Required)
	return merged, nil
}

func (l *lowerer) allocateTypeName(base string) string {
	base = ToPascalCase(base)
	if base == "" {
		base = "Object"
	}
	candidate := base
	for i := 2; l.reservedNames[candidate]; i++ {
		candidate = fmt.Sprintf("%s%d", base, i)
	}
	l.reservedNames[candidate] = true
	return candidate
}

func extractValidation(s *openapi.Schema) *Validation {
	if s == nil {
		return nil
	}
	if s.MinLength == nil && s.MaxLength == nil && s.Pattern == "" &&
		s.Minimum == nil && s.Maximum == nil &&
		s.MinItems == nil && s.MaxItems == nil &&
		!s.UniqueItems && len(s.Enum) == 0 {
		return nil
	}
	return &Validation{
		MinLength:   s.MinLength,
		MaxLength:   s.MaxLength,
		Pattern:     s.Pattern,
		Minimum:     s.Minimum,
		Maximum:     s.Maximum,
		MinItems:    s.MinItems,
		MaxItems:    s.MaxItems,
		UniqueItems: s.UniqueItems,
		Enum:        append([]any(nil), s.Enum...),
	}
}

func refBaseName(ref string) string {
	parts := strings.Split(ref, "/")
	return parts[len(parts)-1]
}

func singularizeTypeName(name string) string {
	if strings.HasSuffix(name, "ies") && len(name) > 3 {
		return name[:len(name)-3] + "y"
	}
	if strings.HasSuffix(name, "s") && !strings.HasSuffix(name, "ss") && len(name) > 1 {
		return name[:len(name)-1]
	}
	return name
}

func cloneStack(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	return out
}
