package sqlite

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepbase/pkg/operation"
)

type operationStore struct {
	db *sql.DB
}

var _ operation.Store = (*operationStore)(nil)

func (s *operationStore) Insert(op *operation.Operation) error {
	var errJSON, respJSON sql.NullString
	if op.Error != nil {
		b, err := json.Marshal(op.Error)
		if err != nil {
			return fmt.Errorf("marshaling error: %w", err)
		}
		errJSON = sql.NullString{String: string(b), Valid: true}
	}
	if op.Response != nil {
		b, err := json.Marshal(op.Response)
		if err != nil {
			return fmt.Errorf("marshaling response: %w", err)
		}
		respJSON = sql.NullString{String: string(b), Valid: true}
	}
	done := 0
	if op.Done {
		done = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO _operations (id, path, done, error_json, response_json, create_time) VALUES (?, ?, ?, ?, ?, ?)`,
		op.ID, op.Path, done, errJSON, respJSON, op.CreateTime,
	)
	return err
}

func (s *operationStore) Get(path string) (*operation.Operation, error) {
	row := s.db.QueryRow(`SELECT id, path, done, error_json, response_json, create_time FROM _operations WHERE path = ?`, path)
	return scanOperation(row)
}

func (s *operationStore) GetByID(id string) (*operation.Operation, error) {
	row := s.db.QueryRow(`SELECT id, path, done, error_json, response_json, create_time FROM _operations WHERE id = ?`, id)
	return scanOperation(row)
}

func (s *operationStore) MarkDone(id string, response any, opErr map[string]any) error {
	var respJSON sql.NullString
	if response != nil {
		b, err := json.Marshal(response)
		if err != nil {
			return fmt.Errorf("marshaling response: %w", err)
		}
		respJSON = sql.NullString{String: string(b), Valid: true}
	}
	var errJSON sql.NullString
	if opErr != nil {
		b, err := json.Marshal(opErr)
		if err != nil {
			return fmt.Errorf("marshaling error: %w", err)
		}
		errJSON = sql.NullString{String: string(b), Valid: true}
	}
	_, err := s.db.Exec(
		`UPDATE _operations SET done = 1, response_json = ?, error_json = ? WHERE id = ?`,
		respJSON, errJSON, id,
	)
	return err
}

func (s *operationStore) List(pageSize int, pageToken string) ([]operation.Operation, string, error) {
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
	query := fmt.Sprintf(`SELECT id, path, done, error_json, response_json, create_time FROM _operations%s ORDER BY id LIMIT ?`, where)
	args = append(args, fetchCount)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var results []operation.Operation
	for rows.Next() {
		var op operation.Operation
		var done int
		var errJSON, respJSON sql.NullString
		if err := rows.Scan(&op.ID, &op.Path, &done, &errJSON, &respJSON, &op.CreateTime); err != nil {
			return nil, "", err
		}
		op.Done = done != 0
		if errJSON.Valid {
			json.Unmarshal([]byte(errJSON.String), &op.Error)
		}
		if respJSON.Valid {
			json.Unmarshal([]byte(respJSON.String), &op.Response)
		}
		results = append(results, op)
	}

	nextPageToken := ""
	if len(results) > pageSize {
		lastID := results[pageSize-1].ID
		nextPageToken = base64.StdEncoding.EncodeToString([]byte(lastID))
		results = results[:pageSize]
	}

	return results, nextPageToken, nil
}

func scanOperation(row *sql.Row) (*operation.Operation, error) {
	var op operation.Operation
	var done int
	var errJSON, respJSON sql.NullString
	if err := row.Scan(&op.ID, &op.Path, &done, &errJSON, &respJSON, &op.CreateTime); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	op.Done = done != 0
	if errJSON.Valid {
		json.Unmarshal([]byte(errJSON.String), &op.Error)
	}
	if respJSON.Valid {
		json.Unmarshal([]byte(respJSON.String), &op.Response)
	}
	return &op, nil
}
