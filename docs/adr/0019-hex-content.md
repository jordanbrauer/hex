# ADR 0019 — hex/content: markdown content loading with frontmatter

- **Status:** Superseded by [ADR-0028](0028-unified-view-docs-pipeline.md)
- **Provenance:** drafted in the `wiki` repo's engine plan; moved here on acceptance (Track-1 plan material now lives only in this repo). Implementation spec: `.backlog/docs/zine/doc-8 - hex-content-Loader-Spec.md`.
- **Package:** `github.com/jordanbrauer/hex/content`
- **Supersedes:** —

> **Superseded (ADR-0028, TASK-176):** the Page model, frontmatter parser,
> and goldmark builder moved to `hex/view`; `hex/content` remains only as an
> opinion-free compatibility facade over the view page loader. This record is
> kept for history — the split into two pipelines and the rule that
> frontmatter parsing lives in `content` rather than `view` are no longer the
> contract.

## Decision

We added a top-level `hex/content` package that loads a tree of markdown files
with YAML frontmatter from an `fs.FS` and yields presentation-ready `Page`
values. Frontmatter parsing lives here — **not** in `hex/view/md`.

`content` is deliberately opinion-free: it does not know what a `tag`,
`alias`, `owner`, or `section` is. It produces untyped metadata plus rendered
HTML. Typed interpretation is the caller's job.

### Page

```go
package content

type Heading struct {
	Level int
	ID    string
	Text  string
}

type Page struct {
	Path        string          // "entries/connection-account.md"
	Slug        string          // deriver output; default = path minus ext
	Meta        map[string]any  // parsed frontmatter, UNTYPED
	Frontmatter []byte          // raw YAML between --- fences, for typed/ordered decode
	HTML        template.HTML   // rendered body (goldmark)
	PlainText   string          // rendered body, tags stripped (for search/MCP)
	TOC         []Heading       // headings with auto IDs
	Modified    time.Time       // from FS modtime, if available
}
```

### Loader

```go
type Markdown struct {
	GFM         bool // default true
	Footnotes   bool // default true
	Typographer bool // default true
	Linkify     bool // default true
	Highlight   bool // chroma, class-based; default true
	Unsafe      bool // pass raw HTML; default false
	Extensions  []goldmark.Extender
}

type Loader struct {
	Source fs.FS
	Include func(string) bool      // optional; nil = whole FS (path filter, not a section model)
	Slug    func(string) string    // optional; default path minus ext
	Mark    Markdown               // markdown pipeline config
}

// Two-phase, so cross-file render context (e.g. a wikilink resolver built from
// all titles/aliases) can be constructed after frontmatter is known but before
// any body is rendered. Load is the Scan+Render convenience.
func (l *Loader) Scan(ctx context.Context) ([]Page, error)                  // frontmatter only; HTML/PlainText empty
func (l *Loader) Render(ctx context.Context, pages []Page) ([]Page, error)  // fills HTML/PlainText/TOC
func (l *Loader) Load(ctx context.Context) ([]Page, error)                  // Scan then Render
```

```go
// Typed / ordered access stays on the caller's side.
func Unmarshal[T any](p Page, v *T) error // yaml.Unmarshal(p.Frontmatter, v)
```

### Provider

`content/provider` binds a configured `*Loader` under `"content"` and publishes
its embedded config (`content.toml` + `content.cue`) via `Configs() fs.FS`, per
the standard hex package convention. The content `fs.FS` itself is supplied by
the consumer (embed or disk), since only the app knows where its content lives.

## Context

The `wiki` prototype parsed frontmatter with `goldmark-meta` but only ever got
back the rendered string, because `hex/view`'s preprocessor contract is:

```go
type Preprocessor func(name string, source []byte) (string, error)
```

A `string` return **structurally cannot carry metadata**. The prototype worked
around this by discarding frontmatter at render time and re-parsing it in its
own loader.

Two distinctions forced the design:

1. **markdown *templates* vs markdown *content files*.** `view/md` renders
   templates authored as `.md` (so `{{ .X }}` works after goldmark→HTML).
   `content` loads data files that happen to be markdown. Different problems;
   they stayed separate packages (P0-5).

2. **Frontmatter is render input, not render output.** Parsed frontmatter is
   the page's *input data*, exactly analogous to a handler decoding and
   validating a request body before passing a typed struct to a template.
   Decode/parse/render belongs in `content`; template rendering belongs in
   `view`/the theme. Surfacing metadata is therefore a `content` concern and
   patching `view/md` is the wrong fix (P0-2, P0-3).

We also confirmed indexing/search does **not** belong in `content` (P0-4):
`content` is the presentation-side parse/render layer; indexing is
`hex/search`'s job, and docs-specific indexes (backlinks, tags) are the
engine's.

Why this is not the iceboxed "CMS scaffolding": `content` is **read-only
loading and parsing**. No authoring UI, no admin, no write path, no workflow.
It is the "Hugo reads your `content/` directory" primitive — the loading half,
not a CMS.

**Two-phase loading.** Rendering markdown that contains cross-file references
(e.g. the engine's `[[Wikilinks]]`) needs the *whole* corpus's frontmatter
before any single body renders — a chicken-and-egg the prototype solved with
`scan → build resolver → render`. `content` exposes the same seam publicly as
`Scan` (frontmatter only) then `Render` (bodies), so the caller can build its
resolver in between; `Load` is the one-shot convenience for the common case.

**No section concept.** `content` has no notion of "sections" — that is a docs
opinion owned by the engine (see OPEN-2 resolution: `Loader.Include` is a plain
path predicate, and the engine groups pages into sections by slug prefix).

## Consequences

- The engine module drops its loader, scan pass, frontmatter schema parsing,
  markdown pipeline, plaintext extraction, and TOC computation; it consumes
  `[]content.Page`.
- `content` and `view/md` remain separate packages. They may share an internal
  goldmark builder later, but no public coupling.
- `content` adds `yaml.v3` for frontmatter decode; it exposes raw bytes so
  callers needing key order (e.g. an infobox) can decode with `yaml.MapSlice`.
- Frontmatter decode errors surface at `Load` time with the file path, which is
  what the prototype's boot-time loader log did.
- Consumers can load from `embed.FS` or `os.DirFS`; a `disk`-backed source is a
  natural later addition, tracked as TASK-92 and triggered by a consumer
  needing content off a named `hex/disk` Disk without its own `fs.FS` bridge.
