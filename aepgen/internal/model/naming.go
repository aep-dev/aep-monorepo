package model

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	matchFirstCap = regexp.MustCompile("(.)([A-Z][a-z]+)")
	matchAllCap   = regexp.MustCompile("([a-z0-9])([A-Z])")
	nonIdentRe    = regexp.MustCompile(`[^a-zA-Z0-9_]+`)
)

// commonAcronyms preserves idiomatic Go casing for standard initialisms.
var commonAcronyms = map[string]string{
	"id":   "ID",
	"ids":  "IDs",
	"url":  "URL",
	"urls": "URLs",
	"uri":  "URI",
	"http": "HTTP",
	"api":  "API",
	"json": "JSON",
	"etag": "ETag",
	"isbn": "ISBN",
	"uuid": "UUID",
	"ip":   "IP",
	"dns":  "DNS",
	"tls":  "TLS",
	"ssl":  "SSL",
	"ssh":  "SSH",
	"cpu":  "CPU",
	"ram":  "RAM",
	"sql":  "SQL",
	"html": "HTML",
	"xml":  "XML",
	"utf8": "UTF8",
}

// ToSnakeCase converts an arbitrary identifier (camelCase, PascalCase,
// kebab-case, or containing '@') to snake_case, matching terraform-provider-aep.
func ToSnakeCase(s string) string {
	s = strings.ReplaceAll(s, "@", "")
	s = strings.ReplaceAll(s, "-", "_")
	snake := matchFirstCap.ReplaceAllString(s, "${1}_${2}")
	snake = matchAllCap.ReplaceAllString(snake, "${1}_${2}")
	snake = nonIdentRe.ReplaceAllString(snake, "_")
	snake = strings.Trim(snake, "_")
	for strings.Contains(snake, "__") {
		snake = strings.ReplaceAll(snake, "__", "_")
	}
	return strings.ToLower(snake)
}

// ToPascalCase converts snake_case, kebab-case, or camelCase into an idiomatic
// Go exported PascalCase identifier with acronym awareness.
func ToPascalCase(s string) string {
	snake := ToSnakeCase(s)
	if snake == "" {
		return ""
	}
	parts := strings.Split(snake, "_")
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		if acr, ok := commonAcronyms[p]; ok {
			b.WriteString(acr)
			continue
		}
		runes := []rune(p)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	out := b.String()
	if out != "" && unicode.IsDigit(rune(out[0])) {
		out = "X" + out
	}
	return out
}

// ToCamelCase converts an identifier to lowerCamelCase.
func ToCamelCase(s string) string {
	snake := ToSnakeCase(s)
	if snake == "" {
		return ""
	}
	parts := strings.Split(snake, "_")
	var b strings.Builder
	for i, p := range parts {
		if p == "" {
			continue
		}
		if i == 0 {
			b.WriteString(p)
			continue
		}
		if acr, ok := commonAcronyms[p]; ok {
			b.WriteString(acr)
			continue
		}
		runes := []rune(p)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	out := b.String()
	if out != "" && unicode.IsDigit(rune(out[0])) {
		out = "x" + out
	}
	return out
}

// ToKebabCase converts an identifier to kebab-case.
func ToKebabCase(s string) string {
	return strings.ReplaceAll(ToSnakeCase(s), "_", "-")
}

// GoSafeIdent ensures a Go identifier does not collide with a Go keyword.
func GoSafeIdent(name string) string {
	switch name {
	case "break", "default", "func", "interface", "select",
		"case", "defer", "go", "map", "struct",
		"chan", "else", "goto", "package", "switch",
		"const", "fallthrough", "if", "range", "type",
		"continue", "for", "import", "return", "var":
		return name + "_"
	default:
		return name
	}
}
