package resource

import (
	"errors"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
)

// ErrAlreadyExists is returned when inserting a resource whose ID or path
// collides with an existing resource in the collection.
var ErrAlreadyExists = errors.New("resource already exists")

// ErrInvalidFilter is returned when a CEL filter expression fails to parse,
// compile, or translate.
var ErrInvalidFilter = errors.New("invalid filter")

// ListOptions controls pagination, skipping, and filtering for Store.List.
type ListOptions struct {
	PageSize  int
	PageToken string
	Skip      int
	Filter    string
}

// StoredResource represents a persisted resource instance.
type StoredResource struct {
	ID         string
	Path       string
	CreateTime string
	UpdateTime string
	Fields     map[string]any
}

// Store persists dynamic resource collections and instances.
type Store interface {
	// EnsureCollection prepares storage for a resource collection (e.g. creating
	// a SQL table or initializing an in-memory map).
	EnsureCollection(plural string, parents []string, schema *openapi.Schema) error
	// DropCollection removes storage for a resource collection.
	DropCollection(plural string) error
	// UpdateCollectionSchema evolves collection storage when properties are
	// added or removed from a resource definition's schema.
	UpdateCollectionSchema(plural string, parents []string, oldSchema, newSchema *openapi.Schema) error

	// Insert stores a new resource instance. Returns ErrAlreadyExists on ID/path collision.
	Insert(plural string, r *StoredResource, parentIDs map[string]string, schema *openapi.Schema) error
	// Get retrieves a resource instance by path, or nil if not found.
	Get(plural string, path string, schema *openapi.Schema) (*StoredResource, error)
	// List returns a page of resource instances matching parentIDs and opts,
	// along with a nextPageToken (empty if there are no more results).
	List(plural string, parentIDs map[string]string, schema *openapi.Schema, opts ListOptions) ([]StoredResource, string, error)
	// Update modifies mutable fields and update_time on an existing resource.
	Update(plural string, path string, fields map[string]any, updateTime string, schema *openapi.Schema) error
	// Delete removes a resource by path. Returns true if a resource was deleted.
	Delete(plural string, path string) (bool, error)
}
