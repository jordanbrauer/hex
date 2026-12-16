# ADR 0020 — hex/search: fulltext search abstraction

- **Status:** Accepted
- **Provenance:** drafted in the `wiki` repo's engine plan; moved here on acceptance (Track-1 plan material now lives only in this repo). Plan docs live in `.backlog/docs/zine/`.
- **Package:** `github.com/jordanbrauer/hex/search` (+ `search/memory`, `search/sqlite`, `search/provider`)
- **Tracker:** TASK-18
- **Related:** ADR-0019 (`hex/content` produces the `Document`s), `db` (driver-agnostic precedent, ADR-0004 there)

## Decision

We added a top-level `hex/search` package: a **driver-agnostic fulltext search
abstraction** over schema-shaped documents, plus driver subpackages and a
provider. Like `hex/db`, the interface lives in `search`; concrete backends
live in `search/<driver>` and self-register; the provider selects a driver from
config.

`search` is generic — it knows documents, fields, and weights. It does **not**
know what a "wiki entry" or "tag" is.

### Document + schema

A document is a stable ID plus named text fields. A schema declares the field
set and per-field weights once, at open time.

```go
package search

type Document struct {
	ID     string
	Fields map[string]string // field name → text; missing fields are ignored
}

type Field struct {
	Name   string
	Weight float64 // relative score weight; default 1.0
}

type Schema struct {
	Fields []Field
	Stem   bool // porter stemming where the driver supports it
	Strict bool // error on unknown document fields (default: ignore, forward-compat)
}
```

### Query + results

```go
type Mode int

const (
	ModeAll    Mode = iota // every term must match (default)
	ModeAny                // any term matches
	ModePhrase             // exact phrase
)

type Query struct {
	Text   string
	Mode   Mode
	Limit  int      // 0 → driver default (10); drivers may clamp
	Offset int
	Fields []string // restrict search to these fields; empty = all
	Raw    string   // driver-native query; overrides Text+Mode when set
}

type Hit struct {
	ID      string
	Score   float64 // relative within this result set; not portable across drivers/queries
	Snippet string  // best fragment, may be empty
}

type Results struct {
	Total int
	Hits  []Hit
}
```

### Index + opener

```go
type Index interface {
	Add(ctx context.Context, docs ...Document) error    // append
	Update(ctx context.Context, docs ...Document) error // replace by ID
	Delete(ctx context.Context, ids ...string) error
	Search(ctx context.Context, q Query) (*Results, error)
	Close() error
}

// Opener opens an Index bound to a Schema. Configured from hex/search config;
// no I/O until Open (so it is cheap to bind at Register time).
type Opener interface {
	Open(ctx context.Context, schema Schema) (Index, error)
}
```

### Drivers + config

```go
type Config struct {
	Driver string // "sqlite" (default) | "memory"
	Path   string // sqlite: file path or ":memory:"
	Stem   bool
}

type DriverFactory func(Config) (Opener, error)

func Register(name string, f DriverFactory)
func Open(ctx context.Context, cfg Config) (Opener, error) // selects by cfg.Driver
```

`search/memory` and `search/sqlite` call `Register` from `init()`; the provider
blank-imports both and selects via `cfg.Driver`.

### Provider

`search/provider.Provider{Namespace: "search"}` reads `search.*` config,
`Open`s the driver-selected `Opener`, and binds it under `"search"`. Publishes
`search.toml` + `search.cue` via `Configs() fs.FS`.

Consumers resolve `"search"` and open their own index with their own schema, so
one app can have several indexes and lifecycle is consumer-owned:

```go
opener := container.Must[*search.Opener](c, "search")   // or search.Opener value
idx, err := (*opener).Open(ctx, docsSchema)
```

## Semantics (the contract)

1. **No match is not an error.** Zero hits → `&Results{Total: 0}`, `nil` error.
2. **Schema fixed at `Open`.** Changing fields = a new index.
3. **Unknown document fields** are ignored by default; `Schema.Strict` errors.
4. **Scores are relative** within one result set. Never compare scores across
   drivers or queries; never persist them.
5. **Weights** bias ranking: a hit in a `Weight: 10` field outranks the same hit
   in a `Weight: 1` field. Exact ranking formula is driver-defined (BM25 for
   sqlite; weighted term-frequency for memory).
6. **Concurrency:** `Search` is safe concurrently with itself and with writers.
   Writers (`Add/Update/Delete`) may serialize internally.
7. **Limits:** `Limit <= 0` → driver default; drivers may clamp to a max.
8. **Snippets** are best-effort; callers must handle empty.

## Drivers

### `search/memory` — default for tests + small corpora

Pure Go, zero dependencies, ephemeral. Tokenizes on non-alphanumeric, lowercases,
counts per-field occurrences, and scores `Σ weight × termFreq` (mirroring the
prototype's `NaiveSearcher`, with body hits capped). Implements `ModeAll`,
`ModeAny`, `ModePhrase`. A snippet is a byte window around the first body hit.
Deterministic tie-break: `ID` ascending.

### `search/sqlite` — scalable / real BM25

FTS5 via `modernc.org/sqlite` (already a hex dependency — no new module dep).
Creates `CREATE VIRTUAL TABLE … USING fts5(<fields…>)` from the schema, queries
with `MATCH` built from the query `Mode` (quoted terms; `AND`/`OR`), ranks with
`bm25(t, w1, w2, …)` using field weights in schema order, and uses
`snippet()`/`highlight()` for fragments. Supports `Path` = file (persistent) or
`:memory:` (ephemeral). Optional porter stemming via `Schema.Stem`.

Config default driver: **`sqlite`** (per TASK-18 "sqlite FTS first"). `memory`
is the recommended choice for unit tests and tiny/rebuild-every-boot corpora.

## Context

The `wiki` prototype shipped a hand-rolled `NaiveSearcher` — a weighted
substring scorer with hardcoded fields (title 10, aliases 5, tags 3, summary 2,
body 1 capped at 20) and an exact-title bonus. It works well for ~65 entries but
is docs-specific and cannot scale, tokenize, or persist.

hex already intends `hex/search` (TASK-18: "sqlite FTS first; later meilisearch,
elasticsearch"). The engine wants to **dogfood** it rather than carry its own
searcher (plan P0-4). That requires a stable interface the engine can code
against *before* the FTS driver is finished — hence this ADR fixes the contract;
the sqlite driver can land behind it incrementally, with `memory` unblocking the
engine immediately.

The `Document`+`Schema`+weights model preserves the prototype's field weighting
generically: the engine declares the weights, `search` applies them, and the
engine may re-rank the top-K (e.g. an exact-title boost) on top of the returned
scores.

## Consequences

- The engine drops `NaiveSearcher`; it builds `[]search.Document` from
  `[]content.Page` and opens one `search.Index` at boot.
- No new module dependency: `sqlite` reuses `modernc.org/sqlite`; `memory` is
  stdlib-only.
- `search` and `db` share the same driver-agnostic shape; keep them consistent
  (registry + subpackage drivers + provider).
- Record `modernc.org/sqlite` (FTS) in the wrapped-libraries table noting the
  search driver, distinct from its `db` use.
- Future drivers (`meilisearch`, `elasticsearch`) slot in as subpackages; the
  `Opener`/`Index` contract must not grow driver-specific methods (escape hatch
  via a driver-specific interface assertion if ever needed).
- `Query.Raw` is the documented escape hatch for driver-native syntax; portable
  code uses `Text`+`Mode`.
