package operation

import (
	"fmt"
	"time"
)

// Operation represents a long-running operation.
type Operation struct {
	ID         string         `json:"id"`
	Path       string         `json:"path"`
	Done       bool           `json:"done"`
	Error      map[string]any `json:"error"`
	Response   any            `json:"response"`
	CreateTime string         `json:"create_time"`
}

// Store persists long-running operations.
type Store interface {
	// Insert creates a new operation.
	Insert(op *Operation) error
	// Get retrieves an operation by path, or nil if not found.
	Get(path string) (*Operation, error)
	// GetByID retrieves an operation by ID, or nil if not found.
	GetByID(id string) (*Operation, error)
	// MarkDone updates an operation as completed with a response or error.
	MarkDone(id string, response any, opErr map[string]any) error
	// List returns a paginated list of operations ordered by ID.
	List(pageSize int, pageToken string) ([]Operation, string, error)
}

// GenerateID creates a unique operation ID.
func GenerateID() string {
	return fmt.Sprintf("%x", time.Now().UnixNano())
}

// ToMap converts an Operation to a map for JSON serialization.
func (op *Operation) ToMap() map[string]any {
	m := map[string]any{
		"id":          op.ID,
		"path":        op.Path,
		"done":        op.Done,
		"create_time": op.CreateTime,
	}
	if op.Error != nil {
		m["error"] = op.Error
	}
	if op.Response != nil {
		m["response"] = op.Response
	}
	return m
}
