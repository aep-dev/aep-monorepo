package sqlite

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/cel2sql"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/db"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/resource"
	"github.com/google/cel-go/cel"
)

type resourceStore struct {
	db *sql.DB
}

var _ resource.Store = (*resourceStore)(nil)

var standardFields = map[string]bool{
	"id": true, "path": true, "create_time": true, "update_time": true,
}

func (s *resourceStore) EnsureCollection(plural string, parents []string, schema *openapi.Schema) error {
	parentRefs := make([]db.ParentRef, len(parents))
	for i, ps := range parents {
		parentRefs[i] = db.ParentRef{Singular: ps}
	}
	columns := userColumnsFromSchema(schema)
	return db.CreateResourceTable(s.db, plural, parentRefs, columns)
}

func (s *resourceStore) DropCollection(plural string) error {
	return db.DropResourceTable(s.db, plural)
}

func (s *resourceStore) UpdateCollectionSchema(plural string, parents []string, oldSchema, newSchema *openapi.Schema) error {
	var oldProps, newProps openapi.Properties
	if oldSchema != nil {
		oldProps = oldSchema.Properties
	}
	if newSchema != nil {
		newProps = newSchema.Properties
	}

	var added []db.ColumnDef
	var removed []string

	for name, prop := range newProps {
		if standardFields[name] {
			continue
		}
		if _, exists := oldProps[name]; !exists {
			added = append(added, db.ColumnDef{
				Name:    name,
				SQLType: db.SchemaTypeToSQLite(prop.Type, prop.Format),
			})
		}
	}
	for name := range oldProps {
		if standardFields[name] {
			continue
		}
		if _, exists := newProps[name]; !exists {
			removed = append(removed, name)
		}
	}

	for _, col := range added {
		if err := db.AddColumn(s.db, plural, col); err != nil {
			return fmt.Errorf("adding column %q: %w", col.Name, err)
		}
	}

	if len(removed) > 0 {
		parentRefs := make([]db.ParentRef, len(parents))
		for i, ps := range parents {
			parentRefs[i] = db.ParentRef{Singular: ps}
		}
		keepCols := userColumnsFromSchema(newSchema)
		if err := db.RemoveColumns(s.db, plural, parentRefs, keepCols); err != nil {
			return fmt.Errorf("removing columns: %w", err)
		}
	}

	return nil
}

func (s *resourceStore) Insert(plural string, r *resource.StoredResource, parentIDs map[string]string, schema *openapi.Schema) error {
	tableName := db.SanitizeTableName(plural)
	colNames := []string{"id", "path", "create_time", "update_time"}
	placeholders := []string{"?", "?", "?", "?"}
	values := []any{r.ID, r.Path, r.CreateTime, r.UpdateTime}

	for parentParam, parentID := range parentIDs {
		colNames = append(colNames, db.SanitizeTableName(parentParam))
		placeholders = append(placeholders, "?")
		values = append(values, parentID)
	}

	for _, propName := range schemaPropertyNames(schema) {
		colNames = append(colNames, propName)
		placeholders = append(placeholders, "?")
		values = append(values, bindFieldValue(r.Fields[propName], schema, propName))
	}

	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		tableName, strings.Join(colNames, ", "), strings.Join(placeholders, ", "))
	_, err := s.db.Exec(query, values...)
	if err != nil {
		if isUniqueConstraintError(err) {
			return fmt.Errorf("%w: %v", resource.ErrAlreadyExists, err)
		}
		return err
	}
	return nil
}

func (s *resourceStore) Get(plural string, path string, schema *openapi.Schema) (*resource.StoredResource, error) {
	tableName := db.SanitizeTableName(plural)
	propNames := schemaPropertyNames(schema)
	selectCols := append([]string{"id", "path", "create_time", "update_time"}, propNames...)

	query := fmt.Sprintf("SELECT %s FROM %s WHERE path = ?", strings.Join(selectCols, ", "), tableName)
	row := s.db.QueryRow(query, path)

	r := &resource.StoredResource{Fields: make(map[string]any)}
	scanDest := make([]any, len(selectCols))
	scanDest[0] = &r.ID
	scanDest[1] = &r.Path
	scanDest[2] = &r.CreateTime
	scanDest[3] = &r.UpdateTime
	fieldPtrs := make([]any, len(propNames))
	for i := range propNames {
		fieldPtrs[i] = new(any)
		scanDest[4+i] = fieldPtrs[i]
	}

	if err := row.Scan(scanDest...); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	for i, name := range propNames {
		val := *(fieldPtrs[i].(*any))
		r.Fields[name] = coerceFieldValue(val, schema, name)
	}
	return r, nil
}

func (s *resourceStore) List(plural string, parentIDs map[string]string, schema *openapi.Schema, opts resource.ListOptions) ([]resource.StoredResource, string, error) {
	tableName := db.SanitizeTableName(plural)
	propNames := schemaPropertyNames(schema)
	selectCols := append([]string{"id", "path", "create_time", "update_time"}, propNames...)

	var whereClauses []string
	var args []any

	for parentParam, parentID := range parentIDs {
		whereClauses = append(whereClauses, fmt.Sprintf("%s = ?", db.SanitizeTableName(parentParam)))
		args = append(args, parentID)
	}

	if opts.PageToken != "" {
		cursor, err := base64.StdEncoding.DecodeString(opts.PageToken)
		if err == nil && len(cursor) > 0 {
			whereClauses = append(whereClauses, "id > ?")
			args = append(args, string(cursor))
		}
	}

	// CEL filter support: parse CEL expression and convert to SQL.
	if opts.Filter != "" {
		sqlFilter, err := celFilterToSQL(opts.Filter, schema)
		if err != nil {
			return nil, "", fmt.Errorf("%w: %v", resource.ErrInvalidFilter, err)
		}
		if sqlFilter != "" {
			whereClauses = append(whereClauses, sqlFilter)
		}
	}

	where := ""
	if len(whereClauses) > 0 {
		where = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	// Fetch enough to handle skip + page + one extra for next-page detection.
	fetchCount := opts.Skip + opts.PageSize + 1
	query := fmt.Sprintf("SELECT %s FROM %s%s ORDER BY id LIMIT ?",
		strings.Join(selectCols, ", "), tableName, where)
	args = append(args, fetchCount)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var results []resource.StoredResource
	for rows.Next() {
		r := resource.StoredResource{Fields: make(map[string]any)}
		scanDest := make([]any, len(selectCols))
		scanDest[0] = &r.ID
		scanDest[1] = &r.Path
		scanDest[2] = &r.CreateTime
		scanDest[3] = &r.UpdateTime
		fieldPtrs := make([]any, len(propNames))
		for i := range propNames {
			fieldPtrs[i] = new(any)
			scanDest[4+i] = fieldPtrs[i]
		}
		if err := rows.Scan(scanDest...); err != nil {
			return nil, "", err
		}
		for i, name := range propNames {
			val := *(fieldPtrs[i].(*any))
			r.Fields[name] = coerceFieldValue(val, schema, name)
		}
		results = append(results, r)
	}

	// Apply skip: drop the first N results.
	if opts.Skip > 0 && opts.Skip < len(results) {
		results = results[opts.Skip:]
	} else if opts.Skip >= len(results) {
		return []resource.StoredResource{}, "", nil
	}

	nextPageToken := ""
	if len(results) > opts.PageSize {
		lastID := results[opts.PageSize-1].ID
		nextPageToken = base64.StdEncoding.EncodeToString([]byte(lastID))
		results = results[:opts.PageSize]
	}

	return results, nextPageToken, nil
}

func (s *resourceStore) Update(plural string, path string, fields map[string]any, updateTime string, schema *openapi.Schema) error {
	tableName := db.SanitizeTableName(plural)
	var setClauses []string
	var args []any

	setClauses = append(setClauses, "update_time = ?")
	args = append(args, updateTime)

	for _, propName := range schemaPropertyNames(schema) {
		if v, ok := fields[propName]; ok {
			setClauses = append(setClauses, fmt.Sprintf("%s = ?", propName))
			args = append(args, bindFieldValue(v, schema, propName))
		}
	}

	args = append(args, path)
	query := fmt.Sprintf("UPDATE %s SET %s WHERE path = ?", tableName, strings.Join(setClauses, ", "))
	_, err := s.db.Exec(query, args...)
	return err
}

func (s *resourceStore) Delete(plural string, path string) (bool, error) {
	tableName := db.SanitizeTableName(plural)
	result, err := s.db.Exec(fmt.Sprintf("DELETE FROM %s WHERE path = ?", tableName), path)
	if err != nil {
		return false, err
	}
	n, _ := result.RowsAffected()
	return n > 0, nil
}

// bindFieldValue prepares a field value for the SQL driver. The Go SQLite
// driver doesn't know how to bind structured types (maps, slices), so we
// JSON-marshal `object` and `array` fields to a string. coerceFieldValue
// reverses this on read.
func bindFieldValue(val any, schema *openapi.Schema, name string) any {
	if val == nil {
		return nil
	}
	prop, ok := schema.Properties[name]
	if !ok {
		return val
	}
	switch prop.Type {
	case "object", "array":
		switch v := val.(type) {
		case string:
			return v
		case []byte:
			return v
		case json.RawMessage:
			return string(v)
		}
		b, err := json.Marshal(val)
		if err != nil {
			return val
		}
		return string(b)
	}
	return val
}

// coerceFieldValue converts SQLite-stored values back to their schema types.
func coerceFieldValue(val any, schema *openapi.Schema, name string) any {
	prop, ok := schema.Properties[name]
	if !ok {
		return val
	}
	switch prop.Type {
	case "boolean":
		switch v := val.(type) {
		case int64:
			return v != 0
		case float64:
			return v != 0
		}
	case "object", "array":
		if s, ok := val.(string); ok && s != "" {
			return json.RawMessage(s)
		}
	}
	return val
}

// celFilterToSQL compiles a CEL filter expression and converts it to a SQL
// WHERE clause. The CEL environment is built from the schema properties so
// only known fields can be referenced.
func celFilterToSQL(filter string, schema *openapi.Schema) (string, error) {
	var opts []cel.EnvOption
	for name, prop := range schema.Properties {
		if standardFields[name] {
			continue
		}
		opts = append(opts, cel.Variable(name, schemaTypeToCEL(prop.Type)))
	}
	env, err := cel.NewEnv(opts...)
	if err != nil {
		return "", fmt.Errorf("creating CEL environment: %w", err)
	}
	return cel2sql.Convert(env, filter)
}

// schemaTypeToCEL maps OpenAPI schema types to CEL types.
func schemaTypeToCEL(schemaType string) *cel.Type {
	switch schemaType {
	case "integer":
		return cel.IntType
	case "number":
		return cel.DoubleType
	case "boolean":
		return cel.BoolType
	default:
		return cel.StringType
	}
}

func schemaPropertyNames(schema *openapi.Schema) []string {
	var names []string
	if schema == nil {
		return names
	}
	for name := range schema.Properties {
		if standardFields[name] {
			continue
		}
		names = append(names, name)
	}
	return names
}

func userColumnsFromSchema(schema *openapi.Schema) []db.ColumnDef {
	var cols []db.ColumnDef
	if schema == nil {
		return cols
	}
	for name, prop := range schema.Properties {
		if standardFields[name] {
			continue
		}
		cols = append(cols, db.ColumnDef{
			Name:    name,
			SQLType: db.SchemaTypeToSQLite(prop.Type, prop.Format),
		})
	}
	return cols
}
