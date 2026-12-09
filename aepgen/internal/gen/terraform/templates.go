package terraform

import (
	"embed"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/render"
)

//go:embed templates/*.j2
var templateFS embed.FS

// tmpl holds all parsed Terraform provider Jinja2 templates. Every template file
// is statically type-checked against its Go view-model struct at package init time.
var tmpl = render.MustNew(templateFS, "templates", nil, map[string]any{
	"partials.j2":                         nil,
	"main.go.j2":                          mainView{},
	"provider.go.j2":                      providerView{},
	"helpers.go.j2":                       helpersView{},
	"provider_test.go.j2":                 providerTestView{},
	"models_nested.go.j2":                 nestedModelsView{},
	"resource.go.j2":                      resourceView{},
	"data_source_singular.go.j2":          singularDataSourceView{},
	"data_source_collection.go.j2":        collectionDataSourceView{},
	"go.mod.j2":                           goModView{},
	"terraform-registry-manifest.json.j2": struct{}{},
	"goreleaser.yml.j2":                   goreleaserView{},
	"GNUmakefile.j2":                      makefileView{},
	"provider.tf.j2":                      providerExampleView{},
	"resource.tf.j2":                      hclBlockExampleView{},
	"import.sh.j2":                        importExampleView{},
	"data_source_singular.tf.j2":          importExampleView{},
	"data_source_collection.tf.j2":        hclBlockExampleView{},
	"docs_index.md.j2":                    docsIndexView{},
	"docs_resource.md.j2":                 docsResourceView{},
	"docs_datasource_singular.md.j2":      docsSingularDSView{},
	"docs_datasource_collection.md.j2":    docsCollectionDSView{},
	"README.md.j2":                        readmeView{},
	"SKILL.md.j2":                         skillView{},
})
