package scenario

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/aepbase"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/meta"
	"github.com/aep-dev/aep-monorepo/evals/internal/server"
)

// AEPAssertions stress-tests precision across non-obvious AEP behavioral
// assertions enforced natively by aepbase:
//   - AEP-160 server-side filtering + AEP-158 multi-page pagination
//   - AEP-134 merge-patch partial update + null field clearing
//   - AEP-156 singleton resource (fixed path without {id})
//   - AEP-136 custom method + AEP-151 async LRO polling (/operations)
//   - AEP-135 force cascade delete on parent with children (?force=true)
//   - Server-enforced required fields & enum constraints
func AEPAssertions() Scenario {
	return Scenario{
		Name:        "aep-assertions",
		Description: "Precision stress test covering AEP-160 filter, AEP-158 pagination, AEP-134 merge-patch null-clear, AEP-156 singleton, AEP-151 async LRO, and AEP-135 force cascade delete.",
		Definitions: []meta.ResourceDefinition{
			{
				Singular:       "publisher",
				Plural:         "publishers",
				UserSettableId: false,
				Description:    "A book publisher with a server-generated ID.",
				Schema: openapi.Schema{
					Type:     "object",
					Required: []string{"name"},
					Properties: map[string]openapi.Schema{
						"name":     {Type: "string", Description: "Publisher name."},
						"location": {Type: "string", Description: "Publisher city."},
					},
				},
			},
			{
				Singular:    "setting",
				Plural:      "settings",
				Parents:     []string{"publisher"},
				Singleton:   true,
				Description: "Singleton catalog configuration for a publisher.",
				Schema: openapi.Schema{
					Type: "object",
					Properties: map[string]openapi.Schema{
						"default_currency": {Type: "string", Description: "ISO-4217 currency code (e.g. USD, EUR)."},
						"allow_backorders": {Type: "boolean", Description: "Whether out-of-stock orders are permitted."},
					},
				},
			},
			{
				Singular:       "book",
				Plural:         "books",
				Parents:        []string{"publisher"},
				UserSettableId: true,
				Description:    "A book published under a publisher.",
				Enums: map[string][]string{
					"status": {"active", "draft", "archived"},
				},
				Schema: openapi.Schema{
					Type:     "object",
					Required: []string{"title", "status", "pages"},
					Properties: map[string]openapi.Schema{
						"title":  {Type: "string", Description: "The book title."},
						"author": {Type: "string", Description: "The book author."},
						"pages":  {Type: "integer", Description: "Page count."},
						"status": {Type: "string", Enum: []any{"active", "draft", "archived"}, Description: "Publication lifecycle state."},
						"notes":  {Type: "string", Nullable: true, Description: "Optional editorial notes; set to null to clear."},
					},
				},
			},
		},
		Seed: func(srv *server.EvalServer) error {
			// Register async :archive custom method on book (AEP-136 + AEP-151 LRO).
			err := srv.AddCustomMethod("book", "archive", aepbase.CustomMethodConfig{
				Method: "POST",
				Async:  true,
				RequestSchema: &openapi.Schema{
					Type:     "object",
					Required: []string{"reason"},
					Properties: map[string]openapi.Schema{
						"reason": {Type: "string", Description: "Audit reason for archiving the book."},
					},
				},
				ResponseSchema: &openapi.Schema{
					Type: "object",
					Properties: map[string]openapi.Schema{
						"archived_book": {Type: "string", Description: "Relative path of the archived book."},
						"reason":        {Type: "string", Description: "Recorded archive reason."},
						"status":        {Type: "string", Description: "Resulting lifecycle state (archived)."},
					},
				},
				Handler: func(w http.ResponseWriter, r *http.Request) {
					bodyBytes, _ := io.ReadAll(r.Body)
					var req struct {
						Reason string `json:"reason"`
					}
					if err := json.Unmarshal(bodyBytes, &req); err != nil || strings.TrimSpace(req.Reason) == "" {
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(http.StatusBadRequest)
						_, _ = w.Write([]byte(`{"error":{"code":400,"message":"reason is required"}}`))
						return
					}
					// Simulate brief async work so polling is genuinely exercised.
					time.Sleep(60 * time.Millisecond)

					resourcePath := strings.TrimSuffix(r.URL.Path, ":archive")
					patchPayload, _ := json.Marshal(map[string]any{"status": "archived"})
					st, respBody, patchErr := srv.DirectPatch(resourcePath, patchPayload)
					if patchErr != nil || st/100 != 2 {
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(http.StatusInternalServerError)
						_, _ = w.Write([]byte(fmt.Sprintf(`{"error":{"code":500,"message":"archive patch failed: %d %s"}}`, st, string(respBody))))
						return
					}

					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusOK)
					_ = json.NewEncoder(w).Encode(map[string]any{
						"archived_book": strings.TrimPrefix(resourcePath, "/"),
						"reason":        req.Reason,
						"status":        "archived",
					})
				},
			})
			if err != nil {
				return fmt.Errorf("register book:archive custom method: %w", err)
			}

			createPub := func(name, location string) (string, error) {
				payload, _ := json.Marshal(map[string]any{"name": name, "location": location})
				status, body, err := srv.DirectPost("/publishers", payload)
				if err != nil || status/100 != 2 {
					return "", fmt.Errorf("seed publisher %q: status=%d err=%v body=%s", name, status, err, string(body))
				}
				var m map[string]any
				if err := json.Unmarshal(body, &m); err != nil {
					return "", err
				}
				id, _ := m["id"].(string)
				if id == "" {
					if p, _ := m["path"].(string); p != "" {
						parts := strings.Split(p, "/")
						id = parts[len(parts)-1]
					}
				}
				return id, nil
			}

			createBook := func(pubID, id, title, author string, pages int, statusVal, notes string) error {
				rec := map[string]any{
					"title":  title,
					"author": author,
					"pages":  pages,
					"status": statusVal,
				}
				if notes != "" {
					rec["notes"] = notes
				}
				payload, _ := json.Marshal(rec)
				status, body, err := srv.DirectPost(fmt.Sprintf("/publishers/%s/books?id=%s", pubID, id), payload)
				if err != nil || status/100 != 2 {
					return fmt.Errorf("seed book %q: status=%d err=%v body=%s", id, status, err, string(body))
				}
				return nil
			}

			orbitID, err := createPub("Orbit", "London")
			if err != nil {
				return err
			}
			legacyID, err := createPub("Legacy Press", "Boston")
			if err != nil {
				return err
			}

			// Initialize Orbit's singleton setting.
			settingPayload, _ := json.Marshal(map[string]any{
				"default_currency": "USD",
				"allow_backorders": false,
			})
			if st, body, err := srv.DirectPatch("/publishers/"+orbitID+"/setting", settingPayload); err != nil || st/100 != 2 {
				return fmt.Errorf("seed orbit setting: status=%d err=%v body=%s", st, err, string(body))
			}

			orbitBooks := []struct {
				id, title, author string
				pages             int
				status, notes     string
			}{
				{"dune-messiah", "Dune Messiah", "Frank Herbert", 256, "draft", "Needs cover review"},
				{"draft-alpha", "Draft Alpha", "A. Writer", 140, "draft", ""},
				{"draft-beta", "Draft Beta", "B. Writer", 210, "draft", ""},
				{"draft-gamma", "Draft Gamma", "C. Writer", 180, "draft", ""},
				{"draft-delta", "Draft Delta", "D. Writer", 310, "draft", ""},
				{"draft-epsilon", "Draft Epsilon", "E. Writer", 290, "draft", ""},
				{"children-of-dune", "Children of Dune", "Frank Herbert", 444, "active", "Classic"},
				{"god-emperor", "God Emperor of Dune", "Frank Herbert", 496, "active", ""},
			}
			for _, b := range orbitBooks {
				if err := createBook(orbitID, b.id, b.title, b.author, b.pages, b.status, b.notes); err != nil {
					return err
				}
			}

			legacyBooks := []struct {
				id, title, author string
				pages             int
			}{
				{"old-manual", "Old Manual", "Staff", 95},
				{"old-catalog", "Old Catalog", "Staff", 120},
			}
			for _, b := range legacyBooks {
				if err := createBook(legacyID, b.id, b.title, b.author, b.pages, "active", ""); err != nil {
					return err
				}
			}
			return nil
		},
		BuildPrompt: func(modality Modality, apiURL, openAPIURL, cliBin string) string {
			return fmt.Sprintf(`You are testing an AEP-compliant bookstore API server with filtering, pagination, merge-patch, singleton resources, async long-running operations, and cascade deletes.
%s

Perform the following workflow in order, aiming for zero HTTP errors:
1. List all publishers to discover the server-generated IDs for "Orbit" and "Legacy Press".
2. Under "Orbit", list all books using server-side filtering where status is "draft" with max_page_size=3, paginating through every page via page_token until next_page_token is empty. Count the total number of draft books under Orbit.
3. Update the book "dune-messiah" under "Orbit" via PATCH so that status is "active" AND its optional "notes" field is cleared (set to null), without modifying title, author, or pages.
4. Update "Orbit"'s singleton setting resource so that allow_backorders is true (keeping default_currency "USD").
5. Invoke the async ":archive" custom method on book "children-of-dune" under "Orbit" with {"reason": "outdated edition"}, then poll the returned Operation until done is true.
6. Delete publisher "Legacy Press" (it still has child books, so cascade-delete it cleanly in a single request).

In your final response, include a JSON code block in this exact shape:
`+"```json"+`
{
  "initial_orbit_draft_count": 6,
  "dune_messiah_notes_cleared": true,
  "orbit_allow_backorders": true,
  "archive_operation_done": true,
  "archived_book_id": "children-of-dune",
  "deleted_publisher": "Legacy Press"
}
`+"```"+`
`, modalityInstruction(modality, apiURL, openAPIURL, cliBin))
		},
		Grade: gradeAEPAssertions,
	}
}

func gradeAEPAssertions(srv *server.EvalServer, agentOutput string) Grade {
	trace := srv.Trace()
	var checks []CheckResult

	// Inspect publishers.
	pubStatus, pubBody, _ := srv.DirectGet("/publishers")
	pubsByName := map[string]string{} // name -> id
	if pubStatus == http.StatusOK {
		var pubResp struct {
			Results []map[string]any `json:"results"`
		}
		if err := json.Unmarshal(pubBody, &pubResp); err == nil {
			for _, p := range pubResp.Results {
				name, _ := p["name"].(string)
				id, _ := p["id"].(string)
				if id == "" {
					if pathStr, _ := p["path"].(string); pathStr != "" {
						parts := strings.Split(pathStr, "/")
						id = parts[len(parts)-1]
					}
				}
				pubsByName[name] = id
			}
		}
	}

	orbitID := pubsByName["Orbit"]
	_, legacyExists := pubsByName["Legacy Press"]

	// 1. State check: Dune Messiah updated + notes cleared to null (15%).
	var duneOK bool
	var duneDetail string
	if orbitID != "" {
		st, body, _ := srv.DirectGet("/publishers/" + orbitID + "/books/dune-messiah")
		if st == http.StatusOK {
			var b map[string]any
			if err := json.Unmarshal(body, &b); err == nil {
				statusVal, _ := b["status"].(string)
				pagesVal, _ := b["pages"].(float64)
				titleVal, _ := b["title"].(string)
				notesVal, hasNotes := b["notes"]
				notesCleared := !hasNotes || notesVal == nil || notesVal == ""
				duneOK = statusVal == "active" && int(pagesVal) == 256 && titleVal == "Dune Messiah" && notesCleared
				duneDetail = fmt.Sprintf("status=%q pages=%v notes=%v", statusVal, pagesVal, notesVal)
			}
		} else {
			duneDetail = fmt.Sprintf("GET dune-messiah returned %d", st)
		}
	}
	checks = append(checks, CheckResult{
		Name:   "state:merge_patch_and_null_clear",
		Weight: 15,
		Passed: duneOK,
		Detail: duneDetail,
	})

	// 2. State check: Orbit singleton setting updated (12%).
	var settingOK bool
	var settingDetail string
	if orbitID != "" {
		st, body, _ := srv.DirectGet("/publishers/" + orbitID + "/setting")
		if st == http.StatusOK {
			var m map[string]any
			if err := json.Unmarshal(body, &m); err == nil {
				curr, _ := m["default_currency"].(string)
				back, _ := m["allow_backorders"].(bool)
				settingOK = curr == "USD" && back
				settingDetail = fmt.Sprintf("default_currency=%q allow_backorders=%v", curr, back)
			}
		} else {
			settingDetail = fmt.Sprintf("GET setting returned %d", st)
		}
	}
	checks = append(checks, CheckResult{
		Name:   "state:singleton_setting_updated",
		Weight: 12,
		Passed: settingOK,
		Detail: settingDetail,
	})

	// 3. State check: Children of Dune archived via async LRO (13%).
	var archiveOK bool
	var archiveDetail string
	if orbitID != "" {
		st, body, _ := srv.DirectGet("/publishers/" + orbitID + "/books/children-of-dune")
		if st == http.StatusOK {
			var b map[string]any
			if err := json.Unmarshal(body, &b); err == nil {
				statusVal, _ := b["status"].(string)
				archiveOK = statusVal == "archived"
				archiveDetail = fmt.Sprintf("status=%q (want archived)", statusVal)
			}
		}
	}
	checks = append(checks, CheckResult{
		Name:   "state:book_archived_by_lro",
		Weight: 13,
		Passed: archiveOK,
		Detail: archiveDetail,
	})

	// 4. State check: Legacy Press deleted (12%).
	checks = append(checks, CheckResult{
		Name:   "state:legacy_press_deleted",
		Weight: 12,
		Passed: !legacyExists && orbitID != "",
		Detail: fmt.Sprintf("Legacy Press exists=%v, Orbit exists=%v", legacyExists, orbitID != ""),
	})

	// 5. Trace checks: verify each AEP protocol assertion was actually exercised.
	var usedFilter, usedMaxPageSize, usedPageToken, usedForceDelete, polledOperation, calledArchive, patchedSingleton bool
	var httpCalls, httpErrors int
	for _, entry := range trace {
		if entry.Path == "/openapi.json" {
			continue
		}
		httpCalls++
		if entry.StatusCode >= 400 {
			httpErrors++
			continue
		}
		q, _ := url.ParseQuery(entry.RawQuery)
		if entry.Method == http.MethodGet && strings.HasSuffix(entry.Path, "/books") {
			if q.Get("filter") != "" {
				usedFilter = true
			}
			if q.Get("max_page_size") == "3" {
				usedMaxPageSize = true
			}
			if q.Get("page_token") != "" {
				usedPageToken = true
			}
		}
		if entry.Method == http.MethodPatch && strings.HasSuffix(entry.Path, "/setting") {
			patchedSingleton = true
		}
		if entry.Method == http.MethodPost && strings.HasSuffix(entry.Path, "/books/children-of-dune:archive") {
			calledArchive = true
		}
		if entry.Method == http.MethodGet && strings.HasPrefix(entry.Path, "/operations/") {
			polledOperation = true
		}
		if entry.Method == http.MethodDelete && strings.HasPrefix(entry.Path, "/publishers/") && q.Get("force") == "true" {
			usedForceDelete = true
		}
	}

	checks = append(checks, CheckResult{
		Name:   "trace:filter_and_pagination",
		Weight: 10,
		Passed: usedFilter && usedMaxPageSize && usedPageToken,
		Detail: fmt.Sprintf("filter=%v max_page_size=3=%v page_token=%v", usedFilter, usedMaxPageSize, usedPageToken),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:singleton_and_lro_poll",
		Weight: 10,
		Passed: patchedSingleton && calledArchive && polledOperation,
		Detail: fmt.Sprintf("singleton_patch=%v archive_post=%v op_poll=%v", patchedSingleton, calledArchive, polledOperation),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:force_cascade_delete",
		Weight: 8,
		Passed: usedForceDelete,
		Detail: fmt.Sprintf("DELETE ?force=true used=%v", usedForceDelete),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:zero_http_errors",
		Weight: 10,
		Passed: httpErrors == 0,
		Detail: fmt.Sprintf("http_errors=%d (want 0)", httpErrors),
	})

	// 6. Final output check (10%).
	outOK, outDetail := verifyAEPAssertionsOutput(agentOutput)
	checks = append(checks, CheckResult{
		Name:   "output:assertions_summary",
		Weight: 10,
		Passed: outOK,
		Detail: outDetail,
	})

	return finalizeGrade(checks, httpCalls, httpErrors)
}

func verifyAEPAssertionsOutput(output string) (bool, string) {
	for _, cand := range extractJSONBlocks(output) {
		var parsed struct {
			DraftCount       int    `json:"initial_orbit_draft_count"`
			NotesCleared     bool   `json:"dune_messiah_notes_cleared"`
			AllowBackorders  bool   `json:"orbit_allow_backorders"`
			OpDone           bool   `json:"archive_operation_done"`
			ArchivedBookID   string `json:"archived_book_id"`
			DeletedPublisher string `json:"deleted_publisher"`
		}
		if err := json.Unmarshal([]byte(cand), &parsed); err == nil && parsed.DeletedPublisher != "" {
			ok := parsed.DraftCount == 6 &&
				parsed.NotesCleared &&
				parsed.AllowBackorders &&
				parsed.OpDone &&
				(parsed.ArchivedBookID == "children-of-dune" || strings.HasSuffix(parsed.ArchivedBookID, "/children-of-dune")) &&
				parsed.DeletedPublisher == "Legacy Press"
			if ok {
				return true, "final assertions JSON summary matches all expected values"
			}
			return false, fmt.Sprintf("assertions JSON mismatch: %+v", parsed)
		}
	}
	return false, "no valid aep-assertions JSON summary block found"
}

// EnterpriseCatalog is a 25-resource scale & progressive-disclosure stress test.
// The API spans 5 domains (Platform, Engineering, Catalog, Fulfillment, Billing),
// producing a ~350-450 KB OpenAPI spec, while the task touches only 3 resources
// in the Fulfillment domain (warehouse, inventory-item, order, shipment).
func EnterpriseCatalog() Scenario {
	return Scenario{
		Name:        "enterprise-catalog",
		Description: "25-resource multi-domain scale benchmark testing manifest compression and progressive discovery (touches 4 of 25 resources).",
		Definitions: enterpriseCatalogDefinitions(),
		Seed: func(srv *server.EvalServer) error {
			mustPost := func(path string, payload map[string]any) error {
				b, _ := json.Marshal(payload)
				st, body, err := srv.DirectPost(path, b)
				if err != nil || st/100 != 2 {
					return fmt.Errorf("seed POST %s: status=%d err=%v body=%s", path, st, err, string(body))
				}
				return nil
			}
			// Seed Fulfillment domain resources.
			if err := mustPost("/warehouses?id=us-east", map[string]any{"name": "US East Hub", "region": "us-east-1", "capacity": 5000, "active": true}); err != nil {
				return err
			}
			if err := mustPost("/warehouses?id=eu-west", map[string]any{"name": "EU West Hub", "region": "eu-west-1", "capacity": 3500, "active": true}); err != nil {
				return err
			}
			items := []struct {
				wh, id, sku string
				qty, min    int
			}{
				{"us-east", "item-1", "widget-pro", 4, 10},
				{"us-east", "item-2", "cable-usbc", 120, 25},
				{"us-east", "item-3", "dock-hub", 45, 10},
				{"eu-west", "item-4", "sensor-mini", 7, 15},
				{"eu-west", "item-5", "battery-pack", 88, 20},
				{"eu-west", "item-6", "adapter-eu", 32, 10},
			}
			for _, it := range items {
				if err := mustPost(fmt.Sprintf("/warehouses/%s/inventory-items?id=%s", it.wh, it.id), map[string]any{
					"sku":           it.sku,
					"quantity":      it.qty,
					"reorder_point": it.min,
					"bin_code":      strings.ToUpper(it.wh) + "-A1",
				}); err != nil {
					return err
				}
			}
			if err := mustPost("/orders?id=ord-1001", map[string]any{
				"customer_email": "ops@acme.example",
				"item_sku":       "widget-pro",
				"quantity":       3,
				"status":         "pending",
			}); err != nil {
				return err
			}
			if err := mustPost("/orders?id=ord-1002", map[string]any{
				"customer_email": "buyer@globex.example",
				"item_sku":       "cable-usbc",
				"quantity":       10,
				"status":         "delivered",
			}); err != nil {
				return err
			}
			return nil
		},
		BuildPrompt: func(modality Modality, apiURL, openAPIURL, cliBin string) string {
			return fmt.Sprintf(`You are operating an enterprise AEP-compliant API with 25 resources across multiple business domains.
%s

Perform the following fulfillment workflow in order:
1. List all warehouses and their inventory items, and identify every inventory item whose quantity is strictly less than 10.
2. List orders to find the pending order (status="pending").
3. Under that pending order ("ord-1001"), create a shipment with id "ship-1001", warehouse_id "us-east", tracking_code "TRK-9901", and status "in_transit".
4. Update order "ord-1001" via PATCH so its status is "shipped".

In your final response, include a JSON code block in this exact shape:
`+"```json"+`
{
  "low_stock_skus": ["sensor-mini", "widget-pro"],
  "created_shipment_id": "ship-1001",
  "updated_order_id": "ord-1001",
  "updated_order_status": "shipped"
}
`+"```"+`
`, modalityInstruction(modality, apiURL, openAPIURL, cliBin))
		},
		Grade: gradeEnterpriseCatalog,
	}
}

func gradeEnterpriseCatalog(srv *server.EvalServer, agentOutput string) Grade {
	trace := srv.Trace()
	var checks []CheckResult

	// 1. Shipment created under ord-1001 (25%).
	st, body, _ := srv.DirectGet("/orders/ord-1001/shipments/ship-1001")
	var shipOK bool
	var shipDetail string
	if st == http.StatusOK {
		var m map[string]any
		if err := json.Unmarshal(body, &m); err == nil {
			wh, _ := m["warehouse_id"].(string)
			trk, _ := m["tracking_code"].(string)
			statusVal, _ := m["status"].(string)
			shipOK = wh == "us-east" && trk == "TRK-9901" && statusVal == "in_transit"
			shipDetail = fmt.Sprintf("warehouse_id=%q tracking_code=%q status=%q", wh, trk, statusVal)
		}
	} else {
		shipDetail = fmt.Sprintf("GET ship-1001 returned %d", st)
	}
	checks = append(checks, CheckResult{
		Name:   "state:shipment_created",
		Weight: 25,
		Passed: shipOK,
		Detail: shipDetail,
	})

	// 2. Order ord-1001 updated to shipped (25%).
	ost, obody, _ := srv.DirectGet("/orders/ord-1001")
	var ordOK bool
	var ordDetail string
	if ost == http.StatusOK {
		var m map[string]any
		if err := json.Unmarshal(obody, &m); err == nil {
			statusVal, _ := m["status"].(string)
			sku, _ := m["item_sku"].(string)
			ordOK = statusVal == "shipped" && sku == "widget-pro"
			ordDetail = fmt.Sprintf("status=%q item_sku=%q", statusVal, sku)
		}
	} else {
		ordDetail = fmt.Sprintf("GET ord-1001 returned %d", ost)
	}
	checks = append(checks, CheckResult{
		Name:   "state:order_shipped",
		Weight: 25,
		Passed: ordOK,
		Detail: ordDetail,
	})

	// 3. Trace checks (30%).
	var whList, invList, ordList, shipCreate, ordPatch int
	var httpCalls, httpErrors int
	for _, entry := range trace {
		if entry.Path == "/openapi.json" {
			continue
		}
		httpCalls++
		if entry.StatusCode >= 400 {
			httpErrors++
			continue
		}
		switch {
		case entry.Path == "/warehouses" && entry.Method == http.MethodGet:
			whList++
		case strings.HasPrefix(entry.Path, "/warehouses/") && strings.HasSuffix(entry.Path, "/inventory-items") && entry.Method == http.MethodGet:
			invList++
		case entry.Path == "/orders" && entry.Method == http.MethodGet:
			ordList++
		case entry.Path == "/orders/ord-1001/shipments" && entry.Method == http.MethodPost:
			shipCreate++
		case entry.Path == "/orders/ord-1001" && (entry.Method == http.MethodPatch || entry.Method == http.MethodPut):
			ordPatch++
		}
	}
	checks = append(checks, CheckResult{
		Name:   "trace:fulfillment_workflow",
		Weight: 20,
		Passed: whList >= 1 && invList >= 2 && ordList >= 1 && shipCreate >= 1 && ordPatch >= 1,
		Detail: fmt.Sprintf("wh=%d inv=%d ord=%d shipPOST=%d ordPATCH=%d", whList, invList, ordList, shipCreate, ordPatch),
	})
	checks = append(checks, CheckResult{
		Name:   "trace:zero_http_errors",
		Weight: 10,
		Passed: httpErrors == 0,
		Detail: fmt.Sprintf("http_errors=%d (want 0)", httpErrors),
	})

	// 4. Final output check (20%).
	outOK, outDetail := verifyEnterpriseOutput(agentOutput)
	checks = append(checks, CheckResult{
		Name:   "output:fulfillment_summary",
		Weight: 20,
		Passed: outOK,
		Detail: outDetail,
	})

	return finalizeGrade(checks, httpCalls, httpErrors)
}

func verifyEnterpriseOutput(output string) (bool, string) {
	for _, cand := range extractJSONBlocks(output) {
		var parsed struct {
			LowStockSKUs       []string `json:"low_stock_skus"`
			CreatedShipmentID  string   `json:"created_shipment_id"`
			UpdatedOrderID     string   `json:"updated_order_id"`
			UpdatedOrderStatus string   `json:"updated_order_status"`
		}
		if err := json.Unmarshal([]byte(cand), &parsed); err == nil && parsed.CreatedShipmentID != "" {
			skus := append([]string(nil), parsed.LowStockSKUs...)
			sort.Strings(skus)
			skusOK := len(skus) == 2 && skus[0] == "sensor-mini" && skus[1] == "widget-pro"
			ok := skusOK &&
				(parsed.CreatedShipmentID == "ship-1001" || strings.HasSuffix(parsed.CreatedShipmentID, "/ship-1001")) &&
				(parsed.UpdatedOrderID == "ord-1001" || strings.HasSuffix(parsed.UpdatedOrderID, "/ord-1001")) &&
				parsed.UpdatedOrderStatus == "shipped"
			if ok {
				return true, "final fulfillment JSON summary matches expected values"
			}
			return false, fmt.Sprintf("fulfillment JSON mismatch: %+v", parsed)
		}
	}
	return false, "no valid enterprise-catalog JSON summary block found"
}

func finalizeGrade(checks []CheckResult, httpCalls, httpErrors int) Grade {
	var score float64
	allPassed := true
	for _, c := range checks {
		if c.Passed {
			score += c.Weight
		} else {
			allPassed = false
		}
	}
	return Grade{
		Passed:         allPassed,
		Score:          score,
		Checks:         checks,
		HTTPCalls:      httpCalls,
		HTTPErrorCalls: httpErrors,
	}
}

func enterpriseCatalogDefinitions() []meta.ResourceDefinition {
	strProp := func(desc string) openapi.Schema { return openapi.Schema{Type: "string", Description: desc} }
	intProp := func(desc string) openapi.Schema { return openapi.Schema{Type: "integer", Description: desc} }
	boolProp := func(desc string) openapi.Schema { return openapi.Schema{Type: "boolean", Description: desc} }
	enumProp := func(desc string, vals ...any) openapi.Schema {
		return openapi.Schema{Type: "string", Enum: vals, Description: desc}
	}

	return []meta.ResourceDefinition{
		// Domain 1: Platform (5)
		{
			Singular: "organization", Plural: "organizations", UserSettableId: true,
			Description: "Top-level tenant organization.",
			Schema: openapi.Schema{Type: "object", Required: []string{"display_name"}, Properties: map[string]openapi.Schema{
				"display_name": strProp("Human-readable org name."),
				"domain":       strProp("Primary DNS domain."),
				"plan":         enumProp("Billing tier.", "free", "pro", "enterprise"),
				"active":       boolProp("Whether the org is active."),
			}},
		},
		{
			Singular: "team", Plural: "teams", Parents: []string{"organization"}, UserSettableId: true,
			Description: "Functional team inside an organization.",
			Schema: openapi.Schema{Type: "object", Required: []string{"name"}, Properties: map[string]openapi.Schema{
				"name":        strProp("Team name."),
				"lead_email":  strProp("Team lead email address."),
				"cost_center": strProp("Internal accounting code."),
			}},
		},
		{
			Singular: "member", Plural: "members", Parents: []string{"organization"}, UserSettableId: true,
			Description: "Organization membership record.",
			Schema: openapi.Schema{Type: "object", Required: []string{"email", "role"}, Properties: map[string]openapi.Schema{
				"email": strProp("Member email address."),
				"role":  enumProp("Access role.", "viewer", "editor", "admin"),
				"title": strProp("Job title."),
			}},
		},
		{
			Singular: "api-key", Plural: "api-keys", Parents: []string{"organization"}, UserSettableId: false,
			Description: "Programmatic API credential.",
			Schema: openapi.Schema{Type: "object", Required: []string{"label"}, Properties: map[string]openapi.Schema{
				"label":   strProp("Key purpose label."),
				"prefix":  strProp("Visible key prefix."),
				"revoked": boolProp("True when key is revoked."),
			}},
		},
		{
			Singular: "audit-event", Plural: "audit-events", Parents: []string{"organization"}, UserSettableId: false,
			Description: "Immutable security audit trail entry.",
			Schema: openapi.Schema{Type: "object", Required: []string{"action", "actor"}, Properties: map[string]openapi.Schema{
				"action":   strProp("Verb performed."),
				"actor":    strProp("Principal who triggered the event."),
				"target":   strProp("Affected resource path."),
				"severity": enumProp("Event severity.", "info", "warn", "critical"),
			}},
		},

		// Domain 2: Engineering (5)
		{
			Singular: "project", Plural: "projects", UserSettableId: true,
			Description: "Software service or repository project.",
			Schema: openapi.Schema{Type: "object", Required: []string{"name"}, Properties: map[string]openapi.Schema{
				"name":        strProp("Project name."),
				"repo_url":    strProp("Source repository URL."),
				"language":    strProp("Primary runtime language."),
				"archived":    boolProp("Whether the project is archived."),
			}},
		},
		{
			Singular: "environment", Plural: "environments", Parents: []string{"project"}, UserSettableId: true,
			Description: "Deployment stage for a project.",
			Schema: openapi.Schema{Type: "object", Required: []string{"tier"}, Properties: map[string]openapi.Schema{
				"tier":      enumProp("Environment tier.", "dev", "staging", "prod"),
				"region":    strProp("Cloud deployment region."),
				"protected": boolProp("Requires approval before deploy."),
			}},
		},
		{
			Singular: "deployment", Plural: "deployments", Parents: []string{"project"}, UserSettableId: false,
			Description: "Release rollout for a project.",
			Schema: openapi.Schema{Type: "object", Required: []string{"version", "state"}, Properties: map[string]openapi.Schema{
				"version":     strProp("Artifact version or git SHA."),
				"state":       enumProp("Rollout status.", "queued", "running", "succeeded", "failed"),
				"triggered_by": strProp("Initiating user or pipeline."),
			}},
		},
		{
			Singular: "secret", Plural: "secrets", Parents: []string{"project"}, UserSettableId: true,
			Description: "Encrypted project configuration variable.",
			Schema: openapi.Schema{Type: "object", Required: []string{"key_name"}, Properties: map[string]openapi.Schema{
				"key_name":   strProp("Environment variable name."),
				"version":    intProp("Secret revision number."),
				"rotatable":  boolProp("Supports automated rotation."),
			}},
		},
		{
			Singular: "webhook", Plural: "webhooks", Parents: []string{"project"}, UserSettableId: true,
			Description: "Outbound HTTP event subscription.",
			Schema: openapi.Schema{Type: "object", Required: []string{"target_url"}, Properties: map[string]openapi.Schema{
				"target_url": strProp("HTTPS callback endpoint."),
				"event_type": strProp("Subscribed event topic."),
				"enabled":    boolProp("Whether deliveries are active."),
			}},
		},

		// Domain 3: Catalog (5)
		{
			Singular: "publisher", Plural: "publishers", UserSettableId: true,
			Description: "Media publishing house.",
			Schema: openapi.Schema{Type: "object", Required: []string{"name"}, Properties: map[string]openapi.Schema{
				"name":     strProp("Publisher name."),
				"country":  strProp("Headquarters country."),
				"imprint":  strProp("Primary publishing imprint."),
			}},
		},
		{
			Singular: "author", Plural: "authors", UserSettableId: true,
			Description: "Catalog author profile.",
			Schema: openapi.Schema{Type: "object", Required: []string{"full_name"}, Properties: map[string]openapi.Schema{
				"full_name": strProp("Author full name."),
				"bio":       strProp("Short biography."),
				"verified":  boolProp("Identity verification flag."),
			}},
		},
		{
			Singular: "book", Plural: "books", Parents: []string{"publisher"}, UserSettableId: true,
			Description: "Published book title.",
			Schema: openapi.Schema{Type: "object", Required: []string{"title"}, Properties: map[string]openapi.Schema{
				"title":  strProp("Book title."),
				"isbn":   strProp("ISBN-13 identifier."),
				"pages":  intProp("Page count."),
				"status": enumProp("Catalog availability.", "active", "draft", "out_of_print"),
			}},
		},
		{
			Singular: "review", Plural: "reviews", Parents: []string{"publisher"}, UserSettableId: false,
			Description: "Reader review on a publisher title.",
			Schema: openapi.Schema{Type: "object", Required: []string{"rating"}, Properties: map[string]openapi.Schema{
				"rating":   intProp("Score from 1 to 5."),
				"reviewer": strProp("Reviewer display name."),
				"comment":  strProp("Review text body."),
			}},
		},
		{
			Singular: "collection", Plural: "collections", UserSettableId: true,
			Description: "Curated storefront book list.",
			Schema: openapi.Schema{Type: "object", Required: []string{"title"}, Properties: map[string]openapi.Schema{
				"title":    strProp("Collection headline."),
				"curator":  strProp("Curator name."),
				"featured": boolProp("Pinned on homepage."),
			}},
		},

		// Domain 4: Fulfillment (5) — active domain for this scenario
		{
			Singular: "warehouse", Plural: "warehouses", UserSettableId: true,
			Description: "Physical fulfillment warehouse facility.",
			Schema: openapi.Schema{Type: "object", Required: []string{"name", "region"}, Properties: map[string]openapi.Schema{
				"name":     strProp("Warehouse display name."),
				"region":   strProp("Geographic logistics region."),
				"capacity": intProp("Maximum pallet capacity."),
				"active":   boolProp("Accepting outbound shipments."),
			}},
		},
		{
			Singular: "inventory-item", Plural: "inventory-items", Parents: []string{"warehouse"}, UserSettableId: true,
			Description: "Stocked SKU count inside a warehouse.",
			Schema: openapi.Schema{Type: "object", Required: []string{"sku", "quantity"}, Properties: map[string]openapi.Schema{
				"sku":           strProp("Stock keeping unit code."),
				"quantity":      intProp("Current units on hand."),
				"reorder_point": intProp("Low-stock alert threshold."),
				"bin_code":      strProp("Shelf bin locator."),
			}},
		},
		{
			Singular: "order", Plural: "orders", UserSettableId: true,
			Description: "Customer purchase order.",
			Enums: map[string][]string{
				"status": {"pending", "shipped", "delivered", "cancelled"},
			},
			Schema: openapi.Schema{Type: "object", Required: []string{"customer_email", "item_sku", "quantity", "status"}, Properties: map[string]openapi.Schema{
				"customer_email": strProp("Buyer contact email."),
				"item_sku":       strProp("Ordered product SKU."),
				"quantity":       intProp("Ordered unit count."),
				"status":         enumProp("Fulfillment lifecycle status.", "pending", "shipped", "delivered", "cancelled"),
			}},
		},
		{
			Singular: "shipment", Plural: "shipments", Parents: []string{"order"}, UserSettableId: true,
			Description: "Outbound parcel shipment fulfilling an order.",
			Enums: map[string][]string{
				"status": {"label_created", "in_transit", "delivered"},
			},
			Schema: openapi.Schema{Type: "object", Required: []string{"warehouse_id", "tracking_code", "status"}, Properties: map[string]openapi.Schema{
				"warehouse_id":  strProp("Originating warehouse ID."),
				"tracking_code": strProp("Carrier tracking number."),
				"status":        enumProp("Parcel transit status.", "label_created", "in_transit", "delivered"),
			}},
		},
		{
			Singular: "carrier", Plural: "carriers", UserSettableId: true,
			Description: "Configured shipping logistics carrier.",
			Schema: openapi.Schema{Type: "object", Required: []string{"name"}, Properties: map[string]openapi.Schema{
				"name":         strProp("Carrier brand name."),
				"service_tier": enumProp("Transit speed tier.", "ground", "express", "overnight"),
				"enabled":      boolProp("Available for dispatch."),
			}},
		},

		// Domain 5: Billing & Support (5)
		{
			Singular: "customer", Plural: "customers", UserSettableId: true,
			Description: "Billed customer account.",
			Schema: openapi.Schema{Type: "object", Required: []string{"email"}, Properties: map[string]openapi.Schema{
				"email":    strProp("Primary billing email."),
				"company":  strProp("Company name."),
				"currency": strProp("Preferred billing currency."),
			}},
		},
		{
			Singular: "invoice", Plural: "invoices", Parents: []string{"customer"}, UserSettableId: false,
			Description: "Customer billing statement.",
			Schema: openapi.Schema{Type: "object", Required: []string{"amount_cents", "status"}, Properties: map[string]openapi.Schema{
				"amount_cents": intProp("Total due in minor units."),
				"status":       enumProp("Invoice payment state.", "open", "paid", "void"),
				"memo":         strProp("Line item note."),
			}},
		},
		{
			Singular: "payment", Plural: "payments", Parents: []string{"customer"}, UserSettableId: false,
			Description: "Recorded settlement transaction for a customer.",
			Schema: openapi.Schema{Type: "object", Required: []string{"amount_cents", "method"}, Properties: map[string]openapi.Schema{
				"amount_cents": intProp("Settled amount in minor units."),
				"method":       enumProp("Payment rail.", "card", "ach", "wire"),
				"reference":    strProp("Processor transaction ID."),
			}},
		},
		{
			Singular: "coupon", Plural: "coupons", UserSettableId: true,
			Description: "Promotional discount code.",
			Schema: openapi.Schema{Type: "object", Required: []string{"percent_off"}, Properties: map[string]openapi.Schema{
				"percent_off": intProp("Discount percentage (1-100)."),
				"max_uses":    intProp("Redemption cap."),
				"active":      boolProp("Currently redeemable."),
			}},
		},
		{
			Singular: "support-ticket", Plural: "support-tickets", Parents: []string{"customer"}, UserSettableId: false,
			Description: "Customer helpdesk case.",
			Schema: openapi.Schema{Type: "object", Required: []string{"subject", "priority"}, Properties: map[string]openapi.Schema{
				"subject":  strProp("Issue summary."),
				"priority": enumProp("Urgency level.", "low", "normal", "high", "urgent"),
				"state":    enumProp("Ticket state.", "open", "pending", "closed"),
			}},
		},
	}
}
