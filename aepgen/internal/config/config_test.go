package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfigResolvesRelativePaths(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "aepgen.yaml")
	content := `
spec: ./specs/bookstore.yaml
server_url: http://localhost:8081
targets:
  - lang: go
    out: ./gen/sdk-go
    module: github.com/acme/bookstore-go
  - lang: terraform
    out: ./gen/terraform-provider-bookstore
    provider: bookstore
    module: github.com/acme/terraform-provider-bookstore
`
	require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o644))

	cfg, err := Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "specs/bookstore.yaml"), cfg.Spec)
	assert.Equal(t, "http://localhost:8081", cfg.ServerURL)
	require.Len(t, cfg.Targets, 2)
	assert.Equal(t, filepath.Join(dir, "gen/sdk-go"), cfg.Targets[0].Out)
	assert.Equal(t, "github.com/acme/bookstore-go", cfg.Targets[0].ToGenOptions().Module)
	assert.Equal(t, "bookstore", cfg.Targets[1].ToGenOptions().Provider)
}
