---
title: Search
summary: "The driver-agnostic fulltext contract: documents, schemas, queries, modes, hits, the memory and SQLite FTS5 drivers, the provider's config, and the Lua module."
aliases: [hex/search, fulltext search, search index, search drivers, fts5, bm25, hex/search/memory, hex/search/sqlite]
tags: [reference, search]
verified_until: 2027-06-08
infobox:
  package: "`hex/search`"
  drivers: "`hex/search/memory`, `hex/search/sqlite`"
  provider: "`hex/search/provider`"
  config: "`search.*` ([[Configuration]])"
  related: "[[Site engine]], [[Database]], [[Lua bindings]], [[Providers]]"
---

# Search

`hex/search` is a driver-agnostic fulltext search abstraction over
schema-shaped documents (ADR-0020, `docs/adr/0020-hex-search.md`). Like
[[Database|hex/db]], the interface lives in the core package, concrete backends
live in subpackages that self-register, and the provider selects a driver from
config.

The package is **generic**: it knows documents, fields, weights, and queries. It
does not know what a wiki entry, a tag, or a product is. [[Site
engine|hex/site]] is one consumer — it opens an index with a documentation
schema — and your app can open its own indexes with its own schemas. One app may
hold several indexes at once.

## When to use it

- To add fulltext search to an app without committing to a backend: the
  `Opener`/`Index` contract is the same for the memory and SQLite drivers.
- In tests, with `search/memory` for a dependency-free, deterministic index.
- In production, with `search/sqlite` for real BM25 ranking, snippets, optional
  stemming, and persistence.
- Through `hex/search/provider`, which binds a configured `search.Opener`
  under `"search"` so consumers can open their own schemas.
- From Lua through the `search` module, when the app passes the opened index to
  `hex/search/lua/provider`.

Do not use it as a database query layer. It indexes text fields and ranks
matches; relational filtering, joins, and transactions belong to
[[Database|hex/db]]. Do not compare scores across drivers or queries — see the
contract below.

## The mental model

```text
search.Config{Driver, Path}
  └─ search.Open ──► Opener            (no I/O yet)
        └─ Open(schema) ──► Index      (schema fixed for this index)
              ├─ Add(docs…)
              ├─ Update(docs…)         (upsert by ID)
              ├─ Delete(ids…)
              ├─ Search(query) ──► Results{Total, Hits}
              └─ Close()
```

The **schema** is declared once, at `Open`. Changing fields — adding or
removing — means a new index; a persistent SQLite index reopens its existing
table and refuses a different field set rather than silently reinterpreting
data. Treat a weight or stemming change as a new index too.

## The contract

The package documents eight rules; they are the behaviour every driver
implements and `searchtest.Contract` tests:

1. No match is not an error: zero hits returns `&Results{Total: 0}`.
2. The schema is fixed at `Open`; changing fields means a new index.
3. Unknown document fields are ignored unless `Schema.Strict`.
4. Scores are relative within one result set — never compare them across
   drivers or queries, and never persist them.
5. Field weights bias ranking; the exact formula is driver-defined.
6. Search is safe concurrently with itself and with writers.
7. `Query.Limit <= 0` uses the driver default (10); drivers may clamp.
8. Snippets are best-effort; callers must handle empty strings.

`Query.Raw` is the documented escape hatch for driver-native syntax. Portable
code uses `Query.Text` + `Query.Mode`; the memory driver rejects `Raw`, and the
SQLite driver passes it to FTS5 unchanged.

## Documents, schemas, and queries

```go
type Document struct {
	ID     string
	Fields map[string]string
}
```

A document is a stable ID plus named text fields. Fields absent from the schema
are ignored unless the schema is strict; schema fields absent from a document
are indexed as empty.

| Type | Field | Meaning |
|---|---|---|
| `Field` | `Name` | Field name; drivers may restrict the character set. |
| | `Weight` | Ranking bias; `0` means the default weight `1`. |
| `Schema` | `Fields` | The ordered field set. |
| | `Stem` | Porter stemming where the driver supports it. |
| | `Strict` | Reject documents carrying fields outside the schema. |
| `Query` | `Text` | The user-facing query, tokenized by the driver. |
| | `Mode` | How terms combine. |
| | `Limit`, `Offset` | Paging; `Limit <= 0` means the driver default. |
| | `Fields` | Restrict the search to these fields; empty means all. |
| | `Raw` | Driver-native query; overrides `Text`+`Mode`. |
| `Hit` | `ID`, `Score`, `Snippet` | One match; higher score is better within the set. |
| `Results` | `Total`, `Hits` | `Total` may exceed `len(Hits)`. |

`Mode` has three values:

| Constant | Value | Meaning |
|---|---|---|
| `ModeAll` | 0 (default) | Every term must match. |
| `ModeAny` | 1 | Any term may match. |
| `ModePhrase` | 2 | The exact phrase must match. |

`search.Config` selects and configures a driver: `Driver` names a registered
driver (`"sqlite"` or `"memory"`), and `Path` is driver-specific. `search.Open`
builds the opener; no index I/O happens until you call `Opener.Open`.

## Drivers

| Driver | Ranking | Persistence | Stemming | Use it for |
|---|---|---|---|---|
| `memory` | Weighted term frequency | None | No | Tests and small corpora rebuilt every boot. |
| `sqlite` | BM25 with per-field weights | A file path or `:memory:` | Porter, opt-in | Production indexes that survive restarts. |

### `hex/search/memory`

Pure Go, zero dependencies, deterministic. Tokens are lowercased runs of letters
and digits; each field contributes `weight × occurrences`, with per-term
occurrences capped at 20 so one stuffed field cannot dominate. Ties break by ID
ascending, and `Schema.Stem` is ignored. Snippets are a 160-byte window around
the first matching term, with no markup. `Query.Raw` is rejected.

The driver registers itself from `init()`; import it for its side effect when
you call `search.Open` directly:

```go
import (
	_ "github.com/jordanbrauer/hex/search/memory"
)
```

### `hex/search/sqlite`

SQLite FTS5 through `modernc.org/sqlite` (already a hex dependency, so no new
module). It creates a `docs` FTS5 virtual table in the database, with
`id UNINDEXED` plus one column per schema field. Ranking is real BM25 with the
schema weights applied per column; the exposed score is the negated BM25 value,
so higher is still better. Snippets use FTS5's `snippet()` with
`<mark>`/`</mark>` markers. `Schema.Stem` selects the `porter` tokenizer.

- Field names must match `^[a-zA-Z_][a-zA-Z0-9_]*$`; they become column names.
- `Path` is a file path or `":memory:"`; empty means `":memory:"`.
- An in-memory index pins the connection pool to one connection, because every
  pooled connection would otherwise be a separate database.
- Reopening a persistent index with a different schema is an error.

The driver self-registers from `init()`; `hex/search/provider` imports both
built-in drivers so an app that registers the provider has both available.

## Provider

`hex/search/provider` reads the `search` namespace and binds a `search.Opener`
under `"search"`. Register it before any provider that consumes search —
`hex/site/provider` looks up the binding in its `Register`.

```toml
# config/search.toml
driver = "sqlite"
path = ":memory:"
```

| Key | Default | Meaning |
|---|---|---|
| `driver` | `"sqlite"` | Registered driver name. |
| `path` | `":memory:"` | SQLite file path or `":memory:"`; ignored by memory. |

`Register` performs no index I/O: it selects the driver and binds the opener.
Consumers call `Open` with their own schema. The provider field `Namespace`
defaults to `"search"`.

```go
package main

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/search"

	_ "github.com/jordanbrauer/hex/search/memory"
)

func main() {
	ctx := context.Background()

	opener, err := search.Open(ctx, search.Config{Driver: "memory"})
	if err != nil {
		panic(err)
	}

	index, err := opener.Open(ctx, search.Schema{
		Fields: []search.Field{
			{Name: "title", Weight: 10},
			{Name: "body"},
		},
	})
	if err != nil {
		panic(err)
	}

	defer index.Close()

	docs := []search.Document{
		{ID: "/guides/install", Fields: map[string]string{
			"title": "Installing hex",
			"body":  "Install the CLI, then scaffold an application.",
		}},
		{ID: "/guides/config", Fields: map[string]string{
			"title": "Configuration",
			"body":  "hex layers TOML files by environment.",
		}},
	}

	if err := index.Add(ctx, docs...); err != nil {
		panic(err)
	}

	res, err := index.Search(ctx, search.Query{Text: "install", Mode: search.ModeAny, Limit: 5})
	if err != nil {
		panic(err)
	}

	fmt.Println(res.Total)

	for _, hit := range res.Hits {
		fmt.Println(hit.ID, hit.Score, hit.Snippet)
	}
}
```

## The site's index

`hex/site` opens its index through `Options.Search` (or the memory driver when
nil) with a fixed documentation schema:

| Field | Weight | Source |
|---|---|---|
| `title` | 10 | Entry title. |
| `aliases` | 5 | Frontmatter aliases, joined. |
| `tags` | 3 | Frontmatter tags, joined. |
| `summary` | 2 | Frontmatter summary. |
| `body` | 1 | Plaintext body. |

Site queries use `ModeAny`, which suits documentation search better than
requiring every word, and `Site.Search` enriches each hit with the entry's slug,
title, summary, and tags. `search.document` hooks may reshape a document's
fields but not its ID; a changed ID fails the build because results map back to
pages through it.

The browser-side `search-index.json` is a **different artifact**, built by the
renderer from entries rather than by this package. See [[Site rendering and
themes]] for its fields and byte budget.

## Lua

`hex/search/lua` exposes one opened index as the `search` module. The
application supplies the index — and therefore the schema — through
`hex/search/lua/provider`. After `hex/lua/provider`, register
`&searchluaprovider.Provider{Index: index}` with the `search.Index` you opened;
the provider never closes it and does no index I/O in Register.

The module's functions follow the `(value, err)` convention:

```lua
local search = require("search")

local n, err = search.add({
  { id = "guide", fields = { title = "Guides", body = "how to build" } },
})
if err ~= nil then
  error(err)
end

local results, err = search.search({ text = "guides", mode = "any", limit = 5 })
if err ~= nil then
  error(err)
end

for _, hit in ipairs(results.hits) do
  print(hit.id, hit.score, hit.snippet)
end
```

| Function | Arguments | Returns |
|---|---|---|
| `search.add` | array of `{id, fields}` | number indexed |
| `search.update` | array of `{id, fields}` | number updated |
| `search.delete` | array of IDs | `true` when the call succeeds; missing IDs are not an error |
| `search.search` | `{text, mode, limit, offset, fields, raw}` | `{total, hits}` |

Modes are the strings `"all"`, `"any"`, and `"phrase"`; an absent mode is
`"all"`, and anything else is an error. The caller owns the index: the provider
never closes it. Registering the provider without a shared `hex/lua` environment
is a silent no-op. See [[Lua bindings]] for the descriptor and stub conventions.

## Failure modes

| Situation | Result |
|---|---|
| Unknown driver name | `search: unknown driver "x" (registered: […])` |
| `Open` with no fields | driver error: a schema needs at least one field |
| `Add` an ID that already exists | error; use `Update` |
| Unknown ID to `Update` | inserted |
| Unknown ID to `Delete` | ignored |
| Document field outside a `Strict` schema | error |
| `Query.Raw` on the memory driver | error; use `Text` + `Mode` |
| SQLite field name outside the identifier set | `Open` error |
| Reopen a SQLite file with a different field set | error naming the existing and wanted fields |
| Zero matches | `Results{Total: 0}`, nil error |
| Empty query text | zero hits, nil error |

## Threading and ownership

- Every `Index` is safe for concurrent searches and writes; the driver owns its
  locking (the memory driver uses a `sync.RWMutex`, SQLite uses `database/sql`).
- The caller owns the index and closes it. Opening the same SQLite file twice
  creates two independent handles to the same table — decide which one writes.
- `Opener` performs no I/O; one opener can open many indexes with different
  schemas.
- A `Document` and its `Fields` map are read-only after the call. The memory
  driver stores the map by reference, so mutating it after indexing changes
  what a later search sees; do not reuse a mutable map across writes.
- `Schema` is copied at `Open`; mutating your slice afterwards changes nothing.

## References

- GoDoc: [`hex/search`](https://pkg.go.dev/github.com/jordanbrauer/hex/search),
  [`hex/search/memory`](https://pkg.go.dev/github.com/jordanbrauer/hex/search/memory),
  [`hex/search/sqlite`](https://pkg.go.dev/github.com/jordanbrauer/hex/search/sqlite),
  [`hex/search/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/search/provider),
  [`hex/search/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/search/lua)
- ADR-0020 (`docs/adr/0020-hex-search.md`) — the abstraction and its drivers.
- Upstream: [SQLite FTS5](https://www.sqlite.org/fts5.html),
  [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)
- Tests: `search/search_test.go`, `search/memory/memory_test.go`,
  `search/sqlite/sqlite_test.go`, `search/provider/provider_test.go`,
  `search/lua/lua_test.go`; drivers and third-party backends can run
  `search/searchtest.Contract`
- Related: [[Site engine]], [[Database]], [[Configuration]], [[Lua bindings]],
  [[Providers]]
