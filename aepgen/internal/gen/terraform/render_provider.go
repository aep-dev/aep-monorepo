package terraform

import (
	"fmt"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

type mainView struct {
	ModulePath      string
	RegistryAddress string
}

type helpersView struct {
	SDKImport string
}

type providerTestView struct {
	ProviderName string
}

type providerView struct {
	ProviderName       string
	PascalProvider     string
	SpecName           string
	ServerURL          string
	SDKImport          string
	Description        string
	EndpointDesc       string
	TimeoutDesc        string
	MissingEndpointMsg string
	EnvEndpoint        string
	EnvTimeout         string
	HasBearer          bool
	TokenDesc          string
	EnvToken           string
	HasAPIKey          bool
	APIKeyDesc         string
	EnvAPIKey          string
	APIKeyInQuery      bool
	APIKeyParam        string
	HasBasic           bool
	UsernameDesc       string
	PasswordDesc       string
	EnvUsername        string
	EnvPassword        string
	ResourceCtors      []string
	DataSourceCtors    []string
}

func buildProviderView(providerName, sdkImport string, spec *model.Spec) providerView {
	envPrefix := strings.ToUpper(model.ToSnakeCase(providerName))
	v := providerView{
		ProviderName:       providerName,
		PascalProvider:     model.ToPascalCase(providerName),
		SpecName:           spec.Name,
		ServerURL:          spec.ServerURL,
		SDKImport:          sdkImport,
		Description:        providerDesc(spec),
		EndpointDesc:       fmt.Sprintf("API endpoint URL. Defaults to `%s` or the `%s_ENDPOINT` environment variable.", spec.ServerURL, envPrefix),
		TimeoutDesc:        fmt.Sprintf("HTTP request timeout as a Go duration (for example `30s`). Can also be set via `%s_REQUEST_TIMEOUT`.", envPrefix),
		MissingEndpointMsg: fmt.Sprintf("Configure `endpoint` in the provider block or set `%s_ENDPOINT`.", envPrefix),
		EnvEndpoint:        envPrefix + "_ENDPOINT",
		EnvTimeout:         envPrefix + "_REQUEST_TIMEOUT",
		TokenDesc:          fmt.Sprintf("Bearer token for authentication. Can also be set via `%s_TOKEN`.", envPrefix),
		EnvToken:           envPrefix + "_TOKEN",
		APIKeyDesc:         fmt.Sprintf("API key for authentication. Can also be set via `%s_API_KEY`.", envPrefix),
		EnvAPIKey:          envPrefix + "_API_KEY",
		UsernameDesc:       fmt.Sprintf("Username for HTTP Basic authentication. Can also be set via `%s_USERNAME`.", envPrefix),
		PasswordDesc:       fmt.Sprintf("Password for HTTP Basic authentication. Can also be set via `%s_PASSWORD`.", envPrefix),
		EnvUsername:        envPrefix + "_USERNAME",
		EnvPassword:        envPrefix + "_PASSWORD",
	}

	for i := range spec.AuthSchemes {
		s := &spec.AuthSchemes[i]
		switch s.Kind {
		case model.AuthKindBearer:
			v.HasBearer = true
		case model.AuthKindBasic:
			v.HasBasic = true
		case model.AuthKindAPIKey:
			if !v.HasAPIKey {
				v.HasAPIKey = true
				v.APIKeyInQuery = s.In == "query"
				v.APIKeyParam = s.ParamName
				if !v.APIKeyInQuery && v.APIKeyParam == "" {
					v.APIKeyParam = "X-API-Key"
				}
			}
		}
	}

	for _, r := range spec.Resources {
		if isManagedResource(r) {
			v.ResourceCtors = append(v.ResourceCtors, fmt.Sprintf("New%sResource", r.PascalSingular))
		}
		if hasSingularDataSource(r) {
			v.DataSourceCtors = append(v.DataSourceCtors, fmt.Sprintf("New%sDataSource", r.PascalSingular))
		}
		if hasCollectionDataSource(r) {
			v.DataSourceCtors = append(v.DataSourceCtors, fmt.Sprintf("New%sDataSource", collectionDataSourceGoName(r)))
		}
	}
	return v
}

func providerDesc(spec *model.Spec) string {
	if spec.Description != "" {
		return spec.Description
	}
	return fmt.Sprintf("Terraform provider for the %s AEP API.", spec.Name)
}
