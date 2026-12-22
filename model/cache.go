package model

import (
	"reflect"
	"sync"
)

// SchemaCache caches immutable ModelSchemas keyed by reflect.Type. The cache
// is safe for concurrent use and stores both successful schemas and build
// errors so a bad type fails consistently without re-reflecting on every
// call. A zero SchemaCache is ready for use.
type SchemaCache struct {
	mu      sync.Mutex
	entries map[reflect.Type]schemaCacheEntry
}

type schemaCacheEntry struct {
	schema *ModelSchema
	err    error
}

// NewSchemaCache returns an empty SchemaCache.
func NewSchemaCache() *SchemaCache {
	return &SchemaCache{entries: make(map[reflect.Type]schemaCacheEntry)}
}

// Schema returns the cached schema for t, reflecting it on first use. The
// returned ModelSchema is immutable and shared across callers.
func (c *SchemaCache) Schema(t reflect.Type) (*ModelSchema, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.entries == nil {
		c.entries = make(map[reflect.Type]schemaCacheEntry)
	}

	if entry, ok := c.entries[t]; ok {
		return entry.schema, entry.err
	}

	return c.schemaWithLocked(t, func() (*ModelSchema, error) {
		return reflectSchema(t, definitionOptions{})
	})
}

// schemaWith stores and returns the schema produced by build. It is used by
// generic definitions so their concrete-typed read actions are shared through
// the catalog's cache.
func (c *SchemaCache) schemaWith(t reflect.Type, build func() (*ModelSchema, error)) (*ModelSchema, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.entries == nil {
		c.entries = make(map[reflect.Type]schemaCacheEntry)
	}

	if entry, ok := c.entries[t]; ok {
		return entry.schema, entry.err
	}

	return c.schemaWithLocked(t, build)
}

func (c *SchemaCache) schemaWithLocked(t reflect.Type, build func() (*ModelSchema, error)) (*ModelSchema, error) {
	schema, err := build()
	c.entries[t] = schemaCacheEntry{schema: schema, err: err}

	return schema, err
}
