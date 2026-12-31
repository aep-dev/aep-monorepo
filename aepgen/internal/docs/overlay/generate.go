package overlay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"reflect"
	"sort"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/diagnostics"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/examples"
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

	rawDoc, err := decodeJSONMap(rawOpenAPIJSON)
	if err != nil {
		return nil, fmt.Errorf("parsing raw OpenAPI JSON: %w", err)
	}

	normalizedPrefix := NormalizePathPrefix(opts.PathPrefix)
	catalog := opts.Examples
	if catalog == nil && (!opts.DisableExamples || (!opts.DisableCodeSamples && len(opts.CodeSamples) > 0)) {
		oasDoc := opts.OpenAPI
		if oasDoc == nil {
			var parsed openapi.OpenAPI
			if err := json.Unmarshal(rawOpenAPIJSON, &parsed); err != nil {
				return nil, fmt.Errorf("unmarshaling OpenAPI for examples: %w", err)
			}
			oasDoc = &parsed
		}
		catalog, err = examples.Build(spec, oasDoc, examples.BuildOptions{
			PathPrefix: normalizedPrefix,
		})
		if err != nil {
			return nil, fmt.Errorf("building examples catalog: %w", err)
		}
	}

	g := &generator{
		spec:                spec,
		rawDoc:              rawDoc,
		catalog:             catalog,
		opts:                opts,
		isOAS32:             oasVersion == OASVersion32,
		pathPrefix:          normalizedPrefix,
		usedBadgeTags:       make(map[string]bool),
		resourceByKey:       make(map[string]*model.Resource),
		resourceByType:      make(map[string]*model.Resource),
		resourceBySuffix:    make(map[string]*model.Resource),
		localServiceDomains: make(map[string]bool),
	}
	for _, r := range spec.Resources {
		g.resourceByKey[r.Singular] = r
		for _, alias := range []string{r.Singular, r.PascalSingular, r.SnakeSingular} {
			if alias != "" {
				g.resourceBySuffix[strings.ToLower(alias)] = r
			}
		}
	}
	g.indexResourceTypes()

	doc, err := g.build()
	if err != nil {
		return nil, err
	}
	var yamlBytes []byte
	if len(doc.Actions) > 0 {
		yamlBytes, err = marshalYAML(doc)
		if err != nil {
			return nil, fmt.Errorf("encoding overlay YAML: %w", err)
		}
	}

	var diags []diagnostics.Diagnostic
	if catalog != nil && len(catalog.Diagnostics) > 0 {
		diags = append([]diagnostics.Diagnostic(nil), catalog.Diagnostics...)
	}

	return &Result{
		Overlay:     doc,
		OverlayYAML: yamlBytes,
		Diagnostics: diags,
	}, nil
}

// NormalizePathPrefix canonicalizes an OpenAPI path prefix via aep-lib-go/pkg/openapi.
func NormalizePathPrefix(prefix string) string {
	return openapi.NormalizePathPrefix(prefix)
}

type generator struct {
	spec                *model.Spec
	rawDoc              map[string]any
	catalog             *examples.Catalog
	opts                Options
	isOAS32             bool
	pathPrefix          string
	usedBadgeTags       map[string]bool
	resourceByKey       map[string]*model.Resource
	resourceByType      map[string]*model.Resource
	resourceBySuffix    map[string]*model.Resource
	localServiceDomains map[string]bool
}

func (g *generator) indexResourceTypes() {
	_, schemas := g.rawSchemas()
	for _, r := range g.spec.Resources {
		_, rawSchema := g.findResourceSchema(schemas, r)
		if rawSchema == nil {
			continue
		}
		xr, ok := rawSchema["x-aep-resource"].(map[string]any)
		if !ok {
			continue
		}
		resType, _ := xr["type"].(string)
		resType = strings.TrimSpace(resType)
		if resType == "" {
			continue
		}
		g.resourceByType[resType] = r
		g.resourceByType[strings.ToLower(resType)] = r
		if idx := strings.Index(resType, "/"); idx > 0 {
			domain := strings.ToLower(resType[:idx])
			if !r.IsOperation {
				g.localServiceDomains[domain] = true
			}
		}
	}
}

func (g *generator) build() (*Document, error) {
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
	opActions, err := g.buildOperationActions()
	if err != nil {
		return nil, err
	}
	rootActions := g.buildRootNavigationActions()
	schemaActions := g.buildSchemaActions()

	actions := make([]Action, 0, len(rootActions)+len(opActions)+len(schemaActions))
	actions = append(actions, rootActions...)
	actions = append(actions, opActions...)
	actions = append(actions, schemaActions...)

	return &Document{
		Overlay: SpecVersion,
		Info: Info{
			Title:   title + " — AEP Documentation Overlay",
			Version: version,
		},
		Actions: actions,
	}, nil
}

// buildRootNavigationActions emits Pass 1 root tags (and x-tagGroups in OAS 3.1).
// When an existing root array property is being rewritten, a preceding
// `remove: true` action is emitted for OpenAPI Overlay 1.0.0 compatibility with
// external engines that concatenate array updates.
func (g *generator) buildRootNavigationActions() []Action {
	ordered := g.orderedResources()
	if len(ordered) == 0 {
		return nil
	}

	resourceTagSet := make(map[string]bool, len(ordered))
	for _, r := range ordered {
		resourceTagSet[r.Singular] = true
	}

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

	var tags []any
	for _, r := range ordered {
		display := resourceDisplayPlural(r)

		var tagObj map[string]any
		existingDesc := ""
		if prev, ok := existingTagsByName[r.Singular]; ok {
			// Preserve all author-defined tag metadata (externalDocs, custom
			// x-displayName, summary, kind, parent, vendor extensions).
			tagObj = cloneMap(prev)
			existingDesc, _ = prev["description"].(string)
		} else {
			tagObj = map[string]any{
				"name": r.Singular,
			}
		}

		if s, _ := tagObj["x-displayName"].(string); strings.TrimSpace(s) == "" {
			tagObj["x-displayName"] = display
		}
		if g.isOAS32 {
			if s, _ := tagObj["summary"].(string); strings.TrimSpace(s) == "" {
				tagObj["summary"] = display
			}
			if s, _ := tagObj["kind"].(string); strings.TrimSpace(s) == "" {
				tagObj["kind"] = "nav"
			}
			if _, hasParent := tagObj["parent"]; !hasParent {
				if parent := g.validSingleParent(r, resourceTagSet); parent != "" {
					tagObj["parent"] = parent
				}
			}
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
			var badgeTag map[string]any
			if prev, ok := existingTagsByName[def.name]; ok {
				badgeTag = cloneMap(prev)
			} else {
				badgeTag = map[string]any{
					"name": def.name,
				}
			}
			if s, _ := badgeTag["summary"].(string); strings.TrimSpace(s) == "" {
				badgeTag["summary"] = def.summary
			}
			if s, _ := badgeTag["kind"].(string); strings.TrimSpace(s) == "" {
				badgeTag["kind"] = "badge"
			}
			tags = append(tags, badgeTag)
		}
	}

	// Append any author-defined non-resource tags untouched.
	for _, ct := range existingCustomTags {
		tags = append(tags, ct)
	}

	update := make(map[string]any)
	var removeActions []Action

	if !reflect.DeepEqual(g.rawDoc["tags"], tags) {
		if _, exists := g.rawDoc["tags"]; exists {
			removeActions = append(removeActions, Action{
				Target:      jsonPath("tags"),
				Description: "Clear existing root tags before replacing with enriched tags",
				Remove:      true,
			})
		}
		update["tags"] = tags
	}

	// In OAS 3.1 mode, also emit x-tagGroups to express parent -> child grouping
	// while keeping author-defined non-AEP tags visible.
	if !g.isOAS32 {
		if groups := g.buildTagGroups(ordered, resourceTagSet, existingCustomTags); len(groups) > 0 {
			if !reflect.DeepEqual(g.rawDoc["x-tagGroups"], groups) {
				if _, exists := g.rawDoc["x-tagGroups"]; exists {
					removeActions = append(removeActions, Action{
						Target:      jsonPath("x-tagGroups"),
						Description: "Clear existing x-tagGroups before replacing with enriched tag groups",
						Remove:      true,
					})
				}
				update["x-tagGroups"] = groups
			}
		}
	}

	if len(update) == 0 {
		return nil
	}

	actions := make([]Action, 0, len(removeActions)+1)
	actions = append(actions, removeActions...)
	actions = append(actions, Action{
		Target:      "$",
		Description: "Add AEP resource hierarchy navigation tags",
		Update:      update,
	})
	return actions
}

func (g *generator) buildResourceTagDescription(r *model.Resource, existingTagDesc string) string {
	base := strings.TrimSpace(existingTagDesc)
	if base == "" {
		base = strings.TrimSpace(r.Description)
	}

	sortedPatterns := sortedPatternTemplates(r)
	var lines []string
	if len(sortedPatterns) == 1 {
		patternLine := fmt.Sprintf("Resource pattern: `%s`", sortedPatterns[0])
		if !strings.Contains(base, patternLine) {
			lines = append(lines, patternLine)
		}
	} else if len(sortedPatterns) > 1 {
		pats := make([]string, 0, len(sortedPatterns))
		for _, p := range sortedPatterns {
			pats = append(pats, fmt.Sprintf("`%s`", p))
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

// buildTagGroups groups resources for OAS 3.1 renderers (Scalar/Redocly x-tagGroups),
// preserving any author-defined non-AEP tags in a trailing "Other" group so they
// are never hidden from sidebar navigation.
func (g *generator) buildTagGroups(ordered []*model.Resource, resourceTagSet map[string]bool, customTags []map[string]any) []any {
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

	var collectSubtree func(r *model.Resource, seen map[string]bool) []any
	collectSubtree = func(r *model.Resource, seen map[string]bool) []any {
		if seen[r.Singular] {
			return nil
		}
		seen[r.Singular] = true
		out := []any{r.Singular}
		for _, child := range childrenByParent[r.Singular] {
			out = append(out, collectSubtree(child, seen)...)
		}
		return out
	}

	var groups []any
	var standalone []any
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
		opTags := make([]any, 0, len(ops))
		for _, r := range ops {
			opTags = append(opTags, r.Singular)
		}
		groups = append(groups, map[string]any{
			"name": "Operations",
			"tags": opTags,
		})
	}
	if len(customTags) > 0 {
		otherTags := make([]any, 0, len(customTags))
		for _, ct := range customTags {
			if name, _ := ct["name"].(string); name != "" {
				otherTags = append(otherTags, name)
			}
		}
		if len(otherTags) > 0 {
			groups = append(groups, map[string]any{
				"name": "Other",
				"tags": otherTags,
			})
		}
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

func (g *generator) buildOperationActions() ([]Action, error) {
	pathsObj, ok := g.rawDoc["paths"].(map[string]any)
	if !ok || len(pathsObj) == 0 {
		return nil, nil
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
		patterns := sortedPatterns(r)
		for _, pat := range patterns {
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
		update, arrayRemovals, err := g.buildOperationUpdate(c, rawOp)
		if err != nil {
			return nil, err
		}
		if len(update) > 0 {
			for _, propName := range arrayRemovals {
				actions = append(actions, Action{
					Target:      jsonPath("paths", c.pathKey, c.httpMethod, propName),
					Description: fmt.Sprintf("Clear existing %s on %s %s before replacing", propName, strings.ToUpper(c.httpMethod), c.pathKey),
					Remove:      true,
				})
			}
			actions = append(actions, Action{
				Target:      jsonPath("paths", c.pathKey, c.httpMethod),
				Description: fmt.Sprintf("Enrich %s %s (%s)", strings.ToUpper(c.httpMethod), c.pathKey, c.summaryTitle()),
				Update:      update,
			})
		}

		// Pass 4: Projected request/response JSON `example` payloads (non-destructive).
		if exActions := g.buildOperationExampleActions(c, rawOp); len(exActions) > 0 {
			actions = append(actions, exActions...)
		}
	}
	return actions, nil
}

func (g *generator) buildOperationUpdate(c opSpec, rawOp map[string]any) (map[string]any, []string, error) {
	update := make(map[string]any)
	var arrayRemovals []string

	// Pass 1: summary (non-destructive: only add when missing).
	if existingSummary, _ := rawOp["summary"].(string); strings.TrimSpace(existingSummary) == "" {
		update["summary"] = c.summaryTitle()
	}

	// Compute badges & OAS 3.2 badge tags for this operation.
	badges, badgeTags := g.computeOperationBadges(c)

	// Pass 1: tags (preserve existing tags, ensure canonical resource tag & OAS 3.2 badge tags).
	existingTags := stringSlice(rawOp["tags"])
	desiredTags := mergeStringSlice(existingTags, c.resource.Singular)
	if g.isOAS32 && !g.opts.DisableBadges {
		for _, bt := range badgeTags {
			g.usedBadgeTags[bt] = true
			desiredTags = mergeStringSlice(desiredTags, bt)
		}
	}
	if !equalStringSlices(existingTags, desiredTags) {
		if _, exists := rawOp["tags"]; exists {
			arrayRemovals = append(arrayRemovals, "tags")
		}
		update["tags"] = desiredTags
	}

	// Pass 2: x-badges (Scalar / Redocly) — preserve all unknown fields on existing badges.
	if !g.opts.DisableBadges && len(badges) > 0 {
		mergedBadges := mergeBadges(rawOp["x-badges"], badges)
		if !reflect.DeepEqual(rawOp["x-badges"], mergedBadges) {
			if _, exists := rawOp["x-badges"]; exists {
				arrayRemovals = append(arrayRemovals, "x-badges")
			}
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

	// Pass 5: Multi-surface x-codeSamples rendered from Example IR.
	if !g.opts.DisableCodeSamples && len(g.opts.CodeSamples) > 0 && g.catalog != nil {
		if opEx := g.catalog.ForOperation(c.pathKey, c.httpMethod); opEx != nil {
			var generated []*examples.Snippet
			for _, target := range g.opts.CodeSamples {
				if target.Renderer == nil {
					continue
				}
				snip, err := target.Renderer.RenderSnippet(g.spec, opEx, target.Options)
				if err != nil {
					return nil, nil, fmt.Errorf("rendering %s snippet for %s %s: %w", target.Renderer.Name(), strings.ToUpper(c.httpMethod), c.pathKey, err)
				}
				if snip != nil && strings.TrimSpace(snip.Source) != "" {
					generated = append(generated, snip)
				}
			}
			if len(generated) > 0 {
				mergedSamples := mergeCodeSamples(rawOp["x-codeSamples"], generated)
				if !reflect.DeepEqual(rawOp["x-codeSamples"], mergedSamples) {
					if _, exists := rawOp["x-codeSamples"]; exists {
						arrayRemovals = append(arrayRemovals, "x-codeSamples")
					}
					update["x-codeSamples"] = mergedSamples
				}
			}
		}
	}

	return update, arrayRemovals, nil
}

// buildOperationExampleActions emits Pass 4 non-destructive `example` payloads
// on requestBody and 2xx response media types derived from human-authored
// resource examples.
func (g *generator) buildOperationExampleActions(c opSpec, rawOp map[string]any) []Action {
	if g.opts.DisableExamples || g.catalog == nil {
		return nil
	}
	opEx := g.catalog.ForOperation(c.pathKey, c.httpMethod)
	if opEx == nil {
		return nil
	}

	var actions []Action

	// Request body example (only when neither `example` nor `examples` exists).
	if opEx.RequestBody != nil {
		if rb, ok := rawOp["requestBody"].(map[string]any); ok {
			if content, ok := rb["content"].(map[string]any); ok {
				if ct := pickMediaTypeKey(content, opEx.ContentType); ct != "" {
					if media, ok := content[ct].(map[string]any); ok && !hasExistingExample(media) {
						actions = append(actions, Action{
							Target:      jsonPath("paths", c.pathKey, c.httpMethod, "requestBody", "content", ct),
							Description: fmt.Sprintf("Add projected request example for %s %s", strings.ToUpper(c.httpMethod), c.pathKey),
							Update: map[string]any{
								"example": opEx.RequestBody.ToJSONValue(),
							},
						})
					}
				}
			}
		}
	}

	// 2xx response example (only when neither `example` nor `examples` exists).
	if opEx.ResponseBody != nil && opEx.ResponseStatus != "" {
		if resps, ok := rawOp["responses"].(map[string]any); ok {
			if respObj, ok := resps[opEx.ResponseStatus].(map[string]any); ok {
				if content, ok := respObj["content"].(map[string]any); ok {
					if ct := pickMediaTypeKey(content, "application/json"); ct != "" {
						if media, ok := content[ct].(map[string]any); ok && !hasExistingExample(media) {
							actions = append(actions, Action{
								Target:      jsonPath("paths", c.pathKey, c.httpMethod, "responses", opEx.ResponseStatus, "content", ct),
								Description: fmt.Sprintf("Add projected %s response example for %s %s", opEx.ResponseStatus, strings.ToUpper(c.httpMethod), c.pathKey),
								Update: map[string]any{
									"example": opEx.ResponseBody.ToJSONValue(),
								},
							})
						}
					}
				}
			}
		}
	}

	return actions
}

func hasExistingExample(media map[string]any) bool {
	if _, ok := media["example"]; ok {
		return true
	}
	if _, ok := media["examples"]; ok {
		return true
	}
	return false
}

func pickMediaTypeKey(content map[string]any, preferred string) string {
	if len(content) == 0 {
		return ""
	}
	if preferred != "" {
		if _, ok := content[preferred]; ok {
			return preferred
		}
	}
	if _, ok := content["application/json"]; ok {
		return "application/json"
	}
	keys := make([]string, 0, len(content))
	for k := range content {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys[0]
}

// mergeCodeSamples preserves all existing author x-codeSamples (including any
// unknown fields) and appends generated snippets whose label is not already present.
func mergeCodeSamples(existingRaw any, additions []*examples.Snippet) []any {
	var out []any
	seen := make(map[string]bool)
	if list, ok := existingRaw.([]any); ok {
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			key := codeSampleKey(stringVal(m["label"]), stringVal(m["lang"]))
			if key != "" {
				if seen[key] {
					continue
				}
				seen[key] = true
			}
			out = append(out, cloneMap(m))
		}
	}
	for _, s := range additions {
		if s == nil || strings.TrimSpace(s.Source) == "" {
			continue
		}
		key := codeSampleKey(s.Label, s.Lang)
		if key != "" && seen[key] {
			continue
		}
		if key != "" {
			seen[key] = true
		}
		entry := map[string]any{
			"lang":   s.Lang,
			"source": s.Source,
		}
		if s.Label != "" {
			entry["label"] = s.Label
		}
		out = append(out, entry)
	}
	return out
}

func codeSampleKey(label, lang string) string {
	if l := strings.TrimSpace(label); l != "" {
		return strings.ToLower(l)
	}
	return strings.ToLower(strings.TrimSpace(lang))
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
		var msg string
		if hasRequestBodyMediaType(rawOp, "application/merge-patch+json") {
			msg = "> **JSON Merge Patch (AEP-134):** Uses `application/merge-patch+json`. Send only the fields you want to modify; omitted fields remain unchanged and explicit `null` clears nullable fields."
		} else {
			msg = "> **Partial Update (AEP-134):** Send only the fields you want to modify; omitted fields remain unchanged."
		}
		var immutables []string
		for _, f := range c.resource.Fields {
			if f.Immutable && !f.ReadOnly {
				immutables = append(immutables, fmt.Sprintf("`%s`", f.JSONName))
			}
		}
		if len(immutables) > 0 {
			msg += " Immutable fields cannot be modified: " + strings.Join(immutables, ", ") + "."
		}
		marker := "JSON Merge Patch (AEP-134)"
		if !hasRequestBodyMediaType(rawOp, "application/merge-patch+json") {
			marker = "Partial Update (AEP-134)"
		}
		addCallout(marker, msg)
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
		hasMaxPageSize := hasQueryParam(rawOp, "max_page_size")
		hasPageToken := hasQueryParam(rawOp, "page_token")
		var msg string
		switch {
		case hasMaxPageSize && hasPageToken:
			msg = fmt.Sprintf("> **Pagination (AEP-158):** Paginated via `max_page_size` and `page_token` (returns `%s` and `%s`).", itemsField, nextField)
		case hasMaxPageSize:
			msg = fmt.Sprintf("> **Pagination (AEP-158):** Supports `max_page_size` (returns `%s` and `%s`).", itemsField, nextField)
		case hasPageToken:
			msg = fmt.Sprintf("> **Pagination (AEP-158):** Supports `page_token` (returns `%s` and `%s`).", itemsField, nextField)
		default:
			msg = fmt.Sprintf("> **Pagination (AEP-158):** Returns `%s` and `%s`.", itemsField, nextField)
		}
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

type rawPropLocation struct {
	segments  []pathSegment
	schemaRef string // non-empty when the property lives inside a $ref'd component schema
	rawProp   map[string]any
}

// buildSchemaActions emits Pass 2 schema property annotations (x-order, readOnly,
// writeOnly, x-sensitive-data, Immutable badges/notes, resource_reference notes)
// across both direct resource properties and composed `allOf` subschemas (inline
// and local `$ref` branches).
func (g *generator) buildSchemaActions() []Action {
	if g.opts.DisableSchemaAnnotations {
		return nil
	}
	schemaRootPath, schemasObj := g.rawSchemas()
	if len(schemasObj) == 0 {
		return nil
	}

	rootSegs := make([]pathSegment, 0, len(schemaRootPath))
	for _, s := range schemaRootPath {
		rootSegs = append(rootSegs, keySeg(s))
	}

	// Count how many resources reference each local $ref schema via allOf so we
	// avoid writing resource-specific x-order onto schemas shared across
	// multiple resources.
	refUseCount := make(map[string]int)
	ordered := g.orderedResources()
	for _, r := range ordered {
		schemaKey, rawSchema := g.findResourceSchema(schemasObj, r)
		if schemaKey == "" || rawSchema == nil {
			continue
		}
		seenRefs := map[string]bool{schemaKey: true}
		g.collectAllOfRefUsage(rawSchema, schemasObj, seenRefs, refUseCount)
	}

	var actions []Action
	seenPropTargets := make(map[string]bool)
	for _, r := range ordered {
		schemaKey, rawSchema := g.findResourceSchema(schemasObj, r)
		if schemaKey == "" || rawSchema == nil {
			continue
		}

		baseSegs := append(append([]pathSegment{}, rootSegs...), keySeg(schemaKey))
		propLocs := make(map[string]rawPropLocation)
		g.collectSchemaProperties(rawSchema, baseSegs, "", rootSegs, schemasObj, map[string]bool{schemaKey: true}, propLocs)
		if len(propLocs) == 0 {
			continue
		}

		orderMap := computePropertyOrder(r.Fields)
		for _, f := range r.Fields {
			loc, ok := propLocs[f.JSONName]
			if !ok {
				continue
			}
			target := jsonPathSegments(loc.segments...)
			if seenPropTargets[target] {
				continue
			}
			seenPropTargets[target] = true

			order := orderMap[f.JSONName]
			if loc.schemaRef != "" && refUseCount[loc.schemaRef] > 1 {
				// Shared base schema referenced by multiple resources: keep behavior
				// annotations, but skip resource-specific x-order.
				order = 0
			}

			propUpdate, arrayRemovals := g.buildPropertyUpdate(f, loc.rawProp, order)
			if len(propUpdate) == 0 {
				continue
			}
			for _, propName := range arrayRemovals {
				remSegs := append(append([]pathSegment{}, loc.segments...), keySeg(propName))
				actions = append(actions, Action{
					Target:      jsonPathSegments(remSegs...),
					Description: fmt.Sprintf("Clear existing %s on %s.%s before replacing", propName, schemaKey, f.JSONName),
					Remove:      true,
				})
			}
			actions = append(actions, Action{
				Target:      target,
				Description: fmt.Sprintf("Annotate %s.%s field behavior and display order", schemaKey, f.JSONName),
				Update:      propUpdate,
			})
		}
	}
	return actions
}

func (g *generator) collectAllOfRefUsage(rawSchema map[string]any, schemasObj map[string]any, seenInResource map[string]bool, counts map[string]int) {
	allOf, ok := rawSchema["allOf"].([]any)
	if !ok {
		return
	}
	for _, entry := range allOf {
		branch, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if ref, _ := branch["$ref"].(string); ref != "" {
			if refKey, target := resolveLocalSchemaRef(ref, schemasObj); refKey != "" && target != nil {
				if !seenInResource[refKey] {
					seenInResource[refKey] = true
					counts[refKey]++
					g.collectAllOfRefUsage(target, schemasObj, seenInResource, counts)
				}
			}
			continue
		}
		g.collectAllOfRefUsage(branch, schemasObj, seenInResource, counts)
	}
}

func (g *generator) collectSchemaProperties(
	rawSchema map[string]any,
	schemaSegs []pathSegment,
	schemaRef string,
	rootSegs []pathSegment,
	schemasObj map[string]any,
	visited map[string]bool,
	out map[string]rawPropLocation,
) {
	if rawProps, ok := rawSchema["properties"].(map[string]any); ok {
		for propName, v := range rawProps {
			propMap, ok := v.(map[string]any)
			if !ok {
				continue
			}
			if _, already := out[propName]; already {
				continue
			}
			segs := append(append([]pathSegment{}, schemaSegs...), keySeg("properties"), keySeg(propName))
			out[propName] = rawPropLocation{
				segments:  segs,
				schemaRef: schemaRef,
				rawProp:   propMap,
			}
		}
	}

	allOf, ok := rawSchema["allOf"].([]any)
	if !ok {
		return
	}
	for idx, entry := range allOf {
		branch, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if ref, _ := branch["$ref"].(string); ref != "" {
			refKey, target := resolveLocalSchemaRef(ref, schemasObj)
			if refKey == "" || target == nil || visited[refKey] {
				continue
			}
			visited[refKey] = true
			refSegs := append(append([]pathSegment{}, rootSegs...), keySeg(refKey))
			g.collectSchemaProperties(target, refSegs, refKey, rootSegs, schemasObj, visited, out)
			continue
		}
		branchSegs := append(append([]pathSegment{}, schemaSegs...), keySeg("allOf"), indexSeg(idx))
		g.collectSchemaProperties(branch, branchSegs, schemaRef, rootSegs, schemasObj, visited, out)
	}
}

func resolveLocalSchemaRef(ref string, schemasObj map[string]any) (string, map[string]any) {
	for _, prefix := range []string{"#/components/schemas/", "#/definitions/"} {
		if strings.HasPrefix(ref, prefix) {
			key := strings.TrimPrefix(ref, prefix)
			if target, ok := schemasObj[key].(map[string]any); ok {
				return key, target
			}
		}
	}
	return "", nil
}

func (g *generator) buildPropertyUpdate(f *model.Field, rawProp map[string]any, order int) (map[string]any, []string) {
	update := make(map[string]any)
	var arrayRemovals []string

	// Non-destructive: preserve any explicit author-specified x-order, readOnly,
	// writeOnly, or x-sensitive-data value (including explicit false).
	if order > 0 {
		if _, exists := rawProp["x-order"]; !exists {
			update["x-order"] = order
		}
	}
	if f.ReadOnly {
		if _, exists := rawProp["readOnly"]; !exists {
			update["readOnly"] = true
		}
	}
	if f.WriteOnly {
		if _, exists := rawProp["writeOnly"]; !exists {
			update["writeOnly"] = true
		}
		if _, exists := rawProp["x-sensitive-data"]; !exists {
			update["x-sensitive-data"] = true
		}
	}
	if f.Immutable && !f.ReadOnly && !g.opts.DisableBadges {
		immBadge := []Badge{{Name: "Immutable", Color: "amber", Position: "after"}}
		merged := mergeBadges(rawProp["x-badges"], immBadge)
		if !reflect.DeepEqual(rawProp["x-badges"], merged) {
			if _, exists := rawProp["x-badges"]; exists {
				arrayRemovals = append(arrayRemovals, "x-badges")
			}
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

	return update, arrayRemovals
}

func (g *generator) enrichPropertyDescription(f *model.Field, existing string) string {
	var notes []string
	if f.Immutable && !f.ReadOnly && !strings.Contains(existing, "Immutable after creation (AEP-203)") {
		notes = append(notes, "Immutable after creation (AEP-203).")
	}
	if len(f.ResourceReferences) > 0 && !strings.Contains(existing, "References resource") {
		formatted := make([]string, 0, len(f.ResourceReferences))
		for _, ref := range f.ResourceReferences {
			if target := g.resolveResourceReference(ref); target != nil {
				if pats := sortedPatternTemplates(target); len(pats) > 0 {
					formatted = append(formatted, fmt.Sprintf("`%s` (`%s`)", ref, pats[0]))
					continue
				}
			}
			formatted = append(formatted, fmt.Sprintf("`%s`", ref))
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
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	if r, ok := g.resourceByType[ref]; ok {
		return r
	}
	if r, ok := g.resourceByType[strings.ToLower(ref)]; ok {
		return r
	}
	if r, ok := g.resourceByKey[ref]; ok {
		return r
	}
	// AEP-4 resource types often take the form "<service>/<type>" (e.g.
	// "bookstore.example.com/book" or "bookstore.example.com/BookEdition").
	// When local resources declare service domain(s), require a matching service
	// prefix so cross-service references do not falsely resolve to local patterns.
	if idx := strings.LastIndex(ref, "/"); idx >= 0 && idx+1 < len(ref) {
		serviceDomain := strings.ToLower(ref[:idx])
		if len(g.localServiceDomains) > 0 && !g.localServiceDomains[serviceDomain] {
			return nil
		}
		suffix := strings.ToLower(ref[idx+1:])
		return g.resourceBySuffix[suffix]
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
		if pr, ok := byKey[parent]; ok && pr.IsOperation {
			depthCache[singular] = 0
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
	if pr, ok := g.resourceByKey[parent]; ok && pr.IsOperation {
		return ""
	}
	// Guard against circular parent references or chains passing through operation.
	seen := map[string]bool{r.Singular: true}
	cur := parent
	for cur != "" {
		if seen[cur] {
			return ""
		}
		seen[cur] = true
		pr, ok := g.resourceByKey[cur]
		if !ok || pr.IsOperation {
			if ok && pr.IsOperation {
				return ""
			}
			break
		}
		if len(pr.Parents) != 1 {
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

func (g *generator) rawSchemas() ([]string, map[string]any) {
	if comps, ok := g.rawDoc["components"].(map[string]any); ok {
		if schemas, ok := comps["schemas"].(map[string]any); ok {
			return []string{"components", "schemas"}, schemas
		}
	}
	if defs, ok := g.rawDoc["definitions"].(map[string]any); ok {
		return []string{"definitions"}, defs
	}
	return nil, nil
}

func (g *generator) findResourceSchema(schemas map[string]any, r *model.Resource) (string, map[string]any) {
	if len(schemas) == 0 {
		return "", nil
	}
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
	// Priority 2: exact key match on singular, PascalCase, or snake_case name.
	for _, candidate := range []string{r.Singular, r.PascalSingular, r.SnakeSingular} {
		if s, ok := schemas[candidate].(map[string]any); ok {
			return candidate, s
		}
	}
	// Priority 3: case-insensitive key match.
	for _, k := range keys {
		if strings.EqualFold(k, r.Singular) || strings.EqualFold(k, r.PascalSingular) || strings.EqualFold(k, r.SnakeSingular) {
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

func sortedPatterns(r *model.Resource) []model.Pattern {
	out := make([]model.Pattern, len(r.Patterns))
	copy(out, r.Patterns)
	sort.Slice(out, func(i, j int) bool {
		return out[i].Template < out[j].Template
	})
	return out
}

func sortedPatternTemplates(r *model.Resource) []string {
	pats := sortedPatterns(r)
	out := make([]string, 0, len(pats))
	for _, p := range pats {
		if p.Template != "" {
			out = append(out, p.Template)
		}
	}
	return out
}

func hasRequestBodyMediaType(rawOp map[string]any, mediaType string) bool {
	rb, ok := rawOp["requestBody"].(map[string]any)
	if !ok {
		return false
	}
	content, ok := rb["content"].(map[string]any)
	if !ok {
		return false
	}
	_, exists := content[mediaType]
	return exists
}

func hasQueryParam(rawOp map[string]any, paramName string) bool {
	params, ok := rawOp["parameters"].([]any)
	if !ok {
		return false
	}
	for _, p := range params {
		m, ok := p.(map[string]any)
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		in, _ := m["in"].(string)
		if name == paramName && (in == "" || in == "query") {
			return true
		}
	}
	return false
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

// jsonPath formats a sequence of object keys into an RFC 9535 single-quoted
// bracket-notation JSONPath expression safe for OpenAPI paths containing '/',
// '{', '}', ':', quotes, backslashes, or control characters.
func jsonPath(segments ...string) string {
	segs := make([]pathSegment, 0, len(segments))
	for _, s := range segments {
		segs = append(segs, keySeg(s))
	}
	return jsonPathSegments(segs...)
}

func jsonPathSegments(segments ...pathSegment) string {
	var b strings.Builder
	b.WriteByte('$')
	for _, seg := range segments {
		if seg.isIndex {
			fmt.Fprintf(&b, "[%d]", seg.index)
			continue
		}
		b.WriteString("['")
		for _, r := range seg.key {
			switch r {
			case '\\':
				b.WriteString(`\\`)
			case '\'':
				b.WriteString(`\'`)
			case '\b':
				b.WriteString(`\b`)
			case '\f':
				b.WriteString(`\f`)
			case '\n':
				b.WriteString(`\n`)
			case '\r':
				b.WriteString(`\r`)
			case '\t':
				b.WriteString(`\t`)
			default:
				if r < 0x20 {
					fmt.Fprintf(&b, `\u%04x`, r)
				} else {
					b.WriteRune(r)
				}
			}
		}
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

// mergeBadges preserves all existing badge entries (including any unknown or
// platform-specific fields) and appends new badges whose name is not already present.
func mergeBadges(existingRaw any, additions []Badge) []any {
	var out []any
	seen := make(map[string]bool)
	if list, ok := existingRaw.([]any); ok {
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name := stringVal(m["name"])
			if name != "" {
				if seen[name] {
					continue
				}
				seen[name] = true
			}
			out = append(out, cloneMap(m))
		}
	}
	for _, b := range additions {
		if b.Name == "" || seen[b.Name] {
			continue
		}
		seen[b.Name] = true
		entry := map[string]any{
			"name": b.Name,
		}
		if b.Color != "" {
			entry["color"] = b.Color
		}
		if b.Position != "" {
			entry["position"] = b.Position
		}
		out = append(out, entry)
	}
	return out
}

func stringVal(v any) string {
	s, _ := v.(string)
	return s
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
