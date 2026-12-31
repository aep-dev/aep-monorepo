package terraform

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

// tfAttrKind classifies how a model.TypeRef maps to Terraform Plugin Framework types.
type tfAttrKind int

const (
	tfKindString tfAttrKind = iota
	tfKindInt64
	tfKindNumber
	tfKindBool
	tfKindJSON
	tfKindListPrimitive
	tfKindSetPrimitive
	tfKindListNested
	tfKindSetNested
	tfKindSingleNested
	tfKindMapPrimitive
	tfKindMapNested
)

type tfTypeInfo struct {
	kind       tfAttrKind
	goType     string // Go type in TF model struct (e.g., "types.String", "jsontypes.Normalized", "*BookAuthorTFModel")
	elemGoType string // Element Go type for slices/maps of objects (e.g., "BookAuthorTFModel")
	elemAttrTy string // Terraform types.<X>Type expression for primitive list/set/map
	nestedType *model.NamedType
	isJSON     bool
}

func resolveTFType(t *model.TypeRef, typesByName map[string]*model.NamedType) tfTypeInfo {
	if t == nil || t.IsFreeFormJSON || t.Recursive || t.Kind == model.TypeAny || t.Kind == model.TypeUnion {
		return tfTypeInfo{kind: tfKindJSON, goType: "jsontypes.Normalized", isJSON: true}
	}
	switch t.Kind {
	case model.TypeString:
		return tfTypeInfo{kind: tfKindString, goType: "types.String"}
	case model.TypeEnum:
		if nt := typesByName[t.RefName]; nt != nil && nt.EnumType == model.TypeInt64 {
			return tfTypeInfo{kind: tfKindInt64, goType: "types.Int64"}
		}
		return tfTypeInfo{kind: tfKindString, goType: "types.String"}
	case model.TypeInt32, model.TypeInt64:
		return tfTypeInfo{kind: tfKindInt64, goType: "types.Int64"}
	case model.TypeFloat32, model.TypeFloat64:
		return tfTypeInfo{kind: tfKindNumber, goType: "types.Number"}
	case model.TypeBool:
		return tfTypeInfo{kind: tfKindBool, goType: "types.Bool"}
	case model.TypeObject:
		if nt := typesByName[t.RefName]; nt != nil && nt.Kind == model.NamedTypeObject && len(nt.Fields) > 0 {
			return tfTypeInfo{
				kind:       tfKindSingleNested,
				goType:     "*" + nt.Name + "TFModel",
				nestedType: nt,
			}
		}
		return tfTypeInfo{kind: tfKindJSON, goType: "jsontypes.Normalized", isJSON: true}
	case model.TypeArray:
		elem := resolveTFType(t.Elem, typesByName)
		if elem.kind == tfKindSingleNested && elem.nestedType != nil {
			k := tfKindListNested
			if t.UniqueItems {
				k = tfKindSetNested
			}
			return tfTypeInfo{
				kind:       k,
				goType:     "[]" + elem.nestedType.Name + "TFModel",
				elemGoType: elem.nestedType.Name + "TFModel",
				nestedType: elem.nestedType,
			}
		}
		if attrExpr, ok := primitiveTFElementType(elem.kind); ok {
			k := tfKindListPrimitive
			goTy := "types.List"
			if t.UniqueItems {
				k = tfKindSetPrimitive
				goTy = "types.Set"
			}
			return tfTypeInfo{
				kind:       k,
				goType:     goTy,
				elemAttrTy: attrExpr,
			}
		}
		return tfTypeInfo{kind: tfKindJSON, goType: "jsontypes.Normalized", isJSON: true}
	case model.TypeMap:
		elem := resolveTFType(t.Elem, typesByName)
		if elem.kind == tfKindSingleNested && elem.nestedType != nil {
			return tfTypeInfo{
				kind:       tfKindMapNested,
				goType:     "map[string]" + elem.nestedType.Name + "TFModel",
				elemGoType: elem.nestedType.Name + "TFModel",
				nestedType: elem.nestedType,
			}
		}
		if attrExpr, ok := primitiveTFElementType(elem.kind); ok {
			return tfTypeInfo{
				kind:       tfKindMapPrimitive,
				goType:     "types.Map",
				elemAttrTy: attrExpr,
			}
		}
		return tfTypeInfo{kind: tfKindJSON, goType: "jsontypes.Normalized", isJSON: true}
	default:
		return tfTypeInfo{kind: tfKindJSON, goType: "jsontypes.Normalized", isJSON: true}
	}
}

func primitiveTFElementType(k tfAttrKind) (string, bool) {
	switch k {
	case tfKindString:
		return "types.StringType", true
	case tfKindInt64:
		return "types.Int64Type", true
	case tfKindNumber:
		return "types.NumberType", true
	case tfKindBool:
		return "types.BoolType", true
	default:
		return "", false
	}
}

// schemaAttrView is the recursive view model rendered by the `schemaAttr` partial.
type schemaAttrView struct {
	Name              string
	SchemaType        string
	Description       string
	Properties        []string
	PlanModifiersExpr string
	ValidatorsExpr    string
	SingleNestedAttrs []schemaAttrView
	NestedObjectAttrs []schemaAttrView
}

type schemaImports struct {
	jsontypes     bool
	planmodifier  bool
	stringPM      bool
	int64PM       bool
	numberPM      bool
	boolPM        bool
	listPM        bool
	setPM         bool
	mapPM         bool
	objectPM      bool
	validator     bool
	stringVal     bool
	int64Val      bool
	listVal       bool
	setVal        bool
	stringDefault bool
	int64Default  bool
	boolDefault   bool
	numberDefault bool
	regexpPkg     bool
	bigPkg        bool
	typesPkg      bool
	timeouts      bool
}

func (im *schemaImports) stdImports() []string {
	var out []string
	if im.bigPkg {
		out = append(out, "math/big")
	}
	if im.regexpPkg {
		out = append(out, "regexp")
	}
	return out
}

func (im *schemaImports) thirdPartyImports() []string {
	var out []string
	if im.jsontypes {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes")
	}
	if im.timeouts {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts")
	}
	if im.int64Val {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework-validators/int64validator")
	}
	if im.listVal {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework-validators/listvalidator")
	}
	if im.setVal {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework-validators/setvalidator")
	}
	if im.stringVal {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator")
	}
	if im.boolDefault {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault")
	}
	if im.boolPM {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier")
	}
	if im.int64Default {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default")
	}
	if im.int64PM {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier")
	}
	if im.listPM {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier")
	}
	if im.mapPM {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier")
	}
	if im.numberDefault {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/numberdefault")
	}
	if im.numberPM {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/numberplanmodifier")
	}
	if im.objectPM {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier")
	}
	if im.planmodifier {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier")
	}
	if im.setPM {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier")
	}
	if im.stringDefault {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault")
	}
	if im.stringPM {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier")
	}
	if im.validator {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/schema/validator")
	}
	if im.typesPkg {
		out = append(out, "github.com/hashicorp/terraform-plugin-framework/types")
	}
	return out
}

func mergeSortedUnique(lists ...[]string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, list := range lists {
		for _, item := range list {
			if item == "" || seen[item] {
				continue
			}
			seen[item] = true
			out = append(out, item)
		}
	}
	sort.Strings(out)
	return out
}

// buildResourceFieldAttr builds a resource schemaAttrView for f.
func buildResourceFieldAttr(f *model.Field, forceReplace bool, typesByName map[string]*model.NamedType, im *schemaImports) schemaAttrView {
	info := resolveTFType(f.Type, typesByName)
	desc := f.Description
	if desc == "" {
		desc = f.SnakeName
	}

	// Mutability flags:
	// - ReadOnly / OUTPUT_ONLY: Computed: true (WITHOUT UseStateForUnknown)
	// - Required: Required: true
	// - Has static default: Optional: true, Computed: true, Default: ...
	// - Otherwise: Optional: true
	defaultExpr := renderDefaultExpr(f, info.kind, im)
	var props []string
	switch {
	case f.ReadOnly:
		props = append(props, "Computed: true")
	case f.Required && defaultExpr == "":
		props = append(props, "Required: true")
	case defaultExpr != "":
		props = append(props, "Optional: true", "Computed: true", "Default: "+defaultExpr)
	default:
		props = append(props, "Optional: true")
	}
	if f.WriteOnly {
		props = append(props, "Sensitive: true")
	}
	if f.Deprecated {
		props = append(props, `DeprecationMessage: "This attribute is deprecated."`)
	}

	requiresReplace := !f.ReadOnly && (f.Immutable || forceReplace)
	attr := schemaAttrView{
		Name:              f.SnakeName,
		Description:       desc,
		Properties:        props,
		PlanModifiersExpr: renderPlanModifiers(info.kind, requiresReplace, im),
		ValidatorsExpr:    renderValidators(f, info.kind, typesByName, im),
	}

	switch info.kind {
	case tfKindString:
		attr.SchemaType = "StringAttribute"
	case tfKindJSON:
		im.jsontypes = true
		attr.SchemaType = "StringAttribute"
		attr.Properties = append(attr.Properties, "CustomType: jsontypes.NormalizedType{}")
	case tfKindInt64:
		attr.SchemaType = "Int64Attribute"
	case tfKindNumber:
		attr.SchemaType = "NumberAttribute"
	case tfKindBool:
		attr.SchemaType = "BoolAttribute"
	case tfKindListPrimitive:
		im.typesPkg = true
		attr.SchemaType = "ListAttribute"
		attr.Properties = append(attr.Properties, "ElementType: "+info.elemAttrTy)
	case tfKindSetPrimitive:
		im.typesPkg = true
		attr.SchemaType = "SetAttribute"
		attr.Properties = append(attr.Properties, "ElementType: "+info.elemAttrTy)
	case tfKindMapPrimitive:
		im.typesPkg = true
		attr.SchemaType = "MapAttribute"
		attr.Properties = append(attr.Properties, "ElementType: "+info.elemAttrTy)
	case tfKindSingleNested:
		attr.SchemaType = "SingleNestedAttribute"
		attr.ValidatorsExpr = ""
		for _, nf := range info.nestedType.Fields {
			attr.SingleNestedAttrs = append(attr.SingleNestedAttrs, buildResourceFieldAttr(nf, false, typesByName, im))
		}
	case tfKindListNested, tfKindSetNested:
		if info.kind == tfKindSetNested {
			attr.SchemaType = "SetNestedAttribute"
		} else {
			attr.SchemaType = "ListNestedAttribute"
		}
		for _, nf := range info.nestedType.Fields {
			attr.NestedObjectAttrs = append(attr.NestedObjectAttrs, buildResourceFieldAttr(nf, false, typesByName, im))
		}
	case tfKindMapNested:
		attr.SchemaType = "MapNestedAttribute"
		attr.ValidatorsExpr = ""
		for _, nf := range info.nestedType.Fields {
			attr.NestedObjectAttrs = append(attr.NestedObjectAttrs, buildResourceFieldAttr(nf, false, typesByName, im))
		}
	}
	return attr
}

// buildDataSourceFieldAttr builds an all-Computed schemaAttrView for a data source field.
func buildDataSourceFieldAttr(f *model.Field, typesByName map[string]*model.NamedType, im *schemaImports) schemaAttrView {
	info := resolveTFType(f.Type, typesByName)
	desc := f.Description
	if desc == "" {
		desc = f.SnakeName
	}

	attr := schemaAttrView{
		Name:        f.SnakeName,
		Description: desc,
		Properties:  []string{"Computed: true"},
	}

	switch info.kind {
	case tfKindString:
		attr.SchemaType = "StringAttribute"
	case tfKindJSON:
		im.jsontypes = true
		attr.SchemaType = "StringAttribute"
		attr.Properties = []string{"CustomType: jsontypes.NormalizedType{}", "Computed: true"}
	case tfKindInt64:
		attr.SchemaType = "Int64Attribute"
	case tfKindNumber:
		attr.SchemaType = "NumberAttribute"
	case tfKindBool:
		attr.SchemaType = "BoolAttribute"
	case tfKindListPrimitive:
		im.typesPkg = true
		attr.SchemaType = "ListAttribute"
		attr.Properties = []string{"ElementType: " + info.elemAttrTy, "Computed: true"}
	case tfKindSetPrimitive:
		im.typesPkg = true
		attr.SchemaType = "SetAttribute"
		attr.Properties = []string{"ElementType: " + info.elemAttrTy, "Computed: true"}
	case tfKindMapPrimitive:
		im.typesPkg = true
		attr.SchemaType = "MapAttribute"
		attr.Properties = []string{"ElementType: " + info.elemAttrTy, "Computed: true"}
	case tfKindSingleNested:
		attr.SchemaType = "SingleNestedAttribute"
		for _, nf := range info.nestedType.Fields {
			attr.SingleNestedAttrs = append(attr.SingleNestedAttrs, buildDataSourceFieldAttr(nf, typesByName, im))
		}
	case tfKindListNested, tfKindSetNested:
		if info.kind == tfKindSetNested {
			attr.SchemaType = "SetNestedAttribute"
		} else {
			attr.SchemaType = "ListNestedAttribute"
		}
		for _, nf := range info.nestedType.Fields {
			attr.NestedObjectAttrs = append(attr.NestedObjectAttrs, buildDataSourceFieldAttr(nf, typesByName, im))
		}
	case tfKindMapNested:
		attr.SchemaType = "MapNestedAttribute"
		for _, nf := range info.nestedType.Fields {
			attr.NestedObjectAttrs = append(attr.NestedObjectAttrs, buildDataSourceFieldAttr(nf, typesByName, im))
		}
	}
	return attr
}

func renderPlanModifiers(kind tfAttrKind, requiresReplace bool, im *schemaImports) string {
	if !requiresReplace {
		return ""
	}
	im.planmodifier = true
	switch kind {
	case tfKindString, tfKindJSON:
		im.stringPM = true
		return "[]planmodifier.String{stringplanmodifier.RequiresReplace()}"
	case tfKindInt64:
		im.int64PM = true
		return "[]planmodifier.Int64{int64planmodifier.RequiresReplace()}"
	case tfKindNumber:
		im.numberPM = true
		return "[]planmodifier.Number{numberplanmodifier.RequiresReplace()}"
	case tfKindBool:
		im.boolPM = true
		return "[]planmodifier.Bool{boolplanmodifier.RequiresReplace()}"
	case tfKindListPrimitive, tfKindListNested:
		im.listPM = true
		return "[]planmodifier.List{listplanmodifier.RequiresReplace()}"
	case tfKindSetPrimitive, tfKindSetNested:
		im.setPM = true
		return "[]planmodifier.Set{setplanmodifier.RequiresReplace()}"
	case tfKindMapPrimitive, tfKindMapNested:
		im.mapPM = true
		return "[]planmodifier.Map{mapplanmodifier.RequiresReplace()}"
	case tfKindSingleNested:
		im.objectPM = true
		return "[]planmodifier.Object{objectplanmodifier.RequiresReplace()}"
	default:
		return ""
	}
}

func renderDefaultExpr(f *model.Field, kind tfAttrKind, im *schemaImports) string {
	if f.ReadOnly || len(f.Default) == 0 || string(f.Default) == "null" {
		return ""
	}
	switch kind {
	case tfKindString:
		var s string
		if err := json.Unmarshal(f.Default, &s); err == nil {
			im.stringDefault = true
			return fmt.Sprintf("stringdefault.StaticString(%q)", s)
		}
	case tfKindBool:
		var bv bool
		if err := json.Unmarshal(f.Default, &bv); err == nil {
			im.boolDefault = true
			return fmt.Sprintf("booldefault.StaticBool(%t)", bv)
		}
	case tfKindInt64:
		var iv int64
		if err := json.Unmarshal(f.Default, &iv); err == nil {
			im.int64Default = true
			return fmt.Sprintf("int64default.StaticInt64(%d)", iv)
		}
	case tfKindNumber:
		var fv float64
		if err := json.Unmarshal(f.Default, &fv); err == nil {
			im.numberDefault = true
			im.bigPkg = true
			return fmt.Sprintf("numberdefault.StaticBigFloat(big.NewFloat(%s))", strconv.FormatFloat(fv, 'g', -1, 64))
		}
	}
	return ""
}

func renderValidators(f *model.Field, kind tfAttrKind, typesByName map[string]*model.NamedType, im *schemaImports) string {
	if f.ReadOnly {
		return ""
	}
	v := f.Validation
	switch kind {
	case tfKindString:
		var parts []string
		var strEnums []string
		if v != nil && len(v.Enum) > 0 {
			for _, raw := range v.Enum {
				if s, ok := raw.(string); ok {
					strEnums = append(strEnums, fmt.Sprintf("%q", s))
				}
			}
		} else if f.Type != nil && f.Type.Kind == model.TypeEnum {
			if nt := typesByName[f.Type.RefName]; nt != nil && nt.EnumType == model.TypeString {
				for _, ev := range nt.EnumValues {
					strEnums = append(strEnums, fmt.Sprintf("%q", fmt.Sprintf("%v", ev.Value)))
				}
			}
		}
		if len(strEnums) > 0 {
			im.stringVal = true
			parts = append(parts, fmt.Sprintf("stringvalidator.OneOf(%s)", strings.Join(strEnums, ", ")))
		}
		if v != nil {
			if v.MinLength != nil && v.MaxLength != nil {
				im.stringVal = true
				parts = append(parts, fmt.Sprintf("stringvalidator.LengthBetween(%d, %d)", *v.MinLength, *v.MaxLength))
			} else if v.MinLength != nil {
				im.stringVal = true
				parts = append(parts, fmt.Sprintf("stringvalidator.LengthAtLeast(%d)", *v.MinLength))
			} else if v.MaxLength != nil {
				im.stringVal = true
				parts = append(parts, fmt.Sprintf("stringvalidator.LengthAtMost(%d)", *v.MaxLength))
			}
			if v.Pattern != "" {
				if _, err := regexp.Compile(v.Pattern); err == nil {
					im.stringVal = true
					im.regexpPkg = true
					parts = append(parts, fmt.Sprintf("stringvalidator.RegexMatches(regexp.MustCompile(%q), %q)", v.Pattern, "must match pattern "+v.Pattern))
				}
			}
		}
		if len(parts) > 0 {
			im.validator = true
			return fmt.Sprintf("[]validator.String{%s}", strings.Join(parts, ", "))
		}
	case tfKindInt64:
		var parts []string
		var intEnums []string
		if v != nil && len(v.Enum) > 0 {
			for _, raw := range v.Enum {
				switch n := raw.(type) {
				case float64:
					intEnums = append(intEnums, strconv.FormatInt(int64(n), 10))
				case int:
					intEnums = append(intEnums, strconv.Itoa(n))
				case int64:
					intEnums = append(intEnums, strconv.FormatInt(n, 10))
				case int32:
					intEnums = append(intEnums, strconv.FormatInt(int64(n), 10))
				}
			}
		} else if f.Type != nil && f.Type.Kind == model.TypeEnum {
			if nt := typesByName[f.Type.RefName]; nt != nil && (nt.EnumType == model.TypeInt64 || nt.EnumType == model.TypeInt32) {
				for _, ev := range nt.EnumValues {
					switch n := ev.Value.(type) {
					case float64:
						intEnums = append(intEnums, strconv.FormatInt(int64(n), 10))
					case int:
						intEnums = append(intEnums, strconv.Itoa(n))
					case int64:
						intEnums = append(intEnums, strconv.FormatInt(n, 10))
					case int32:
						intEnums = append(intEnums, strconv.FormatInt(int64(n), 10))
					}
				}
			}
		}
		if len(intEnums) > 0 {
			im.int64Val = true
			parts = append(parts, fmt.Sprintf("int64validator.OneOf(%s)", strings.Join(intEnums, ", ")))
		}
		if v != nil {
			if v.Minimum != nil && v.Maximum != nil {
				im.int64Val = true
				parts = append(parts, fmt.Sprintf("int64validator.Between(%d, %d)", int64(*v.Minimum), int64(*v.Maximum)))
			} else if v.Minimum != nil {
				im.int64Val = true
				parts = append(parts, fmt.Sprintf("int64validator.AtLeast(%d)", int64(*v.Minimum)))
			} else if v.Maximum != nil {
				im.int64Val = true
				parts = append(parts, fmt.Sprintf("int64validator.AtMost(%d)", int64(*v.Maximum)))
			}
		}
		if len(parts) > 0 {
			im.validator = true
			return fmt.Sprintf("[]validator.Int64{%s}", strings.Join(parts, ", "))
		}
	case tfKindListPrimitive, tfKindListNested:
		if v == nil {
			return ""
		}
		var parts []string
		if v.MinItems != nil && v.MaxItems != nil {
			im.listVal = true
			parts = append(parts, fmt.Sprintf("listvalidator.SizeBetween(%d, %d)", *v.MinItems, *v.MaxItems))
		} else if v.MinItems != nil {
			im.listVal = true
			parts = append(parts, fmt.Sprintf("listvalidator.SizeAtLeast(%d)", *v.MinItems))
		} else if v.MaxItems != nil {
			im.listVal = true
			parts = append(parts, fmt.Sprintf("listvalidator.SizeAtMost(%d)", *v.MaxItems))
		}
		if len(parts) > 0 {
			im.validator = true
			return fmt.Sprintf("[]validator.List{%s}", strings.Join(parts, ", "))
		}
	case tfKindSetPrimitive, tfKindSetNested:
		if v == nil {
			return ""
		}
		var parts []string
		if v.MinItems != nil && v.MaxItems != nil {
			im.setVal = true
			parts = append(parts, fmt.Sprintf("setvalidator.SizeBetween(%d, %d)", *v.MinItems, *v.MaxItems))
		} else if v.MinItems != nil {
			im.setVal = true
			parts = append(parts, fmt.Sprintf("setvalidator.SizeAtLeast(%d)", *v.MinItems))
		} else if v.MaxItems != nil {
			im.setVal = true
			parts = append(parts, fmt.Sprintf("setvalidator.SizeAtMost(%d)", *v.MaxItems))
		}
		if len(parts) > 0 {
			im.validator = true
			return fmt.Sprintf("[]validator.Set{%s}", strings.Join(parts, ", "))
		}
	}
	return ""
}
