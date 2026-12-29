package githubadapter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// BlindedNonAEPAdapter is a 1:1 non-AEP passthrough over GitHub REST API v3
// that preserves every GitHub REST quirk (raw JSON arrays, Link header
// pagination, per_page/page, state=open default, change requests mixed into
// tickets, nested tag objects, 422 duplicate errors, non-hierarchical URLs)
// while blinding the domain nouns ("CodeVault": accounts/projects/workspaces/
// tickets/tags) to eliminate LLM pre-training memorization of GitHub URLs.
type BlindedNonAEPAdapter struct {
	UpstreamURL string
	BaseURL     string
	HTTPClient  *http.Client
}

// NewBlindedNonAEP constructs a blinded non-AEP passthrough adapter over upstreamURL.
func NewBlindedNonAEP(upstreamURL, baseURL string, httpClient *http.Client) *BlindedNonAEPAdapter {
	if upstreamURL == "" {
		upstreamURL = defaultUpstreamURL
	}
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	return &BlindedNonAEPAdapter{
		UpstreamURL: strings.TrimRight(upstreamURL, "/"),
		BaseURL:     strings.TrimRight(baseURL, "/"),
		HTTPClient:  httpClient,
	}
}

// Handler returns the http.Handler serving the blinded non-AEP API and /openapi.json.
func (a *BlindedNonAEPAdapter) Handler() http.Handler {
	return http.HandlerFunc(a.serveHTTP)
}

func (a *BlindedNonAEPAdapter) serveHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "" {
		path = "/"
	}
	if path == "/openapi.json" && r.Method == http.MethodGet {
		a.handleOpenAPI(w, r)
		return
	}

	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")

	// /accounts/{account} and /accounts/{account}/workspaces
	if len(parts) >= 2 && parts[0] == "accounts" {
		account := parts[1]
		if len(parts) == 2 && r.Method == http.MethodGet {
			a.proxyJSON(w, r, http.MethodGet, "/users/"+url.PathEscape(account), nil, nil)
			return
		}
		if len(parts) == 3 && parts[2] == "workspaces" && r.Method == http.MethodGet {
			q := r.URL.RawQuery
			up := "/users/" + url.PathEscape(account) + "/repos"
			if q != "" {
				up += "?" + q
			}
			a.proxyJSON(w, r, http.MethodGet, up, nil, nil)
			return
		}
	}

	// /projects/{org}/{workspace}...
	if len(parts) >= 3 && parts[0] == "projects" {
		org, ws := parts[1], parts[2]
		if len(parts) == 3 && r.Method == http.MethodGet {
			a.proxyJSON(w, r, http.MethodGet, fmt.Sprintf("/repos/%s/%s", url.PathEscape(org), url.PathEscape(ws)), nil, nil)
			return
		}
		if len(parts) >= 4 && parts[3] == "tags" {
			a.routeTags(w, r, org, ws, parts[4:])
			return
		}
		if len(parts) >= 4 && parts[3] == "tickets" {
			a.routeTickets(w, r, org, ws, parts[4:])
			return
		}
	}

	writeBlindedNonAEPError(w, http.StatusNotFound, "Not Found")
}

func (a *BlindedNonAEPAdapter) routeTags(w http.ResponseWriter, r *http.Request, org, ws string, tail []string) {
	base := fmt.Sprintf("/repos/%s/%s/labels", url.PathEscape(org), url.PathEscape(ws))
	if len(tail) == 0 {
		switch r.Method {
		case http.MethodGet:
			up := base
			if r.URL.RawQuery != "" {
				up += "?" + r.URL.RawQuery
			}
			a.proxyJSON(w, r, http.MethodGet, up, nil, nil)
		case http.MethodPost:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				writeBlindedNonAEPError(w, http.StatusBadRequest, "Problems parsing JSON")
				return
			}
			a.proxyJSON(w, r, http.MethodPost, base, body, nil)
		default:
			writeBlindedNonAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed")
		}
		return
	}
	if len(tail) == 1 {
		name, _ := url.PathUnescape(tail[0])
		up := base + "/" + url.PathEscape(name)
		switch r.Method {
		case http.MethodGet:
			a.proxyJSON(w, r, http.MethodGet, up, nil, nil)
		case http.MethodPatch:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				writeBlindedNonAEPError(w, http.StatusBadRequest, "Problems parsing JSON")
				return
			}
			a.proxyJSON(w, r, http.MethodPatch, up, body, nil)
		case http.MethodDelete:
			a.proxyJSON(w, r, http.MethodDelete, up, nil, nil)
		default:
			writeBlindedNonAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed")
		}
		return
	}
	writeBlindedNonAEPError(w, http.StatusNotFound, "Not Found")
}

func (a *BlindedNonAEPAdapter) routeTickets(w http.ResponseWriter, r *http.Request, org, ws string, tail []string) {
	base := fmt.Sprintf("/repos/%s/%s/issues", url.PathEscape(org), url.PathEscape(ws))
	if len(tail) == 0 {
		switch r.Method {
		case http.MethodGet:
			// Translate query parameter `tags` -> upstream `labels` while preserving state=open default, page, per_page.
			q := r.URL.Query()
			if tags := q.Get("tags"); tags != "" {
				q.Set("labels", tags)
				q.Del("tags")
			}
			up := base
			if enc := q.Encode(); enc != "" {
				up += "?" + enc
			}
			a.proxyJSON(w, r, http.MethodGet, up, nil, transformTicketsArrayResponse)
		case http.MethodPost:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				writeBlindedNonAEPError(w, http.StatusBadRequest, "Problems parsing JSON")
				return
			}
			rewritten := rewriteTicketRequestKeys(body)
			a.proxyJSON(w, r, http.MethodPost, base, rewritten, transformTicketObjectResponse)
		default:
			writeBlindedNonAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed")
		}
		return
	}
	if len(tail) == 1 {
		up := base + "/" + url.PathEscape(tail[0])
		switch r.Method {
		case http.MethodGet:
			a.proxyJSON(w, r, http.MethodGet, up, nil, transformTicketObjectResponse)
		case http.MethodPatch:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				writeBlindedNonAEPError(w, http.StatusBadRequest, "Problems parsing JSON")
				return
			}
			rewritten := rewriteTicketRequestKeys(body)
			a.proxyJSON(w, r, http.MethodPatch, up, rewritten, transformTicketObjectResponse)
		default:
			writeBlindedNonAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed")
		}
		return
	}
	writeBlindedNonAEPError(w, http.StatusNotFound, "Not Found")
}

func (a *BlindedNonAEPAdapter) proxyJSON(
	w http.ResponseWriter,
	inReq *http.Request,
	method, upPath string,
	reqBody []byte,
	transform func([]byte) []byte,
) {
	var bodyReader io.Reader
	if reqBody != nil {
		bodyReader = bytes.NewReader(reqBody)
	}
	req, err := http.NewRequestWithContext(inReq.Context(), method, a.UpstreamURL+upPath, bodyReader)
	if err != nil {
		writeBlindedNonAEPError(w, http.StatusBadGateway, err.Error())
		return
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth := inReq.Header.Get("Authorization"); auth != "" {
		req.Header.Set("Authorization", auth)
	}

	resp, err := a.HTTPClient.Do(req)
	if err != nil {
		writeBlindedNonAEPError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		writeBlindedNonAEPError(w, http.StatusBadGateway, err.Error())
		return
	}

	// Rewrite upstream Link header URLs into CodeVault blinded URLs while preserving RFC 5988 format.
	if link := resp.Header.Get("Link"); link != "" {
		w.Header().Set("Link", a.rewriteLinkHeader(link, inReq))
	}

	if resp.StatusCode == http.StatusNoContent {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if resp.StatusCode/100 != 2 {
		respBytes = blindErrorPayload(respBytes)
	} else if transform != nil {
		respBytes = transform(respBytes)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBytes)
}

func (a *BlindedNonAEPAdapter) rewriteLinkHeader(link string, r *http.Request) string {
	base := a.BaseURL
	if base == "" {
		base = "http://" + r.Host
	}
	out := strings.ReplaceAll(link, a.UpstreamURL, base)
	out = strings.ReplaceAll(out, "/repos/", "/projects/")
	out = strings.ReplaceAll(out, "/labels", "/tags")
	out = strings.ReplaceAll(out, "/issues", "/tickets")
	out = strings.ReplaceAll(out, "/users/", "/accounts/")
	return out
}

func rewriteTicketRequestKeys(body []byte) []byte {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return body
	}
	if tags, ok := m["tags"]; ok {
		m["labels"] = tags
		delete(m, "tags")
	}
	out, err := json.Marshal(m)
	if err != nil {
		return body
	}
	return out
}

func transformTicketMap(m map[string]any) map[string]any {
	if labels, ok := m["labels"]; ok {
		m["tags"] = labels
		delete(m, "labels")
	}
	if pr, ok := m["pull_request"]; ok {
		if prMap, ok := pr.(map[string]any); ok {
			if u, ok := prMap["url"].(string); ok {
				prMap["url"] = strings.ReplaceAll(strings.ReplaceAll(u, "/repos/", "/projects/"), "/pulls/", "/changes/")
			}
		}
		m["change_request"] = pr
		delete(m, "pull_request")
	}
	return m
}

func transformTicketObjectResponse(body []byte) []byte {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return body
	}
	out, err := json.Marshal(transformTicketMap(m))
	if err != nil {
		return body
	}
	return out
}

func transformTicketsArrayResponse(body []byte) []byte {
	var arr []map[string]any
	if err := json.Unmarshal(body, &arr); err != nil {
		return body
	}
	for i := range arr {
		arr[i] = transformTicketMap(arr[i])
	}
	out, err := json.Marshal(arr)
	if err != nil {
		return body
	}
	return out
}

func blindErrorPayload(body []byte) []byte {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return body
	}
	if _, ok := m["documentation_url"]; ok {
		m["documentation_url"] = "https://docs.codevault.example/rest"
	}
	if errs, ok := m["errors"].([]any); ok {
		for _, item := range errs {
			if em, ok := item.(map[string]any); ok {
				switch em["resource"] {
				case "Label":
					em["resource"] = "Tag"
				case "Issue":
					em["resource"] = "Ticket"
				}
			}
		}
	}
	out, err := json.Marshal(m)
	if err != nil {
		return body
	}
	return out
}

func writeBlindedNonAEPError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{
		"message":           message,
		"documentation_url": "https://docs.codevault.example/rest",
	})
}

// BuildBlindedNonAEPOpenAPIBytes renders a full OpenAPI 3.1 specification for
// the blinded non-AEP CodeVault API, matching the schema completeness of the
// blinded AEP adapter's OpenAPI specification.
func BuildBlindedNonAEPOpenAPIBytes(serverURL string) ([]byte, error) {
	pathParam := func(name, desc string) map[string]any {
		return map[string]any{
			"name":        name,
			"in":          "path",
			"required":    true,
			"description": desc,
			"schema":      map[string]any{"type": "string"},
		}
	}
	queryParam := func(name, typ, desc string) map[string]any {
		return map[string]any{
			"name":        name,
			"in":          "query",
			"required":    false,
			"description": desc,
			"schema":      map[string]any{"type": typ},
		}
	}
	ref := func(name string) map[string]any {
		return map[string]any{"$ref": "#/components/schemas/" + name}
	}
	jsonResp := func(desc string, schema map[string]any) map[string]any {
		return map[string]any{
			"description": desc,
			"content": map[string]any{
				"application/json": map[string]any{"schema": schema},
			},
		}
	}
	jsonReq := func(schema map[string]any) map[string]any {
		return map[string]any{
			"required": true,
			"content": map[string]any{
				"application/json": map[string]any{"schema": schema},
			},
		}
	}
	errResponses := func() map[string]any {
		return map[string]any{
			"404": jsonResp("Not Found", ref("Error")),
			"422": jsonResp("Validation Failed", ref("Error")),
		}
	}
	withSuccess := func(code string, resp map[string]any) map[string]any {
		out := errResponses()
		out[code] = resp
		return out
	}

	spec := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "codevault-rest-api",
			"version":     "1.0.0",
			"description": "CodeVault REST API for managing accounts, workspaces, tags, and tickets. List endpoints return raw JSON arrays and paginate using page/per_page query parameters and RFC 5988 Link headers.",
		},
		"servers": []map[string]any{{"url": serverURL}},
		"paths": map[string]any{
			"/accounts/{account}": map[string]any{
				"get": map[string]any{
					"operationId": "GetAccount",
					"description": "Get an account (user or organization) by handle.",
					"parameters":  []map[string]any{pathParam("account", "The account handle.")},
					"responses":   withSuccess("200", jsonResp("Successful response", ref("Account"))),
				},
			},
			"/accounts/{account}/workspaces": map[string]any{
				"get": map[string]any{
					"operationId": "ListAccountWorkspaces",
					"description": "List workspaces belonging to an account. Returns a raw JSON array; inspect the RFC 5988 Link header for rel=\"next\" pagination.",
					"parameters": []map[string]any{
						pathParam("account", "The account handle."),
						queryParam("per_page", "integer", "Number of results per page (default 30, max 100)."),
						queryParam("page", "integer", "1-indexed page number."),
					},
					"responses": withSuccess("200", jsonResp("Successful response", map[string]any{"type": "array", "items": ref("Workspace")})),
				},
			},
			"/projects/{org}/{workspace}": map[string]any{
				"get": map[string]any{
					"operationId": "GetWorkspace",
					"description": "Get a workspace under an organization.",
					"parameters": []map[string]any{
						pathParam("org", "Organization handle."),
						pathParam("workspace", "Workspace name."),
					},
					"responses": withSuccess("200", jsonResp("Successful response", ref("Workspace"))),
				},
			},
			"/projects/{org}/{workspace}/tags": map[string]any{
				"get": map[string]any{
					"operationId": "ListTags",
					"description": "List tags in a workspace. Returns a raw JSON array paginated via page/per_page and the Link response header.",
					"parameters": []map[string]any{
						pathParam("org", "Organization handle."),
						pathParam("workspace", "Workspace name."),
						queryParam("per_page", "integer", "Number of results per page (default 30, max 100)."),
						queryParam("page", "integer", "1-indexed page number."),
					},
					"responses": withSuccess("200", jsonResp("Successful response", map[string]any{"type": "array", "items": ref("Tag")})),
				},
				"post": map[string]any{
					"operationId": "CreateTag",
					"description": "Create a new tag in a workspace. Returns 422 Validation Failed if a tag with the same name already exists.",
					"parameters": []map[string]any{
						pathParam("org", "Organization handle."),
						pathParam("workspace", "Workspace name."),
					},
					"requestBody": jsonReq(ref("TagCreateRequest")),
					"responses":   withSuccess("201", jsonResp("Created", ref("Tag"))),
				},
			},
			"/projects/{org}/{workspace}/tags/{name}": map[string]any{
				"get": map[string]any{
					"operationId": "GetTag",
					"description": "Get a single tag by name.",
					"parameters": []map[string]any{
						pathParam("org", "Organization handle."),
						pathParam("workspace", "Workspace name."),
						pathParam("name", "Tag name."),
					},
					"responses": withSuccess("200", jsonResp("Successful response", ref("Tag"))),
				},
				"patch": map[string]any{
					"operationId": "UpdateTag",
					"description": "Update an existing tag's color, description, or name (via new_name).",
					"parameters": []map[string]any{
						pathParam("org", "Organization handle."),
						pathParam("workspace", "Workspace name."),
						pathParam("name", "Current tag name."),
					},
					"requestBody": jsonReq(ref("TagUpdateRequest")),
					"responses":   withSuccess("200", jsonResp("Successful response", ref("Tag"))),
				},
				"delete": map[string]any{
					"operationId": "DeleteTag",
					"description": "Delete a tag by name.",
					"parameters": []map[string]any{
						pathParam("org", "Organization handle."),
						pathParam("workspace", "Workspace name."),
						pathParam("name", "Tag name."),
					},
					"responses": withSuccess("204", map[string]any{"description": "No Content"}),
				},
			},
			"/projects/{org}/{workspace}/tickets": map[string]any{
				"get": map[string]any{
					"operationId": "ListTickets",
					"description": "List tickets in a workspace. Defaults to state=open; pass state=all to include closed tickets. Note: CodeVault includes change requests in this endpoint (identified by the presence of the change_request property). Returns a raw JSON array paginated via page/per_page and the Link response header.",
					"parameters": []map[string]any{
						pathParam("org", "Organization handle."),
						pathParam("workspace", "Workspace name."),
						map[string]any{
							"name":        "state",
							"in":          "query",
							"required":    false,
							"description": "Filter by ticket state: open, closed, or all. Defaults to open.",
							"schema":      map[string]any{"type": "string", "enum": []string{"open", "closed", "all"}, "default": "open"},
						},
						queryParam("tags", "string", "Comma-separated list of tag names to filter by."),
						queryParam("per_page", "integer", "Number of results per page (default 30, max 100)."),
						queryParam("page", "integer", "1-indexed page number."),
					},
					"responses": withSuccess("200", jsonResp("Successful response", map[string]any{"type": "array", "items": ref("Ticket")})),
				},
				"post": map[string]any{
					"operationId": "CreateTicket",
					"description": "Create a new ticket in a workspace.",
					"parameters": []map[string]any{
						pathParam("org", "Organization handle."),
						pathParam("workspace", "Workspace name."),
					},
					"requestBody": jsonReq(ref("TicketCreateRequest")),
					"responses":   withSuccess("201", jsonResp("Created", ref("Ticket"))),
				},
			},
			"/projects/{org}/{workspace}/tickets/{ticket_number}": map[string]any{
				"get": map[string]any{
					"operationId": "GetTicket",
					"description": "Get a single ticket by its numeric ticket_number.",
					"parameters": []map[string]any{
						pathParam("org", "Organization handle."),
						pathParam("workspace", "Workspace name."),
						pathParam("ticket_number", "Server-assigned integer ticket number."),
					},
					"responses": withSuccess("200", jsonResp("Successful response", ref("Ticket"))),
				},
				"patch": map[string]any{
					"operationId": "UpdateTicket",
					"description": "Update a ticket's title, body, state (open or closed), or tags.",
					"parameters": []map[string]any{
						pathParam("org", "Organization handle."),
						pathParam("workspace", "Workspace name."),
						pathParam("ticket_number", "Server-assigned integer ticket number."),
					},
					"requestBody": jsonReq(ref("TicketUpdateRequest")),
					"responses":   withSuccess("200", jsonResp("Successful response", ref("Ticket"))),
				},
			},
		},
		"components": map[string]any{
			"schemas": map[string]any{
				"Account": map[string]any{
					"type":        "object",
					"description": "A CodeVault user or organization account.",
					"properties": map[string]any{
						"login": map[string]any{"type": "string", "description": "Account handle."},
						"name":  map[string]any{"type": "string", "description": "Display name."},
						"type":  map[string]any{"type": "string", "description": "Account type (User or Organization)."},
					},
				},
				"Workspace": map[string]any{
					"type":        "object",
					"description": "A CodeVault workspace belonging to an organization.",
					"properties": map[string]any{
						"name":        map[string]any{"type": "string", "description": "Workspace name."},
						"full_name":   map[string]any{"type": "string", "description": "Full org/workspace name."},
						"description": map[string]any{"type": "string", "description": "Workspace description."},
						"private":     map[string]any{"type": "boolean", "description": "Whether the workspace is private."},
					},
				},
				"Tag": map[string]any{
					"type":        "object",
					"description": "A tag in a CodeVault workspace.",
					"properties": map[string]any{
						"id":          map[string]any{"type": "integer", "description": "Internal numeric tag ID."},
						"name":        map[string]any{"type": "string", "description": "Tag name."},
						"color":       map[string]any{"type": "string", "description": "6-character hex color code without leading '#'."},
						"description": map[string]any{"type": "string", "description": "Short tag description."},
					},
				},
				"TagCreateRequest": map[string]any{
					"type":     "object",
					"required": []string{"name"},
					"properties": map[string]any{
						"name":        map[string]any{"type": "string", "description": "Tag name."},
						"color":       map[string]any{"type": "string", "description": "6-character hex color code without leading '#'."},
						"description": map[string]any{"type": "string", "description": "Short tag description."},
					},
				},
				"TagUpdateRequest": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"new_name":    map[string]any{"type": "string", "description": "New name for the tag."},
						"color":       map[string]any{"type": "string", "description": "6-character hex color code without leading '#'."},
						"description": map[string]any{"type": "string", "description": "Short tag description."},
					},
				},
				"Ticket": map[string]any{
					"type":        "object",
					"description": "A ticket (or change request when change_request is present) in a CodeVault workspace.",
					"properties": map[string]any{
						"number": map[string]any{"type": "integer", "description": "Server-assigned ticket number."},
						"title":  map[string]any{"type": "string", "description": "Ticket title."},
						"body":   map[string]any{"type": "string", "description": "Ticket markdown body."},
						"state":  map[string]any{"type": "string", "description": "Ticket state: 'open' or 'closed'."},
						"tags": map[string]any{
							"type":        "array",
							"description": "Nested Tag objects attached to this ticket.",
							"items":       ref("Tag"),
						},
						"change_request": map[string]any{
							"type":        "object",
							"description": "Present only when this item is a change request rather than a standard ticket.",
							"properties": map[string]any{
								"url": map[string]any{"type": "string"},
							},
						},
					},
				},
				"TicketCreateRequest": map[string]any{
					"type":     "object",
					"required": []string{"title"},
					"properties": map[string]any{
						"title": map[string]any{"type": "string", "description": "Ticket title."},
						"body":  map[string]any{"type": "string", "description": "Ticket markdown body."},
						"tags": map[string]any{
							"type":        "array",
							"description": "Tag names to attach to the ticket.",
							"items":       map[string]any{"type": "string"},
						},
					},
				},
				"TicketUpdateRequest": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"title": map[string]any{"type": "string", "description": "Updated ticket title."},
						"body":  map[string]any{"type": "string", "description": "Updated ticket body."},
						"state": map[string]any{"type": "string", "enum": []string{"open", "closed"}, "description": "Target state ('open' or 'closed')."},
						"tags": map[string]any{
							"type":        "array",
							"description": "Replacement list of tag names.",
							"items":       map[string]any{"type": "string"},
						},
					},
				},
				"Error": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"message":           map[string]any{"type": "string"},
						"documentation_url": map[string]any{"type": "string"},
						"errors": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type": "object",
								"properties": map[string]any{
									"resource": map[string]any{"type": "string"},
									"code":     map[string]any{"type": "string"},
									"field":    map[string]any{"type": "string"},
								},
							},
						},
					},
				},
			},
		},
	}

	return json.MarshalIndent(spec, "", "  ")
}

func (a *BlindedNonAEPAdapter) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	base := a.BaseURL
	if base == "" {
		base = "http://" + r.Host
	}
	b, err := BuildBlindedNonAEPOpenAPIBytes(base)
	if err != nil {
		writeBlindedNonAEPError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}
