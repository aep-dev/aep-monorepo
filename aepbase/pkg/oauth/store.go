package oauth

// Store persists OAuth provider-to-user identity links.
type Store interface {
	// EnsureTables initializes OAuth identity storage if needed.
	EnsureTables() error
	// GetIdentity retrieves an identity link by provider and provider user ID, or nil if not found.
	GetIdentity(provider, providerUserID string) (*Identity, error)
	// InsertIdentity stores a new identity link.
	InsertIdentity(i *Identity) error
}
