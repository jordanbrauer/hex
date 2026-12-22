package model

import (
	"errors"
	"reflect"
	"sync"
)

// Option customizes a model Definition beyond what struct tags express.
type Option func(*definitionOptions)

type definitionOptions struct {
	table      string
	collection string

	repository    any
	repositorySet bool

	hooks     Hooks
	hooksSet  bool
	policy    Policy
	policySet bool

	withoutDefaults bool
	onlyActions     []string
	onlyActionsSet  bool
	disabledActions []string
	actionSpecs     []customActionSpec
}

// WithTable overrides the model's default plural snake_case table name.
func WithTable(table string) Option {
	return func(opts *definitionOptions) { opts.table = table }
}

// WithCollection overrides the model's default plural snake_case collection
// name.
func WithCollection(collection string) Option {
	return func(opts *definitionOptions) { opts.collection = collection }
}

func (opts definitionOptions) hasOverrides() bool {
	return opts.table != "" ||
		opts.collection != "" ||
		opts.repositorySet ||
		opts.hooksSet ||
		opts.policySet ||
		opts.withoutDefaults ||
		opts.onlyActionsSet ||
		len(opts.disabledActions) > 0 ||
		len(opts.actionSpecs) > 0
}

// Definition is a reflective model registration produced by Define[T]. It
// captures the model type and options and builds its cached ModelSchema once,
// on first use.
type Definition struct {
	typ   reflect.Type
	opts  definitionOptions
	state *definitionState
	build func(definitionOptions) (*ModelSchema, error)
}

type definitionState struct {
	once   sync.Once
	schema *ModelSchema
	err    error
}

// Define returns a Definition for T built from struct reflection and tags. No
// descriptor is required; options are only needed for overrides that tags
// cannot express.
func Define[T any](opts ...Option) Definition {
	d := Definition{
		typ:   reflect.TypeFor[T](),
		state: &definitionState{},
		build: reflectSchemaGeneric[T],
	}

	for _, opt := range opts {
		if opt != nil {
			opt(&d.opts)
		}
	}

	return d
}

// Type returns the reflected model type.
func (d Definition) Type() reflect.Type { return d.typ }

// Name returns the Go type name of the model, or an empty string for a zero
// Definition.
func (d Definition) Name() string {
	if d.typ == nil {
		return ""
	}

	return d.typ.Name()
}

// Schema returns the cached immutable ModelSchema for this definition. The
// first call reflects and validates the struct; subsequent calls return the
// same schema and error.
func (d Definition) Schema() (*ModelSchema, error) {
	if d.typ == nil {
		return nil, errors.New("model: zero Definition; construct one with model.Define[T]()")
	}

	if d.state == nil {
		return reflectSchema(d.typ, d.opts)
	}

	d.state.once.Do(func() {
		build := d.build
		if build == nil {
			d.state.schema, d.state.err = reflectSchema(d.typ, d.opts)
			return
		}

		d.state.schema, d.state.err = build(d.opts)
	})

	return d.state.schema, d.state.err
}

// schemaWithCache uses a shared cache for plain definitions (no options) so
// repeated registrations of the same type share one reflection. Definitions
// with overrides build their own derived schema.
func (d Definition) schemaWithCache(cache *SchemaCache) (*ModelSchema, error) {
	if cache == nil || d.opts.hasOverrides() {
		return d.Schema()
	}

	if d.typ == nil {
		return nil, errors.New("model: zero Definition; construct one with model.Define[T]()")
	}

	return cache.schemaWith(d.typ, d.Schema)
}

// ReflectType builds a ModelSchema directly from a struct type and optional
// definition overrides without caching it. Use SchemaCache for shared caching.
func ReflectType(t reflect.Type, opts ...Option) (*ModelSchema, error) {
	var resolved definitionOptions

	for _, opt := range opts {
		if opt != nil {
			opt(&resolved)
		}
	}

	if t == nil {
		return nil, errors.New("model: cannot reflect a nil type")
	}

	return reflectSchema(t, resolved)
}
