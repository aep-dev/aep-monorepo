// Package store defines the composite storage interface used by aepbase.
package store

import (
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/meta"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/oauth"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/operation"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/resource"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/user"
)

// Store aggregates all domain-level storage backends used by an aepbase State.
type Store interface {
	Resources() resource.Store
	Definitions() meta.Store
	Operations() operation.Store
	Users() user.Store
	OAuth() oauth.Store
	Close() error
}
