package model

import (
	"fmt"
	"reflect"
	"sync"
)

// Catalog is the app-level registry of model schemas. Registration reflects
// and validates definitions once, shares a SchemaCache keyed by reflect.Type,
// preserves registration order, and rejects duplicate model types or names.
// A Catalog is safe for concurrent registration and lookup.
type Catalog struct {
	mu      sync.RWMutex
	cache   *SchemaCache
	schemas map[reflect.Type]*ModelSchema
	byName  map[string]*ModelSchema
	order   []reflect.Type
}

// NewCatalog builds a Catalog and registers defs in order. It is atomic: if
// any definition fails, no definitions are registered.
func NewCatalog(defs ...Definition) (*Catalog, error) {
	catalog := &Catalog{
		cache:   NewSchemaCache(),
		schemas: make(map[reflect.Type]*ModelSchema),
		byName:  make(map[string]*ModelSchema),
	}

	if err := catalog.Register(defs...); err != nil {
		return nil, err
	}

	return catalog, nil
}

// Register validates and adds definitions to the catalog. Registration is
// atomic: every definition is built and checked before any is committed.
func (c *Catalog) Register(defs ...Definition) error {
	if len(defs) == 0 {
		return nil
	}

	type pending struct {
		def    Definition
		schema *ModelSchema
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	built := make([]pending, 0, len(defs))
	seenTypes := make(map[reflect.Type]bool, len(defs))
	seenNames := make(map[string]bool, len(defs))

	for _, def := range defs {
		if def.typ == nil {
			return fmt.Errorf("model: zero Definition; construct one with model.Define[T]()")
		}

		if _, exists := c.schemas[def.typ]; exists || seenTypes[def.typ] {
			return fmt.Errorf("model: %s is already registered", modelTypeName(def.typ))
		}

		schema, err := def.schemaWithCache(c.cache)
		if err != nil {
			return fmt.Errorf("register %s: %w", modelTypeName(def.typ), err)
		}

		if _, exists := c.byName[schema.name]; exists || seenNames[schema.name] {
			return fmt.Errorf("model: model name %q is already registered", schema.name)
		}

		seenTypes[def.typ] = true
		seenNames[schema.name] = true
		built = append(built, pending{def: def, schema: schema})
	}

	for _, item := range built {
		c.schemas[item.def.typ] = item.schema
		c.byName[item.schema.name] = item.schema
		c.order = append(c.order, item.def.typ)
	}

	return nil
}

// Schema looks up a model schema by its Go type.
func (c *Catalog) Schema(t reflect.Type) (*ModelSchema, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	schema, ok := c.schemas[t]

	return schema, ok
}

// SchemaByName looks up a model schema by its Go type name.
func (c *Catalog) SchemaByName(name string) (*ModelSchema, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	schema, ok := c.byName[name]

	return schema, ok
}

// Models returns the registered schemas in registration order.
func (c *Catalog) Models() []*ModelSchema {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make([]*ModelSchema, 0, len(c.order))
	for _, t := range c.order {
		out = append(out, c.schemas[t])
	}

	return out
}

// Len returns the number of registered models.
func (c *Catalog) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return len(c.order)
}

func modelTypeName(t reflect.Type) string {
	if t == nil {
		return "<nil>"
	}

	if t.Name() != "" {
		return t.Name()
	}

	return t.String()
}
