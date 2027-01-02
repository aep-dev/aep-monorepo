package githubsim

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Owner represents a GitHub user or organization.
type Owner struct {
	Login string `json:"login"`
	Name  string `json:"name"`
	Type  string `json:"type"`
}

// Repo represents a GitHub repository.
type Repo struct {
	Owner       string `json:"-"`
	Name        string `json:"name"`
	FullName    string `json:"full_name"`
	Description string `json:"description"`
	Private     bool   `json:"private"`
}

// Label represents a GitHub issue label.
type Label struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Description string `json:"description"`
}

// Issue represents a GitHub issue (or pull request when IsPullRequest is true).
type Issue struct {
	Number        int      `json:"number"`
	Title         string   `json:"title"`
	Body          string   `json:"body"`
	State         string   `json:"state"` // "open" or "closed"
	Labels        []Label  `json:"labels"`
	IsPullRequest bool     `json:"-"`
	PullRequest   *prStub  `json:"pull_request,omitempty"`
}

type prStub struct {
	URL string `json:"url"`
}

type repoState struct {
	repo       Repo
	labels     map[string]*Label
	issues     map[int]*Issue
	nextLabel  int
	nextIssue  int
}

// Simulator is a faithful, thread-safe in-memory GitHub REST API v3 simulator.
// It reproduces real non-AEP GitHub REST conventions:
//   - Raw JSON arrays for list endpoints with RFC 5988 Link pagination headers
//   - `per_page` and `page` query parameters
//   - `GET /repos/{owner}/{repo}/issues` defaults to `state=open` and includes PRs
//   - Nested label objects on issues, integer issue numbers, and HTTP 422 duplicate errors
type Simulator struct {
	mu      sync.RWMutex
	baseURL string
	owners  map[string]*Owner
	repos   map[string]*repoState // keyed by "owner/repo"
}

// New creates a new empty GitHub REST API v3 simulator.
func New() *Simulator {
	return &Simulator{
		owners: map[string]*Owner{},
		repos:  map[string]*repoState{},
	}
}

// SetBaseURL sets the external base URL used in Link headers and /openapi.json.
func (s *Simulator) SetBaseURL(u string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.baseURL = strings.TrimRight(u, "/")
}

// SeedOwner registers an owner (user or org).
func (s *Simulator) SeedOwner(o Owner) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := o
	if cp.Type == "" {
		cp.Type = "Organization"
	}
	s.owners[o.Login] = &cp
}

// SeedRepo registers a repository under an owner.
func (s *Simulator) SeedRepo(owner, name, description string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.owners[owner]; !ok {
		s.owners[owner] = &Owner{Login: owner, Name: owner, Type: "Organization"}
	}
	key := owner + "/" + name
	s.repos[key] = &repoState{
		repo: Repo{
			Owner:       owner,
			Name:        name,
			FullName:    key,
			Description: description,
		},
		labels:    map[string]*Label{},
		issues:    map[int]*Issue{},
		nextLabel: 100,
		nextIssue: 1,
	}
}

// SeedLabel creates a label directly in simulator state.
func (s *Simulator) SeedLabel(owner, repo, name, color, description string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		return
	}
	rs.nextLabel++
	rs.labels[strings.ToLower(name)] = &Label{
		ID:          rs.nextLabel,
		Name:        name,
		Color:       strings.TrimPrefix(color, "#"),
		Description: description,
	}
}

// SeedIssue creates an issue (or pull request) directly in simulator state and returns its number.
func (s *Simulator) SeedIssue(owner, repo, title, body, state string, labelNames []string, isPR bool) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		return 0
	}
	if state == "" {
		state = "open"
	}
	num := rs.nextIssue
	rs.nextIssue++
	iss := &Issue{
		Number:        num,
		Title:         title,
		Body:          body,
		State:         state,
		Labels:        resolveLabelsLocked(rs, labelNames),
		IsPullRequest: isPR,
	}
	if isPR {
		iss.PullRequest = &prStub{URL: fmt.Sprintf("/repos/%s/%s/pulls/%d", owner, repo, num)}
	}
	rs.issues[num] = iss
	return num
}

// SnapshotLabels returns a sorted copy of all labels in owner/repo (for grading).
func (s *Simulator) SnapshotLabels(owner, repo string) []Label {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		return nil
	}
	out := make([]Label, 0, len(rs.labels))
	for _, l := range rs.labels {
		out = append(out, *l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// SnapshotIssues returns a sorted copy of all issues (excluding pull requests) in owner/repo (for grading).
func (s *Simulator) SnapshotIssues(owner, repo string) []Issue {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		return nil
	}
	out := make([]Issue, 0, len(rs.issues))
	for _, iss := range rs.issues {
		if iss.IsPullRequest {
			continue
		}
		cp := *iss
		cp.Labels = append([]Label(nil), iss.Labels...)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}

// Handler returns the http.Handler serving GitHub REST API v3 endpoints.
func (s *Simulator) Handler() http.Handler {
	return http.HandlerFunc(s.serveHTTP)
}

func (s *Simulator) serveHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "" {
		path = "/"
	}

	if path == "/openapi.json" && r.Method == http.MethodGet {
		s.handleOpenAPI(w, r)
		return
	}

	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")

	// /users/{owner} and /users/{owner}/repos
	if len(parts) >= 2 && parts[0] == "users" {
		owner := parts[1]
		if len(parts) == 2 && r.Method == http.MethodGet {
			s.handleGetOwner(w, owner)
			return
		}
		if len(parts) == 3 && parts[2] == "repos" && r.Method == http.MethodGet {
			s.handleListOwnerRepos(w, r, owner)
			return
		}
	}

	// /repos/{owner}/{repo}...
	if len(parts) >= 3 && parts[0] == "repos" {
		owner, repo := parts[1], parts[2]
		if len(parts) == 3 && r.Method == http.MethodGet {
			s.handleGetRepo(w, owner, repo)
			return
		}
		if len(parts) >= 4 && parts[3] == "labels" {
			if len(parts) == 4 {
				switch r.Method {
				case http.MethodGet:
					s.handleListLabels(w, r, owner, repo)
					return
				case http.MethodPost:
					s.handleCreateLabel(w, r, owner, repo)
					return
				}
			}
			if len(parts) == 5 {
				labelName, _ := url.PathUnescape(parts[4])
				switch r.Method {
				case http.MethodGet:
					s.handleGetLabel(w, owner, repo, labelName)
					return
				case http.MethodPatch:
					s.handleUpdateLabel(w, r, owner, repo, labelName)
					return
				case http.MethodDelete:
					s.handleDeleteLabel(w, owner, repo, labelName)
					return
				}
			}
		}
		if len(parts) >= 4 && parts[3] == "issues" {
			if len(parts) == 4 {
				switch r.Method {
				case http.MethodGet:
					s.handleListIssues(w, r, owner, repo)
					return
				case http.MethodPost:
					s.handleCreateIssue(w, r, owner, repo)
					return
				}
			}
			if len(parts) == 5 {
				num, err := strconv.Atoi(parts[4])
				if err != nil {
					writeGHError(w, http.StatusNotFound, "Not Found", nil)
					return
				}
				switch r.Method {
				case http.MethodGet:
					s.handleGetIssue(w, owner, repo, num)
					return
				case http.MethodPatch:
					s.handleUpdateIssue(w, r, owner, repo, num)
					return
				}
			}
		}
	}

	writeGHError(w, http.StatusNotFound, "Not Found", nil)
}

func (s *Simulator) handleGetOwner(w http.ResponseWriter, login string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o := s.owners[login]
	if o == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Simulator) handleListOwnerRepos(w http.ResponseWriter, r *http.Request, owner string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.owners[owner] == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	var all []Repo
	for _, rs := range s.repos {
		if rs.repo.Owner == owner {
			all = append(all, rs.repo)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	page, perPage := parsePagination(r)
	sliced, hasNext := paginateSlice(all, page, perPage)
	s.setLinkHeader(w, r, page, perPage, hasNext)
	writeJSON(w, http.StatusOK, sliced)
}

func (s *Simulator) handleGetRepo(w http.ResponseWriter, owner, repo string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	writeJSON(w, http.StatusOK, rs.repo)
}

func (s *Simulator) handleListLabels(w http.ResponseWriter, r *http.Request, owner, repo string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	all := make([]Label, 0, len(rs.labels))
	for _, l := range rs.labels {
		all = append(all, *l)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	page, perPage := parsePagination(r)
	sliced, hasNext := paginateSlice(all, page, perPage)
	s.setLinkHeader(w, r, page, perPage, hasNext)
	writeJSON(w, http.StatusOK, sliced)
}

func (s *Simulator) handleGetLabel(w http.ResponseWriter, owner, repo, name string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	l := rs.labels[strings.ToLower(name)]
	if l == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Simulator) handleCreateLabel(w http.ResponseWriter, r *http.Request, owner, repo string) {
	var body struct {
		Name        string `json:"name"`
		Color       string `json:"color"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeGHError(w, http.StatusBadRequest, "Problems parsing JSON", nil)
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeGHError(w, http.StatusUnprocessableEntity, "Validation Failed", []map[string]string{
			{"resource": "Label", "code": "missing_field", "field": "name"},
		})
		return
	}
	color := strings.TrimPrefix(body.Color, "#")
	if color == "" {
		color = "ededed"
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	key := strings.ToLower(body.Name)
	if _, exists := rs.labels[key]; exists {
		writeGHError(w, http.StatusUnprocessableEntity, "Validation Failed", []map[string]string{
			{"resource": "Label", "code": "already_exists", "field": "name"},
		})
		return
	}
	rs.nextLabel++
	lbl := &Label{
		ID:          rs.nextLabel,
		Name:        body.Name,
		Color:       color,
		Description: body.Description,
	}
	rs.labels[key] = lbl
	writeJSON(w, http.StatusCreated, lbl)
}

func (s *Simulator) handleUpdateLabel(w http.ResponseWriter, r *http.Request, owner, repo, name string) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeGHError(w, http.StatusBadRequest, "Problems parsing JSON", nil)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	key := strings.ToLower(name)
	lbl := rs.labels[key]
	if lbl == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	if newName, ok := body["new_name"].(string); ok && newName != "" {
		newKey := strings.ToLower(newName)
		if newKey != key {
			if _, conflict := rs.labels[newKey]; conflict {
				writeGHError(w, http.StatusUnprocessableEntity, "Validation Failed", []map[string]string{
					{"resource": "Label", "code": "already_exists", "field": "name"},
				})
				return
			}
			delete(rs.labels, key)
			lbl.Name = newName
			rs.labels[newKey] = lbl
		}
	}
	if color, ok := body["color"].(string); ok && color != "" {
		lbl.Color = strings.TrimPrefix(color, "#")
	}
	if desc, ok := body["description"].(string); ok {
		lbl.Description = desc
	}
	writeJSON(w, http.StatusOK, lbl)
}

func (s *Simulator) handleDeleteLabel(w http.ResponseWriter, owner, repo, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	key := strings.ToLower(name)
	if _, exists := rs.labels[key]; !exists {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	delete(rs.labels, key)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Simulator) handleListIssues(w http.ResponseWriter, r *http.Request, owner, repo string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}

	// Real GitHub REST API defaults `state` to "open" unless caller passes ?state=all or ?state=closed.
	stateFilter := r.URL.Query().Get("state")
	if stateFilter == "" {
		stateFilter = "open"
	}
	labelFilter := r.URL.Query().Get("labels")
	var requiredLabels []string
	if labelFilter != "" {
		for _, part := range strings.Split(labelFilter, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				requiredLabels = append(requiredLabels, strings.ToLower(trimmed))
			}
		}
	}

	all := make([]Issue, 0, len(rs.issues))
	for _, iss := range rs.issues {
		if stateFilter != "all" && iss.State != stateFilter {
			continue
		}
		if len(requiredLabels) > 0 && !issueHasAllLabels(iss, requiredLabels) {
			continue
		}
		cp := *iss
		cp.Labels = append([]Label(nil), iss.Labels...)
		all = append(all, cp)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Number < all[j].Number })

	page, perPage := parsePagination(r)
	sliced, hasNext := paginateSlice(all, page, perPage)
	s.setLinkHeader(w, r, page, perPage, hasNext)
	writeJSON(w, http.StatusOK, sliced)
}

func (s *Simulator) handleGetIssue(w http.ResponseWriter, owner, repo string, number int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	iss := rs.issues[number]
	if iss == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	writeJSON(w, http.StatusOK, iss)
}

func (s *Simulator) handleCreateIssue(w http.ResponseWriter, r *http.Request, owner, repo string) {
	var body struct {
		Title  string   `json:"title"`
		Body   string   `json:"body"`
		Labels []string `json:"labels"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeGHError(w, http.StatusBadRequest, "Problems parsing JSON", nil)
		return
	}
	if strings.TrimSpace(body.Title) == "" {
		writeGHError(w, http.StatusUnprocessableEntity, "Validation Failed", []map[string]string{
			{"resource": "Issue", "code": "missing_field", "field": "title"},
		})
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	num := rs.nextIssue
	rs.nextIssue++
	iss := &Issue{
		Number: num,
		Title:  body.Title,
		Body:   body.Body,
		State:  "open",
		Labels: resolveLabelsLocked(rs, body.Labels),
	}
	rs.issues[num] = iss
	writeJSON(w, http.StatusCreated, iss)
}

func (s *Simulator) handleUpdateIssue(w http.ResponseWriter, r *http.Request, owner, repo string, number int) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeGHError(w, http.StatusBadRequest, "Problems parsing JSON", nil)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	rs := s.repos[owner+"/"+repo]
	if rs == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	iss := rs.issues[number]
	if iss == nil {
		writeGHError(w, http.StatusNotFound, "Not Found", nil)
		return
	}
	if title, ok := body["title"].(string); ok {
		iss.Title = title
	}
	if b, ok := body["body"].(string); ok {
		iss.Body = b
	}
	if state, ok := body["state"].(string); ok {
		if state != "open" && state != "closed" {
			writeGHError(w, http.StatusUnprocessableEntity, "Validation Failed", []map[string]string{
				{"resource": "Issue", "code": "invalid", "field": "state"},
			})
			return
		}
		iss.State = state
	}
	if rawLabels, ok := body["labels"]; ok {
		if arr, ok := rawLabels.([]any); ok {
			names := make([]string, 0, len(arr))
			for _, item := range arr {
				switch v := item.(type) {
				case string:
					names = append(names, v)
				case map[string]any:
					if n, _ := v["name"].(string); n != "" {
						names = append(names, n)
					}
				}
			}
			iss.Labels = resolveLabelsLocked(rs, names)
		}
	}
	writeJSON(w, http.StatusOK, iss)
}

func resolveLabelsLocked(rs *repoState, names []string) []Label {
	out := make([]Label, 0, len(names))
	for _, name := range names {
		if existing, ok := rs.labels[strings.ToLower(name)]; ok {
			out = append(out, *existing)
		} else {
			out = append(out, Label{Name: name, Color: "ededed"})
		}
	}
	return out
}

func issueHasAllLabels(iss *Issue, required []string) bool {
	have := map[string]bool{}
	for _, l := range iss.Labels {
		have[strings.ToLower(l.Name)] = true
	}
	for _, req := range required {
		if !have[req] {
			return false
		}
	}
	return true
}

func parsePagination(r *http.Request) (page, perPage int) {
	page = 1
	perPage = 30
	if v := r.URL.Query().Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			page = n
		}
	}
	if v := r.URL.Query().Get("per_page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			if n > 100 {
				n = 100
			}
			perPage = n
		}
	}
	return page, perPage
}

func paginateSlice[T any](items []T, page, perPage int) ([]T, bool) {
	start := (page - 1) * perPage
	if start >= len(items) {
		return []T{}, false
	}
	end := start + perPage
	hasNext := false
	if end < len(items) {
		hasNext = true
	} else {
		end = len(items)
	}
	return items[start:end], hasNext
}

func (s *Simulator) setLinkHeader(w http.ResponseWriter, r *http.Request, page, perPage int, hasNext bool) {
	if !hasNext {
		return
	}
	base := s.baseURL
	if base == "" {
		base = "http://" + r.Host
	}
	q := r.URL.Query()
	q.Set("page", strconv.Itoa(page+1))
	q.Set("per_page", strconv.Itoa(perPage))
	nextURL := fmt.Sprintf("%s%s?%s", base, r.URL.Path, q.Encode())
	w.Header().Set("Link", fmt.Sprintf(`<%s>; rel="next"`, nextURL))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeGHError(w http.ResponseWriter, status int, message string, errs []map[string]string) {
	payload := map[string]any{
		"message":           message,
		"documentation_url": "https://docs.github.com/rest",
	}
	if len(errs) > 0 {
		payload["errors"] = errs
	}
	writeJSON(w, status, payload)
}

// handleOpenAPI serves a faithful non-AEP GitHub REST API v3 OpenAPI 3.1 subset
// describing the endpoints hosted by this simulator.
func (s *Simulator) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	base := s.baseURL
	s.mu.RUnlock()
	if base == "" {
		base = "http://" + r.Host
	}

	spec := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "GitHub v3 REST API (Issues & Labels Subset)",
			"version":     "1.1.4",
			"description": "Non-AEP GitHub REST API v3 subset. List endpoints return raw JSON arrays and use RFC 5988 Link headers with page/per_page query parameters. GET /repos/{owner}/{repo}/issues defaults to state=open and includes pull requests (identified by the pull_request property).",
		},
		"servers": []map[string]any{{"url": base}},
		"paths": map[string]any{
			"/users/{username}": map[string]any{
				"get": map[string]any{
					"operationId": "users/get-by-username",
					"summary":     "Get a user or organization",
					"parameters":  []map[string]any{pathParam("username", "The handle for the GitHub user account.")},
					"responses":   map[string]any{"200": map[string]any{"description": "OK"}},
				},
			},
			"/users/{username}/repos": map[string]any{
				"get": map[string]any{
					"operationId": "repos/list-for-user",
					"summary":     "List repositories for a user",
					"parameters":  []map[string]any{pathParam("username", "Owner handle"), queryInt("per_page", "Results per page (max 100)"), queryInt("page", "Page number (1-indexed)")},
					"responses":   map[string]any{"200": map[string]any{"description": "JSON array of repositories"}},
				},
			},
			"/repos/{owner}/{repo}": map[string]any{
				"get": map[string]any{
					"operationId": "repos/get",
					"summary":     "Get a repository",
					"parameters":  []map[string]any{pathParam("owner", "Repository owner"), pathParam("repo", "Repository name")},
					"responses":   map[string]any{"200": map[string]any{"description": "OK"}},
				},
			},
			"/repos/{owner}/{repo}/labels": map[string]any{
				"get": map[string]any{
					"operationId": "issues/list-labels-for-repo",
					"summary":     "List labels for a repository",
					"description": "Returns a raw JSON array of labels. Paginated via page/per_page and Link header.",
					"parameters":  []map[string]any{pathParam("owner", "Repository owner"), pathParam("repo", "Repository name"), queryInt("per_page", "Results per page (default 30)"), queryInt("page", "Page number (1-indexed)")},
					"responses":   map[string]any{"200": map[string]any{"description": "JSON array of Label objects"}},
				},
				"post": map[string]any{
					"operationId": "issues/create-label",
					"summary":     "Create a label",
					"parameters":  []map[string]any{pathParam("owner", "Repository owner"), pathParam("repo", "Repository name")},
					"requestBody": jsonBody(map[string]any{
						"type":     "object",
						"required": []string{"name"},
						"properties": map[string]any{
							"name":        map[string]any{"type": "string", "description": "Label name."},
							"color":       map[string]any{"type": "string", "description": "6-character hex color code without leading #."},
							"description": map[string]any{"type": "string", "description": "Short label description."},
						},
					}),
					"responses": map[string]any{"201": map[string]any{"description": "Created"}, "422": map[string]any{"description": "Validation Failed"}},
				},
			},
			"/repos/{owner}/{repo}/labels/{name}": map[string]any{
				"get": map[string]any{
					"operationId": "issues/get-label",
					"summary":     "Get a label",
					"parameters":  []map[string]any{pathParam("owner", "Repository owner"), pathParam("repo", "Repository name"), pathParam("name", "Label name")},
					"responses":   map[string]any{"200": map[string]any{"description": "OK"}, "404": map[string]any{"description": "Not Found"}},
				},
				"patch": map[string]any{
					"operationId": "issues/update-label",
					"summary":     "Update a label",
					"parameters":  []map[string]any{pathParam("owner", "Repository owner"), pathParam("repo", "Repository name"), pathParam("name", "Current label name")},
					"requestBody": jsonBody(map[string]any{
						"type": "object",
						"properties": map[string]any{
							"new_name":    map[string]any{"type": "string"},
							"color":       map[string]any{"type": "string"},
							"description": map[string]any{"type": "string"},
						},
					}),
					"responses": map[string]any{"200": map[string]any{"description": "OK"}},
				},
				"delete": map[string]any{
					"operationId": "issues/delete-label",
					"summary":     "Delete a label",
					"parameters":  []map[string]any{pathParam("owner", "Repository owner"), pathParam("repo", "Repository name"), pathParam("name", "Label name")},
					"responses":   map[string]any{"204": map[string]any{"description": "No Content"}},
				},
			},
			"/repos/{owner}/{repo}/issues": map[string]any{
				"get": map[string]any{
					"operationId": "issues/list-for-repo",
					"summary":     "List repository issues",
					"description": "Defaults to state=open. Pass state=all to include closed issues. Note: GitHub's REST API considers every pull request an issue (check for the pull_request field to exclude PRs).",
					"parameters": []map[string]any{
						pathParam("owner", "Repository owner"),
						pathParam("repo", "Repository name"),
						map[string]any{"name": "state", "in": "query", "schema": map[string]any{"type": "string", "enum": []string{"open", "closed", "all"}, "default": "open"}},
						map[string]any{"name": "labels", "in": "query", "schema": map[string]any{"type": "string"}, "description": "Comma-separated list of label names"},
						queryInt("per_page", "Results per page (default 30)"),
						queryInt("page", "Page number (1-indexed)"),
					},
					"responses": map[string]any{"200": map[string]any{"description": "JSON array of Issue objects (each issue has integer number, title, body, state, labels: [{id, name, color, description}], and optional pull_request)"}},
				},
				"post": map[string]any{
					"operationId": "issues/create",
					"summary":     "Create an issue",
					"parameters":  []map[string]any{pathParam("owner", "Repository owner"), pathParam("repo", "Repository name")},
					"requestBody": jsonBody(map[string]any{
						"type":     "object",
						"required": []string{"title"},
						"properties": map[string]any{
							"title":  map[string]any{"type": "string"},
							"body":   map[string]any{"type": "string"},
							"labels": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						},
					}),
					"responses": map[string]any{"201": map[string]any{"description": "Created"}},
				},
			},
			"/repos/{owner}/{repo}/issues/{issue_number}": map[string]any{
				"get": map[string]any{
					"operationId": "issues/get",
					"summary":     "Get an issue",
					"parameters":  []map[string]any{pathParam("owner", "Repository owner"), pathParam("repo", "Repository name"), pathParam("issue_number", "Issue number")},
					"responses":   map[string]any{"200": map[string]any{"description": "OK"}},
				},
				"patch": map[string]any{
					"operationId": "issues/update",
					"summary":     "Update an issue",
					"parameters":  []map[string]any{pathParam("owner", "Repository owner"), pathParam("repo", "Repository name"), pathParam("issue_number", "Issue number")},
					"requestBody": jsonBody(map[string]any{
						"type": "object",
						"properties": map[string]any{
							"title":  map[string]any{"type": "string"},
							"body":   map[string]any{"type": "string"},
							"state":  map[string]any{"type": "string", "enum": []string{"open", "closed"}},
							"labels": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						},
					}),
					"responses": map[string]any{"200": map[string]any{"description": "OK"}},
				},
			},
		},
	}
	writeJSON(w, http.StatusOK, spec)
}

func pathParam(name, desc string) map[string]any {
	return map[string]any{
		"name":        name,
		"in":          "path",
		"required":    true,
		"description": desc,
		"schema":      map[string]any{"type": "string"},
	}
}

func queryInt(name, desc string) map[string]any {
	return map[string]any{
		"name":        name,
		"in":          "query",
		"required":    false,
		"description": desc,
		"schema":      map[string]any{"type": "integer"},
	}
}

func jsonBody(schema map[string]any) map[string]any {
	return map[string]any{
		"required": true,
		"content": map[string]any{
			"application/json": map[string]any{"schema": schema},
		},
	}
}
