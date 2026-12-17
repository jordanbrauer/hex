---
title: hex
section: 7
header: hex manual
footer: hex
---

# NAME

hex - conventions for building applications on the hex framework

# DESCRIPTION

hex is an opinionated Go application framework: an IoC container, service
providers with a Register → Boot → Shutdown lifecycle, a typed event bus,
layered config, logging, an HTTP server, a view engine, an embedded Lua
runtime, a queue, a scheduler, and more, behind coherent interfaces. This page
describes the conventions a hex application follows. Generate code with
**hex**(1) rather than hand-authoring it — the generators place files in the
locations described here and wire them in for you.

# PROJECT LAYOUT

A hex project has a fixed shape. Each directory has one responsibility.

`app/`
:   Application wiring. `app/boot.go` registers providers in order;
    `app/provider/` holds the app's service providers; `app/command/` is the
    Cobra command tree; `app/controller/` holds HTTP controllers;
    `app/build/` carries build metadata.

`domain/`
:   Business logic. Each `domain/<name>/` package holds the entity and a
    `Repository` port interface, plus (for `hex make domain`) a `Service` and
    sentinel errors. A hex **Model** is an ordinary Go struct with declarative
    tags in `domain/<name>/` alongside its repository port, hooks, and custom
    actions. Domain code depends on nothing outside itself — no database, no
    HTTP, no Lua/CLI/MCP, and no framework adapters.

`infrastructure/`
:   Adapters that implement domain ports (for example a SQL-backed
    `Repository` in `infrastructure/<dialect>/`). This is the only layer that
    imports drivers. SQL adapters may implement `model.Transactor` so write
    actions run in a transaction.

`config/`
:   TOML configuration, a CUE schema, and the env map. See **hex**(5).

`data/`
:   Local runtime state, primarily SQLite database files. Ignored by git; the
    scaffold keeps the directory itself with a tracked `.gitkeep`.

`database/`
:   `migrations.go` plus timestamped `migrations/*.sql` files. Migrations are
    standalone raw SQL, generated or hand-edited; running them never reflects a
    model.

`lib/`
:   Local utility packages that are not domain logic.

`web/`
:   The frontend source, when the app has one: `views/` (Go templates),
    `resources/` (CSS/JS/TS source), and `public/` (hand-authored static files
    served at `/`), with `package.json` and the build config beside them. The
    build writes `dist/web`, which the web provider serves under `/assets`; the
    whole `dist/` tree is generated and gitignored.

# MODELS

Hex is model-first. A **Model** is an ordinary Go struct with declarative tags
in its own domain package (`domain/<name>/`); the framework ships the runtime,
projections, and generator templates, never an application model type. There is
no per-model descriptor file: `model.Define[T]()` reflects the struct once into
an immutable `ModelSchema`, and bad definitions fail Bootstrap.

Tags are deliberate and separate from generic serialization tags, which hex
never reads or writes:

- `model` — `primary` (exactly one string/integer ID field per model),
  `readonly`/`immutable`, `transient` (model/surface output, never persisted),
  relation mappings (`belongs_to=...`, `has_many=...`, `many_to_many=...`), and
  `-` (hide from the model entirely).
- `httpx` — HTTP/JSON/OpenAPI name, visibility (`-`), and custom action input
  locations (`query:<name>`, `header:<name>`, `path:<name>`, `body:<name>`).
- `lua`, `cli`, `db` — per-surface names/visibility for Lua, CLI, and SQL
  column mapping.
- `validate` — rules parsed into `hex/validate` (zog) schemas.
- `json`, `yaml`, `toml` — left untouched for your own serializers; model
  adapters never consult them.

Naming follows Laravel conventions through `hex/str` and inflection: plural
snake_case tables/collections (`BlogPost` -> `blog_posts`), singular snake_case
foreign keys (`customer_id`), singular alphabetical pivots (`post_tag`).
`WithTable`/`WithCollection` and explicit relation keys/pivots override
defaults.

`model.Define[T]()` enables five default actions — `index`, `show`, `store`,
`update`, `destroy` — calling `List`, `Get`, `Create`, `Update`, `Delete` on
the repository port. Options whitelist/disable/replace actions
(`OnlyActions`, `DisableActions`, `WithoutDefaultActions`/`WithoutCRUD`), add
custom Go actions (`WithAction`/`ActionSpec`), attach a repository, hooks, or
policy, and override names. Custom actions are Go-first.

`hex/model/provider` binds the app catalog as `"models"`; plugin/domain
providers contribute definitions through the contribution seam during Boot.
A shared `model.Dispatcher` runs every action: coerce input, validate, check
the policy seam, open a write transaction (`model.Transactor`; validation runs
before `BEGIN`), run before/after hooks, run the handler, commit, then
`after_commit` or `after_rollback` outside the transaction. In-transaction
hooks stay local (no HTTP/LLM/queue/email); side effects belong in
`after_commit`. Custom actions may opt out with `Transactional(false)` and use
`model.RunInTransaction` for explicit multi-step transactions. `*model.Error`
wraps `hex/errors` with model/action context and structured field issues.

Surfaces are package-only projections over the same dispatcher:

- HTTP/OpenAPI (`hex/model/http`, `hex/model/openapi`) — Echo v5 routes with
  schema-driven binding, RFC 9457 `problem+json` errors, and programmatic
  OpenAPI 3.1 at `/openapi.json` (no Huma, no DTO codegen). Raw controllers
  remain the escape hatch; routes coexist on the same Echo server.
- Lua/REPL (`hex/model/lua`, `hex/model/lua/provider`) — generated `lua.Module`
  descriptors named after collections with typed records, `(value, err)`
  functions, and Teal stubs rendered through the catalogue. Manual descriptors
  remain compatible.
- CLI (`hex/model/cli`) — Cobra command groups per collection with `cli`-tag
  flags/arguments, JSON output, and coexistence with hand-written commands and
  `.hex/command` Lua plugins.
- MCP (`hex/model/mcp`) — selected actions registered as tools (`<model>_<action>`)
  on the existing `hex/mcp` server with schemas derived from `httpx`/`validate`.

`hex make model <name>` scaffolds the model struct, repository port, raw SQL
migration pair, catalog provider wiring, and optional SQL adapter; views and
docs rendering remain separate (`hex/view`, `hex/site`). Lua
script modules/plugins, template scripts, and Pug mixins are not Models.

# DOCUMENTATION

A project that publishes a documentation site collocates its source under
`docs/wiki/`, beside the rendered manpage sources in `docs/man/`:

`docs/wiki/content/`
:   Markdown entries with frontmatter, plus the optional `site.toml` that
    declares identity, sections, the theme/assets layout, and the optional
    `[api] spec` OpenAPI document for the API docs tab.

`docs/wiki/theme/`
:   The site's theme: templates, design tokens, and static assets.

`docs/wiki/resources/`
:   The docs frontend source, with `package.json` and the build config beside
    it. The frontend builds straight into `dist/wiki/assets`; there is no
    `docs/wiki/public` intermediate.

`dist/wiki/`
:   The complete generated docs artifact: pages, `search-index.json`,
    `graph.json`, and the theme and frontend assets. It is build output, never
    committed.

Build the artifact with **hex gen docs** (defaults: `docs/wiki/content` to
`dist/wiki`). Preview it on `:8080` with **hex gen docs --serve**; `--watch`
rebuilds on content changes, and `--dev` watches by default. Assets are always
served revalidating, so theme edits show up on reload. The artifact preserves
an existing asset directory (`dist/wiki/assets` by default, or the content
`site.toml` `asset_prefix` subtree), so the frontend build and the site build
do not overwrite each other. A content `site.toml` `[api] spec` (a local OpenAPI JSON
or YAML file relative to the content tree, or an `http(s)` URL) opts into the
API docs tab: **gen docs** exports `/api` and the spec artifact (or serves them
under **--serve**), rendered client-side by the theme's site-owned bundle.
With `[api]` unset, the tab, page, and artifact stay absent. The retired **hex
site build** and **hex site serve** commands map onto **gen docs** with no alias;
the `hex/site` packages remain the library and provider behind the command.

# MARKER COMMENTS

Generators auto-wire new code by inserting a line above a marker comment. The
marker must be the first non-whitespace token on its own line. **Never remove
these markers** — they are how **hex**(1) finds where to register new code.

`// hex:providers`
:   in `app/boot.go` — provider registrations.

`// hex:commands`
:   in `app/command/root.go` — top-level command registrations. Command
    groups get their own `// hex:commands:<group>` marker in the group's
    `root.go`.

`// hex:routes`
:   in `app/provider/routes.go` — HTTP route registrations.

`// hex:models`
:   in `app/provider/models.go` — `model.Define[T]()` catalog entries, created
    by **hex make model**.

`// hex:web-provider`
:   in `app/provider/web.go` — the built-asset set and the hand-authored
    `web/public` mount on the web provider, written by **hex make frontend**.

`// hex:repl`
:   in `app/provider/repl_bindings.go` — Lua module bindings (`require("name")`).
    Reserved: no generator writes here yet, so add bindings by hand above the
    marker. REPL UI hooks (`require("repl")`) are separate hand-authored,
    embedded `app/repl/*.{lua,tl,fnl}` scripts loaded by `hex/repl/provider`
    during Boot; no generator creates them either.

# REPL AND TUI

`hex/repl` is the first-class console surface and an embeddable Bubble Tea
component. The default view is a compact transcript/prompt/input prompt; `Ctrl+O`
toggles the full-screen markup layout and HUD, `Ctrl+B` toggles the hidden
model/action browser panel in full view, and typing a completable token in full
view opens a completion popup anchored above the input (`Tab`/`Shift+Tab` or
`Up`/`Down` selects, `Enter` accepts without submitting, `Esc` dismisses; compact
`Tab` completion stays inline). Colon commands replace dot-commands and
activator keys: `:help`, `:mode <teal|tl|lua|fennel|fnl>` (the only way to switch
mode interactively), `:env`, `:reset`, and `:quit` (`:q`). The footer keyhints
show the available keys (`Tab` completion, `Ctrl+D` quit, completion-popup keys
while it is open, and panel keys when open).

Generated apps wire the provider explicitly: `app/provider/repl.go` returns
`repl/provider.Repl()`, `app/boot.go` registers `provider.Repl()` last so Boot
sees every Lua module, catalog, and hook, and `app/command/root.go` mounts
`replprovider.Command(app)` (`hex/lua/provider` still provides
`luaprovider.RunCommand(app)` for scripted runs). `hex/repl/provider` binds the
service and command/HUD/hook/keymap/browser registries during `Register`, resolves
the shared Lua environment, optional config/model catalog, and hook scripts
during `Boot`, and cleans up in `Shutdown` without closing the shared Lua
environment.

`hex/repl/lua` owns the Lua/Teal/Fennel evaluator adapter, the UI-only
`require("repl")` module (`keymap`, `command`, `hud`, `on`), and embedded
`app/repl/*.{lua,tl,fnl}` script loading (no generator or scaffold creates those
scripts; embed them yourself and pass the FS via `provider.WithHooks`). Hook
scripts run in the trusted shared application Lua environment, may call app
modules, and are registration-only with fast synchronous callbacks; async hooks
are future work. `hex/tui` stays generic (inline markup, slot-based XML layout
DSL with fixed `console`/`hud`/`keyhints`/`panel` components, spinner/progress,
renderer); `hex/tui/console` is the Cobra structured-output and prompt API, not
the Bubble Tea REPL. `hex/lua/repl` remains the evaluation/session adapter
(`Console`, `Eval`, completion, history, scripted loop).

# COMMAND PLUGINS

`hex` mounts repo-local commands from `.hex/command/` (relative to the
current working directory) onto its own command tree at startup. A missing
`.hex/command/` is a silent no-op — existing repos are unaffected.

A plugin is a directory containing a manifest and an entrypoint:

```
.hex/command/hello/
├── config.toml
└── run.lua
```

`config.toml`:

```toml
use   = "hello"
short = "Say hello to someone"

[flags]
name = { type = "string", usage = "who to greet", value = "world", short = "n" }
loud = { type = "bool", usage = "shout the greeting", value = false }
```

`run.lua`:

```lua
local name = cmd.flags().get_string("name")
local greeting = "Hello, " .. name .. "!"
if cmd.flags().get_boolean("loud") then
  greeting = string.upper(greeting)
end
print(greeting)
```

## Manifest

`use` *(required)*
:   the command name.

`aliases`
:   alternate names for the command.

`short`, `long`
:   help text.

`commands`
:   names of child directories to mount as subcommands. A directory with
    `commands` but no `run.*` is a parent-only command (like `hex make:`).

`[flags]`
:   a table of flag definitions, keyed by flag name. Each entry sets `type`
    (`string`/`str`, `bool`/`boolean`, or `number`, optionally suffixed
    `[]` for the slice variant), `usage`, `value` (the default), and
    optionally `short` (a one-letter alias).

## Entrypoints

`run.{lua,tl,fnl}`
:   runs when the command executes (`cmd.RunE`). Exactly one of the three
    extensions may be present — Teal and Fennel both compile through hex's
    embedded runtime, same as **hex run**.

`args.{lua,tl,fnl}`
:   optional positional-argument validation (`cmd.Args`), same rule.

Subcommands nest by directory: list a child directory's name in the
parent's `commands`, and give the child its own `config.toml` and
entrypoint.

## Plugin Lua API

Every invocation gets a fresh Lua environment (state does not leak between
runs), with the following available in addition to any `require`-able
module the entrypoint pulls in on its own:

`argv`, `argc`
:   the command's positional arguments, as a 1-indexed table and its count.

`cmd.name`, `cmd.path`
:   the command's name and full invocation path.

`cmd.flags()`
:   returns a table of flag accessors: `get_string`/`get_string_arr`,
    `get_boolean`/`get_boolean_arr`, `get_number`/`get_number_arr`,
    `changed(name)`, `has_flags()` — reading the flags declared in
    `config.toml`.

`dump(value)`
:   pretty-prints a Lua value (tables recursively) to stdout, headed by
    the calling script's source location. Debugging only.

`explode(s, sep)`
:   splits `s` on `sep` into a table.

`sleep(ms)`
:   blocks for `ms` milliseconds.

`require("disk")`
:   the file-writing primitive plugin scripts use to generate files:
    `disk.write(path, content)`, `disk.append(path, content)`,
    `disk.erase(path)`, `disk.exists(path)`, `disk.mkdir(path)`,
    `disk.touch(path)`. Each returns `(result, err)`, with `err` `nil` on
    success (matching hex's Lua error convention — see **hex**(3)).

    This is the plugin environment's own primitive, not the application-level
    `disk` module documented in **hex**(3) that reads and writes the app's
    default Disk. Plugin commands run in a fresh environment, so the two do
    not collide at runtime.

`require("log")`
:   the same `log` module documented in **hex**(3).

Plugin scripts run with the full Lua standard library available (same
posture as **hex run**). Treat a plugin the same as any other code checked
into the repo it lives in — this is not a sandbox for untrusted code.

# PROVIDER LIFECYCLE

A service provider is a struct (usually embedding `provider.Base`) with up to
three phases, run in registration order (Shutdown in reverse):

**Register**
:   Bind singletons into the container. Cheap: no I/O, no goroutines. Do not
    call `container.Make` here — a dependency may not be bound yet, and
    singleton errors are cached. Defer resolution into the factory closure.

**Boot**
:   Open resources, run migrations, register routes, start goroutines. All
    expensive work goes here.

**Shutdown**
:   Reverse-order cleanup. Implement only if the provider owns a resource.

Dependencies are resolved from the container by string name — for example
`container.Make[*sql.DB](app, "db")` or `container.Make[*web.Server](app,
"http")`.

# CONVENTIONS

- **No import aliases** unless disambiguating two hex packages; generated code
  never uses them.
- **Test fixtures** live as real files under `testdata/`, embedded via
  `//go:embed` — never inline literals.
- **Vocabulary is fixed.** Use the framework's terms (App, Container, Binding,
  Provider, Registry, Bootstrap, Disk, Cache, Job, Pool, Queue, Model, Action,
  Repository, Catalog, Dispatcher, Projection, …); do not invent synonyms.

# VERIFICATION

Drive the app end-to-end, not just the unit tests. A scaffolded project ships a
`justfile`:

```
just check      # fmt-check + lint + vet + race tests — the pre-commit gate
go run . serve  # boot the app (with the web component)
go test ./...   # includes webtest end-to-end route tests
```

Route tests use the fluent `webtest` client to boot the real kernel in-process
and assert on HTTP responses and rendered DOM. See the `swapi` example app for
a complete, conventional reference, and `examples/widgets` for a model-first
consumer app with HTTP/OpenAPI and Lua/REPL projections.

# SEE ALSO

**hex**(1) for the CLI, **hex**(5) for config file formats, and
**hex**(3) for the embedded Lua API.
