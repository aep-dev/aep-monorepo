package examples

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/diagnostics"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

// BuildOptions configures Example IR extraction and projection.
type BuildOptions struct {
	// PathPrefix is the optional leading path prefix present on paths in the
	// OpenAPI document (e.g. "/v1"). Normalized automatically.
	PathPrefix string
}

// Build extracts human-authored examples from doc (*openapi.OpenAPI), validates
// and binds them against spec (*model.Spec), and projects them into
// deterministic OperationExamples for every matching OpenAPI operation.
//
// Build never fabricates dummy values when human-authored examples are absent;
// missing or invalid examples are reported in Catalog.Diagnostics.
func Build(spec *model.Spec, doc *openapi.OpenAPI, opts BuildOptions) (*Catalog, error) {
	if spec == nil {
		return nil, fmt.Errorf("spec must not be nil")
	}
	if doc == nil {
		return nil, fmt.Errorf("OpenAPI document must not be nil")
	}

	b := &builder{
		spec:        spec,
		doc:         doc,
		pathPrefix:  openapi.NormalizePathPrefix(opts.PathPrefix),
		typesByName: make(map[string]*model.NamedType, len(spec.Types)),
		resByPascal: make(map[string]*model.Resource, len(spec.Resources)),
		catalog: &Catalog{
			Spec:       spec,
			byOp:       make(map[string]*OperationExample),
			byResource: make(map[string]*ResourceExamples),
		},
	}
	for _, nt := range spec.Types {
		b.typesByName[nt.Name] = nt
	}
	for _, r := range spec.Resources {
		b.resByPascal[r.PascalSingular] = r
	}

	b.run()
	b.catalog.Diagnostics = b.diags.Diagnostics()
	return b.catalog, nil
}

type builder struct {
	spec        *model.Spec
	doc         *openapi.OpenAPI
	pathPrefix  string
	typesByName map[string]*model.NamedType
	resByPascal map[string]*model.Resource
	diags       diagnostics.Collector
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
	resources := make([]*model.Resource, len(b.spec.Resources))
	copy(resources, b.spec.Resources)
	sort.Slice(resources, func(i, j int) bool {
		return resources[i].Singular < resources[j].Singular
	})

	for _, r := range resources {
		if r.IsOperation {
			continue
		}
		_, rawSchema := b.doc.FindResourceSchema(r.Singular, r.PascalSingular, r.SnakeSingular)
		rawMsgs := b.doc.ExtractSchemaExamples(rawSchema)
		var rawExamples []map[string]any
		for _, msg := range rawMsgs {
			val, err := openapi.DecodeJSONValue(msg)
			if err != nil {
				continue
			}
			if m, ok := val.(map[string]any); ok {
				rawExamples = append(rawExamples, m)
			}
		}
		if len(rawExamples) == 0 {
			b.diags.Add(
				diagnostics.SeverityWarning,
				r.Singular,
				"",
				fmt.Sprintf("resource %q has no human-authored OpenAPI example (add components.schemas.<schema>.examples)", r.Singular),
			)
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

		// Group valid examples by pattern template so multi-pattern resources
		// project OperationExamples for every covered pattern while keeping
		// valid[0]'s pattern group as the primary group on ResourceExamples.
		grouped := make(map[string][]parsedResourceExample)
		for _, ve := range valid {
			grouped[ve.pattern.Template] = append(grouped[ve.pattern.Template], ve)
		}
		primaryTemplate := valid[0].pattern.Template
		var templates []string
		for tmpl := range grouped {
			if tmpl != primaryTemplate {
				templates = append(templates, tmpl)
			}
		}
		sort.Strings(templates)
		orderedTemplates := append([]string{primaryTemplate}, templates...)

		resGroup := &ResourceExamples{
			Resource:            r,
			PrimaryResourcePath: valid[0].resourcePath,
			Custom:              make(map[string]*OperationExample),
		}
		b.catalog.byResource[r.Singular] = resGroup

		for idx, tmpl := range orderedTemplates {
			b.projectPatternGroup(r, grouped[tmpl], valid, resGroup, idx == 0)
		}
	}
}

func (b *builder) projectPatternGroup(
	r *model.Resource,
	group []parsedResourceExample,
	allValid []parsedResourceExample,
	resGroup *ResourceExamples,
	isPrimaryGroup bool,
) {
	primary := group[0]
	pat := primary.pattern
	collPath := b.fullPath(pat.CollectionTemplate)
	resPath := b.fullPath(pat.Template)

	primaryRead := b.bindFieldList(r.Singular, r.ReadFields, primary.raw)
	primaryCreate := b.bindFieldList(r.Singular, r.CreateFields, primary.raw)

	// 1. List (GET collection)
	if r.Methods.List != nil && collPath != "" {
		if op := b.doc.GetOperation(collPath, "get"); op != nil {
			seenPaths := make(map[string]bool, len(allValid))
			items := make([]*Value, 0, len(allValid))
			for _, ve := range allValid {
				if ve.pattern.CollectionTemplate != pat.CollectionTemplate || ve.parentPath != primary.parentPath {
					continue
				}
				if seenPaths[ve.resourcePath] {
					continue
				}
				seenPaths[ve.resourcePath] = true
				items = append(items, b.bindFieldList(r.Singular, r.ReadFields, ve.raw))
			}
			ex := &OperationExample{
				PathKey:        collPath,
				HTTPMethod:     "get",
				MethodKind:     MethodList,
				Resource:       r,
				Pattern:        pat,
				ResourcePath:   primary.resourcePath,
				ParentPath:     primary.parentPath,
				ParentArgs:     clonePathArgs(primary.parentArgs),
				ResourceID:     primary.resourceID,
				ResponseBody:   buildListResponseValue(r.Methods.List, items),
				ResponseStatus: b.doc.PreferredSuccessStatus(op, "200"),
			}
			b.recordOperation(ex, resGroup, isPrimaryGroup)
		}
	}

	// 2. Create (POST collection)
	if r.Methods.Create != nil && collPath != "" {
		if op := b.doc.GetOperation(collPath, "post"); op != nil {
			var queryArgs []QueryArg
			if r.Methods.Create.SupportsUserSettableID && primary.resourceID != "" {
				queryArgs = append(queryArgs, QueryArg{
					Name:  "id",
					Value: &Value{Kind: ValueString, StringVal: primary.resourceID},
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
				ContentType:    b.doc.PreferredRequestContentType(op, openapi.APPLICATION_JSON),
				RequestBody:    primaryCreate,
				FullResource:   primaryCreate,
				ResponseBody:   respBody,
				ResponseStatus: b.doc.PreferredSuccessStatus(op, "201"),
				IsLongRunning:  r.Methods.Create.IsLongRunning,
			}
			b.recordOperation(ex, resGroup, isPrimaryGroup)
		}
	}

	// 3. Get (GET resource)
	if r.Methods.Get != nil && resPath != "" {
		if op := b.doc.GetOperation(resPath, "get"); op != nil {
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
				ResponseStatus: b.doc.PreferredSuccessStatus(op, "200"),
			}
			b.recordOperation(ex, resGroup, isPrimaryGroup)
		}
	}

	// 4. Update (PATCH resource)
	if r.Methods.Update != nil && resPath != "" {
		if op := b.doc.GetOperation(resPath, "patch"); op != nil {
			patchBody, updatedFull, updatedRead := b.buildUpdateExample(r, op, group, primaryCreate, primaryRead)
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
				ContentType:    b.doc.PreferredRequestContentType(op, openapi.JSON_MERGE_PATCH),
				RequestBody:    patchBody,
				FullResource:   updatedFull,
				ResponseBody:   respBody,
				ResponseStatus: b.doc.PreferredSuccessStatus(op, "200"),
				IsLongRunning:  r.Methods.Update.IsLongRunning,
			}
			b.recordOperation(ex, resGroup, isPrimaryGroup)
		}
	}

	// 5. Apply (PUT resource)
	if r.Methods.Apply != nil && resPath != "" {
		if op := b.doc.GetOperation(resPath, "put"); op != nil {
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
				ContentType:    b.doc.PreferredRequestContentType(op, openapi.APPLICATION_JSON),
				RequestBody:    primaryCreate,
				FullResource:   primaryCreate,
				ResponseBody:   respBody,
				ResponseStatus: b.doc.PreferredSuccessStatus(op, "200"),
				IsLongRunning:  r.Methods.Apply.IsLongRunning,
			}
			b.recordOperation(ex, resGroup, isPrimaryGroup)
		}
	}

	// 6. Delete (DELETE resource)
	if r.Methods.Delete != nil && resPath != "" {
		if op := b.doc.GetOperation(resPath, "delete"); op != nil {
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
				ResponseStatus: b.doc.PreferredSuccessStatus(op, "204"),
				IsLongRunning:  r.Methods.Delete.IsLongRunning,
			}
			b.recordOperation(ex, resGroup, isPrimaryGroup)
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
		op := b.doc.GetOperation(cmPath, httpMethod)
		if op == nil {
			continue
		}

		var reqBody *Value
		if cm.RequestType != nil {
			if rawReqMsg := b.doc.ExtractOperationRequestExample(op, true); len(rawReqMsg) > 0 {
				if rawReqVal, err := openapi.DecodeJSONValue(rawReqMsg); err == nil {
					reqBody = b.bindValue(r.Singular, cmPath, rawReqVal, cm.RequestType)
				}
			}
		}
		var contentType string
		if reqBody != nil || httpMethod == "post" || httpMethod == "put" || httpMethod == "patch" {
			contentType = b.doc.PreferredRequestContentType(op, openapi.APPLICATION_JSON)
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
			ResponseStatus: b.doc.PreferredSuccessStatus(op, "200"),
			IsLongRunning:  cm.IsLongRunning,
		}
		b.recordOperation(ex, resGroup, isPrimaryGroup)
	}
}

func (b *builder) recordOperation(ex *OperationExample, resGroup *ResourceExamples, isPrimaryGroup bool) {
	key := opLookupKey(ex.PathKey, ex.HTTPMethod)
	if _, exists := b.catalog.byOp[key]; exists {
		return
	}
	b.catalog.byOp[key] = ex
	b.catalog.Operations = append(b.catalog.Operations, ex)

	if !isPrimaryGroup {
		return
	}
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
		b.diags.Add(
			diagnostics.SeverityError,
			r.Singular,
			"",
			fmt.Sprintf("resource %q example[%d] is missing a \"path\" field matching an AEP-122 pattern", r.Singular, idx),
		)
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
	b.diags.Add(
		diagnostics.SeverityError,
		r.Singular,
		rawPath,
		fmt.Sprintf("resource %q example[%d] path %q does not match any pattern (%s)", r.Singular, idx, rawPath, strings.Join(templates, ", ")),
	)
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
	op *openapi.Operation,
	valid []parsedResourceExample,
	primaryCreate *Value,
	primaryRead *Value,
) (patchBody *Value, updatedFull *Value, updatedRead *Value) {
	primary := valid[0]

	// Priority 1: Explicit operation-level PATCH requestBody example (do not fall
	// back to the resource schema's own examples, which represent full resources).
	if rawReqMsg := b.doc.ExtractOperationRequestExample(op, false); len(rawReqMsg) > 0 {
		if opReqVal, err := openapi.DecodeJSONValue(rawReqMsg); err == nil {
			if m, ok := opReqVal.(map[string]any); ok {
				patchBody = b.bindFieldList(r.Singular, r.UpdateFields, m)
				updatedFull = mergePatchIntoValue(primaryCreate, patchBody)
				updatedRead = mergePatchIntoValue(primaryRead, patchBody)
				return patchBody, updatedFull, updatedRead
			}
		}
	}

	// Priority 2: Diff two schema examples sharing the same resource path (RFC 7396).
	for i := 1; i < len(valid); i++ {
		if valid[i].resourcePath == primary.resourcePath {
			diffFields := b.computeMergePatchDiff(r.Singular, "", r.UpdateFields, primary.raw, valid[i].raw)
			if len(diffFields) > 0 {
				patchBody = &Value{Kind: ValueObject, Fields: diffFields}
				updatedFull = mergePatchIntoValue(primaryCreate, patchBody)
				afterRead := b.bindFieldList(r.Singular, r.ReadFields, valid[i].raw)
				updatedRead = mergePatchIntoValue(afterRead, patchBody)
				return patchBody, updatedFull, updatedRead
			}
		}
	}

	// Priority 3: Pick up to 2 mutable fields present in the primary human example.
	var picked []FieldValue
	for _, f := range r.UpdateFields {
		val, exists := primary.raw[f.JSONName]
		if !exists || val == nil {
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

func (b *builder) computeMergePatchDiff(
	resourceName, prefix string,
	fields []*model.Field,
	before, after map[string]any,
) []FieldValue {
	var out []FieldValue
	for _, f := range fields {
		beforeVal, inBefore := before[f.JSONName]
		afterVal, inAfter := after[f.JSONName]
		beforePresent := inBefore && beforeVal != nil
		afterPresent := inAfter && afterVal != nil

		fieldPath := f.JSONName
		if prefix != "" {
			fieldPath = prefix + "." + f.JSONName
		}

		switch {
		case !beforePresent && !afterPresent:
			continue
		case beforePresent && !afterPresent:
			// Non-nil field removed or explicitly set to null -> RFC 7396 null clear.
			out = append(out, FieldValue{
				Field: f,
				Value: &Value{Kind: ValueNull, Type: f.Type},
			})
		case !beforePresent && afterPresent:
			if bound := b.bindValue(resourceName, fieldPath, afterVal, f.Type); bound != nil {
				out = append(out, FieldValue{Field: f, Value: bound})
			}
		default:
			if reflect.DeepEqual(beforeVal, afterVal) {
				continue
			}
			// RFC 7396 recursive diff for nested objects and maps.
			if bm, ok1 := beforeVal.(map[string]any); ok1 {
				if am, ok2 := afterVal.(map[string]any); ok2 {
					if nested, handled := b.diffNestedMapOrObject(resourceName, fieldPath, f.Type, bm, am); handled {
						if nested != nil {
							out = append(out, FieldValue{Field: f, Value: nested})
						}
						continue
					}
				}
			}
			if bound := b.bindValue(resourceName, fieldPath, afterVal, f.Type); bound != nil {
				out = append(out, FieldValue{Field: f, Value: bound})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Field.JSONName < out[j].Field.JSONName
	})
	return out
}

func (b *builder) diffNestedMapOrObject(
	resourceName, fieldPath string,
	t *model.TypeRef,
	before, after map[string]any,
) (*Value, bool) {
	if t == nil {
		return nil, false
	}
	switch t.Kind {
	case model.TypeObject:
		nestedFields := b.objectFieldsForType(t)
		if len(nestedFields) == 0 {
			return nil, false
		}
		diff := b.computeMergePatchDiff(resourceName, fieldPath, nestedFields, before, after)
		if len(diff) == 0 {
			return nil, true
		}
		return &Value{Kind: ValueObject, Type: t, Fields: diff}, true
	case model.TypeMap:
		allKeys := make(map[string]struct{}, len(before)+len(after))
		for k := range before {
			allKeys[k] = struct{}{}
		}
		for k := range after {
			allKeys[k] = struct{}{}
		}
		keys := make([]string, 0, len(allKeys))
		for k := range allKeys {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		var entries []MapEntry
		for _, k := range keys {
			bv, inB := before[k]
			av, inA := after[k]
			bPres := inB && bv != nil
			aPres := inA && av != nil
			subPath := fieldPath + "." + k
			switch {
			case !bPres && !aPres:
				continue
			case bPres && !aPres:
				entries = append(entries, MapEntry{Key: k, Value: &Value{Kind: ValueNull, Type: t.Elem}})
			case !bPres && aPres:
				if bound := b.bindValue(resourceName, subPath, av, t.Elem); bound != nil {
					entries = append(entries, MapEntry{Key: k, Value: bound})
				}
			default:
				if reflect.DeepEqual(bv, av) {
					continue
				}
				if bm, ok1 := bv.(map[string]any); ok1 {
					if am, ok2 := av.(map[string]any); ok2 {
						if nested, handled := b.diffNestedMapOrObject(resourceName, subPath, t.Elem, bm, am); handled {
							if nested != nil {
								entries = append(entries, MapEntry{Key: k, Value: nested})
							}
							continue
						}
					}
				}
				if bound := b.bindValue(resourceName, subPath, av, t.Elem); bound != nil {
					entries = append(entries, MapEntry{Key: k, Value: bound})
				}
			}
		}
		if len(entries) == 0 {
			return nil, true
		}
		return &Value{Kind: ValueMap, Type: t, Entries: entries}, true
	default:
		return nil, false
	}
}

func (b *builder) objectFieldsForType(t *model.TypeRef) []*model.Field {
	if t == nil {
		return nil
	}
	if nt, ok := b.typesByName[t.RefName]; ok && nt.Kind == model.NamedTypeObject {
		return nt.Fields
	}
	if refRes, ok := b.resByPascal[t.RefName]; ok {
		return refRes.ReadFields
	}
	return nil
}

// mergePatchIntoValue applies RFC 7396 Merge Patch recursively across nested
// ValueObject and ValueMap nodes, removing null-cleared keys while preserving
// untouched sibling fields.
func mergePatchIntoValue(base, patch *Value) *Value {
	if patch == nil {
		return base
	}
	if patch.Kind == ValueNull {
		return nil
	}
	if base == nil {
		return stripNullsFromValue(patch)
	}
	if base.Kind == ValueObject && patch.Kind == ValueObject {
		return mergePatchIntoObject(base, patch)
	}
	if base.Kind == ValueMap && patch.Kind == ValueMap {
		return mergePatchIntoMap(base, patch)
	}
	return stripNullsFromValue(patch)
}

func mergePatchIntoObject(base, patch *Value) *Value {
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
			if pf.Value == nil || pf.Value.Kind == ValueNull {
				continue // cleared by PATCH
			}
			mv := mergePatchIntoValue(fv.Value, pf.Value)
			if mv != nil {
				merged = append(merged, FieldValue{Field: fv.Field, Value: mv})
			}
			continue
		}
		if fv.Value != nil && fv.Value.Kind == ValueNull {
			continue
		}
		merged = append(merged, fv)
	}
	for _, pf := range patch.Fields {
		if pf.Field == nil || seen[pf.Field.JSONName] {
			continue
		}
		if pf.Value == nil || pf.Value.Kind == ValueNull {
			continue
		}
		if mv := stripNullsFromValue(pf.Value); mv != nil {
			merged = append(merged, FieldValue{Field: pf.Field, Value: mv})
		}
	}
	sort.Slice(merged, func(i, j int) bool {
		return merged[i].Field.JSONName < merged[j].Field.JSONName
	})
	return &Value{Kind: ValueObject, Type: base.Type, Fields: merged}
}

func mergePatchIntoMap(base, patch *Value) *Value {
	patchByKey := make(map[string]MapEntry, len(patch.Entries))
	for _, e := range patch.Entries {
		patchByKey[e.Key] = e
	}
	var merged []MapEntry
	seen := make(map[string]bool)
	for _, e := range base.Entries {
		seen[e.Key] = true
		if pe, ok := patchByKey[e.Key]; ok {
			if pe.Value == nil || pe.Value.Kind == ValueNull {
				continue // cleared by PATCH
			}
			mv := mergePatchIntoValue(e.Value, pe.Value)
			if mv != nil {
				merged = append(merged, MapEntry{Key: e.Key, Value: mv})
			}
			continue
		}
		if e.Value != nil && e.Value.Kind == ValueNull {
			continue
		}
		merged = append(merged, e)
	}
	for _, pe := range patch.Entries {
		if seen[pe.Key] || pe.Value == nil || pe.Value.Kind == ValueNull {
			continue
		}
		if mv := stripNullsFromValue(pe.Value); mv != nil {
			merged = append(merged, MapEntry{Key: pe.Key, Value: mv})
		}
	}
	sort.Slice(merged, func(i, j int) bool {
		return merged[i].Key < merged[j].Key
	})
	return &Value{Kind: ValueMap, Type: base.Type, Entries: merged}
}

func stripNullsFromValue(v *Value) *Value {
	if v == nil || v.Kind == ValueNull {
		return nil
	}
	switch v.Kind {
	case ValueObject:
		var fields []FieldValue
		for _, fv := range v.Fields {
			if fv.Field == nil || fv.Value == nil || fv.Value.Kind == ValueNull {
				continue
			}
			if cleaned := stripNullsFromValue(fv.Value); cleaned != nil {
				fields = append(fields, FieldValue{Field: fv.Field, Value: cleaned})
			}
		}
		return &Value{Kind: ValueObject, Type: v.Type, Fields: fields}
	case ValueMap:
		var entries []MapEntry
		for _, e := range v.Entries {
			if e.Value == nil || e.Value.Kind == ValueNull {
				continue
			}
			if cleaned := stripNullsFromValue(e.Value); cleaned != nil {
				entries = append(entries, MapEntry{Key: e.Key, Value: cleaned})
			}
		}
		return &Value{Kind: ValueMap, Type: v.Type, Entries: entries}
	default:
		return v
	}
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
			b.diags.Add(diagnostics.SeverityWarning, resourceName, fieldPath, fmt.Sprintf("marshaling raw JSON value: %v", err))
			return nil
		}
		return &Value{Kind: ValueRawJSON, Type: t, RawJSON: jb}
	}

	switch t.Kind {
	case model.TypeString:
		s, ok := raw.(string)
		if !ok {
			b.diags.Add(diagnostics.SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected string for %s, got %T", fieldPath, raw))
			return nil
		}
		return &Value{Kind: ValueString, Type: t, StringVal: s}

	case model.TypeInt32, model.TypeInt64:
		iv, ok := asInt64(raw)
		if !ok {
			b.diags.Add(diagnostics.SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected integer for %s, got %T", fieldPath, raw))
			return nil
		}
		if t.Kind == model.TypeInt32 && (iv < math.MinInt32 || iv > math.MaxInt32) {
			b.diags.Add(diagnostics.SeverityWarning, resourceName, fieldPath, fmt.Sprintf("integer %d for %s is out of int32 range [%d, %d]", iv, fieldPath, math.MinInt32, math.MaxInt32))
			return nil
		}
		return &Value{Kind: ValueInt, Type: t, IntVal: iv}

	case model.TypeFloat32, model.TypeFloat64:
		fv, ok := asFloat64(raw)
		if !ok {
			b.diags.Add(diagnostics.SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected number for %s, got %T", fieldPath, raw))
			return nil
		}
		return &Value{Kind: ValueFloat, Type: t, FloatVal: fv}

	case model.TypeBool:
		bv, ok := raw.(bool)
		if !ok {
			b.diags.Add(diagnostics.SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected boolean for %s, got %T", fieldPath, raw))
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
			b.diags.Add(diagnostics.SeverityWarning, resourceName, fieldPath, fmt.Sprintf("value %v is not a valid enum member of %s", raw, nt.Name))
			return nil
		}
		if s, ok := raw.(string); ok {
			return &Value{Kind: ValueString, Type: t, StringVal: s}
		}
		if iv, ok := asInt64(raw); ok {
			return &Value{Kind: ValueInt, Type: t, IntVal: iv}
		}
		b.diags.Add(diagnostics.SeverityWarning, resourceName, fieldPath, fmt.Sprintf("unsupported enum value %v for %s", raw, fieldPath))
		return nil

	case model.TypeArray:
		arr, ok := raw.([]any)
		if !ok {
			b.diags.Add(diagnostics.SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected array for %s, got %T", fieldPath, raw))
			return nil
		}
		elems := make([]*Value, 0, len(arr))
		for i, item := range arr {
			ev := b.bindValue(resourceName, fmt.Sprintf("%s[%d]", fieldPath, i), item, t.Elem)
			if ev != nil {
				elems = append(elems, ev)
			}
		}
		return &Value{Kind: ValueArray, Type: t, Elements: elems}

	case model.TypeMap:
		m, ok := raw.(map[string]any)
		if !ok {
			b.diags.Add(diagnostics.SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected map object for %s, got %T", fieldPath, raw))
			return nil
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		entries := make([]MapEntry, 0, len(keys))
		for _, k := range keys {
			ev := b.bindValue(resourceName, fieldPath+"."+k, m[k], t.Elem)
			if ev != nil {
				entries = append(entries, MapEntry{Key: k, Value: ev})
			}
		}
		return &Value{Kind: ValueMap, Type: t, Entries: entries}

	case model.TypeObject:
		m, ok := raw.(map[string]any)
		if !ok {
			b.diags.Add(diagnostics.SeverityWarning, resourceName, fieldPath, fmt.Sprintf("expected object for %s, got %T", fieldPath, raw))
			return nil
		}
		if nestedFields := b.objectFieldsForType(t); len(nestedFields) > 0 {
			return b.bindNamedFields(resourceName, fieldPath, nestedFields, m, t)
		}
		jb, err := json.Marshal(m)
		if err != nil {
			return nil
		}
		return &Value{Kind: ValueRawJSON, Type: t, RawJSON: jb}
	}

	return nil
}

func (b *builder) bindNamedFields(resourceName, prefix string, fields []*model.Field, raw map[string]any, t *model.TypeRef) *Value {
	out := make([]FieldValue, 0, len(fields))
	for _, f := range fields {
		rawVal, exists := raw[f.JSONName]
		if !exists {
			continue
		}
		subPath := f.JSONName
		if prefix != "" {
			subPath = prefix + "." + f.JSONName
		}
		bound := b.bindValue(resourceName, subPath, rawVal, f.Type)
		if bound != nil {
			out = append(out, FieldValue{Field: f, Value: bound})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Field.JSONName < out[j].Field.JSONName
	})
	return &Value{Kind: ValueObject, Type: t, Fields: out}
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

func clonePathArgs(in []PathArg) []PathArg {
	if len(in) == 0 {
		return nil
	}
	out := make([]PathArg, len(in))
	copy(out, in)
	return out
}

func asInt64(v any) (int64, bool) {
	switch tv := v.(type) {
	case int:
		return int64(tv), true
	case int32:
		return int64(tv), true
	case int64:
		return tv, true
	case json.Number:
		i, err := tv.Int64()
		return i, err == nil
	case float64:
		if math.IsNaN(tv) || math.IsInf(tv, 0) || tv < -9223372036854775808.0 || tv >= 9223372036854775808.0 {
			return 0, false
		}
		iv := int64(tv)
		if float64(iv) == tv {
			return iv, true
		}
		return 0, false
	default:
		return 0, false
	}
}

func asFloat64(v any) (float64, bool) {
	switch tv := v.(type) {
	case float64:
		return tv, true
	case float32:
		return float64(tv), true
	case int:
		return float64(tv), true
	case int32:
		return float64(tv), true
	case int64:
		return float64(tv), true
	case json.Number:
		f, err := tv.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func enumValuesMatch(enumVal, raw any) bool {
	if es, ok1 := enumVal.(string); ok1 {
		rs, ok2 := raw.(string)
		return ok2 && es == rs
	}
	if ei, ok1 := asInt64(enumVal); ok1 {
		ri, ok2 := asInt64(raw)
		return ok2 && ei == ri
	}
	return reflect.DeepEqual(enumVal, raw)
}
