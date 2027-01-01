package sqlite

import (
	"database/sql"

	"github.com/aep-dev/aep-monorepo/aepbase/pkg/oauth"
)

type oauthStore struct {
	db *sql.DB
}

var _ oauth.Store = (*oauthStore)(nil)

func (s *oauthStore) EnsureTables() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS _oauth_identities (
		provider TEXT NOT NULL,
		provider_user_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		email TEXT NOT NULL,
		create_time TEXT NOT NULL,
		PRIMARY KEY (provider, provider_user_id)
	)`)
	return err
}

func (s *oauthStore) GetIdentity(provider, providerUserID string) (*oauth.Identity, error) {
	row := s.db.QueryRow(
		"SELECT provider, provider_user_id, user_id, email, create_time FROM _oauth_identities WHERE provider = ? AND provider_user_id = ?",
		provider, providerUserID,
	)
	var i oauth.Identity
	err := row.Scan(&i.Provider, &i.ProviderUserID, &i.UserID, &i.Email, &i.CreateTime)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &i, nil
}

func (s *oauthStore) InsertIdentity(i *oauth.Identity) error {
	_, err := s.db.Exec(
		"INSERT INTO _oauth_identities (provider, provider_user_id, user_id, email, create_time) VALUES (?, ?, ?, ?, ?)",
		i.Provider, i.ProviderUserID, i.UserID, i.Email, i.CreateTime,
	)
	return err
}
