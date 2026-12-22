package modelsql

import (
	"reflect"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

// columnMapping links one canonical model field to its persisted db column and
// reflect field path. The Builder builds these once from the cached schema.
type columnMapping struct {
	dbColumn string
	path     []int
}

func mapColumns(schema *model.ModelSchema) ([]columnMapping, map[string]columnMapping, error) {
	fields := schema.Fields()
	columns := make([]columnMapping, 0, len(fields))
	byName := make(map[string]columnMapping, len(fields))

	for _, field := range fields {
		if !field.Persisted || !field.DB.Visible || field.DB.Name == "" {
			continue
		}

		column := columnMapping{
			dbColumn: field.DB.Name,
			path:     append([]int(nil), field.Path...),
		}

		columns = append(columns, column)
		byName[field.Name] = column
	}

	if len(columns) == 0 {
		return nil, nil, errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s has no persisted db columns", schema.Name())
	}

	return columns, byName, nil
}

// scanTargets allocates a fresh T and returns its addressable root plus one
// scan destination per selected db column. Pointer fields receive **Field so
// database/sql can represent NULL, and nil embedded struct pointers along a
// flattened field path are allocated before taking their address.
func scanTargets[T any](columns []columnMapping, typ reflect.Type) (reflect.Value, []any) {
	return scanTargetsOf(columns, typ)
}

func scanTargetsOf(columns []columnMapping, typ reflect.Type) (reflect.Value, []any) {
	root := reflect.New(typ).Elem()
	targets := make([]any, len(columns))

	for i, column := range columns {
		targets[i] = fieldValue(root, column.path).Addr().Interface()
	}

	return root, targets
}

func fieldValue(root reflect.Value, path []int) reflect.Value {
	current := root

	for _, index := range path {
		if current.Kind() == reflect.Pointer {
			if current.IsNil() {
				current.Set(reflect.New(current.Type().Elem()))
			}

			current = current.Elem()
		}

		current = current.Field(index)
	}

	return current
}
