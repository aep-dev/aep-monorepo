package terraform

import (
	"fmt"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

const (
	tfFrameworkVersion  = "v1.19.0"
	tfValidatorsVersion = "v0.19.0"
	tfTimeoutsVersion   = "v0.7.0"
	tfJSONTypesVersion  = "v0.2.0"
	tfPluginGoVersion   = "v0.31.0"
)

type goModView struct {
	ModulePath        string
	GoSDKModule       string
	FrameworkVersion  string
	JSONTypesVersion  string
	TimeoutsVersion   string
	ValidatorsVersion string
	PluginGoVersion   string
}

type goreleaserView struct {
	ProviderName string
}

type makefileView struct {
	RegistryHost      string
	RegistryNamespace string
	ProviderName      string
}

type providerExampleView struct {
	ProviderName    string
	RegistryAddress string
	ServerURL       string
}

type hclAttrExample struct {
	Name  string
	Value string
}

type hclBlockExampleView struct {
	FullName string
	Attrs    []hclAttrExample
}

type importExampleView struct {
	FullName    string
	ExamplePath string
}

type docsIndexView struct {
	ProviderName    string
	Description     string
	ProviderExample string
	ServerURL       string
	EnvPrefix       string
	AuthAttrs       []string
}

type docsResourceView struct {
	FullName     string
	ProviderName string
	Description  string
	ExampleHCL   string
	AttrDocs     []string
	ImportSH     string
}

type docsSingularDSView struct {
	FullName     string
	ProviderName string
	Description  string
	ExampleHCL   string
}

type docsCollectionDSView struct {
	FullName     string
	ProviderName string
	Description  string
	ExampleHCL   string
	Plural       string
}

type readmeView struct {
	ProviderName    string
	Description     string
	ProviderExample string
	Resources       []string
	DataSources     []string
	ModulePath      string
}

type skillResourceEntry struct {
	FullName string
	Pattern  string
}

type skillView struct {
	ProviderName      string
	RegistryAddress   string
	ServerURL         string
	EnvPrefix         string
	ResourceEntries   []skillResourceEntry
	DataSourceEntries []string
}

func buildGoModView(modulePath, goSDKModule string) goModView {
	return goModView{
		ModulePath:        modulePath,
		GoSDKModule:       goSDKModule,
		FrameworkVersion:  tfFrameworkVersion,
		JSONTypesVersion:  tfJSONTypesVersion,
		TimeoutsVersion:   tfTimeoutsVersion,
		ValidatorsVersion: tfValidatorsVersion,
		PluginGoVersion:   tfPluginGoVersion,
	}
}

func buildMakefileView(providerName, registryAddress string) makefileView {
	return makefileView{
		RegistryHost:      registryHost(registryAddress),
		RegistryNamespace: registryNamespace(registryAddress),
		ProviderName:      providerName,
	}
}

func registryHost(addr string) string {
	parts := strings.Split(addr, "/")
	if len(parts) >= 1 && parts[0] != "" {
		return parts[0]
	}
	return "registry.terraform.io"
}

func registryNamespace(addr string) string {
	parts := strings.Split(addr, "/")
	if len(parts) >= 2 && parts[1] != "" {
		return parts[1]
	}
	return "example"
}

func buildResourceExampleView(providerName string, r *model.Resource, typesByName map[string]*model.NamedType) hclBlockExampleView {
	layout := buildResourceLayout(r, typesByName)
	v := hclBlockExampleView{FullName: providerName + "_" + r.SnakeSingular}
	if r.IsMultiPattern {
		parentEx := layout.pat.ParentTemplate
		if parentEx == "" {
			parentEx = "parents/example"
		}
		v.Attrs = append(v.Attrs, hclAttrExample{Name: "parent", Value: fmt.Sprintf("%q", examplePathFromTemplate(parentEx))})
	} else {
		for _, pb := range layout.parentBindings {
			v.Attrs = append(v.Attrs, hclAttrExample{Name: pb.param.SnakeName, Value: fmt.Sprintf("%q", "example-"+strings.ReplaceAll(pb.param.SnakeName, "_", "-"))})
		}
	}
	if (r.Methods.Create != nil && r.Methods.Create.SupportsUserSettableID) || (r.Methods.Create == nil && r.Methods.Apply != nil) {
		v.Attrs = append(v.Attrs, hclAttrExample{Name: "id", Value: fmt.Sprintf("%q", "example-"+r.Singular)})
	}
	for _, fb := range layout.fields {
		if fb.field.ReadOnly || !fb.field.Required {
			continue
		}
		v.Attrs = append(v.Attrs, hclAttrExample{Name: fb.field.SnakeName, Value: exampleHCLValue(fb.field, typesByName)})
	}
	return v
}

func buildImportExampleView(providerName string, r *model.Resource) importExampleView {
	examplePath := examplePathFromTemplate(r.PrimaryPattern().Template)
	if examplePath == "" {
		examplePath = r.Plural + "/example-" + r.Singular
	}
	return importExampleView{
		FullName:    providerName + "_" + r.SnakeSingular,
		ExamplePath: examplePath,
	}
}

func buildCollectionExampleView(providerName string, r *model.Resource, typesByName map[string]*model.NamedType) hclBlockExampleView {
	layout := buildResourceLayout(r, typesByName)
	v := hclBlockExampleView{FullName: providerName + "_" + collectionDataSourceSnakeName(r)}
	if r.IsMultiPattern {
		parentEx := layout.pat.ParentTemplate
		if parentEx == "" {
			parentEx = "parents/example"
		}
		v.Attrs = append(v.Attrs, hclAttrExample{Name: "parent", Value: fmt.Sprintf("%q", examplePathFromTemplate(parentEx))})
	} else {
		for _, pb := range layout.parentBindings {
			v.Attrs = append(v.Attrs, hclAttrExample{Name: pb.param.SnakeName, Value: fmt.Sprintf("%q", "example-"+strings.ReplaceAll(pb.param.SnakeName, "_", "-"))})
		}
	}
	return v
}

func buildDocsIndexView(providerName, providerExample string, spec *model.Spec) docsIndexView {
	envPrefix := strings.ToUpper(model.ToSnakeCase(providerName))
	var authAttrs []string
	for _, s := range spec.AuthSchemes {
		switch s.Kind {
		case model.AuthKindBearer:
			authAttrs = append(authAttrs, fmt.Sprintf("`token` (String, Sensitive) Bearer token for authentication (`%s_TOKEN`).", envPrefix))
		case model.AuthKindAPIKey:
			authAttrs = append(authAttrs, fmt.Sprintf("`api_key` (String, Sensitive) API key for authentication (`%s_API_KEY`).", envPrefix))
		case model.AuthKindBasic:
			authAttrs = append(authAttrs,
				fmt.Sprintf("`username` (String) HTTP Basic username (`%s_USERNAME`).", envPrefix),
				fmt.Sprintf("`password` (String, Sensitive) HTTP Basic password (`%s_PASSWORD`).", envPrefix),
			)
		}
	}
	return docsIndexView{
		ProviderName:    providerName,
		Description:     providerDesc(spec),
		ProviderExample: providerExample,
		ServerURL:       spec.ServerURL,
		EnvPrefix:       envPrefix,
		AuthAttrs:       authAttrs,
	}
}

func buildDocsResourceView(providerName, exampleHCL, importSH string, r *model.Resource, typesByName map[string]*model.NamedType) docsResourceView {
	layout := buildResourceLayout(r, typesByName)
	desc := strings.TrimSpace(r.Description)
	if desc == "" {
		desc = fmt.Sprintf("Manages a %s resource.", r.Singular)
	}
	var attrDocs []string
	if r.IsMultiPattern {
		attrDocs = append(attrDocs, "`parent` (String, Required, ForceNew) Parent resource path.")
	} else {
		for _, pb := range layout.parentBindings {
			attrDocs = append(attrDocs, fmt.Sprintf("`%s` (String, Required, ForceNew) Parent `%s` identifier.", pb.param.SnakeName, pb.param.SnakeName))
		}
	}
	if layout.hasForceDestroy {
		attrDocs = append(attrDocs, "`force_destroy` (Boolean, Optional) Pass `?force=true` when deleting.")
	}
	for _, fb := range layout.fields {
		mode := "Optional"
		if fb.field.ReadOnly {
			mode = "Read-Only"
		} else if fb.field.Required {
			mode = "Required"
		}
		if fb.field.Immutable {
			mode += ", ForceNew"
		}
		if fb.field.WriteOnly {
			mode += ", Sensitive"
		}
		fdesc := strings.TrimSpace(fb.field.Description)
		if fdesc == "" {
			fdesc = fb.field.SnakeName
		}
		attrDocs = append(attrDocs, fmt.Sprintf("`%s` (%s) %s", fb.field.SnakeName, mode, fdesc))
	}
	return docsResourceView{
		FullName:     providerName + "_" + r.SnakeSingular,
		ProviderName: providerName,
		Description:  desc,
		ExampleHCL:   exampleHCL,
		AttrDocs:     attrDocs,
		ImportSH:     importSH,
	}
}

func buildDocsSingularDSView(providerName, exampleHCL string, r *model.Resource) docsSingularDSView {
	desc := strings.TrimSpace(r.Description)
	if desc == "" {
		desc = fmt.Sprintf("Reads a single %s resource.", r.Singular)
	}
	return docsSingularDSView{
		FullName:     providerName + "_" + r.SnakeSingular,
		ProviderName: providerName,
		Description:  desc,
		ExampleHCL:   exampleHCL,
	}
}

func buildDocsCollectionDSView(providerName, exampleHCL string, r *model.Resource) docsCollectionDSView {
	return docsCollectionDSView{
		FullName:     providerName + "_" + collectionDataSourceSnakeName(r),
		ProviderName: providerName,
		Description:  fmt.Sprintf("Lists %s resources across all pages.", r.Plural),
		ExampleHCL:   exampleHCL,
		Plural:       r.Plural,
	}
}

func buildReadmeView(providerName, modulePath, providerExample string, spec *model.Spec) readmeView {
	v := readmeView{
		ProviderName:    providerName,
		Description:     providerDesc(spec),
		ProviderExample: providerExample,
		ModulePath:      modulePath,
	}
	for _, r := range spec.Resources {
		if isManagedResource(r) {
			v.Resources = append(v.Resources, providerName+"_"+r.SnakeSingular)
		}
		if hasSingularDataSource(r) {
			v.DataSources = append(v.DataSources, "data."+providerName+"_"+r.SnakeSingular)
		}
		if hasCollectionDataSource(r) {
			v.DataSources = append(v.DataSources, "data."+providerName+"_"+collectionDataSourceSnakeName(r))
		}
	}
	return v
}

func buildSkillView(providerName, registryAddress string, spec *model.Spec) skillView {
	v := skillView{
		ProviderName:    providerName,
		RegistryAddress: registryAddress,
		ServerURL:       spec.ServerURL,
		EnvPrefix:       strings.ToUpper(model.ToSnakeCase(providerName)),
	}
	for _, r := range spec.Resources {
		if isManagedResource(r) {
			v.ResourceEntries = append(v.ResourceEntries, skillResourceEntry{
				FullName: providerName + "_" + r.SnakeSingular,
				Pattern:  r.PrimaryPattern().Template,
			})
		}
		if hasSingularDataSource(r) {
			v.DataSourceEntries = append(v.DataSourceEntries, fmt.Sprintf("`data.%s_%s` (lookup by `path` or ID attributes)", providerName, r.SnakeSingular))
		}
		if hasCollectionDataSource(r) {
			v.DataSourceEntries = append(v.DataSourceEntries, fmt.Sprintf("`data.%s_%s` (auto-paginated list exposed under `.results`)", providerName, collectionDataSourceSnakeName(r)))
		}
	}
	return v
}

func examplePathFromTemplate(tmpl string) string {
	if tmpl == "" {
		return ""
	}
	parts := strings.Split(tmpl, "/")
	for i, seg := range parts {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			name := strings.TrimSuffix(strings.TrimSuffix(seg[1:len(seg)-1], "_id"), "-id")
			parts[i] = "example-" + strings.ReplaceAll(name, "_", "-")
		}
	}
	return strings.Join(parts, "/")
}

func exampleHCLValue(f *model.Field, typesByName map[string]*model.NamedType) string {
	info := resolveTFType(f.Type, typesByName)
	switch info.kind {
	case tfKindString:
		return fmt.Sprintf("%q", "example-"+f.SnakeName)
	case tfKindInt64:
		return "1"
	case tfKindNumber:
		return "1.0"
	case tfKindBool:
		return "true"
	case tfKindJSON:
		return `jsonencode({})`
	case tfKindListPrimitive, tfKindSetPrimitive, tfKindListNested, tfKindSetNested:
		return "[]"
	case tfKindMapPrimitive, tfKindSingleNested, tfKindMapNested:
		return "{}"
	default:
		return `""`
	}
}
