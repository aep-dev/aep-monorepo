package meta

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// StateManager is the interface that the central state must implement.
// This avoids a circular import between meta and aepbase.
type StateManager interface {
	Definitions() Store
	AddResource(def ResourceDefinition) error
	RemoveResource(singular string) error
	UpdateResourceSchema(def ResourceDefinition, oldDef ResourceDefinition) error
	// HasResource reports whether a resource with the given singular name
	// exists (including built-in resources like "user" that are not stored
	// in the _aep_resource_definitions table).
	HasResource(singular string) bool
}

func RegisterRoutes(mux *http.ServeMux, state StateManager) {
	mux.HandleFunc("POST /aep-resource-definitions", makeCreateHandler(state))
	mux.HandleFunc("GET /aep-resource-definitions", makeListHandler(state))
	mux.HandleFunc("GET /aep-resource-definitions/{id}", makeGetHandler(state))
	mux.HandleFunc("PATCH /aep-resource-definitions/{id}", makeUpdateHandler(state))
	mux.HandleFunc("DELETE /aep-resource-definitions/{id}", makeDeleteHandler(state))
}

func makeCreateHandler(state StateManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		var def ResourceDefinition
		if err := json.Unmarshal(body, &def); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}

		// Auto-detect file fields from schema extensions in the raw JSON.
		// openapi.Schema drops unknown extensions, so we must re-parse the
		// body to find `x-aepbase-file-field: true` markers on properties.
		if detected := extractFileFieldsFromRaw(body); len(detected) > 0 {
			def.FileFields = mergeStringSets(def.FileFields, detected)
		}

		if def.Singular == "" || def.Plural == "" {
			writeError(w, http.StatusBadRequest, "singular and plural are required")
			return
		}
		if strings.HasPrefix(def.Plural, "_") {
			writeError(w, http.StatusBadRequest, "plural must not start with underscore")
			return
		}
		if def.Singleton && len(def.Parents) == 0 {
			writeError(w, http.StatusBadRequest, "singleton resources must have at least one parent")
			return
		}

		// User-settable ID or generate one.
		id := r.URL.Query().Get("id")
		if id == "" {
			id = def.Singular
		}
		def.ID = id
		def.Path = "aep-resource-definitions/" + id
		now := time.Now().UTC().Format(time.RFC3339)
		def.CreateTime = now
		def.UpdateTime = now

		// Validate parents exist (check both dynamic definitions and built-in resources).
		defsStore := state.Definitions()
		for _, parentSingular := range def.Parents {
			if !state.HasResource(parentSingular) {
				existing, err := defsStore.GetBySingular(parentSingular)
				if err != nil {
					writeError(w, http.StatusInternalServerError, fmt.Sprintf("checking parent: %v", err))
					return
				}
				if existing == nil {
					writeError(w, http.StatusBadRequest, fmt.Sprintf("parent resource %q not found", parentSingular))
					return
				}
			}
		}

		// Check uniqueness.
		existing, _ := defsStore.GetByID(id)
		if existing != nil {
			writeError(w, http.StatusConflict, fmt.Sprintf("definition with id %q already exists", id))
			return
		}

		// Persist to resource definitions store.
		if err := defsStore.Insert(&def); err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("saving definition: %v", err))
			return
		}

		// Register routes and collection storage.
		if err := state.AddResource(def); err != nil {
			// Rollback the meta row.
			_ = defsStore.Delete(id)
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("registering resource: %v", err))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(def)
	}
}

func makeGetHandler(state StateManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		def, err := state.Definitions().GetByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err))
			return
		}
		if def == nil {
			writeError(w, http.StatusNotFound, fmt.Sprintf("definition %q not found", id))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(def)
	}
}

func makeListHandler(state StateManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pageSize := 50
		if ps := r.URL.Query().Get("max_page_size"); ps != "" {
			if n, err := strconv.Atoi(ps); err == nil && n > 0 {
				pageSize = n
				if pageSize > 1000 {
					pageSize = 1000
				}
			}
		}
		pageToken := r.URL.Query().Get("page_token")

		cursor := ""
		if pageToken != "" {
			decoded, err := base64.StdEncoding.DecodeString(pageToken)
			if err == nil {
				cursor = string(decoded)
			}
		}

		defs, err := state.Definitions().List(pageSize+1, cursor)
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err))
			return
		}

		nextPageToken := ""
		if len(defs) > pageSize {
			lastID := defs[pageSize-1].ID
			nextPageToken = base64.StdEncoding.EncodeToString([]byte(lastID))
			defs = defs[:pageSize]
		}

		resp := map[string]any{
			"results": defs,
		}
		if nextPageToken != "" {
			resp["next_page_token"] = nextPageToken
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}
}

func makeUpdateHandler(state StateManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		defsStore := state.Definitions()
		existing, err := defsStore.GetByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err))
			return
		}
		if existing == nil {
			writeError(w, http.StatusNotFound, fmt.Sprintf("definition %q not found", id))
			return
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		var patch ResourceDefinition
		if err := json.Unmarshal(body, &patch); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}

		// Disallow changing parents.
		if patch.Parents != nil && !stringSliceEqual(patch.Parents, existing.Parents) {
			writeError(w, http.StatusBadRequest, "changing parents is not supported")
			return
		}

		// Disallow renaming singular/plural.
		if patch.Singular != "" && patch.Singular != existing.Singular {
			writeError(w, http.StatusBadRequest, "changing singular name is not supported")
			return
		}
		if patch.Plural != "" && patch.Plural != existing.Plural {
			writeError(w, http.StatusBadRequest, "changing plural name is not supported")
			return
		}

		oldDef := *existing

		// Merge description if provided.
		if patch.Description != "" {
			existing.Description = patch.Description
		}

		// Merge examples if provided.
		if patch.Examples != nil {
			if existing.Examples == nil {
				existing.Examples = make(map[string]any)
			}
			for k, v := range patch.Examples {
				existing.Examples[k] = v
			}
		}

		// Merge schema if provided.
		if patch.Schema.Properties != nil {
			existing.Schema = patch.Schema
		}

		// Replace enums wholesale if provided.
		if patch.Enums != nil {
			existing.Enums = patch.Enums
		}

		// Re-detect file fields from the patched schema body and merge with
		// any explicit file_fields entry from the client.
		if detected := extractFileFieldsFromRaw(body); len(detected) > 0 || patch.FileFields != nil {
			existing.FileFields = mergeStringSets(patch.FileFields, detected)
		}

		now := time.Now().UTC().Format(time.RFC3339)
		existing.UpdateTime = now

		// Update schema in store and routes.
		if err := state.UpdateResourceSchema(*existing, oldDef); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		if err := defsStore.Update(existing); err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("saving definition: %v", err))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(existing)
	}
}

func makeDeleteHandler(state StateManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		defsStore := state.Definitions()
		existing, err := defsStore.GetByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err))
			return
		}
		if existing == nil {
			writeError(w, http.StatusNotFound, fmt.Sprintf("definition %q not found", id))
			return
		}

		if err := state.RemoveResource(existing.Singular); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		if err := defsStore.Delete(id); err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("deleting definition: %v", err))
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// extractFileFieldsFromRaw scans a raw resource definition JSON body and
// returns the names of all properties marked with x-aepbase-file-field: true.
// openapi.Schema does not preserve unknown extensions during unmarshal, so
// file fields must be discovered from the raw bytes.
func extractFileFieldsFromRaw(body []byte) []string {
	var raw struct {
		Schema struct {
			Properties map[string]map[string]any `json:"properties"`
		} `json:"schema"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil
	}
	var names []string
	for name, prop := range raw.Schema.Properties {
		if v, ok := prop["x-aepbase-file-field"]; ok {
			if b, ok := v.(bool); ok && b {
				names = append(names, name)
			}
		}
	}
	return names
}

// mergeStringSets returns the union of a and b preserving the order of a
// followed by new elements from b.
func mergeStringSets(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, s := range a {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range b {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"code":    status,
			"message": msg,
		},
	})
}

func stringSliceEqual(a, b []string) bool {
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
