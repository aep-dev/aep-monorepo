package examples

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

// BuildOptions configures Example IR extraction and projection.
type BuildOptions struct {
	// PathPrefix is the optional leading path prefix present on paths in the raw
	// OpenAPI document (e.g. "/v1"). Normalized automatically.
	PathPrefix string
}

// Build extracts human-authored examples from rawOpenAPIJSON, validates and
// binds them against spec (*model.Spec), and projects them into deterministic
// OperationExamples for every matching OpenAPI operation.
//
// Build never fabricates dummy values when human-authored examples are absent;
// missing or invalid examples are reported in Catalog.Diagnostics.
func Build(spec *model.Spec, rawOpenAPIJSON []byte, opts BuildOptions) (*Catalog, error) {
	if spec == nil {
		return nil, fmt.Errorf("spec must not be nil")
	}
	if len(bytes.TrimSpace(rawOpenAPIJSON)) == 0 {
		return nil, fmt.Errorf("raw OpenAPI JSON must not be empty")
	}

	rawVal, err := decodeJSONValue(rawOpenAPIJSON)
	if err != nil {
		return nil, fmt.Errorf("parsing raw OpenAPI JSON: %w", err)
	}
	rawDoc, ok := rawVal.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected JSON object at OpenAPI root")
	}

	b := &builder{
		spec:        spec,
		rawDoc:      rawDoc,
		pathPrefix:  normalizePathPrefix(opts.PathPrefix),
		typesByName: make(map[string]*model.NamedType, len(spec.Types)),
		resByPascal: make(map[string]*model.Resource, len(spec.Resources)),
		catalog:     &Catalog{Spec: spec, byOp: make(map[string]*OperationExample), byResource: make(map[string]*ResourceExamples)},
	}
	for _, nt := range spec.Types {
		b.typesByName[nt.Name] = nt
	}
	for _, r := range spec.Resources {
		b.resByPascal[r.PascalSingular] = r
	}

	b.run()
	return b.catalog, nil
}

type builder struct {
	spec        *model.Spec
	rawDoc      map[string]any
	pathPrefix  string
	typesByName map[string]*model.NamedType
	resByPascal map[string]*model.Resource
	catalog     *Catalog
}

type parsedResourceExample struct {
	raw          map[string]any
	pattern      model.Pattern
	resourcePath string
	parentPath   string
	parentArgs   []PathArg
	resourceID   string
	etag         string
}

func (b *builder) run() {
	pathsObj, _ := b.rawDoc["paths"].(map[string]any)
	schemasObj := b.rawSchemas()

	for _, r := range b.spec.Resources {
		if r.IsOperation {
			continue
		}
		_, rawSchema := findResourceSchema(schemasObj, r)
		rawExamples := extractSchemaExamples(rawSchema, schemasObj, nil)
		if len(rawExamples) == 0 {
			b.addDiagnostic(SeverityWarning, r.Singular, "", fmt.Sprintf("resource %q has no human-authored OpenAPI example (add components.schemas.<schema>.examples)", r.Singular))
			continue
		}

		var valid []parsedResourceExample
		for idx, rawEx := range rawExamples {
			parsed, ok := b.parseResourceExample(r, rawEx, idx)
			if ok {
				valid = append(valid, parsed)
			}
		}
		if len(valid) == 0 {
			continue
		}

		primary := valid[0]
		resGroup := &ResourceExamples{
			Resource:            r,
			PrimaryResourcePath: primary.resourcePath,
			Custom:              make(map[string]*OperationExample),
		}
		b.catalog.byResource[r.Singular] = resGroup

		pat := primary.pattern
		collPath := b.fullPath(pat.CollectionTemplate)
		resPath := b.fullPath(pat.Template)

		// Pre-bind canonical Read and Create views for primary example.
		primaryRead := b.bindFieldList(r.Singular, r.ReadFields, primary.raw)
		primaryCreate := b.bindFieldList(r.Singular, r.CreateFields, primary.raw)

		// 1. List (GET collection)
		if r.Methods.List != nil && collPath != "" {
			if rawOp := lookupRawOperation(pathsObj, collPath, "get"); rawOp != nil {
				items := make([]*Value, 0, len(valid))
				for _, ve := range valid {
					items = append(items, b.bindFieldList(r.Singular, r.ReadFields, ve.raw))
				}
				listResp := buildListResponseValue(r.Methods.List, items)
				ex := &OperationExample{
					PathKey:        collPath,
					HTTPMethod:     "get",
					MethodKind:     MethodList,
					Resource:       r,
					Pattern:        pat,
					ParentPath:     primary.parentPath,
					ParentArgs:     clonePathArgs(primary.parentArgs),
					ResponseBody:   listResp,
					ResponseStatus: detectSuccessStatus(rawOp, "200"),
				}
				b.recordOperation(ex, resGroup)
			}
		}

		// 2. Create (POST collection)
		if r.Methods.Create != nil && collPath != "" {
			if rawOp := lookupRawOperation(pathsObj, collPath, "post"); rawOp != nil {
				var queryArgs []QueryArg
				if r.Methods.Create.SupportsUserSettableID && primary.resourceID != "" {
					queryArgs = append(queryArgs, QueryArg{
						Name:  "id",
						Value: &Value{Kind: ValueString, Type: &model.TypeRef{Kind: model.TypeString}, StringVal: primary.resourceID},
					})
				}
				var respBody *Value
				if !r.Methods.Create.IsLongRunning {
					respBody = primaryRead
				}
				ex := &OperationExample{
					PathKey:        collPath,
					HTTPMethod:     "post",
					MethodKind:     MethodCreate,
					Resource:       r,
					Pattern:        pat,
					ResourcePath:   primary.resourcePath,
					ParentPath:     primary.parentPath,
					ParentArgs:     clonePathArgs(primary.parentArgs),
					ResourceID:     primary.resourceID,
					QueryArgs:      queryArgs,
					ContentType:    detectRequestContentType(rawOp, "application/json"),
					RequestBody:    primaryCreate,
					FullResource:   primaryCreate,
					ResponseBody:   respBody,
					ResponseStatus: detectSuccessStatus(rawOp, "201"),
					IsLongRunning:  r.Methods.Create.IsLongRunning,
				}
				b.recordOperation(ex, resGroup)
			}
		}

		// 3. Get (GET resource)
		if r.Methods.Get != nil && resPath != "" {
			if rawOp := lookupRawOperation(pathsObj, resPath, "get"); rawOp != nil {
				ex := &OperationExample{
					PathKey:        resPath,
					HTTPMethod:     "get",
					MethodKind:     MethodGet,
					Resource:       r,
					Pattern:        pat,
					ResourcePath:   primary.resourcePath,
					ParentPath:     primary.parentPath,
					ParentArgs:     clonePathArgs(primary.parentArgs),
					ResourceID:     primary.resourceID,
					ResponseBody:   primaryRead,
					ResponseStatus: detectSuccessStatus(rawOp, "200"),
				}
				b.recordOperation(ex, resGroup)
			}
		}

		// 4. Update (PATCH resource)
		if r.Methods.Update != nil && resPath != "" {
			if rawOp := lookupRawOperation(pathsObj, resPath, "patch"); rawOp != nil {
				patchBody, updatedFull, updatedRead := b.buildUpdateExample(r, rawOp, valid, primaryCreate, primaryRead)
				var headers []HeaderArg
				if r.Methods.Update.SupportsIfMatch && primary.etag != "" {
					headers = append(headers, HeaderArg{Name: "If-Match", Value: primary.etag})
				}
				var respBody *Value
				if !r.Methods.Update.IsLongRunning {
					respBody = updatedRead
				}
				ex := &OperationExample{
					PathKey:        resPath,
					HTTPMethod:     "patch",
					MethodKind:     MethodUpdate,
					Resource:       r,
					Pattern:        pat,
					ResourcePath:   primary.resourcePath,
					ParentPath:     primary.parentPath,
					ParentArgs:     clonePathArgs(primary.parentArgs),
					ResourceID:     primary.resourceID,
					Headers:        headers,
					ContentType:    detectRequestContentType(rawOp, "application/merge-patch+json"),
					RequestBody:    patchBody,
					FullResource:   updatedFull,
					ResponseBody:   respBody,
					ResponseStatus: detectSuccessStatus(rawOp, "200"),
					IsLongRunning:  r.Methods.Update.IsLongRunning,
				}
				b.recordOperation(ex, resGroup)
			}
		}

		// 5. Apply (PUT resource)
		if r.Methods.Apply != nil && resPath != "" {
			if rawOp := lookupRawOperation(pathsObj, resPath, "put"); rawOp != nil {
				var headers []HeaderArg
				if r.Methods.Apply.SupportsIfMatch && primary.etag != "" {
					headers = append(headers, HeaderArg{Name: "If-Match", Value: primary.etag})
				}
				var respBody *Value
				if !r.Methods.Apply.IsLongRunning {
					respBody = primaryRead
				}
				ex := &OperationExample{
					PathKey:        resPath,
					HTTPMethod:     "put",
					MethodKind:     MethodApply,
					Resource:       r,
					Pattern:        pat,
					ResourcePath:   primary.resourcePath,
					ParentPath:     primary.parentPath,
					ParentArgs:     clonePathArgs(primary.parentArgs),
					ResourceID:     primary.resourceID,
					Headers:        headers,
					ContentType:    detectRequestContentType(rawOp, "application/json"),
					RequestBody:    primaryCreate,
					FullResource:   primaryCreate,
					ResponseBody:   respBody,
					ResponseStatus: detectSuccessStatus(rawOp, "200"),
					IsLongRunning:  r.Methods.Apply.IsLongRunning,
				}
				b.recordOperation(ex, resGroup)
			}
		}

		// 6. Delete (DELETE resource)
		if r.Methods.Delete != nil && resPath != "" {
			if rawOp := lookupRawOperation(pathsObj, resPath, "delete"); rawOp != nil {
				var headers []HeaderArg
				if r.Methods.Delete.SupportsIfMatch && primary.etag != "" {
					headers = append(headers, HeaderArg{Name: "If-Match", Value: primary.etag})
				}
				ex := &OperationExample{
					PathKey:        resPath,
					HTTPMethod:     "delete",
					MethodKind:     MethodDelete,
					Resource:       r,
					Pattern:        pat,
					ResourcePath:   primary.resourcePath,
					ParentPath:     primary.parentPath,
					ParentArgs:     clonePathArgs(primary.parentArgs),
					ResourceID:     primary.resourceID,
					Headers:        headers,
					ResponseStatus: detectSuccessStatus(rawOp, "204"),
					IsLongRunning:  r.Methods.Delete.IsLongRunning,
				}
				b.recordOperation(ex, resGroup)
			}
		}

		// 7. Custom Methods (:action)
		for _, cm := range r.CustomMethods {
			base := resPath
			if cm.IsCollection {
				base = collPath
			}
			if base == "" {
				continue
			}
			cmPath := base + ":" + cm.Name
			httpMethod := strings.ToLower(cm.HTTPMethod)
			rawOp := lookupRawOperation(pathsObj, cmPath, httpMethod)
			if rawOp == nil {
				continue
			}

			var reqBody *Value
			if cm.RequestType != nil {
				if rawReqEx := b.extractOperationRequestExample(rawOp, schemasObj, true); rawReqEx != nil {
					reqBody = b.bindValue(r.Singular, cmPath, rawReqEx, cm.RequestType)
				}
			}
			var contentType string
			if reqBody != nil || httpMethod == "post" || httpMethod == "put" || httpMethod == "patch" {
				contentType = detectRequestContentType(rawOp, "application/json")
			}

			ex := &OperationExample{
				PathKey:        cmPath,
				HTTPMethod:     httpMethod,
				MethodKind:     MethodCustom,
				Resource:       r,
				CustomMethod:   cm,
				Pattern:        pat,
				ResourcePath:   primary.resourcePath,
				ParentPath:     primary.parentPath,
				ParentArgs:     clonePathArgs(primary.parentArgs),
				ResourceID:     primary.resourceID,
				ContentType:    contentType,
				RequestBody:    reqBody,
				ResponseStatus: detectSuccessStatus(rawOp, "200"),
				IsLongRunning:  cm.IsLongRunning,
			}
			b.recordOperation(ex, resGroup)
		}
	}
}

func (b *builder) recordOperation(ex *OperationExample, resGroup *ResourceExamples) {
	key := opLookupKey(ex.PathKey, ex.HTTPMethod)
	if _, exists := b.catalog.byOp[key]; exists {
		return
	}
	b.catalog.byOp[key] = ex
	b.catalog.Operations = append(b.catalog.Operations, ex)

	switch ex.MethodKind {
	case MethodGet:
		resGroup.Get = ex
	case MethodList:
		resGroup.List = ex
	case MethodCreate:
		resGroup.Create = ex
	case MethodUpdate:
		resGroup.Update = ex
	case MethodApply:
		resGroup.Apply = ex
	case MethodDelete:
		resGroup.Delete = ex
	case MethodCustom:
		if ex.CustomMethod != nil {
			resGroup.Custom[ex.CustomMethod.Name] = ex
		}
	}
}

func (b *builder) parseResourceExample(r *model.Resource, rawEx map[string]any, idx int) (parsedResourceExample, bool) {
	rawPath, _ := rawEx["path"].(string)
	rawPath = strings.Trim(strings.TrimSpace(rawPath), "/")
	if rawPath == "" {
		b.addDiagnostic(SeverityError, r.Singular, "", fmt.Sprintf("resource %q example[%d] is missing a \"path\" field matching an AEP-122 pattern", r.Singular, idx))
		return parsedResourceExample{}, false
	}

	patterns := make([]model.Pattern, len(r.Patterns))
	copy(patterns, r.Patterns)
	sort.Slice(patterns, func(i, j int) bool { return patterns[i].Template < patterns[j].Template })

	for _, pat := range patterns {
		parentArgs, resID, parentPath, ok := matchPattern(pat, rawPath)
		if !ok {
			continue
		}
		etag, _ := rawEx["etag"].(string)
		return parsedResourceExample{
			raw:          rawEx,
			pattern:      pat,
			resourcePath: rawPath,
			parentPath:   parentPath,
			parentArgs:   parentArgs,
			resourceID:   resID,
			etag:         etag,
		}, true
	}

	templates := make([]string, 0, len(patterns))
	for _, p := range patterns {
		templates = append(templates, p.Template)
	}
	b.addDiagnostic(SeverityError, r.Singular, rawPath, fmt.Sprintf("resource %q example[%d] path %q does not match any pattern (%s)", r.Singular, idx, rawPath, strings.Join(templates, ", ")))
	return parsedResourceExample{}, false
}

func matchPattern(pat model.Pattern, resourcePath string) ([]PathArg, string, string, bool) {
	parts := strings.Split(resourcePath, "/")
	if len(parts) != len(pat.Segments) {
		return nil, "", "", false
	}

	var parentArgs []PathArg
	var resID string
	parentIdx := 0
	lastSeg := len(pat.Segments) - 1

	for i, seg := range pat.Segments {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			if parts[i] == "" {
				return nil, "", "", false
			}
			if i == lastSeg && pat.IDParam != nil {
				resID = parts[i]
			} else if parentIdx < len(pat.ParentParams) {
				parentArgs = append(parentArgs, PathArg{
					Param: pat.ParentParams[parentIdx],
					Value: parts[i],
				})
				parentIdx++
			}
		} else {
			if parts[i] != seg {
				return nil, "", "", false
			}
		}
	}

	// Derive parent path by dropping the trailing collection + {id} segments (or trailing static segment for singletons).
	parentPath := ""
	if pat.ParentTemplate != "" {
		parentSegCount := len(strings.Split(strings.Trim(pat.ParentTemplate, "/"), "/"))
		if parentSegCount > 0 && parentSegCount <= len(parts) {
			parentPath = strings.Join(parts[:parentSegCount], "/")
		}
	}
	return parentArgs, resID, parentPath, true
}

func (b *builder) buildUpdateExample(
	r *model.Resource,
	rawOp map[string]any,
	valid []parsedResourceExample,
	primaryCreate *Value,
	primaryRead *Value,
) (patchBody *Value, updatedFull *Value, updatedRead *Value) {
	primary := valid[0]

	// Priority 1: Explicit operation-level PATCH requestBody example (do not fall
	// back to the resource schema's own examples, which represent full resources).
	if opReqEx := b.extractOperationRequestExample(rawOp, b.rawSchemas(), false); opReqEx != nil {
		if m, ok := opReqEx.(map[string]any); ok {
			patchBody = b.bindFieldList(r.Singular, r.UpdateFields, m)
			updatedFull = mergePatchIntoObject(primaryCreate, patchBody)
			updatedRead = mergePatchIntoObject(primaryRead, patchBody)
			return patchBody, updatedFull, updatedRead
		}
	}

	// Priority 2: Diff two schema examples sharing the same resource path.
	for i := 1; i < len(valid); i++ {
		if valid[i].resourcePath == primary.resourcePath {
			diffFields := b.computeMergePatchDiff(r, primary.raw, valid[i].raw)
			if len(diffFields) > 0 {
				patchBody = &Value{Kind: ValueObject, Fields: diffFields}
				updatedFull = mergePatchIntoObject(primaryCreate, patchBody)
				updatedRead = mergePatchIntoObject(b.bindFieldList(r.Singular, r.ReadFields, valid[i].raw), patchBody)
				return patchBody, updatedFull, updatedRead
			}
		}
	}

	// Priority 3: Pick up to 2 mutable fields present in the primary human example.
	var picked []FieldValue
	for _, f := range r.UpdateFields {
		val, exists := primary.raw[f.JSONName]
		if !exists {
			continue
		}
		bound := b.bindValue(r.Singular, f.JSONName, val, f.Type)
		if bound != nil {
			picked = append(picked, FieldValue{Field: f, Value: bound})
			if len(picked) >= 2 {
				break
			}
		}
	}
	if len(picked) > 0 {
		patchBody = &Value{Kind: ValueObject, Fields: picked}
	} else {
		patchBody = &Value{Kind: ValueObject}
	}
	return patchBody, primaryCreate, primaryRead
}

func (b *builder) computeMergePatchDiff(r *model.Resource, before, after map[string]any) []FieldValue {
	var out []FieldValue
	for _, f := range r.UpdateFields {
		beforeVal, inBefore := before[f.JSONName]
		afterVal, inAfter := after[f.JSONName]
		switch {
		case !inBefore && !inAfter:
			continue
		case inBefore && (!inAfter || afterVal == nil):
			// Field removed or explicitly set to null -> RFC 7396 null clear.
			out = append(out, FieldValue{
				Field: f,
				Value: &Value{Kind: ValueNull, Type: f.Type},
			})
		case !inBefore && inAfter:
			if bound := b.bindValue(r.Singular, f.JSONName, afterVal, f.Type); bound != nil {
				out = append(out, FieldValue{Field: f, Value: bound})
			}
		default:
			if !reflect.DeepEqual(beforeVal, afterVal) {
				if bound := b.bindValue(r.Singular, f.JSONName, afterVal, f.Type); bound != nil {
					out = append(out, FieldValue{Field: f, Value: bound})
				}
			}
		}
	}
	return out
}

func mergePatchIntoObject(base, patch *Value) *Value {
	if base == nil {
		return patch
	}
	if patch == nil || patch.Kind != ValueObject {
		return base
	}
	patchByKey := make(map[string]FieldValue, len(patch.Fields))
	for _, fv := range patch.Fields {
		if fv.Field != nil {
			patchByKey[fv.Field.JSONName] = fv
		}
	}
	var merged []FieldValue
	seen := make(map[string]bool)
	for _, fv := range base.Fields {
		if fv.Field == nil {
			continue
		}
		key := fv.Field.JSONName
		seen[key] = true
		if pf, ok := patchByKey[key]; ok {
			if pf.Value != nil && pf.Value.Kind == ValueNull {
				continue // cleared by PATCH
			}
			merged = append(merged, pf)
			continue
		}
		merged = append(merged, fv)
	}
	for _, pf := range patch.Fields {
		if pf.Field == nil || seen[pf.Field.JSONName] {
			continue
		}
		if pf.Value != nil && pf.Value.Kind == ValueNull {
			continue
		}
		merged = append(merged, pf)
	}
	sort.Slice(merged, func(i, j int) bool {
		return merged[i].Field.JSONName < merged[j].Field.JSONName
	})
	return &Value{Kind: ValueObject, Type: base.Type, Fields: merged}
}

func buildListResponseValue(lm *model.ListMethod, items []*Value) *Value {
	itemsField := lm.ItemsField
	if itemsField == "" {
		itemsField = "results"
	}
	nextField := lm.NextPageTokenField
	if nextField == "" {
		nextField = "next_page_token"
	}
	fields := []FieldValue{
		{
			Field: &model.Field{JSONName: itemsField, SnakeName: model.ToSnakeCase(itemsField), PascalName: model.ToPascalCase(itemsField)},
			Value: &Value{Kind: ValueArray, Elements: items},
		},
		{
			Field: &model.Field{JSONName: nextField, SnakeName: model.ToSnakeCase(nextField), PascalName: model.ToPascalCase(nextField)},
			Value: &Value{Kind: ValueString, StringVal: ""},
		},
	}
	sort.Slice(fields, func(i, j int) bool {
		return fields[i].Field.JSONName < fields[j].Field.JSONName
	})
	return &Value{Kind: ValueObject, Fields: fields}
}

func (b *builder) bindFieldList(resourceName string, fields []*model.Field, raw map[string]any) *Value {
	out := make([]FieldValue, 0, len(fields))
	for _, f := range fields {
		rawVal, exists := raw[f.JSONName]
		if !exists {
			continue
		}
		bound := b.bindValue(resourceName, f.JSONName, rawVal, f.Type)
		if bound != nil {
			out = append(out, FieldValue{Field: f, Value: bound})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Field.JSONName < out[j].Field.JSONName
	})
	return &Value{Kind: ValueObject, Fields: out}
}

func (b *builder) bindValue(resourceName, fieldPath string, raw any, t *model.TypeRef) *Value {
	if raw == nil {
		return &Value{Kind: ValueNull, Type: t}
	}
	if t == nil || t.Kind == model.TypeAny || t.Kind == model.TypeUnion || t.IsFreeFormJSON {
		jb, err := json.Marshal(raw)
		if err != nil {
			b.addDiagnostic(SeverityWarning, resourceName, fieldPath, fmt.Sprintf("marshaling raw JSON value: %v", err))
			return nil
		}
		return &Value{Kind: ValueRawJSON, Type: t, RawJSON: jb}
	}

	switch t.Kind {
	case model.TypeString:
		s, ok := raw.(string)
		if !ok {
			b.addDiagnostic(SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected string for %s, got %T", fieldPath, raw))
			return nil
		}
		return &Value{Kind: ValueString, Type: t, StringVal: s}

	case model.TypeInt32, model.TypeInt64:
		iv, ok := asInt64(raw)
		if !ok {
			b.addDiagnostic(SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected integer for %s, got %T", fieldPath, raw))
			return nil
		}
		return &Value{Kind: ValueInt, Type: t, IntVal: iv}

	case model.TypeFloat32, model.TypeFloat64:
		fv, ok := asFloat64(raw)
		if !ok {
			b.addDiagnostic(SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected number for %s, got %T", fieldPath, raw))
			return nil
		}
		return &Value{Kind: ValueFloat, Type: t, FloatVal: fv}

	case model.TypeBool:
		bv, ok := raw.(bool)
		if !ok {
			b.addDiagnostic(SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected boolean for %s, got %T", fieldPath, raw))
			return nil
		}
		return &Value{Kind: ValueBool, Type: t, BoolVal: bv}

	case model.TypeEnum:
		if nt, ok := b.typesByName[t.RefName]; ok && nt.Kind == model.NamedTypeEnum {
			for _, ev := range nt.EnumValues {
				if enumValuesMatch(ev.Value, raw) {
					return &Value{
						Kind:     ValueEnum,
						Type:     t,
						EnumName: ev.Name,
						EnumRaw:  raw,
					}
				}
			}
			b.addDiagnostic(SeverityWarning, resourceName, fieldPath, fmt.Sprintf("value %v is not a valid member of enum %s", raw, nt.Name))
			return nil
		}
		if s, ok := raw.(string); ok {
			return &Value{Kind: ValueString, Type: t, StringVal: s}
		}
		if iv, ok := asInt64(raw); ok {
			return &Value{Kind: ValueInt, Type: t, IntVal: iv}
		}
		return nil

	case model.TypeArray:
		arr, ok := raw.([]any)
		if !ok {
			b.addDiagnostic(SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected array for %s, got %T", fieldPath, raw))
			return nil
		}
		elems := make([]*Value, 0, len(arr))
		for i, item := range arr {
			elem := b.bindValue(resourceName, fmt.Sprintf("%s[%d]", fieldPath, i), item, t.Elem)
			if elem != nil {
				elems = append(elems, elem)
			}
		}
		return &Value{Kind: ValueArray, Type: t, Elements: elems}

	case model.TypeMap:
		m, ok := raw.(map[string]any)
		if !ok {
			b.addDiagnostic(SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected object/map for %s, got %T", fieldPath, raw))
			return nil
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		entries := make([]MapEntry, 0, len(keys))
		for _, k := range keys {
			val := b.bindValue(resourceName, fieldPath+"."+k, m[k], t.Elem)
			if val != nil {
				entries = append(entries, MapEntry{Key: k, Value: val})
			}
		}
		return &Value{Kind: ValueMap, Type: t, Entries: entries}

	case model.TypeObject:
		m, ok := raw.(map[string]any)
		if !ok {
			b.addDiagnostic(SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected object for %s, got %T", fieldPath, raw))
			return nil
		}
		if nt, ok := b.typesByName[t.RefName]; ok && nt.Kind == model.NamedTypeObject {
			obj := b.bindFieldList(resourceName, nt.Fields, m)
			obj.Type = t
			return obj
		}
		if refRes, ok := b.resByPascal[t.RefName]; ok {
			obj := b.bindFieldList(resourceName, refRes.Fields, m)
			obj.Type = t
			return obj
		}
		jb, err := json.Marshal(m)
		if err != nil {
			return nil
		}
		return &Value{Kind: ValueRawJSON, Type: t, RawJSON: jb}
	}
	return nil
}

func (b *builder) extractOperationRequestExample(rawOp map[string]any, schemasObj map[string]any, allowSchemaFallback bool) any {
	rb, ok := rawOp["requestBody"].(map[string]any)
	if !ok {
		return nil
	}
	content, ok := rb["content"].(map[string]any)
	if !ok || len(content) == 0 {
		return nil
	}
	mediaTypes := make([]string, 0, len(content))
	for mt := range content {
		mediaTypes = append(mediaTypes, mt)
	}
	sort.Strings(mediaTypes)

	// Prefer merge-patch+json or application/json first if present.
	preferred := make([]string, 0, len(mediaTypes))
	for _, p := range []string{"application/merge-patch+json", "application/json"} {
		if _, exists := content[p]; exists {
			preferred = append(preferred, p)
		}
	}
	for _, mt := range mediaTypes {
		if mt != "application/merge-patch+json" && mt != "application/json" {
			preferred = append(preferred, mt)
		}
	}

	for _, mt := range preferred {
		media, ok := content[mt].(map[string]any)
		if !ok {
			continue
		}
		if ex, ok := media["example"]; ok && ex != nil {
			return ex
		}
		if exs, ok := media["examples"].(map[string]any); ok && len(exs) > 0 {
			names := make([]string, 0, len(exs))
			for k := range exs {
				names = append(names, k)
			}
			sort.Strings(names)
			for _, name := range names {
				if val := b.resolveExampleObject(exs[name]); val != nil {
					return val
				}
			}
		}
		// Optionally fall back to request schema's own example(s) (used for custom method request schemas).
		if allowSchemaFallback {
			if schemaMap, ok := media["schema"].(map[string]any); ok {
				if schemaExs := extractSchemaExamples(schemaMap, schemasObj, nil); len(schemaExs) > 0 {
					return schemaExs[0]
				}
			}
		}
	}
	return nil
}

func (b *builder) resolveExampleObject(raw any) any {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	if ref, _ := m["$ref"].(string); strings.HasPrefix(ref, "#/components/examples/") {
		key := strings.TrimPrefix(ref, "#/components/examples/")
		if comps, ok := b.rawDoc["components"].(map[string]any); ok {
			if exMap, ok := comps["examples"].(map[string]any); ok {
				if target, ok := exMap[key].(map[string]any); ok {
					m = target
				}
			}
		}
	}
	if val, ok := m["value"]; ok {
		return val
	}
	return nil
}

func (b *builder) rawSchemas() map[string]any {
	if comps, ok := b.rawDoc["components"].(map[string]any); ok {
		if schemas, ok := comps["schemas"].(map[string]any); ok {
			return schemas
		}
	}
	if defs, ok := b.rawDoc["definitions"].(map[string]any); ok {
		return defs
	}
	return nil
}

func (b *builder) fullPath(rel string) string {
	rel = strings.TrimLeft(rel, "/")
	if rel == "" {
		return ""
	}
	if b.pathPrefix == "" {
		return "/" + rel
	}
	return b.pathPrefix + "/" + rel
}

func (b *builder) addDiagnostic(sev DiagnosticSeverity, resource, p, msg string) {
	b.catalog.Diagnostics = append(b.catalog.Diagnostics, Diagnostic{
		Severity: sev,
		Resource: resource,
		Path:     p,
		Message:  msg,
	})
}

func extractSchemaExamples(rawSchema map[string]any, schemasObj map[string]any, visited map[string]bool) []map[string]any {
	if rawSchema == nil {
		return nil
	}
	var out []map[string]any
	if arr, ok := rawSchema["examples"].([]any); ok {
		for _, item := range arr {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
	}
	if len(out) == 0 {
		if single, ok := rawSchema["example"].(map[string]any); ok {
			out = append(out, single)
		}
	}
	if len(out) == 0 {
		if ref, _ := rawSchema["$ref"].(string); ref != "" {
			if visited == nil {
				visited = make(map[string]bool)
			}
			if !visited[ref] {
				visited[ref] = true
				if target := resolveLocalSchema(ref, schemasObj); target != nil {
					out = append(out, extractSchemaExamples(target, schemasObj, visited)...)
				}
			}
		}
	}
	if len(out) == 0 {
		if allOf, ok := rawSchema["allOf"].([]any); ok {
			for _, branch := range allOf {
				if bm, ok := branch.(map[string]any); ok {
					out = append(out, extractSchemaExamples(bm, schemasObj, visited)...)
				}
			}
		}
	}
	return out
}

func findResourceSchema(schemas map[string]any, r *model.Resource) (string, map[string]any) {
	if len(schemas) == 0 {
		return "", nil
	}
	keys := make([]string, 0, len(schemas))
	for k := range schemas {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		s, ok := schemas[k].(map[string]any)
		if !ok {
			continue
		}
		if xr, ok := s["x-aep-resource"].(map[string]any); ok {
			if sing, _ := xr["singular"].(string); sing == r.Singular {
				return k, s
			}
		}
	}
	for _, candidate := range []string{r.Singular, r.PascalSingular, r.SnakeSingular} {
		if s, ok := schemas[candidate].(map[string]any); ok {
			return candidate, s
		}
	}
	for _, k := range keys {
		if strings.EqualFold(k, r.Singular) || strings.EqualFold(k, r.PascalSingular) || strings.EqualFold(k, r.SnakeSingular) {
			if s, ok := schemas[k].(map[string]any); ok {
				return k, s
			}
		}
	}
	return "", nil
}

func resolveLocalSchema(ref string, schemas map[string]any) map[string]any {
	for _, prefix := range []string{"#/components/schemas/", "#/definitions/"} {
		if strings.HasPrefix(ref, prefix) {
			key := strings.TrimPrefix(ref, prefix)
			if s, ok := schemas[key].(map[string]any); ok {
				return s
			}
		}
	}
	return nil
}

func lookupRawOperation(pathsObj map[string]any, pathKey, method string) map[string]any {
	if pathsObj == nil {
		return nil
	}
	pi, ok := pathsObj[pathKey].(map[string]any)
	if !ok {
		return nil
	}
	op, ok := pi[strings.ToLower(method)].(map[string]any)
	if !ok {
		return nil
	}
	return op
}

func detectRequestContentType(rawOp map[string]any, fallback string) string {
	rb, ok := rawOp["requestBody"].(map[string]any)
	if !ok {
		return fallback
	}
	content, ok := rb["content"].(map[string]any)
	if !ok || len(content) == 0 {
		return fallback
	}
	if _, ok := content[fallback]; ok {
		return fallback
	}
	if _, ok := content["application/json"]; ok {
		return "application/json"
	}
	keys := make([]string, 0, len(content))
	for k := range content {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys[0]
}

func detectSuccessStatus(rawOp map[string]any, fallback string) string {
	resps, ok := rawOp["responses"].(map[string]any)
	if !ok || len(resps) == 0 {
		return fallback
	}
	if _, ok := resps[fallback]; ok {
		return fallback
	}
	for _, code := range []string{"200", "201", "202", "204"} {
		if _, ok := resps[code]; ok {
			return code
		}
	}
	return fallback
}

func normalizePathPrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" || prefix == "/" {
		return ""
	}
	return "/" + strings.Trim(prefix, "/")
}

func clonePathArgs(in []PathArg) []PathArg {
	if len(in) == 0 {
		return nil
	}
	out := make([]PathArg, len(in))
	copy(out, in)
	return out
}

func decodeJSONValue(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	return normalizeNumbers(raw), nil
}

func normalizeNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		s := x.String()
		if !strings.ContainsAny(s, ".eE") {
			if iv, err := x.Int64(); err == nil {
				return iv
			}
		}
		if fv, err := x.Float64(); err == nil {
			return fv
		}
		return s
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeNumbers(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeNumbers(val)
		}
		return out
	default:
		return v
	}
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		if float64(int64(n)) == n {
			return int64(n), true
		}
		return 0, false
	default:
		return 0, false
	}
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	default:
		return 0, false
	}
}

func enumValuesMatch(enumVal, raw any) bool {
	if reflect.DeepEqual(enumVal, raw) {
		return true
	}
	if ei, ok1 := asInt64(enumVal); ok1 {
		if ri, ok2 := asInt64(raw); ok2 {
			return ei == ri
		}
	}
	return fmt.Sprintf("%v", enumVal) == fmt.Sprintf("%v", raw)
}
