package githubadapter

import (
	"fmt"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
)

// BuildAPI returns the AEP resource model for the GitHub adapter.
// Hierarchy: owners/{owner_id}/repos/{repo_id}/{labels|issues}/{id}.
func BuildAPI(serverURL string) (*api.API, error) {
	a := &api.API{
		Name:      "github-aep-adapter",
		ServerURL: serverURL,
		Resources: map[string]*api.Resource{},
	}

	owner := &api.Resource{
		Singular: "owner",
		Plural:   "owners",
		API:      a,
		Schema: &openapi.Schema{
			Type:        "object",
			Description: "A GitHub user or organization.",
			Properties: map[string]openapi.Schema{
				"path":  {Type: "string", Description: "Canonical AEP resource path (owners/{owner_id}).", ReadOnly: true},
				"id":    {Type: "string", Description: "GitHub login handle.", ReadOnly: true},
				"login": {Type: "string", Description: "GitHub login handle.", ReadOnly: true},
				"name":  {Type: "string", Description: "Display name."},
				"type":  {Type: "string", Description: "Account type (User or Organization).", ReadOnly: true},
			},
		},
		Methods: api.Methods{
			Get: &api.GetMethod{},
		},
	}

	repo := &api.Resource{
		Singular: "repo",
		Plural:   "repos",
		Parents:  []string{"owner"},
		API:      a,
		Schema: &openapi.Schema{
			Type:        "object",
			Description: "A GitHub repository belonging to an owner.",
			Properties: map[string]openapi.Schema{
				"path":        {Type: "string", Description: "Canonical AEP resource path (owners/{owner_id}/repos/{repo_id}).", ReadOnly: true},
				"id":          {Type: "string", Description: "Repository name.", ReadOnly: true},
				"name":        {Type: "string", Description: "Repository name."},
				"full_name":   {Type: "string", Description: "Full owner/repo name.", ReadOnly: true},
				"description": {Type: "string", Description: "Repository description."},
				"private":     {Type: "boolean", Description: "Whether the repository is private."},
			},
		},
		Methods: api.Methods{
			Get:  &api.GetMethod{},
			List: &api.ListMethod{},
		},
	}

	label := &api.Resource{
		Singular: "label",
		Plural:   "labels",
		Parents:  []string{"repo"},
		API:      a,
		Schema: &openapi.Schema{
			Type:        "object",
			Description: "A GitHub label in a repository.",
			Properties: map[string]openapi.Schema{
				"path":        {Type: "string", Description: "Canonical AEP resource path (owners/{owner_id}/repos/{repo_id}/labels/{label_id}).", ReadOnly: true},
				"id":          {Type: "string", Description: "Label name (user-settable resource ID)."},
				"name":        {Type: "string", Description: "Label display name (matches id)."},
				"color":       {Type: "string", Description: "6-character hex color code without leading '#' (e.g. 'fbca04')."},
				"description": {Type: "string", Description: "Short description of the label."},
			},
		},
		Methods: api.Methods{
			Get:    &api.GetMethod{},
			List:   &api.ListMethod{},
			Create: &api.CreateMethod{SupportsUserSettableCreate: true},
			Update: &api.UpdateMethod{},
			Delete: &api.DeleteMethod{},
		},
	}

	issue := &api.Resource{
		Singular: "issue",
		Plural:   "issues",
		Parents:  []string{"repo"},
		API:      a,
		Schema: &openapi.Schema{
			Type:        "object",
			Description: "A GitHub issue in a repository (pull requests are excluded).",
			Required:    []string{"title"},
			Properties: map[string]openapi.Schema{
				"path":   {Type: "string", Description: "Canonical AEP resource path (owners/{owner_id}/repos/{repo_id}/issues/{issue_id}).", ReadOnly: true},
				"id":     {Type: "string", Description: "Server-assigned issue number as a string.", ReadOnly: true},
				"number": {Type: "integer", Description: "Server-assigned numeric issue number.", ReadOnly: true},
				"title":  {Type: "string", Description: "Issue title."},
				"body":   {Type: "string", Description: "Issue markdown body."},
				"state":  {Type: "string", Description: "Issue state: 'open' or 'closed'."},
				"labels": {
					Type:        "array",
					Description: "List of label names attached to this issue.",
					Items:       &openapi.Schema{Type: "string"},
				},
			},
		},
		Methods: api.Methods{
			Get:    &api.GetMethod{},
			List:   &api.ListMethod{},
			Create: &api.CreateMethod{SupportsUserSettableCreate: false},
			Update: &api.UpdateMethod{},
		},
		CustomMethods: []*api.CustomMethod{
			{
				Name:   "close",
				Method: "POST",
				Request: &openapi.Schema{
					Type:       "object",
					Properties: map[string]openapi.Schema{},
				},
				Response: &openapi.Schema{
					Ref: "#/components/schemas/issue",
				},
			},
			{
				Name:   "reopen",
				Method: "POST",
				Request: &openapi.Schema{
					Type:       "object",
					Properties: map[string]openapi.Schema{},
				},
				Response: &openapi.Schema{
					Ref: "#/components/schemas/issue",
				},
			},
		},
	}

	a.Resources["owner"] = owner
	a.Resources["repo"] = repo
	a.Resources["label"] = label
	a.Resources["issue"] = issue

	if err := api.AddImplicitFieldsAndValidate(a); err != nil {
		return nil, fmt.Errorf("validate github adapter AEP API: %w", err)
	}
	return a, nil
}

// BuildOpenAPIBytes renders the AEP-compliant OpenAPI 3.1 JSON specification.
func BuildOpenAPIBytes(serverURL string) ([]byte, error) {
	a, err := BuildAPI(serverURL)
	if err != nil {
		return nil, err
	}
	return a.ConvertToOpenAPIBytes()
}
