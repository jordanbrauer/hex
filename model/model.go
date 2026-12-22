// Package model provides the transport-neutral runtime foundation for hex
// models: reflective struct metadata, the model tag contract, naming,
// validation rules, a cached model catalog, default CRUD actions, repository
// port capabilities, write-action transactions, lifecycle hooks, the policy
// authorization seam, structured errors, and the shared action dispatcher.
//
// A Model is an ordinary Go struct registered with model.Define[T](). The
// package reflects exported fields once at registration into an immutable
// ModelSchema; it never imports HTTP, Lua, CLI, MCP, events, queue, or provider
// adapters. Surfaces such as HTTP/OpenAPI, Lua, and Cobra consume the cached
// schema and action metadata, and call Dispatcher.Invoke instead of
// re-discovering tags or reimplementing business logic.
package model

import (
	"reflect"
	"time"

	"github.com/jordanbrauer/hex/validate"
)

// timeType is the reflect type of time.Time, the one struct scalar persisted
// by v1 models.
var timeType = reflect.TypeFor[time.Time]()

// RelationKind names the supported model relation kinds.
type RelationKind string

const (
	// BelongsTo is a singular relation whose foreign key lives on this model.
	BelongsTo RelationKind = "belongs_to"
	// HasMany is a slice relation whose foreign key lives on the target model.
	HasMany RelationKind = "has_many"
	// ManyToMany is a slice relation joined through a pivot table.
	ManyToMany RelationKind = "many_to_many"
)

// String returns the tag spelling of the relation kind.
func (k RelationKind) String() string { return string(k) }

// Surface is one transport-specific field mapping derived from a surface tag
// (httpx, lua, cli, or db). Name is the exposed name and Visible reports
// whether the field appears on the surface. A "-" tag produces Visible false
// and an empty Name.
type Surface struct {
	Name    string
	Visible bool
}

// ValidationRule is one parsed validate tag rule. Value holds the raw
// argument after "=", or an empty string for flag rules such as required.
type ValidationRule struct {
	Name  string
	Value string
}

// Validation is the parsed validation metadata for one field. Rules preserve
// declaration order; Schema is the built hex/validate (zog) schema for the
// field's underlying type, or nil when the field carries no rules or has no
// built schema (for example a map or relation target).
type Validation struct {
	Rules  []ValidationRule
	Schema validate.Schema

	validator fieldValidator
}

// Relation is the resolved metadata for a model relation field.
type Relation struct {
	// Kind is belongs_to, has_many, or many_to_many.
	Kind RelationKind
	// Key is the foreign key for belongs_to (on this model) and has_many (on
	// the target model). It is empty for many_to_many.
	Key string
	// Pivot is the join table for many_to_many. It is empty for other kinds.
	Pivot string
	// Target is the target struct type with any slice or pointer removed.
	Target reflect.Type
	// TargetName is the singular snake_case target type name.
	TargetName string
}

// Field is the immutable schema metadata for one exported struct field.
// Values returned by ModelSchema accessors are deep copies, so mutating a
// returned Field never changes the cached schema.
type Field struct {
	// GoName is the Go struct field name.
	GoName string
	// Name is the canonical snake_case model field name.
	Name string
	// Type is the declared Go field type.
	Type reflect.Type
	// Path is the reflect field index path from the model struct to this
	// field, including any flattened embedded structs.
	Path []int

	// Primary reports the declared model:"primary" ID field.
	Primary bool
	// Readonly reports model:"readonly" (or its immutable alias).
	Readonly bool
	// Transient reports model:"transient": model/surface data that is never
	// persisted.
	Transient bool
	// Persisted reports whether a persistence adapter may store this field as
	// a value. It is false for transient fields and relation fields.
	Persisted bool
	// Nullable reports a pointer-typed field.
	Nullable bool

	// Relation carries relation metadata for belongs_to/has_many/many_to_many
	// fields; it is nil for ordinary fields.
	Relation *Relation

	// HTTPX, Lua, CLI, and DB are the per-surface names and visibility.
	HTTPX Surface
	Lua   Surface
	CLI   Surface
	DB    Surface

	// Query is the query-surface name and visibility. It gates which columns
	// generic surface request binding may filter or sort by and is default
	// deny: fields without an explicit query tag are not allowlisted.
	Query Surface

	// Validation is the parsed validate tag and built validation schema.
	Validation Validation
}

// ModelSchema is the immutable cached schema for one model struct type. It is
// built once from reflection and never exposes mutable internal slices or
// maps; accessors return copies.
type ModelSchema struct {
	typ         reflect.Type
	name        string
	table       string
	collection  string
	fields      []Field
	byName      map[string]int
	byGoName    map[string]int
	primary     int
	actions     []Action
	actionIndex map[string]int

	repository any
	hooks      Hooks
	policy     Policy
}

// Type returns the reflected model struct type.
func (s *ModelSchema) Type() reflect.Type { return s.typ }

// Name returns the Go type name of the model.
func (s *ModelSchema) Name() string { return s.name }

// Table returns the model's default plural snake_case table name, or the
// explicit WithTable override.
func (s *ModelSchema) Table() string { return s.table }

// Collection returns the model's default plural snake_case collection name,
// or the explicit WithCollection override.
func (s *ModelSchema) Collection() string { return s.collection }

// Fields returns copies of all fields in deterministic declaration order.
func (s *ModelSchema) Fields() []Field {
	out := make([]Field, len(s.fields))
	for i := range s.fields {
		out[i] = cloneField(s.fields[i])
	}

	return out
}

// Field looks up a field by its canonical snake_case model name.
func (s *ModelSchema) Field(name string) (Field, bool) {
	i, ok := s.byName[name]
	if !ok {
		return Field{}, false
	}

	return cloneField(s.fields[i]), true
}

// GoField looks up a field by its Go struct field name.
func (s *ModelSchema) GoField(name string) (Field, bool) {
	i, ok := s.byGoName[name]
	if !ok {
		return Field{}, false
	}

	return cloneField(s.fields[i]), true
}

// Primary returns the declared primary ID field.
func (s *ModelSchema) Primary() (Field, bool) {
	if s.primary < 0 || s.primary >= len(s.fields) {
		return Field{}, false
	}

	return cloneField(s.fields[s.primary]), true
}

// Relations returns copies of the relation fields in declaration order.
func (s *ModelSchema) Relations() []Field {
	out := make([]Field, 0)

	for i := range s.fields {
		if s.fields[i].Relation != nil {
			out = append(out, cloneField(s.fields[i]))
		}
	}

	return out
}

// Actions returns copies of the model's resolved actions in deterministic
// order. The default definition includes index, show, store, update, and
// destroy; options may whitelist, disable, replace, or append actions.
func (s *ModelSchema) Actions() []Action {
	out := make([]Action, len(s.actions))
	copy(out, s.actions)

	return out
}

// Action looks up an action by name.
func (s *ModelSchema) Action(name string) (Action, bool) {
	index, ok := s.actionIndex[name]
	if !ok || index < 0 || index >= len(s.actions) {
		return Action{}, false
	}

	return s.actions[index], true
}

// ValidationShape returns a fresh validate.Shape containing the built schema
// for every field with validate rules. Keys are Go field names because zog's
// Struct schema resolves destination fields by Go name; adapters that accept
// surface input names translate them before parsing. Fields with no built
// schema (relations, maps) are omitted.
func (s *ModelSchema) ValidationShape() validate.Shape {
	shape := make(validate.Shape)

	for i := range s.fields {
		field := &s.fields[i]
		if field.Validation.Schema != nil {
			shape[field.GoName] = field.Validation.Schema
		}
	}

	return shape
}

// cloneField copies a field and every nested slice/pointer it owns so a
// caller cannot mutate the cached schema through an accessor result.
func cloneField(field Field) Field {
	field.Path = append([]int(nil), field.Path...)
	field.Validation.Rules = append([]ValidationRule(nil), field.Validation.Rules...)

	if field.Relation != nil {
		relation := *field.Relation
		field.Relation = &relation
	}

	return field
}
