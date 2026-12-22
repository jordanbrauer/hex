package modelsql

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/doug-martin/goqu/v9"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/str"
)

// includeNode is one relation include in the eager-load tree. Children hold
// dotted-path continuations resolved against the target schema.
type includeNode struct {
	field    model.Field
	schema   *model.ModelSchema
	children map[string]*includeNode
}

// includeTree parses validated dotted include paths into a merged relation
// tree so shared prefixes load their target rows once.
func (b *Builder[T]) includeTree(paths []string) (map[string]*includeNode, error) {
	roots := make(map[string]*includeNode)

	for _, path := range paths {
		currentSchema := b.schema
		level := roots

		for _, part := range strings.Split(path, ".") {
			field, ok := currentSchema.Field(part)
			if !ok {
				return nil, errors.Newf(errors.CodeInvalidArgument,
					"modelsql: model %s: relation %q in include path %q is not declared",
					b.schema.Name(), part, path)
			}

			if field.Relation == nil {
				return nil, errors.Newf(errors.CodeInvalidArgument,
					"modelsql: model %s: field %q in include path %q is not a relation",
					b.schema.Name(), part, path)
			}

			node, ok := level[part]
			if !ok {
				targetSchema, err := b.schemas.Schema(field.Relation.Target)
				if err != nil {
					return nil, errors.Newf(errors.CodeInvalidArgument,
						"modelsql: model %s: relation %q target %s cannot be reflected: %v",
						b.schema.Name(), part, field.Relation.Target, err)
				}

				node = &includeNode{
					field:    field,
					schema:   targetSchema,
					children: make(map[string]*includeNode),
				}
				level[part] = node
			}

			level = node.children
			currentSchema = node.schema
		}
	}

	return roots, nil
}

type relationLoader struct {
	ctx  context.Context
	conn queryer
	qb   goqu.DialectWrapper
}

// loadQueryIncludes eager-loads includes into items in place using the same
// connection (and therefore active transaction) that fetched the root rows.
func loadQueryIncludes[T any](
	ctx context.Context,
	conn queryer,
	qb goqu.DialectWrapper,
	schema *model.ModelSchema,
	includes map[string]*includeNode,
	items []T,
) error {
	if len(items) == 0 || len(includes) == 0 {
		return nil
	}

	slice := reflect.ValueOf(items)
	parents := make([]reflect.Value, len(items))
	for i := range parents {
		parents[i] = slice.Index(i)
	}

	loader := relationLoader{ctx: ctx, conn: conn, qb: qb}

	return loader.load(parents, schema, includes)
}

func (l *relationLoader) load(
	parents []reflect.Value,
	schema *model.ModelSchema,
	includes map[string]*includeNode,
) error {
	if len(parents) == 0 || len(includes) == 0 {
		return nil
	}

	names := make([]string, 0, len(includes))
	for name := range includes {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		node := includes[name]
		if node == nil {
			continue
		}

		assign, related, err := l.loadRelation(parents, schema, node)
		if err != nil {
			return err
		}

		if len(node.children) > 0 && len(related) > 0 {
			if err := l.load(related, node.schema, node.children); err != nil {
				return err
			}
		}

		assign()
	}

	return nil
}

func (l *relationLoader) loadRelation(
	parents []reflect.Value,
	schema *model.ModelSchema,
	node *includeNode,
) (func(), []reflect.Value, error) {
	switch node.field.Relation.Kind {
	case model.BelongsTo:
		return l.loadBelongsTo(parents, schema, node)
	case model.HasMany:
		return l.loadHasMany(parents, schema, node)
	case model.ManyToMany:
		return l.loadManyToMany(parents, schema, node)
	default:
		return nil, nil, errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s: unsupported relation kind %q", schema.Name(), node.field.Relation.Kind)
	}
}

type relationTable struct {
	table      string
	columns    []columnMapping
	byName     map[string]columnMapping
	selectCols []any
}

func (l *relationLoader) tablePlan(schema *model.ModelSchema) (*relationTable, error) {
	columns, byName, err := mapColumns(schema)
	if err != nil {
		return nil, err
	}

	selectCols := make([]any, len(columns))
	for i, column := range columns {
		selectCols[i] = column.dbColumn
	}

	return &relationTable{
		table:      schema.Table(),
		columns:    columns,
		byName:     byName,
		selectCols: selectCols,
	}, nil
}

func relationKeyField(schema *model.ModelSchema, name string) (model.Field, error) {
	field, ok := schema.Field(name)
	if !ok {
		return model.Field{}, errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s: relation key %q is not declared", schema.Name(), name)
	}

	if !field.Persisted {
		return model.Field{}, errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s: relation key %q is not persisted", schema.Name(), name)
	}

	return field, nil
}

func tableColumn(plan *relationTable, schema *model.ModelSchema, field model.Field) (string, error) {
	column, ok := plan.byName[field.Name]
	if !ok {
		return "", errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s: relation field %q has no db mapping", schema.Name(), field.Name)
	}

	return column.dbColumn, nil
}

func (l *relationLoader) selectRows(
	plan *relationTable,
	whereColumn string,
	args []any,
	target reflect.Type,
) ([]reflect.Value, error) {
	if len(args) == 0 {
		return nil, nil
	}

	dataset := l.qb.From(plan.table).
		Select(plan.selectCols...).
		Where(goqu.C(whereColumn).In(args...))

	sqlText, params, err := dataset.Prepared(true).ToSQL()
	if err != nil {
		return nil, fmt.Errorf("modelsql: build relation select %s: %w", plan.table, err)
	}

	rows, err := l.conn.QueryContext(l.ctx, sqlText, params...)
	if err != nil {
		return nil, fmt.Errorf("modelsql: select relation %s: %w", plan.table, err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]reflect.Value, 0)

	for rows.Next() {
		root, targets := scanTargetsOf(plan.columns, target)
		if err := rows.Scan(targets...); err != nil {
			return nil, fmt.Errorf("modelsql: scan relation %s: %w", plan.table, err)
		}

		out = append(out, root)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("modelsql: read relation %s: %w", plan.table, err)
	}

	return out, nil
}

func (l *relationLoader) loadBelongsTo(
	parents []reflect.Value,
	schema *model.ModelSchema,
	node *includeNode,
) (func(), []reflect.Value, error) {
	relation := node.field.Relation

	keyField, err := relationKeyField(schema, relation.Key)
	if err != nil {
		return nil, nil, err
	}

	primary, ok := node.schema.Primary()
	if !ok {
		return nil, nil, errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s: relation target has no primary field", node.schema.Name())
	}

	plan, err := l.tablePlan(node.schema)
	if err != nil {
		return nil, nil, err
	}

	primaryColumn, err := tableColumn(plan, node.schema, primary)
	if err != nil {
		return nil, nil, err
	}

	parentKeys, hasKey, args := collectKeys(parents, keyField.Path)
	if len(args) == 0 {
		return func() {}, nil, nil
	}

	rows, err := l.selectRows(plan, primaryColumn, args, relation.Target)
	if err != nil {
		return nil, nil, err
	}

	targets, related := indexRowsByKey(rows, primary.Path)
	assign := func() {
		assignBelongsTo(parents, node.field.Path, parentKeys, hasKey, targets)
	}

	return assign, related, nil
}

func assignBelongsTo(
	parents []reflect.Value,
	path []int,
	parentKeys []string,
	hasKey []bool,
	targets map[string]reflect.Value,
) {
	for i, parent := range parents {
		if !hasKey[i] {
			continue
		}

		target, ok := targets[parentKeys[i]]
		if !ok {
			continue
		}

		fieldVal := fieldValue(parent, path)
		if fieldVal.Kind() == reflect.Pointer {
			pointer := reflect.New(fieldVal.Type().Elem())
			pointer.Elem().Set(target)
			fieldVal.Set(pointer)
			continue
		}

		fieldVal.Set(target)
	}
}

func (l *relationLoader) loadHasMany(
	parents []reflect.Value,
	schema *model.ModelSchema,
	node *includeNode,
) (func(), []reflect.Value, error) {
	relation := node.field.Relation

	primary, ok := schema.Primary()
	if !ok {
		return nil, nil, errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s: relation owner has no primary field", schema.Name())
	}

	keyField, err := relationKeyField(node.schema, relation.Key)
	if err != nil {
		return nil, nil, err
	}

	plan, err := l.tablePlan(node.schema)
	if err != nil {
		return nil, nil, err
	}

	keyColumn, err := tableColumn(plan, node.schema, keyField)
	if err != nil {
		return nil, nil, err
	}

	_, _, args := collectKeys(parents, primary.Path)
	if len(args) == 0 {
		return sliceAssigner(parents, node, primary, nil), nil, nil
	}

	rows, err := l.selectRows(plan, keyColumn, args, relation.Target)
	if err != nil {
		return nil, nil, err
	}

	grouped := make(map[string][]reflect.Value)
	related := make([]reflect.Value, 0, len(rows))

	for _, row := range rows {
		key, ok := rowKey(row, keyField.Path)
		if !ok {
			continue
		}

		grouped[key] = append(grouped[key], row)
		related = append(related, row)
	}

	return sliceAssigner(parents, node, primary, grouped), related, nil
}

func (l *relationLoader) loadManyToMany(
	parents []reflect.Value,
	schema *model.ModelSchema,
	node *includeNode,
) (func(), []reflect.Value, error) {
	relation := node.field.Relation

	primary, ok := schema.Primary()
	if !ok {
		return nil, nil, errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s: relation owner has no primary field", schema.Name())
	}

	targetPrimary, ok := node.schema.Primary()
	if !ok {
		return nil, nil, errors.Newf(errors.CodeInvalidArgument,
			"modelsql: model %s: relation target has no primary field", node.schema.Name())
	}

	plan, err := l.tablePlan(node.schema)
	if err != nil {
		return nil, nil, err
	}

	targetColumn, err := tableColumn(plan, node.schema, targetPrimary)
	if err != nil {
		return nil, nil, err
	}

	_, _, args := collectKeys(parents, primary.Path)
	if len(args) == 0 {
		return sliceAssigner(parents, node, primary, nil), nil, nil
	}

	ownerPivot := str.Singular(str.SnakeCase(schema.Name())) + "_id"
	targetPivot := relation.TargetName + "_id"

	pivotLinks, targetArgs, err := l.loadPivotLinks(relation.Pivot, ownerPivot, targetPivot, args, primary, targetPrimary)
	if err != nil {
		return nil, nil, err
	}

	if len(targetArgs) == 0 {
		return sliceAssigner(parents, node, primary, nil), nil, nil
	}

	targetRows, err := l.selectRows(plan, targetColumn, targetArgs, relation.Target)
	if err != nil {
		return nil, nil, err
	}

	targets, related := indexRowsByKey(targetRows, targetPrimary.Path)
	grouped := groupPivotTargets(pivotLinks, targets)

	return sliceAssigner(parents, node, primary, grouped), related, nil
}

func (l *relationLoader) loadPivotLinks(
	pivot, ownerColumn, targetColumn string,
	args []any,
	primary, targetPrimary model.Field,
) (map[string][]string, []any, error) {
	dataset := l.qb.From(pivot).
		Select(goqu.C(ownerColumn), goqu.C(targetColumn)).
		Where(goqu.C(ownerColumn).In(args...))

	sqlText, params, err := dataset.Prepared(true).ToSQL()
	if err != nil {
		return nil, nil, fmt.Errorf("modelsql: build relation pivot %s: %w", pivot, err)
	}

	rows, err := l.conn.QueryContext(l.ctx, sqlText, params...)
	if err != nil {
		return nil, nil, fmt.Errorf("modelsql: select relation pivot %s: %w", pivot, err)
	}
	defer func() { _ = rows.Close() }()

	links := make(map[string][]string)
	targetArgs := make([]any, 0)
	seenTargets := make(map[string]bool)

	for rows.Next() {
		ownerValue := reflect.New(primary.Type)
		targetValue := reflect.New(targetPrimary.Type)
		if err := rows.Scan(ownerValue.Interface(), targetValue.Interface()); err != nil {
			return nil, nil, fmt.Errorf("modelsql: scan relation pivot %s: %w", pivot, err)
		}

		ownerKey, ok := valueKey(ownerValue.Elem())
		if !ok {
			continue
		}

		targetKey, ok := valueKey(targetValue.Elem())
		if !ok {
			continue
		}

		links[ownerKey] = append(links[ownerKey], targetKey)

		if !seenTargets[targetKey] {
			seenTargets[targetKey] = true
			targetArgs = append(targetArgs, keyArg(targetValue.Elem()))
		}
	}

	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("modelsql: read relation pivot %s: %w", pivot, err)
	}

	return links, targetArgs, nil
}

func groupPivotTargets(links map[string][]string, targets map[string]reflect.Value) map[string][]reflect.Value {
	grouped := make(map[string][]reflect.Value, len(links))

	for ownerKey, targetKeys := range links {
		items := make([]reflect.Value, 0, len(targetKeys))
		for _, targetKey := range targetKeys {
			if target, ok := targets[targetKey]; ok {
				items = append(items, target)
			}
		}
		grouped[ownerKey] = items
	}

	return grouped
}

func collectKeys(parents []reflect.Value, path []int) ([]string, []bool, []any) {
	keys := make([]string, len(parents))
	hasKey := make([]bool, len(parents))
	seen := make(map[string]bool)
	args := make([]any, 0)

	for i, parent := range parents {
		value, ok := readField(parent, path)
		if !ok {
			continue
		}

		key, ok := valueKey(value)
		if !ok {
			continue
		}

		keys[i] = key
		hasKey[i] = true

		if !seen[key] {
			seen[key] = true
			args = append(args, keyArg(value))
		}
	}

	return keys, hasKey, args
}

func rowKey(row reflect.Value, path []int) (string, bool) {
	value, ok := readField(row, path)
	if !ok {
		return "", false
	}

	return valueKey(value)
}

func indexRowsByKey(rows []reflect.Value, path []int) (map[string]reflect.Value, []reflect.Value) {
	targets := make(map[string]reflect.Value, len(rows))
	related := make([]reflect.Value, 0, len(rows))

	for _, row := range rows {
		key, ok := rowKey(row, path)
		if !ok {
			continue
		}

		if _, exists := targets[key]; exists {
			continue
		}

		targets[key] = row
		related = append(related, row)
	}

	return targets, related
}

func sliceAssigner(
	parents []reflect.Value,
	node *includeNode,
	primary model.Field,
	grouped map[string][]reflect.Value,
) func() {
	return func() {
		for _, parent := range parents {
			key, keyed := "", false
			if value, ok := readField(parent, primary.Path); ok {
				key, keyed = valueKey(value)
			}

			var related []reflect.Value
			if keyed && grouped != nil {
				related = grouped[key]
			}

			fieldVal := fieldValue(parent, node.field.Path)
			sliceType := fieldVal.Type()
			slice := reflect.MakeSlice(sliceType, len(related), len(related))
			elemType := sliceType.Elem()

			for i, target := range related {
				if elemType.Kind() == reflect.Pointer {
					pointer := reflect.New(elemType.Elem())
					pointer.Elem().Set(target)
					slice.Index(i).Set(pointer)
					continue
				}

				slice.Index(i).Set(target)
			}

			fieldVal.Set(slice)
		}
	}
}

func readField(root reflect.Value, path []int) (reflect.Value, bool) {
	current := root

	for _, index := range path {
		if current.Kind() == reflect.Pointer {
			if current.IsNil() {
				return reflect.Value{}, false
			}

			current = current.Elem()
		}

		if current.Kind() != reflect.Struct {
			return reflect.Value{}, false
		}

		current = current.Field(index)
	}

	return current, true
}

func keyArg(value reflect.Value) any {
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}

		value = value.Elem()
	}

	return value.Interface()
}

func valueKey(value reflect.Value) (string, bool) {
	if !value.IsValid() {
		return "", false
	}

	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return "", false
		}

		value = value.Elem()
	}

	switch value.Kind() {
	case reflect.String:
		return "s:" + value.String(), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "i:" + strconv.FormatInt(value.Int(), 10), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "u:" + strconv.FormatUint(value.Uint(), 10), true
	case reflect.Bool:
		return "b:" + strconv.FormatBool(value.Bool()), true
	case reflect.Slice:
		if value.Type().Elem().Kind() == reflect.Uint8 {
			return "s:" + string(value.Bytes()), true
		}
	}

	return "", false
}
