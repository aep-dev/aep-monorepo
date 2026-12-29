package githubadapter

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
)

// BlindedAEPAdapter exposes the exact same GitHub REST API v3 upstream as
// BlindedNonAEPAdapter, using the exact same blinded domain nouns ("CodeVault":
// orgs/{org_id}/workspaces/{workspace_id}/{tags|tickets}/{id}), but following
// strict AEP conventions (OpenAPI 3.1 generated via aep-lib-go, results +
// next_page_token envelopes, flattened tag strings, change requests excluded,
// state=all default, :close/:reopen custom methods, RFC 7807 errors).
type BlindedAEPAdapter struct {
	inner *Adapter
}

// NewBlindedAEP constructs a blinded AEP adapter over upstreamURL.
func NewBlindedAEP(upstreamURL, baseURL string, httpClient *http.Client) *BlindedAEPAdapter {
	return &BlindedAEPAdapter{
		inner: New(upstreamURL, baseURL, httpClient),
	}
}

// Handler returns the http.Handler serving the blinded AEP API and /openapi.json.
func (a *BlindedAEPAdapter) Handler() http.Handler {
	return http.HandlerFunc(a.serveHTTP)
}

// BuildBlindedAEPAPI constructs the aep-lib-go API model for the blinded CodeVault resources.
func BuildBlindedAEPAPI(serverURL string) (*api.API, error) {
	m := &api.API{
		Name:      "codevault-aep-api",
		ServerURL: serverURL,
		Resources: map[string]*api.Resource{},
	}

	org := &api.Resource{
		Singular: "org",
		Plural:   "orgs",
		API:      m,
		Schema: &openapi.Schema{
			Type:        "object",
			Description: "A CodeVault organization or user account.",
			Properties: map[string]openapi.Schema{
				"path":  {Type: "string", Description: "Canonical AEP resource path (orgs/{org_id}).", ReadOnly: true},
				"id":    {Type: "string", Description: "Organization handle.", ReadOnly: true},
				"login": {Type: "string", Description: "Organization handle.", ReadOnly: true},
				"name":  {Type: "string", Description: "Display name."},
				"type":  {Type: "string", Description: "Account type (User or Organization).", ReadOnly: true},
			},
		},
		Methods: api.Methods{
			Get: &api.GetMethod{},
		},
	}

	workspace := &api.Resource{
		Singular: "workspace",
		Plural:   "workspaces",
		Parents:  []string{"org"},
		API:      m,
		Schema: &openapi.Schema{
			Type:        "object",
			Description: "A CodeVault workspace belonging to an organization.",
			Properties: map[string]openapi.Schema{
				"path":        {Type: "string", Description: "Canonical AEP resource path (orgs/{org_id}/workspaces/{workspace_id}).", ReadOnly: true},
				"id":          {Type: "string", Description: "Workspace name.", ReadOnly: true},
				"name":        {Type: "string", Description: "Workspace name."},
				"full_name":   {Type: "string", Description: "Full org/workspace name.", ReadOnly: true},
				"description": {Type: "string", Description: "Workspace description."},
				"private":     {Type: "boolean", Description: "Whether the workspace is private."},
			},
		},
		Methods: api.Methods{
			Get:  &api.GetMethod{},
			List: &api.ListMethod{},
		},
	}

	tag := &api.Resource{
		Singular: "tag",
		Plural:   "tags",
		Parents:  []string{"workspace"},
		API:      m,
		Schema: &openapi.Schema{
			Type:        "object",
			Description: "A tag in a CodeVault workspace.",
			Properties: map[string]openapi.Schema{
				"path":        {Type: "string", Description: "Canonical AEP resource path (orgs/{org_id}/workspaces/{workspace_id}/tags/{tag_id}).", ReadOnly: true},
				"id":          {Type: "string", Description: "Tag name (user-settable resource ID)."},
				"name":        {Type: "string", Description: "Tag display name (matches id)."},
				"color":       {Type: "string", Description: "6-character hex color code without leading '#'."},
				"description": {Type: "string", Description: "Short description of the tag."},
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

	ticket := &api.Resource{
		Singular: "ticket",
		Plural:   "tickets",
		Parents:  []string{"workspace"},
		API:      m,
		Schema: &openapi.Schema{
			Type:        "object",
			Description: "A ticket in a CodeVault workspace (change requests are excluded).",
			Required:    []string{"title"},
			Properties: map[string]openapi.Schema{
				"path":   {Type: "string", Description: "Canonical AEP resource path (orgs/{org_id}/workspaces/{workspace_id}/tickets/{ticket_id}).", ReadOnly: true},
				"id":     {Type: "string", Description: "Server-assigned ticket number as a string.", ReadOnly: true},
				"number": {Type: "integer", Description: "Server-assigned numeric ticket number.", ReadOnly: true},
				"title":  {Type: "string", Description: "Ticket title."},
				"body":   {Type: "string", Description: "Ticket markdown body."},
				"state":  {Type: "string", Description: "Ticket state: 'open' or 'closed'."},
				"tags": {
					Type:        "array",
					Description: "List of tag names attached to this ticket.",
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
				Name:     "close",
				Method:   "POST",
				Request:  &openapi.Schema{Type: "object", Properties: map[string]openapi.Schema{}},
				Response: &openapi.Schema{Ref: "#/components/schemas/ticket"},
			},
			{
				Name:     "reopen",
				Method:   "POST",
				Request:  &openapi.Schema{Type: "object", Properties: map[string]openapi.Schema{}},
				Response: &openapi.Schema{Ref: "#/components/schemas/ticket"},
			},
		},
	}

	m.Resources["org"] = org
	m.Resources["workspace"] = workspace
	m.Resources["tag"] = tag
	m.Resources["ticket"] = ticket

	if err := api.AddImplicitFieldsAndValidate(m); err != nil {
		return nil, fmt.Errorf("validate blinded AEP API: %w", err)
	}
	return m, nil
}

// BuildBlindedAEPOpenAPIBytes renders the blinded AEP OpenAPI 3.1 JSON specification.
func BuildBlindedAEPOpenAPIBytes(serverURL string) ([]byte, error) {
	m, err := BuildBlindedAEPAPI(serverURL)
	if err != nil {
		return nil, err
	}
	return m.ConvertToOpenAPIBytes()
}

func (a *BlindedAEPAdapter) serveHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "" {
		path = "/"
	}
	if path == "/openapi.json" && r.Method == http.MethodGet {
		base := a.inner.BaseURL
		if base == "" {
			base = "http://" + r.Host
		}
		b, err := BuildBlindedAEPOpenAPIBytes(base)
		if err != nil {
			writeAEPError(w, http.StatusInternalServerError, "Internal Error", err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)
		return
	}

	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) < 2 || parts[0] != "orgs" {
		writeAEPError(w, http.StatusNotFound, "Not Found", "resource path not found")
		return
	}

	org := parts[1]
	if len(parts) == 2 && r.Method == http.MethodGet {
		a.handleGetOrg(w, r, org)
		return
	}
	if len(parts) >= 3 && parts[2] == "workspaces" {
		if len(parts) == 3 && r.Method == http.MethodGet {
			a.handleListWorkspaces(w, r, org)
			return
		}
		if len(parts) == 4 && r.Method == http.MethodGet {
			a.handleGetWorkspace(w, r, org, parts[3])
			return
		}
		if len(parts) >= 5 {
			ws := parts[3]
			switch parts[4] {
			case "tags":
				a.routeTags(w, r, org, ws, parts[5:])
				return
			case "tickets":
				a.routeTickets(w, r, org, ws, parts[5:])
				return
			}
		}
	}
	writeAEPError(w, http.StatusNotFound, "Not Found", "resource path not found")
}

func (a *BlindedAEPAdapter) handleGetOrg(w http.ResponseWriter, r *http.Request, org string) {
	status, body, _, err := a.inner.upstreamDo(r, http.MethodGet, "/users/"+url.PathEscape(org), nil)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", "invalid upstream json")
		return
	}
	login := stringField(raw, "login")
	if login == "" {
		login = org
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":  "orgs/" + login,
		"id":    login,
		"login": login,
		"name":  stringField(raw, "name"),
		"type":  stringField(raw, "type"),
	})
}

func (a *BlindedAEPAdapter) handleListWorkspaces(w http.ResponseWriter, r *http.Request, org string) {
	page, perPage, err := decodeAEPPagination(r)
	if err != nil {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", err.Error())
		return
	}
	upPath := fmt.Sprintf("/users/%s/repos?per_page=%d&page=%d", url.PathEscape(org), perPage, page)
	status, body, hdr, err := a.inner.upstreamDo(r, http.MethodGet, upPath, nil)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	var items []map[string]any
	if err := json.Unmarshal(body, &items); err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", "invalid upstream json")
		return
	}
	results := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		results = append(results, toBlindedWorkspace(org, raw))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"results":         results,
		"next_page_token": extractNextPageToken(hdr.Get("Link")),
	})
}

func (a *BlindedAEPAdapter) handleGetWorkspace(w http.ResponseWriter, r *http.Request, org, ws string) {
	upPath := fmt.Sprintf("/repos/%s/%s", url.PathEscape(org), url.PathEscape(ws))
	status, body, _, err := a.inner.upstreamDo(r, http.MethodGet, upPath, nil)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", "invalid upstream json")
		return
	}
	writeJSON(w, http.StatusOK, toBlindedWorkspace(org, raw))
}

func (a *BlindedAEPAdapter) routeTags(w http.ResponseWriter, r *http.Request, org, ws string, tail []string) {
	if len(tail) == 0 {
		switch r.Method {
		case http.MethodGet:
			a.handleListTags(w, r, org, ws)
		case http.MethodPost:
			a.handleCreateTag(w, r, org, ws)
		default:
			writeAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed", "unsupported method on tags collection")
		}
		return
	}
	if len(tail) == 1 {
		tagID, _ := url.PathUnescape(tail[0])
		switch r.Method {
		case http.MethodGet:
			a.handleGetTag(w, r, org, ws, tagID)
		case http.MethodPatch:
			a.handleUpdateTag(w, r, org, ws, tagID)
		case http.MethodDelete:
			a.inner.handleDeleteLabel(w, r, org, ws, tagID)
		default:
			writeAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed", "unsupported method on tag resource")
		}
		return
	}
	writeAEPError(w, http.StatusNotFound, "Not Found", "invalid tag path")
}

func (a *BlindedAEPAdapter) handleListTags(w http.ResponseWriter, r *http.Request, org, ws string) {
	page, perPage, err := decodeAEPPagination(r)
	if err != nil {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", err.Error())
		return
	}
	upPath := fmt.Sprintf("/repos/%s/%s/labels?per_page=%d&page=%d", url.PathEscape(org), url.PathEscape(ws), perPage, page)
	status, body, hdr, err := a.inner.upstreamDo(r, http.MethodGet, upPath, nil)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	var items []map[string]any
	if err := json.Unmarshal(body, &items); err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", "invalid upstream json")
		return
	}
	results := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		results = append(results, toBlindedTag(org, ws, raw))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"results":         results,
		"next_page_token": extractNextPageToken(hdr.Get("Link")),
	})
}

func (a *BlindedAEPAdapter) handleGetTag(w http.ResponseWriter, r *http.Request, org, ws, tagID string) {
	upPath := fmt.Sprintf("/repos/%s/%s/labels/%s", url.PathEscape(org), url.PathEscape(ws), url.PathEscape(tagID))
	status, body, _, err := a.inner.upstreamDo(r, http.MethodGet, upPath, nil)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", "invalid upstream json")
		return
	}
	writeJSON(w, http.StatusOK, toBlindedTag(org, ws, raw))
}

func (a *BlindedAEPAdapter) handleCreateTag(w http.ResponseWriter, r *http.Request, org, ws string) {
	var in map[string]any
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", "invalid JSON request body")
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("id"))
	if name == "" {
		name = strings.TrimSpace(stringField(in, "id"))
	}
	if name == "" {
		name = strings.TrimSpace(stringField(in, "name"))
	}
	if name == "" {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", "tag id or name is required")
		return
	}
	payload := map[string]any{
		"name":        name,
		"color":       strings.TrimPrefix(stringField(in, "color"), "#"),
		"description": stringField(in, "description"),
	}
	upPath := fmt.Sprintf("/repos/%s/%s/labels", url.PathEscape(org), url.PathEscape(ws))
	status, body, _, err := a.inner.upstreamDo(r, http.MethodPost, upPath, payload)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", "invalid upstream json")
		return
	}
	writeJSON(w, http.StatusCreated, toBlindedTag(org, ws, raw))
}

func (a *BlindedAEPAdapter) handleUpdateTag(w http.ResponseWriter, r *http.Request, org, ws, tagID string) {
	var in map[string]any
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", "invalid JSON request body")
		return
	}
	payload := map[string]any{}
	if v, ok := in["color"].(string); ok {
		payload["color"] = strings.TrimPrefix(v, "#")
	}
	if v, ok := in["description"].(string); ok {
		payload["description"] = v
	}
	if v, ok := in["name"].(string); ok && v != "" && v != tagID {
		payload["new_name"] = v
	}
	upPath := fmt.Sprintf("/repos/%s/%s/labels/%s", url.PathEscape(org), url.PathEscape(ws), url.PathEscape(tagID))
	status, body, _, err := a.inner.upstreamDo(r, http.MethodPatch, upPath, payload)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", "invalid upstream json")
		return
	}
	writeJSON(w, http.StatusOK, toBlindedTag(org, ws, raw))
}

func (a *BlindedAEPAdapter) routeTickets(w http.ResponseWriter, r *http.Request, org, ws string, tail []string) {
	if len(tail) == 0 {
		switch r.Method {
		case http.MethodGet:
			a.handleListTickets(w, r, org, ws)
		case http.MethodPost:
			a.handleCreateTicket(w, r, org, ws)
		default:
			writeAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed", "unsupported method on tickets collection")
		}
		return
	}
	if len(tail) == 1 {
		seg := tail[0]
		if idx := strings.IndexByte(seg, ':'); idx != -1 {
			ticketID := seg[:idx]
			action := seg[idx+1:]
			if r.Method != http.MethodPost {
				writeAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed", "custom methods require POST")
				return
			}
			switch action {
			case "close":
				a.patchTicket(w, r, org, ws, ticketID, map[string]any{"state": "closed"})
			case "reopen":
				a.patchTicket(w, r, org, ws, ticketID, map[string]any{"state": "open"})
			default:
				writeAEPError(w, http.StatusNotFound, "Not Found", "unknown custom method: "+action)
			}
			return
		}
		switch r.Method {
		case http.MethodGet:
			a.handleGetTicket(w, r, org, ws, seg)
		case http.MethodPatch:
			a.handleUpdateTicket(w, r, org, ws, seg)
		default:
			writeAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed", "unsupported method on ticket resource")
		}
		return
	}
	writeAEPError(w, http.StatusNotFound, "Not Found", "invalid ticket path")
}

func (a *BlindedAEPAdapter) handleListTickets(w http.ResponseWriter, r *http.Request, org, ws string) {
	page, perPage, err := decodeAEPPagination(r)
	if err != nil {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", err.Error())
		return
	}
	upPath := fmt.Sprintf("/repos/%s/%s/issues?state=all&per_page=%d&page=%d", url.PathEscape(org), url.PathEscape(ws), perPage, page)
	status, body, hdr, err := a.inner.upstreamDo(r, http.MethodGet, upPath, nil)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	var items []map[string]any
	if err := json.Unmarshal(body, &items); err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", "invalid upstream json")
		return
	}
	results := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		if _, isPR := raw["pull_request"]; isPR {
			continue
		}
		results = append(results, toBlindedTicket(org, ws, raw))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"results":         results,
		"next_page_token": extractNextPageToken(hdr.Get("Link")),
	})
}

func (a *BlindedAEPAdapter) handleGetTicket(w http.ResponseWriter, r *http.Request, org, ws, ticketID string) {
	upPath := fmt.Sprintf("/repos/%s/%s/issues/%s", url.PathEscape(org), url.PathEscape(ws), url.PathEscape(ticketID))
	status, body, _, err := a.inner.upstreamDo(r, http.MethodGet, upPath, nil)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", "invalid upstream json")
		return
	}
	if _, isPR := raw["pull_request"]; isPR {
		writeAEPError(w, http.StatusNotFound, "Not Found", "ticket not found")
		return
	}
	writeJSON(w, http.StatusOK, toBlindedTicket(org, ws, raw))
}

func (a *BlindedAEPAdapter) handleCreateTicket(w http.ResponseWriter, r *http.Request, org, ws string) {
	var in map[string]any
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", "invalid JSON request body")
		return
	}
	title := strings.TrimSpace(stringField(in, "title"))
	if title == "" {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", "title is required")
		return
	}
	payload := map[string]any{"title": title}
	if b, ok := in["body"].(string); ok {
		payload["body"] = b
	}
	if tags, ok := normalizeLabelList(in["tags"]); ok {
		payload["labels"] = tags
	}
	upPath := fmt.Sprintf("/repos/%s/%s/issues", url.PathEscape(org), url.PathEscape(ws))
	status, body, _, err := a.inner.upstreamDo(r, http.MethodPost, upPath, payload)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", "invalid upstream json")
		return
	}
	writeJSON(w, http.StatusCreated, toBlindedTicket(org, ws, raw))
}

func (a *BlindedAEPAdapter) handleUpdateTicket(w http.ResponseWriter, r *http.Request, org, ws, ticketID string) {
	var in map[string]any
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", "invalid JSON request body")
		return
	}
	payload := map[string]any{}
	if v, ok := in["title"].(string); ok {
		payload["title"] = v
	}
	if v, ok := in["body"].(string); ok {
		payload["body"] = v
	}
	if v, ok := in["state"].(string); ok {
		payload["state"] = v
	}
	if tags, ok := normalizeLabelList(in["tags"]); ok {
		payload["labels"] = tags
	}
	a.patchTicket(w, r, org, ws, ticketID, payload)
}

func (a *BlindedAEPAdapter) patchTicket(w http.ResponseWriter, r *http.Request, org, ws, ticketID string, payload map[string]any) {
	upPath := fmt.Sprintf("/repos/%s/%s/issues/%s", url.PathEscape(org), url.PathEscape(ws), url.PathEscape(ticketID))
	status, body, _, err := a.inner.upstreamDo(r, http.MethodPatch, upPath, payload)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", "invalid upstream json")
		return
	}
	writeJSON(w, http.StatusOK, toBlindedTicket(org, ws, raw))
}

func toBlindedWorkspace(org string, raw map[string]any) map[string]any {
	name := stringField(raw, "name")
	priv, _ := raw["private"].(bool)
	return map[string]any{
		"path":        fmt.Sprintf("orgs/%s/workspaces/%s", org, name),
		"id":          name,
		"name":        name,
		"full_name":   stringField(raw, "full_name"),
		"description": stringField(raw, "description"),
		"private":     priv,
	}
}

func toBlindedTag(org, ws string, raw map[string]any) map[string]any {
	name := stringField(raw, "name")
	return map[string]any{
		"path":        fmt.Sprintf("orgs/%s/workspaces/%s/tags/%s", org, ws, name),
		"id":          name,
		"name":        name,
		"color":       stringField(raw, "color"),
		"description": stringField(raw, "description"),
	}
}

func toBlindedTicket(org, ws string, raw map[string]any) map[string]any {
	num := intField(raw, "number")
	idStr := strconv.Itoa(num)
	tags := make([]string, 0)
	if rawLabels, ok := raw["labels"].([]any); ok {
		for _, item := range rawLabels {
			switch v := item.(type) {
			case string:
				tags = append(tags, v)
			case map[string]any:
				if n := stringField(v, "name"); n != "" {
					tags = append(tags, n)
				}
			}
		}
	}
	return map[string]any{
		"path":   fmt.Sprintf("orgs/%s/workspaces/%s/tickets/%s", org, ws, idStr),
		"id":     idStr,
		"number": num,
		"title":  stringField(raw, "title"),
		"body":   stringField(raw, "body"),
		"state":  stringField(raw, "state"),
		"tags":   tags,
	}
}
