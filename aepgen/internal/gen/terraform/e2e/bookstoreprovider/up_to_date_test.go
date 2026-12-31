package bookstoreprovider_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aep-dev/aep-monorepo/aepbase/pkg/aepbasetest"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen/terraform"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/loader"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const bookstoreFixtureModule = "github.com/aep-dev/aep-monorepo/aepgen/internal/gen/terraform/e2e/bookstoreprovider"

// TestBookstoreProviderUpToDate boots an in-memory aepbase bookstore server,
// fetches its live OpenAPI spec, regenerates the embedded Terraform provider
// package, and verifies every file matches the checked-in fixture byte-for-byte.
// Set UPDATE_GOLDEN=1 to regenerate the fixture after generator changes.
func TestBookstoreProviderUpToDate(t *testing.T) {
	srv := aepbasetest.NewServer(t, aepbasetest.Bookstore()...)

	loaded, err := loader.Load(srv.OpenAPIURL(), loader.Options{
		HTTPClient: srv.Client(),
		ServerURL:  "http://localhost:8081",
	})
	require.NoError(t, err)

	spec, err := model.Lower(loaded.API, loaded.OpenAPI)
	require.NoError(t, err)

	files, err := terraform.GeneratePackage(spec, terraform.PackageOptions{
		ModulePath:       bookstoreFixtureModule,
		ProviderName:     "bookstore",
		RegistryAddress:  "registry.terraform.io/aep-dev/bookstore",
		EmitMain:         false,
		EmitPackaging:    false,
		EmitDocs:         false,
		EmitProviderTest: false,
	})
	require.NoError(t, err)

	if os.Getenv("UPDATE_GOLDEN") == "1" {
		for _, f := range files {
			diskPath := filepath.FromSlash(f.Path)
			require.NoError(t, os.MkdirAll(filepath.Dir(diskPath), 0o755))
			require.NoError(t, os.WriteFile(diskPath, f.Content, 0o644))
		}
		return
	}

	for _, f := range files {
		diskPath := filepath.FromSlash(f.Path)
		got, err := os.ReadFile(diskPath)
		require.NoError(t, err, "missing generated fixture file %s (run with UPDATE_GOLDEN=1 to regenerate)", diskPath)
		assert.Equal(t, string(f.Content), string(got), "generated fixture %s is out of date (run with UPDATE_GOLDEN=1 to regenerate)", diskPath)
	}
}
