// Package render provides a shared, statically type-checked Jinja2 template
// engine (backed by gonja/v2) for all aepgen target generators.
//
// Templates are loaded from an embedded fs.FS with StrictUndefined enabled and
// statically verified at initialization time against their Go view-model
// struct types via gonja/v2's parsed AST + reflect so typos fail immediately
// across every branch (including untaken if/else branches and imported macros).
package render

import (
	"bytes"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"path"
	"reflect"
	"sort"
	"strings"

	"github.com/nikolalohinski/gonja/v2"
	"github.com/nikolalohinski/gonja/v2/builtins"
	"github.com/nikolalohinski/gonja/v2/config"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/nikolalohinski/gonja/v2/loaders"
)

// FilterFunc aliases gonja's filter function signature for callers registering
// custom Jinja filters.
type FilterFunc = exec.FilterFunction

// Engine wraps a parsed, statically type-checked set of Jinja2 templates.
type Engine struct {
	env       *exec.Environment
	cfg       *config.Config
	loader    loaders.Loader
	templates map[string]*exec.Template
}

// fsLoader adapts any fs.FS (including embed.FS and fstest.MapFS) to gonja's
// loaders.Loader interface rooted at rootDir.
type fsLoader struct {
	fsys    fs.FS
	rootDir string
}

func newFSLoader(fsys fs.FS, rootDir string) *fsLoader {
	rootDir = strings.Trim(path.Clean(rootDir), "/")
	if rootDir == "." {
		rootDir = ""
	}
	return &fsLoader{fsys: fsys, rootDir: rootDir}
}

func (l *fsLoader) Resolve(name string) (string, error) {
	cleaned := strings.TrimPrefix(path.Clean(name), "/")
	if cleaned == "" || cleaned == "." {
		return "", fmt.Errorf("invalid template path %q", name)
	}
	if l.rootDir == "" {
		return cleaned, nil
	}
	return path.Join(l.rootDir, cleaned), nil
}

func (l *fsLoader) Read(p string) (io.Reader, error) {
	data, err := fs.ReadFile(l.fsys, p)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}

func (l *fsLoader) Inherit(from string) (loaders.Loader, error) {
	dir := path.Dir(from)
	if dir == "." {
		dir = ""
	}
	return &fsLoader{fsys: l.fsys, rootDir: dir}, nil
}

// DefaultFilters returns the standard custom Jinja2 filters available to all
// aepgen templates in addition to gonja's built-in Jinja2 filters.
func DefaultFilters() map[string]FilterFunc {
	return map[string]FilterFunc{
		"quote": func(_ *exec.Evaluator, in *exec.Value, _ *exec.VarArgs) *exec.Value {
			if in.IsError() {
				return in
			}
			return exec.AsSafeValue(fmt.Sprintf("%q", in.String()))
		},
		"doc_lines": func(_ *exec.Evaluator, in *exec.Value, _ *exec.VarArgs) *exec.Value {
			if in.IsError() {
				return in
			}
			return exec.AsValue(docLines(in.String()))
		},
	}
}

func docLines(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	raw := strings.Split(text, "\n")
	out := make([]string, len(raw))
	for i, line := range raw {
		out[i] = strings.TrimSpace(line)
	}
	return out
}

func newEnvironment(extraFilters map[string]FilterFunc) *exec.Environment {
	filters := exec.NewFilterSet(map[string]exec.FilterFunction{})
	filters.Update(builtins.Filters)
	filters.Update(exec.NewFilterSet(DefaultFilters()))
	if len(extraFilters) > 0 {
		filters.Update(exec.NewFilterSet(extraFilters))
	}
	return &exec.Environment{
		Context:           gonja.DefaultContext.Inherit(),
		Filters:           filters,
		Tests:             builtins.Tests,
		ControlStructures: builtins.ControlStructures,
		Methods:           builtins.Methods,
	}
}

func newConfig() *config.Config {
	cfg := config.New()
	cfg.AutoEscape = false
	cfg.StrictUndefined = true
	cfg.TrimBlocks = true
	cfg.LeftStripBlocks = true
	cfg.KeepTrailingNewline = true
	return cfg
}

// New loads and compiles every *.j2 template under rootDir in fsys, enables
// StrictUndefined, and statically type-checks every template against its Go
// view-model struct in bindings.
//
// Macro-only partial files (e.g. "partials.j2") should be bound to nil in
// bindings; their macros are still statically type-checked whenever imported
// and called by another template.
func New(fsys fs.FS, rootDir string, extraFilters map[string]FilterFunc, bindings map[string]any) (*Engine, error) {
	loader := newFSLoader(fsys, rootDir)
	env := newEnvironment(extraFilters)
	cfg := newConfig()

	searchDir := loader.rootDir
	if searchDir == "" {
		searchDir = "."
	}
	entries, err := fs.ReadDir(fsys, searchDir)
	if err != nil {
		return nil, fmt.Errorf("reading template directory %q: %w", searchDir, err)
	}

	templates := make(map[string]*exec.Template)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".j2") {
			continue
		}
		name := entry.Name()
		resolved, err := loader.Resolve(name)
		if err != nil {
			return nil, fmt.Errorf("resolving template %q: %w", name, err)
		}
		t, err := exec.NewTemplate(resolved, cfg, loader, env)
		if err != nil {
			return nil, fmt.Errorf("parsing template %q: %w", name, err)
		}
		templates[name] = t
	}
	if len(templates) == 0 {
		return nil, fmt.Errorf("no .j2 templates found under %q", searchDir)
	}

	e := &Engine{
		env:       env,
		cfg:       cfg,
		loader:    loader,
		templates: templates,
	}
	if err := e.Validate(bindings); err != nil {
		return nil, err
	}
	return e, nil
}

// MustNew is like New but panics if parsing or static type-checking fails.
// Calling MustNew from a package-level var ensures every template branch is
// validated against its Go view-model structs on package initialization.
func MustNew(fsys fs.FS, rootDir string, extraFilters map[string]FilterFunc, bindings map[string]any) *Engine {
	e, err := New(fsys, rootDir, extraFilters, bindings)
	if err != nil {
		panic(fmt.Sprintf("aepgen/internal/render: %v", err))
	}
	return e
}

// RenderText executes Jinja2 template name with data and returns rendered bytes.
func (e *Engine) RenderText(name string, data any) ([]byte, error) {
	t, ok := e.templates[name]
	if !ok {
		return nil, fmt.Errorf("template %q is not registered", name)
	}
	ctxData, err := toContextMap(data)
	if err != nil {
		return nil, fmt.Errorf("preparing context for template %q: %w", name, err)
	}
	out, err := t.ExecuteToBytes(exec.NewContext(ctxData))
	if err != nil {
		return nil, fmt.Errorf("executing template %q: %w", name, err)
	}
	return out, nil
}

// RenderGo executes Jinja2 template name with data and formats the resulting Go
// source using go/format.Source.
func (e *Engine) RenderGo(name string, data any) ([]byte, error) {
	raw, err := e.RenderText(name, data)
	if err != nil {
		return nil, err
	}
	formatted, err := format.Source(raw)
	if err != nil {
		return nil, fmt.Errorf("formatting Go output from template %q: %w\n--- source ---\n%s", name, err, string(raw))
	}
	return formatted, nil
}

// TemplateNames returns the sorted list of loaded template file names.
func (e *Engine) TemplateNames() []string {
	names := make([]string, 0, len(e.templates))
	for name := range e.templates {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// toContextMap converts a Go view-model struct (or map[string]any or nil) into
// the top-level map passed to gonja's exec.NewContext so templates access
// exported struct fields and zero-arg methods directly by name.
func toContextMap(data any) (map[string]any, error) {
	out := make(map[string]any)
	if data == nil {
		return out, nil
	}
	if m, ok := data.(map[string]any); ok {
		for k, v := range m {
			out[k] = v
		}
		return out, nil
	}

	rv := reflect.ValueOf(data)
	origRV := rv
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return out, nil
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil, fmt.Errorf("template data must be a struct, map[string]any, or nil (got %T)", data)
	}

	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		f := rt.Field(i)
		if !f.IsExported() {
			continue
		}
		out[f.Name] = rv.Field(i).Interface()
	}

	// Also expose zero-argument exported methods on the view struct as callable globals.
	addMethods := func(v reflect.Value) {
		vt := v.Type()
		for i := 0; i < vt.NumMethod(); i++ {
			m := vt.Method(i)
			if !m.IsExported() {
				continue
			}
			if _, exists := out[m.Name]; !exists {
				out[m.Name] = v.Method(i).Interface()
			}
		}
	}
	addMethods(origRV)
	if origRV.Kind() != reflect.Pointer {
		ptr := reflect.New(rt)
		ptr.Elem().Set(rv)
		addMethods(ptr)
	}
	return out, nil
}
