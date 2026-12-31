package golang

import (
	"fmt"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

type readmeResourceRow struct {
	PascalPlural string
	Singular     string
	Pattern      string
	Methods      string
}

type readmeView struct {
	SpecName              string
	Description           string
	ModulePath            string
	PackageName           string
	ServerURL             string
	AuthOption            string
	QuickstartListService string
	QuickstartListArgs    string
	Resources             []readmeResourceRow
}

type skillServiceRow struct {
	PascalPlural string
	Singular     string
	Pattern      string
}

type skillView struct {
	KebabPkg    string
	ModulePath  string
	PackageName string
	SpecName    string
	ServerURL   string
	Services    []skillServiceRow
}

func buildReadmeView(modulePath, pkgName string, spec *model.Spec) readmeView {
	v := readmeView{
		SpecName:    spec.Name,
		Description: spec.Description,
		ModulePath:  modulePath,
		PackageName: pkgName,
		ServerURL:   spec.ServerURL,
	}
	if len(spec.AuthSchemes) > 0 {
		switch spec.AuthSchemes[0].Kind {
		case model.AuthKindBearer:
			v.AuthOption = fmt.Sprintf(`%s.WithBearerToken("YOUR_TOKEN")`, pkgName)
		case model.AuthKindAPIKey:
			v.AuthOption = fmt.Sprintf(`%s.With%s("YOUR_API_KEY")`, pkgName, model.ToPascalCase(spec.AuthSchemes[0].Name))
		case model.AuthKindBasic:
			v.AuthOption = fmt.Sprintf(`%s.WithBasicAuth("user", "pass")`, pkgName)
		}
	}

	for _, r := range spec.Resources {
		if r.IsOperation {
			continue
		}
		if v.QuickstartListService == "" && r.Methods.List != nil {
			pat := r.PrimaryPattern()
			var args []string
			if r.IsMultiPattern {
				args = append(args, `"parent-path"`)
			} else {
				for _, p := range pat.ParentParams {
					args = append(args, fmt.Sprintf("%q", p.RawName))
				}
			}
			argsStr := "ctx"
			if len(args) > 0 {
				argsStr += ", " + strings.Join(args, ", ")
			}
			v.QuickstartListService = r.PascalPlural
			v.QuickstartListArgs = argsStr
		}

		var methods []string
		if r.Methods.Create != nil {
			methods = append(methods, "`Create`")
		}
		if r.Methods.Get != nil {
			methods = append(methods, "`Get`")
		}
		if r.Methods.List != nil {
			methods = append(methods, "`List`")
		}
		if r.Methods.Update != nil {
			methods = append(methods, "`Update`")
		}
		if r.Methods.Apply != nil {
			methods = append(methods, "`Apply`")
		}
		if r.Methods.Delete != nil {
			methods = append(methods, "`Delete`")
		}
		for _, cm := range r.CustomMethods {
			methods = append(methods, "`"+cm.PascalName+"`")
		}
		v.Resources = append(v.Resources, readmeResourceRow{
			PascalPlural: r.PascalPlural,
			Singular:     r.Singular,
			Pattern:      r.PrimaryPattern().Template,
			Methods:      strings.Join(methods, ", "),
		})
	}
	return v
}

func buildSkillView(modulePath, pkgName string, spec *model.Spec) skillView {
	v := skillView{
		KebabPkg:    model.ToKebabCase(pkgName),
		ModulePath:  modulePath,
		PackageName: pkgName,
		SpecName:    spec.Name,
		ServerURL:   spec.ServerURL,
	}
	for _, r := range spec.Resources {
		if r.IsOperation {
			continue
		}
		v.Services = append(v.Services, skillServiceRow{
			PascalPlural: r.PascalPlural,
			Singular:     r.Singular,
			Pattern:      r.PrimaryPattern().Template,
		})
	}
	return v
}
