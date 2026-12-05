// Package render provides a shared, statically type-checked text/template
// engine for all aepgen target generators.
//
// Templates are parsed from an embedded fs.FS with missingkey=error enabled
// and statically verified at initialization time against their Go view-model
// struct types via text/template/parse + reflect so field typos fail
// immediately across every branch (including untaken if/else branches).
package render

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"strings"
	"text/template"
)

// Engine wraps a parsed, statically type-checked template set.
type Engine struct {
	tmpl  *template.Template
	funcs template.FuncMap
}

// DefaultFuncs returns the standard helper functions available to all aepgen
// templates.
func DefaultFuncs() template.FuncMap {
	return template.FuncMap{
		"quote":     func(s string) string { return fmt.Sprintf("%q", s) },
		"join":      strings.Join,
		"lower":     strings.ToLower,
		"upper":     strings.ToUpper,
		"trim":      strings.TrimSpace,
		"hasPrefix": strings.HasPrefix,
		"hasSuffix": strings.HasSuffix,
		"docLines":  docLines,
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

// New parses templates matching patterns from fsys, merges extraFuncs onto
// DefaultFuncs, enables missingkey=error, and statically type-checks every
// template listed in bindings against its Go view-model type.
func New(fsys fs.FS, patterns []string, extraFuncs template.FuncMap, bindings map[string]any) (*Engine, error) {
	funcs := DefaultFuncs()
	for k, v := range extraFuncs {
		funcs[k] = v
	}

	t := template.New("").Funcs(funcs).Option("missingkey=error")
	parsed, err := t.ParseFS(fsys, patterns...)
	if err != nil {
		return nil, fmt.Errorf("parsing templates %v: %w", patterns, err)
	}

	e := &Engine{
		tmpl:  parsed,
		funcs: funcs,
	}
	if err := e.Validate(bindings); err != nil {
		return nil, err
	}
	return e, nil
}

// MustNew is like New but panics if parsing or static type-checking fails.
// Calling MustNew from a package-level var ensures every template branch is
// validated against its Go view-model structs on package initialization.
func MustNew(fsys fs.FS, patterns []string, extraFuncs template.FuncMap, bindings map[string]any) *Engine {
	e, err := New(fsys, patterns, extraFuncs, bindings)
	if err != nil {
		panic(fmt.Sprintf("aepgen/internal/render: %v", err))
	}
	return e
}

// RenderText executes template name with data and returns the rendered bytes.
func (e *Engine) RenderText(name string, data any) ([]byte, error) {
	var buf bytes.Buffer
	if err := e.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return nil, fmt.Errorf("executing template %q: %w", name, err)
	}
	return buf.Bytes(), nil
}

// RenderGo executes template name with data and formats the resulting Go source
// using go/format.Source.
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
