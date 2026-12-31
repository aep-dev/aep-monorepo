package terraform

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

type resourceFieldBinding struct {
	field       *model.Field
	tfFieldName string
	tfInfo      tfTypeInfo
	sdkRead     string
	sdkCreate   string
	sdkUpdate   string
}

type parentParamBinding struct {
	param       model.PathParam
	tfFieldName string
}

type resourceLayout struct {
	pat             model.Pattern
	parentBindings  []parentParamBinding
	hasForceDestroy bool
	hasTimeouts     bool
	fields          []resourceFieldBinding
	byField         map[*model.Field]resourceFieldBinding
	etagTFField     string
	sdkPathField    string
}

type modelFieldView struct {
	FieldName string
	GoType    string
	Tag       string
	Doc       string
}

type createAssignView struct {
	TFField   string
	SDKField  string
	Expr      string
	IsNested  bool
	NeedsAddr bool
}

type readAssignView struct {
	TFField string
	Expr    string
}

type updateDiffView struct {
	TFField      string
	SDKField     string
	OptInnerType string
	SetExpr      string
	IsNested     bool
	IsNestedSet  bool
	IsJSON       bool
}

type pathParamHydrationView struct {
	SnakeName   string
	TFFieldName string
}

type pathHydrationView struct {
	TargetVar         string
	IsMultiPattern    bool
	CollectionSegment string
	Segments          []string
	ParentParams      []pathParamHydrationView
	IDParamSnake      string
}

type resourceView struct {
	StdImports             []string
	SDKImport              string
	ThirdPartyImports      []string
	ResourceType           string
	ModelType              string
	TFTypeName             string
	Singular               string
	SnakeSingular          string
	PascalSingular         string
	PascalPlural           string
	Description            string
	SDKPathField           string
	ModelFields            []modelFieldView
	SchemaAttrs            []schemaAttrView
	HasTimeouts            bool
	HasForceDestroy        bool
	HasCreate              bool
	HasGet                 bool
	HasUpdate              bool
	HasApply               bool
	HasDelete              bool
	CreateLRO              bool
	UpdateLRO              bool
	DeleteLRO              bool
	SupportsUserSettableID bool
	CreateCallArgs         string
	ApplyTargetPathExpr    string
	UpdateIfMatchField     string
	DeleteIfMatchField     string
	CreateAssigns          []createAssignView
	UpdateDiffs            []updateDiffView
	ReadAssigns            []readAssignView
	Hydration              pathHydrationView
}

func buildResourceLayout(r *model.Resource, typesByName map[string]*model.NamedType) resourceLayout {
	pat := r.PrimaryPattern()
	usedGoNames := map[string]int{
		"Path": 1,
		"ID":   1,
	}
	reservedSnake := map[string]bool{
		"path":     true,
		"id":       true,
		"timeouts": true,
	}

	var parentBindings []parentParamBinding
	if r.IsMultiPattern {
		usedGoNames["Parent"] = 1
		reservedSnake["parent"] = true
	} else {
		for _, p := range pat.ParentParams {
			goName := uniqueFieldName(p.PascalName, usedGoNames)
			parentBindings = append(parentBindings, parentParamBinding{
				param:       p,
				tfFieldName: goName,
			})
			reservedSnake[p.SnakeName] = true
		}
	}

	hasForceDestroy := r.Methods.Delete != nil && r.Methods.Delete.SupportsForce
	if hasForceDestroy {
		for _, f := range r.Fields {
			if f.SnakeName == "force_destroy" {
				hasForceDestroy = false
				break
			}
		}
	}
	if hasForceDestroy {
		usedGoNames["ForceDestroy"] = 1
		reservedSnake["force_destroy"] = true
	}

	hasTimeouts := r.HasAnyLRO()
	if hasTimeouts {
		usedGoNames["Timeouts"] = 1
	}

	sdkReadNames := mapFieldNames(r.ReadFields)
	sdkCreateNames := mapFieldNames(r.CreateFields)
	sdkUpdateNames := mapFieldNames(r.UpdateFields)

	sdkPathField := "Path"
	hasExplicitPath := false
	for _, f := range r.ReadFields {
		if f.JSONName == "path" {
			sdkPathField = sdkReadNames[f]
			hasExplicitPath = true
			break
		}
	}
	if !hasExplicitPath {
		usedRead := make(map[string]int, len(r.ReadFields)+1)
		for _, f := range r.ReadFields {
			uniqueFieldName(f.PascalName, usedRead)
		}
		sdkPathField = uniqueFieldName("Path", usedRead)
	}

	layout := resourceLayout{
		pat:             pat,
		parentBindings:  parentBindings,
		hasForceDestroy: hasForceDestroy,
		hasTimeouts:     hasTimeouts,
		byField:         make(map[*model.Field]resourceFieldBinding),
		sdkPathField:    sdkPathField,
	}

	for _, f := range r.Fields {
		if reservedSnake[f.SnakeName] {
			continue
		}
		goName := uniqueFieldName(f.PascalName, usedGoNames)
		b := resourceFieldBinding{
			field:       f,
			tfFieldName: goName,
			tfInfo:      resolveTFType(f.Type, typesByName),
			sdkRead:     sdkReadNames[f],
			sdkCreate:   sdkCreateNames[f],
			sdkUpdate:   sdkUpdateNames[f],
		}
		if f.JSONName == "etag" {
			layout.etagTFField = goName
		}
		layout.fields = append(layout.fields, b)
		layout.byField[f] = b
	}

	return layout
}

func buildPathHydrationView(r *model.Resource, layout resourceLayout, targetVar string) pathHydrationView {
	h := pathHydrationView{
		TargetVar:         targetVar,
		IsMultiPattern:    r.IsMultiPattern,
		CollectionSegment: layout.pat.CollectionSegment,
		Segments:          layout.pat.Segments,
	}
	for _, pb := range layout.parentBindings {
		h.ParentParams = append(h.ParentParams, pathParamHydrationView{
			SnakeName:   pb.param.SnakeName,
			TFFieldName: pb.tfFieldName,
		})
	}
	if layout.pat.IDParam != nil {
		h.IDParamSnake = layout.pat.IDParam.SnakeName
	}
	return h
}

func multiPatternParentRegex(r *model.Resource) string {
	var alts []string
	seen := map[string]bool{}
	hasTopLevel := false
	for _, pat := range r.Patterns {
		if len(pat.Segments) < 4 {
			hasTopLevel = true
			continue
		}
		parentSegs := pat.Segments[:len(pat.Segments)-2]
		var parts []string
		for _, seg := range parentSegs {
			if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
				parts = append(parts, `[^/]+`)
			} else {
				parts = append(parts, regexp.QuoteMeta(seg))
			}
		}
		alt := strings.Join(parts, "/")
		if !seen[alt] {
			seen[alt] = true
			alts = append(alts, alt)
		}
	}
	if len(alts) == 0 {
		if hasTopLevel {
			return `^$`
		}
		return `^.+$`
	}
	if hasTopLevel {
		return fmt.Sprintf(`^(?:|%s)$`, strings.Join(alts, "|"))
	}
	return fmt.Sprintf(`^(?:%s)$`, strings.Join(alts, "|"))
}

func buildResourceView(providerName, sdkImport string, r *model.Resource, typesByName map[string]*model.NamedType) resourceView {
	layout := buildResourceLayout(r, typesByName)
	im := schemaImports{
		planmodifier: true,
		stringPM:     true,
		typesPkg:     true,
		timeouts:     layout.hasTimeouts,
	}

	var schemaAttrs []schemaAttrView
	schemaAttrs = append(schemaAttrs, schemaAttrView{
		Name:              "path",
		SchemaType:        "StringAttribute",
		Description:       fmt.Sprintf("Canonical AEP resource path of the %s.", r.Singular),
		Properties:        []string{"Computed: true"},
		PlanModifiersExpr: "[]planmodifier.String{stringplanmodifier.UseStateForUnknown()}",
	})

	idAttr := schemaAttrView{
		Name:        "id",
		SchemaType:  "StringAttribute",
		Description: fmt.Sprintf("Resource identifier segment of the %s.", r.Singular),
	}
	switch {
	case r.Methods.Create != nil && r.Methods.Create.SupportsUserSettableID:
		idAttr.Properties = []string{"Optional: true", "Computed: true"}
		idAttr.PlanModifiersExpr = "[]planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()}"
	case r.Methods.Create == nil && r.Methods.Apply != nil:
		idAttr.Properties = []string{"Required: true"}
		idAttr.PlanModifiersExpr = "[]planmodifier.String{stringplanmodifier.RequiresReplace()}"
	default:
		idAttr.Properties = []string{"Computed: true"}
		idAttr.PlanModifiersExpr = "[]planmodifier.String{stringplanmodifier.UseStateForUnknown()}"
	}
	schemaAttrs = append(schemaAttrs, idAttr)

	if r.IsMultiPattern {
		im.validator = true
		im.stringVal = true
		im.regexpPkg = true
		schemaAttrs = append(schemaAttrs, schemaAttrView{
			Name:              "parent",
			SchemaType:        "StringAttribute",
			Description:       fmt.Sprintf("Parent resource path under which this %s resides.", r.Singular),
			Properties:        []string{"Required: true"},
			PlanModifiersExpr: "[]planmodifier.String{stringplanmodifier.RequiresReplace()}",
			ValidatorsExpr:    fmt.Sprintf(`[]validator.String{stringvalidator.RegexMatches(regexp.MustCompile(%q), "must match one of the supported parent resource path patterns")}`, multiPatternParentRegex(r)),
		})
	} else {
		for _, pb := range layout.parentBindings {
			schemaAttrs = append(schemaAttrs, schemaAttrView{
				Name:              pb.param.SnakeName,
				SchemaType:        "StringAttribute",
				Description:       fmt.Sprintf("Parent %s identifier.", pb.param.SnakeName),
				Properties:        []string{"Required: true"},
				PlanModifiersExpr: "[]planmodifier.String{stringplanmodifier.RequiresReplace()}",
			})
		}
	}

	if layout.hasForceDestroy {
		schemaAttrs = append(schemaAttrs, schemaAttrView{
			Name:        "force_destroy",
			SchemaType:  "BoolAttribute",
			Description: "If true, child resources will also be deleted when destroying this resource (sets ?force=true).",
			Properties:  []string{"Optional: true"},
		})
	}

	forceReplace := r.Methods.Update == nil && r.Methods.Apply == nil
	for _, fb := range layout.fields {
		schemaAttrs = append(schemaAttrs, buildResourceFieldAttr(fb.field, forceReplace, typesByName, &im))
	}

	// Build model fields.
	modelFields := []modelFieldView{
		{FieldName: "Path", GoType: "types.String", Tag: "path", Doc: fmt.Sprintf("Path is the canonical AEP resource path of the %s.", r.Singular)},
		{FieldName: "ID", GoType: "types.String", Tag: "id", Doc: fmt.Sprintf("ID is the resource identifier segment of the %s.", r.Singular)},
	}
	if r.IsMultiPattern {
		modelFields = append(modelFields, modelFieldView{FieldName: "Parent", GoType: "types.String", Tag: "parent", Doc: fmt.Sprintf("Parent is the parent resource path for this %s.", r.Singular)})
	} else {
		for _, pb := range layout.parentBindings {
			modelFields = append(modelFields, modelFieldView{FieldName: pb.tfFieldName, GoType: "types.String", Tag: pb.param.SnakeName, Doc: fmt.Sprintf("%s is the parent %s path parameter.", pb.tfFieldName, pb.param.SnakeName)})
		}
	}
	if layout.hasForceDestroy {
		modelFields = append(modelFields, modelFieldView{FieldName: "ForceDestroy", GoType: "types.Bool", Tag: "force_destroy", Doc: "ForceDestroy passes ?force=true when deleting the resource."})
	}
	for _, fb := range layout.fields {
		doc := strings.TrimSpace(fb.field.Description)
		if doc == "" {
			doc = fmt.Sprintf("%s maps the %q property.", fb.tfFieldName, fb.field.JSONName)
		}
		modelFields = append(modelFields, modelFieldView{
			FieldName: fb.tfFieldName,
			GoType:    fb.tfInfo.goType,
			Tag:       fb.field.SnakeName,
			Doc:       doc,
		})
	}
	if layout.hasTimeouts {
		modelFields = append(modelFields, modelFieldView{FieldName: "Timeouts", GoType: "timeouts.Value", Tag: "timeouts", Doc: "Timeouts configures operation timeouts for long-running operations."})
	}

	// Build Create/Update/Read field assignments.
	needsJSON := false
	needsReflect := false

	var createAssigns []createAssignView
	for _, f := range r.CreateFields {
		fb, ok := layout.byField[f]
		if !ok {
			continue
		}
		expr := tfToSDKValueExpr(f, "m."+fb.tfFieldName, false, typesByName)
		if strings.Contains(expr, "json.RawMessage") {
			needsJSON = true
		}
		createAssigns = append(createAssigns, createAssignView{
			TFField:   fb.tfFieldName,
			SDKField:  fb.sdkCreate,
			Expr:      expr,
			IsNested:  isNestedTFKind(fb.tfInfo.kind),
			NeedsAddr: !f.Required && !isSDKNillable(f.Type),
		})
	}

	var updateDiffs []updateDiffView
	if r.Methods.Update != nil {
		for _, f := range r.UpdateFields {
			fb, ok := layout.byField[f]
			if !ok {
				continue
			}
			optInner := sdkOptInnerType(f.Type)
			setExpr := tfToSDKValueExpr(f, "plan."+fb.tfFieldName, true, typesByName)
			if strings.Contains(optInner, "json.RawMessage") || strings.Contains(setExpr, "json.RawMessage") {
				needsJSON = true
			}
			nested := isNestedTFKind(fb.tfInfo.kind)
			nestedSet := fb.tfInfo.kind == tfKindSetNested
			if nested && !nestedSet {
				needsReflect = true
			}
			updateDiffs = append(updateDiffs, updateDiffView{
				TFField:      fb.tfFieldName,
				SDKField:     fb.sdkUpdate,
				OptInnerType: optInner,
				SetExpr:      setExpr,
				IsNested:     nested,
				IsNestedSet:  nestedSet,
				IsJSON:       fb.tfInfo.kind == tfKindJSON,
			})
		}
	}

	var readAssigns []readAssignView
	for _, fb := range layout.fields {
		if fb.field.WriteOnly || fb.sdkRead == "" {
			continue
		}
		expr := sdkToTFExpr(fb.field, "res."+fb.sdkRead, "prior."+fb.tfFieldName, "false", typesByName)
		if strings.Contains(expr, "json.RawMessage") {
			needsJSON = true
		}
		readAssigns = append(readAssigns, readAssignView{
			TFField: fb.tfFieldName,
			Expr:    expr,
		})
	}

	createCallArgs := "ctx"
	if r.IsMultiPattern {
		createCallArgs += ", plan.Parent.ValueString()"
	} else {
		for _, pb := range layout.parentBindings {
			createCallArgs += ", plan." + pb.tfFieldName + ".ValueString()"
		}
	}
	createCallArgs += ", in, callOpts..."

	applyTargetPathExpr := ""
	needsStrings := false
	if r.Methods.Create == nil && r.Methods.Apply != nil {
		applyTargetPathExpr = buildResourceTargetPathExpr(r, layout, "plan")
		if strings.Contains(applyTargetPathExpr, "strings.") {
			needsStrings = true
		}
	}

	createLRO := (r.Methods.Create != nil && r.Methods.Create.IsLongRunning) || (r.Methods.Create == nil && r.Methods.Apply != nil && r.Methods.Apply.IsLongRunning)
	updateLRO := (r.Methods.Update != nil && r.Methods.Update.IsLongRunning) || (r.Methods.Update == nil && r.Methods.Apply != nil && r.Methods.Apply.IsLongRunning)
	deleteLRO := r.Methods.Delete != nil && r.Methods.Delete.IsLongRunning
	needsTime := createLRO || updateLRO || deleteLRO

	updateIfMatch := ""
	if r.HasETag && layout.etagTFField != "" {
		if (r.Methods.Update != nil && r.Methods.Update.SupportsIfMatch) || (r.Methods.Update == nil && r.Methods.Apply != nil && r.Methods.Apply.SupportsIfMatch) {
			updateIfMatch = layout.etagTFField
		}
	}
	deleteIfMatch := ""
	if r.HasETag && layout.etagTFField != "" && r.Methods.Delete != nil && r.Methods.Delete.SupportsIfMatch {
		deleteIfMatch = layout.etagTFField
	}

	resDesc := strings.TrimSpace(r.Description)
	if resDesc == "" {
		resDesc = fmt.Sprintf("Manages a %s resource.", r.Singular)
	}

	baseStd := []string{"context", "fmt"}
	if needsJSON {
		baseStd = append(baseStd, "encoding/json")
	}
	if needsReflect {
		baseStd = append(baseStd, "reflect")
	}
	if needsStrings {
		baseStd = append(baseStd, "strings")
	}
	if needsTime {
		baseStd = append(baseStd, "time")
	}

	baseThirdParty := []string{
		"github.com/hashicorp/terraform-plugin-framework/diag",
		"github.com/hashicorp/terraform-plugin-framework/path",
		"github.com/hashicorp/terraform-plugin-framework/resource",
		"github.com/hashicorp/terraform-plugin-framework/resource/schema",
	}

	return resourceView{
		StdImports:             mergeSortedUnique(baseStd, im.stdImports()),
		SDKImport:              sdkImport,
		ThirdPartyImports:      mergeSortedUnique(baseThirdParty, im.thirdPartyImports()),
		ResourceType:           r.PascalSingular + "Resource",
		ModelType:              r.PascalSingular + "ResourceModel",
		TFTypeName:             providerName + "_" + r.SnakeSingular,
		Singular:               r.Singular,
		SnakeSingular:          r.SnakeSingular,
		PascalSingular:         r.PascalSingular,
		PascalPlural:           r.PascalPlural,
		Description:            resDesc,
		SDKPathField:           layout.sdkPathField,
		ModelFields:            modelFields,
		SchemaAttrs:            schemaAttrs,
		HasTimeouts:            layout.hasTimeouts,
		HasForceDestroy:        layout.hasForceDestroy,
		HasCreate:              r.Methods.Create != nil,
		HasGet:                 r.Methods.Get != nil,
		HasUpdate:              r.Methods.Update != nil,
		HasApply:               r.Methods.Apply != nil,
		HasDelete:              r.Methods.Delete != nil,
		CreateLRO:              createLRO,
		UpdateLRO:              updateLRO,
		DeleteLRO:              deleteLRO,
		SupportsUserSettableID: r.Methods.Create != nil && r.Methods.Create.SupportsUserSettableID,
		CreateCallArgs:         createCallArgs,
		ApplyTargetPathExpr:    applyTargetPathExpr,
		UpdateIfMatchField:     updateIfMatch,
		DeleteIfMatchField:     deleteIfMatch,
		CreateAssigns:          createAssigns,
		UpdateDiffs:            updateDiffs,
		ReadAssigns:            readAssigns,
		Hydration:              buildPathHydrationView(r, layout, "out"),
	}
}

func buildResourceTargetPathExpr(r *model.Resource, layout resourceLayout, varName string) string {
	if r.IsMultiPattern {
		return fmt.Sprintf("strings.Trim(%s.Parent.ValueString(), \"/\") + \"/%s/\" + %s.ID.ValueString()",
			varName, layout.pat.CollectionSegment, varName)
	}
	var fmtParts []string
	var args []string
	parentIdx := 0
	for i, seg := range layout.pat.Segments {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			fmtParts = append(fmtParts, "%s")
			if i == len(layout.pat.Segments)-1 && layout.pat.IDParam != nil {
				args = append(args, varName+".ID.ValueString()")
			} else if parentIdx < len(layout.parentBindings) {
				args = append(args, varName+"."+layout.parentBindings[parentIdx].tfFieldName+".ValueString()")
				parentIdx++
			}
		} else {
			fmtParts = append(fmtParts, seg)
		}
	}
	if len(args) == 0 {
		return fmt.Sprintf("%q", layout.pat.Template)
	}
	return fmt.Sprintf("fmt.Sprintf(%q, %s)", strings.Join(fmtParts, "/"), strings.Join(args, ", "))
}
