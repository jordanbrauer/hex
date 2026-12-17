// Package lua exposes hex/search to Lua scripts as the "search" module.
//
//	local search = require("search")
//
//	local n, err = search.add({
//		{id = "guide", fields = {title = "Guides", body = "how to build"}},
//	})
//	local results, err = search.search({text = "guides", mode = "any"})
//	local removed, err = search.delete({"guide"})
//
// The module wraps one opened search.Index. The index's schema — which
// fields exist, their weights, stemming — is fixed by the application when
// it opens the index, so scripts supply documents, IDs and queries but never
// a schema. hex/search/lua/provider installs the module against the index
// the application supplies.
//
// Lua tables map onto search types directly: a document is
// `{id = "…", fields = {field = "text"}}`, a query is
// `{text = "…", mode = "all"|"any"|"phrase", limit = 10, offset = 0,
// fields = {"title"}}`, and results are `{total = n, hits = {{id = "…",
// score = 1.5, snippet = "…"}}}`.
//
// Every function follows the module-wide (value, err) convention: the
// result and nil on success, nil and a structured error table on failure. A query with no
// match is not an error — it returns `{total = 0, hits = {}}`.
package lua

import (
	"context"
	"embed"
	"fmt"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/search"
)

// TypeStub is the Teal .d.tl source describing the `search` module. It is
// generated from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed search.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the 'search' module.
type Bindings struct {
	// Index is the opened index the module reads and writes. Required at
	// call time, not at construction time — New(Bindings{}) builds the
	// descriptor for stub generation without an index. The caller owns
	// the index; the module never closes it.
	Index search.Index

	// Context, when non-nil, is used for every index operation.
	// Defaults to context.Background().
	Context context.Context
}

// document is the Lua-facing shape of a search.Document: a string ID plus a
// map of schema field name to text.
type document struct {
	ID     string            `lua:"id"`
	Fields map[string]string `lua:"fields"`
}

// query is the Lua-facing shape of a search.Query. Mode is the Lua-visible
// string form; search.mode maps it onto search.Mode.
type query struct {
	Text   string   `lua:"text"`
	Mode   string   `lua:"mode"`
	Limit  int      `lua:"limit"`
	Offset int      `lua:"offset"`
	Fields []string `lua:"fields"`
	Raw    string   `lua:"raw"`
}

// modes maps the Lua-visible query.mode strings onto search.Mode. The empty
// string is the default, ModeAll, and is handled by parseMode.
var modes = map[string]search.Mode{
	"all":    search.ModeAll,
	"any":    search.ModeAny,
	"phrase": search.ModePhrase,
}

// New returns the `search` module descriptor. It never dereferences Bindings
// or runs a handler, so New(Bindings{}) is safe and yields the complete
// module tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("search")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `search` Lua module installed by hex/search/lua/provider."
	m.Stub = TypeStub

	m.Record("document",
		hexlua.FuncDoc(docsFS, "document"),
		hexlua.RecordField{Name: "id", Type: "string"},
		hexlua.RecordField{Name: "fields", Type: "{string:string}"},
	)
	m.Record("query",
		hexlua.FuncDoc(docsFS, "query"),
		hexlua.RecordField{Name: "text", Type: "string"},
		hexlua.RecordField{Name: "mode", Type: "string"},
		hexlua.RecordField{Name: "limit", Type: "integer"},
		hexlua.RecordField{Name: "offset", Type: "integer"},
		hexlua.RecordField{Name: "fields", Type: "{string}"},
		hexlua.RecordField{Name: "raw", Type: "string"},
	)
	m.Record("hit",
		hexlua.FuncDoc(docsFS, "hit"),
		hexlua.RecordField{Name: "id", Type: "string"},
		hexlua.RecordField{Name: "score", Type: "number"},
		hexlua.RecordField{Name: "snippet", Type: "string"},
	)
	m.Record("results",
		hexlua.FuncDoc(docsFS, "results"),
		hexlua.RecordField{Name: "total", Type: "integer"},
		hexlua.RecordField{Name: "hits", Type: "{hit}"},
	)

	return m.
		Func("add", b.add,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "add")),
			hexlua.Params(hexlua.Required("documents", "{document}")),
			hexlua.Returns("integer", "any"),
		).
		Func("update", b.update,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "update")),
			hexlua.Params(hexlua.Required("documents", "{document}")),
			hexlua.Returns("integer", "any"),
		).
		Func("delete", b.delete,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "delete")),
			hexlua.Params(hexlua.Required("ids", "{string}")),
			hexlua.Returns("boolean", "any"),
		).
		Func("search", b.search,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "search")),
			hexlua.Params(hexlua.Required("q", "query")),
			hexlua.Returns("results", "any"),
		)
}

// ctx returns the context to use for an index operation, defaulting to
// context.Background when Bindings.Context is nil.
func (b Bindings) ctx() context.Context {
	if b.Context != nil {
		return b.Context
	}

	return context.Background()
}

// add: search.add(documents) -> (integer, err)
func (b Bindings) add(c *hexlua.Call) (hexlua.Value, error) {
	if b.Index == nil {
		return nil, c.Errorf("no index configured")
	}

	docs, err := b.documents(c, 1)
	if err != nil {
		return nil, err
	}

	if addErr := b.Index.Add(b.ctx(), docs...); addErr != nil {
		return nil, c.Errorf("%v", addErr)
	}

	return len(docs), nil
}

// update: search.update(documents) -> (integer, err)
func (b Bindings) update(c *hexlua.Call) (hexlua.Value, error) {
	if b.Index == nil {
		return nil, c.Errorf("no index configured")
	}

	docs, err := b.documents(c, 1)
	if err != nil {
		return nil, err
	}

	if updateErr := b.Index.Update(b.ctx(), docs...); updateErr != nil {
		return nil, c.Errorf("%v", updateErr)
	}

	return len(docs), nil
}

// delete: search.delete(ids) -> (boolean, err)
func (b Bindings) delete(c *hexlua.Call) (hexlua.Value, error) {
	if b.Index == nil {
		return nil, c.Errorf("no index configured")
	}

	var ids []string
	if err := c.Decode(1, &ids); err != nil {
		return nil, err
	}

	if deleteErr := b.Index.Delete(b.ctx(), ids...); deleteErr != nil {
		return nil, c.Errorf("%v", deleteErr)
	}

	return true, nil
}

// search: search.search(q) -> (results, err)
func (b Bindings) search(c *hexlua.Call) (hexlua.Value, error) {
	if b.Index == nil {
		return nil, c.Errorf("no index configured")
	}

	var q query
	if err := c.Decode(1, &q); err != nil {
		return nil, err
	}

	mode := search.ModeAll

	// Raw overrides Text+Mode (search.Query's contract), so a driver-native
	// query does not have to carry a portable mode and its mode is not
	// validated.
	if q.Raw == "" {
		parsed, err := parseMode(q.Mode)
		if err != nil {
			return nil, c.Errorf("%v", err)
		}

		mode = parsed
	}

	res, searchErr := b.Index.Search(b.ctx(), search.Query{
		Text:   q.Text,
		Mode:   mode,
		Limit:  q.Limit,
		Offset: q.Offset,
		Fields: q.Fields,
		Raw:    q.Raw,
	})
	if searchErr != nil {
		return nil, c.Errorf("%v", searchErr)
	}

	return resultsTable(res), nil
}

// documents decodes argument n (an array of document tables) into search
// documents.
func (b Bindings) documents(c *hexlua.Call, n int) ([]search.Document, error) {
	var luaDocs []document
	if err := c.Decode(n, &luaDocs); err != nil {
		return nil, err
	}

	docs := make([]search.Document, len(luaDocs))

	for i, d := range luaDocs {
		docs[i] = search.Document{ID: d.ID, Fields: d.Fields}
	}

	return docs, nil
}

// parseMode maps the Lua-visible query.mode string onto search.Mode. An
// absent mode is ModeAll; anything outside "all", "any" and "phrase" is a
// script error naming the accepted values.
func parseMode(name string) (search.Mode, error) {
	if name == "" {
		return search.ModeAll, nil
	}

	mode, ok := modes[name]
	if !ok {
		return 0, fmt.Errorf("unknown mode %q (want \"all\", \"any\" or \"phrase\")", name)
	}

	return mode, nil
}

// resultsTable renders a search.Results as the Luau-friendly
// `{total = n, hits = {{id, score, snippet}}}` table.
func resultsTable(res *search.Results) hexlua.Value {
	if res == nil {
		res = &search.Results{}
	}

	hits := make([]map[string]any, len(res.Hits))

	for i, hit := range res.Hits {
		hits[i] = map[string]any{
			"id":      hit.ID,
			"score":   hit.Score,
			"snippet": hit.Snippet,
		}
	}

	return map[string]any{
		"total": res.Total,
		"hits":  hits,
	}
}
