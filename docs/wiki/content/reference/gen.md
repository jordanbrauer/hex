---
title: Artifact generation
summary: "The hex/gen library and framework catalogue: RenderManpage, RenderStub, RenderLuaManpage, the gen man/lua/docs command group, application catalogues, and the lua-check orphan gate."
aliases: [gen package, hex/gen, hex/gen/framework, generation catalogue, framework catalogue, artifact generation, RenderStub, RenderManpage, RenderLuaManpage, OrphanStubs, framework.Catalog, framework.ReadOnly]
tags: [reference, generation]
owner: "@jordanbrauer"
verified_until: 2027-06-08
infobox:
  package: "`hex/gen`"
  subpackages: "`hex/gen/framework`, `hex/gen/framework/cmd/luacheck`"
  commands: "`hex gen man|lua|docs`"
  related: "[[hex gen]], [[Lua bindings]], [[hex make]], [[Build and style a docs site]]"
---

# Artifact generation

`hex/gen` renders hex's generated artifacts and mounts the Cobra commands that
regenerate them. It is the reusable library half of the generators: `gen man`
walks a command tree into manpage markdown, `gen lua` renders Lua module
descriptors into Teal type stubs, and `gen docs` builds or live-previews an
application's documentation site. Each accepts explicit inputs — a root
command, a catalogue, intro/footer markdown, an output directory, or a docs
source tree — so an application can generate its own artifacts without touching
framework paths.

The CLI command group is documented in [[hex gen]]. This page covers the Go
package API, the application catalogue wiring, the framework catalogue in
`hex/gen/framework`, and the drift gates that keep committed manpages and stubs
honest.

## When to use it

- In `cmd/hex`, to mount the framework's hidden `gen` group that regenerates
  `docs/man/*.md`, committed Teal stubs, and `dist/wiki`.
- In a consumer application, to mount a visible `gen lua` command backed by the
  application's own catalogue (`hex make lua` scaffolds this).
- In Go code, to call `RenderManpage`, `RenderLuaManpage`, or `RenderStub`
  directly — for example when building editor tooling, embedding a docs
  artifact step, or rendering a model-projected module's stub.

Never hand-edit generated manpages or Teal stubs; the next generator run
overwrites them and the drift gates reject a tree where the two disagree. A
docs artifact is build output under `dist/` and is never committed.

## Command group API

`gen.New(o Options) *cobra.Command` builds a `gen` group with `man`, `lua`, and
— when `Options.Docs` is non-nil — `docs` subcommands. The group and subcommands
take no positional arguments (`cobra.NoArgs`).

| `Options` field | Type | Behaviour |
|---|---|---|
| `Hidden` | `bool` | Hides the group and subcommands from help and generated manpages. The `hex` CLI mounts the group hidden; a consumer app mounts it visible. |
| `Root` | `*cobra.Command` | The assembled top-level command `man` walks. Required by `man`; ignored by `lua` and `docs`. |
| `LuaOnly` | `bool` | Mounts only `lua` with an application-facing description. `Man` and `Docs` are ignored in this mode; `Hidden` still applies. |
| `Man` | `ManOptions` | Configures `man`. |
| `Lua` | `LuaOptions` | Configures `lua` and supplies the entries the Lua API manpage renders. |
| `Docs` | `*DocsOptions` | Nil omits `docs`; non-nil mounts it. |

### `ManOptions` and `LuaManOptions`

| Field | Type | Behaviour |
|---|---|---|
| `ManOptions.Name` | `string` | Page base name; pages are written as `<name>.<section>.md`. Empty falls back to `Root.Name()`; if that is also empty, `gen man` fails with no-page-name error. |
| `ManOptions.Section` | `int` | Section for the command-reference page; zero means `1`. Selects the file name only — the intro owns the pandoc front matter. |
| `ManOptions.Intro` | `Text` | Required hand-authored markdown preamble. `Text` is `func() ([]byte, error)` so a missing template fails the command lazily. |
| `ManOptions.Footer` | `Text` | Optional markdown appended after generated sections. |
| `ManOptions.Lua` | `*LuaManOptions` | Non-nil adds the companion Lua API page rendered from `Options.Lua.Entries`; nil omits it. |
| `ManOptions.OutDir` | `string` | Default output directory; empty means the current directory. The command's `--out` flag overrides it. |
| `LuaManOptions.Section` | `int` | Section for the Lua API page; zero means `3`. |
| `LuaManOptions.Intro` | `Text` | Hand-authored preamble for the Lua API page. |
| `LuaManOptions.Footer` | `Text` | Optional closing block for the Lua API page. |

`New` mounts the `man` subcommand with `--out <dir>` (default `ManOptions.OutDir`,
else the current directory). Running it writes `<name>.<section>.md` and, when
`Man.Lua` is set, `<name>.<lua-section>.md`, printing each `→ path`. The
`man` command rejects a missing page name when neither `Man.Name` nor `Root` is
present.

### `LuaOptions` and `Entry`

| Field | Type | Behaviour |
|---|---|---|
| `LuaOptions.Entries` | `[]Entry` | Catalogue of Lua modules. Stub output order follows the slice; `RenderLuaManpage` sorts by module require key. |
| `LuaOptions.OutDir` | `string` | Default output root; empty means the current directory. The command's `--out` flag overrides it. |
| `Entry.Module` | `func() *lua.Module` | Constructs the descriptor with zero bindings; it must build the full descriptor without dereferencing a backend. |
| `Entry.Target` | `string` | Stub path relative to the output root, e.g. `"cache/lua/cache.d.tl"`. Empty makes the entry read-only. |
| `Entry.ReadOnly` | `func (e Entry) ReadOnly() bool` | Reports `e.Target == ""`: documented, never written. |

`gen lua` writes one Teal stub per non-read-only entry, creating parent
directories and printing `→ path`. It skips read-only entries entirely, so an
empty catalogue writes nothing. It rejects an entry with no constructor, a
constructor returning nil, an absolute target, and a target that escapes the
output root (`.`, `..`, or a `..` prefix). A target like
`cache/lua/cache.d.tl` resolves under `--out` (or `OutDir`), never relative to
the package directory.

### `DocsOptions`

| Field | Type | Behaviour |
|---|---|---|
| `Dir` | `string` | Docs content tree; empty means `DefaultDocsDir` (`docs/wiki/content`). The `--dir` flag overrides it. |
| `Out` | `string` | Default output directory; empty means `DefaultDocsOut` (`dist/wiki`). The `--out` flag overrides it; ignored with `--serve`. |
| `Title` | `string` | Site title override; falls back to `site.toml`'s title, then a humanized content directory name. |
| `ThemeDir` | `string` | Theme directory override; empty resolves through `site.toml`, then `<Dir>/theme`, then `<Dir>/../theme`. |
| `AssetsDir` | `string` | Built frontend directory copied into the configured asset prefix (default `<out>/assets`). Empty resolves through `site.toml`, then sibling public directories. |
| `Source` | `fs.FS` | Content filesystem used instead of `os.DirFS(Dir)`; `Dir` may still resolve relative layout paths. |
| `Hooks` | `*hooks.Registry` | Optional site hook registry; nil builds a fresh registry populated by scripts from `Scripts`. |
| `Blocks` | `*lua.Blocks` | Optional Lua block registry; nil builds a fresh registry populated by scripts from `Scripts`. |
| `Scripts` | `fs.FS` | Lua script source loaded into the docs profile; nil defaults to the content source filesystem. |

`DocsOptions` is ignored when `Options.LuaOnly` is set, because that mount adds
only `lua`. Constants: `DefaultDocsDir = "docs/wiki/content"`,
`DefaultDocsOut = "dist/wiki"`, and `GeneratedHeader = "-- Code generated by hex gen lua. DO NOT EDIT."`.

The `docs` subcommand accepts `--dir`, `--out`, `--title`, `--theme`, `--assets`,
`--serve`, `--watch`, `--addr` (default `:8080`), `--dev`, and `--mcp`. Without
`--serve` it renders the complete static artifact through `hex/site/export`,
replacing the output directory only after a successful build and preserving an
existing asset directory. The artifact includes the index, entries, section and
tag pages, the A–Z lexicon, stats when the theme supplies a stats template, an
API page and OpenAPI spec when the content `site.toml` sets `[api] spec`, a 404,
redirect stubs, `search-index.json`, `graph.json`, and theme/project assets.
With `--serve` it boots the same source through `hex/site/preview` on `--addr`
instead and writes no artifact. `--watch` rebuilds on content changes, swapping
a successful rebuild behind running routes while a broken edit is logged and
the previous site keeps serving. `--dev` turns watching on unless `--watch` was
explicitly set. Serving flags (`--watch`, `--addr`, `--dev`, `--mcp`) fail with
`gen docs: --<flag> requires --serve` when passed without `--serve`.

## Rendering functions

| Symbol | Signature | Notes |
|---|---|---|
| `RenderManpage` | `func RenderManpage(root *cobra.Command, intro, footer Text) (string, error)` | Renders the command-reference markdown: intro, `# COMMANDS`, one section per visible top-level command and direct subcommand, then footer. Hidden commands, `help`, and `completion` are skipped; a hidden command's children are skipped with it. Errors on nil `root`, nil `intro`, or a `Text` that fails. Intro and footer are written verbatim; the caller owns pandoc front matter and headings. |
| `RenderLuaManpage` | `func RenderLuaManpage(entries []Entry, intro, footer Text) (string, error)` | Renders the Lua API reference: intro, one section per module sorted by require key (independent of catalogue order), function signatures, records, and types, then optional footer. Read-only entries are included. Errors on missing intro or an incomplete entry. |
| `RenderStub` | `func RenderStub(module *lua.Module) (string, error)` | Renders one deterministic Teal stub: generated header, module record with fields before functions, doc prose and LuaDoc tags, auxiliary records after the module record, reserved Lua keywords rendered as `["name"]`, variadic signatures, and a `return <module>` line. Rejects incomplete fields/records, non-snake_case member names, and a variadic function with a blank type. |
| `New` | `func New(o Options) *cobra.Command` | Builds the `gen` command group described above. |

`RenderStub` output is byte-stable: two renders of the same descriptor are
identical, and the committed `<pkg>/lua/*.d.tl` files are exactly its output.
The generated header is `GeneratedHeader`.

## Application catalogue

A scaffolded application mounts only `gen lua`, visibly, over its own catalogue:

```go
package command

import (
	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/gen"

	"example.com/app/app/lua"
)

// LuaGen returns the visible app-facing gen group: only `gen lua`,
// backed by this application's catalogue.
func LuaGen(root *cobra.Command) *cobra.Command {
	return gen.New(gen.Options{
		Root:    root,
		LuaOnly: true,
		Lua:     gen.LuaOptions{Entries: applua.Catalog()},
	})
}
```

`hex make lua` writes `app/lua/catalog.go` in package `applua`, starting from
`framework.ReadOnly()` and appending application modules with targets above the
`// hex:lua-modules` marker:

```go
package applua

import (
	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/gen/framework"
	"github.com/jordanbrauer/hex/lua"

	"example.com/app/widget/lua"
)

func Catalog() []gen.Entry {
	return append(framework.ReadOnly(),
		gen.Entry{
			Module: func() *lua.Module { return widgetlua.New(widgetlua.Bindings{}) },
			Target: "widget/lua/widget.d.tl",
		},
		// hex:lua-modules
	)
}
```

Framework entries in the application catalogue have no target: they document
the framework modules available to scripts, while the framework keeps its
committed stubs embedded in its own packages. Filtering the slice (for example
with `slices.DeleteFunc`) drops a framework module the application does not
script; commenting out or deleting an application entry drops that module.
See [[Lua bindings]] for the descriptor model and [[hex make]] for the
generators that wire the catalogue and command.

## Framework catalogue and drift gate

`hex/gen/framework` is the framework's own Lua catalogue, separated so
importing `hex/gen` does not pull in every Lua binding package.

| Symbol | Signature | Notes |
|---|---|---|
| `Catalog` | `func Catalog() []gen.Entry` | One entry per descriptor-backed framework Lua module, in require-name order (`ai`, `bdd`, `cache`, `config`, `db`, `disk`, `env`, `errors`, `events`, `i18n`, `log`, `policy`, `queue`, `search`, `site`, `webtest`), each with its committed `Target` path such as `cache/lua/cache.d.tl`. Returns a fresh slice. |
| `ReadOnly` | `func ReadOnly() []gen.Entry` | Same entries and order with every `Target` cleared, for application catalogues that document framework modules without rewriting their embedded stubs. Returns a fresh slice. |
| `OrphanStubs` | `func OrphanStubs(fsys fs.FS, entries []gen.Entry) ([]string, error)` | Returns sorted slash-separated `<pkg>/lua/*.d.tl` paths under `fsys` that no non-empty `Entry.Target` claims. A stub is an orphan when its package declares descriptor constructors including `New`, or when no Go package owns the directory; a package whose only constructor has another name (such as `repl/lua`'s `NewModule`) owns its hand-installed stub and is skipped. |

The repository's `just lua-check` recipe is the drift gate:

```bash
go run ./cmd/hex gen lua
go run ./gen/framework/cmd/luacheck
git status --porcelain --untracked-files=all -- '*.d.tl'
```

The first step regenerates the framework stubs. `luacheck` calls
`framework.OrphanStubs(os.DirFS("."), framework.Catalog())` and fails naming
any tracked stub whose path has no catalogue target — an orphan left after a
catalogue entry or target changes. The final `git status` step catches modified,
deleted, and brand-new untracked stubs, which is why `just lua-check` compares
status rather than diff. `just man-check` regenerates the manpages and checks
`git diff --quiet -- docs/man`; `just lint` runs both recipes.

Two in-process tests in `gen/framework` keep the catalogue complete:
`TestCatalog_coversEveryDescriptorBackedBindingPackage` fails when a top-level
`<pkg>/lua` package declaring a descriptor constructor has no entry in
`framework.Catalog()`, and `TestCatalog_rawFunctionsDeclareStubMetadata` fails
when a catalogued module has a `lua.Raw` function with neither `Params` nor
`Returns`. `TestTypeStubs_matchTheirDescriptors` renders every framework entry
and compares it byte-for-byte with the committed stub at its target.

## Framework CLI wiring

`cmd/hex/app/command/root.go` mounts the group hidden, last, after every other
command is attached so `gen man` walks the complete tree:

```go
root.AddCommand(gen.New(gen.Options{
	Hidden: true,
	Root:   root,
	Man: gen.ManOptions{
		Name:    "hex",
		Section: 1,
		Lua:     &gen.LuaManOptions{Section: 3},
		OutDir:  "docs/man",
	},
	Lua:  gen.LuaOptions{Entries: framework.Catalog()},
	Docs: &gen.DocsOptions{Dir: gen.DefaultDocsDir, Out: gen.DefaultDocsOut},
}))
```

The real root supplies embedded intro/footer templates for both manpages
through `embedfs.ManTemplate`; the snippet abbreviates those callbacks. The
hidden group is excluded from `hex --help` and from the manpage it generates,
but still runs when named (`hex gen lua`, `hex gen man`, `hex gen docs`).

## Failure modes and gotchas

| Situation | Result |
|---|---|
| `gen man` with empty `Man.Name` and empty `Root` name | Error: `gen man: no page name; set ManOptions.Name or pass a root command`. |
| `RenderManpage(nil, ...)` or nil intro | Error; `RenderLuaManpage` with nil intro also errors. |
| `gen lua` entry with no `Module` or nil `Module()` result | Command error naming the catalogue entry. |
| `Entry.Target` absolute or escaping the output root | Command error naming the offending entry and module. |
| `gen lua` with only read-only entries | No files written; command succeeds. |
| Stale, untracked, or deleted stub | `just lua-check` fails; regenerate and commit or remove the orphan. |
| Orphan tracked `<pkg>/lua/*.d.tl` | `luacheck` fails naming the stub; remove it or restore the catalogue entry. |
| Serving flag without `--serve` | Error: `gen docs: --<flag> requires --serve`. |
| `gen docs` build fails | Output directory is replaced only after a successful build; the previous artifact remains. |
| Broken edit under `--serve --watch` | Logged error; the previous site keeps serving. |

## References

- GoDoc: [`hex/gen`](https://pkg.go.dev/github.com/jordanbrauer/hex/gen),
  [`hex/gen/framework`](https://pkg.go.dev/github.com/jordanbrauer/hex/gen/framework)
- Source: `gen/gen.go`, `gen/man.go`, `gen/stub.go`, `gen/docs.go`,
  `gen/teal.go`, `gen/framework/catalog.go`, `gen/framework/stubs.go`,
  `gen/framework/cmd/luacheck/main.go`
- CLI wiring: `cmd/hex/app/command/root.go`;
  `cmd/hex/infrastructure/embedfs/templates/lua/catalog.go.tmpl`,
  `.../lua/command_gen.go.tmpl`
- Tests: `gen/gen_test.go`, `gen/lua_test.go`, `gen/docs_test.go`,
  `gen/framework/catalog_test.go`, `gen/framework/completeness_test.go`
- Related: [[hex gen]], [[Lua bindings]], [[hex make]],
  [[Build and style a docs site]], [[CLI]], [[Lua plugins]]
