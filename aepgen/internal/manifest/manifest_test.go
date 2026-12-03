package manifest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestManifestWriteAndRegeneration(t *testing.T) {
	dir := t.TempDir()

	// Create a user-authored custom file before generation.
	userFile := filepath.Join(dir, "custom_helpers.go")
	require.NoError(t, os.WriteFile(userFile, []byte("package sdk\n// user code\n"), 0o644))

	// First generation creates managed files and manifest.
	res, err := Write(dir, []File{
		{Path: "client.go", Content: []byte("package sdk\n// v1\n")},
		{Path: "internal/runtime/http.go", Content: []byte("package runtime\n")},
		{Path: "old_resource.go", Content: []byte("package sdk\n// old\n")},
	}, WriteOptions{Target: "go"})
	require.NoError(t, err)
	assert.Equal(t, []string{"client.go", "internal/runtime/http.go", "old_resource.go"}, res.Created)
	assert.Empty(t, res.Updated)
	assert.Empty(t, res.Deleted)

	// Re-running with identical content is a no-op.
	res2, err := Write(dir, []File{
		{Path: "client.go", Content: []byte("package sdk\n// v1\n")},
		{Path: "internal/runtime/http.go", Content: []byte("package runtime\n")},
		{Path: "old_resource.go", Content: []byte("package sdk\n// old\n")},
	}, WriteOptions{Target: "go"})
	require.NoError(t, err)
	assert.Empty(t, res2.Created)
	assert.Empty(t, res2.Updated)
	assert.Len(t, res2.Unchanged, 3)

	// Regeneration updates modified generated files, deletes stale ones, and keeps user file.
	res3, err := Write(dir, []File{
		{Path: "client.go", Content: []byte("package sdk\n// v2\n")},
		{Path: "new_resource.go", Content: []byte("package sdk\n// new\n")},
	}, WriteOptions{Target: "go"})
	require.NoError(t, err)
	assert.Equal(t, []string{"new_resource.go"}, res3.Created)
	assert.Equal(t, []string{"client.go"}, res3.Updated)
	assert.Equal(t, []string{"internal/runtime/http.go", "old_resource.go"}, res3.Deleted)

	_, err = os.Stat(filepath.Join(dir, "old_resource.go"))
	assert.True(t, errors.Is(err, os.ErrNotExist), "stale generated file should be deleted")
	_, err = os.Stat(filepath.Join(dir, "internal"))
	assert.True(t, errors.Is(err, os.ErrNotExist), "empty parent dirs should be pruned")

	userBytes, err := os.ReadFile(userFile)
	require.NoError(t, err)
	assert.Equal(t, "package sdk\n// user code\n", string(userBytes))
}

func TestManifestProtectsHandEditedFiles(t *testing.T) {
	dir := t.TempDir()

	_, err := Write(dir, []File{
		{Path: "client.go", Content: []byte("package sdk\n// generated\n")},
	}, WriteOptions{Target: "go"})
	require.NoError(t, err)

	// User edits a generated file directly.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "client.go"), []byte("package sdk\n// hand-edited\n"), 0o644))

	// Without --force, Write refuses and reports the modified path.
	_, err = Write(dir, []File{
		{Path: "client.go", Content: []byte("package sdk\n// regenerated\n")},
	}, WriteOptions{Target: "go"})
	var modErr *ModifiedFilesError
	require.ErrorAs(t, err, &modErr)
	assert.Equal(t, []string{"client.go"}, modErr.Paths)

	// With --force, Write overwrites cleanly.
	res, err := Write(dir, []File{
		{Path: "client.go", Content: []byte("package sdk\n// regenerated\n")},
	}, WriteOptions{Target: "go", Force: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"client.go"}, res.Updated)
}

func TestManifestDryRunAndValidation(t *testing.T) {
	dir := t.TempDir()

	res, err := Write(dir, []File{
		{Path: "client.go", Content: []byte("package sdk\n")},
	}, WriteOptions{Target: "go", DryRun: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"client.go"}, res.Created)
	_, err = os.Stat(filepath.Join(dir, "client.go"))
	assert.True(t, errors.Is(err, os.ErrNotExist))

	_, err = Write(dir, []File{{Path: "../escape.go", Content: []byte("x")}}, WriteOptions{Target: "go"})
	require.Error(t, err)

	_, err = Write(dir, []File{{Path: FileName, Content: []byte("{}")}}, WriteOptions{Target: "go"})
	require.Error(t, err)
}

func TestManifestProtectsUntrackedCollidingFiles(t *testing.T) {
	dir := t.TempDir()

	// Pre-existing user file collides with a generated path on first run (no manifest yet).
	userContent := []byte("package sdk\n// hand-written before aepgen\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "client.go"), userContent, 0o644))

	_, err := Write(dir, []File{
		{Path: "client.go", Content: []byte("package sdk\n// generated\n")},
		{Path: "other.go", Content: []byte("package sdk\n// should not be written on conflict\n")},
	}, WriteOptions{Target: "go"})
	var modErr *ModifiedFilesError
	require.ErrorAs(t, err, &modErr)
	assert.Equal(t, []string{"client.go"}, modErr.Paths)

	// Verify atomic pre-flight: neither client.go was overwritten nor other.go was created.
	got, err := os.ReadFile(filepath.Join(dir, "client.go"))
	require.NoError(t, err)
	assert.Equal(t, string(userContent), string(got))
	_, err = os.Stat(filepath.Join(dir, "other.go"))
	assert.True(t, errors.Is(err, os.ErrNotExist))

	// With Force: true, the overwrite proceeds cleanly.
	res, err := Write(dir, []File{
		{Path: "client.go", Content: []byte("package sdk\n// generated\n")},
	}, WriteOptions{Target: "go", Force: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"client.go"}, res.Updated)

	// On subsequent regeneration, a newly added user file colliding with a new resource is also protected.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "book.go"), []byte("package sdk\n// user book\n"), 0o644))
	_, err = Write(dir, []File{
		{Path: "client.go", Content: []byte("package sdk\n// generated\n")},
		{Path: "book.go", Content: []byte("package sdk\n// generated book\n")},
	}, WriteOptions{Target: "go"})
	require.ErrorAs(t, err, &modErr)
	assert.Equal(t, []string{"book.go"}, modErr.Paths)
}
