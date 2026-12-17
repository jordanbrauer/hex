---
title: Template scripts
summary: "Colocate Lua, Teal, and Fennel helper scripts with templates: directory scopes, component-style folders, .gotmpl and Pug examples, and migrating from data.lua-style files."
aliases: [template scripts guide, lua template guide, teal template guide, fennel template guide, data.lua migration, template helpers]
tags: [guides, templates, lua]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Template scripts

Server-side template scripts let a view or theme directory carry its own
helpers and data defaults next to the templates that use them. You write
ordinary Lua, Teal, or Fennel files; top-level globals become template funcs
or map data, and `local` definitions stay private. This guide builds a small
helper set, a `.gotmpl` page, a Pug component-style directory, and shows how to
move an old `data.lua`-style file onto the current model.

Template scripts and Pug mixins are rendering helpers, not [[Model|Models]]
or model actions: a model owns domain data and operations, while a script or
mixin shapes view output in a scoped environment that cannot `require` the
app's Lua environment. The mechanics are in [[Lua template scripts]]; the
engine API is in [[Views]]. Model actions projected to Lua live in
[[Model Lua projection]].
The runnable [`examples/jade-lua`](https://github.com/jordanbrauer/hex/tree/main/examples/jade-lua)
app is a minimal hello-world fullstack demo: a Pug layout/page with a greeting
mixin, a root Lua data file, an Alpine counter/toggle, and an HTMX server-time
refresh. [`examples/pug`](https://github.com/jordanbrauer/hex/tree/main/examples/pug)
is the same shape without Lua template scripts, for comparison.

## Before you start

- A view template filesystem — either a scaffolded app's `web/views/` or a
  docs theme's `theme/templates/`. The script rules are identical for both.
- A Go app that uses `hex/view/provider`, or a docs site built with
  `hex gen docs`. Both load scripts before parsing templates; no extra Go code
  is needed.

## Lay out a directory with scripts

Create scripts beside the templates. Any `.lua`, `.tl`, or `.fnl` file is a
script; the filename is a convention, not an API. The directory tree is the
scope:

```text
web/views/                         # or theme/templates/
├── helpers.lua                    # root scope: available everywhere
├── footer.fnl                     # another root script; shares helpers.lua's env
├── pages/
│   ├── helpers.tl                 # pages scope: inherited only under pages/
│   ├── home.gotmpl
│   └── promo.pug                  # optional Pug page using the same scope
└── components/
    └── button/
        ├── component.lua          # component scope: local to this folder
        └── component.pug
```

Root scripts apply to every template. A directory's scripts apply to that
directory and its descendants, child scopes shadow parent names, and sibling
directories (here `pages/` and `components/button/`) never see each other.
Two scripts in the same directory share one environment and can call each
other's globals; a duplicate global in one directory fails loading and names
both scripts.

## Write the root helpers

Start with a root `.lua` script. Top-level functions become template funcs;
top-level values become root map data defaults. `local` definitions are private
to the script.

```lua
-- web/views/helpers.lua
local function trim(value)
  return (value:gsub("^%s+", ""):gsub("%s+$", ""))
end

function greeting(name)
  return "Hello, " .. trim(name) .. "!"
end

function badge(label)
  return SafeHTML('<span class="badge">' .. trim(label) .. "</span>")
end

function tag_link(label)
  if label == "" then
    return nil, "label is required"
  end

  return "/tags/" .. label, nil
end

brand = "Acme"
default_theme = "light"
```

`trim` stays private. `brand` and `default_theme` are defaults in the root map;
a handler overrides either by passing a map with the same key. `tag_link`
returns `(value, err)` — a non-nil second value becomes a template execution
error naming the script and function, while `nil` means success.

Add a `.tl` script in `pages/` that uses both a local helper and `SafeHTML`.
Teal needs a type declaration for `SafeHTML` because the runtime global is not
part of Teal's built-ins:

```teal
-- web/views/pages/helpers.tl
global SafeHTML: function(text: string): any

local function frame(text: string): string
  return "<strong>" .. text .. "</strong>"
end

function page_badge(label: string): any
  return SafeHTML(frame(label))
end

global page_label: string = "Guides"
```

Fennel scripts use top-level globals too. A bare `(fn ...)` is local; export a
function with `global`:

```fennel
;; web/views/footer.fnl
(global footer_greeting (fn [name] (.. "Hello, " name "!")))
(global footer_note "Built with hex")
```

All three languages export the same way: functions become template funcs and
non-function values become map data.

## Render with `.gotmpl` and Pug

Use the root helper, the pages-scope Teal helper, and script data from a Go
template page:

```gotmpl
{{ define "pages/home" }}
<main>
  <h1>{{ greeting .Name }}</h1>
  <p>{{ page_badge .Heading }} · {{ .brand }} · {{ .default_theme }} · {{ .page_label }}</p>
  <p>{{ footer_greeting .Name }} — {{ .footer_note }}</p>
</main>
{{ end }}
```

The handler supplies a **map** root so script values merge with handler data:

```go
func (c *Home) Index(ctx *echo.Context) error {
	return ctx.Render(http.StatusOK, "pages/home", map[string]any{
		"Name":    "Ada",
		"Heading": "Dashboard",
		"brand":   "Handler Brand",
	})
}
```

Handler data wins on collision: the page renders `Handler Brand`, not the
script's default `Acme`, and the caller's map is not mutated. If the handler
instead passes a typed struct, script funcs still work but bare script values
like `.brand` do not merge into the struct root — use a map or a function
returning the value.

Pug compiles to `html/template` source, so the same funcs and map values work
in a `.pug` template in the same scope:

```pug
//- web/views/pages/promo.pug
main
  h1= greeting(Name)
  p= page_badge(Heading)
  p= brand
```

Template names come from the file path with the extension stripped, so ship one
file per name: `home.gotmpl` and `home.pug` would collide, while `promo.pug` is
its own template. Register `.pug` (canonical) or `.jade` (alias) with an
FS-aware compiler (`viewjade.New(fsys).Preprocess`) so Pug `include` and
`extends` resolve through the same view or merged theme filesystem. The Go
template and the Pug template use this scope's FuncMap, and Pug runtime helpers
are merged through `jade.RuntimeFuncMap()`/`jade.MergeFuncs`; see
[[Lua template scripts]].

## Make a component-style directory

A server-side "component" is a directory convention: a template and the local
script that supports it. There is no registry and no `component()` helper.

```lua
-- web/views/components/button/component.lua
local function size_class(size)
  return "btn-" .. size
end

function button_class(variant, size)
  return "btn btn-" .. variant .. " " .. size_class(size)
end

default_variant = "primary"
```

```pug
//- web/views/components/button/component.pug
button(class=button_class(variant, size))= label
```

Render the component template directly so its directory scope applies:

```go
func (c *Cards) Button(ctx *echo.Context) error {
	return ctx.Render(http.StatusOK, "components/button/component", map[string]any{
		"label":   "Save",
		"variant": "primary",
		"size":    "md",
	})
}
```

Because Pug `include` and `extends` are compile-time inlining, including the
component's Pug source in a parent template uses the **parent's** scope, not
the component directory's scope. `button_class` does not leak into the parent.
Keep helpers shared by the parent at or above the parent, pass component values
in render data, or render the component template directly as above.

## Migrate from a `data.lua`-style file

Older templates sometimes kept one `data.lua` file returning a table of values
and treated that filename as special. The current contract has no special
filename and no export table:

- **Any `.lua`/`.tl`/`.fnl` file is a script.** `data.lua` still loads if you
  keep the name, but it has no special status; a descriptive name such as
  `helpers.lua` is clearer.
- **Returned tables are ignored.** Replace `return { ... }` with top-level
  globals. Functions become template funcs; values become map data defaults.
- **`local` stays private.** If a helper must be callable from a template or a
  sibling script, declare it as a global function; keep implementation details
  `local`.
- **One directory is one shared environment.** Splitting `data.lua` into
  `data.lua` plus `helpers.lua` means both run in the same scope and see each
  other's globals; duplicate global names in the same directory now fail with
  an error naming both files. Move a group into a subdirectory when it needs an
  isolated scope.
- **Data defaults are map-first.** Handler map data overrides script values.
  A typed struct root gets script functions but not bare script values; switch
  it to a `map[string]any` root or expose the value through a function.
- **Embed the whole views tree.** Replace an old `//go:embed layouts pages`
  directive with `//go:embed all:*` so scripts and arbitrarily nested
  component directories are in the binary.
- **Teal `SafeHTML` needs a declaration.** Add
  `global SafeHTML: function(text: string): any` in a `.tl` script that calls
  `SafeHTML`.

A before/after example:

```lua
-- before: web/views/data.lua
local labels = { title = "Dashboard" }

return {
  brand = "Acme",
  labels = labels,
  greet = function(name) return "Hello, " .. name end,
}
```

```lua
-- after: web/views/helpers.lua
local labels = { title = "Dashboard" }

function greet(name)
  return "Hello, " .. name
end

brand = "Acme"
labels = labels
```

## Know the limits

- **Teal `SafeHTML`:** declare `global SafeHTML: function(text: string): any`
  before calling it in a `.tl` script; Lua and Fennel need no declaration.
- **Mutable state is per pooled Lua state:** sequential calls often reuse one
  state, but concurrent calls borrow separate states (and a new state replays
  the cached script chunks), so do not use mutable script globals as shared
  application state or a cache.
- **No component registry or `component()`:** directory scopes plus ordinary
  templates, includes, and mixins are the primitives.
- **Server-side only:** template scripts render HTML on the server; they never
  execute in the browser.
- **Safe libraries only:** no `os`, `io`, `require`, or Go framework bindings.
- **Errors are bounded:** Lua errors and Go binding panics in template scripts
  become canonical template errors with local tracebacks; a structured Lua error
  table in the second `(value, err)` slot keeps its code/kind/metadata. Recover
  cannot stop infinite loops, OOM, or fatal runtime errors; scripts are trusted
  app code per decision-6 (not a sandbox), and async handlers must not call a
  pooled Lua state directly without serialization.

## Where to go next

- [[Lua template scripts]] — the full reference: scopes, embedding, bridge,
  `SafeHTML`, errors, and wiring.
- [[Views]] — the template engine, bundles, Markdown pages, and Jade/Pug.
- [[Site rendering and themes]] — theme templates and how `hex/site/render`
  loads their scripts.
- [[Lua runtime]] — Lua, Teal, Fennel, `conv`, and the `(value, err)` tuple.
