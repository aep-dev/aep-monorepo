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
		"hello.go.tmpl": &fstest.MapFile{
			Data: []byte(`package demo

// {{ .Name }}
const Greeting = {{ quote .Name }}
{{- range .Items }}
// item {{ .Label }} ({{ .Count }})
{{- end }}
`),
		},
		"readme.md.tmpl": &fstest.MapFile{
			Data: []byte("# {{ .UpperName }}\n"),
		},
	}

	eng, err := render.New(fsys, []string{"*.tmpl"}, nil, map[string]any{
		"hello.go.tmpl":  sampleView{},
		"readme.md.tmpl": sampleView{},
	})
	require.NoError(t, err)

	goOut, err := eng.RenderGo("hello.go.tmpl", sampleView{
		Name:  "bookstore",
		Items: []sampleItem{{Label: "a", Count: 1}},
	})
	require.NoError(t, err)
	assert.Contains(t, string(goOut), `const Greeting = "bookstore"`)

	mdOut, err := eng.RenderText("readme.md.tmpl", sampleView{Name: "bookstore"})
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
			tmpl:    `{{ if .Active }}{{ .Name }}{{ else }}{{ .TypoField }}{{ end }}`,
			wantErr: `field or method "TypoField" not found`,
		},
		{
			name:    "typo inside range item",
			tmpl:    `{{ range .Items }}{{ .NonExistent }}{{ end }}`,
			wantErr: `field or method "NonExistent" not found`,
		},
		{
			name:    "unexported field",
			tmpl:    `{{ .hidden }}`,
			wantErr: `field "hidden" on type render_test.sampleView is unexported`,
		},
		{
			name:    "undefined function",
			tmpl:    `{{ nope .Name }}`,
			wantErr: `function "nope" not defined`,
		},
		{
			name:    "wrong function arg count",
			tmpl:    `{{ quote .Name .Name }}`,
			wantErr: `function "quote" expects 1 args, got 2`,
		},
		{
			name:    "range over non-iterable",
			tmpl:    `{{ range .Name }}{{ . }}{{ end }}`,
			wantErr: `cannot range over`,
		},
		{
			name:    "undefined nested template",
			tmpl:    `{{ template "missing" . }}`,
			wantErr: `template "missing" is not defined`,
		},
		{
			name:    "typo in recursive pointer child",
			tmpl:    `{{ with .Child }}{{ .BadField }}{{ end }}`,
			wantErr: `field or method "BadField" not found`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				"test.tmpl": &fstest.MapFile{Data: []byte(tc.tmpl)},
			}
			_, err := render.New(fsys, []string{"*.tmpl"}, nil, map[string]any{
				"test.tmpl": sampleView{},
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestStaticTypeCheckerRejectsUnboundTemplate(t *testing.T) {
	fsys := fstest.MapFS{
		"bound.tmpl":   &fstest.MapFile{Data: []byte("{{ .Name }}")},
		"unbound.tmpl": &fstest.MapFile{Data: []byte("{{ .Whatever }}")},
	}
	_, err := render.New(fsys, []string{"*.tmpl"}, nil, map[string]any{
		"bound.tmpl": sampleView{},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unbound template "unbound.tmpl"`)
}

func TestStaticTypeCheckerSupportsRecursiveTemplates(t *testing.T) {
	fsys := fstest.MapFS{
		"tree.tmpl": &fstest.MapFile{
			Data: []byte(`{{ define "node" }}{{ .Name }}{{ with .Child }} -> {{ template "node" . }}{{ end }}{{ end }}{{ template "node" . }}`),
		},
	}
	eng, err := render.New(fsys, []string{"*.tmpl"}, nil, map[string]any{
		"tree.tmpl": sampleView{},
	})
	require.NoError(t, err)

	out, err := eng.RenderText("tree.tmpl", sampleView{
		Name:  "root",
		Child: &sampleView{Name: "leaf"},
	})
	require.NoError(t, err)
	assert.Equal(t, "root -> leaf", string(out))
}
