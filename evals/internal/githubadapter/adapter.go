package githubadapter

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const (
	defaultUpstreamURL = "https://api.github.com"
	defaultPageSize    = 30
)

var nextLinkRe = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// Adapter is a stateless HTTP translation proxy exposing GitHub REST API v3
// resources (`owner`, `repo`, `label`, `issue`) as an AEP-compliant API with an
// auto-generated OpenAPI 3.1 spec at `/openapi.json`.
type Adapter struct {
	UpstreamURL string
	BaseURL     string
	HTTPClient  *http.Client
}

// New constructs a GitHub-to-AEP adapter targeting upstreamURL (defaults to https://api.github.com).
func New(upstreamURL, baseURL string, httpClient *http.Client) *Adapter {
	if upstreamURL == "" {
		upstreamURL = defaultUpstreamURL
	}
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	return &Adapter{
		UpstreamURL: strings.TrimRight(upstreamURL, "/"),
		BaseURL:     strings.TrimRight(baseURL, "/"),
		HTTPClient:  httpClient,
	}
}

// Handler returns the http.Handler serving AEP endpoints and `/openapi.json`.
func (a *Adapter) Handler() http.Handler {
	return http.HandlerFunc(a.serveHTTP)
}

func (a *Adapter) serveHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "" {
		path = "/"
	}

	if path == "/openapi.json" && r.Method == http.MethodGet {
		a.handleOpenAPI(w, r)
		return
	}

	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) < 2 || parts[0] != "owners" {
		writeAEPError(w, http.StatusNotFound, "Not Found", "resource path not found")
		return
	}

	owner := parts[1]

	// GET /owners/{owner_id}
	if len(parts) == 2 && r.Method == http.MethodGet {
		a.handleGetOwner(w, r, owner)
		return
	}

	// /owners/{owner_id}/repos...
	if len(parts) >= 3 && parts[2] == "repos" {
		if len(parts) == 3 && r.Method == http.MethodGet {
			a.handleListRepos(w, r, owner)
			return
		}
		if len(parts) == 4 && r.Method == http.MethodGet {
			a.handleGetRepo(w, r, owner, parts[3])
			return
		}
		if len(parts) >= 5 {
			repo := parts[3]
			collection := parts[4]
			switch collection {
			case "labels":
				a.routeLabels(w, r, owner, repo, parts[5:])
				return
			case "issues":
				a.routeIssues(w, r, owner, repo, parts[5:])
				return
			}
		}
	}

	writeAEPError(w, http.StatusNotFound, "Not Found", "resource path not found")
}

func (a *Adapter) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	base := a.BaseURL
	if base == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		base = scheme + "://" + r.Host
	}
	specBytes, err := BuildOpenAPIBytes(base)
	if err != nil {
		writeAEPError(w, http.StatusInternalServerError, "Internal Error", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(specBytes)
}

func (a *Adapter) routeLabels(w http.ResponseWriter, r *http.Request, owner, repo string, tail []string) {
	if len(tail) == 0 {
		switch r.Method {
		case http.MethodGet:
			a.handleListLabels(w, r, owner, repo)
		case http.MethodPost:
			a.handleCreateLabel(w, r, owner, repo)
		default:
			writeAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed", "unsupported method on labels collection")
		}
		return
	}
	if len(tail) == 1 {
		labelID, _ := url.PathUnescape(tail[0])
		switch r.Method {
		case http.MethodGet:
			a.handleGetLabel(w, r, owner, repo, labelID)
		case http.MethodPatch:
			a.handleUpdateLabel(w, r, owner, repo, labelID)
		case http.MethodDelete:
			a.handleDeleteLabel(w, r, owner, repo, labelID)
		default:
			writeAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed", "unsupported method on label resource")
		}
		return
	}
	writeAEPError(w, http.StatusNotFound, "Not Found", "invalid label path")
}

func (a *Adapter) routeIssues(w http.ResponseWriter, r *http.Request, owner, repo string, tail []string) {
	if len(tail) == 0 {
		switch r.Method {
		case http.MethodGet:
			a.handleListIssues(w, r, owner, repo)
		case http.MethodPost:
			a.handleCreateIssue(w, r, owner, repo)
		default:
			writeAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed", "unsupported method on issues collection")
		}
		return
	}
	if len(tail) == 1 {
		seg := tail[0]
		if idx := strings.IndexByte(seg, ':'); idx != -1 {
			issueID := seg[:idx]
			action := seg[idx+1:]
			if r.Method != http.MethodPost {
				writeAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed", "custom methods require POST")
				return
			}
			switch action {
			case "close":
				a.handleIssueStateAction(w, r, owner, repo, issueID, "closed")
			case "reopen":
				a.handleIssueStateAction(w, r, owner, repo, issueID, "open")
			default:
				writeAEPError(w, http.StatusNotFound, "Not Found", "unknown custom method: "+action)
			}
			return
		}
		switch r.Method {
		case http.MethodGet:
			a.handleGetIssue(w, r, owner, repo, seg)
		case http.MethodPatch:
			a.handleUpdateIssue(w, r, owner, repo, seg)
		default:
			writeAEPError(w, http.StatusMethodNotAllowed, "Method Not Allowed", "unsupported method on issue resource")
		}
		return
	}
	writeAEPError(w, http.StatusNotFound, "Not Found", "invalid issue path")
}

func (a *Adapter) handleGetOwner(w http.ResponseWriter, r *http.Request, owner string) {
	status, body, _, err := a.upstreamDo(r, http.MethodGet, fmt.Sprintf("/users/%s", url.PathEscape(owner)), nil)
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
	login, _ := raw["login"].(string)
	if login == "" {
		login = owner
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":  fmt.Sprintf("owners/%s", login),
		"id":    login,
		"login": login,
		"name":  stringField(raw, "name"),
		"type":  stringField(raw, "type"),
	})
}

func (a *Adapter) handleListRepos(w http.ResponseWriter, r *http.Request, owner string) {
	page, perPage, err := decodeAEPPagination(r)
	if err != nil {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", err.Error())
		return
	}
	upPath := fmt.Sprintf("/users/%s/repos?per_page=%d&page=%d", url.PathEscape(owner), perPage, page)
	status, body, hdr, err := a.upstreamDo(r, http.MethodGet, upPath, nil)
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
		results = append(results, toAEPRepo(owner, raw))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"results":         results,
		"next_page_token": extractNextPageToken(hdr.Get("Link")),
	})
}

func (a *Adapter) handleGetRepo(w http.ResponseWriter, r *http.Request, owner, repo string) {
	upPath := fmt.Sprintf("/repos/%s/%s", url.PathEscape(owner), url.PathEscape(repo))
	status, body, _, err := a.upstreamDo(r, http.MethodGet, upPath, nil)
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
	writeJSON(w, http.StatusOK, toAEPRepo(owner, raw))
}

func (a *Adapter) handleListLabels(w http.ResponseWriter, r *http.Request, owner, repo string) {
	page, perPage, err := decodeAEPPagination(r)
	if err != nil {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", err.Error())
		return
	}
	upPath := fmt.Sprintf("/repos/%s/%s/labels?per_page=%d&page=%d", url.PathEscape(owner), url.PathEscape(repo), perPage, page)
	status, body, hdr, err := a.upstreamDo(r, http.MethodGet, upPath, nil)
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
		results = append(results, toAEPLabel(owner, repo, raw))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"results":         results,
		"next_page_token": extractNextPageToken(hdr.Get("Link")),
	})
}

func (a *Adapter) handleGetLabel(w http.ResponseWriter, r *http.Request, owner, repo, labelID string) {
	upPath := fmt.Sprintf("/repos/%s/%s/labels/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(labelID))
	status, body, _, err := a.upstreamDo(r, http.MethodGet, upPath, nil)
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
	writeJSON(w, http.StatusOK, toAEPLabel(owner, repo, raw))
}

func (a *Adapter) handleCreateLabel(w http.ResponseWriter, r *http.Request, owner, repo string) {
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
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", "label id or name is required")
		return
	}
	payload := map[string]any{
		"name":        name,
		"color":       strings.TrimPrefix(stringField(in, "color"), "#"),
		"description": stringField(in, "description"),
	}
	upPath := fmt.Sprintf("/repos/%s/%s/labels", url.PathEscape(owner), url.PathEscape(repo))
	status, body, _, err := a.upstreamDo(r, http.MethodPost, upPath, payload)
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
	writeJSON(w, http.StatusCreated, toAEPLabel(owner, repo, raw))
}

func (a *Adapter) handleUpdateLabel(w http.ResponseWriter, r *http.Request, owner, repo, labelID string) {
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
	if v, ok := in["name"].(string); ok && v != "" && v != labelID {
		payload["new_name"] = v
	}
	upPath := fmt.Sprintf("/repos/%s/%s/labels/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(labelID))
	status, body, _, err := a.upstreamDo(r, http.MethodPatch, upPath, payload)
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
	writeJSON(w, http.StatusOK, toAEPLabel(owner, repo, raw))
}

func (a *Adapter) handleDeleteLabel(w http.ResponseWriter, r *http.Request, owner, repo, labelID string) {
	upPath := fmt.Sprintf("/repos/%s/%s/labels/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(labelID))
	status, body, _, err := a.upstreamDo(r, http.MethodDelete, upPath, nil)
	if err != nil {
		writeAEPError(w, http.StatusBadGateway, "Bad Gateway", err.Error())
		return
	}
	if status/100 != 2 {
		forwardGHError(w, status, body)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *Adapter) handleListIssues(w http.ResponseWriter, r *http.Request, owner, repo string) {
	page, perPage, err := decodeAEPPagination(r)
	if err != nil {
		writeAEPError(w, http.StatusBadRequest, "Invalid Argument", err.Error())
		return
	}
	// Always pass state=all to GitHub so AEP List returns the complete collection (open + closed).
	upPath := fmt.Sprintf("/repos/%s/%s/issues?state=all&per_page=%d&page=%d", url.PathEscape(owner), url.PathEscape(repo), perPage, page)
	status, body, hdr, err := a.upstreamDo(r, http.MethodGet, upPath, nil)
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
		// GitHub's /issues endpoint mixes pull requests into the array; exclude them from the issue resource.
		if _, isPR := raw["pull_request"]; isPR {
			continue
		}
		results = append(results, toAEPIssue(owner, repo, raw))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"results":         results,
		"next_page_token": extractNextPageToken(hdr.Get("Link")),
	})
}

func (a *Adapter) handleGetIssue(w http.ResponseWriter, r *http.Request, owner, repo, issueID string) {
	upPath := fmt.Sprintf("/repos/%s/%s/issues/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(issueID))
	status, body, _, err := a.upstreamDo(r, http.MethodGet, upPath, nil)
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
		writeAEPError(w, http.StatusNotFound, "Not Found", "issue not found")
		return
	}
	writeJSON(w, http.StatusOK, toAEPIssue(owner, repo, raw))
}

func (a *Adapter) handleCreateIssue(w http.ResponseWriter, r *http.Request, owner, repo string) {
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
	payload := map[string]any{
		"title": title,
	}
	if bodyStr, ok := in["body"].(string); ok {
		payload["body"] = bodyStr
	}
	if labels, ok := normalizeLabelList(in["labels"]); ok {
		payload["labels"] = labels
	}
	upPath := fmt.Sprintf("/repos/%s/%s/issues", url.PathEscape(owner), url.PathEscape(repo))
	status, body, _, err := a.upstreamDo(r, http.MethodPost, upPath, payload)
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
	writeJSON(w, http.StatusCreated, toAEPIssue(owner, repo, raw))
}

func (a *Adapter) handleUpdateIssue(w http.ResponseWriter, r *http.Request, owner, repo, issueID string) {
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
	if labels, ok := normalizeLabelList(in["labels"]); ok {
		payload["labels"] = labels
	}
	a.patchIssueUpstream(w, r, owner, repo, issueID, payload)
}

func (a *Adapter) handleIssueStateAction(w http.ResponseWriter, r *http.Request, owner, repo, issueID, targetState string) {
	a.patchIssueUpstream(w, r, owner, repo, issueID, map[string]any{"state": targetState})
}

func (a *Adapter) patchIssueUpstream(w http.ResponseWriter, r *http.Request, owner, repo, issueID string, payload map[string]any) {
	upPath := fmt.Sprintf("/repos/%s/%s/issues/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(issueID))
	status, body, _, err := a.upstreamDo(r, http.MethodPatch, upPath, payload)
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
	writeJSON(w, http.StatusOK, toAEPIssue(owner, repo, raw))
}

func (a *Adapter) upstreamDo(inReq *http.Request, method, upPath string, body any) (int, []byte, http.Header, error) {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, nil, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(inReq.Context(), method, a.UpstreamURL+upPath, bodyReader)
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "aep-github-adapter/0.1")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth := inReq.Header.Get("Authorization"); auth != "" {
		req.Header.Set("Authorization", auth)
	}

	resp, err := a.HTTPClient.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, resp.Header, err
	}
	return resp.StatusCode, respBytes, resp.Header, nil
}

func toAEPRepo(owner string, raw map[string]any) map[string]any {
	name := stringField(raw, "name")
	priv, _ := raw["private"].(bool)
	return map[string]any{
		"path":        fmt.Sprintf("owners/%s/repos/%s", owner, name),
		"id":          name,
		"name":        name,
		"full_name":   stringField(raw, "full_name"),
		"description": stringField(raw, "description"),
		"private":     priv,
	}
}

func toAEPLabel(owner, repo string, raw map[string]any) map[string]any {
	name := stringField(raw, "name")
	return map[string]any{
		"path":        fmt.Sprintf("owners/%s/repos/%s/labels/%s", owner, repo, name),
		"id":          name,
		"name":        name,
		"color":       stringField(raw, "color"),
		"description": stringField(raw, "description"),
	}
}

func toAEPIssue(owner, repo string, raw map[string]any) map[string]any {
	num := intField(raw, "number")
	idStr := strconv.Itoa(num)
	labels := make([]string, 0)
	if rawLabels, ok := raw["labels"].([]any); ok {
		for _, item := range rawLabels {
			switch v := item.(type) {
			case string:
				labels = append(labels, v)
			case map[string]any:
				if n := stringField(v, "name"); n != "" {
					labels = append(labels, n)
				}
			}
		}
	}
	return map[string]any{
		"path":   fmt.Sprintf("owners/%s/repos/%s/issues/%s", owner, repo, idStr),
		"id":     idStr,
		"number": num,
		"title":  stringField(raw, "title"),
		"body":   stringField(raw, "body"),
		"state":  stringField(raw, "state"),
		"labels": labels,
	}
}

type pageCursor struct {
	Page int `json:"page"`
}

func decodeAEPPagination(r *http.Request) (page, perPage int, err error) {
	page = 1
	perPage = defaultPageSize

	if v := r.URL.Query().Get("max_page_size"); v != "" {
		n, parseErr := strconv.Atoi(v)
		if parseErr != nil || n <= 0 {
			return 0, 0, fmt.Errorf("invalid max_page_size %q", v)
		}
		if n > 100 {
			n = 100
		}
		perPage = n
	}

	if tok := r.URL.Query().Get("page_token"); tok != "" {
		raw, decErr := base64.RawURLEncoding.DecodeString(tok)
		if decErr != nil {
			return 0, 0, fmt.Errorf("invalid page_token")
		}
		var c pageCursor
		if err := json.Unmarshal(raw, &c); err != nil || c.Page <= 0 {
			return 0, 0, fmt.Errorf("invalid page_token")
		}
		page = c.Page
	}
	return page, perPage, nil
}

func extractNextPageToken(linkHeader string) string {
	m := nextLinkRe.FindStringSubmatch(linkHeader)
	if len(m) < 2 {
		return ""
	}
	u, err := url.Parse(m[1])
	if err != nil {
		return ""
	}
	page, err := strconv.Atoi(u.Query().Get("page"))
	if err != nil || page <= 1 {
		return ""
	}
	b, _ := json.Marshal(pageCursor{Page: page})
	return base64.RawURLEncoding.EncodeToString(b)
}

func normalizeLabelList(raw any) ([]string, bool) {
	if raw == nil {
		return nil, false
	}
	switch typed := raw.(type) {
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out, true
	case []string:
		return typed, true
	case string:
		// Accept comma-separated label strings from CLI flags if passed as a single string.
		if strings.TrimSpace(typed) == "" {
			return []string{}, true
		}
		parts := strings.Split(typed, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if t := strings.TrimSpace(p); t != "" {
				out = append(out, t)
			}
		}
		return out, true
	default:
		return nil, false
	}
}

func forwardGHError(w http.ResponseWriter, status int, body []byte) {
	var ghErr struct {
		Message string `json:"message"`
		Errors  []struct {
			Code  string `json:"code"`
			Field string `json:"field"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(body, &ghErr)

	// Map GitHub 422 already_exists to AEP-193 409 Conflict.
	outStatus := status
	if status == http.StatusUnprocessableEntity {
		for _, e := range ghErr.Errors {
			if e.Code == "already_exists" {
				outStatus = http.StatusConflict
				break
			}
		}
		if outStatus == http.StatusUnprocessableEntity {
			outStatus = http.StatusBadRequest
		}
	}

	detail := ghErr.Message
	if detail == "" {
		detail = strings.TrimSpace(string(body))
	}
	writeAEPError(w, outStatus, http.StatusText(outStatus), detail)
}

func writeAEPError(w http.ResponseWriter, status int, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":   "https://aep.dev/193",
		"title":  title,
		"status": status,
		"detail": detail,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func stringField(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func intField(m map[string]any, key string) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}
