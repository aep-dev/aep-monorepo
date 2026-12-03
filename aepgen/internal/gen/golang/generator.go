// Package golang implements the zero-dependency Go 1.24+ SDK generator.
// It supports both standalone Go module emission (via Generator.Generate) and
// embedded package emission (via GeneratePackage, used by the Terraform
// provider generator to embed internal/sdk/).
package golang

import (
	"fmt"
	"go/format"
	"path"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/manifest"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

func init() {
	gen.Register(Generator{})
}

// Generator implements gen.Generator for the "go" target.
type Generator struct{}

func (Generator) Name() string { return "go" }

// PackageOptions controls Go SDK code generation for both standalone modules
// and embedded packages (such as internal/sdk inside a Terraform provider).
type PackageOptions struct {
	// ModulePath is the Go module import path written to go.mod and used in docs.
	ModulePath string
	// PackageName is the Go package declaration emitted for top-level SDK files.
	PackageName string
	// RuntimeImportPath is the Go import path for the embedded internal/runtime package.
	RuntimeImportPath string
	// PathPrefix is an optional slash-separated directory prefix prepended to emitted file paths.
	PathPrefix string
	// EmitGoMod controls whether a standalone go.mod file is emitted.
	EmitGoMod bool
	// EmitDocs controls whether README.md and SKILL.md are emitted alongside the Go code.
	EmitDocs bool
}

// Generate emits a standalone zero-dependency Go SDK module.
func (Generator) Generate(spec *model.Spec, opts gen.Options) ([]manifest.File, error) {
	if spec == nil {
		return nil, fmt.Errorf("spec must not be nil")
	}
	modulePath := strings.TrimSpace(opts.Module)
	if modulePath == "" {
		pkg := defaultPackageName(spec)
		modulePath = "example.com/" + pkg
	}
	pkgName := strings.TrimSpace(opts.Package)
	if pkgName == "" {
		pkgName = derivePackageName(modulePath, spec)
	}
	pkgName = sanitizeGoPackageName(pkgName)

	return GeneratePackage(spec, PackageOptions{
		ModulePath:        modulePath,
		PackageName:       pkgName,
		RuntimeImportPath: path.Join(modulePath, "internal/runtime"),
		EmitGoMod:         true,
		EmitDocs:          true,
	})
}

// GeneratePackage emits the Go SDK files under pkgOpts.PathPrefix.
func GeneratePackage(spec *model.Spec, pkgOpts PackageOptions) ([]manifest.File, error) {
	if spec == nil {
		return nil, fmt.Errorf("spec must not be nil")
	}
	if pkgOpts.PackageName == "" {
		pkgOpts.PackageName = defaultPackageName(spec)
	}
	pkgOpts.PackageName = sanitizeGoPackageName(pkgOpts.PackageName)
	if pkgOpts.RuntimeImportPath == "" {
		if pkgOpts.ModulePath == "" {
			return nil, fmt.Errorf("either ModulePath or RuntimeImportPath is required")
		}
		pkgOpts.RuntimeImportPath = path.Join(pkgOpts.ModulePath, "internal/runtime")
	}

	prefix := strings.Trim(pkgOpts.PathPrefix, "/")
	joinRel := func(rel string) string {
		if prefix == "" {
			return rel
		}
		return prefix + "/" + rel
	}

	var files []manifest.File
	addGo := func(relPath, src string) error {
		formatted, err := format.Source([]byte(src))
		if err != nil {
			return fmt.Errorf("formatting generated %s: %w\n--- source ---\n%s", relPath, err, src)
		}
		files = append(files, manifest.File{
			Path:    joinRel(relPath),
			Content: formatted,
		})
		return nil
	}

	if pkgOpts.EmitGoMod {
		goMod := fmt.Sprintf("module %s\n\ngo 1.24\n", pkgOpts.ModulePath)
		files = append(files, manifest.File{
			Path:    joinRel("go.mod"),
			Content: []byte(goMod),
		})
	}

	if err := addGo("internal/runtime/runtime.go", renderRuntimeGo()); err != nil {
		return nil, err
	}
	if err := addGo("opt.go", renderOptGo(pkgOpts.PackageName)); err != nil {
		return nil, err
	}
	if err := addGo("errors.go", renderErrorsGo(pkgOpts.PackageName, pkgOpts.RuntimeImportPath)); err != nil {
		return nil, err
	}
	if err := addGo("options.go", renderOptionsGo(pkgOpts.PackageName, pkgOpts.RuntimeImportPath, spec)); err != nil {
		return nil, err
	}
	if spec.HasOperationsResource {
		if err := addGo("operation.go", renderOperationGo(pkgOpts.PackageName, pkgOpts.RuntimeImportPath)); err != nil {
			return nil, err
		}
	}
	if typesSrc := renderTypesGo(pkgOpts.PackageName, spec); typesSrc != "" {
		if err := addGo("types.go", typesSrc); err != nil {
			return nil, err
		}
	}
	if err := addGo("client.go", renderClientGo(pkgOpts.PackageName, pkgOpts.RuntimeImportPath, spec)); err != nil {
		return nil, err
	}

	for _, r := range spec.Resources {
		if r.IsOperation {
			continue
		}
		fileName := r.SnakeSingular + ".go"
		src, err := renderResourceGo(pkgOpts.PackageName, pkgOpts.RuntimeImportPath, r)
		if err != nil {
			return nil, fmt.Errorf("rendering resource %q: %w", r.Singular, err)
		}
		if err := addGo(fileName, src); err != nil {
			return nil, err
		}
	}

	if pkgOpts.EmitDocs {
		files = append(files,
			manifest.File{
				Path:    joinRel("README.md"),
				Content: []byte(renderReadmeMD(pkgOpts.ModulePath, pkgOpts.PackageName, spec)),
			},
			manifest.File{
				Path:    joinRel("SKILL.md"),
				Content: []byte(renderSkillMD(pkgOpts.ModulePath, pkgOpts.PackageName, spec)),
			},
		)
	}

	return files, nil
}

func defaultPackageName(spec *model.Spec) string {
	base := spec.Name
	if idx := strings.Index(base, "."); idx > 0 {
		base = base[:idx]
	}
	return sanitizeGoPackageName(base)
}

func derivePackageName(modulePath string, spec *model.Spec) string {
	seg := path.Base(modulePath)
	// Strip version suffixes like /v2
	if len(seg) >= 2 && seg[0] == 'v' && seg[1] >= '0' && seg[1] <= '9' {
		seg = path.Base(path.Dir(modulePath))
	}
	seg = strings.TrimPrefix(seg, "go-")
	seg = strings.TrimSuffix(seg, "-go")
	seg = strings.TrimSuffix(seg, "-sdk")
	if sanitized := sanitizeGoPackageName(seg); sanitized != "" && sanitized != "sdk" {
		return sanitized
	}
	return defaultPackageName(spec)
}

func sanitizeGoPackageName(name string) string {
	s := strings.ToLower(model.ToSnakeCase(name))
	s = strings.ReplaceAll(s, "_", "")
	if s == "" {
		return "client"
	}
	if s[0] >= '0' && s[0] <= '9' {
		s = "sdk" + s
	}
	return model.GoSafeIdent(s)
}
