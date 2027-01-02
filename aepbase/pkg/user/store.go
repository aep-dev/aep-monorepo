package user

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// ErrEmailExists is returned when creating or updating a user whose email
// (or ID) collides with an existing user.
var ErrEmailExists = errors.New("a user with that email already exists")

// Store persists users and authentication tokens.
type Store interface {
	// EnsureTables initializes user and token storage if needed.
	EnsureTables() error
	// InsertUser inserts a new user with its password hash. Returns ErrEmailExists on email/ID collision.
	InsertUser(u *User, passwordHash string) error
	// GetUserByID retrieves a user and its password hash by ID, or (nil, "", nil) if not found.
	GetUserByID(id string) (*User, string, error)
	// GetUserByPath retrieves a user and its password hash by path, or (nil, "", nil) if not found.
	GetUserByPath(path string) (*User, string, error)
	// GetUserByEmail retrieves a user and its password hash by email, or (nil, "", nil) if not found.
	GetUserByEmail(email string) (*User, string, error)
	// ListUsers returns a page of users ordered by ID.
	ListUsers(pageSize int, pageToken string) ([]User, string, error)
	// UpdateUser updates mutable user fields. Returns ErrEmailExists on email collision.
	UpdateUser(id string, fields map[string]string, updateTime string) error
	// DeleteUser deletes a user by ID. Returns true if a user was deleted.
	DeleteUser(id string) (bool, error)
	// CountUsers returns the number of users.
	CountUsers() (int, error)

	// InsertToken stores a new auth token for a user.
	InsertToken(token, userID string) error
	// GetUserByToken looks up the user associated with a token, or nil if invalid.
	GetUserByToken(token string) (*User, error)
	// DeleteToken removes a specific token.
	DeleteToken(token string) error
	// DeleteTokensByUser removes all tokens for a user.
	DeleteTokensByUser(userID string) error
}

// CreateSuperuser inserts a new superuser with the given email, display name,
// and password, and returns the created record. It returns ErrEmailExists if
// the email is already taken.
func CreateSuperuser(s Store, email, displayName, password string) (*User, error) {
	hash, err := HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("hashing password: %w", err)
	}
	id := GenerateID()
	now := time.Now().UTC().Format(time.RFC3339)
	u := &User{
		ID:          id,
		Path:        "users/" + id,
		Email:       email,
		DisplayName: displayName,
		Type:        TypeSuperuser,
		CreateTime:  now,
		UpdateTime:  now,
	}
	if err := s.InsertUser(u, hash); err != nil {
		if errors.Is(err, ErrEmailExists) {
			return nil, ErrEmailExists
		}
		return nil, err
	}
	return u, nil
}

// GenerateToken creates a cryptographically random token string.
func GenerateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// GenerateID creates a hex-encoded nanosecond timestamp ID (matches aepbase pattern).
func GenerateID() string {
	return fmt.Sprintf("%x", time.Now().UnixNano())
}
