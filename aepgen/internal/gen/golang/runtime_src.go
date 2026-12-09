package golang

import (
	"fmt"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

type goModView struct {
	ModulePath string
}

type pkgOnlyView struct {
	PackageName string
}

type pkgRuntimeView struct {
	PackageName   string
	RuntimeImport string
}

type authHelperView struct {
	Doc        string
	FuncName   string
	Params     string
	ReturnExpr string
}

type optionsView struct {
	PackageName   string
	RuntimeImport string
	AuthHelpers   []authHelperView
}

func buildOptionsView(pkgName, runtimeImport string, spec *model.Spec) optionsView {
	v := optionsView{
		PackageName:   pkgName,
		RuntimeImport: runtimeImport,
	}
	for _, scheme := range spec.AuthSchemes {
		fnName := "With" + model.ToPascalCase(scheme.Name)
		switch scheme.Kind {
		case model.AuthKindAPIKey:
			if scheme.In == "query" {
				v.AuthHelpers = append(v.AuthHelpers, authHelperView{
					Doc:        fmt.Sprintf("%s configures API key authentication using query parameter %q.", fnName, scheme.ParamName),
					FuncName:   fnName,
					Params:     "apiKey string",
					ReturnExpr: fmt.Sprintf("WithAPIKeyQuery(%q, apiKey)", scheme.ParamName),
				})
			} else {
				hdr := scheme.ParamName
				if hdr == "" {
					hdr = "X-API-Key"
				}
				v.AuthHelpers = append(v.AuthHelpers, authHelperView{
					Doc:        fmt.Sprintf("%s configures API key authentication using header %q.", fnName, hdr),
					FuncName:   fnName,
					Params:     "apiKey string",
					ReturnExpr: fmt.Sprintf("WithAPIKeyHeader(%q, apiKey)", hdr),
				})
			}
		case model.AuthKindBearer:
			if fnName != "WithBearerToken" {
				v.AuthHelpers = append(v.AuthHelpers, authHelperView{
					Doc:        fmt.Sprintf("%s configures Bearer authentication for scheme %q.", fnName, scheme.Name),
					FuncName:   fnName,
					Params:     "token string",
					ReturnExpr: "WithBearerToken(token)",
				})
			}
		case model.AuthKindBasic:
			if fnName != "WithBasicAuth" {
				v.AuthHelpers = append(v.AuthHelpers, authHelperView{
					Doc:        fmt.Sprintf("%s configures Basic authentication for scheme %q.", fnName, scheme.Name),
					FuncName:   fnName,
					Params:     "username, password string",
					ReturnExpr: "WithBasicAuth(username, password)",
				})
			}
		}
	}
	return v
}
