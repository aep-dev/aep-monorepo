package meta

// Store persists dynamic resource definitions.
type Store interface {
	// Insert stores a new resource definition.
	Insert(def *ResourceDefinition) error
	// Save persists a resource definition if it does not already exist
	// (matched by singular name or ID), populating ID, Path, CreateTime,
	// and UpdateTime defaults when unset.
	Save(def *ResourceDefinition) error
	// GetByID retrieves a resource definition by ID, or nil if not found.
	GetByID(id string) (*ResourceDefinition, error)
	// GetBySingular retrieves a resource definition by singular name, or nil if not found.
	GetBySingular(singular string) (*ResourceDefinition, error)
	// List returns up to limit definitions ordered by ID, starting strictly after cursor (if non-empty).
	List(limit int, cursor string) ([]ResourceDefinition, error)
	// Update persists changes to an existing resource definition.
	Update(def *ResourceDefinition) error
	// Delete removes a resource definition by ID.
	Delete(id string) error
	// LoadAll returns all persisted resource definitions.
	LoadAll() ([]ResourceDefinition, error)
}
