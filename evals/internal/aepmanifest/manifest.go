package aepmanifest

import (
	"fmt"
	"sort"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
)

// RenderCompactYAML serializes any aep-lib-go API model into an ultra-compact,
// self-documenting AEP resource manifest (~20-30x smaller than OpenAPI 3.1).
// Because AEP standardizes URL hierarchies, CRUD verbs, pagination envelopes,
// merge-patch updates, and custom methods, only the resource patterns, enabled
// methods, and field schemas need to be transmitted.
func RenderCompactYAML(a *api.API) string {
	var b strings.Builder
	b.WriteString("# AEP Compact Manifest (https://aep.dev)\n")
	b.WriteString("# REST conventions (collection = pattern without /{id}):\n")
	b.WriteString("#   get:    GET /{pattern}\n")
	b.WriteString("#   list:   GET /{collection}?max_page_size&page_token -> {results:[], next_page_token}\n")
	b.WriteString("#   create: POST /{collection} (?id=<id> if user_id) -> 201 resource\n")
	b.WriteString("#   update: PATCH /{pattern} (application/merge-patch+json) -> 200 resource\n")
	b.WriteString("#   delete: DELETE /{pattern} -> 204\n")
	b.WriteString("#   :act:   POST /{pattern}:act -> 200 resource\n")
	if a.Name != "" {
		fmt.Fprintf(&b, "api: %s\n", a.Name)
	}
	if a.ServerURL != "" {
		fmt.Fprintf(&b, "server: %s\n", a.ServerURL)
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
		fmt.Fprintf(&b, "    pattern: %s\n", r.GetPattern())
		if r.Schema != nil && r.Schema.Description != "" {
			fmt.Fprintf(&b, "    desc: %s\n", r.Schema.Description)
		}
		fmt.Fprintf(&b, "    methods: [%s]\n", strings.Join(formatMethods(r), ", "))
		if r.Schema != nil && len(r.Schema.Properties) > 0 {
			b.WriteString("    fields:\n")
			reqSet := map[string]bool{}
			for _, req := range r.Schema.Required {
				reqSet[req] = true
			}
			propNames := make([]string, 0, len(r.Schema.Properties))
			for pn := range r.Schema.Properties {
				propNames = append(propNames, pn)
			}
			sort.Strings(propNames)
			for _, pn := range propNames {
				prop := r.Schema.Properties[pn]
				fmt.Fprintf(&b, "      %s: %s\n", pn, formatFieldType(prop, reqSet[pn]))
			}
		}
	}
	return b.String()
}

func formatMethods(r *api.Resource) []string {
	var methods []string
	if r.Methods.Get != nil {
		methods = append(methods, "get")
	}
	if r.Methods.List != nil {
		methods = append(methods, "list")
	}
	if r.Methods.Create != nil {
		if r.Methods.Create.SupportsUserSettableCreate {
			methods = append(methods, "create(user_id)")
		} else {
			methods = append(methods, "create")
		}
	}
	if r.Methods.Update != nil {
		methods = append(methods, "update")
	}
	if r.Methods.Apply != nil {
		methods = append(methods, "apply")
	}
	if r.Methods.Delete != nil {
		methods = append(methods, "delete")
	}
	for _, cm := range r.CustomMethods {
		methods = append(methods, ":"+cm.Name)
	}
	return methods
}

func formatFieldType(s openapi.Schema, required bool) string {
	typ := s.Type
	if typ == "array" && s.Items != nil && s.Items.Type != "" {
		typ = s.Items.Type + "[]"
	}
	if typ == "" {
		typ = "any"
	}
	var mods []string
	if required {
		mods = append(mods, "required")
	}
	if s.ReadOnly {
		mods = append(mods, "ro")
	}
	if len(mods) > 0 {
		typ = fmt.Sprintf("%s (%s)", typ, strings.Join(mods, ", "))
	}
	return typ
}
