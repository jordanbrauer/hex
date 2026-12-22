package model

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/jordanbrauer/hex/str"
)

// reflectSchema walks t once with standard reflect into an immutable
// ModelSchema. It validates tags, field kinds, relations, naming, and the
// declarative primary ID so bad models fail at registration. The non-generic
// path is used by ReflectType and SchemaCache; Define[T] uses
// reflectSchemaGeneric so read handlers retain the model's concrete type.
func reflectSchema(t reflect.Type, opts definitionOptions) (*ModelSchema, error) {
	if opts.repositorySet {
		return nil, errors.New("model: WithRepository requires model.Define[T]; ReflectType cannot type-check Query[T]")
	}

	return reflectSchemaWith(t, opts, buildDefaultActionsReflect, nil)
}

func reflectSchemaGeneric[T any](opts definitionOptions) (*ModelSchema, error) {
	return reflectSchemaWith(reflect.TypeFor[T](), opts, buildDefaultActionsGeneric[T], reflect.TypeFor[Query[T]]())
}

func reflectSchemaWith(
	t reflect.Type,
	opts definitionOptions,
	buildDefaults func(*ModelSchema, any) []Action,
	queryType reflect.Type,
) (*ModelSchema, error) {
	if err := validateModelType(t); err != nil {
		return nil, err
	}

	modelName := t.Name()
	table, collection, err := resolveModelNames(t, opts)
	if err != nil {
		return nil, err
	}

	fields, err := collectModelFields(t, modelName)
	if err != nil {
		return nil, err
	}

	if len(fields) == 0 {
		return nil, fmt.Errorf("model %s: no exported fields found", modelName)
	}

	byName, byGoName, err := indexFields(modelName, fields)
	if err != nil {
		return nil, err
	}

	primaryIndex, err := validatePrimaryField(modelName, fields)
	if err != nil {
		return nil, err
	}

	if err := validateSurfaceNames(modelName, fields); err != nil {
		return nil, err
	}

	if err := validateBelongsToKeys(modelName, fields, byName); err != nil {
		return nil, err
	}

	schema := &ModelSchema{
		typ:        t,
		name:       modelName,
		table:      table,
		collection: collection,
		fields:     fields,
		byName:     byName,
		byGoName:   byGoName,
		primary:    primaryIndex,
		repository: opts.repository,
		hooks:      opts.hooks,
		policy:     opts.policy,
	}

	actions, err := buildActions(schema, opts, buildDefaults, queryType)
	if err != nil {
		return nil, err
	}

	schema.actions = actions
	schema.actionIndex = make(map[string]int, len(actions))
	for i := range actions {
		schema.actionIndex[actions[i].Name] = i
	}

	return schema, nil
}

func validateModelType(t reflect.Type) error {
	if t == nil {
		return fmt.Errorf("model: cannot reflect a nil type")
	}

	if t.Kind() != reflect.Struct {
		return fmt.Errorf("model %s must be a struct, got %s", modelTypeName(t), t.Kind())
	}

	if t.Name() == "" {
		return fmt.Errorf("model: anonymous struct types are not supported; declare a named struct")
	}

	return nil
}

func resolveModelNames(t reflect.Type, opts definitionOptions) (string, string, error) {
	modelName := t.Name()
	table := pluralTypeName(t)
	collection := pluralTypeName(t)

	if opts.table != "" {
		if !validSnakeName(opts.table) {
			return "", "", fmt.Errorf("model %s: invalid table override %q (want snake_case)", modelName, opts.table)
		}

		table = opts.table
	}

	if opts.collection != "" {
		if !validSnakeName(opts.collection) {
			return "", "", fmt.Errorf("model %s: invalid collection override %q (want snake_case)", modelName, opts.collection)
		}

		collection = opts.collection
	}

	return table, collection, nil
}

func collectModelFields(t reflect.Type, modelName string) ([]Field, error) {
	var (
		fields []Field
		stack  = make(map[reflect.Type]bool)
	)

	if err := walkModelFields(t, nil, nil, stack, &fields, modelName); err != nil {
		return nil, err
	}

	return fields, nil
}

func indexFields(modelName string, fields []Field) (map[string]int, map[string]int, error) {
	byName := make(map[string]int, len(fields))
	byGoName := make(map[string]int, len(fields))

	for i := range fields {
		field := &fields[i]

		if previous, exists := byName[field.Name]; exists {
			return nil, nil, fmt.Errorf("model %s: duplicate field name %q (fields %s and %s)",
				modelName, field.Name, fields[previous].GoName, field.GoName)
		}

		byName[field.Name] = i
		byGoName[field.GoName] = i
	}

	return byName, byGoName, nil
}

func validatePrimaryField(modelName string, fields []Field) (int, error) {
	primaryIndex := -1
	primaryName := ""

	for i := range fields {
		field := &fields[i]
		if !field.Primary {
			continue
		}

		if !isPrimaryType(field.Type) {
			return -1, fieldError(modelName, field.GoName,
				"primary field must be a string or integer type, got %s", field.Type)
		}

		if primaryIndex >= 0 {
			return -1, fmt.Errorf("model %s: exactly one field must be tagged model:\"primary\"; found %s and %s",
				modelName, primaryName, field.GoName)
		}

		primaryIndex = i
		primaryName = field.GoName
	}

	if primaryIndex < 0 {
		return -1, fmt.Errorf("model %s: exactly one field must be tagged model:\"primary\"", modelName)
	}

	return primaryIndex, nil
}

func validateSurfaceNames(modelName string, fields []Field) error {
	surfaces := []struct {
		name string
		read func(Field) Surface
	}{
		{"httpx", func(field Field) Surface { return field.HTTPX }},
		{"lua", func(field Field) Surface { return field.Lua }},
		{"cli", func(field Field) Surface { return field.CLI }},
		{"db", func(field Field) Surface { return field.DB }},
		{"query", func(field Field) Surface { return field.Query }},
	}

	for _, surface := range surfaces {
		if err := checkSurfaceDuplicates(modelName, fields, surface.name, surface.read); err != nil {
			return err
		}
	}

	return nil
}

func validateBelongsToKeys(modelName string, fields []Field, byName map[string]int) error {
	for i := range fields {
		field := &fields[i]
		if field.Relation == nil || field.Relation.Kind != BelongsTo {
			continue
		}

		keyIndex, ok := byName[field.Relation.Key]
		if !ok {
			return fieldError(modelName, field.GoName,
				"invalid belongs_to key %q: no field with that name exists on model %s",
				field.Relation.Key, modelName)
		}

		keyField := fields[keyIndex]
		if !keyField.Persisted || !isForeignKeyType(keyField.Type) {
			return fieldError(modelName, field.GoName,
				"invalid belongs_to key %q: field %s must be a persisted string or integer field",
				field.Relation.Key, keyField.GoName)
		}
	}

	return nil
}

// walkModelFields recursively flattens exported fields, including embedded
// structs (value or pointer), in declaration order.
func walkModelFields(
	t reflect.Type,
	prefix []int,
	labels []string,
	stack map[reflect.Type]bool,
	out *[]Field,
	modelName string,
) error {
	if stack[t] {
		return fmt.Errorf("model %s: cyclic embedded struct %s", modelName, t.Name())
	}

	stack[t] = true
	defer delete(stack, t)

	for i := 0; i < t.NumField(); i++ {
		structField := t.Field(i)
		index, fieldLabels, label := appendFieldPath(prefix, labels, i, structField.Name)

		handled, err := maybeFlattenEmbedded(structField, index, fieldLabels, stack, out, modelName)
		if err != nil {
			return err
		}

		if handled || !structField.IsExported() {
			continue
		}

		field, include, err := parseStructField(t, structField, index, modelName, label)
		if err != nil {
			return err
		}

		if include {
			*out = append(*out, field)
		}
	}

	return nil
}

func appendFieldPath(prefix []int, labels []string, index int, fieldName string) ([]int, []string, string) {
	path := make([]int, len(prefix)+1)
	copy(path, prefix)
	path[len(prefix)] = index

	nextLabels := make([]string, len(labels)+1)
	copy(nextLabels, labels)
	nextLabels[len(labels)] = fieldName

	return path, nextLabels, strings.Join(nextLabels, ".")
}

func maybeFlattenEmbedded(
	structField reflect.StructField,
	index []int,
	fieldLabels []string,
	stack map[reflect.Type]bool,
	out *[]Field,
	modelName string,
) (bool, error) {
	if !structField.Anonymous {
		return false, nil
	}

	inner := structField.Type
	if inner.Kind() == reflect.Pointer {
		inner = inner.Elem()
	}

	if inner.Kind() != reflect.Struct || inner == timeType {
		return false, nil
	}

	raw, hasModelTag := structField.Tag.Lookup("model")
	if hasModelTag && strings.TrimSpace(raw) == "-" {
		return true, nil
	}

	if hasModelTag && strings.TrimSpace(raw) != "" {
		return false, nil
	}

	if err := validateEmbeddedTags(structField.Tag); err != nil {
		label := strings.Join(fieldLabels, ".")
		return false, fieldError(modelName, label, "%v", err)
	}

	if err := walkModelFields(inner, index, fieldLabels, stack, out, modelName); err != nil {
		return false, err
	}

	return true, nil
}

func parseStructField(
	owner reflect.Type,
	structField reflect.StructField,
	index []int,
	modelName, label string,
) (Field, bool, error) {
	parsed, err := parseModelTag(structField.Tag)
	if err != nil {
		return Field{}, false, fieldError(modelName, label, "%v", err)
	}

	if parsed.Skip {
		return Field{}, false, nil
	}

	defaultName := str.SnakeCase(structField.Name)
	if !validSnakeName(defaultName) {
		return Field{}, false, fieldError(modelName, label,
			"cannot derive a snake_case field name from %q; use an explicit surface name", structField.Name)
	}

	httpX, lua, cli, db, query, err := parseFieldSurfaces(structField.Tag, defaultName)
	if err != nil {
		return Field{}, false, fieldError(modelName, label, "%v", err)
	}

	rules, err := parseValidateRules(structField.Tag)
	if err != nil {
		return Field{}, false, fieldError(modelName, label, "%v", err)
	}

	field := Field{
		GoName:    structField.Name,
		Name:      defaultName,
		Type:      structField.Type,
		Path:      index,
		Primary:   parsed.Primary,
		Readonly:  parsed.Readonly,
		Transient: parsed.Transient,
		Nullable:  structField.Type.Kind() == reflect.Pointer,
		HTTPX:     httpX,
		Lua:       lua,
		CLI:       cli,
		DB:        db,
		Query:     query,
	}

	if err := resolveFieldType(owner, &field, parsed); err != nil {
		return Field{}, false, fieldError(modelName, label, "%v", err)
	}

	if field.Query.Visible && !field.Persisted {
		return Field{}, false, fieldError(modelName, label,
			"query tag requires a persisted field; relations and transient fields cannot be query-allowlisted")
	}

	if len(rules) > 0 {
		validation, err := buildValidation(structField.Type, rules, field.Relation != nil)
		if err != nil {
			return Field{}, false, fieldError(modelName, label, "%v", err)
		}

		field.Validation = validation
	}

	return field, true, nil
}

func parseFieldSurfaces(tag reflect.StructTag, defaultName string) (Surface, Surface, Surface, Surface, Surface, error) {
	httpX, err := parseSurface(tag, "httpx", defaultName)
	if err != nil {
		return Surface{}, Surface{}, Surface{}, Surface{}, Surface{}, err
	}

	lua, err := parseSurface(tag, "lua", defaultName)
	if err != nil {
		return Surface{}, Surface{}, Surface{}, Surface{}, Surface{}, err
	}

	cli, err := parseSurface(tag, "cli", defaultName)
	if err != nil {
		return Surface{}, Surface{}, Surface{}, Surface{}, Surface{}, err
	}

	db, err := parseSurface(tag, "db", defaultName)
	if err != nil {
		return Surface{}, Surface{}, Surface{}, Surface{}, Surface{}, err
	}

	query, err := parseQuerySurface(tag)
	if err != nil {
		return Surface{}, Surface{}, Surface{}, Surface{}, Surface{}, err
	}

	return httpX, lua, cli, db, query, nil
}

func resolveFieldType(owner reflect.Type, field *Field, parsed modelTag) error {
	if parsed.Relation != nil {
		relation, err := resolveRelation(owner, field.Type, *parsed.Relation)
		if err != nil {
			return err
		}

		field.Relation = relation
		field.Persisted = false

		return nil
	}

	if err := validateFieldType(field.Type, parsed.Transient); err != nil {
		return err
	}

	field.Persisted = !parsed.Transient

	return nil
}

// validateEmbeddedTags rejects tags on a flattened embedded struct that would
// otherwise be silently ignored; tags belong on the promoted fields.
func validateEmbeddedTags(tag reflect.StructTag) error {
	for _, key := range []string{"httpx", "lua", "cli", "db", "query", "validate"} {
		if raw, ok := tag.Lookup(key); ok && strings.TrimSpace(raw) != "" {
			return fmt.Errorf("embedded struct is flattened and cannot carry a %s tag", key)
		}
	}

	return nil
}

// resolveRelation validates a relation field shape and resolves its naming.
func resolveRelation(owner, fieldType reflect.Type, raw rawRelation) (*Relation, error) {
	if raw.kind == BelongsTo {
		return resolveBelongsTo(fieldType, raw)
	}

	return resolveSliceRelation(owner, fieldType, raw)
}

func resolveBelongsTo(fieldType reflect.Type, raw rawRelation) (*Relation, error) {
	target := fieldType
	if target.Kind() == reflect.Pointer {
		target = target.Elem()
	}

	if target.Kind() != reflect.Struct || target == timeType {
		return nil, fmt.Errorf("%s field must be a struct or pointer to struct, got %s", raw.kind, fieldType)
	}

	relation := &Relation{
		Kind:       BelongsTo,
		Target:     target,
		TargetName: singularTypeName(target),
	}

	if raw.hasValue {
		relation.Key = raw.value
	} else {
		relation.Key = defaultForeignKey(target)
	}

	if !validSnakeName(relation.Key) {
		return nil, fmt.Errorf("invalid %s key %q: want snake_case foreign key", raw.kind, relation.Key)
	}

	return relation, nil
}

func resolveSliceRelation(owner, fieldType reflect.Type, raw rawRelation) (*Relation, error) {
	if fieldType.Kind() != reflect.Slice {
		return nil, fmt.Errorf("%s field must be a slice of structs, got %s", raw.kind, fieldType)
	}

	target := fieldType.Elem()
	if target.Kind() == reflect.Pointer {
		target = target.Elem()
	}

	if target.Kind() != reflect.Struct || target == timeType {
		return nil, fmt.Errorf("%s field must be a slice of structs or pointers to structs, got %s",
			raw.kind, fieldType)
	}

	relation := &Relation{
		Kind:       raw.kind,
		Target:     target,
		TargetName: singularTypeName(target),
	}

	switch raw.kind {
	case HasMany:
		if raw.hasValue {
			relation.Key = raw.value
		} else {
			relation.Key = singularTypeName(owner) + "_id"
		}

		if !validSnakeName(relation.Key) {
			return nil, fmt.Errorf("invalid %s key %q: want snake_case foreign key", raw.kind, relation.Key)
		}

	case ManyToMany:
		if raw.hasValue {
			relation.Pivot = raw.value
		} else {
			relation.Pivot = defaultPivotName(owner, target)
		}

		if !validSnakeName(relation.Pivot) {
			return nil, fmt.Errorf("invalid %s pivot %q: want snake_case table name", raw.kind, relation.Pivot)
		}
	}

	return relation, nil
}

// validateFieldType enforces the v1 supported persisted kinds and the
// transient in-memory rules.
func validateFieldType(fieldType reflect.Type, transient bool) error {
	if transient {
		return validateTransientType(fieldType)
	}

	return validatePersistedType(fieldType)
}

func validatePersistedType(fieldType reflect.Type) error {
	switch fieldType.Kind() {
	case reflect.Pointer:
		return validateNullableType(fieldType)

	case reflect.Slice:
		if isBytes(fieldType) {
			return nil
		}

		return fmt.Errorf("slice field %s must be declared as a relation or marked model:\"transient\"", fieldType)

	case reflect.Map:
		return fmt.Errorf("map field %s must be marked model:\"transient\"", fieldType)

	case reflect.Struct:
		if fieldType == timeType {
			return nil
		}

		return fmt.Errorf("unsupported struct field type %s: only time.Time and relation targets are supported", fieldType)
	}

	if supportedPersistedLeaf(fieldType) {
		return nil
	}

	return fmt.Errorf("unsupported field type %s (%s)", fieldType, fieldType.Kind())
}

func validateNullableType(fieldType reflect.Type) error {
	if fieldType.Elem().Kind() == reflect.Pointer {
		return fmt.Errorf("unsupported nullable field type %s: nested pointers are not supported", fieldType)
	}

	if !supportedPersistedLeaf(fieldType.Elem()) {
		return fmt.Errorf("unsupported nullable field type %s", fieldType)
	}

	return nil
}

func validateTransientType(fieldType reflect.Type) error {
	switch fieldType.Kind() {
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return nil

	case reflect.Pointer, reflect.Slice:
		if isBytes(fieldType) {
			return nil
		}

		return validateTransientType(fieldType.Elem())

	case reflect.Map:
		if fieldType.Key().Kind() != reflect.String {
			return fmt.Errorf("transient map field %s must have string keys", fieldType)
		}

		return validateTransientType(fieldType.Elem())

	case reflect.Struct:
		if fieldType == timeType {
			return nil
		}

		return fmt.Errorf("unsupported transient struct field type %s", fieldType)

	case reflect.Interface:
		if fieldType.NumMethod() == 0 {
			return nil
		}

		return fmt.Errorf("unsupported transient interface field type %s", fieldType)

	default:
		return fmt.Errorf("unsupported transient field type %s (%s)", fieldType, fieldType.Kind())
	}
}

func supportedPersistedLeaf(fieldType reflect.Type) bool {
	if fieldType == timeType || isBytes(fieldType) {
		return true
	}

	switch fieldType.Kind() {
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

func isBytes(fieldType reflect.Type) bool {
	return fieldType.Kind() == reflect.Slice && fieldType.Elem().Kind() == reflect.Uint8
}

func isPrimaryType(fieldType reflect.Type) bool {
	switch fieldType.Kind() {
	case reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	default:
		return false
	}
}

func isForeignKeyType(fieldType reflect.Type) bool {
	if fieldType.Kind() == reflect.Pointer {
		fieldType = fieldType.Elem()
	}

	return isPrimaryType(fieldType)
}

// checkSurfaceDuplicates rejects duplicate visible names within one surface.
func checkSurfaceDuplicates(
	modelName string,
	fields []Field,
	surface string,
	read func(Field) Surface,
) error {
	seen := make(map[string]string, len(fields))

	for _, field := range fields {
		mapping := read(field)
		if !mapping.Visible {
			continue
		}

		if previous, exists := seen[mapping.Name]; exists {
			return fmt.Errorf("model %s: duplicate %s field name %q on fields %s and %s",
				modelName, surface, mapping.Name, previous, field.GoName)
		}

		seen[mapping.Name] = field.GoName
	}

	return nil
}

func fieldError(modelName, label, format string, args ...any) error {
	return fmt.Errorf("model %s field %s: %s", modelName, label, fmt.Sprintf(format, args...))
}
