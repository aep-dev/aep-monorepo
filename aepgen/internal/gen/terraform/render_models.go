package terraform

import (
	"fmt"
	"sort"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

type nestedModelsView struct {
	SDKImport      string
	NeedsJSONPkg   bool
	NeedsJSONTypes bool
	NeedsTypes     bool
	Models         []nestedModelItemView
}

type nestedModelItemView struct {
	SDKName      string
	TFStructName string
	FnPrefix     string
	Fields       []nestedModelFieldView
}

type nestedModelFieldView struct {
	FieldName   string
	SnakeName   string
	GoType      string
	Doc         string
	IsNested    bool
	WriteOnly   bool
	ToSDKExpr   string
	FromSDKExpr string
}

func uniqueFieldName(base string, used map[string]int) string {
	if base == "" {
		base = "Field"
	}
	used[base]++
	if used[base] == 1 {
		return base
	}
	return fmt.Sprintf("%s%d", base, used[base])
}

func mapFieldNames(fields []*model.Field) map[*model.Field]string {
	used := make(map[string]int, len(fields))
	out := make(map[*model.Field]string, len(fields))
	for _, f := range fields {
		out[f] = uniqueFieldName(f.PascalName, used)
	}
	return out
}

// sdkTypeExpr mirrors golang.goTypeExpr with the "sdk." package qualifier.
func sdkTypeExpr(t *model.TypeRef, forSliceElem bool) string {
	if t == nil {
		return "json.RawMessage"
	}
	switch t.Kind {
	case model.TypeString:
		return "string"
	case model.TypeInt32:
		return "int32"
	case model.TypeInt64:
		return "int64"
	case model.TypeFloat32:
		return "float32"
	case model.TypeFloat64:
		return "float64"
	case model.TypeBool:
		return "bool"
	case model.TypeEnum:
		if t.RefName != "" {
			return "sdk." + t.RefName
		}
		return "string"
	case model.TypeObject:
		if t.RefName == "" {
			return "json.RawMessage"
		}
		if forSliceElem {
			return "sdk." + t.RefName
		}
		return "*sdk." + t.RefName
	case model.TypeArray:
		return "[]" + sdkTypeExpr(t.Elem, true)
	case model.TypeMap:
		return "map[string]" + sdkTypeExpr(t.Elem, true)
	case model.TypeUnion:
		if t.RefName != "" {
			return "sdk." + t.RefName
		}
		return "json.RawMessage"
	default:
		return "json.RawMessage"
	}
}

// sdkOptInnerType mirrors golang.goOptInnerType with the "sdk." package qualifier.
func sdkOptInnerType(t *model.TypeRef) string {
	if t == nil {
		return "json.RawMessage"
	}
	if t.Kind == model.TypeObject && t.RefName != "" {
		return "sdk." + t.RefName
	}
	return sdkTypeExpr(t, true)
}

func isSDKNillable(t *model.TypeRef) bool {
	if t == nil {
		return true
	}
	switch t.Kind {
	case model.TypeArray, model.TypeMap, model.TypeObject, model.TypeAny, model.TypeUnion:
		return true
	default:
		return false
	}
}

func isSDKRawJSON(t *model.TypeRef) bool {
	if t == nil {
		return true
	}
	switch t.Kind {
	case model.TypeAny, model.TypeUnion:
		return true
	case model.TypeObject:
		return t.RefName == ""
	default:
		return false
	}
}

func isNestedTFKind(k tfAttrKind) bool {
	switch k {
	case tfKindSingleNested, tfKindListNested, tfKindSetNested, tfKindMapNested:
		return true
	default:
		return false
	}
}

// sdkToTFExpr returns a Go expression converting an SDK value (`sdkExpr`) into the
// corresponding Terraform model field type, preserving nullness relative to `priorExpr`.
// readOnlyExpr is a Go bool expression ("true", "false", or "readOnly") indicating
// whether all fields should be treated as read-only (for example in data sources).
func sdkToTFExpr(f *model.Field, sdkExpr, priorExpr, readOnlyExpr string, typesByName map[string]*model.NamedType) string {
	info := resolveTFType(f.Type, typesByName)
	readOnlyArg := readOnlyExpr
	if f.ReadOnly || readOnlyArg == "" {
		if f.ReadOnly {
			readOnlyArg = "true"
		} else {
			readOnlyArg = "false"
		}
	}

	switch info.kind {
	case tfKindString:
		valExpr := sdkExpr
		if f.Type != nil && f.Type.Kind == model.TypeEnum && f.Type.RefName != "" {
			valExpr = fmt.Sprintf("string(%s)", sdkExpr)
		}
		return fmt.Sprintf("stringFromAPI(%s, %s, %s)", valExpr, priorExpr, readOnlyArg)
	case tfKindInt64:
		valExpr := sdkExpr
		if f.Type != nil && (f.Type.Kind == model.TypeInt32 || (f.Type.Kind == model.TypeEnum && f.Type.RefName != "")) {
			valExpr = fmt.Sprintf("int64(%s)", sdkExpr)
		}
		return fmt.Sprintf("int64FromAPI(%s, %s, %s)", valExpr, priorExpr, readOnlyArg)
	case tfKindNumber:
		valExpr := sdkExpr
		if f.Type != nil && f.Type.Kind == model.TypeFloat32 {
			valExpr = fmt.Sprintf("float64(%s)", sdkExpr)
		}
		return fmt.Sprintf("float64FromAPI(%s, %s, %s)", valExpr, priorExpr, readOnlyArg)
	case tfKindBool:
		return fmt.Sprintf("boolFromAPI(%s, %s, %s)", sdkExpr, priorExpr, readOnlyArg)
	case tfKindJSON:
		if isSDKRawJSON(f.Type) {
			return fmt.Sprintf("rawToNormalizedJSON(%s)", sdkExpr)
		}
		return fmt.Sprintf("marshalJSONField(%s, diags)", sdkExpr)
	case tfKindSingleNested:
		return fmt.Sprintf("%sFromSDK(ctx, %s, %s, %s, diags)", lowerFirst(info.nestedType.Name), sdkExpr, priorExpr, readOnlyArg)
	case tfKindListNested, tfKindSetNested:
		return fmt.Sprintf("%sSliceFromSDK(ctx, %s, %s, %s, diags)", lowerFirst(info.nestedType.Name), sdkExpr, priorExpr, readOnlyArg)
	case tfKindMapNested:
		return fmt.Sprintf("%sMapFromSDK(ctx, %s, %s, %s, diags)", lowerFirst(info.nestedType.Name), sdkExpr, priorExpr, readOnlyArg)
	case tfKindListPrimitive:
		switch resolveTFType(f.Type.Elem, typesByName).kind {
		case tfKindString:
			return fmt.Sprintf("stringBasedSliceToList(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		case tfKindInt64:
			return fmt.Sprintf("intBasedSliceToList(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		case tfKindNumber:
			return fmt.Sprintf("floatBasedSliceToList(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		case tfKindBool:
			return fmt.Sprintf("boolSliceToList(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		}
	case tfKindSetPrimitive:
		switch resolveTFType(f.Type.Elem, typesByName).kind {
		case tfKindString:
			return fmt.Sprintf("stringBasedSliceToSet(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		case tfKindInt64:
			return fmt.Sprintf("intBasedSliceToSet(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		case tfKindNumber:
			return fmt.Sprintf("floatBasedSliceToSet(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		case tfKindBool:
			return fmt.Sprintf("boolSliceToSet(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		}
	case tfKindMapPrimitive:
		switch resolveTFType(f.Type.Elem, typesByName).kind {
		case tfKindString:
			return fmt.Sprintf("stringBasedMapToTFMap(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		case tfKindInt64:
			return fmt.Sprintf("intBasedMapToTFMap(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		case tfKindNumber:
			return fmt.Sprintf("floatBasedMapToTFMap(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		case tfKindBool:
			return fmt.Sprintf("boolMapToTFMap(ctx, %s, %s, diags)", sdkExpr, priorExpr)
		}
	}
	return fmt.Sprintf("marshalJSONField(%s, diags)", sdkExpr)
}

// tfToSDKValueExpr converts a non-null Terraform field (`tfExpr`) to its SDK value type.
func tfToSDKValueExpr(f *model.Field, tfExpr string, optObjectValue bool, typesByName map[string]*model.NamedType) string {
	info := resolveTFType(f.Type, typesByName)

	switch info.kind {
	case tfKindString:
		base := tfExpr + ".ValueString()"
		if f.Type != nil && f.Type.Kind == model.TypeEnum && f.Type.RefName != "" {
			return fmt.Sprintf("sdk.%s(%s)", f.Type.RefName, base)
		}
		return base
	case tfKindInt64:
		base := tfExpr + ".ValueInt64()"
		if f.Type != nil && f.Type.Kind == model.TypeInt32 {
			return fmt.Sprintf("int32(%s)", base)
		}
		if f.Type != nil && f.Type.Kind == model.TypeEnum && f.Type.RefName != "" {
			return fmt.Sprintf("sdk.%s(%s)", f.Type.RefName, base)
		}
		return base
	case tfKindNumber:
		if f.Type != nil && f.Type.Kind == model.TypeFloat32 {
			return fmt.Sprintf("numberToFloat32(%s)", tfExpr)
		}
		return fmt.Sprintf("numberToFloat64(%s)", tfExpr)
	case tfKindBool:
		return tfExpr + ".ValueBool()"
	case tfKindJSON:
		if isSDKRawJSON(f.Type) {
			return fmt.Sprintf("normalizedJSONToRaw(%s)", tfExpr)
		}
		if f.Type != nil && f.Type.Kind == model.TypeObject && f.Type.RefName != "" {
			if optObjectValue {
				return fmt.Sprintf("unmarshalJSONField[sdk.%s](%s, diags)", f.Type.RefName, tfExpr)
			}
			return fmt.Sprintf("unmarshalJSONFieldPtr[sdk.%s](%s, diags)", f.Type.RefName, tfExpr)
		}
		return fmt.Sprintf("unmarshalJSONField[%s](%s, diags)", sdkTypeExpr(f.Type, false), tfExpr)
	case tfKindSingleNested:
		fn := lowerFirst(info.nestedType.Name) + "ToSDK"
		if optObjectValue {
			return fmt.Sprintf("*%s(ctx, %s, diags)", fn, tfExpr)
		}
		return fmt.Sprintf("%s(ctx, %s, diags)", fn, tfExpr)
	case tfKindListNested, tfKindSetNested:
		return fmt.Sprintf("%sSliceToSDK(ctx, %s, diags)", lowerFirst(info.nestedType.Name), tfExpr)
	case tfKindMapNested:
		return fmt.Sprintf("%sMapToSDK(ctx, %s, diags)", lowerFirst(info.nestedType.Name), tfExpr)
	case tfKindListPrimitive:
		elemExpr := sdkTypeExpr(f.Type.Elem, true)
		switch resolveTFType(f.Type.Elem, typesByName).kind {
		case tfKindString:
			return fmt.Sprintf("listToStringBasedSlice[%s](ctx, %s, diags)", elemExpr, tfExpr)
		case tfKindInt64:
			return fmt.Sprintf("listToIntBasedSlice[%s](ctx, %s, diags)", elemExpr, tfExpr)
		case tfKindNumber:
			return fmt.Sprintf("listToFloatBasedSlice[%s](ctx, %s, diags)", elemExpr, tfExpr)
		case tfKindBool:
			return fmt.Sprintf("listToBoolSlice(ctx, %s, diags)", tfExpr)
		}
	case tfKindSetPrimitive:
		elemExpr := sdkTypeExpr(f.Type.Elem, true)
		switch resolveTFType(f.Type.Elem, typesByName).kind {
		case tfKindString:
			return fmt.Sprintf("setToStringBasedSlice[%s](ctx, %s, diags)", elemExpr, tfExpr)
		case tfKindInt64:
			return fmt.Sprintf("setToIntBasedSlice[%s](ctx, %s, diags)", elemExpr, tfExpr)
		case tfKindNumber:
			return fmt.Sprintf("setToFloatBasedSlice[%s](ctx, %s, diags)", elemExpr, tfExpr)
		case tfKindBool:
			return fmt.Sprintf("setToBoolSlice(ctx, %s, diags)", tfExpr)
		}
	case tfKindMapPrimitive:
		elemExpr := sdkTypeExpr(f.Type.Elem, true)
		switch resolveTFType(f.Type.Elem, typesByName).kind {
		case tfKindString:
			return fmt.Sprintf("mapToStringBasedMap[%s](ctx, %s, diags)", elemExpr, tfExpr)
		case tfKindInt64:
			return fmt.Sprintf("mapToIntBasedMap[%s](ctx, %s, diags)", elemExpr, tfExpr)
		case tfKindNumber:
			return fmt.Sprintf("mapToFloatBasedMap[%s](ctx, %s, diags)", elemExpr, tfExpr)
		case tfKindBool:
			return fmt.Sprintf("mapToBoolMap(ctx, %s, diags)", tfExpr)
		}
	}
	return fmt.Sprintf("unmarshalJSONField[%s](%s, diags)", sdkTypeExpr(f.Type, false), tfExpr)
}

func collectReferencedNestedTypes(spec *model.Spec, typesByName map[string]*model.NamedType) []*model.NamedType {
	visited := make(map[string]bool)
	var walk func(t *model.TypeRef)
	walk = func(t *model.TypeRef) {
		if t == nil {
			return
		}
		info := resolveTFType(t, typesByName)
		if info.nestedType != nil {
			if visited[info.nestedType.Name] {
				return
			}
			visited[info.nestedType.Name] = true
			for _, f := range info.nestedType.Fields {
				walk(f.Type)
			}
		}
	}

	for _, r := range spec.Resources {
		if r.IsOperation {
			continue
		}
		if !isManagedResource(r) && !hasSingularDataSource(r) && !hasCollectionDataSource(r) {
			continue
		}
		for _, f := range r.Fields {
			walk(f.Type)
		}
	}

	names := make([]string, 0, len(visited))
	for n := range visited {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]*model.NamedType, 0, len(names))
	for _, n := range names {
		out = append(out, typesByName[n])
	}
	return out
}

func buildNestedModelsView(sdkImport string, spec *model.Spec, typesByName map[string]*model.NamedType) (nestedModelsView, bool) {
	nested := collectReferencedNestedTypes(spec, typesByName)
	if len(nested) == 0 {
		return nestedModelsView{}, false
	}

	view := nestedModelsView{SDKImport: sdkImport}
	for _, nt := range nested {
		fieldNames := mapFieldNames(nt.Fields)
		item := nestedModelItemView{
			SDKName:      nt.Name,
			TFStructName: nt.Name + "TFModel",
			FnPrefix:     lowerFirst(nt.Name),
		}
		for _, f := range nt.Fields {
			info := resolveTFType(f.Type, typesByName)
			if info.isJSON {
				view.NeedsJSONTypes = true
			}
			if strings.HasPrefix(info.goType, "types.") {
				view.NeedsTypes = true
			}
			fname := fieldNames[f]
			doc := strings.TrimSpace(f.Description)
			if doc == "" {
				doc = fmt.Sprintf("%s maps the %q property.", fname, f.JSONName)
			}
			toSDK := tfToSDKValueExpr(f, "m."+fname, false, typesByName)
			fromSDK := sdkToTFExpr(f, "v."+fname, "p."+fname, "readOnly", typesByName)
			if strings.Contains(toSDK, "json.RawMessage") || strings.Contains(fromSDK, "json.RawMessage") {
				view.NeedsJSONPkg = true
			}
			item.Fields = append(item.Fields, nestedModelFieldView{
				FieldName:   fname,
				SnakeName:   f.SnakeName,
				GoType:      info.goType,
				Doc:         doc,
				IsNested:    isNestedTFKind(info.kind),
				WriteOnly:   f.WriteOnly,
				ToSDKExpr:   toSDK,
				FromSDKExpr: fromSDK,
			})
		}
		view.Models = append(view.Models, item)
	}
	return view, true
}

func lowerFirst(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToLower(s[:1]) + s[1:]
}
