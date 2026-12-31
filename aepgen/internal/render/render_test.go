package render_test

import (
	"testing"
	"testing/fstest"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/render"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type sampleItem struct {
	Label string
	Count int
}

type sampleView struct {
	Name   string
	Active bool
	Items  []sampleItem
	Child  *sampleView
	hidden string
}

func (s sampleView) UpperName() string {
	return s.Name
}

func TestEngineRenderGoAndText(t *testing.T) {
	fsys := fstest.MapFS{
		"templates/hello.go.j2": &fstest.MapFile{
			Data: []byte(`package demo

// {{ Name }}
const Greeting = {{ Name | quote }}
{% for item in Items %}
// item {{ item.Label }} ({{ item.Count }})
{% endfor %}
`),
		},
		"templates/readme.md.j2": &fstest.MapFile{
			Data: []byte("# {{ UpperName() }}\n"),
		},
	}

	eng, err := render.New(fsys, "templates", nil, map[string]any{
		"hello.go.j2":  sampleView{},
		"readme.md.j2": sampleView{},
	})
	require.NoError(t, err)

	goOut, err := eng.RenderGo("hello.go.j2", sampleView{
		Name:  "bookstore",
		Items: []sampleItem{{Label: "a", Count: 1}},
	})
	require.NoError(t, err)
	assert.Contains(t, string(goOut), `const Greeting = "bookstore"`)
	assert.Contains(t, string(goOut), `// item a (1)`)

	mdOut, err := eng.RenderText("readme.md.j2", sampleView{Name: "bookstore"})
	require.NoError(t, err)
	assert.Equal(t, "# bookstore\n", string(mdOut))
}

func TestStaticTypeCheckerCatchesErrorsInUntakenBranches(t *testing.T) {
	tests := []struct {
		name    string
		tmpl    string
		wantErr string
	}{
		{
			name:    "typo in untaken else branch",
			tmpl:    `{% if Active %}{{ Name }}{% else %}{{ TypoField }}{% endif %}`,
			wantErr: `undefined variable "TypoField"`,
		},
		{
			name:    "typo inside for loop item",
			tmpl:    `{% for item in Items %}{{ item.NonExistent }}{% endfor %}`,
			wantErr: `field or method "NonExistent" not found`,
		},
		{
			name:    "unexported field on root",
			tmpl:    `{{ hidden }}`,
			wantErr: `undefined variable "hidden"`,
		},
		{
			name:    "unexported field on nested struct",
			tmpl:    `{{ Child.hidden }}`,
			wantErr: `field "hidden" on type *render_test.sampleView is unexported`,
		},
		{
			name:    "undefined filter",
			tmpl:    `{{ Name | nope }}`,
			wantErr: `undefined filter "nope"`,
		},
		{
			name:    "for over non-iterable",
			tmpl:    `{% for x in Name %}{{ x }}{% endfor %}`,
			wantErr: `cannot iterate over`,
		},
		{
			name:    "typo on nested pointer struct",
			tmpl:    `{% if Child %}{{ Child.BadField }}{% endif %}`,
			wantErr: `field or method "BadField" not found`,
		},
		{
			name:    "unknown loop attribute",
			tmpl:    `{% for item in Items %}{{ loop.nope }}{% endfor %}`,
			wantErr: `unknown loop attribute "nope"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				"templates/test.j2": &fstest.MapFile{Data: []byte(tc.tmpl)},
			}
			_, err := render.New(fsys, "templates", nil, map[string]any{
				"test.j2": sampleView{},
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestStaticTypeCheckerRejectsUnboundTemplate(t *testing.T) {
	fsys := fstest.MapFS{
		"templates/bound.j2":   &fstest.MapFile{Data: []byte("{{ Name }}")},
		"templates/unbound.j2": &fstest.MapFile{Data: []byte("{{ Whatever }}")},
	}
	_, err := render.New(fsys, "templates", nil, map[string]any{
		"bound.j2": sampleView{},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unbound template "unbound.j2"`)
}

func TestStaticTypeCheckerSupportsRecursiveImportedMacros(t *testing.T) {
	fsys := fstest.MapFS{
		"templates/partials.j2": &fstest.MapFile{
			Data: []byte(`{% macro render_node(n) %}{{ n.Name }}{% if n.Child %} -> {{ render_node(n.Child) }}{% endif %}{% endmacro %}`),
		},
		"templates/tree.j2": &fstest.MapFile{
			Data: []byte(`{% from "partials.j2" import render_node %}{{ render_node(Child) }}`),
		},
	}
	eng, err := render.New(fsys, "templates", nil, map[string]any{
		"partials.j2": nil,
		"tree.j2":     sampleView{},
	})
	require.NoError(t, err)

	out, err := eng.RenderText("tree.j2", sampleView{
		Name: "root",
		Child: &sampleView{
			Name:  "mid",
			Child: &sampleView{Name: "leaf"},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "mid -> leaf", string(out))

	// Typo inside imported macro is caught statically!
	badFS := fstest.MapFS{
		"templates/partials.j2": &fstest.MapFile{
			Data: []byte(`{% macro render_node(n) %}{{ n.MissingField }}{% endmacro %}`),
		},
		"templates/tree.j2": &fstest.MapFile{
			Data: []byte(`{% from "partials.j2" import render_node %}{{ render_node(Child) }}`),
		},
	}
	_, err = render.New(badFS, "templates", nil, map[string]any{
		"partials.j2": nil,
		"tree.j2":     sampleView{},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `field or method "MissingField" not found`)
}
