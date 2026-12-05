// Package search defines a driver-agnostic fulltext search abstraction
// over schema-shaped documents (ADR-0020).
//
// Like hex/db, the interface lives here and concrete backends live in
// subpackages that self-register: search/memory (pure Go, for tests and
// small rebuild-every-boot corpora) and search/sqlite (FTS5 with real
// BM25 ranking). search/provider selects a driver from config and binds
// the Opener into the container.
//
// search is generic — it knows documents, fields, and weights. It does
// not know what a wiki entry, a tag, or a product is.
//
// # The contract
//
//  1. No match is not an error: zero hits returns &Results{Total: 0}.
//  2. The schema is fixed at Open; changing fields means a new index.
//  3. Unknown document fields are ignored unless Schema.Strict.
//  4. Scores are relative within one result set — never compare them
//     across drivers or queries, never persist them.
//  5. Field weights bias ranking; the exact formula is driver-defined.
//  6. Search is safe concurrently with itself and with writers.
//  7. Query.Limit <= 0 uses the driver default (10); drivers may clamp.
//  8. Snippets are best-effort; callers must handle empty.
//
// Portable code uses Query.Text + Query.Mode; Query.Raw is the documented
// escape hatch for driver-native syntax.
package search

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// Document is one indexable item: a stable ID plus named text fields.
type Document struct {
	// ID uniquely identifies the document within an index.
	ID string

	// Fields maps field name to text. Fields absent from the schema are
	// ignored unless the schema is Strict; schema fields absent here are
	// indexed as empty.
	Fields map[string]string
}

// Field declares one searchable field.
type Field struct {
	// Name is the field's name. Drivers may restrict the character set
	// (letters, digits, underscore).
	Name string

	// Weight biases ranking: a hit in a Weight 10 field outranks the
	// same hit in a Weight 1 field. Zero means the default weight 1.
	Weight float64
}

// Schema declares the field set once, at Open time.
type Schema struct {
	// Fields is the ordered field set. Order matters only to drivers
	// that map fields to storage columns.
	Fields []Field

	// Stem enables porter stemming where the driver supports it
	// ("running" matches "run"). Drivers without stemming ignore it.
	Stem bool

	// Strict makes Add/Update reject documents carrying fields outside
	// the schema. Off by default for forward compatibility.
	Strict bool
}

// Mode selects how query terms combine.
type Mode int

const (
	// ModeAll requires every term to match (the default).
	ModeAll Mode = iota

	// ModeAny matches documents containing any term.
	ModeAny

	// ModePhrase requires the exact phrase.
	ModePhrase
)

// Query describes one search.
type Query struct {
	// Text is the user-facing query, tokenized by the driver.
	Text string

	// Mode combines terms per ModeAll / ModeAny / ModePhrase.
	Mode Mode

	// Limit caps returned hits. <= 0 uses the driver default (10).
	Limit int

	// Offset skips hits for pagination.
	Offset int

	// Fields restricts the search to these fields; empty searches all.
	Fields []string

	// Raw is a driver-native query string. When set it overrides
	// Text+Mode; portable code never sets it.
	Raw string
}

// Hit is one matching document.
type Hit struct {
	// ID is the matched document's ID.
	ID string

	// Score is relative within this result set (higher = better). See
	// contract rule 4.
	Score float64

	// Snippet is the best fragment, possibly empty (rule 8).
	Snippet string
}

// Results is one query's outcome.
type Results struct {
	// Total is the full match count, which may exceed len(Hits).
	Total int

	// Hits is the requested page of matches.
	Hits []Hit
}

// Index is one opened fulltext index bound to a schema.
type Index interface {
	// Add indexes new documents. Adding an ID that already exists is an
	// error; use Update to replace.
	Add(ctx context.Context, docs ...Document) error

	// Update replaces documents by ID. Unknown IDs are inserted.
	Update(ctx context.Context, docs ...Document) error

	// Delete removes documents by ID. Unknown IDs are ignored.
	Delete(ctx context.Context, ids ...string) error

	// Search runs one query. Zero matches is not an error.
	Search(ctx context.Context, q Query) (*Results, error)

	// Close releases the index's resources.
	Close() error
}

// Opener opens indexes bound to schemas. Obtaining an Opener performs no
// I/O, so providers can bind one cheaply at Register time; each Open
// call creates one index, and one app may hold several with different
// schemas.
type Opener interface {
	Open(ctx context.Context, schema Schema) (Index, error)
}

// Config selects and configures a driver.
type Config struct {
	// Driver names a registered driver: "sqlite" (the shipped default)
	// or "memory".
	Driver string

	// Path is driver-specific: for sqlite a file path or ":memory:";
	// ignored by memory.
	Path string
}

// DriverFactory builds an Opener from driver config.
type DriverFactory func(Config) (Opener, error)

var (
	registryMu sync.RWMutex
	registry   = map[string]DriverFactory{}
)

// Register adds a driver. Driver subpackages call it from init(); it
// panics on a duplicate name, which indicates an import bug.
func Register(name string, f DriverFactory) {
	registryMu.Lock()
	defer registryMu.Unlock()

	if _, dup := registry[name]; dup {
		panic(fmt.Sprintf("search: driver %q registered twice", name))
	}

	registry[name] = f
}

// Drivers lists the registered driver names, sorted.
func Drivers() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()

	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// Open builds the Opener for cfg.Driver. No index I/O happens until the
// returned Opener's Open is called.
func Open(ctx context.Context, cfg Config) (Opener, error) {
	if cfg.Driver == "" {
		cfg.Driver = "sqlite"
	}

	registryMu.RLock()
	factory, ok := registry[cfg.Driver]
	registryMu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("search: unknown driver %q (registered: %v)", cfg.Driver, Drivers())
	}

	return factory(cfg)
}
