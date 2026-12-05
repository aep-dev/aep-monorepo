package terraform_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen/terraform"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/manifest"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func filesByPath(files []manifest.File) map[string]string {
	out := make(map[string]string, len(files))
	for _, f := range files {
		out[f.Path] = string(f.Content)
	}
	return out
}

func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }

func richFeatureSpec() *model.Spec {
	return &model.Spec{
		Name:        "bookstore.example.com",
		Description: "Bookstore AEP API",
		ServerURL:   "https://bookstore.example.com",
		AuthSchemes: []model.AuthScheme{
			{Name: "bearerAuth", Kind: model.AuthKindBearer},
			{Name: "apiKeyAuth", Kind: model.AuthKindAPIKey, In: "header", ParamName: "X-Bookstore-Key"},
			{Name: "basicAuth", Kind: model.AuthKindBasic},
		},
		Types: []*model.NamedType{
			{
				Name:     "BookStatus",
				Kind:     model.NamedTypeEnum,
				EnumType: model.TypeString,
				EnumValues: []model.EnumValue{
					{Name: "BookStatusDraft", Value: "DRAFT"},
					{Name: "BookStatusPublished", Value: "PUBLISHED"},
				},
			},
			{
				Name: "BookAuthor",
				Kind: model.NamedTypeObject,
				Fields: []*model.Field{
					{JSONName: "name", SnakeName: "name", PascalName: "Name", CamelName: "name", Type: &model.TypeRef{Kind: model.TypeString}, Required: true},
					{JSONName: "email", SnakeName: "email", PascalName: "Email", CamelName: "email", Type: &model.TypeRef{Kind: model.TypeString}},
				},
			},
			{
				Name: "BookChapter",
				Kind: model.NamedTypeObject,
				Fields: []*model.Field{
					{JSONName: "heading", SnakeName: "heading", PascalName: "Heading", CamelName: "heading", Type: &model.TypeRef{Kind: model.TypeString}, Required: true},
					{JSONName: "pages", SnakeName: "pages", PascalName: "Pages", CamelName: "pages", Type: &model.TypeRef{Kind: model.TypeInt64}},
				},
			},
		},
		Resources: []*model.Resource{
			func() *model.Resource {
				fPath := &model.Field{JSONName: "path", SnakeName: "path", PascalName: "Path", CamelName: "path", Type: &model.TypeRef{Kind: model.TypeString}, ReadOnly: true}
				fTitle := &model.Field{
					JSONName: "title", SnakeName: "title", PascalName: "Title", CamelName: "title",
					Type: &model.TypeRef{Kind: model.TypeString}, Required: true,
					Validation: &model.Validation{MinLength: intPtr(1), MaxLength: intPtr(200), Pattern: "^[A-Za-z0-9 ]+$"},
				}
				fPrice := &model.Field{
					JSONName: "price", SnakeName: "price", PascalName: "Price", CamelName: "price",
					Type: &model.TypeRef{Kind: model.TypeFloat64}, Default: json.RawMessage("9.99"),
				}
				fPages := &model.Field{
					JSONName: "page_count", SnakeName: "page_count", PascalName: "PageCount", CamelName: "pageCount",
					Type: &model.TypeRef{Kind: model.TypeInt64}, Default: json.RawMessage("100"),
					Validation: &model.Validation{Minimum: floatPtr(1), Maximum: floatPtr(10000)},
				}
				fPub := &model.Field{
					JSONName: "published", SnakeName: "published", PascalName: "Published", CamelName: "published",
					Type: &model.TypeRef{Kind: model.TypeBool}, Default: json.RawMessage("false"),
				}
				fStatus := &model.Field{
					JSONName: "status", SnakeName: "status", PascalName: "Status", CamelName: "status",
					Type: &model.TypeRef{Kind: model.TypeEnum, RefName: "BookStatus"},
				}
				fTags := &model.Field{
					JSONName: "tags", SnakeName: "tags", PascalName: "Tags", CamelName: "tags",
					Type:       &model.TypeRef{Kind: model.TypeArray, Elem: &model.TypeRef{Kind: model.TypeString}, UniqueItems: true},
					Validation: &model.Validation{MinItems: intPtr(1), MaxItems: intPtr(10), UniqueItems: true},
				}
				fLabels := &model.Field{
					JSONName: "labels", SnakeName: "labels", PascalName: "Labels", CamelName: "labels",
					Type: &model.TypeRef{Kind: model.TypeMap, Elem: &model.TypeRef{Kind: model.TypeString}},
				}
				fMetadata := &model.Field{
					JSONName: "metadata", SnakeName: "metadata", PascalName: "Metadata", CamelName: "metadata",
					Type: &model.TypeRef{Kind: model.TypeAny, IsFreeFormJSON: true},
				}
				fAuthor := &model.Field{
					JSONName: "author", SnakeName: "author", PascalName: "Author", CamelName: "author",
					Type: &model.TypeRef{Kind: model.TypeObject, RefName: "BookAuthor"},
				}
				fChapters := &model.Field{
					JSONName: "chapters", SnakeName: "chapters", PascalName: "Chapters", CamelName: "chapters",
					Type: &model.TypeRef{Kind: model.TypeArray, Elem: &model.TypeRef{Kind: model.TypeObject, RefName: "BookChapter"}},
				}
				fISBN := &model.Field{
					JSONName: "isbn", SnakeName: "isbn", PascalName: "Isbn", CamelName: "isbn",
					Type: &model.TypeRef{Kind: model.TypeString}, Immutable: true,
				}
				fSecret := &model.Field{
					JSONName: "api_secret", SnakeName: "api_secret", PascalName: "ApiSecret", CamelName: "apiSecret",
					Type: &model.TypeRef{Kind: model.TypeString}, WriteOnly: true,
				}
				fCreateTime := &model.Field{
					JSONName: "create_time", SnakeName: "create_time", PascalName: "CreateTime", CamelName: "createTime",
					Type: &model.TypeRef{Kind: model.TypeString}, ReadOnly: true,
				}
				fEtag := &model.Field{
					JSONName: "etag", SnakeName: "etag", PascalName: "Etag", CamelName: "etag",
					Type: &model.TypeRef{Kind: model.TypeString}, ReadOnly: true,
				}
				all := []*model.Field{fPath, fTitle, fPrice, fPages, fPub, fStatus, fTags, fLabels, fMetadata, fAuthor, fChapters, fISBN, fSecret, fCreateTime, fEtag}
				readFields := []*model.Field{fPath, fTitle, fPrice, fPages, fPub, fStatus, fTags, fLabels, fMetadata, fAuthor, fChapters, fISBN, fCreateTime, fEtag}
				createFields := []*model.Field{fTitle, fPrice, fPages, fPub, fStatus, fTags, fLabels, fMetadata, fAuthor, fChapters, fISBN, fSecret}
				updateFields := []*model.Field{fTitle, fPrice, fPages, fPub, fStatus, fTags, fLabels, fMetadata, fAuthor, fChapters, fSecret}

				return &model.Resource{
					Singular:       "book",
					Plural:         "books",
					SnakeSingular:  "book",
					SnakePlural:    "books",
					PascalSingular: "Book",
					PascalPlural:   "Books",
					CamelSingular:  "book",
					CamelPlural:    "books",
					HasETag:        true,
					Patterns: []model.Pattern{
						{
							Template:           "publishers/{publisher_id}/books/{book_id}",
							CollectionTemplate: "publishers/{publisher_id}/books",
							ParentTemplate:     "publishers/{publisher_id}",
							CollectionSegment:  "books",
							Segments:           []string{"publishers", "{publisher_id}", "books", "{book_id}"},
							ParentParams: []model.PathParam{
								{RawName: "publisher_id", SnakeName: "publisher_id", CamelName: "publisherId", PascalName: "PublisherId", CollectionSegment: "publishers"},
							},
							IDParam: &model.PathParam{RawName: "book_id", SnakeName: "book_id", CamelName: "bookId", PascalName: "BookId", CollectionSegment: "books"},
						},
					},
					Fields:       all,
					ReadFields:   readFields,
					CreateFields: createFields,
					UpdateFields: updateFields,
					Methods: model.ResourceMethods{
						Create: &model.CreateMethod{SupportsUserSettableID: true},
						Get:    &model.GetMethod{},
						List: &model.ListMethod{
							ItemsField:         "results",
							NextPageTokenField: "next_page_token",
							HasUnreachable:     true,
							SupportsFilter:     true,
							SupportsOrderBy:    true,
							SupportsSkip:       true,
						},
						Update: &model.UpdateMethod{SupportsIfMatch: true},
						Delete: &model.DeleteMethod{SupportsForce: true, SupportsIfMatch: true},
					},
				}
			}(),
		},
	}
}

func TestTerraformGeneratorFullFeatureMatrix(t *testing.T) {
	spec := richFeatureSpec()
	files, err := terraform.Generator{}.Generate(spec, gen.Options{
		Module:          "github.com/acme/terraform-provider-bookstore",
		Provider:        "bookstore",
		RegistryAddress: "registry.terraform.io/acme/bookstore",
	})
	require.NoError(t, err)

	byPath := filesByPath(files)

	// Packaging, docs, examples, embedded SDK, and provider files all exist.
	for _, expected := range []string{
		"main.go",
		"go.mod",
		"terraform-registry-manifest.json",
		".goreleaser.yml",
		"GNUmakefile",
		"README.md",
		"SKILL.md",
		"docs/index.md",
		"docs/resources/book.md",
		"docs/data-sources/book.md",
		"docs/data-sources/books.md",
		"examples/provider/provider.tf",
		"examples/resources/bookstore_book/resource.tf",
		"examples/resources/bookstore_book/import.sh",
		"examples/data-sources/bookstore_book/data-source.tf",
		"examples/data-sources/bookstore_books/data-source.tf",
		"internal/sdk/client.go",
		"internal/sdk/book.go",
		"internal/sdk/types.go",
		"internal/provider/provider.go",
		"internal/provider/helpers.go",
		"internal/provider/models_nested.go",
		"internal/provider/resource_book.go",
		"internal/provider/data_source_book.go",
		"internal/provider/data_source_books.go",
		"internal/provider/provider_test.go",
	} {
		assert.Contains(t, byPath, expected, "missing expected file %s", expected)
	}

	// Verify provider configuration includes headers, endpoint, request_timeout, and all 3 auth schemes.
	prov := byPath["internal/provider/provider.go"]
	assert.Contains(t, prov, `"headers": schema.MapAttribute`)
	assert.Contains(t, prov, `"endpoint": schema.StringAttribute`)
	assert.Contains(t, prov, `"request_timeout": schema.StringAttribute`)
	assert.Contains(t, prov, `"token": schema.StringAttribute`)
	assert.Contains(t, prov, `"api_key": schema.StringAttribute`)
	assert.Contains(t, prov, `"username": schema.StringAttribute`)
	assert.Contains(t, prov, `"password": schema.StringAttribute`)
	assert.Contains(t, prov, `sdk.WithAPIKeyHeader("X-Bookstore-Key", apiKey)`)

	// Verify resource schema semantics.
	res := byPath["internal/provider/resource_book.go"]
	// path & id use UseStateForUnknown; id is Optional+Computed+RequiresReplace+UseStateForUnknown.
	assert.Contains(t, res, `stringplanmodifier.UseStateForUnknown()`)
	assert.Contains(t, res, `"publisher_id": schema.StringAttribute`)
	assert.Contains(t, res, `"force_destroy": schema.BoolAttribute`)
	// OUTPUT_ONLY / ReadOnly fields (create_time, etag) must NOT have UseStateForUnknown!
	ctIdx := strings.Index(res, `"create_time": schema.StringAttribute`)
	require.Greater(t, ctIdx, 0)
	ctBlock := res[ctIdx : ctIdx+180]
	assert.Contains(t, ctBlock, "Computed:            true")
	assert.NotContains(t, ctBlock, "UseStateForUnknown")

	etagIdx := strings.Index(res, `"etag": schema.StringAttribute`)
	require.Greater(t, etagIdx, 0)
	etagBlock := res[etagIdx : etagIdx+180]
	assert.Contains(t, etagBlock, "Computed:            true")
	assert.NotContains(t, etagBlock, "UseStateForUnknown")

	// Type mappings, defaults, validators, immutable, write-only, If-Match, Force, ImportState.
	assert.Contains(t, res, `schema.NumberAttribute`)
	assert.Contains(t, res, `numberdefault.StaticBigFloat(big.NewFloat(9.99))`)
	assert.Contains(t, res, `int64default.StaticInt64(100)`)
	assert.Contains(t, res, `int64validator.Between(1, 10000)`)
	assert.Contains(t, res, `booldefault.StaticBool(false)`)
	assert.Contains(t, res, `stringvalidator.OneOf("DRAFT", "PUBLISHED")`)
	assert.Contains(t, res, `stringvalidator.LengthBetween(1, 200)`)
	assert.Contains(t, res, `stringvalidator.RegexMatches`)
	assert.Contains(t, res, `schema.SetAttribute`)
	assert.Contains(t, res, `setvalidator.SizeBetween(1, 10)`)
	assert.Contains(t, res, `jsontypes.NormalizedType{}`)
	assert.Contains(t, res, `schema.SingleNestedAttribute`)
	assert.Contains(t, res, `schema.ListNestedAttribute`)
	assert.Contains(t, res, `Sensitive:           true`)
	assert.Contains(t, res, `sdk.WithIfMatch(state.Etag.ValueString())`)
	assert.Contains(t, res, `sdk.WithForce(true)`)
	assert.Contains(t, res, `sdk.WithCreateID(plan.ID.ValueString())`)
	assert.Contains(t, res, `sdk.Null[`)
	assert.Contains(t, res, `sdk.Set(`)
	assert.Contains(t, res, `resource.ImportStatePassthroughID(ctx, path.Root("path"), req, resp)`)

	// Verify collection data source exposes `results` + `unreachable` + query params.
	listDS := byPath["internal/provider/data_source_books.go"]
	assert.Contains(t, listDS, `"results": schema.ListNestedAttribute`)
	assert.Contains(t, listDS, `"unreachable": schema.ListAttribute`)
	assert.Contains(t, listDS, `"filter": schema.StringAttribute`)
	assert.Contains(t, listDS, `"order_by": schema.StringAttribute`)
	assert.Contains(t, listDS, `"skip": schema.Int64Attribute`)
	assert.Contains(t, listDS, `d.client.Books.ListPages(`)

	// Verify nested models file.
	nested := byPath["internal/provider/models_nested.go"]
	assert.Contains(t, nested, `type BookAuthorTFModel struct`)
	assert.Contains(t, nested, `type BookChapterTFModel struct`)
}

func TestTerraformGeneratorApplyFallbackAndNoUpdateOrDelete(t *testing.T) {
	fName := &model.Field{
		JSONName: "display_name", SnakeName: "display_name", PascalName: "DisplayName", CamelName: "displayName",
		Type: &model.TypeRef{Kind: model.TypeString}, Required: true,
	}
	fPath := &model.Field{
		JSONName: "path", SnakeName: "path", PascalName: "Path", CamelName: "path",
		Type: &model.TypeRef{Kind: model.TypeString}, ReadOnly: true,
	}
	fEtag := &model.Field{
		JSONName: "etag", SnakeName: "etag", PascalName: "Etag", CamelName: "etag",
		Type: &model.TypeRef{Kind: model.TypeString}, ReadOnly: true,
	}

	spec := &model.Spec{
		Name:      "example.com",
		ServerURL: "https://api.example.com",
		Resources: []*model.Resource{
			{
				// Apply-only resource (no Create, no Update): Create & Update must both use full-body Apply!
				Singular: "config", Plural: "configs",
				SnakeSingular: "config", SnakePlural: "configs",
				PascalSingular: "Config", PascalPlural: "Configs",
				HasETag: true,
				Patterns: []model.Pattern{{
					Template: "configs/{config_id}", CollectionTemplate: "configs", CollectionSegment: "configs",
					Segments: []string{"configs", "{config_id}"},
					IDParam:  &model.PathParam{RawName: "config_id", SnakeName: "config_id", CamelName: "configId", PascalName: "ConfigId"},
				}},
				Fields:       []*model.Field{fPath, fName, fEtag},
				ReadFields:   []*model.Field{fPath, fName, fEtag},
				CreateFields: []*model.Field{fName},
				Methods: model.ResourceMethods{
					Get:    &model.GetMethod{},
					Apply:  &model.ApplyMethod{SupportsIfMatch: true},
					Delete: &model.DeleteMethod{},
				},
			},
			{
				// Create-only resource (no Update, no Apply, no Delete):
				// All writable fields get RequiresReplace, Update returns error, Delete returns warning!
				Singular: "snapshot", Plural: "snapshots",
				SnakeSingular: "snapshot", SnakePlural: "snapshots",
				PascalSingular: "Snapshot", PascalPlural: "Snapshots",
				Patterns: []model.Pattern{{
					Template: "snapshots/{snapshot_id}", CollectionTemplate: "snapshots", CollectionSegment: "snapshots",
					Segments: []string{"snapshots", "{snapshot_id}"},
					IDParam:  &model.PathParam{RawName: "snapshot_id", SnakeName: "snapshot_id", CamelName: "snapshotId", PascalName: "SnapshotId"},
				}},
				Fields:       []*model.Field{fPath, fName},
				ReadFields:   []*model.Field{fPath, fName},
				CreateFields: []*model.Field{fName},
				Methods: model.ResourceMethods{
					Create: &model.CreateMethod{},
					Get:    &model.GetMethod{},
				},
			},
		},
	}

	files, err := terraform.Generator{}.Generate(spec, gen.Options{Provider: "example"})
	require.NoError(t, err)
	byPath := filesByPath(files)

	cfgRes := byPath["internal/provider/resource_config.go"]
	// Apply-only resource requires `id`, calls Apply in both Create and Update with full CreateConfigInput.
	assert.Contains(t, cfgRes, `r.client.Configs.Apply(ctx, targetPath, in)`)
	assert.Contains(t, cfgRes, `r.client.Configs.Apply(ctx, state.Path.ValueString(), in, callOpts...)`)
	assert.Contains(t, cfgRes, `sdk.WithIfMatch(state.Etag.ValueString())`)
	assert.NotContains(t, cfgRes, `UpdateConfigInput`)

	snapRes := byPath["internal/provider/resource_snapshot.go"]
	assert.Contains(t, snapRes, `stringplanmodifier.RequiresReplace()`)
	assert.Contains(t, snapRes, `Resource Does Not Support In-Place Update`)
	assert.Contains(t, snapRes, `Delete Not Supported by API`)
}

func TestTerraformGeneratorMultiPatternAndLRO(t *testing.T) {
	fName := &model.Field{
		JSONName: "name", SnakeName: "name", PascalName: "Name", CamelName: "name",
		Type: &model.TypeRef{Kind: model.TypeString}, Required: true,
	}
	spec := &model.Spec{
		Name:                  "widgets.example.com",
		ServerURL:             "https://widgets.example.com",
		HasOperationsResource: true,
		OperationsPattern:     "operations/{operation_id}",
		Resources: []*model.Resource{
			{
				Singular: "widget", Plural: "widgets",
				SnakeSingular: "widget", SnakePlural: "widgets",
				PascalSingular: "Widget", PascalPlural: "Widgets",
				IsMultiPattern: true,
				Patterns: []model.Pattern{
					{
						Template: "orgs/{org_id}/widgets/{widget_id}", CollectionTemplate: "orgs/{org_id}/widgets",
						ParentTemplate: "orgs/{org_id}", CollectionSegment: "widgets",
						Segments: []string{"orgs", "{org_id}", "widgets", "{widget_id}"},
						IDParam:  &model.PathParam{RawName: "widget_id", SnakeName: "widget_id", CamelName: "widgetId", PascalName: "WidgetId"},
					},
					{
						Template: "projects/{project_id}/widgets/{widget_id}", CollectionTemplate: "projects/{project_id}/widgets",
						ParentTemplate: "projects/{project_id}", CollectionSegment: "widgets",
						Segments: []string{"projects", "{project_id}", "widgets", "{widget_id}"},
						IDParam:  &model.PathParam{RawName: "widget_id", SnakeName: "widget_id", CamelName: "widgetId", PascalName: "WidgetId"},
					},
				},
				Fields:       []*model.Field{fName},
				ReadFields:   []*model.Field{fName},
				CreateFields: []*model.Field{fName},
				UpdateFields: []*model.Field{fName},
				Methods: model.ResourceMethods{
					Create: &model.CreateMethod{IsLongRunning: true},
					Get:    &model.GetMethod{},
					List:   &model.ListMethod{ItemsField: "results", NextPageTokenField: "next_page_token"},
					Update: &model.UpdateMethod{IsLongRunning: true},
					Delete: &model.DeleteMethod{IsLongRunning: true},
				},
			},
		},
	}

	files, err := terraform.Generator{}.Generate(spec, gen.Options{Provider: "widgets"})
	require.NoError(t, err)
	byPath := filesByPath(files)

	res := byPath["internal/provider/resource_widget.go"]
	assert.Contains(t, res, `"parent": schema.StringAttribute`)
	assert.Contains(t, res, `^(?:orgs/[^/]+|projects/[^/]+)$`)
	assert.Contains(t, res, `timeouts.Block(ctx, timeouts.Opts{`)
	assert.Contains(t, res, `plan.Timeouts.Create(ctx, 20*time.Minute)`)
	assert.Contains(t, res, `plan.Timeouts.Update(ctx, 20*time.Minute)`)
	assert.Contains(t, res, `state.Timeouts.Delete(ctx, 20*time.Minute)`)
	assert.Contains(t, res, `op.Wait(ctx)`)
}

func TestTerraformGeneratorExternalGoSDKModule(t *testing.T) {
	spec := richFeatureSpec()
	files, err := terraform.Generator{}.Generate(spec, gen.Options{
		Module:      "github.com/acme/terraform-provider-bookstore",
		Provider:    "bookstore",
		GoSDKModule: "github.com/acme/bookstore-go",
	})
	require.NoError(t, err)

	byPath := filesByPath(files)
	for p := range byPath {
		assert.False(t, strings.HasPrefix(p, "internal/sdk/"), "unexpected embedded SDK file %s", p)
	}
	assert.Contains(t, byPath["go.mod"], "github.com/acme/bookstore-go")
	assert.Contains(t, byPath["internal/provider/provider.go"], `sdk "github.com/acme/bookstore-go"`)
	assert.Contains(t, byPath["internal/provider/resource_book.go"], `sdk "github.com/acme/bookstore-go"`)
}

func TestTerraformGeneratorDeterminism(t *testing.T) {
	spec := richFeatureSpec()
	opts := gen.Options{
		Module:          "github.com/acme/terraform-provider-bookstore",
		Provider:        "bookstore",
		RegistryAddress: "registry.terraform.io/acme/bookstore",
	}
	run1, err := terraform.Generator{}.Generate(spec, opts)
	require.NoError(t, err)
	run2, err := terraform.Generator{}.Generate(spec, opts)
	require.NoError(t, err)

	require.Equal(t, len(run1), len(run2))
	for i := range run1 {
		assert.Equal(t, run1[i].Path, run2[i].Path)
		assert.Equal(t, string(run1[i].Content), string(run2[i].Content))
	}
}
