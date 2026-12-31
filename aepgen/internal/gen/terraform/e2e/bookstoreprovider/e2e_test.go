package bookstoreprovider_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/aep-dev/aep-monorepo/aepbase/pkg/aepbasetest"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen/terraform/e2e/bookstoreprovider/internal/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func requireNoDiagErrors(t *testing.T, diags []*tfprotov6.Diagnostic) {
	t.Helper()
	for _, d := range diags {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("unexpected Terraform error diagnostic: %s: %s", d.Summary, d.Detail)
		}
	}
}

func mustDynamicValue(t *testing.T, typ tftypes.Type, val tftypes.Value) *tfprotov6.DynamicValue {
	t.Helper()
	dv, err := tfprotov6.NewDynamicValue(typ, val)
	require.NoError(t, err)
	return &dv
}

func unmarshalObj(t *testing.T, typ tftypes.Object, dv *tfprotov6.DynamicValue) map[string]tftypes.Value {
	t.Helper()
	require.NotNil(t, dv)
	v, err := dv.Unmarshal(typ)
	require.NoError(t, err)
	var attrs map[string]tftypes.Value
	require.NoError(t, v.As(&attrs))
	return attrs
}

func attrString(t *testing.T, attrs map[string]tftypes.Value, key string) string {
	t.Helper()
	v, ok := attrs[key]
	require.True(t, ok, "missing attribute %q", key)
	require.False(t, v.IsNull(), "attribute %q is unexpectedly null", key)
	require.True(t, v.IsKnown(), "attribute %q is unexpectedly unknown", key)
	var s string
	require.NoError(t, v.As(&s))
	return s
}

// TestGeneratedTerraformProviderLiveAepbaseE2E drives the generated Terraform
// Plugin Framework v6 provider end-to-end against a live in-memory aepbase
// bookstore server (which does NOT expose an Apply/PUT endpoint), exercising
// schema inspection, provider configuration (including custom headers), Create,
// Read, Merge Patch Update (set, no-op skip, and clear-to-null), Import,
// Singular Data Source, Collection Data Source (results), 404 drift removal,
// and idempotent Delete.
func TestGeneratedTerraformProviderLiveAepbaseE2E(t *testing.T) {
	ctx := context.Background()
	srv := aepbasetest.NewServer(t, aepbasetest.Bookstore()...)

	var (
		mu              sync.Mutex
		seenTestHeader  bool
		seenForceDelete bool
		patchCount      atomic.Int32
		putCount        atomic.Int32
	)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test-Client") == "terraform-e2e" {
			mu.Lock()
			seenTestHeader = true
			mu.Unlock()
		}
		if r.Method == http.MethodDelete && r.URL.Query().Get("force") == "true" {
			mu.Lock()
			seenForceDelete = true
			mu.Unlock()
		}
		switch r.Method {
		case http.MethodPatch:
			patchCount.Add(1)
		case http.MethodPut:
			putCount.Add(1)
		}
		srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer proxy.Close()

	ps := providerserver.NewProtocol6(provider.New("test")())()

	// 1. GetProviderSchema: verify provider, resource, and data source schemas.
	schemaResp, err := ps.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
	requireNoDiagErrors(t, schemaResp.Diagnostics)
	require.Contains(t, schemaResp.ResourceSchemas, "bookstore_publisher")
	require.Contains(t, schemaResp.ResourceSchemas, "bookstore_book")
	require.Contains(t, schemaResp.DataSourceSchemas, "bookstore_publisher")
	require.Contains(t, schemaResp.DataSourceSchemas, "bookstore_publishers")
	require.Contains(t, schemaResp.DataSourceSchemas, "bookstore_book")
	require.Contains(t, schemaResp.DataSourceSchemas, "bookstore_books")

	// 2. ConfigureProvider: point endpoint at the live aepbase proxy + custom header.
	providerObjType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"endpoint":        tftypes.String,
			"headers":         tftypes.Map{ElementType: tftypes.String},
			"request_timeout": tftypes.String,
		},
	}
	cfgResp, err := ps.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{
		Config: mustDynamicValue(t, providerObjType, tftypes.NewValue(providerObjType, map[string]tftypes.Value{
			"endpoint": tftypes.NewValue(tftypes.String, proxy.URL),
			"headers": tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, map[string]tftypes.Value{
				"X-Test-Client": tftypes.NewValue(tftypes.String, "terraform-e2e"),
			}),
			"request_timeout": tftypes.NewValue(tftypes.String, "10s"),
		})),
	})
	require.NoError(t, err)
	requireNoDiagErrors(t, cfgResp.Diagnostics)

	pubType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"path":          tftypes.String,
			"id":            tftypes.String,
			"force_destroy": tftypes.Bool,
			"name":          tftypes.String,
			"location":      tftypes.String,
			"create_time":   tftypes.String,
			"update_time":   tftypes.String,
		},
	}
	bookType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"path":         tftypes.String,
			"id":           tftypes.String,
			"publisher_id": tftypes.String,
			"title":        tftypes.String,
			"author":       tftypes.String,
			"create_time":  tftypes.String,
			"update_time":  tftypes.String,
		},
	}

	planAndApply := func(typeName string, objType tftypes.Object, prior, desired tftypes.Value) *tfprotov6.DynamicValue {
		t.Helper()
		priorDV := mustDynamicValue(t, objType, prior)
		desiredDV := mustDynamicValue(t, objType, desired)
		planResp, err := ps.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
			TypeName:         typeName,
			PriorState:       priorDV,
			ProposedNewState: desiredDV,
			Config:           desiredDV,
		})
		require.NoError(t, err)
		requireNoDiagErrors(t, planResp.Diagnostics)

		applyResp, err := ps.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
			TypeName:     typeName,
			PriorState:   priorDV,
			PlannedState: planResp.PlannedState,
			Config:       desiredDV,
		})
		require.NoError(t, err)
		requireNoDiagErrors(t, applyResp.Diagnostics)
		return applyResp.NewState
	}

	// 3. Create publisher with user-settable ID.
	pubStateDV := planAndApply("bookstore_publisher", pubType,
		tftypes.NewValue(pubType, nil),
		tftypes.NewValue(pubType, map[string]tftypes.Value{
			"path":          tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			"id":            tftypes.NewValue(tftypes.String, "pub-1"),
			"force_destroy": tftypes.NewValue(tftypes.Bool, true),
			"name":          tftypes.NewValue(tftypes.String, "Penguin"),
			"location":      tftypes.NewValue(tftypes.String, "London"),
			"create_time":   tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			"update_time":   tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		}),
	)
	pubAttrs := unmarshalObj(t, pubType, pubStateDV)
	assert.Equal(t, "publishers/pub-1", attrString(t, pubAttrs, "path"))
	assert.Equal(t, "pub-1", attrString(t, pubAttrs, "id"))
	assert.Equal(t, "Penguin", attrString(t, pubAttrs, "name"))
	assert.Equal(t, "London", attrString(t, pubAttrs, "location"))
	assert.NotEmpty(t, attrString(t, pubAttrs, "create_time"))

	mu.Lock()
	assert.True(t, seenTestHeader, "expected provider headers map to send X-Test-Client header to aepbase")
	mu.Unlock()

	// 4. Create child book with omitted optional `author` (null).
	createBook := func(id, title string, author tftypes.Value) *tfprotov6.DynamicValue {
		t.Helper()
		return planAndApply("bookstore_book", bookType,
			tftypes.NewValue(bookType, nil),
			tftypes.NewValue(bookType, map[string]tftypes.Value{
				"path":         tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
				"id":           tftypes.NewValue(tftypes.String, id),
				"publisher_id": tftypes.NewValue(tftypes.String, "pub-1"),
				"title":        tftypes.NewValue(tftypes.String, title),
				"author":       author,
				"create_time":  tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
				"update_time":  tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			}),
		)
	}

	duneStateDV := createBook("dune", "Dune", tftypes.NewValue(tftypes.String, nil))
	duneAttrs := unmarshalObj(t, bookType, duneStateDV)
	assert.Equal(t, "publishers/pub-1/books/dune", attrString(t, duneAttrs, "path"))
	assert.Equal(t, "dune", attrString(t, duneAttrs, "id"))
	assert.Equal(t, "pub-1", attrString(t, duneAttrs, "publisher_id"))
	assert.Equal(t, "Dune", attrString(t, duneAttrs, "title"))
	assert.True(t, duneAttrs["author"].IsNull(), "omitted optional author must remain null after Create")

	// Read immediately: verify zero drift.
	readResp, err := ps.ReadResource(ctx, &tfprotov6.ReadResourceRequest{
		TypeName:     "bookstore_book",
		CurrentState: duneStateDV,
	})
	require.NoError(t, err)
	requireNoDiagErrors(t, readResp.Diagnostics)
	readAttrs := unmarshalObj(t, bookType, readResp.NewState)
	assert.Equal(t, "Dune", attrString(t, readAttrs, "title"))
	assert.True(t, readAttrs["author"].IsNull(), "omitted optional author must remain null after Read")

	// 5a. Update book via RFC 7396 Merge Patch: set author while preserving title.
	dunePriorVal, err := readResp.NewState.Unmarshal(bookType)
	require.NoError(t, err)
	duneUpdatedDV := planAndApply("bookstore_book", bookType,
		dunePriorVal,
		tftypes.NewValue(bookType, map[string]tftypes.Value{
			"path":         duneAttrs["path"],
			"id":           duneAttrs["id"],
			"publisher_id": duneAttrs["publisher_id"],
			"title":        tftypes.NewValue(tftypes.String, "Dune"),
			"author":       tftypes.NewValue(tftypes.String, "Frank Herbert"),
			"create_time":  tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			"update_time":  tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		}),
	)
	duneUpdatedAttrs := unmarshalObj(t, bookType, duneUpdatedDV)
	assert.Equal(t, "Dune", attrString(t, duneUpdatedAttrs, "title"))
	assert.Equal(t, "Frank Herbert", attrString(t, duneUpdatedAttrs, "author"))
	assert.Equal(t, int32(1), patchCount.Load(), "expected exactly 1 HTTP PATCH call for Update")
	assert.Equal(t, int32(0), putCount.Load(), "expected zero HTTP PUT calls when Update endpoint exists")

	// 5b. No-op Update: identical plan vs state should skip HTTP PATCH completely.
	duneUpdatedVal, err := duneUpdatedDV.Unmarshal(bookType)
	require.NoError(t, err)
	noopResp, err := ps.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName:     "bookstore_book",
		PriorState:   duneUpdatedDV,
		PlannedState: duneUpdatedDV,
		Config:       duneUpdatedDV,
	})
	require.NoError(t, err)
	requireNoDiagErrors(t, noopResp.Diagnostics)
	assert.Equal(t, int32(1), patchCount.Load(), "no-op Update must not send an HTTP PATCH")

	// 5c. Clear `author` back to null via Merge Patch (sends {"author": null}).
	duneClearedDV := planAndApply("bookstore_book", bookType,
		duneUpdatedVal,
		tftypes.NewValue(bookType, map[string]tftypes.Value{
			"path":         duneUpdatedAttrs["path"],
			"id":           duneUpdatedAttrs["id"],
			"publisher_id": duneUpdatedAttrs["publisher_id"],
			"title":        tftypes.NewValue(tftypes.String, "Dune"),
			"author":       tftypes.NewValue(tftypes.String, nil),
			"create_time":  tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			"update_time":  tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		}),
	)
	duneClearedAttrs := unmarshalObj(t, bookType, duneClearedDV)
	assert.Equal(t, "Dune", attrString(t, duneClearedAttrs, "title"))
	assert.True(t, duneClearedAttrs["author"].IsNull(), "clearing author via Merge Patch should result in null state")
	assert.Equal(t, int32(2), patchCount.Load(), "expected second HTTP PATCH for clearing author")

	// 6. ImportResourceState + ReadResource: verify parent param & id hydrated from path.
	importResp, err := ps.ImportResourceState(ctx, &tfprotov6.ImportResourceStateRequest{
		TypeName: "bookstore_book",
		ID:       "publishers/pub-1/books/dune",
	})
	require.NoError(t, err)
	requireNoDiagErrors(t, importResp.Diagnostics)
	require.Len(t, importResp.ImportedResources, 1)

	importedRead, err := ps.ReadResource(ctx, &tfprotov6.ReadResourceRequest{
		TypeName:     "bookstore_book",
		CurrentState: importResp.ImportedResources[0].State,
	})
	require.NoError(t, err)
	requireNoDiagErrors(t, importedRead.Diagnostics)
	importedAttrs := unmarshalObj(t, bookType, importedRead.NewState)
	assert.Equal(t, "publishers/pub-1/books/dune", attrString(t, importedAttrs, "path"))
	assert.Equal(t, "pub-1", attrString(t, importedAttrs, "publisher_id"))
	assert.Equal(t, "dune", attrString(t, importedAttrs, "id"))
	assert.Equal(t, "Dune", attrString(t, importedAttrs, "title"))

	// 7. Singular Data Source: read by path, and read by publisher_id + id.
	dsByPathResp, err := ps.ReadDataSource(ctx, &tfprotov6.ReadDataSourceRequest{
		TypeName: "bookstore_book",
		Config: mustDynamicValue(t, bookType, tftypes.NewValue(bookType, map[string]tftypes.Value{
			"path":         tftypes.NewValue(tftypes.String, "publishers/pub-1/books/dune"),
			"id":           tftypes.NewValue(tftypes.String, nil),
			"publisher_id": tftypes.NewValue(tftypes.String, nil),
			"title":        tftypes.NewValue(tftypes.String, nil),
			"author":       tftypes.NewValue(tftypes.String, nil),
			"create_time":  tftypes.NewValue(tftypes.String, nil),
			"update_time":  tftypes.NewValue(tftypes.String, nil),
		})),
	})
	require.NoError(t, err)
	requireNoDiagErrors(t, dsByPathResp.Diagnostics)
	dsByPathAttrs := unmarshalObj(t, bookType, dsByPathResp.State)
	assert.Equal(t, "Dune", attrString(t, dsByPathAttrs, "title"))
	assert.Equal(t, "pub-1", attrString(t, dsByPathAttrs, "publisher_id"))
	assert.Equal(t, "dune", attrString(t, dsByPathAttrs, "id"))

	dsByIDResp, err := ps.ReadDataSource(ctx, &tfprotov6.ReadDataSourceRequest{
		TypeName: "bookstore_book",
		Config: mustDynamicValue(t, bookType, tftypes.NewValue(bookType, map[string]tftypes.Value{
			"path":         tftypes.NewValue(tftypes.String, nil),
			"id":           tftypes.NewValue(tftypes.String, "dune"),
			"publisher_id": tftypes.NewValue(tftypes.String, "pub-1"),
			"title":        tftypes.NewValue(tftypes.String, nil),
			"author":       tftypes.NewValue(tftypes.String, nil),
			"create_time":  tftypes.NewValue(tftypes.String, nil),
			"update_time":  tftypes.NewValue(tftypes.String, nil),
		})),
	})
	require.NoError(t, err)
	requireNoDiagErrors(t, dsByIDResp.Diagnostics)
	dsByIDAttrs := unmarshalObj(t, bookType, dsByIDResp.State)
	assert.Equal(t, "publishers/pub-1/books/dune", attrString(t, dsByIDAttrs, "path"))
	assert.Equal(t, "Dune", attrString(t, dsByIDAttrs, "title"))

	// 8. Collection Data Source (data.bookstore_books): create 2 more books and list all 3 under `.results`.
	foundationStateDV := createBook("foundation", "Foundation", tftypes.NewValue(tftypes.String, "Isaac Asimov"))
	neuromancerStateDV := createBook("neuromancer", "Neuromancer", tftypes.NewValue(tftypes.String, "William Gibson"))

	booksDSType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"publisher_id": tftypes.String,
			"filter":       tftypes.String,
			"skip":         tftypes.Number,
			"results":      tftypes.List{ElementType: bookType},
		},
	}
	listResp, err := ps.ReadDataSource(ctx, &tfprotov6.ReadDataSourceRequest{
		TypeName: "bookstore_books",
		Config: mustDynamicValue(t, booksDSType, tftypes.NewValue(booksDSType, map[string]tftypes.Value{
			"publisher_id": tftypes.NewValue(tftypes.String, "pub-1"),
			"filter":       tftypes.NewValue(tftypes.String, nil),
			"skip":         tftypes.NewValue(tftypes.Number, nil),
			"results":      tftypes.NewValue(tftypes.List{ElementType: bookType}, nil),
		})),
	})
	require.NoError(t, err)
	requireNoDiagErrors(t, listResp.Diagnostics)
	listAttrs := unmarshalObj(t, booksDSType, listResp.State)
	var resultElems []tftypes.Value
	require.NoError(t, listAttrs["results"].As(&resultElems))
	require.Len(t, resultElems, 3)

	titles := make([]string, 0, len(resultElems))
	for _, elem := range resultElems {
		var m map[string]tftypes.Value
		require.NoError(t, elem.As(&m))
		titles = append(titles, attrString(t, m, "title"))
	}
	assert.ElementsMatch(t, []string{"Dune", "Foundation", "Neuromancer"}, titles)

	// 9. External HTTP DELETE -> ReadResource removes resource from Terraform state cleanly (404 drift).
	delReq, err := http.NewRequestWithContext(ctx, http.MethodDelete, proxy.URL+"/publishers/pub-1/books/neuromancer", nil)
	require.NoError(t, err)
	delHTTPResp, err := proxy.Client().Do(delReq)
	require.NoError(t, err)
	_ = delHTTPResp.Body.Close()
	require.Equal(t, http.StatusNoContent, delHTTPResp.StatusCode)

	driftRead, err := ps.ReadResource(ctx, &tfprotov6.ReadResourceRequest{
		TypeName:     "bookstore_book",
		CurrentState: neuromancerStateDV,
	})
	require.NoError(t, err)
	requireNoDiagErrors(t, driftRead.Diagnostics)
	driftVal, err := driftRead.NewState.Unmarshal(bookType)
	require.NoError(t, err)
	assert.True(t, driftVal.IsNull(), "expected 404 on ReadResource to remove resource from Terraform state")

	// 10. Managed Delete + Idempotent Delete on already-deleted resource.
	destroy := func(typeName string, objType tftypes.Object, currentDV *tfprotov6.DynamicValue) {
		t.Helper()
		nullDV := mustDynamicValue(t, objType, tftypes.NewValue(objType, nil))
		resp, err := ps.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
			TypeName:     typeName,
			PriorState:   currentDV,
			PlannedState: nullDV,
			Config:       nullDV,
		})
		require.NoError(t, err)
		requireNoDiagErrors(t, resp.Diagnostics)
	}

	destroy("bookstore_book", bookType, duneClearedDV)
	// Idempotent delete: deleting an already-deleted book must succeed with zero errors.
	destroy("bookstore_book", bookType, duneClearedDV)
	destroy("bookstore_book", bookType, foundationStateDV)
	destroy("bookstore_publisher", pubType, pubStateDV)

	mu.Lock()
	assert.True(t, seenForceDelete, "expected force_destroy = true to send ?force=true on DELETE")
	mu.Unlock()
}
