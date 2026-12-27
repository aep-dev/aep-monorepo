package overlay

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Apply merges an OpenAPI Overlay Document onto a base OpenAPI JSON document
// and returns the resulting merged OpenAPI specification encoded as YAML.
func Apply(baseOpenAPIJSON []byte, doc *Document) ([]byte, error) {
	merged, err := ApplyToMap(baseOpenAPIJSON, doc)
	if err != nil {
		return nil, err
	}
	return marshalYAML(merged)
}

// ApplyToMap merges an OpenAPI Overlay Document onto a base OpenAPI JSON
// document and returns the resulting untyped document map.
func ApplyToMap(baseOpenAPIJSON []byte, doc *Document) (map[string]any, error) {
	if doc == nil {
		return nil, fmt.Errorf("overlay document must not be nil")
	}
	var root map[string]any
	if err := json.Unmarshal(baseOpenAPIJSON, &root); err != nil {
		return nil, fmt.Errorf("parsing base OpenAPI JSON: %w", err)
	}
	if root == nil {
		root = make(map[string]any)
	}

	for i, action := range doc.Actions {
		segments, err := parseJSONPath(action.Target)
		if err != nil {
			return nil, fmt.Errorf("action[%d] invalid target %q: %w", i, action.Target, err)
		}
		if action.Remove {
			if len(segments) == 0 {
				return nil, fmt.Errorf("action[%d]: cannot remove root '$'", i)
			}
			removeAt(root, segments)
			continue
		}
		if len(action.Update) == 0 {
			continue
		}
		normalizedUpdate, err := normalizeGenericMap(action.Update)
		if err != nil {
			return nil, fmt.Errorf("action[%d] normalizing update: %w", i, err)
		}
		if len(segments) == 0 {
			deepMerge(root, normalizedUpdate)
			continue
		}
		targetMap := ensureMapAt(root, segments)
		if targetMap == nil {
			return nil, fmt.Errorf("action[%d]: target %q does not resolve to an object", i, action.Target)
		}
		deepMerge(targetMap, normalizedUpdate)
	}

	return root, nil
}

func normalizeGenericMap(in map[string]any) (map[string]any, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func ensureMapAt(root map[string]any, segments []string) map[string]any {
	cur := root
	for _, seg := range segments {
		next, exists := cur[seg]
		if !exists || next == nil {
			child := make(map[string]any)
			cur[seg] = child
			cur = child
			continue
		}
		child, ok := next.(map[string]any)
		if !ok {
			return nil
		}
		cur = child
	}
	return cur
}

func removeAt(root map[string]any, segments []string) {
	cur := root
	for _, seg := range segments[:len(segments)-1] {
		next, ok := cur[seg].(map[string]any)
		if !ok {
			return
		}
		cur = next
	}
	delete(cur, segments[len(segments)-1])
}

func deepMerge(dst, src map[string]any) {
	for k, v := range src {
		if srcMap, ok := v.(map[string]any); ok {
			if dstMap, ok := dst[k].(map[string]any); ok {
				deepMerge(dstMap, srcMap)
				continue
			}
			dst[k] = cloneAny(srcMap)
			continue
		}
		dst[k] = cloneAny(v)
	}
}

func cloneAny(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = cloneAny(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = cloneAny(val)
		}
		return out
	default:
		return x
	}
}

// parseJSONPath parses root ('$'), dot-separated ('$.a.b'), and bracket-quoted
// ("$['paths']['/publishers/{publisher_id}']['get']") JSONPath targets.
func parseJSONPath(expr string) ([]string, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" || expr[0] != '$' {
		return nil, fmt.Errorf("JSONPath must start with '$'")
	}
	var segments []string
	i := 1
	for i < len(expr) {
		switch expr[i] {
		case '.':
			i++
			start := i
			for i < len(expr) && expr[i] != '.' && expr[i] != '[' {
				i++
			}
			if i == start {
				return nil, fmt.Errorf("empty dot segment at position %d", start)
			}
			segments = append(segments, expr[start:i])
		case '[':
			i++
			if i >= len(expr) {
				return nil, fmt.Errorf("unterminated '[' at position %d", i-1)
			}
			quote := expr[i]
			if quote != '\'' && quote != '"' {
				return nil, fmt.Errorf("expected quoted key inside brackets at position %d", i)
			}
			i++
			var sb strings.Builder
			closed := false
			for i < len(expr) {
				ch := expr[i]
				if ch == '\\' {
					i++
					if i >= len(expr) {
						return nil, fmt.Errorf("unterminated escape sequence")
					}
					sb.WriteByte(expr[i])
					i++
					continue
				}
				if ch == quote {
					i++
					closed = true
					break
				}
				sb.WriteByte(ch)
				i++
			}
			if !closed || i >= len(expr) || expr[i] != ']' {
				return nil, fmt.Errorf("unterminated bracket segment")
			}
			i++ // consume ']'
			segments = append(segments, sb.String())
		default:
			return nil, fmt.Errorf("unexpected character %q at position %d", expr[i], i)
		}
	}
	return segments, nil
}
