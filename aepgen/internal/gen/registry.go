// Package gen defines the common interface and registry for aepgen target
// generators (Go, Terraform, etc.).
package gen

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/examples"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/manifest"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

// Options carries target-specific generation settings provided via CLI flags
// or an aepgen.yaml config file.
type Options struct {
	// Module is the Go module path (for Go SDK and Terraform provider targets).
	Module string
	// Package is the package name (Go package name, or package identifier).
	Package string
	// Provider is the Terraform provider short name (e.g. "bookstore").
	Provider string
	// RegistryAddress is the Terraform Registry address (e.g. "registry.terraform.io/aep-dev/bookstore").
	RegistryAddress string
	// GoSDKModule optionally points the Terraform generator at an external
	// pre-generated Go SDK module instead of embedding internal/sdk/.
	GoSDKModule string
	// Version is the initial package/provider version string (default "0.1.0").
	Version string
	// Examples optionally supplies human-authored, typed operation examples
	// extracted from the source OpenAPI spec for generated library documentation.
	Examples *examples.Catalog
}

// Generator emits files for a single target language/platform from a lowered *model.Spec.
type Generator interface {
	Name() string
	Generate(spec *model.Spec, opts Options) ([]manifest.File, error)
}

var (
	mu         sync.RWMutex
	generators = map[string]Generator{}
)

// Register adds a target generator to the global registry.
func Register(g Generator) {
	mu.Lock()
	defer mu.Unlock()
	generators[strings.ToLower(g.Name())] = g
}

// Get looks up a target generator by name (case-insensitive).
func Get(name string) (Generator, error) {
	mu.RLock()
	defer mu.RUnlock()
	key := strings.ToLower(strings.TrimSpace(name))
	g, ok := generators[key]
	if !ok {
		avail := ListLocked()
		if len(avail) == 0 {
			return nil, fmt.Errorf("unknown target %q (no generators registered)", name)
		}
		return nil, fmt.Errorf("unknown target %q (available: %s)", name, strings.Join(avail, ", "))
	}
	return g, nil
}

// GetSnippetRenderer looks up a registered target generator by name and returns
// it as an examples.SnippetRenderer if it implements snippet rendering.
func GetSnippetRenderer(name string) (examples.SnippetRenderer, bool) {
	g, err := Get(name)
	if err != nil {
		return nil, false
	}
	sr, ok := g.(examples.SnippetRenderer)
	return sr, ok
}

// List returns the sorted list of registered target names.
func List() []string {
	mu.RLock()
	defer mu.RUnlock()
	return ListLocked()
}

func ListLocked() []string {
	names := make([]string, 0, len(generators))
	for k := range generators {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}
