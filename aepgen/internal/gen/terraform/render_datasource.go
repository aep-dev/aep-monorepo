package terraform

import (
	"fmt"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

type singularDataSourceView struct {
	StdImports        []string
	SDKImport         string
	ThirdPartyImports []string
	DataSourceType    string
	ModelType         string
	TFTypeName        string
	Singular          string
	SnakeSingular     string
	PascalSingular    string
	PascalPlural      string
	Description       string
	SDKPathField      string
	IsMultiPattern    bool
	CollectionSegment string
	HasGetByID        bool
	GetByIDCond       string
	GetByIDArgs       string
	ModelFields       []modelFieldView
	SchemaAttrs       []schemaAttrView
	ReadAssigns       []readAssignView
	Hydration         pathHydrationView
}

type collectionDataSourceView struct {
	StdImports        []string
	SDKImport         string
	ThirdPartyImports []string
	DataSourceType    string
	ModelType         string
	ItemType          string
	TFTypeName        string
	Singular          string
	Plural            string
	CollectionSnake   string
	PascalPlural      string
	Description       string
	SDKPathField      string
	SupportsFilter    bool
	SupportsOrderBy   bool
	SupportsSkip      bool
	HasUnreachable    bool
	ListCallArgs      string
	ModelFields       []modelFieldView
	ItemFields        []modelFieldView
	SchemaAttrs       []schemaAttrView
	ReadAssigns       []readAssignView
	Hydration         pathHydrationView
}

func collectionDataSourceGoName(r *model.Resource) string {
	if r.PascalPlural == r.PascalSingular {
		return r.PascalPlural + "List"
	}
	return r.PascalPlural
}

func collectionDataSourceSnakeName(r *model.Resource) string {
	if r.SnakePlural == r.SnakeSingular {
		return r.SnakePlural + "_list"
	}
	return r.SnakePlural
}

func buildDataSourceFields(layout resourceLayout) []resourceFieldBinding {
	var out []resourceFieldBinding
	for _, fb := range layout.fields {
		if fb.field.WriteOnly || fb.sdkRead == "" {
			continue
		}
		out = append(out, fb)
	}
	return out
}

func buildSingularDataSourceView(providerName, sdkImport string, r *model.Resource, typesByName map[string]*model.NamedType) singularDataSourceView {
	layout := buildResourceLayout(r, typesByName)
	readBindings := buildDataSourceFields(layout)
	im := schemaImports{typesPkg: true}

	schemaAttrs := []schemaAttrView{
		{
			Name:        "path",
			SchemaType:  "StringAttribute",
			Description: fmt.Sprintf("Canonical AEP resource path of the %s. Either `path` or the resource ID components must be provided.", r.Singular),
			Properties:  []string{"Optional: true", "Computed: true"},
		},
		{
			Name:        "id",
			SchemaType:  "StringAttribute",
			Description: fmt.Sprintf("Resource identifier segment of the %s.", r.Singular),
			Properties:  []string{"Optional: true", "Computed: true"},
		},
	}
	modelFields := []modelFieldView{
		{FieldName: "Path", GoType: "types.String", Tag: "path", Doc: fmt.Sprintf("Path is the canonical AEP resource path of the %s.", r.Singular)},
		{FieldName: "ID", GoType: "types.String", Tag: "id", Doc: fmt.Sprintf("ID is the resource identifier segment of the %s.", r.Singular)},
	}

	if r.IsMultiPattern {
		schemaAttrs = append(schemaAttrs, schemaAttrView{
			Name:        "parent",
			SchemaType:  "StringAttribute",
			Description: fmt.Sprintf("Parent resource path of the %s.", r.Singular),
			Properties:  []string{"Optional: true", "Computed: true"},
		})
		modelFields = append(modelFields, modelFieldView{FieldName: "Parent", GoType: "types.String", Tag: "parent", Doc: fmt.Sprintf("Parent is the parent resource path of the %s.", r.Singular)})
	} else {
		for _, pb := range layout.parentBindings {
			schemaAttrs = append(schemaAttrs, schemaAttrView{
				Name:        pb.param.SnakeName,
				SchemaType:  "StringAttribute",
				Description: fmt.Sprintf("Parent %s identifier.", pb.param.SnakeName),
				Properties:  []string{"Optional: true", "Computed: true"},
			})
			modelFields = append(modelFields, modelFieldView{FieldName: pb.tfFieldName, GoType: "types.String", Tag: pb.param.SnakeName, Doc: fmt.Sprintf("%s is the parent %s path parameter.", pb.tfFieldName, pb.param.SnakeName)})
		}
	}

	var readAssigns []readAssignView
	for _, fb := range readBindings {
		schemaAttrs = append(schemaAttrs, buildDataSourceFieldAttr(fb.field, typesByName, &im))
		doc := strings.TrimSpace(fb.field.Description)
		if doc == "" {
			doc = fmt.Sprintf("%s maps the %q property.", fb.tfFieldName, fb.field.JSONName)
		}
		modelFields = append(modelFields, modelFieldView{FieldName: fb.tfFieldName, GoType: fb.tfInfo.goType, Tag: fb.field.SnakeName, Doc: doc})
		readAssigns = append(readAssigns, readAssignView{
			TFField: fb.tfFieldName,
			Expr:    sdkToTFExpr(fb.field, "res."+fb.sdkRead, "zero."+fb.tfFieldName, "true", typesByName),
		})
	}

	hasGetByID := !r.IsMultiPattern && layout.pat.IDParam != nil
	var getByIDCond, getByIDArgs string
	if hasGetByID {
		var conds, args []string
		for _, pb := range layout.parentBindings {
			conds = append(conds, fmt.Sprintf("!cfg.%s.IsNull() && !cfg.%s.IsUnknown() && cfg.%s.ValueString() != \"\"", pb.tfFieldName, pb.tfFieldName, pb.tfFieldName))
			args = append(args, fmt.Sprintf("cfg.%s.ValueString()", pb.tfFieldName))
		}
		conds = append(conds, "!cfg.ID.IsNull() && !cfg.ID.IsUnknown() && cfg.ID.ValueString() != \"\"")
		args = append(args, "cfg.ID.ValueString()")
		getByIDCond = strings.Join(conds, " && ")
		getByIDArgs = strings.Join(args, ", ")
	}

	desc := strings.TrimSpace(r.Description)
	if desc == "" {
		desc = fmt.Sprintf("Reads a single %s resource.", r.Singular)
	}

	baseStd := []string{"context", "fmt"}
	if r.IsMultiPattern {
		baseStd = append(baseStd, "strings")
	}
	baseThirdParty := []string{
		"github.com/hashicorp/terraform-plugin-framework/datasource",
		"github.com/hashicorp/terraform-plugin-framework/datasource/schema",
	}

	return singularDataSourceView{
		StdImports:        mergeSortedUnique(baseStd, im.stdImports()),
		SDKImport:         sdkImport,
		ThirdPartyImports: mergeSortedUnique(baseThirdParty, im.thirdPartyImports()),
		DataSourceType:    r.PascalSingular + "DataSource",
		ModelType:         r.PascalSingular + "DataSourceModel",
		TFTypeName:        providerName + "_" + r.SnakeSingular,
		Singular:          r.Singular,
		SnakeSingular:     r.SnakeSingular,
		PascalSingular:    r.PascalSingular,
		PascalPlural:      r.PascalPlural,
		Description:       desc,
		SDKPathField:      layout.sdkPathField,
		IsMultiPattern:    r.IsMultiPattern,
		CollectionSegment: layout.pat.CollectionSegment,
		HasGetByID:        hasGetByID,
		GetByIDCond:       getByIDCond,
		GetByIDArgs:       getByIDArgs,
		ModelFields:       modelFields,
		SchemaAttrs:       schemaAttrs,
		ReadAssigns:       readAssigns,
		Hydration:         buildPathHydrationView(r, layout, "cfg"),
	}
}

func buildCollectionDataSourceView(providerName, sdkImport string, r *model.Resource, typesByName map[string]*model.NamedType) collectionDataSourceView {
	layout := buildResourceLayout(r, typesByName)
	readBindings := buildDataSourceFields(layout)
	collGoName := collectionDataSourceGoName(r)
	collSnakeName := collectionDataSourceSnakeName(r)
	im := schemaImports{typesPkg: true}

	itemAttrs := []schemaAttrView{
		{Name: "path", SchemaType: "StringAttribute", Description: fmt.Sprintf("Canonical AEP resource path of the %s.", r.Singular), Properties: []string{"Computed: true"}},
		{Name: "id", SchemaType: "StringAttribute", Description: fmt.Sprintf("Resource identifier segment of the %s.", r.Singular), Properties: []string{"Computed: true"}},
	}
	itemFields := []modelFieldView{
		{FieldName: "Path", GoType: "types.String", Tag: "path", Doc: fmt.Sprintf("Path is the canonical AEP resource path of the %s.", r.Singular)},
		{FieldName: "ID", GoType: "types.String", Tag: "id", Doc: fmt.Sprintf("ID is the resource identifier segment of the %s.", r.Singular)},
	}

	var topAttrs []schemaAttrView
	var modelFields []modelFieldView

	if r.IsMultiPattern {
		im.validator = true
		im.stringVal = true
		im.regexpPkg = true
		topAttrs = append(topAttrs, schemaAttrView{
			Name:           "parent",
			SchemaType:     "StringAttribute",
			Description:    fmt.Sprintf("Parent resource path under which to list %s.", r.Plural),
			Properties:     []string{"Required: true"},
			ValidatorsExpr: fmt.Sprintf(`[]validator.String{stringvalidator.RegexMatches(regexp.MustCompile(%q), "must match one of the supported parent resource path patterns")}`, multiPatternParentRegex(r)),
		})
		modelFields = append(modelFields, modelFieldView{FieldName: "Parent", GoType: "types.String", Tag: "parent", Doc: fmt.Sprintf("Parent is the parent resource path under which to list %s.", r.Plural)})
		itemAttrs = append(itemAttrs, schemaAttrView{Name: "parent", SchemaType: "StringAttribute", Description: fmt.Sprintf("Parent resource path of the %s.", r.Singular), Properties: []string{"Computed: true"}})
		itemFields = append(itemFields, modelFieldView{FieldName: "Parent", GoType: "types.String", Tag: "parent", Doc: fmt.Sprintf("Parent is the parent resource path of the %s.", r.Singular)})
	} else {
		for _, pb := range layout.parentBindings {
			topAttrs = append(topAttrs, schemaAttrView{
				Name:        pb.param.SnakeName,
				SchemaType:  "StringAttribute",
				Description: fmt.Sprintf("Parent %s identifier.", pb.param.SnakeName),
				Properties:  []string{"Required: true"},
			})
			modelFields = append(modelFields, modelFieldView{FieldName: pb.tfFieldName, GoType: "types.String", Tag: pb.param.SnakeName, Doc: fmt.Sprintf("%s is the parent %s path parameter.", pb.tfFieldName, pb.param.SnakeName)})
			itemAttrs = append(itemAttrs, schemaAttrView{Name: pb.param.SnakeName, SchemaType: "StringAttribute", Description: fmt.Sprintf("Parent %s identifier.", pb.param.SnakeName), Properties: []string{"Computed: true"}})
			itemFields = append(itemFields, modelFieldView{FieldName: pb.tfFieldName, GoType: "types.String", Tag: pb.param.SnakeName, Doc: fmt.Sprintf("%s is the parent %s path parameter.", pb.tfFieldName, pb.param.SnakeName)})
		}
	}

	if r.Methods.List.SupportsFilter {
		topAttrs = append(topAttrs, schemaAttrView{Name: "filter", SchemaType: "StringAttribute", Description: "CEL filter expression applied server-side.", Properties: []string{"Optional: true"}})
		modelFields = append(modelFields, modelFieldView{FieldName: "Filter", GoType: "types.String", Tag: "filter", Doc: "Filter is a server-side CEL filter expression."})
	}
	if r.Methods.List.SupportsOrderBy {
		topAttrs = append(topAttrs, schemaAttrView{Name: "order_by", SchemaType: "StringAttribute", Description: "Comma-separated list of fields to sort results by.", Properties: []string{"Optional: true"}})
		modelFields = append(modelFields, modelFieldView{FieldName: "OrderBy", GoType: "types.String", Tag: "order_by", Doc: "OrderBy specifies result sort order."})
	}
	if r.Methods.List.SupportsSkip {
		topAttrs = append(topAttrs, schemaAttrView{Name: "skip", SchemaType: "Int64Attribute", Description: "Number of leading matching results to skip.", Properties: []string{"Optional: true"}})
		modelFields = append(modelFields, modelFieldView{FieldName: "Skip", GoType: "types.Int64", Tag: "skip", Doc: "Skip specifies the number of leading matching items to skip."})
	}

	var readAssigns []readAssignView
	for _, fb := range readBindings {
		itemAttrs = append(itemAttrs, buildDataSourceFieldAttr(fb.field, typesByName, &im))
		doc := strings.TrimSpace(fb.field.Description)
		if doc == "" {
			doc = fmt.Sprintf("%s maps the %q property.", fb.tfFieldName, fb.field.JSONName)
		}
		itemFields = append(itemFields, modelFieldView{FieldName: fb.tfFieldName, GoType: fb.tfInfo.goType, Tag: fb.field.SnakeName, Doc: doc})
		readAssigns = append(readAssigns, readAssignView{
			TFField: fb.tfFieldName,
			Expr:    sdkToTFExpr(fb.field, "res."+fb.sdkRead, "zero."+fb.tfFieldName, "true", typesByName),
		})
	}

	itemType := r.PascalSingular + "ListItemModel"
	topAttrs = append(topAttrs, schemaAttrView{
		Name:              "results",
		SchemaType:        "ListNestedAttribute",
		Description:       fmt.Sprintf("List of %s returned by the API across all pages.", r.Plural),
		Properties:        []string{"Computed: true"},
		NestedObjectAttrs: itemAttrs,
	})
	modelFields = append(modelFields, modelFieldView{
		FieldName: "Results",
		GoType:    "[]" + itemType,
		Tag:       "results",
		Doc:       fmt.Sprintf("Results contains all %s returned across all pages.", r.Plural),
	})

	if r.Methods.List.HasUnreachable {
		topAttrs = append(topAttrs, schemaAttrView{
			Name:        "unreachable",
			SchemaType:  "ListAttribute",
			Description: "Resource paths that could not be reached during listing.",
			Properties:  []string{"ElementType: types.StringType", "Computed: true"},
		})
		modelFields = append(modelFields, modelFieldView{
			FieldName: "Unreachable",
			GoType:    "types.List",
			Tag:       "unreachable",
			Doc:       "Unreachable lists resource paths that could not be reached.",
		})
	}

	listCallArgs := "ctx"
	if r.IsMultiPattern {
		listCallArgs += ", cfg.Parent.ValueString()"
	} else {
		for _, pb := range layout.parentBindings {
			listCallArgs += ", cfg." + pb.tfFieldName + ".ValueString()"
		}
	}
	listCallArgs += ", params"

	baseThirdParty := []string{
		"github.com/hashicorp/terraform-plugin-framework/datasource",
		"github.com/hashicorp/terraform-plugin-framework/datasource/schema",
	}

	return collectionDataSourceView{
		StdImports:        mergeSortedUnique([]string{"context", "fmt"}, im.stdImports()),
		SDKImport:         sdkImport,
		ThirdPartyImports: mergeSortedUnique(baseThirdParty, im.thirdPartyImports()),
		DataSourceType:    collGoName + "DataSource",
		ModelType:         collGoName + "DataSourceModel",
		ItemType:          itemType,
		TFTypeName:        providerName + "_" + collSnakeName,
		Singular:          r.Singular,
		Plural:            r.Plural,
		CollectionSnake:   collSnakeName,
		PascalPlural:      r.PascalPlural,
		Description:       fmt.Sprintf("Lists %s resources (auto-paginating across all pages).", r.Plural),
		SDKPathField:      layout.sdkPathField,
		SupportsFilter:    r.Methods.List.SupportsFilter,
		SupportsOrderBy:   r.Methods.List.SupportsOrderBy,
		SupportsSkip:      r.Methods.List.SupportsSkip,
		HasUnreachable:    r.Methods.List.HasUnreachable,
		ListCallArgs:      listCallArgs,
		ModelFields:       modelFields,
		ItemFields:        itemFields,
		SchemaAttrs:       topAttrs,
		ReadAssigns:       readAssigns,
		Hydration:         buildPathHydrationView(r, layout, "item"),
	}
}
