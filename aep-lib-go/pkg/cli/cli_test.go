package cli

import (
	"testing"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParentFlagName(t *testing.T) {
	assert.Equal(t, "publisher", ParentFlagName("publisher_id"))
	assert.Equal(t, "publisher", ParentFlagName("{publisher_id}"))
	assert.Equal(t, "region", ParentFlagName("{region}"))
}

func TestMethodGating(t *testing.T) {
	assert.True(t, SupportsMethod("create", false, false))
	assert.True(t, SupportsMethod("list", false, false))
	assert.True(t, SupportsMethod("get", false, true))
	assert.False(t, SupportsMethod("get", false, false))
	assert.False(t, SupportsMethod("update", false, false))
	assert.False(t, SupportsMethod("delete", false, false))
	assert.False(t, SupportsMethod("apply", false, true))
	assert.True(t, SupportsMethod("custom", false, true))
	assert.False(t, SupportsMethod("custom", true, true))
	assert.False(t, SupportsMethod("custom", false, false))

	assert.True(t, CustomMethodSupportsBodyFlags("POST"))
	assert.True(t, CustomMethodSupportsBodyFlags("post"))
	assert.False(t, CustomMethodSupportsBodyFlags("PUT"))
	assert.False(t, CustomMethodSupportsBodyFlags("PATCH"))
	assert.False(t, CustomMethodSupportsBodyFlags("GET"))
}

func TestSchemaFieldFlagKind(t *testing.T) {
	assert.Equal(t, FlagString, SchemaFieldFlagKind(openapi.Schema{Type: "string"}))
	assert.Equal(t, FlagInt, SchemaFieldFlagKind(openapi.Schema{Type: "integer"}))
	assert.Equal(t, FlagFloat, SchemaFieldFlagKind(openapi.Schema{Type: "number"}))
	assert.Equal(t, FlagBool, SchemaFieldFlagKind(openapi.Schema{Type: "boolean"}))
	assert.Equal(t, FlagArray, SchemaFieldFlagKind(openapi.Schema{Type: "array", Items: &openapi.Schema{Type: "string"}}))
	assert.Equal(t, FlagJSON, SchemaFieldFlagKind(openapi.Schema{Type: "array", Items: &openapi.Schema{Type: "object"}}))
	assert.Equal(t, FlagJSON, SchemaFieldFlagKind(openapi.Schema{Type: "array", Items: &openapi.Schema{Type: "array"}}))
	assert.Equal(t, FlagJSON, SchemaFieldFlagKind(openapi.Schema{Type: "object"}))
}

func TestCSVArrayRoundTrip(t *testing.T) {
	_, ok, err := FormatCSVArray(nil)
	require.NoError(t, err)
	assert.False(t, ok)

	encoded, ok, err := FormatCSVArray([]string{"sci-fi", "space, opera", `a"b`})
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, `sci-fi,"space, opera","a""b"`, encoded)

	parsed, err := ParseCSVArray(encoded)
	require.NoError(t, err)
	assert.Equal(t, []string{"sci-fi", "space, opera", `a"b`}, parsed)
}
