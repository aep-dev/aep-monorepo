package overlay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

type pathSegment struct {
	key     string
	index   int
	isIndex bool
}

func keySeg(k string) pathSegment {
	return pathSegment{key: k}
}

func indexSeg(idx int) pathSegment {
	return pathSegment{index: idx, isIndex: true}
}

// Apply merges an OpenAPI Overlay Document onto a base OpenAPI JSON document
// and returns the resulting merged OpenAPI specification encoded as YAML.
//
// Supported JSONPath subset: Apply and ApplyToMap evaluate deterministic path
// navigation starting at the document root ('$'), consisting of any combination
// of RFC 9535 bracket-quoted member selectors (e.g.
// "$['paths']['/publishers/{publisher_id}']['get']"), non-negative integer
// array index selectors (e.g. "$['components']['schemas']['book']['allOf'][0]"),
// and dot member-name shorthands (e.g. "$.info.title"). Wildcards, slices,
// negative indices, recursive descent, and filter expressions are not
// supported. Per OpenAPI Overlay 1.0.0, a valid JSONPath target that matches no
// existing node is treated as a no-op.
func Apply(baseOpenAPIJSON []byte, doc *Document) ([]byte, error) {
	merged, err := ApplyToMap(baseOpenAPIJSON, doc)
	if err != nil {
		return nil, err
	}
	return marshalYAML(merged)
}

// ApplyToMap merges an OpenAPI Overlay Document onto a base OpenAPI JSON
// document and returns the resulting untyped document map.
//
// See Apply for the supported JSONPath subset. Unmatched targets are treated as
// no-ops in accordance with OpenAPI Overlay 1.0.0, and integer precision is
// preserved via int64 decoding.
func ApplyToMap(baseOpenAPIJSON []byte, doc *Document) (map[string]any, error) {
	if doc == nil {
		return nil, fmt.Errorf("overlay document must not be nil")
	}
	root, err := decodeJSONMap(baseOpenAPIJSON)
	if err != nil {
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
		targetMap, found, err := lookupMapAt(root, segments)
		if err != nil {
			return nil, fmt.Errorf("action[%d]: target %q: %w", i, action.Target, err)
		}
		if !found {
			// Per OpenAPI Overlay 1.0.0, an unmatched JSONPath target is a no-op.
			continue
		}
		deepMerge(targetMap, normalizedUpdate)
	}

	return root, nil
}

// decodeJSONMap decodes JSON bytes into a map[string]any while preserving exact
// int64 values (avoiding float64 scientific notation such as 1e+06 in YAML and
// precision loss for integers > 2^53).
func decodeJSONMap(data []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	converted := normalizeJSONNumbers(raw)
	if converted == nil {
		return nil, nil
	}
	m, ok := converted.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected JSON object at root")
	}
	return m, nil
}

func normalizeJSONNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		s := x.String()
		if !strings.ContainsAny(s, ".eE") {
			if iv, err := x.Int64(); err == nil {
				return iv
			}
		}
		if fv, err := x.Float64(); err == nil {
			return fv
		}
		return s
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeJSONNumbers(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeJSONNumbers(val)
		}
		return out
	default:
		return v
	}
}

func normalizeGenericMap(in map[string]any) (map[string]any, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	return decodeJSONMap(b)
}

// lookupMapAt traverses object keys and array indices from root without
// allocating missing nodes. Returns (nil, false, nil) when any segment is
// absent, nil, or out of bounds, and returns an error if the matched node (or
// an intermediate node) has an incompatible type.
func lookupMapAt(root map[string]any, segments []pathSegment) (map[string]any, bool, error) {
	var cur any = root
	for _, seg := range segments {
		if seg.isIndex {
			arr, ok := cur.([]any)
			if !ok {
				return nil, false, fmt.Errorf("array index [%d] applied to non-array", seg.index)
			}
			if seg.index < 0 || seg.index >= len(arr) {
				return nil, false, nil
			}
			next := arr[seg.index]
			if next == nil {
				return nil, false, nil
			}
			cur = next
			continue
		}
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false, fmt.Errorf("member %q applied to non-object", seg.key)
		}
		next, exists := m[seg.key]
		if !exists || next == nil {
			return nil, false, nil
		}
		cur = next
	}
	target, ok := cur.(map[string]any)
	if !ok {
		return nil, false, fmt.Errorf("target does not resolve to an object")
	}
	return target, true, nil
}

func removeAt(root map[string]any, segments []pathSegment) {
	var cur any = root
	for _, seg := range segments[:len(segments)-1] {
		if seg.isIndex {
			arr, ok := cur.([]any)
			if !ok || seg.index < 0 || seg.index >= len(arr) {
				return
			}
			cur = arr[seg.index]
		} else {
			m, ok := cur.(map[string]any)
			if !ok {
				return
			}
			cur = m[seg.key]
		}
		if cur == nil {
			return
		}
	}
	last := segments[len(segments)-1]
	if last.isIndex {
		// Removing an array element requires mutating the parent slot; our
		// overlay generator only emits remove actions on object properties.
		return
	}
	if m, ok := cur.(map[string]any); ok {
		delete(m, last.key)
	}
}

// deepMerge merges src into dst following OpenAPI Overlay 1.0.0 update
// semantics: nested objects merge recursively, arrays concatenate onto existing
// arrays (callers emit a preceding `remove: true` action when replacing an
// existing array), and scalar values overwrite.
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
		if srcSlice, ok := v.([]any); ok {
			if dstSlice, ok := dst[k].([]any); ok {
				combined := make([]any, 0, len(dstSlice)+len(srcSlice))
				for _, item := range dstSlice {
					combined = append(combined, cloneAny(item))
				}
				for _, item := range srcSlice {
					combined = append(combined, cloneAny(item))
				}
				dst[k] = combined
				continue
			}
			dst[k] = cloneAny(srcSlice)
			continue
		}
		dst[k] = cloneAny(v)
	}
}

func cloneMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	return cloneAny(in).(map[string]any)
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

// parseJSONPath parses root ('$'), RFC 9535 dot member-name shorthands
// ('$.info.title'), RFC 9535 bracket-quoted member selectors
// ("$['paths']['/publishers/{publisher_id}']['get']"), and non-negative
// integer array index selectors ("$['components']['schemas']['book']['allOf'][0]").
func parseJSONPath(expr string) ([]pathSegment, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" || expr[0] != '$' {
		return nil, fmt.Errorf("JSONPath must start with '$'")
	}
	var segments []pathSegment
	i := 1
	for i < len(expr) {
		switch expr[i] {
		case '.':
			i++
			seg, next, err := parseDotMemberName(expr, i)
			if err != nil {
				return nil, err
			}
			segments = append(segments, keySeg(seg))
			i = next
		case '[':
			i++
			if i >= len(expr) {
				return nil, fmt.Errorf("unterminated '[' at position %d", i-1)
			}
			ch := expr[i]
			switch {
			case ch == '\'' || ch == '"':
				seg, next, err := parseQuotedKey(expr, i, ch)
				if err != nil {
					return nil, err
				}
				if next >= len(expr) || expr[next] != ']' {
					return nil, fmt.Errorf("unterminated bracket segment at position %d", next)
				}
				i = next + 1 // consume ']'
				segments = append(segments, keySeg(seg))
			case ch >= '0' && ch <= '9':
				idx, next, err := parseArrayIndex(expr, i)
				if err != nil {
					return nil, err
				}
				if next >= len(expr) || expr[next] != ']' {
					return nil, fmt.Errorf("unterminated array index segment at position %d", next)
				}
				i = next + 1 // consume ']'
				segments = append(segments, indexSeg(idx))
			default:
				return nil, fmt.Errorf("expected quoted key or non-negative integer index inside brackets at position %d", i)
			}
		default:
			return nil, fmt.Errorf("unexpected character %q at position %d", expr[i], i)
		}
	}
	return segments, nil
}

// parseArrayIndex parses an RFC 9535 non-negative integer index (no leading
// zeros except "0" itself).
func parseArrayIndex(expr string, start int) (int, int, error) {
	i := start
	for i < len(expr) && expr[i] >= '0' && expr[i] <= '9' {
		i++
	}
	raw := expr[start:i]
	if len(raw) > 1 && raw[0] == '0' {
		return 0, i, fmt.Errorf("invalid array index %q with leading zero at position %d", raw, start)
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return 0, i, fmt.Errorf("invalid array index %q at position %d", raw, start)
	}
	return v, i, nil
}

// parseDotMemberName parses an RFC 9535 member-name-shorthand:
// name-first = ALPHA / "_" / %x80-D7FF / %xE000-10FFFF
// name-char  = name-first / DIGIT
func parseDotMemberName(expr string, start int) (string, int, error) {
	if start >= len(expr) {
		return "", start, fmt.Errorf("empty dot segment at position %d", start)
	}
	r, size := utf8.DecodeRuneInString(expr[start:])
	if !isRFC9535NameFirst(r) {
		return "", start, fmt.Errorf("invalid dot member name starting with %q at position %d", r, start)
	}
	i := start + size
	for i < len(expr) {
		if expr[i] == '.' || expr[i] == '[' {
			break
		}
		r, size = utf8.DecodeRuneInString(expr[i:])
		if !isRFC9535NameChar(r) {
			return "", i, fmt.Errorf("invalid character %q in dot member name at position %d", r, i)
		}
		i += size
	}
	return expr[start:i], i, nil
}

func isRFC9535NameFirst(r rune) bool {
	if r == utf8.RuneError {
		return false
	}
	return (r >= 'A' && r <= 'Z') ||
		(r >= 'a' && r <= 'z') ||
		r == '_' ||
		(r >= 0x80 && r <= 0xD7FF) ||
		(r >= 0xE000 && r <= 0x10FFFF)
}

func isRFC9535NameChar(r rune) bool {
	return isRFC9535NameFirst(r) || (r >= '0' && r <= '9')
}

// parseQuotedKey parses an RFC 9535 string-literal starting at the opening quote
// and returns the unescaped key and the index immediately after the closing quote.
func parseQuotedKey(expr string, start int, quote byte) (string, int, error) {
	i := start + 1
	var sb strings.Builder
	for i < len(expr) {
		ch := expr[i]
		if ch == quote {
			return sb.String(), i + 1, nil
		}
		if ch < 0x20 {
			return "", i, fmt.Errorf("unescaped control character 0x%02x in quoted key at position %d", ch, i)
		}
		if ch == '\\' {
			i++
			if i >= len(expr) {
				return "", i, fmt.Errorf("unterminated escape sequence")
			}
			esc := expr[i]
			switch esc {
			case 'b':
				sb.WriteByte('\b')
				i++
			case 'f':
				sb.WriteByte('\f')
				i++
			case 'n':
				sb.WriteByte('\n')
				i++
			case 'r':
				sb.WriteByte('\r')
				i++
			case 't':
				sb.WriteByte('\t')
				i++
			case '\\':
				sb.WriteByte('\\')
				i++
			case '/':
				sb.WriteByte('/')
				i++
			case '\'':
				if quote != '\'' {
					return "", i, fmt.Errorf("invalid escape \\' inside double-quoted string at position %d", i)
				}
				sb.WriteByte('\'')
				i++
			case '"':
				if quote != '"' {
					return "", i, fmt.Errorf("invalid escape \\\" inside single-quoted string at position %d", i)
				}
				sb.WriteByte('"')
				i++
			case 'u':
				if i+5 > len(expr) {
					return "", i, fmt.Errorf("incomplete \\u escape at position %d", i)
				}
				u1, err := parseHex4(expr[i+1 : i+5])
				if err != nil {
					return "", i, fmt.Errorf("invalid \\u escape at position %d: %w", i, err)
				}
				i += 5
				r := rune(u1)
				if utf16.IsSurrogate(r) {
					if !unicode.Is(unicode.Cs, r) || i+6 > len(expr) || expr[i] != '\\' || expr[i+1] != 'u' {
						return "", i, fmt.Errorf("unpaired UTF-16 surrogate \\u%04x", u1)
					}
					u2, err := parseHex4(expr[i+2 : i+6])
					if err != nil {
						return "", i, fmt.Errorf("invalid low surrogate \\u escape at position %d: %w", i, err)
					}
					decoded := utf16.DecodeRune(r, rune(u2))
					if decoded == unicode.ReplacementChar {
						return "", i, fmt.Errorf("invalid UTF-16 surrogate pair \\u%04x\\u%04x", u1, u2)
					}
					sb.WriteRune(decoded)
					i += 6
				} else {
					sb.WriteRune(r)
				}
			default:
				return "", i, fmt.Errorf("unsupported escape sequence \\%c at position %d", esc, i)
			}
			continue
		}
		r, size := utf8.DecodeRuneInString(expr[i:])
		if r == utf8.RuneError && size == 1 {
			return "", i, fmt.Errorf("invalid UTF-8 byte at position %d", i)
		}
		sb.WriteRune(r)
		i += size
	}
	return "", i, fmt.Errorf("unterminated quoted key starting at position %d", start)
}

func parseHex4(s string) (uint16, error) {
	v, err := strconv.ParseUint(s, 16, 16)
	if err != nil {
		return 0, err
	}
	return uint16(v), nil
}
