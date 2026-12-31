package golang

import (
	"embed"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/render"
)

//go:embed templates/*.j2
var templateFS embed.FS

// tmpl holds all parsed Go SDK Jinja2 templates. Every template file is
// statically type-checked against its Go view-model struct at package init time.
var tmpl = render.MustNew(templateFS, "templates", nil, map[string]any{
	"partials.j2":     nil,
	"go.mod.j2":       goModView{},
	"runtime.go.j2":   struct{}{},
	"opt.go.j2":       pkgOnlyView{},
	"errors.go.j2":    pkgRuntimeView{},
	"options.go.j2":   optionsView{},
	"operation.go.j2": pkgRuntimeView{},
	"types.go.j2":     typesView{},
	"client.go.j2":    clientView{},
	"resource.go.j2":  resourceView{},
	"README.md.j2":    readmeView{},
	"SKILL.md.j2":     skillView{},
})
