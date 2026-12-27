package overlay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"gopkg.in/yaml.v3"
)

const (
	badgeTagLongRunning  = "aep-long-running"
	badgeTagCustomMethod = "aep-custom-method"
	badgeTagIdempotent   = "aep-idempotent"
	badgeTagETag         = "aep-etag"
)

type badgeTagDef struct {
	name    string
	summary string
}

var badgeTagDefs = []badgeTagDef{
	{name: badgeTagLongRunning, summary: "Long-Running"},
	{name: badgeTagCustomMethod, summary: "Custom Method"},
	{name: badgeTagIdempotent, summary: "Idempotent"},
	{name: badgeTagETag, summary: "ETag"},
}

// Generate builds a deterministic OpenAPI Overlay v1.0.0 document from the
// lowered AEP *model.Spec and the raw source OpenAPI JSON bytes.
func Generate(spec *model.Spec, rawOpenAPIJSON []byte, opts Options) (*Result, error) {
	if spec == nil {
		return nil, fmt.Errorf("spec must not be nil")
	}
	if len(bytes.TrimSpace(rawOpenAPIJSON)) == 0 {
		return nil, fmt.Errorf("raw OpenAPI JSON must not be empty")
	}

	oasVersion, err := normalizeOASVersion(opts.OASVersion)
	if err != nil {
		return nil, err
	}
	opts.OASVersion = oasVersion

	var rawDoc map[string]any
	if err := json.Unmarshal(rawOpenAPIJSON, &rawDoc); err != nil {
		return nil, fmt.Errorf("parsing raw OpenAPI JSON: %w", err)
	}

	g := &generator{
		spec:             spec,
		rawDoc:           rawDoc,
		opts:             opts,
		isOAS32:          oasVersion == OASVersion32,
		pathPrefix:       normalizePathPrefix(opts.PathPrefix),
		usedBadgeTags:    make(map[string]bool),
		resourceByKey:    make(map[string]*model.Resource),
		resourceBySuffix: make(map[string]*model.Resource),
	}
	for _, r := range spec.Resources {
		g.resourceByKey[r.Singular] = r
		g.resourceBySuffix[strings.ToLower(r.Singular)] = r
	}

	doc := g.build()
	yamlBytes, err := marshalYAML(doc)
	if err != nil {
		return nil, fmt.Errorf("encoding overlay YAML: %w", err)
	}

	return &Result{
		Overlay:     doc,
		OverlayYAML: yamlBytes,
	}, nil
}

type generator struct {
	spec             *model.Spec
	rawDoc           map[string]any
	opts             Options
	isOAS32          bool
	pathPrefix       string
	usedBadgeTags    map[string]bool
	resourceByKey    map[string]*model.Resource
	resourceBySuffix map[string]*model.Resource
}

func (g *generator) build() *Document {
	version := strings.TrimSpace(g.spec.Version)
	if version == "" {
		version = "1.0.0"
	}
	title := strings.TrimSpace(g.spec.Name)
	if title == "" {
		title = "API"
	}

	// Build operation actions first so we know which OAS 3.2 badge tags are
	// actually referenced by operations before constructing the root tags list.
	opActions := g.buildOperationActions()
	rootAction := g.buildRootNavigationAction()
	schemaActions := g.buildSchemaActions()

	actions := make([]Action, 0, 1+len(opActions)+len(schemaActions))
	if rootAction != nil {
		actions = append(actions, *rootAction)
	}
	actions = append(actions, opActions...)
	actions = append(actions, schemaActions...)

	return &Document{
		Overlay: SpecVersion,
		Info: Info{
			Title:   title + " — AEP Documentation Overlay",
			Version: version,
		},
		Actions: actions,
	}
}

// buildRootNavigationAction emits Pass 1 root tags (and x-tagGroups in OAS 3.1).
func (g *generator) buildRootNavigationAction() *Action {
	ordered := g.orderedResources()
	if len(ordered) == 0 {
		return nil
	}

	resourceTagSet := make(map[string]bool, len(ordered))
	for _, r := range ordered {
		resourceTagSet[r.Singular] = true
	}

	// Preserve existing tag descriptions if the author already declared root tags.
	existingTagsByName := make(map[string]map[string]any)
	var existingCustomTags []map[string]any
	badgeTagNameSet := map[string]bool{
		badgeTagLongRunning:  true,
		badgeTagCustomMethod: true,
		badgeTagIdempotent:   true,
		badgeTagETag:         true,
	}
	if rawTags, ok := g.rawDoc["tags"].([]any); ok {
		for _, item := range rawTags {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name, _ := m["name"].(string)
			if name == "" {
				continue
			}
			existingTagsByName[name] = m
			if !resourceTagSet[name] && !badgeTagNameSet[name] {
				existingCustomTags = append(existingCustomTags, cloneMap(m))
			}
		}
	}

	var tags []map[string]any
	for _, r := range ordered {
		display := resourceDisplayPlural(r)
		tagObj := map[string]any{
			"name":          r.Singular,
			"x-displayName": display,
		}
		if g.isOAS32 {
			tagObj["summary"] = display
			tagObj["kind"] = "nav"
			if parent := g.validSingleParent(r, resourceTagSet); parent != "" {
				tagObj["parent"] = parent
			}
		}

		existingDesc := ""
		if prev, ok := existingTagsByName[r.Singular]; ok {
			existingDesc, _ = prev["description"].(string)
		}
		if desc := g.buildResourceTagDescription(r, existingDesc); desc != "" {
			tagObj["description"] = desc
		}
		tags = append(tags, tagObj)
	}

	// Append OAS 3.2 badge tag definitions only for badges actually used.
	if g.isOAS32 && !g.opts.DisableBadges {
		for _, def := range badgeTagDefs {
			if !g.usedBadgeTags[def.name] {
				continue
			}
			tags = append(tags, map[string]any{
				"name":    def.name,
				"summary": def.summary,
				"kind":    "badge",
			})
		}
	}

	// Append any author-defined non-resource tags untouched.
	tags = append(tags, existingCustomTags...)

	update := map[string]any{
		"tags": tags,
	}

	// In OAS 3.1 mode, also emit x-tagGroups to express parent -> child grouping.
	if !g.isOAS32 {
		if groups := g.buildTagGroups(ordered, resourceTagSet); len(groups) > 0 {
			update["x-tagGroups"] = groups
		}
	}

	return &Action{
		Target:      "$",
		Description: "Add AEP resource hierarchy navigation tags",
		Update:      update,
	}
}

func (g *generator) buildResourceTagDescription(r *model.Resource, existingTagDesc string) string {
	base := strings.TrimSpace(existingTagDesc)
	if base == "" {
		base = strings.TrimSpace(r.Description)
	}

	var lines []string
	if len(r.Patterns) == 1 {
		patternLine := fmt.Sprintf("Resource pattern: `%s`", r.Patterns[0].Template)
		if !strings.Contains(base, patternLine) {
			lines = append(lines, patternLine)
		}
	} else if len(r.Patterns) > 1 {
		pats := make([]string, 0, len(r.Patterns))
		for _, p := range r.Patterns {
			pats = append(pats, fmt.Sprintf("`%s`", p.Template))
		}
		patternLine := "Resource patterns: " + strings.Join(pats, ", ")
		if !strings.Contains(base, patternLine) {
			lines = append(lines, patternLine)
		}
	}

	if len(r.Parents) > 0 {
		parentNames := make([]string, 0, len(r.Parents))
		for _, p := range r.Parents {
			parentNames = append(parentNames, fmt.Sprintf("`%s`", p))
		}
		label := "Parent resource: "
		if len(parentNames) > 1 {
			label = "Parent resources: "
		}
		parentLine := label + strings.Join(parentNames, ", ")
		if !strings.Contains(base, parentLine) {
			lines = append(lines, parentLine)
		}
	}

	if len(lines) == 0 {
		return base
	}
	if base == "" {
		return strings.Join(lines, "\n")
	}
	return base + "\n\n" + strings.Join(lines, "\n")
}

// buildTagGroups groups resources for OAS 3.1 renderers (Scalar/Redocly x-tagGroups).
func (g *generator) buildTagGroups(ordered []*model.Resource, resourceTagSet map[string]bool) []map[string]any {
	childrenByParent := make(map[string][]*model.Resource)
	var roots []*model.Resource
	var ops []*model.Resource

	for _, r := range ordered {
		if r.IsOperation {
			ops = append(ops, r)
			continue
		}
		if p := g.validSingleParent(r, resourceTagSet); p != "" {
			childrenByParent[p] = append(childrenByParent[p], r)
		} else {
			roots = append(roots, r)
		}
	}

	var collectSubtree func(r *model.Resource, seen map[string]bool) []string
	collectSubtree = func(r *model.Resource, seen map[string]bool) []string {
		if seen[r.Singular] {
			return nil
		}
		seen[r.Singular] = true
		out := []string{r.Singular}
		for _, child := range childrenByParent[r.Singular] {
			out = append(out, collectSubtree(child, seen)...)
		}
		return out
	}

	var groups []map[string]any
	var standalone []string
	for _, r := range roots {
		tree := collectSubtree(r, map[string]bool{})
		if len(tree) > 1 {
			groups = append(groups, map[string]any{
				"name": resourceDisplayPlural(r),
				"tags": tree,
			})
		} else {
			standalone = append(standalone, r.Singular)
		}
	}

	if len(standalone) > 0 {
		groupName := "Resources"
		if len(groups) > 0 {
			groupName = "Other Resources"
		}
		groups = append(groups, map[string]any{
			"name": groupName,
			"tags": standalone,
		})
	}
	if len(ops) > 0 {
		opTags := make([]string, 0, len(ops))
		for _, r := range ops {
			opTags = append(opTags, r.Singular)
		}
		groups = append(groups, map[string]any{
			"name": "Operations",
			"tags": opTags,
		})
	}
	return groups
}

type opSpec struct {
	pathKey       string
	httpMethod    string
	resource      *model.Resource
	kind          string // "get", "list", "create", "update", "apply", "delete", "custom"
	custom        *model.CustomMethod
	isLongRunning bool
	supportsIfM   bool
	supportsID    bool
	supportsReqID bool
	supportsForce bool
	listMethod    *model.ListMethod
}

func (g *generator) buildOperationActions() []Action {
	pathsObj, ok := g.rawDoc["paths"].(map[string]any)
	if !ok || len(pathsObj) == 0 {
		return nil
	}

	var candidates []opSpec
	seenKey := make(map[string]bool)
	addCandidate := func(c opSpec) {
		key := c.pathKey + " " + c.httpMethod
		if seenKey[key] {
			return
		}
		if g.lookupRawOperation(pathsObj, c.pathKey, c.httpMethod) == nil {
			return
		}
		seenKey[key] = true
		candidates = append(candidates, c)
	}

	for _, r := range g.orderedResources() {
		for _, pat := range r.Patterns {
			collPath := g.fullPath(pat.CollectionTemplate)
			resPath := g.fullPath(pat.Template)

			if r.Methods.List != nil && pat.CollectionTemplate != "" {
				addCandidate(opSpec{
					pathKey:    collPath,
					httpMethod: "get",
					resource:   r,
					kind:       "list",
					listMethod: r.Methods.List,
				})
			}
			if r.Methods.Create != nil && pat.CollectionTemplate != "" {
				addCandidate(opSpec{
					pathKey:       collPath,
					httpMethod:    "post",
					resource:      r,
					kind:          "create",
					isLongRunning: r.Methods.Create.IsLongRunning,
					supportsID:    r.Methods.Create.SupportsUserSettableID,
					supportsReqID: r.Methods.Create.SupportsRequestID,
				})
			}
			if r.Methods.Get != nil && pat.Template != "" {
				addCandidate(opSpec{
					pathKey:    resPath,
					httpMethod: "get",
					resource:   r,
					kind:       "get",
				})
			}
			if r.Methods.Update != nil && pat.Template != "" {
				addCandidate(opSpec{
					pathKey:       resPath,
					httpMethod:    "patch",
					resource:      r,
					kind:          "update",
					isLongRunning: r.Methods.Update.IsLongRunning,
					supportsIfM:   r.Methods.Update.SupportsIfMatch,
				})
			}
			if r.Methods.Apply != nil && pat.Template != "" {
				addCandidate(opSpec{
					pathKey:       resPath,
					httpMethod:    "put",
					resource:      r,
					kind:          "apply",
					isLongRunning: r.Methods.Apply.IsLongRunning,
					supportsIfM:   r.Methods.Apply.SupportsIfMatch,
				})
			}
			if r.Methods.Delete != nil && pat.Template != "" {
				addCandidate(opSpec{
					pathKey:       resPath,
					httpMethod:    "delete",
					resource:      r,
					kind:          "delete",
					isLongRunning: r.Methods.Delete.IsLongRunning,
					supportsIfM:   r.Methods.Delete.SupportsIfMatch,
					supportsForce: r.Methods.Delete.SupportsForce,
				})
			}
			for _, cm := range r.CustomMethods {
				base := resPath
				if cm.IsCollection {
					base = collPath
				}
				if base == "" {
					continue
				}
				addCandidate(opSpec{
					pathKey:       base + ":" + cm.Name,
					httpMethod:    strings.ToLower(cm.HTTPMethod),
					resource:      r,
					kind:          "custom",
					custom:        cm,
					isLongRunning: cm.IsLongRunning,
				})
			}
		}
	}

	var actions []Action
	for _, c := range candidates {
		rawOp := g.lookupRawOperation(pathsObj, c.pathKey, c.httpMethod)
		if rawOp == nil {
			continue
		}
		update := g.buildOperationUpdate(c, rawOp)
		if len(update) == 0 {
			continue
		}
		actions = append(actions, Action{
			Target:      jsonPath("paths", c.pathKey, c.httpMethod),
			Description: fmt.Sprintf("Enrich %s %s (%s)", strings.ToUpper(c.httpMethod), c.pathKey, c.summaryTitle()),
			Update:      update,
		})
	}
	return actions
}

func (g *generator) buildOperationUpdate(c opSpec, rawOp map[string]any) map[string]any {
	update := make(map[string]any)

	// Pass 1: summary (non-destructive: only add when missing).
	if existingSummary, _ := rawOp["summary"].(string); strings.TrimSpace(existingSummary) == "" {
		update["summary"] = c.summaryTitle()
	}

	// Compute badges & OAS 3.2 badge tags for this operation.
	badges, badgeTags := g.computeOperationBadges(c)

	// Pass 1: tags (preserve existing tags, ensure canonical resource tag & OAS 3.2 badge tags).
	desiredTags := mergeStringSlice(stringSlice(rawOp["tags"]), c.resource.Singular)
	if g.isOAS32 && !g.opts.DisableBadges {
		for _, bt := range badgeTags {
			g.usedBadgeTags[bt] = true
			desiredTags = mergeStringSlice(desiredTags, bt)
		}
	}
	if !equalStringSlices(stringSlice(rawOp["tags"]), desiredTags) {
		update["tags"] = desiredTags
	}

	// Pass 2: x-badges (Scalar / Redocly).
	if !g.opts.DisableBadges && len(badges) > 0 {
		mergedBadges := mergeBadges(rawOp["x-badges"], badges)
		if !badgesEqual(rawOp["x-badges"], mergedBadges) {
			update["x-badges"] = mergedBadges
		}
	}

	// Pass 3: Non-destructive Markdown behavioral callouts.
	if !g.opts.DisableDescriptions {
		existingDesc, _ := rawOp["description"].(string)
		enrichedDesc := g.enrichOperationDescription(c, rawOp, existingDesc)
		if enrichedDesc != existingDesc {
			update["description"] = enrichedDesc
		}
	}

	return update
}

func (g *generator) computeOperationBadges(c opSpec) ([]Badge, []string) {
	if g.opts.DisableBadges {
		return nil, nil
	}
	var badges []Badge
	var badgeTags []string

	if c.isLongRunning {
		badges = append(badges, Badge{Name: "Long-Running", Color: "blue", Position: "after"})
		badgeTags = append(badgeTags, badgeTagLongRunning)
	}
	if c.kind == "custom" {
		badges = append(badges, Badge{Name: "Custom Method", Color: "purple", Position: "after"})
		badgeTags = append(badgeTags, badgeTagCustomMethod)
	}
	if (c.kind == "create" && c.supportsReqID) || c.kind == "apply" {
		badges = append(badges, Badge{Name: "Idempotent", Color: "green", Position: "after"})
		badgeTags = append(badgeTags, badgeTagIdempotent)
	}
	if c.supportsIfM {
		badges = append(badges, Badge{Name: "ETag", Color: "orange", Position: "after"})
		badgeTags = append(badgeTags, badgeTagETag)
	}
	return badges, badgeTags
}

func (g *generator) enrichOperationDescription(c opSpec, rawOp map[string]any, existing string) string {
	var callouts []string
	addCallout := func(marker, body string) {
		if strings.Contains(existing, marker) {
			return
		}
		callouts = append(callouts, body)
	}

	if c.isLongRunning {
		respName, metaName := extractLROTypes(rawOp)
		pollPath := g.spec.OperationsPattern
		if pollPath == "" {
			pollPath = "operations/{operation_id}"
		}
		pollPath = g.fullPath(pollPath)
		msg := fmt.Sprintf("> **Long-Running Operation (AEP-151):** Returns an `Operation` resource. Poll `GET %s` until `done` is `true`.", pollPath)
		switch {
		case respName != "" && metaName != "":
			msg += fmt.Sprintf(" Resolves to `%s` (metadata: `%s`).", respName, metaName)
		case respName != "":
			msg += fmt.Sprintf(" Resolves to `%s`.", respName)
		case metaName != "":
			msg += fmt.Sprintf(" Progress metadata: `%s`.", metaName)
		}
		addCallout("Long-Running Operation (AEP-151)", msg)
	}

	if c.kind == "update" {
		msg := "> **JSON Merge Patch (AEP-134):** Uses `application/merge-patch+json`. Send only the fields you want to modify; omitted fields remain unchanged and explicit `null` clears nullable fields."
		var immutables []string
		for _, f := range c.resource.Fields {
			if f.Immutable && !f.ReadOnly {
				immutables = append(immutables, fmt.Sprintf("`%s`", f.JSONName))
			}
		}
		if len(immutables) > 0 {
			msg += " Immutable fields cannot be modified: " + strings.Join(immutables, ", ") + "."
		}
		addCallout("JSON Merge Patch (AEP-134)", msg)
	}

	if c.kind == "apply" {
		msg := "> **Declarative Apply (AEP-134):** Creates or fully replaces the resource at this path. Supply the complete desired resource state."
		addCallout("Declarative Apply (AEP-134)", msg)
	}

	if c.supportsIfM {
		msg := "> **Optimistic Concurrency (AEP-154):** Supports the `If-Match` header with the resource's `etag` to prevent conflicting concurrent writes."
		addCallout("Optimistic Concurrency (AEP-154)", msg)
	}

	if c.kind == "list" && c.listMethod != nil {
		itemsField := c.listMethod.ItemsField
		if itemsField == "" {
			itemsField = "results"
		}
		nextField := c.listMethod.NextPageTokenField
		if nextField == "" {
			nextField = "next_page_token"
		}
		msg := fmt.Sprintf("> **Pagination (AEP-158):** Paginated via `max_page_size` and `page_token` (returns `%s` and `%s`).", itemsField, nextField)
		var extras []string
		if c.listMethod.SupportsFilter {
			extras = append(extras, "`filter`")
		}
		if c.listMethod.SupportsOrderBy {
			extras = append(extras, "`order_by`")
		}
		if c.listMethod.SupportsSkip {
			extras = append(extras, "`skip`")
		}
		if c.listMethod.HasUnreachable {
			extras = append(extras, "partial-failure reporting via `unreachable`")
		}
		if len(extras) > 0 {
			msg += " Also supports " + joinEnglish(extras) + "."
		}
		addCallout("Pagination (AEP-158)", msg)
	}

	if c.kind == "create" {
		if c.supportsID {
			msg := "> **Client-Specified ID (AEP-133):** Pass the optional `id` query parameter to assign a custom resource ID."
			addCallout("Client-Specified ID (AEP-133)", msg)
		}
		if c.supportsReqID {
			msg := "> **Idempotency (AEP-155):** Pass a unique `request_id` (UUID) query parameter to safely retry requests without creating duplicate resources."
			addCallout("Idempotency (AEP-155)", msg)
		}
	}

	if c.kind == "delete" && c.supportsForce {
		msg := "> **Force Delete (AEP-135):** Pass `force=true` to also delete child resources."
		addCallout("Force Delete (AEP-135)", msg)
	}

	if len(callouts) == 0 {
		return existing
	}
	trimmed := strings.TrimSpace(existing)
	if trimmed == "" {
		return strings.Join(callouts, "\n\n")
	}
	return trimmed + "\n\n" + strings.Join(callouts, "\n\n")
}

// buildSchemaActions emits Pass 2 schema property annotations (x-order, readOnly,
// writeOnly, x-sensitive-data, Immutable badges/notes, resource_reference notes).
func (g *generator) buildSchemaActions() []Action {
	if g.opts.DisableSchemaAnnotations {
		return nil
	}
	schemasObj := g.rawSchemas()
	if len(schemasObj) == 0 {
		return nil
	}

	var actions []Action
	for _, r := range g.orderedResources() {
		schemaKey, rawSchema := g.findResourceSchema(schemasObj, r)
		if schemaKey == "" || rawSchema == nil {
			continue
		}
		rawProps, ok := rawSchema["properties"].(map[string]any)
		if !ok || len(rawProps) == 0 {
			continue
		}

		orderMap := computePropertyOrder(r.Fields)
		for _, f := range r.Fields {
			rawProp, ok := rawProps[f.JSONName].(map[string]any)
			if !ok {
				continue
			}
			propUpdate := g.buildPropertyUpdate(f, rawProp, orderMap[f.JSONName])
			if len(propUpdate) == 0 {
				continue
			}
			actions = append(actions, Action{
				Target:      jsonPath("components", "schemas", schemaKey, "properties", f.JSONName),
				Description: fmt.Sprintf("Annotate %s.%s field behavior and display order", schemaKey, f.JSONName),
				Update:      propUpdate,
			})
		}
	}
	return actions
}

func (g *generator) buildPropertyUpdate(f *model.Field, rawProp map[string]any, order int) map[string]any {
	update := make(map[string]any)

	if order > 0 {
		if existingOrder, ok := toInt(rawProp["x-order"]); !ok || existingOrder != order {
			update["x-order"] = order
		}
	}
	if f.ReadOnly {
		if ro, _ := rawProp["readOnly"].(bool); !ro {
			update["readOnly"] = true
		}
	}
	if f.WriteOnly {
		if wo, _ := rawProp["writeOnly"].(bool); !wo {
			update["writeOnly"] = true
		}
		if sens, _ := rawProp["x-sensitive-data"].(bool); !sens {
			update["x-sensitive-data"] = true
		}
	}
	if f.Immutable && !g.opts.DisableBadges {
		immBadge := []Badge{{Name: "Immutable", Color: "amber", Position: "after"}}
		merged := mergeBadges(rawProp["x-badges"], immBadge)
		if !badgesEqual(rawProp["x-badges"], merged) {
			update["x-badges"] = merged
		}
	}

	if !g.opts.DisableDescriptions {
		existingDesc, _ := rawProp["description"].(string)
		enrichedDesc := g.enrichPropertyDescription(f, existingDesc)
		if enrichedDesc != existingDesc {
			update["description"] = enrichedDesc
		}
	}

	return update
}

func (g *generator) enrichPropertyDescription(f *model.Field, existing string) string {
	var notes []string
	if f.Immutable && !strings.Contains(existing, "Immutable after creation (AEP-203)") {
		notes = append(notes, "Immutable after creation (AEP-203).")
	}
	if len(f.ResourceReferences) > 0 && !strings.Contains(existing, "References resource") {
		formatted := make([]string, 0, len(f.ResourceReferences))
		for _, ref := range f.ResourceReferences {
			if target := g.resolveResourceReference(ref); target != nil && target.PrimaryPattern().Template != "" {
				formatted = append(formatted, fmt.Sprintf("`%s` (`%s`)", ref, target.PrimaryPattern().Template))
			} else {
				formatted = append(formatted, fmt.Sprintf("`%s`", ref))
			}
		}
		prefix := "References resource: "
		if len(formatted) > 1 {
			prefix = "References resources: "
		}
		notes = append(notes, prefix+strings.Join(formatted, ", ")+".")
	}
	if len(notes) == 0 {
		return existing
	}
	trimmed := strings.TrimSpace(existing)
	if trimmed == "" {
		return strings.Join(notes, " ")
	}
	return trimmed + "\n\n" + strings.Join(notes, " ")
}

func (g *generator) resolveResourceReference(ref string) *model.Resource {
	if r, ok := g.resourceByKey[ref]; ok {
		return r
	}
	// AEP-4 resource types often take the form "<service>/<singular>" (e.g. "bookstore.example.com/book").
	if idx := strings.LastIndex(ref, "/"); idx >= 0 && idx+1 < len(ref) {
		suffix := strings.ToLower(ref[idx+1:])
		if r, ok := g.resourceBySuffix[suffix]; ok {
			return r
		}
	}
	return g.resourceBySuffix[strings.ToLower(ref)]
}

// computePropertyOrder assigns deterministic 1-based display order:
// path -> id -> required writable -> optional writable -> other readOnly -> etag.
func computePropertyOrder(fields []*model.Field) map[string]int {
	type bucketed struct {
		name   string
		bucket int
	}
	items := make([]bucketed, 0, len(fields))
	for _, f := range fields {
		b := 3
		switch {
		case f.JSONName == "path":
			b = 0
		case f.JSONName == "id":
			b = 1
		case f.JSONName == "etag":
			b = 5
		case f.ReadOnly:
			b = 4
		case f.Required:
			b = 2
		default:
			b = 3
		}
		items = append(items, bucketed{name: f.JSONName, bucket: b})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].bucket != items[j].bucket {
			return items[i].bucket < items[j].bucket
		}
		return items[i].name < items[j].name
	})
	out := make(map[string]int, len(items))
	for i, it := range items {
		out[it.name] = i + 1
	}
	return out
}

func (g *generator) orderedResources() []*model.Resource {
	// Order topologically (parents before children, alphabetical tie-break),
	// placing the special AEP-151 "operation" resource last.
	byKey := make(map[string]*model.Resource, len(g.spec.Resources))
	for _, r := range g.spec.Resources {
		byKey[r.Singular] = r
	}

	depthCache := make(map[string]int, len(g.spec.Resources))
	var depthOf func(singular string, visiting map[string]bool) int
	depthOf = func(singular string, visiting map[string]bool) int {
		if d, ok := depthCache[singular]; ok {
			return d
		}
		r, ok := byKey[singular]
		if !ok || len(r.Parents) != 1 {
			depthCache[singular] = 0
			return 0
		}
		parent := r.Parents[0]
		if visiting[parent] || parent == singular {
			return 0
		}
		visiting[singular] = true
		d := 1 + depthOf(parent, visiting)
		delete(visiting, singular)
		depthCache[singular] = d
		return d
	}

	out := make([]*model.Resource, len(g.spec.Resources))
	copy(out, g.spec.Resources)
	for _, r := range out {
		depthOf(r.Singular, map[string]bool{})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsOperation != out[j].IsOperation {
			return !out[i].IsOperation
		}
		di, dj := depthCache[out[i].Singular], depthCache[out[j].Singular]
		if di != dj {
			return di < dj
		}
		return out[i].Singular < out[j].Singular
	})
	return out
}

func (g *generator) validSingleParent(r *model.Resource, resourceTagSet map[string]bool) string {
	if r.IsOperation || len(r.Parents) != 1 {
		return ""
	}
	parent := r.Parents[0]
	if parent == "" || parent == r.Singular || !resourceTagSet[parent] {
		return ""
	}
	// Guard against circular parent references.
	seen := map[string]bool{r.Singular: true}
	cur := parent
	for cur != "" {
		if seen[cur] {
			return ""
		}
		seen[cur] = true
		pr, ok := g.resourceByKey[cur]
		if !ok || len(pr.Parents) != 1 {
			break
		}
		cur = pr.Parents[0]
	}
	return parent
}

func (g *generator) fullPath(rel string) string {
	rel = strings.TrimLeft(rel, "/")
	if rel == "" {
		return ""
	}
	if g.pathPrefix == "" {
		return "/" + rel
	}
	return g.pathPrefix + "/" + rel
}

func (g *generator) lookupRawOperation(pathsObj map[string]any, pathKey, method string) map[string]any {
	pi, ok := pathsObj[pathKey].(map[string]any)
	if !ok {
		return nil
	}
	op, ok := pi[strings.ToLower(method)].(map[string]any)
	if !ok {
		return nil
	}
	return op
}

func (g *generator) rawSchemas() map[string]any {
	comps, ok := g.rawDoc["components"].(map[string]any)
	if !ok {
		return nil
	}
	schemas, ok := comps["schemas"].(map[string]any)
	if !ok {
		return nil
	}
	return schemas
}

func (g *generator) findResourceSchema(schemas map[string]any, r *model.Resource) (string, map[string]any) {
	// Sort keys for deterministic matching when aliases exist.
	keys := make([]string, 0, len(schemas))
	for k := range schemas {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	// Priority 1: explicit x-aep-resource.singular match.
	for _, k := range keys {
		s, ok := schemas[k].(map[string]any)
		if !ok {
			continue
		}
		if xr, ok := s["x-aep-resource"].(map[string]any); ok {
			if sing, _ := xr["singular"].(string); sing == r.Singular {
				return k, s
			}
		}
	}
	// Priority 2: exact key match on singular or PascalCase name.
	for _, candidate := range []string{r.Singular, r.PascalSingular, r.SnakeSingular} {
		if s, ok := schemas[candidate].(map[string]any); ok {
			return candidate, s
		}
	}
	// Priority 3: case-insensitive key match.
	for _, k := range keys {
		if strings.EqualFold(k, r.Singular) || strings.EqualFold(k, r.PascalSingular) {
			if s, ok := schemas[k].(map[string]any); ok {
				return k, s
			}
		}
	}
	return "", nil
}

func (c opSpec) summaryTitle() string {
	switch c.kind {
	case "get":
		return "Get " + resourceDisplaySingular(c.resource)
	case "list":
		return "List " + resourceDisplayPlural(c.resource)
	case "create":
		return "Create " + resourceDisplaySingular(c.resource)
	case "update":
		return "Update " + resourceDisplaySingular(c.resource)
	case "apply":
		return "Apply " + resourceDisplaySingular(c.resource)
	case "delete":
		return "Delete " + resourceDisplaySingular(c.resource)
	case "custom":
		if c.custom != nil {
			verb := humanizeIdent(c.custom.Name)
			if c.custom.IsCollection {
				return verb + " " + resourceDisplayPlural(c.resource)
			}
			return verb + " " + resourceDisplaySingular(c.resource)
		}
	}
	return humanizeIdent(c.resource.Singular)
}

func resourceDisplaySingular(r *model.Resource) string {
	return humanizeIdent(r.Singular)
}

func resourceDisplayPlural(r *model.Resource) string {
	if r.IsOperation {
		return "Long-Running Operations"
	}
	if r.Plural != "" {
		return humanizeIdent(r.Plural)
	}
	return humanizeIdent(r.Singular)
}

func humanizeIdent(s string) string {
	s = strings.NewReplacer("-", " ", "_", " ").Replace(strings.TrimSpace(s))
	parts := strings.Fields(s)
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
		}
	}
	return strings.Join(parts, " ")
}

func extractLROTypes(rawOp map[string]any) (responseType, metadataType string) {
	lro, ok := rawOp["x-aep-long-running-operation"].(map[string]any)
	if !ok {
		return "", ""
	}
	responseType = extractSchemaDisplayName(lro["response"])
	metadataType = extractSchemaDisplayName(lro["metadata"])
	return responseType, metadataType
}

func extractSchemaDisplayName(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	// AEP LRO metadata may nest under `schema: { $ref: ... }` or directly hold `$ref` / `type`.
	if inner, ok := m["schema"].(map[string]any); ok {
		m = inner
	}
	if ref, _ := m["$ref"].(string); ref != "" {
		return path.Base(ref)
	}
	if t, _ := m["type"].(string); t != "" {
		return t
	}
	return ""
}

// jsonPath formats a sequence of object keys into an RFC 9535 bracket-notation
// JSONPath expression safe for OpenAPI paths containing '/', '{', '}', or ':'.
func jsonPath(segments ...string) string {
	var b strings.Builder
	b.WriteByte('$')
	for _, seg := range segments {
		escaped := strings.ReplaceAll(seg, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `'`, `\'`)
		b.WriteString("['")
		b.WriteString(escaped)
		b.WriteString("']")
	}
	return b.String()
}

func normalizeOASVersion(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == OASVersion32 {
		return OASVersion32, nil
	}
	if v == OASVersion31 {
		return OASVersion31, nil
	}
	return "", fmt.Errorf("unsupported --oas-version %q (supported: %q, %q)", v, OASVersion32, OASVersion31)
}

func normalizePathPrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" || prefix == "/" {
		return ""
	}
	return "/" + strings.Trim(prefix, "/")
}

func stringSlice(v any) []string {
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func mergeStringSlice(existing []string, val string) []string {
	out := make([]string, 0, len(existing)+1)
	seen := make(map[string]bool, len(existing)+1)
	for _, s := range existing {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if val != "" && !seen[val] {
		out = append(out, val)
	}
	return out
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func mergeBadges(existingRaw any, additions []Badge) []Badge {
	var out []Badge
	seen := make(map[string]bool)
	if list, ok := existingRaw.([]any); ok {
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			b := Badge{
				Name:     stringVal(m["name"]),
				Color:    stringVal(m["color"]),
				Position: stringVal(m["position"]),
			}
			if b.Name == "" || seen[b.Name] {
				continue
			}
			seen[b.Name] = true
			out = append(out, b)
		}
	}
	for _, b := range additions {
		if b.Name == "" || seen[b.Name] {
			continue
		}
		seen[b.Name] = true
		out = append(out, b)
	}
	return out
}

func badgesEqual(existingRaw any, desired []Badge) bool {
	existing := mergeBadges(existingRaw, nil)
	if len(existing) != len(desired) {
		return false
	}
	for i := range existing {
		if existing[i] != desired[i] {
			return false
		}
	}
	return true
}

func stringVal(v any) string {
	s, _ := v.(string)
	return s
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), float64(int(n)) == n
	default:
		return 0, false
	}
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if m, ok := v.(map[string]any); ok {
			out[k] = cloneMap(m)
		} else {
			out[k] = v
		}
	}
	return out
}

func joinEnglish(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	default:
		return strings.Join(items[:len(items)-1], ", ") + ", and " + items[len(items)-1]
	}
}

func marshalYAML(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
