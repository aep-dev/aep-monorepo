package sqlite

import (
	"database/sql"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/aep-dev/aep-monorepo/aepbase/pkg/user"
)

type userStore struct {
	db *sql.DB
}

var _ user.Store = (*userStore)(nil)

func (s *userStore) EnsureTables() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS _users (
		id TEXT PRIMARY KEY,
		path TEXT UNIQUE NOT NULL,
		email TEXT UNIQUE NOT NULL,
		display_name TEXT NOT NULL DEFAULT '',
		type TEXT NOT NULL,
		password_hash TEXT NOT NULL,
		create_time TEXT NOT NULL,
		update_time TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("creating users table: %w", err)
	}
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS _tokens (
		token TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		create_time TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("creating tokens table: %w", err)
	}
	return nil
}

func (s *userStore) InsertUser(u *user.User, passwordHash string) error {
	_, err := s.db.Exec(
		"INSERT INTO _users (id, path, email, display_name, type, password_hash, create_time, update_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		u.ID, u.Path, u.Email, u.DisplayName, u.Type, passwordHash, u.CreateTime, u.UpdateTime,
	)
	if err != nil {
		if isUniqueConstraintError(err) {
			return fmt.Errorf("%w: %v", user.ErrEmailExists, err)
		}
		return err
	}
	return nil
}

func (s *userStore) GetUserByID(id string) (*user.User, string, error) {
	return scanUser(s.db.QueryRow("SELECT id, path, email, display_name, type, password_hash, create_time, update_time FROM _users WHERE id = ?", id))
}

func (s *userStore) GetUserByPath(path string) (*user.User, string, error) {
	return scanUser(s.db.QueryRow("SELECT id, path, email, display_name, type, password_hash, create_time, update_time FROM _users WHERE path = ?", path))
}

func (s *userStore) GetUserByEmail(email string) (*user.User, string, error) {
	return scanUser(s.db.QueryRow("SELECT id, path, email, display_name, type, password_hash, create_time, update_time FROM _users WHERE email = ?", email))
}

func (s *userStore) ListUsers(pageSize int, pageToken string) ([]user.User, string, error) {
	var whereClauses []string
	var args []any

	if pageToken != "" {
		cursor, err := base64.StdEncoding.DecodeString(pageToken)
		if err == nil && len(cursor) > 0 {
			whereClauses = append(whereClauses, "id > ?")
			args = append(args, string(cursor))
		}
	}

	where := ""
	if len(whereClauses) > 0 {
		where = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	fetchCount := pageSize + 1
	query := fmt.Sprintf("SELECT id, path, email, display_name, type, create_time, update_time FROM _users%s ORDER BY id LIMIT ?", where)
	args = append(args, fetchCount)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var results []user.User
	for rows.Next() {
		var u user.User
		if err := rows.Scan(&u.ID, &u.Path, &u.Email, &u.DisplayName, &u.Type, &u.CreateTime, &u.UpdateTime); err != nil {
			return nil, "", err
		}
		results = append(results, u)
	}

	nextPageToken := ""
	if len(results) > pageSize {
		lastID := results[pageSize-1].ID
		nextPageToken = base64.StdEncoding.EncodeToString([]byte(lastID))
		results = results[:pageSize]
	}

	return results, nextPageToken, nil
}

func (s *userStore) UpdateUser(id string, fields map[string]string, updateTime string) error {
	var setClauses []string
	var args []any

	setClauses = append(setClauses, "update_time = ?")
	args = append(args, updateTime)

	for col, val := range fields {
		setClauses = append(setClauses, col+" = ?")
		args = append(args, val)
	}

	args = append(args, id)
	query := fmt.Sprintf("UPDATE _users SET %s WHERE id = ?", strings.Join(setClauses, ", "))
	_, err := s.db.Exec(query, args...)
	if err != nil {
		if isUniqueConstraintError(err) {
			return fmt.Errorf("%w: %v", user.ErrEmailExists, err)
		}
		return err
	}
	return nil
}

func (s *userStore) DeleteUser(id string) (bool, error) {
	result, err := s.db.Exec("DELETE FROM _users WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := result.RowsAffected()
	return n > 0, nil
}

func (s *userStore) CountUsers() (int, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM _users").Scan(&count)
	return count, err
}

func (s *userStore) InsertToken(token, userID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec("INSERT INTO _tokens (token, user_id, create_time) VALUES (?, ?, ?)", token, userID, now)
	return err
}

func (s *userStore) GetUserByToken(token string) (*user.User, error) {
	row := s.db.QueryRow(
		"SELECT u.id, u.path, u.email, u.display_name, u.type, u.create_time, u.update_time FROM _users u INNER JOIN _tokens t ON u.id = t.user_id WHERE t.token = ?",
		token,
	)
	var u user.User
	err := row.Scan(&u.ID, &u.Path, &u.Email, &u.DisplayName, &u.Type, &u.CreateTime, &u.UpdateTime)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *userStore) DeleteToken(token string) error {
	_, err := s.db.Exec("DELETE FROM _tokens WHERE token = ?", token)
	return err
}

func (s *userStore) DeleteTokensByUser(userID string) error {
	_, err := s.db.Exec("DELETE FROM _tokens WHERE user_id = ?", userID)
	return err
}

func scanUser(row *sql.Row) (*user.User, string, error) {
	var u user.User
	var passwordHash string
	err := row.Scan(&u.ID, &u.Path, &u.Email, &u.DisplayName, &u.Type, &passwordHash, &u.CreateTime, &u.UpdateTime)
	if err == sql.ErrNoRows {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	return &u, passwordHash, nil
}
