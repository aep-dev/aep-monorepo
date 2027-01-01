package sqlite

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/aep-dev/aep-monorepo/aepbase/pkg/meta"
)

type definitionStore struct {
	db *sql.DB
}

var _ meta.Store = (*definitionStore)(nil)

func (s *definitionStore) Insert(def *meta.ResourceDefinition) error {
	schemaJSON, _ := json.Marshal(def.Schema)
	parentsJSON, _ := json.Marshal(def.Parents)
	examplesJSON, _ := json.Marshal(def.Examples)
	enumsJSON, _ := json.Marshal(def.Enums)
	fileFieldsJSON, _ := json.Marshal(def.FileFields)
	singletonInt := 0
	if def.Singleton {
		singletonInt = 1
	}
	_, err := s.db.Exec(
		"INSERT INTO _aep_resource_definitions (id, singular, plural, description, examples_json, schema_json, parents_json, enums_json, file_fields_json, singleton, create_time, update_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		def.ID, def.Singular, def.Plural, def.Description, string(examplesJSON), string(schemaJSON), string(parentsJSON), string(enumsJSON), string(fileFieldsJSON), singletonInt, def.CreateTime, def.UpdateTime,
	)
	return err
}

func (s *definitionStore) Save(def *meta.ResourceDefinition) error {
	if def.ID == "" {
		def.ID = def.Singular
	}
	def.Path = "aep-resource-definitions/" + def.ID
	now := time.Now().UTC().Format(time.RFC3339)
	if def.CreateTime == "" {
		def.CreateTime = now
	}
	if def.UpdateTime == "" {
		def.UpdateTime = now
	}
	if existing, err := s.GetBySingular(def.Singular); err != nil {
		return err
	} else if existing != nil {
		return nil
	}
	if existing, err := s.GetByID(def.ID); err != nil {
		return err
	} else if existing != nil {
		return nil
	}
	return s.Insert(def)
}

func (s *definitionStore) GetByID(id string) (*meta.ResourceDefinition, error) {
	row := s.db.QueryRow("SELECT id, singular, plural, description, examples_json, schema_json, parents_json, enums_json, file_fields_json, singleton, create_time, update_time FROM _aep_resource_definitions WHERE id = ?", id)
	return scanDefinition(row)
}

func (s *definitionStore) GetBySingular(singular string) (*meta.ResourceDefinition, error) {
	row := s.db.QueryRow("SELECT id, singular, plural, description, examples_json, schema_json, parents_json, enums_json, file_fields_json, singleton, create_time, update_time FROM _aep_resource_definitions WHERE singular = ?", singular)
	return scanDefinition(row)
}

func (s *definitionStore) List(limit int, cursor string) ([]meta.ResourceDefinition, error) {
	var rows *sql.Rows
	var err error
	if cursor != "" {
		rows, err = s.db.Query(
			"SELECT id, singular, plural, description, examples_json, schema_json, parents_json, enums_json, file_fields_json, singleton, create_time, update_time FROM _aep_resource_definitions WHERE id > ? ORDER BY id LIMIT ?",
			cursor, limit,
		)
	} else {
		rows, err = s.db.Query(
			"SELECT id, singular, plural, description, examples_json, schema_json, parents_json, enums_json, file_fields_json, singleton, create_time, update_time FROM _aep_resource_definitions ORDER BY id LIMIT ?",
			limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var defs []meta.ResourceDefinition
	for rows.Next() {
		var def meta.ResourceDefinition
		var schemaJSON, parentsJSON, examplesJSON, enumsJSON, fileFieldsJSON string
		var singletonInt int
		if err := rows.Scan(&def.ID, &def.Singular, &def.Plural, &def.Description, &examplesJSON, &schemaJSON, &parentsJSON, &enumsJSON, &fileFieldsJSON, &singletonInt, &def.CreateTime, &def.UpdateTime); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(schemaJSON), &def.Schema)
		json.Unmarshal([]byte(parentsJSON), &def.Parents)
		json.Unmarshal([]byte(examplesJSON), &def.Examples)
		if enumsJSON != "" {
			json.Unmarshal([]byte(enumsJSON), &def.Enums)
		}
		if fileFieldsJSON != "" {
			json.Unmarshal([]byte(fileFieldsJSON), &def.FileFields)
		}
		def.Singleton = singletonInt != 0
		def.Path = "aep-resource-definitions/" + def.ID
		defs = append(defs, def)
	}
	return defs, nil
}

func (s *definitionStore) Update(def *meta.ResourceDefinition) error {
	schemaJSON, _ := json.Marshal(def.Schema)
	examplesJSON, _ := json.Marshal(def.Examples)
	enumsJSON, _ := json.Marshal(def.Enums)
	fileFieldsJSON, _ := json.Marshal(def.FileFields)
	_, err := s.db.Exec(
		"UPDATE _aep_resource_definitions SET description = ?, examples_json = ?, schema_json = ?, enums_json = ?, file_fields_json = ?, update_time = ? WHERE id = ?",
		def.Description, string(examplesJSON), string(schemaJSON), string(enumsJSON), string(fileFieldsJSON), def.UpdateTime, def.ID,
	)
	return err
}

func (s *definitionStore) Delete(id string) error {
	_, err := s.db.Exec("DELETE FROM _aep_resource_definitions WHERE id = ?", id)
	return err
}

func (s *definitionStore) LoadAll() ([]meta.ResourceDefinition, error) {
	return s.List(10000, "")
}

func scanDefinition(row *sql.Row) (*meta.ResourceDefinition, error) {
	var def meta.ResourceDefinition
	var schemaJSON, parentsJSON, examplesJSON, enumsJSON, fileFieldsJSON string
	var singletonInt int
	err := row.Scan(&def.ID, &def.Singular, &def.Plural, &def.Description, &examplesJSON, &schemaJSON, &parentsJSON, &enumsJSON, &fileFieldsJSON, &singletonInt, &def.CreateTime, &def.UpdateTime)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	json.Unmarshal([]byte(schemaJSON), &def.Schema)
	json.Unmarshal([]byte(parentsJSON), &def.Parents)
	json.Unmarshal([]byte(examplesJSON), &def.Examples)
	if enumsJSON != "" {
		json.Unmarshal([]byte(enumsJSON), &def.Enums)
	}
	if fileFieldsJSON != "" {
		json.Unmarshal([]byte(fileFieldsJSON), &def.FileFields)
	}
	def.Singleton = singletonInt != 0
	def.Path = "aep-resource-definitions/" + def.ID
	return &def, nil
}
