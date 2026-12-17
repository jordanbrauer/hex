package errors

// Catalog is an optional immutable collection of error definitions for
// documentation, REPL introspection, or per-operation API listings. Hex never
// creates a global catalog and never requires definitions to be registered.
type Catalog struct {
	definitions []*Error
	byCode      map[Code]*Error
}

// NewCatalog builds an immutable catalog from definitions. Nil entries are
// ignored and the first definition for a duplicate code wins.
func NewCatalog(definitions ...*Error) *Catalog {
	catalog := &Catalog{byCode: make(map[Code]*Error)}

	for _, definition := range definitions {
		if definition == nil {
			continue
		}

		code := definition.Code()
		if _, exists := catalog.byCode[code]; exists {
			continue
		}

		catalog.byCode[code] = definition
		catalog.definitions = append(catalog.definitions, definition)
	}

	return catalog
}

// Lookup returns the definition registered for code.
func (c *Catalog) Lookup(code Code) (*Error, bool) {
	if c == nil {
		return nil, false
	}

	definition, ok := c.byCode[code]

	return definition, ok
}

// Definitions returns a copy of the catalog definitions in registration order.
func (c *Catalog) Definitions() []*Error {
	if c == nil || len(c.definitions) == 0 {
		return nil
	}

	out := make([]*Error, len(c.definitions))
	copy(out, c.definitions)

	return out
}

// Len returns the number of definitions in the catalog.
func (c *Catalog) Len() int {
	if c == nil {
		return 0
	}

	return len(c.definitions)
}
