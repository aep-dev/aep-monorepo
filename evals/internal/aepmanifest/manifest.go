package aepmanifest

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/constants"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
)

// RenderCompactYAML serializes an aep-lib-go API model into a semantically
// lossless, self-documenting AEP compact YAML manifest.
//
// Pass doc (optional) to resolve $ref schemas and emit top-level auth schemes
// from the source OpenAPI document.
func RenderCompactYAML(a *api.API) string {
	return RenderCompactYAMLWithOpenAPI(a, nil)
}

// RenderCompactYAMLWithOpenAPI serializes an AEP API model plus OpenAPI-level
// metadata (security schemes, $ref targets) into a lossless compact YAML manifest.
func RenderCompactYAMLWithOpenAPI(a *api.API, doc *openapi.OpenAPI) string {
	var b strings.Builder
	b.WriteString("# AEP Compact Manifest (https://aep.dev)\n")
	b.WriteString("# REST conventions (collection = pattern without /{id}):\n")
	b.WriteString("#   get:    GET /{pattern}\n")
	b.WriteString("#   list:   GET /{collection}?max_page_size&page_token[&filter][&order_by][&skip] -> {results:[], next_page_token}\n")
	b.WriteString("#   create: POST /{collection} (?id=<id> if user_id, ?request_id=<uuid> if request_id) -> 201 resource (or Operation if lro)\n")
	b.WriteString("#   update: PATCH /{pattern} (application/merge-patch+json; If-Match if if_match) -> 200 resource (or Operation if lro)\n")
	b.WriteString("#   apply:  PUT /{pattern} (If-Match if if_match) -> 200/201 resource\n")
	b.WriteString("#   delete: DELETE /{pattern} (?force=true if force; If-Match if if_match) -> 204 (or Operation if lro)\n")
	b.WriteString("#   custom: <VERB> /{pattern}:<name> (or /{collection}:<name> if scope=collection)\n")

	if a.Name != "" {
		fmt.Fprintf(&b, "api: %s\n", a.Name)
	}
	if a.ServerURL != "" {
		fmt.Fprintf(&b, "server: %s\n", a.ServerURL)
	}

	// Emit authentication schemes from OpenAPI components.securitySchemes if present.
	if doc != nil && len(doc.Components.SecuritySchemes) > 0 {
		b.WriteString("auth:\n")
		schemeNames := make([]string, 0, len(doc.Components.SecuritySchemes))
		for name := range doc.Components.SecuritySchemes {
			schemeNames = append(schemeNames, name)
		}
		sort.Strings(schemeNames)
		for _, name := range schemeNames {
			ss := doc.Components.SecuritySchemes[name]
			fmt.Fprintf(&b, "  %s: %s\n", name, formatSecurityScheme(ss))
		}
	}

	b.WriteString("resources:\n")

	// Sort resources shallowest-first, then alphabetically, for deterministic readability.
	names := make([]string, 0, len(a.Resources))
	for name := range a.Resources {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		di := len(a.Resources[names[i]].PatternElems())
		dj := len(a.Resources[names[j]].PatternElems())
		if di != dj {
			return di < dj
		}
		return names[i] < names[j]
	})

	for _, name := range names {
		r := a.Resources[name]
		fmt.Fprintf(&b, "  %s:\n", r.Singular)

		patterns := r.GetPatterns()
		if len(patterns) <= 1 {
			fmt.Fprintf(&b, "    pattern: %s\n", r.GetPattern())
		} else {
			fmt.Fprintf(&b, "    patterns: [%s]\n", strings.Join(patterns, ", "))
		}
		if r.Schema != nil && r.Schema.Description != "" {
			fmt.Fprintf(&b, "    desc: %s\n", singleLine(r.Schema.Description))
		}
		if r.HasETag {
			b.WriteString("    etag: true\n")
		}
		fmt.Fprintf(&b, "    methods: [%s]\n", strings.Join(formatStandardMethods(r), ", "))

		if len(r.CustomMethods) > 0 {
			b.WriteString("    custom_methods:\n")
			cms := append([]*api.CustomMethod(nil), r.CustomMethods...)
			sort.Slice(cms, func(i, j int) bool { return cms[i].Name < cms[j].Name })
			for _, cm := range cms {
				renderCustomMethod(&b, cm, doc, "      ")
			}
		}

		if r.Schema != nil {
			resolved := resolveSchema(r.Schema, doc, map[string]bool{})
			if resolved != nil && (len(resolved.Properties) > 0 || len(resolved.AllOf) > 0) {
				b.WriteString("    fields:\n")
				renderObjectProperties(&b, resolved, doc, "      ", map[string]bool{})
			}
		}
	}
	return b.String()
}

func formatSecurityScheme(ss openapi.SecurityScheme) string {
	var parts []string
	switch strings.ToLower(ss.Type) {
	case "http":
		parts = append(parts, "http", ss.Scheme)
		if ss.BearerFormat != "" {
			parts = append(parts, "("+ss.BearerFormat+")")
		}
	case "apikey":
		parts = append(parts, "apiKey", ss.In, ss.Name)
	default:
		parts = append(parts, ss.Type)
	}
	if ss.Description != "" {
		parts = append(parts, "# "+singleLine(ss.Description))
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func formatStandardMethods(r *api.Resource) []string {
	var methods []string
	if r.Methods.Get != nil {
		methods = append(methods, "get")
	}
	if lm := r.Methods.List; lm != nil {
		var mods []string
		if lm.SupportsFilter {
			mods = append(mods, "filter")
		}
		if lm.SupportsOrderBy {
			mods = append(mods, "order_by")
		}
		if lm.SupportsSkip {
			mods = append(mods, "skip")
		}
		if lm.HasUnreachableResources {
			mods = append(mods, "unreachable")
		}
		if lm.ItemsField != "" && lm.ItemsField != constants.FIELD_RESULTS_NAME {
			mods = append(mods, "items="+lm.ItemsField)
		}
		if lm.NextPageTokenField != "" && lm.NextPageTokenField != constants.FIELD_NEXT_PAGE_TOKEN_NAME {
			mods = append(mods, "next_token="+lm.NextPageTokenField)
		}
		methods = append(methods, formatMethodWithMods("list", mods))
	}
	if cm := r.Methods.Create; cm != nil {
		var mods []string
		if cm.SupportsUserSettableCreate {
			mods = append(mods, "user_id")
		}
		if cm.SupportsRequestID {
			mods = append(mods, "request_id")
		}
		if cm.IsLongRunning {
			mods = append(mods, "lro")
		}
		methods = append(methods, formatMethodWithMods("create", mods))
	}
	if um := r.Methods.Update; um != nil {
		var mods []string
		if um.SupportsIfMatch {
			mods = append(mods, "if_match")
		}
		if um.IsLongRunning {
			mods = append(mods, "lro")
		}
		methods = append(methods, formatMethodWithMods("update", mods))
	}
	if am := r.Methods.Apply; am != nil {
		var mods []string
		if am.SupportsIfMatch {
			mods = append(mods, "if_match")
		}
		if am.IsLongRunning {
			mods = append(mods, "lro")
		}
		methods = append(methods, formatMethodWithMods("apply", mods))
	}
	if dm := r.Methods.Delete; dm != nil {
		var mods []string
		if dm.SupportsForce {
			mods = append(mods, "force")
		}
		if dm.SupportsIfMatch {
			mods = append(mods, "if_match")
		}
		if dm.IsLongRunning {
			mods = append(mods, "lro")
		}
		methods = append(methods, formatMethodWithMods("delete", mods))
	}
	return methods
}

func formatMethodWithMods(name string, mods []string) string {
	if len(mods) == 0 {
		return name
	}
	return fmt.Sprintf("%s(%s)", name, strings.Join(mods, ", "))
}

func renderCustomMethod(b *strings.Builder, cm *api.CustomMethod, doc *openapi.OpenAPI, indent string) {
	verb := cm.Method
	if verb == "" {
		verb = "POST"
	}
	var attrs []string
	attrs = append(attrs, strings.ToUpper(verb))
	if cm.IsCollectionMethod {
		attrs = append(attrs, "scope=collection")
	}
	if cm.IsLongRunning {
		attrs = append(attrs, "lro")
	}
	fmt.Fprintf(b, "%s:%s: # %s\n", indent, cm.Name, strings.Join(attrs, ", "))

	if cm.Request != nil {
		req := resolveSchema(cm.Request, doc, map[string]bool{})
		if req != nil && (len(req.Properties) > 0 || len(req.AllOf) > 0) {
			fmt.Fprintf(b, "%s  request:\n", indent)
			renderObjectProperties(b, req, doc, indent+"    ", map[string]bool{})
		}
	}
	if cm.Response != nil {
		if cm.Response.Ref != "" {
			refName := shortRefName(cm.Response.Ref)
			fmt.Fprintf(b, "%s  response: %s\n", indent, refName)
		} else {
			resp := resolveSchema(cm.Response, doc, map[string]bool{})
			if resp != nil && (len(resp.Properties) > 0 || len(resp.AllOf) > 0) {
				fmt.Fprintf(b, "%s  response:\n", indent)
				renderObjectProperties(b, resp, doc, indent+"    ", map[string]bool{})
			}
		}
	}
}

func renderObjectProperties(b *strings.Builder, s *openapi.Schema, doc *openapi.OpenAPI, indent string, seen map[string]bool) {
	props, reqSet := collectObjectProperties(s, doc, seen)
	propNames := make([]string, 0, len(props))
	for pn := range props {
		propNames = append(propNames, pn)
	}
	sort.Strings(propNames)

	for _, pn := range propNames {
		prop := props[pn]
		renderField(b, pn, prop, reqSet[pn], doc, indent, seen)
	}
}

func collectObjectProperties(s *openapi.Schema, doc *openapi.OpenAPI, seen map[string]bool) (map[string]openapi.Schema, map[string]bool) {
	props := map[string]openapi.Schema{}
	reqSet := map[string]bool{}
	if s == nil {
		return props, reqSet
	}
	for _, r := range s.Required {
		reqSet[r] = true
	}
	for k, v := range s.Properties {
		props[k] = v
	}
	for _, sub := range s.AllOf {
		resolved := resolveSchema(&sub, doc, seen)
		subProps, subReq := collectObjectProperties(resolved, doc, seen)
		for k, v := range subProps {
			props[k] = v
		}
		for k := range subReq {
			reqSet[k] = true
		}
	}
	return props, reqSet
}

func renderField(b *strings.Builder, name string, raw openapi.Schema, required bool, doc *openapi.OpenAPI, indent string, seen map[string]bool) {
	// Track ref cycle guard per branch.
	nextSeen := seen
	if raw.Ref != "" {
		if seen[raw.Ref] {
			fmt.Fprintf(b, "%s%s: %s (recursive)\n", indent, name, shortRefName(raw.Ref))
			return
		}
		nextSeen = copySeen(seen, raw.Ref)
	}

	s := resolveSchema(&raw, doc, seen)
	if s == nil {
		s = &raw
	}
	// Preserve outer description / readOnly / writeOnly if $ref target didn't override them.
	if raw.Description != "" && s.Description == "" {
		cp := *s
		cp.Description = raw.Description
		s = &cp
	}
	if raw.ReadOnly && !s.ReadOnly {
		cp := *s
		cp.ReadOnly = true
		s = &cp
	}
	if raw.WriteOnly && !s.WriteOnly {
		cp := *s
		cp.WriteOnly = true
		s = &cp
	}

	// Case 1: Nested object with explicit properties (or allOf).
	if hasObjectFields(s) {
		meta := formatFieldModifiers(*s, required)
		comment := formatInlineComment(s.Description)
		if meta != "" {
			fmt.Fprintf(b, "%s%s: # object (%s)%s\n", indent, name, meta, comment)
		} else if comment != "" {
			fmt.Fprintf(b, "%s%s: #%s\n", indent, name, strings.TrimPrefix(comment, " #"))
		} else {
			fmt.Fprintf(b, "%s%s:\n", indent, name)
		}
		renderObjectProperties(b, s, doc, indent+"  ", nextSeen)
		return
	}

	// Case 2: Array of nested objects.
	if s.Type == "array" && s.Items != nil {
		itemSeen := nextSeen
		if s.Items.Ref != "" {
			if nextSeen[s.Items.Ref] {
				fmt.Fprintf(b, "%s%s: %s[] (recursive)\n", indent, name, shortRefName(s.Items.Ref))
				return
			}
			itemSeen = copySeen(nextSeen, s.Items.Ref)
		}
		item := resolveSchema(s.Items, doc, nextSeen)
		if hasObjectFields(item) {
			meta := formatFieldModifiers(*s, required)
			comment := formatInlineComment(s.Description)
			if meta != "" {
				fmt.Fprintf(b, "%s%s[]: # (%s)%s\n", indent, name, meta, comment)
			} else if comment != "" {
				fmt.Fprintf(b, "%s%s[]: #%s\n", indent, name, strings.TrimPrefix(comment, " #"))
			} else {
				fmt.Fprintf(b, "%s%s[]:\n", indent, name)
			}
			renderObjectProperties(b, item, doc, indent+"  ", itemSeen)
			return
		}
	}

	// Case 3: Scalar, enum, primitive array, map, or union (oneOf/anyOf).
	typeExpr := formatScalarType(*s, doc, nextSeen)
	meta := formatFieldModifiers(*s, required)
	if meta != "" {
		typeExpr = fmt.Sprintf("%s (%s)", typeExpr, meta)
	}
	comment := formatInlineComment(s.Description)
	fmt.Fprintf(b, "%s%s: %s%s\n", indent, name, typeExpr, comment)
}

func formatScalarType(s openapi.Schema, doc *openapi.OpenAPI, seen map[string]bool) string {
	// Enum values directly replace generic "string" with exact allowed literals.
	if len(s.Enum) > 0 {
		vals := make([]string, 0, len(s.Enum))
		for _, v := range s.Enum {
			vals = append(vals, fmt.Sprintf("%v", v))
		}
		typ := "enum(" + strings.Join(vals, "|") + ")"
		if s.Nullable {
			typ += "?"
		}
		return typ
	}

	// Union types (oneOf / anyOf).
	if len(s.OneOf) > 0 || len(s.AnyOf) > 0 {
		variants := s.OneOf
		if len(variants) == 0 {
			variants = s.AnyOf
		}
		parts := make([]string, 0, len(variants))
		for _, v := range variants {
			if v.Ref != "" {
				parts = append(parts, shortRefName(v.Ref))
			} else {
				parts = append(parts, formatScalarType(v, doc, seen))
			}
		}
		typ := strings.Join(parts, " | ")
		if s.Discriminator != nil && s.Discriminator.PropertyName != "" {
			typ += " [by:" + s.Discriminator.PropertyName + "]"
		}
		if s.Nullable {
			typ += "?"
		}
		return typ
	}

	// Array of primitives / enums.
	if s.Type == "array" && s.Items != nil {
		item := resolveSchema(s.Items, doc, seen)
		if item == nil {
			item = s.Items
		}
		elemType := formatScalarType(*item, doc, seen)
		typ := elemType + "[]"
		if s.Nullable {
			typ += "?"
		}
		return typ
	}

	// Map via additionalProperties schema.
	if s.Type == "object" && len(s.AdditionalProperties) > 0 {
		var addSchema openapi.Schema
		if err := json.Unmarshal(s.AdditionalProperties, &addSchema); err == nil && (addSchema.Type != "" || addSchema.Ref != "") {
			valType := formatScalarType(addSchema, doc, seen)
			if addSchema.Ref != "" {
				valType = shortRefName(addSchema.Ref)
			}
			typ := fmt.Sprintf("map<string, %s>", valType)
			if s.Nullable {
				typ += "?"
			}
			return typ
		}
	}

	typ := s.Type
	if typ == "" {
		typ = "any"
	}
	if s.Format != "" {
		typ = fmt.Sprintf("%s<%s>", typ, s.Format)
	}
	if s.Nullable {
		typ += "?"
	}
	return typ
}

func formatFieldModifiers(s openapi.Schema, required bool) string {
	var mods []string
	if required {
		mods = append(mods, "required")
	}
	if s.ReadOnly {
		mods = append(mods, "ro")
	}
	if s.WriteOnly {
		mods = append(mods, "wo")
	}
	if s.Deprecated {
		mods = append(mods, "deprecated")
	}
	if len(s.Default) > 0 && string(s.Default) != "null" {
		mods = append(mods, "default="+string(s.Default))
	}
	if s.MinLength != nil {
		mods = append(mods, fmt.Sprintf("minLen=%d", *s.MinLength))
	}
	if s.MaxLength != nil {
		mods = append(mods, fmt.Sprintf("maxLen=%d", *s.MaxLength))
	}
	if s.Pattern != "" {
		mods = append(mods, "pattern="+s.Pattern)
	}
	if s.Minimum != nil {
		mods = append(mods, "min="+strconv.FormatFloat(*s.Minimum, 'f', -1, 64))
	}
	if s.Maximum != nil {
		mods = append(mods, "max="+strconv.FormatFloat(*s.Maximum, 'f', -1, 64))
	}
	if s.MinItems != nil {
		mods = append(mods, fmt.Sprintf("minItems=%d", *s.MinItems))
	}
	if s.MaxItems != nil {
		mods = append(mods, fmt.Sprintf("maxItems=%d", *s.MaxItems))
	}
	if s.UniqueItems {
		mods = append(mods, "unique")
	}
	if s.XAEPField != nil {
		for _, beh := range s.XAEPField.Behavior {
			low := strings.ToLower(beh)
			if low == "output_only" && s.ReadOnly {
				continue
			}
			if low == "required" && required {
				continue
			}
			mods = append(mods, low)
		}
		if len(s.XAEPField.ResourceReference) > 0 {
			mods = append(mods, "ref="+strings.Join(s.XAEPField.ResourceReference, "|"))
		}
	}
	return strings.Join(mods, ", ")
}

func resolveSchema(s *openapi.Schema, doc *openapi.OpenAPI, seen map[string]bool) *openapi.Schema {
	if s == nil {
		return nil
	}
	if s.Ref == "" || doc == nil {
		return s
	}
	if seen[s.Ref] {
		return s
	}
	deref, err := doc.DereferenceSchema(*s)
	if err != nil || deref == nil {
		return s
	}
	return deref
}

func hasObjectFields(s *openapi.Schema) bool {
	if s == nil {
		return false
	}
	return len(s.Properties) > 0 || len(s.AllOf) > 0
}

func shortRefName(ref string) string {
	parts := strings.Split(ref, "/")
	return parts[len(parts)-1]
}

func copySeen(seen map[string]bool, add string) map[string]bool {
	cp := make(map[string]bool, len(seen)+1)
	for k, v := range seen {
		cp[k] = v
	}
	cp[add] = true
	return cp
}

func singleLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func formatInlineComment(desc string) string {
	d := singleLine(desc)
	if d == "" {
		return ""
	}
	return "  # " + d
}
