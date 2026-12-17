---
title: Lua template scripts
summary: "Server-side Lua, Teal, and Fennel scripts in the view/theme template filesystem: arbitrary files, globals and local privacy, directory scopes, map-first data, embedding, the function bridge, SafeHTML, error identity, and provider wiring."
aliases: [hex/view/lua, view/lua, template scripts reference, lua template scripts, teal template scripts, fennel template scripts, lua templates, template script]
tags: [reference, templates, lua]
verified_until: 2027-06-08
infobox:
  package: "`hex/view/lua`"
  provider: "`hex/view/provider`, `hex/site/render`"
  related: "[[Views]], [[Site rendering and themes]], [[Lua runtime]], [[Site hooks]]"
---

# Lua template scripts

`hex/view/lua` is the optional server-side script loader for [[Views]]. It
discovers arbitrary `.lua`, `.tl`, and `.fnl` files in the view or theme
template filesystem, executes each directory's scripts in a shared scope
environment, and feeds their top-level globals into a `view.ScopeTree`:
functions become template funcs and non-function values become map-root data
defaults.

Scripts are server-side view logic, like templates. They live beside the
templates that use them, load once when the engine is built (or reloaded),
before any template is parsed, and never run in the browser. The feature adds
no component registry and no `component()` helper; see
[Components are conventions](#components-are-conventions).

## When to use it

- To format or derive view values without writing a Go `template.FuncMap`:
  badges, date labels, class names, URL-safe labels, or small read-only
  calculations.
- To give a component-style directory its own local helpers and data defaults
  while keeping siblings isolated.
- To share helpers from a root script while overriding or specialising them in
  one subdirectory.

Do not use template scripts for business logic, database or filesystem access,
request-side effects, or client behaviour. The script environment exposes the
safe Lua standard libraries, not the framework's Go bindings: there is no
`require`, `os`, `io`, or `database` module in a template script. HTMX, Alpine,
and other browser code remain ordinary client assets; a template script never
executes in the browser.

## Discovery and loading

Any `.lua`, `.tl`, or `.fnl` file anywhere under the view/theme template root
is a script. There is no special filename, no manifest, and no export table:

- `.lua` executes directly through gopher-lua.
- `.tl` compiles through `hex/lua/teal`; syntax and type errors fail loading.
- `.fnl` compiles through `hex/lua/fennel`.

The loader compiles and caches every script once before templates parse. Each
directory's scripts execute in one shared scope environment, in a parent-first
order, so scripts in the same directory can call each other's globals and a
child directory inherits its parent's bindings. Scripts are trusted
application code, not a sandbox; even so, the template-script environment
removes OS, IO, module-loading, and compiler-internal globals (`os`, `io`,
`debug`, `channel`, `package`, `dofile`, `loadfile`, `require`, `module`,
`tl`, `fennel`, `compat52`, `bit`, `bit32`, and compiler internals) before
scripts run. Standard library tables and internal helpers are not treated as
exports.

A compile error, runtime error, or duplicate global names the script path.
Duplicate globals in one directory are load-time errors naming both scripts:

```text
view/lua: duplicate global "brand" in "pages": "pages/a.lua" and "pages/b.lua"
```

`Loader.Close` releases every pooled Lua environment. Call it when the engine
is no longer used; the providers and renderers do this for you.

## Exports: globals are the API, `local` is private

A script's export surface is its top-level globals:

| Top-level declaration | Becomes |
|---|---|
| Global function | `template.FuncMap` entry, callable as `{{ name ... }}` or `= name(...)` in Pug. |
| Global non-function value | Root `map[string]any` data default, read as `{{ .name }}` or `name` in Pug. |
| `local` function or value | Private to that script; never reaches templates. |

Returned values and returned tables are **not** an export mechanism. A script
runs as a chunk; the loader collects the globals it writes. The same lexical
name space is shared between functions and data in one directory, so a
function and a value with the same name collide, as do two scripts defining
the same global.

```lua
-- web/views/helpers.lua
local function clean(value)
  return value:match("^%s*(.-)%s*$")
end

local secret = "never exported"

function greet(name)
  return "Hello, " .. clean(name) .. "!"
end

brand = "Acme"
```

`clean` and `secret` stay private. `greet` is a template func and `brand` is a
root map data default. In a Go template:

```gotmpl
<p>{{ greet .Name }} from {{ .brand }}</p>
```

In Pug:

```pug
p= greet("Ada")
p= brand
```

## Directory scopes

Scopes are lexical by template directory. A template's scope is:

1. the scripts in its own directory;
2. then parent directory scopes;
3. up to the view root.

The rules are:

- Root scripts apply everywhere.
- A directory's scripts apply to that directory and all descendants.
- Sibling directories are isolated; they never see each other's globals.
- A child scope shadows a parent name of the same name.
- A duplicate name in the same directory is a load error naming both scripts.
- A parent function keeps its defining scope when a child shadows a parent
  data name, so a root helper still reads the root's defaults.
- `html/template` partials dispatch through the scope of the template that
  defines them, or the template path's scope.
- Pug `include` and `extends` are compile-time inlining: the included or
  extended source becomes part of the caller's template and uses the caller's
  scope. A component directory's local script does not leak into a parent
  template that includes it; render the component template directly to use its
  own scope.

For a tree like this:

```text
web/views/
├── helpers.lua            root scope: greet, brand = "Acme"
├── pages/
│   ├── page_helpers.lua   pages scope: page_label, brand = "Guides"
│   └── home.gotmpl
└── admin/
    └── admin.lua          admin scope: admin_only (sibling of pages)
```

`pages/home.gotmpl` sees `greet`, `page_label`, `brand` (`"Guides"`), and root
values; it does not see `admin_only`. `admin/page.gotmpl` sees `greet` and
`admin_only`; it does not see `page_label`. `greet` still resolves names in
the root scope where it was defined.

`view.ScopeTree` is the Go seam behind this; see [[Views]] for the
`ScopeTree.Add`, `Bundle.Scopes`, and `WithScopes` API. The optional
`view/lua` loader fills that tree from scripts; `view` itself performs no
script discovery or execution.

## Template context: map-first data

The template context is a map containing both template funcs and data values,
the way `html/template` separates them:

- Script functions live in `template.FuncMap` and work with any root shape.
- Script non-function values live in the root `map[string]any` and merge with
  handler map data.

```go
data := map[string]any{
	"Title": "Dashboard",
	"User":  map[string]any{"Name": "Ada"},
}
```

A Go template reads handler data and script defaults from the same root:

```gotmpl
<h1>{{ .Title }}</h1>
<p>{{ greet .User.Name }}</p>
<footer>{{ .brand }}</footer>
```

Handler data wins on a name collision with a script default; the caller's map
is not mutated. Script data also works for values created by `SafeHTML`, so a
trusted default fragment merges into the root without extra wrapping (see
[SafeHTML and escaping](#safehtml-and-escaping)).

### Typed struct data

`view.Render` and `view.Partial` still accept any value, including a typed Go
struct. Script **functions** work normally with a struct root. Script
**values** are not merged into a struct root and must be read through a map
context or a function that returns them. There is no reflection conversion,
struct rewriting, or method-preserving bridge. If a template needs bare script
values, pass a `map[string]any` root; if it only needs helpers, a struct root
is fine.

The docs profile already renders every theme page with an explicitly
constructed `map[string]any` root whose keys mirror the exported view-model
fields (`Title`, `Site`, `Tokens`, `NavSections`, `Entry`, and so on), so theme
script values merge at the root without reflection. Nested values stay typed,
so field access such as `.Entry.Title` is unchanged.

## Function bridge, conversion, and `(value, err)`

Exported Lua functions are wrapped as Go template funcs. Arguments convert
from Go to Lua with `hex/lua/conv`; results convert back the same way. Tables
return as `[]any` when they are arrays and `map[string]any` otherwise; nested
tables convert recursively. Unsupported values, cyclic tables, and conversion
failures surface as template execution errors.

A function's return count is interpreted at the template boundary:

| Lua returns | Template sees |
|---|---|
| 0 values | `nil` |
| 1 value | That value. |
| 2 values | `(value, err)`: a second value of `nil` means success; any non-nil second value is propagated as an error from template execution. |
| 3+ values | A `[]any` of the values. |

The two-value convention is how a helper reports a failure without throwing a
Lua error:

```lua
function tag_link(label)
  if label == "" then
    return nil, "label is required"
  end

  return '<a href="/tags/' .. label .. '">' .. label .. '</a>', nil
end
```

Every runtime error, conversion error, and returned error is wrapped with the
defining script path and Lua function name, so a template failure identifies
where it came from:

```text
view/lua: pages/helpers.lua: tag_link: label is required
```

A Lua `error(...)` raises through the bridge the same way, naming the script
and function (for example
`view/lua: pages/helpers.lua: tag_link: ...`). The bridge runs under a protected
call plus a last-resort recover: raw Lua errors and Go binding panics map to
canonical internal errors with local tracebacks, while a structured Lua error
table in the second `(value, err)` slot keeps its code/kind/fields/attrs through
the conversion seam (`hexlua.ErrorFromLua`); a returned table has no Lua
traceback attached (raised/runtime/panic failures do).

## SafeHTML and escaping

`html/template` escapes every ordinary string. A script that intentionally
builds markup for a template must opt in explicitly with the runtime-provided
`SafeHTML` global:

```lua
function badge(label)
  return SafeHTML('<span class="badge">' .. label .. "</span>")
end
```

`SafeHTML(value)` stores a private Go userdata marker that the bridge restores
to `template.HTML` at the template/data boundary. That restoration works for a
direct return value and for nested values in returned tables or exported data
globals, so:

```lua
banner = SafeHTML("<u>welcome</u>")
plain = "<script>plain</script>"
```

makes `.banner` trusted HTML while `.plain` is escaped normally by
`html/template`. `SafeHTML` is an internal runtime global: it is never exported
as a template func or data field, and a script or template data value cannot
forge the marker from an ordinary string or table. Only explicit `SafeHTML`
calls produce trusted HTML.

> [!WARNING]
> `SafeHTML` is an escape hatch, not a sanitizer. Never pass untrusted user
> input into it. Keep ordinary strings out of `SafeHTML` and let
> `html/template` escape them.

### Teal scripts and SafeHTML

The Teal type checker does not know the runtime `SafeHTML` global. A `.tl`
script that calls it must declare the global type once, before the function
that uses it, or compilation fails:

```teal
global SafeHTML: function(text: string): any

local function frame(text: string): string
  return '<span class="badge">' .. text .. "</span>"
end

function badge(label: string): any
  return SafeHTML(frame(label))
end

global brand: string = "Acme"
```

## Teal and Fennel scripts

The file extension selects the language, matching [[Lua runtime]]:
`.lua` compiles with gopher-lua, `.tl` type-checks and transpiles through
`hex/lua/teal`, and `.fnl` compiles through `hex/lua/fennel`. Teal and Fennel
scripts run in the same scope environment as Lua scripts in their directory.

Teal exports use top-level globals; declare data with `global name: type = value`.
The `SafeHTML` declaration above is required only when a Teal script calls it.
Fennel exports use the global form; a bare `(fn ...)` is a local function and
does not become a template func:

```fennel
(global shout (fn [text] (string.upper text)))
(global brand "Acme")
```

Top-level globals from all three languages are collected the same way:
functions go to the FuncMap, non-function values to root map data.

## Pug/Jade and `RuntimeFuncMap`

Pug/Jade sources compile to ordinary `html/template` source through
`hex/view/jade`. Bind the compiler to the template filesystem with
`viewjade.New(fsys)` so `include` and `extends` resolve through the same embed,
directory, or merged theme overlay FS; `.pug` is canonical and `.jade` is an
alias. A `.pug` template uses the same scope FuncMap and map data as `.gotmpl`
and opted-in Markdown templates:

```pug
h1= greeting(Name)
p= brand
```

`hex/view/jade.RuntimeFuncMap()` returns the compiler helpers emitted source
relies on: `safeHTML` for explicit unescaped output, arithmetic and ternary
helpers, `list` for rest mixin parameters, `spreadAttrs` for `&attributes`
maps, and `xmlText`/`xmlAttr` for XML output mode. Use
`jade.MergeFuncs(layers...)` to combine the runtime helpers with app or theme
funcs; later layers win on a name collision, and the runtime map is never
mutated.

`hex/view/provider` seeds its bundle `Funcs` with `jade.RuntimeFuncMap()`, and
`hex/site/theme.ViewBundle` binds the preprocessors to the FS-aware compiler
over the theme's merged overlay filesystem and merges theme funcs with
`jade.MergeFuncs` before `site/render` adds its site funcs and the script scope
tree. The runtime and app/theme funcs form the root baseline and override a
same-named root-scope export; a child directory scope can shadow an inherited
name. Script funcs from the scope tree are then available to `.gotmpl`,
`.html`, `.pug`/`.jade`, and opted-in Markdown templates alike, so Pug
templates can call scoped script functions alongside the compiler runtime
helpers.

## Embedding and wiring

Scripts belong to the template embed because they are server-side view logic.
The generated `web/views/views.go` embeds the whole views tree at arbitrary
depth:

```go
package views

import "embed"

//go:embed all:*
var Files embed.FS
```

`all:*` keeps arbitrary subdirectories and script extensions in the binary;
the older `//go:embed layouts pages` form missed both component directories
and root-level scripts. A hand-written app should use the same shape.

`hex/view/provider` asks the `view/lua` loader for scripts under its template
`FS` (relative to `Dir`) before it builds the `view.Engine` through
`view.NewBundle`. It passes `scripts.Scopes()` as `Bundle.Scopes`, merges
`jade.RuntimeFuncMap()`, and closes the loader in `Shutdown`. Script errors
therefore fail provider registration before templates are parsed.

`hex/site/render` loads scripts from the theme's merged overlay template
filesystem before parsing templates and adds them to the same bundle seam.
A theme layer that overlays a template can also overlay or shadow a script; the
merged overlay is resolved before loading. `Renderer.Close` releases the
renderer's pooled Lua states and runs on reload and shutdown; `hex/site/provider`
rebuilds the renderer per snapshot and closes the retired one, so an app kernel
and a reloaded site both drop their script pools cleanly. `hex gen docs` and its
`--serve` preview both resolve the theme through the same docs profile, so theme
template scripts apply to exported and served output, and the preview watcher
rebuilds when theme template or script files change. Scripts are loaded from
the template filesystem on the server and are never copied into exported
`assets/` or sent to the browser.

Direct callers can use the loader themselves:

```go
import (
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
	"github.com/jordanbrauer/hex/view/lua"
)

scripts, err := lua.Load(views.FS)
if err != nil {
	return err
}
defer func() { _ = scripts.Close() }()

compiler := jade.New(views.FS)

engine, err := view.NewBundle(view.Bundle{
	Templates: views.FS,
	Preprocessors: map[string]view.Preprocessor{
		".pug":  compiler.Preprocess,
		".jade": compiler.Preprocess,
	},
	Funcs:  jade.RuntimeFuncMap(),
	Scopes: scripts.Scopes(),
})
```

`LoadDir(fsys, dir)` is the scan-root variant (`LoadDir` matches `view.Bundle.Dir`
and `view.WithDir`). The loader owns pooled Lua environments; close it after
rendering is finished, not while a render is in flight.

## Components are conventions

There is no component registry, no `component()` render boundary, and no
special component API. A server-side "component" is a directory convention:

```text
web/views/components/button/
├── component.lua
└── component.pug
```

The directory's script supplies local helpers and data defaults for that
directory and its descendants. Render `components/button/component` directly
from a handler (or from a template in that scope) to use them. A parent
template that Pug-`include`s the component's source uses the parent's scope, so
shared helpers belong at or above the caller; a parent can also provide
component values through its render data. Client-side components stay in
HTMX/Alpine or other browser assets; template scripts never execute there.

## Limitations

- **Teal and `SafeHTML`:** Teal scripts that call `SafeHTML` need the
  `global SafeHTML: function(text: string): any` declaration shown above; Lua
  and Fennel do not.
- **Mutable state is per pooled Lua state:** each directory scope pools Lua
  environments and borrows one per function call. Sequential calls often reuse
  the same idle state, but concurrent calls use separate states, and mutable
  globals are not shared across them. A newly created pool state replays the
  cached script chunks to rebuild the environment, so keep top-level script
  code side-effect free. Treat script state as per-call scratch, not as shared
  application state or a cross-request cache.
- **No component registry or `component()`:** directories, templates,
  includes/mixins, and directory scopes are the primitives.
- **Server-side only:** scripts format HTML during rendering; they never run
  in the browser.
- **Safe libraries only:** no `os`, `io`, `require`, or Go framework bindings.
  Scripts are trusted app code, not a sandbox for untrusted authors (decision-6).
- **Recover has limits:** panic recovery at the bridge cannot stop infinite
  loops, OOM, or fatal runtime errors; use execution budgets or process
  isolation. Concurrent renders borrow separate pooled states; async
  event/actor handlers must not call a pooled state directly.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Load` | `func Load(fsys fs.FS) (*Loader, error)` | Discover `.lua`/`.tl`/`.fnl` under `fsys`, load scopes, return a Loader. |
| `LoadDir` | `func LoadDir(fsys fs.FS, dir string) (*Loader, error)` | `Load` over a relative subdirectory of `fsys`; empty or `"."` is the root. |
| `Loader.Scopes` | `func (l *Loader) Scopes() *view.ScopeTree` | Scope tree for `view.Bundle.Scopes` or `view.WithScopes`. |
| `Loader.Close` | `func (l *Loader) Close() error` | Release pooled Lua environments; safe to call twice. |

## References

- GoDoc: [`hex/view/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/view/lua),
  [`hex/view`](https://pkg.go.dev/github.com/jordanbrauer/hex/view),
  [`hex/view/jade`](https://pkg.go.dev/github.com/jordanbrauer/hex/view/jade)
- ADR-0028 (`docs/adr/0028-unified-view-docs-pipeline.md`) — view owns the
  bundle seam and map-root page data.
- Tests: `view/lua/lua_test.go`, `view/scope_test.go`,
  `view/provider/provider_test.go`, `site/render/render_test.go`,
  `site/theme/theme_test.go`
- Related: [[Views]], [[Site rendering and themes]], [[Lua runtime]],
  [[Site hooks]], [[Template scripts]]
