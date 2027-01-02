package githubadapter

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/api"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/evals/internal/githubsim"
)

func TestBlindedAdaptersParityAndSpecCompleteness(t *testing.T) {
	nonAEPSpec, err := BuildBlindedNonAEPOpenAPIBytes("http://localhost:8080")
	if err != nil {
		t.Fatalf("BuildBlindedNonAEPOpenAPIBytes: %v", err)
	}
	aepSpec, err := BuildBlindedAEPOpenAPIBytes("http://localhost:8080")
	if err != nil {
		t.Fatalf("BuildBlindedAEPOpenAPIBytes: %v", err)
	}

	if strings.Contains(strings.ToLower(string(nonAEPSpec)), "github") {
		t.Fatalf("blinded non-AEP spec must not mention github")
	}
	if strings.Contains(strings.ToLower(string(aepSpec)), "github") {
		t.Fatalf("blinded AEP spec must not mention github")
	}
	t.Logf("blinded non-AEP OpenAPI size = %d bytes, blinded AEP OpenAPI size = %d bytes", len(nonAEPSpec), len(aepSpec))

	var doc openapi.OpenAPI
	if err := json.Unmarshal(aepSpec, &doc); err != nil {
		t.Fatalf("unmarshal blinded AEP spec: %v", err)
	}
	parsed, err := api.GetAPI(&doc, "", "")
	if err != nil {
		t.Fatalf("api.GetAPI on blinded AEP spec: %v", err)
	}
	for _, want := range []string{"org", "workspace", "tag", "ticket"} {
		if _, ok := parsed.Resources[want]; !ok {
			t.Fatalf("blinded AEP API missing resource %q", want)
		}
	}

	// Verify both adapters against the same seeded simulator.
	sim := githubsim.New()
	sim.SeedRepo("acme", "core-api", "Core API workspace")
	sim.SeedLabel("acme", "core-api", "bug", "d73a4a", "Bug")
	sim.SeedIssue("acme", "core-api", "Open bug", "", "open", []string{"bug"}, false)
	sim.SeedIssue("acme", "core-api", "Closed bug", "", "closed", []string{"bug"}, false)
	sim.SeedIssue("acme", "core-api", "CR item", "", "open", nil, true)

	up := httptest.NewServer(sim.Handler())
	defer up.Close()
	sim.SetBaseURL(up.URL)

	nonAEP := httptest.NewServer(NewBlindedNonAEP(up.URL, "", nil).Handler())
	defer nonAEP.Close()
	aepSrv := httptest.NewServer(NewBlindedAEP(up.URL, "", nil).Handler())
	defer aepSrv.Close()

	// Non-AEP: default state=open returns open ticket + change_request (2 items).
	r1, err := http.Get(nonAEP.URL + "/projects/acme/core-api/tickets")
	if err != nil {
		t.Fatalf("non-AEP list tickets: %v", err)
	}
	var nonAEPTickets []map[string]any
	_ = json.NewDecoder(r1.Body).Decode(&nonAEPTickets)
	r1.Body.Close()
	if len(nonAEPTickets) != 2 {
		t.Fatalf("expected 2 open items (1 ticket + 1 change_request) from blinded non-AEP, got %d", len(nonAEPTickets))
	}
	if _, hasCR := nonAEPTickets[1]["change_request"]; !hasCR {
		t.Fatalf("expected change_request field on blinded non-AEP PR item: %+v", nonAEPTickets[1])
	}

	// Non-AEP: duplicate tag returns 422.
	rDup, err := http.Post(nonAEP.URL+"/projects/acme/core-api/tags", "application/json", bytes.NewBufferString(`{"name":"bug"}`))
	if err != nil {
		t.Fatalf("non-AEP dup tag: %v", err)
	}
	rDup.Body.Close()
	if rDup.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("non-AEP dup status = %d, want 422", rDup.StatusCode)
	}

	// AEP: list tickets returns both open and closed tickets, excluding change_request, with flattened tags.
	r2, err := http.Get(aepSrv.URL + "/orgs/acme/workspaces/core-api/tickets")
	if err != nil {
		t.Fatalf("AEP list tickets: %v", err)
	}
	var aepList struct {
		Results []map[string]any `json:"results"`
	}
	_ = json.NewDecoder(r2.Body).Decode(&aepList)
	r2.Body.Close()
	if len(aepList.Results) != 2 {
		t.Fatalf("expected 2 tickets (open + closed, excluding CR) from blinded AEP, got %d", len(aepList.Results))
	}
	if aepList.Results[0]["path"] != "orgs/acme/workspaces/core-api/tickets/1" {
		t.Fatalf("unexpected blinded AEP ticket path: %v", aepList.Results[0]["path"])
	}
}
