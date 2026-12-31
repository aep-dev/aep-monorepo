// Package diagnostics defines a shared structured diagnostic type for reporting
// warnings and errors across AEP tooling (OpenAPI parsing, lowering, example
// extraction, overlays, and code generators).
package diagnostics

import "fmt"

// Severity classifies the importance of a Diagnostic.
type Severity string

const (
	SeverityInfo    Severity = "info"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// Diagnostic represents a structured non-fatal warning or validation error
// associated with an optional resource and field/URI path.
type Diagnostic struct {
	Severity Severity `json:"severity"`
	Resource string   `json:"resource,omitempty"`
	Path     string   `json:"path,omitempty"`
	Message  string   `json:"message"`
}

// String formats the diagnostic in a concise, human-readable form suitable for CLI output.
func (d Diagnostic) String() string {
	scope := d.Resource
	if d.Path != "" {
		if scope != "" {
			scope += " " + d.Path
		} else {
			scope = d.Path
		}
	}
	if scope != "" {
		return fmt.Sprintf("%s [%s]: %s", d.Severity, scope, d.Message)
	}
	return fmt.Sprintf("%s: %s", d.Severity, d.Message)
}

// HasErrors reports whether any diagnostic in diags has SeverityError.
func HasErrors(diags []Diagnostic) bool {
	for _, d := range diags {
		if d.Severity == SeverityError {
			return true
		}
	}
	return false
}

// Deduplicate returns a new slice preserving first-seen order with exact
// duplicate (Severity, Resource, Path, Message) entries removed.
func Deduplicate(diags []Diagnostic) []Diagnostic {
	if len(diags) == 0 {
		return nil
	}
	seen := make(map[Diagnostic]struct{}, len(diags))
	out := make([]Diagnostic, 0, len(diags))
	for _, d := range diags {
		if _, exists := seen[d]; exists {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	return out
}

// Collector accumulates unique Diagnostics in deterministic insertion order.
type Collector struct {
	items []Diagnostic
	seen  map[Diagnostic]struct{}
}

// Add records a diagnostic if an identical entry has not already been recorded.
func (c *Collector) Add(sev Severity, resource, path, message string) {
	d := Diagnostic{
		Severity: sev,
		Resource: resource,
		Path:     path,
		Message:  message,
	}
	if c.seen == nil {
		c.seen = make(map[Diagnostic]struct{})
	}
	if _, exists := c.seen[d]; exists {
		return
	}
	c.seen[d] = struct{}{}
	c.items = append(c.items, d)
}

// Diagnostics returns a copy of the collected diagnostics slice.
func (c *Collector) Diagnostics() []Diagnostic {
	if len(c.items) == 0 {
		return nil
	}
	out := make([]Diagnostic, len(c.items))
	copy(out, c.items)
	return out
}
