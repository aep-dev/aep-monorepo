package golang

import (
	"fmt"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

type structFieldView struct {
	FieldName   string
	TypeExpr    string
	Tag         string
	Description string
}

type enumValueView struct {
	Name      string
	ValueExpr string
}

type namedTypeView struct {
	Name        string
	Description string
	IsEnum      bool
	IsUnion     bool
	EnumBase    string
	EnumValues  []enumValueView
	Fields      []structFieldView
}

type typesView struct {
	PackageName string
	NeedsJSON   bool
	Types       []namedTypeView
}

func goTypeExpr(t *model.TypeRef, forSliceElem bool) (expr string, needsJSON bool) {
	if t == nil {
		return "json.RawMessage", true
	}
	switch t.Kind {
	case model.TypeString:
		return "string", false
	case model.TypeInt32:
		return "int32", false
	case model.TypeInt64:
		return "int64", false
	case model.TypeFloat32:
		return "float32", false
	case model.TypeFloat64:
		return "float64", false
	case model.TypeBool:
		return "bool", false
	case model.TypeEnum:
		if t.RefName != "" {
			return t.RefName, false
		}
		return "string", false
	case model.TypeObject:
		if t.RefName == "" {
			return "json.RawMessage", true
		}
		if forSliceElem {
			return t.RefName, false
		}
		return "*" + t.RefName, false
	case model.TypeArray:
		elem, nj := goTypeExpr(t.Elem, true)
		return "[]" + elem, nj
	case model.TypeMap:
		elem, nj := goTypeExpr(t.Elem, true)
		return "map[string]" + elem, nj
	case model.TypeUnion:
		if t.RefName != "" {
			return t.RefName, false
		}
		return "json.RawMessage", true
	default:
		return "json.RawMessage", true
	}
}

func goOptInnerType(t *model.TypeRef) (expr string, needsJSON bool) {
	if t == nil {
		return "json.RawMessage", true
	}
	if t.Kind == model.TypeObject && t.RefName != "" {
		return t.RefName, false
	}
	return goTypeExpr(t, true)
}

func isGoNillable(t *model.TypeRef) bool {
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

func buildTypesView(pkgName string, spec *model.Spec) (typesView, bool) {
	if len(spec.Types) == 0 {
		return typesView{}, false
	}

	view := typesView{PackageName: pkgName}
	for _, nt := range spec.Types {
		item := namedTypeView{
			Name:        nt.Name,
			Description: nt.Description,
		}
		switch nt.Kind {
		case model.NamedTypeEnum:
			item.IsEnum = true
			item.EnumBase = "string"
			if nt.EnumType == model.TypeInt64 {
				item.EnumBase = "int64"
			}
			for _, ev := range nt.EnumValues {
				valExpr := fmt.Sprintf("%q", fmt.Sprintf("%v", ev.Value))
				if item.EnumBase == "int64" {
					valExpr = fmt.Sprintf("%v", ev.Value)
				}
				item.EnumValues = append(item.EnumValues, enumValueView{
					Name:      ev.Name,
					ValueExpr: valExpr,
				})
			}
		case model.NamedTypeUnion:
			item.IsUnion = true
			view.NeedsJSON = true
		case model.NamedTypeObject:
			used := map[string]int{}
			for _, f := range nt.Fields {
				expr, nj := goTypeExpr(f.Type, false)
				if nj {
					view.NeedsJSON = true
				}
				tag := f.JSONName
				if !f.Required {
					tag += ",omitempty"
				}
				item.Fields = append(item.Fields, structFieldView{
					FieldName:   uniqueGoFieldName(f.PascalName, used),
					TypeExpr:    expr,
					Tag:         tag,
					Description: f.Description,
				})
			}
		}
		view.Types = append(view.Types, item)
	}
	return view, true
}

func uniqueGoFieldName(base string, used map[string]int) string {
	if base == "" {
		base = "Field"
	}
	used[base]++
	if used[base] == 1 {
		return base
	}
	return fmt.Sprintf("%s%d", base, used[base])
}
