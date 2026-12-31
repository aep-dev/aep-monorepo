package diagnostics

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiagnosticStringAndHelpers(t *testing.T) {
	d1 := Diagnostic{Severity: SeverityWarning, Resource: "book", Path: "price_cents", Message: "out of range"}
	assert.Equal(t, "warning [book price_cents]: out of range", d1.String())

	d2 := Diagnostic{Severity: SeverityError, Resource: "publisher", Message: "invalid path"}
	assert.Equal(t, "error [publisher]: invalid path", d2.String())

	d3 := Diagnostic{Severity: SeverityInfo, Message: "general note"}
	assert.Equal(t, "info: general note", d3.String())

	assert.False(t, HasErrors([]Diagnostic{d1, d3}))
	assert.True(t, HasErrors([]Diagnostic{d1, d2}))

	deduped := Deduplicate([]Diagnostic{d1, d2, d1, d3, d2})
	require.Equal(t, []Diagnostic{d1, d2, d3}, deduped)
}

func TestCollectorDeduplicatesInOrder(t *testing.T) {
	var c Collector
	c.Add(SeverityWarning, "book", "count", "bad int")
	c.Add(SeverityError, "book", "path", "bad path")
	c.Add(SeverityWarning, "book", "count", "bad int")

	got := c.Diagnostics()
	require.Len(t, got, 2)
	assert.Equal(t, "count", got[0].Path)
	assert.Equal(t, "path", got[1].Path)
}
