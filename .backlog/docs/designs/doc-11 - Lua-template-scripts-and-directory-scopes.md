---
id: doc-11
title: Lua template scripts and directory scopes
type: specification
created_date: '2026-12-15T17:11:00Z'
updated_date: '2026-12-15T18:00:00Z'
---
# Lua template scripts and directory scopes

**Status:** implemented (TASK-171–175, milestone m-12 complete); `view/lua` ships and ADR-0028/0029 record the design. This document is the historical design record.

**Date:** 2026-12-12

**Scope:** server-side Lua/Teal/Fennel template scripts, their exports and data,
template scopes, embedding, and the boundary between server-side view logic and
client-side components (HTMX, Alpine, etc.).

This design follows Algernon's template model: the template context is a map
containing script functions and values, not a typed Go view model that has to be
merged with script data.

---

## 1. Principles

- Scripts are server-side view logic, like templates; they belong in the
  template filesystem and template embed. Markdown content pages handled by
  the view Page pipeline are not Lua script scopes; directory scopes apply to
  the view/theme template filesystem.
- There is no component registry and no `component()` helper. Directory scopes
  plus ordinary templates/includes/mixins are the primitives; server-side
  "components" are a convention users build from them.
- Client components stay client-side: Lua and template helpers never execute
  HTMX/Alpine code.
- Script files are arbitrary `.lua`, `.tl`, or `.fnl` files. `data.lua` is only
  a convention, not a special filename.
- No export table: top-level globals are the export surface; `local` is private.
- One scoped template context is a map; functions live in `template.FuncMap` and
  values are root map entries.
- Existing `view.Render(any)` stays compatible; a typed Go struct can still be
  rendered, but script **values** are merged only into map contexts. Script
  **functions** work with any data shape.

---

## 2. Script discovery and execution

A script is any `.lua`, `.tl`, or `.fnl` file under the view/theme filesystem:

```text
web/views/
├── helpers.lua
├── pages/
│   ├── page_helpers.lua
│   └── home.pug
└── components/
    └── button/
        ├── component.pug
        └── component.lua
```

- `.lua` executes directly.
- `.tl` compiles through `hex/lua/teal`.
- `.fnl` compiles through `hex/lua/fennel`.
- Scripts load once at engine build/reload, before templates are parsed.
- Scripts in the same directory share a scope environment and can call each
  other's globals. Parent-directory globals are visible to child scopes.
- A script executes in an environment with the standard safe libraries; OS/IO/
  database capabilities are not exposed automatically.
- The loader snapshots the environment before/after execution and collects the
  new top-level globals.
- Standard library tables and internal helpers are not exported.
- The environment is trusted app code (decision-6/decision-12 posture); caching
  compiled chunks and Lua state pooling are implementation performance work.

## 3. Export contract

No explicit export table is required.

- Top-level global function -> `template.FuncMap` entry.
- Top-level global non-function value -> template root data field.
- Top-level `local` function/value -> private to that script.
- Returned values/tables are not an export mechanism; globals are.
- Same-scope duplicate names are load-time errors naming both scripts.
- Child scopes may shadow parent names (normal lexical scoping).
- Sibling directories do not see each other's globals.
- Handler data overrides script default values on collision.

Example:

```lua
-- web/views/components/button/component.lua
local function size_class(size)
  return "btn-" .. size
end

function button_class(variant, size)
  return "btn btn-" .. variant .. " " .. size_class(size)
end

default_variant = "primary"
brand = "Acme"
```

`component.pug` and any template in the same or a descendant scope can call
`button_class(...)`. `size_class` is private. The root map gets `brand` and
`default_variant` as data defaults.

## 4. Template context: map-first

Algernon builds one global template context map containing script functions and
values. `html/template` separates functions (`FuncMap`) from root data, so hex
uses the same model in two layers:

- script functions -> `template.FuncMap`;
- script values -> root `map[string]any`, merged with handler map data.

```go
data := map[string]any{
    "Title": "Dashboard",
    "User":  map[string]any{"Name": "Ada"},
}
```

Pug:

```pug
h1= Title
p= greet(User.Name)
footer #{brand}
```

Go template:

```html
<h1>{{ .Title }}</h1>
<p>{{ greet .User.Name }}</p>
<footer>{{ .brand }}</footer>
```

Script `brand` merges into the root map; `greet` is a function; handler data
wins over script defaults.

### Typed struct data

`view.Render` still accepts a struct. Script **functions** work normally; script
**values** are not merged into a struct root and must be accessed through a map
context or a function. There is no reflection conversion, struct rewriting, or
method-preserving bridge. If a template wants bare script values, it uses a map
root.

The unified view/docs pipeline contract ([`ADR-0028`](../../../docs/adr/0028-unified-view-docs-pipeline.md),
TASK-176) settled the site renderer's integration: `site/render` passes an
explicitly constructed `map[string]any` root whose keys mirror the existing
view-model fields (no reflection; nested values remain typed). Existing theme
templates keep field access such as `.Entry.Title`, and script values can
merge into the root when m-12 lands.

## 5. Per-directory scopes

Scopes are lexical by template directory:

1. the template's own directory scripts;
2. parent directory scripts;
3. … up to the view root.

Rules:

- Root scripts apply everywhere.
- A directory's scripts apply to that directory and its descendants.
- Siblings are isolated.
- A child scope shadows a parent name with the same name.
- Same-scope duplicate definitions are load errors.
- Pug `include`/`extends` are compile-time inlining and therefore use the
  caller's template scope; included component-local scripts do not leak into the
  caller.
- `html/template` partials behave by the same rule: a template's scope is its
  directory's inherited scope.
- Templates are compiled with their scope's FuncMap/data defaults; this requires
  per-scope template sets in `view` rather than one global FuncMap.

## 6. Components are conventions, not an API

There is no `component()` function and no component registry. A "server-side
component" is simply a directory convention:

```text
web/views/components/button/
├── component.pug
└── component.lua
```

The template uses `include`/mixins and its local scripts; the directory scope
keeps its helpers/data local to that directory and descendants. Client-side
components remain HTMX/Alpine/etc. This keeps one way to write templates and
scripts.

## 7. Embedding and provider wiring

Scripts are part of the template embed because they are server-side view logic.

- Generated `web/views/views.go` must embed scripts at arbitrary depths (for
  example `//go:embed all:.` or an equivalent explicit set), not only
  `layouts`/`pages`.
- `site/theme` templates FS carries theme scripts; overlays resolve the merged
  FS before script loading.
- ADR-0028 unified engine/theme-bundle construction in `hex/view`; both
  `hex/view/provider` and `site/render` use that seam, so m-12 adds the scoped
  loader to one construction path rather than a parallel `view.New` setup.
- `hex/view/provider` and `site/render` construct the scoped loader before
  template parsing, with no hard-coded `docs/` layout in the pipeline.
- `hex make frontend` / `hex make docs` templates and docs examples must reflect
  the new embed shape.

## 8. Runtime bridge

`hex/view/lua` (working name) owns:

- script discovery and per-scope environments;
- Lua/Teal/Fennel compilation;
- Go↔Lua argument/return conversion through `hex/lua/conv`;
- `(value, err)` return convention and error propagation;
- `template.HTML`/`SafeHTML` for trusted output;
- script and function caching; Lua state pooling for concurrent renders;
- merging `jade.RuntimeFuncMap()` with script/app funcs when Jade is used.

The compiler does not change: Pug sees ordinary function calls; `.gotmpl`,
Markdown, and Pug all use the same FuncMap.

## 9. Out of scope

- Component registry/`component()` render boundary.
- Lua expressions/control flow in templates (L2/L3).
- Lua-backed `while` loops and unbuffered `-` code.
- Sandboxing untrusted scripts.
- Replacing `html/template` as the default engine.

## 10. Milestone and task map (m-12)

Created as **m-12 — Lua template scripts**:

| Task | Scope | Depends on |
|---|---|---|
| TASK-171 | `view`: directory-scoped template sets; inheritance, shadowing, duplicate errors, Render/Partial dispatch (Go-only) | — |
| TASK-172 | `view/lua`: arbitrary `.lua`/`.tl`/`.fnl` discovery, shared scope environments, globals -> funcs/map data, `local` privacy | TASK-171 |
| TASK-173 | `view/lua`: function bridge, conversion, `(value, err)`, SafeHTML, caching and concurrency | TASK-172 |
| TASK-174 | `view/site`: wire scripts into providers, theme overlays, preview/gen docs and template embeds/scaffolds | TASK-171, TASK-172, TASK-173 |
| TASK-175 | Docs: reference, guide, examples and scope/embedding documentation | TASK-174 |

Jade integration is captured by TASK-61's adoption AC: scoped script funcs
merge alongside `jade.RuntimeFuncMap()` and Pug calls are covered by integration
tests.

A component registry is tabled and not part of this plan. The unified view/docs
pipeline is **m-13** ([`ADR-0028`](../../../docs/adr/0028-unified-view-docs-pipeline.md),
[`doc-10`](doc-10%20-%20Frontend-and-docs-artifact-pipeline.md)) and lands before
m-12 implementation. m-13 owns the Page model, Markdown/frontmatter/bundle
pipeline, the `.md` template-expression opt-in (literal `{{` stays literal by
default), map-root render data, hook/block stages, and export/preview parity.
m-12 remains only the directory-scoped Lua template-script workstream
(TASK-171…175) and wires into the view bundle seam; it adds no content-page
scopes, no path-specific exceptions, and no hard-coded `docs/` layout.
