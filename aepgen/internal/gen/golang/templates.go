package golang

import (
	"embed"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/render"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

// tmpl holds all parsed Go SDK templates. Every template file is statically
// type-checked against its Go view-model struct at package init time.
var tmpl = render.MustNew(templateFS, []string{"templates/*.tmpl"}, nil, map[string]any{
	"partials.tmpl":     nil,
	"go.mod.tmpl":       goModView{},
	"runtime.go.tmpl":   struct{}{},
	"opt.go.tmpl":       pkgOnlyView{},
	"errors.go.tmpl":    pkgRuntimeView{},
	"options.go.tmpl":   optionsView{},
	"operation.go.tmpl": pkgRuntimeView{},
	"types.go.tmpl":     typesView{},
	"client.go.tmpl":    clientView{},
	"resource.go.tmpl":  resourceView{},
	"README.md.tmpl":    readmeView{},
	"SKILL.md.tmpl":     skillView{},
})
