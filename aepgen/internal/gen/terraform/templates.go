package terraform

import (
	"embed"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/render"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

// tmpl holds all parsed Terraform provider templates. Every template file is
// statically type-checked against its Go view-model struct at package init time.
var tmpl = render.MustNew(templateFS, []string{"templates/*.tmpl"}, nil, map[string]any{
	"partials.tmpl":                         nil,
	"main.go.tmpl":                          mainView{},
	"provider.go.tmpl":                      providerView{},
	"helpers.go.tmpl":                       helpersView{},
	"provider_test.go.tmpl":                 providerTestView{},
	"models_nested.go.tmpl":                 nestedModelsView{},
	"resource.go.tmpl":                      resourceView{},
	"data_source_singular.go.tmpl":          singularDataSourceView{},
	"data_source_collection.go.tmpl":        collectionDataSourceView{},
	"go.mod.tmpl":                           goModView{},
	"terraform-registry-manifest.json.tmpl": struct{}{},
	"goreleaser.yml.tmpl":                   goreleaserView{},
	"GNUmakefile.tmpl":                      makefileView{},
	"provider.tf.tmpl":                      providerExampleView{},
	"resource.tf.tmpl":                      hclBlockExampleView{},
	"import.sh.tmpl":                        importExampleView{},
	"data_source_singular.tf.tmpl":          importExampleView{},
	"data_source_collection.tf.tmpl":        hclBlockExampleView{},
	"docs_index.md.tmpl":                    docsIndexView{},
	"docs_resource.md.tmpl":                 docsResourceView{},
	"docs_datasource_singular.md.tmpl":      docsSingularDSView{},
	"docs_datasource_collection.md.tmpl":    docsCollectionDSView{},
	"README.md.tmpl":                        readmeView{},
	"SKILL.md.tmpl":                         skillView{},
})
