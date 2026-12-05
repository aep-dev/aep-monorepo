// Package golang implements the zero-dependency Go 1.24+ SDK generator.
// It supports both standalone Go module emission (via Generator.Generate) and
// embedded package emission (via GeneratePackage, used by the Terraform
// provider generator to embed internal/sdk/).
package golang

import (
	"fmt"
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
	addText := func(relPath, tmplName string, data any) error {
		b, err := tmpl.RenderText(tmplName, data)
		if err != nil {
			return fmt.Errorf("rendering %s: %w", relPath, err)
		}
		files = append(files, manifest.File{Path: joinRel(relPath), Content: b})
		return nil
	}
	addGo := func(relPath, tmplName string, data any) error {
		b, err := tmpl.RenderGo(tmplName, data)
		if err != nil {
			return fmt.Errorf("rendering %s: %w", relPath, err)
		}
		files = append(files, manifest.File{Path: joinRel(relPath), Content: b})
		return nil
	}

	if pkgOpts.EmitGoMod {
		if err := addText("go.mod", "go.mod.tmpl", goModView{ModulePath: pkgOpts.ModulePath}); err != nil {
			return nil, err
		}
	}

	if err := addGo("internal/runtime/runtime.go", "runtime.go.tmpl", struct{}{}); err != nil {
		return nil, err
	}
	if err := addGo("opt.go", "opt.go.tmpl", pkgOnlyView{PackageName: pkgOpts.PackageName}); err != nil {
		return nil, err
	}
	if err := addGo("errors.go", "errors.go.tmpl", pkgRuntimeView{
		PackageName:   pkgOpts.PackageName,
		RuntimeImport: pkgOpts.RuntimeImportPath,
	}); err != nil {
		return nil, err
	}
	if err := addGo("options.go", "options.go.tmpl", buildOptionsView(pkgOpts.PackageName, pkgOpts.RuntimeImportPath, spec)); err != nil {
		return nil, err
	}
	if spec.HasOperationsResource {
		if err := addGo("operation.go", "operation.go.tmpl", pkgRuntimeView{
			PackageName:   pkgOpts.PackageName,
			RuntimeImport: pkgOpts.RuntimeImportPath,
		}); err != nil {
			return nil, err
		}
	}
	if tv, ok := buildTypesView(pkgOpts.PackageName, spec); ok {
		if err := addGo("types.go", "types.go.tmpl", tv); err != nil {
			return nil, err
		}
	}
	if err := addGo("client.go", "client.go.tmpl", buildClientView(pkgOpts.PackageName, pkgOpts.RuntimeImportPath, spec)); err != nil {
		return nil, err
	}

	for _, r := range spec.Resources {
		if r.IsOperation {
			continue
		}
		rv, err := buildResourceView(pkgOpts.PackageName, pkgOpts.RuntimeImportPath, r)
		if err != nil {
			return nil, fmt.Errorf("rendering resource %q: %w", r.Singular, err)
		}
		if err := addGo(r.SnakeSingular+".go", "resource.go.tmpl", rv); err != nil {
			return nil, err
		}
	}

	if pkgOpts.EmitDocs {
		if err := addText("README.md", "README.md.tmpl", buildReadmeView(pkgOpts.ModulePath, pkgOpts.PackageName, spec)); err != nil {
			return nil, err
		}
		if err := addText("SKILL.md", "SKILL.md.tmpl", buildSkillView(pkgOpts.ModulePath, pkgOpts.PackageName, spec)); err != nil {
			return nil, err
		}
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
