// Package terraform implements the Terraform Plugin Framework (protocol v6)
// provider generator for AEP-compliant APIs. It composes over the generated
// zero-dependency Go SDK (embedded under internal/sdk/ by default, or imported
// from an external module via --go-sdk-module).
package terraform

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen/golang"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/manifest"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

func init() {
	gen.Register(Generator{})
}

// Generator implements gen.Generator for the "terraform" target.
type Generator struct{}

// Name returns the CLI target name ("terraform").
func (Generator) Name() string { return "terraform" }

// PackageOptions controls Terraform provider generation for both standalone
// registry-ready provider repositories and embedded Go packages (such as
// in-repo hermetic E2E fixtures).
type PackageOptions struct {
	// ModulePath is the Go module (or parent package) import path hosting internal/provider and internal/sdk.
	ModulePath string
	// ProviderName is the Terraform provider short type name (for example "bookstore").
	ProviderName string
	// RegistryAddress is the Terraform Registry address (for example "registry.terraform.io/example/bookstore").
	RegistryAddress string
	// GoSDKModule optionally points to an external Go SDK module instead of embedding internal/sdk/.
	GoSDKModule string
	// PathPrefix is an optional slash-separated directory prefix prepended to emitted file paths.
	PathPrefix string
	// EmitMain controls whether main.go is emitted.
	EmitMain bool
	// EmitPackaging controls whether go.mod, terraform-registry-manifest.json, .goreleaser.yml, and GNUmakefile are emitted.
	EmitPackaging bool
	// EmitDocs controls whether README.md, SKILL.md, docs/, and examples/ are emitted.
	EmitDocs bool
	// EmitProviderTest controls whether internal/provider/provider_test.go is emitted.
	EmitProviderTest bool
}

// Generate emits a complete, Terraform Registry-ready provider repository.
func (Generator) Generate(spec *model.Spec, opts gen.Options) ([]manifest.File, error) {
	if spec == nil {
		return nil, fmt.Errorf("spec must not be nil")
	}

	providerName := sanitizeProviderName(opts.Provider)
	if providerName == "" {
		providerName = defaultProviderName(spec)
	}

	modulePath := strings.TrimSpace(opts.Module)
	if modulePath == "" {
		modulePath = "example.com/terraform-provider-" + providerName
	}

	registryAddr := strings.TrimSpace(opts.RegistryAddress)
	if registryAddr == "" {
		registryAddr = "registry.terraform.io/example/" + providerName
	}

	return GeneratePackage(spec, PackageOptions{
		ModulePath:       modulePath,
		ProviderName:     providerName,
		RegistryAddress:  registryAddr,
		GoSDKModule:      strings.TrimSpace(opts.GoSDKModule),
		EmitMain:         true,
		EmitPackaging:    true,
		EmitDocs:         true,
		EmitProviderTest: true,
	})
}

// GeneratePackage emits Terraform provider files according to pkgOpts.
func GeneratePackage(spec *model.Spec, pkgOpts PackageOptions) ([]manifest.File, error) {
	if spec == nil {
		return nil, fmt.Errorf("spec must not be nil")
	}
	providerName := sanitizeProviderName(pkgOpts.ProviderName)
	if providerName == "" {
		providerName = defaultProviderName(spec)
	}
	modulePath := strings.TrimSpace(pkgOpts.ModulePath)
	if modulePath == "" {
		modulePath = "example.com/terraform-provider-" + providerName
	}
	registryAddr := strings.TrimSpace(pkgOpts.RegistryAddress)
	if registryAddr == "" {
		registryAddr = "registry.terraform.io/example/" + providerName
	}

	goSDKModule := strings.TrimSpace(pkgOpts.GoSDKModule)
	sdkImport := goSDKModule
	if sdkImport == "" {
		sdkImport = path.Join(modulePath, "internal/sdk")
	}

	prefix := strings.Trim(pkgOpts.PathPrefix, "/")
	joinRel := func(rel string) string {
		if prefix == "" {
			return rel
		}
		return prefix + "/" + rel
	}

	var files []manifest.File
	addText := func(relPath, tmplName string, data any) ([]byte, error) {
		b, err := tmpl.RenderText(tmplName, data)
		if err != nil {
			return nil, fmt.Errorf("rendering %s: %w", relPath, err)
		}
		files = append(files, manifest.File{Path: joinRel(relPath), Content: b})
		return b, nil
	}
	addGo := func(relPath, tmplName string, data any) error {
		b, err := tmpl.RenderGo(tmplName, data)
		if err != nil {
			return fmt.Errorf("rendering %s: %w", relPath, err)
		}
		files = append(files, manifest.File{Path: joinRel(relPath), Content: b})
		return nil
	}

	// 1. Embedded Go SDK under internal/sdk/ unless using an external Go SDK module.
	if goSDKModule == "" {
		sdkFiles, err := golang.GeneratePackage(spec, golang.PackageOptions{
			ModulePath:        sdkImport,
			PackageName:       "sdk",
			RuntimeImportPath: path.Join(sdkImport, "internal/runtime"),
			PathPrefix:        joinRel("internal/sdk"),
			EmitGoMod:         false,
			EmitDocs:          false,
		})
		if err != nil {
			return nil, fmt.Errorf("generating embedded Go SDK: %w", err)
		}
		files = append(files, sdkFiles...)
	}

	typesByName := make(map[string]*model.NamedType, len(spec.Types))
	for _, nt := range spec.Types {
		typesByName[nt.Name] = nt
	}

	// 2. Entrypoint and packaging files.
	if pkgOpts.EmitMain {
		if err := addGo("main.go", "main.go.tmpl", mainView{ModulePath: modulePath, RegistryAddress: registryAddr}); err != nil {
			return nil, err
		}
	}
	if pkgOpts.EmitPackaging {
		if _, err := addText("go.mod", "go.mod.tmpl", buildGoModView(modulePath, goSDKModule)); err != nil {
			return nil, err
		}
		if _, err := addText("terraform-registry-manifest.json", "terraform-registry-manifest.json.tmpl", struct{}{}); err != nil {
			return nil, err
		}
		if _, err := addText(".goreleaser.yml", "goreleaser.yml.tmpl", goreleaserView{ProviderName: providerName}); err != nil {
			return nil, err
		}
		if _, err := addText("GNUmakefile", "GNUmakefile.tmpl", buildMakefileView(providerName, registryAddr)); err != nil {
			return nil, err
		}
	}

	// 3. Provider core, helpers, and nested models.
	if err := addGo("internal/provider/provider.go", "provider.go.tmpl", buildProviderView(providerName, sdkImport, spec)); err != nil {
		return nil, err
	}
	if err := addGo("internal/provider/helpers.go", "helpers.go.tmpl", helpersView{SDKImport: sdkImport}); err != nil {
		return nil, err
	}
	if pkgOpts.EmitProviderTest {
		if err := addGo("internal/provider/provider_test.go", "provider_test.go.tmpl", providerTestView{ProviderName: providerName}); err != nil {
			return nil, err
		}
	}
	if nestedView, ok := buildNestedModelsView(sdkImport, spec, typesByName); ok {
		if err := addGo("internal/provider/models_nested.go", "models_nested.go.tmpl", nestedView); err != nil {
			return nil, err
		}
	}

	// 4. Resources and Data Sources.
	for _, r := range spec.Resources {
		if isManagedResource(r) {
			if err := addGo("internal/provider/resource_"+r.SnakeSingular+".go", "resource.go.tmpl", buildResourceView(providerName, sdkImport, r, typesByName)); err != nil {
				return nil, err
			}
		}
		if hasSingularDataSource(r) {
			if err := addGo("internal/provider/data_source_"+r.SnakeSingular+".go", "data_source_singular.go.tmpl", buildSingularDataSourceView(providerName, sdkImport, r, typesByName)); err != nil {
				return nil, err
			}
		}
		if hasCollectionDataSource(r) {
			collFile := "internal/provider/data_source_" + collectionDataSourceSnakeName(r) + ".go"
			if err := addGo(collFile, "data_source_collection.go.tmpl", buildCollectionDataSourceView(providerName, sdkImport, r, typesByName)); err != nil {
				return nil, err
			}
		}
	}

	// 5. Docs and HCL examples.
	if pkgOpts.EmitDocs {
		providerExBytes, err := addText("examples/provider/provider.tf", "provider.tf.tmpl", providerExampleView{
			ProviderName:    providerName,
			RegistryAddress: registryAddr,
			ServerURL:       spec.ServerURL,
		})
		if err != nil {
			return nil, err
		}
		providerEx := string(providerExBytes)

		if _, err := addText("README.md", "README.md.tmpl", buildReadmeView(providerName, modulePath, providerEx, spec)); err != nil {
			return nil, err
		}
		if _, err := addText("SKILL.md", "SKILL.md.tmpl", buildSkillView(providerName, registryAddr, spec)); err != nil {
			return nil, err
		}
		if _, err := addText("docs/index.md", "docs_index.md.tmpl", buildDocsIndexView(providerName, providerEx, spec)); err != nil {
			return nil, err
		}

		for _, r := range spec.Resources {
			if isManagedResource(r) {
				resExBytes, err := addText("examples/resources/"+providerName+"_"+r.SnakeSingular+"/resource.tf", "resource.tf.tmpl", buildResourceExampleView(providerName, r, typesByName))
				if err != nil {
					return nil, err
				}
				impBytes, err := addText("examples/resources/"+providerName+"_"+r.SnakeSingular+"/import.sh", "import.sh.tmpl", buildImportExampleView(providerName, r))
				if err != nil {
					return nil, err
				}
				if _, err := addText("docs/resources/"+r.SnakeSingular+".md", "docs_resource.md.tmpl", buildDocsResourceView(providerName, string(resExBytes), string(impBytes), r, typesByName)); err != nil {
					return nil, err
				}
			}
			if hasSingularDataSource(r) {
				dsExBytes, err := addText("examples/data-sources/"+providerName+"_"+r.SnakeSingular+"/data-source.tf", "data_source_singular.tf.tmpl", buildImportExampleView(providerName, r))
				if err != nil {
					return nil, err
				}
				if _, err := addText("docs/data-sources/"+r.SnakeSingular+".md", "docs_datasource_singular.md.tmpl", buildDocsSingularDSView(providerName, string(dsExBytes), r)); err != nil {
					return nil, err
				}
			}
			if hasCollectionDataSource(r) {
				collSnake := collectionDataSourceSnakeName(r)
				collExBytes, err := addText("examples/data-sources/"+providerName+"_"+collSnake+"/data-source.tf", "data_source_collection.tf.tmpl", buildCollectionExampleView(providerName, r, typesByName))
				if err != nil {
					return nil, err
				}
				if _, err := addText("docs/data-sources/"+collSnake+".md", "docs_datasource_collection.md.tmpl", buildDocsCollectionDSView(providerName, string(collExBytes), r)); err != nil {
					return nil, err
				}
			}
		}
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].Path < files[j].Path
	})
	return files, nil
}

func isManagedResource(r *model.Resource) bool {
	if r == nil || r.IsOperation {
		return false
	}
	return r.Methods.Create != nil || r.Methods.Apply != nil
}

func hasSingularDataSource(r *model.Resource) bool {
	if r == nil || r.IsOperation {
		return false
	}
	return r.Methods.Get != nil
}

func hasCollectionDataSource(r *model.Resource) bool {
	if r == nil || r.IsOperation {
		return false
	}
	return r.Methods.List != nil
}

func defaultProviderName(spec *model.Spec) string {
	base := spec.Name
	if idx := strings.Index(base, "."); idx > 0 {
		base = base[:idx]
	}
	name := sanitizeProviderName(base)
	if name == "" {
		return "aep"
	}
	return name
}

func sanitizeProviderName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.TrimPrefix(s, "terraform-provider-")
	s = model.ToSnakeCase(s)
	s = strings.Trim(s, "_")
	return s
}
