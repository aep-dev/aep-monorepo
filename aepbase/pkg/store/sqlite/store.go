// Package sqlite implements store.Store backed by SQLite.
package sqlite

import (
	"database/sql"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepbase/pkg/db"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/meta"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/oauth"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/operation"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/resource"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/store"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/user"
)

var _ store.Store = (*Store)(nil)

// Store implements store.Store using a SQLite *sql.DB.
type Store struct {
	db          *sql.DB
	resources   *resourceStore
	definitions *definitionStore
	operations  *operationStore
	users       *userStore
	oauth       *oauthStore
}

// Open initializes a SQLite database at dbPath (or ":memory:") and returns a Store.
func Open(dbPath string) (*Store, error) {
	d, err := db.Init(dbPath)
	if err != nil {
		return nil, err
	}
	return Wrap(d), nil
}

// Wrap wraps an already-initialized SQLite *sql.DB as a store.Store.
func Wrap(d *sql.DB) *Store {
	return &Store{
		db:          d,
		resources:   &resourceStore{db: d},
		definitions: &definitionStore{db: d},
		operations:  &operationStore{db: d},
		users:       &userStore{db: d},
		oauth:       &oauthStore{db: d},
	}
}

// DB returns the underlying *sql.DB handle.
func (s *Store) DB() *sql.DB {
	return s.db
}

func (s *Store) Resources() resource.Store   { return s.resources }
func (s *Store) Definitions() meta.Store     { return s.definitions }
func (s *Store) Operations() operation.Store { return s.operations }
func (s *Store) Users() user.Store           { return s.users }
func (s *Store) OAuth() oauth.Store          { return s.oauth }

func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "unique constraint")
}
