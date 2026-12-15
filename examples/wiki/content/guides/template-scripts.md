---
title: Template scripts
summary: Colocate Lua, Teal, and Fennel helpers with theme templates for function and data defaults scoped by directory.
aliases: [template script guide, lua templates, theme scripts]
tags: [guides, lua, templates]
owner: "@jorb"
verified_until: 2030-01-01
---

# Template scripts

A theme can carry server-side Lua, Teal, and Fennel scripts beside its
templates. This example does exactly that: the theme ships a root
`site_helpers.lua`, a Teal `labels.tl`, and a Fennel `notes.fnl` under
`theme/templates/`, and two partials consume them.

The two boxes below this page are live output from those files. The first is a
`.gotmpl` partial calling all three languages' helpers and reading script data
defaults on the render root. The second is a `.pug` partial compiled by the
theme's Pug preprocessor from the same root scope.

```text
examples/wiki/theme/templates/
├── site_helpers.lua        root scope: script_badge, pugGreeting, site_edition
├── labels.tl               root scope: teal_badge, docs_section
├── notes.fnl               root scope: fennel_label, docs_edition
└── partials/
    ├── script-demo.gotmpl
    └── pug-demo.pug
```

## How the exports work

Any `.lua`, `.tl`, or `.fnl` file is discovered — there is no special filename
and no export table. Top-level global functions become template funcs;
top-level values become root map data defaults; `local` functions and values
stay private to the script. Scripts in the same directory share one
environment, parent scopes are inherited, child scopes shadow parent names,
siblings stay isolated, and duplicate globals in one directory fail the build
naming both scripts.

The root Lua script exports a helper with `SafeHTML` for trusted markup, a
helper for the Pug partial, and a data default:

```lua
local function trim(value)
  return (value:gsub("^%s+", ""):gsub("%s+$", ""))
end

function script_badge(label)
  return SafeHTML('<span class="...">' .. trim(label) .. "</span>")
end

function pugGreeting(name)
  return "pug:" .. trim(name)
end

site_edition = "template scripts demo"
```

The Teal script must declare `SafeHTML`'s type before calling it:

```teal
global SafeHTML: function(text: string): any

function teal_badge(label: string): any
  return SafeHTML('<span class="...">' .. label .. "</span>")
end

global docs_section: string = "Template scripts"
```

The Fennel script exports a function and a value with top-level globals:

```fennel
(global fennel_label (fn [value] (.. "fennel:" value)))
(global docs_edition "demo edition")
```

## Use the scripts from templates

A Go template partial calls the funcs and reads the script data defaults from
the root map:

```gotmpl
{{ define "partials/script-demo" }}
<aside data-script-demo="gotmpl">
  <p>{{ script_badge .site_edition }} · {{ teal_badge .docs_section }} · {{ fennel_label .docs_edition }}</p>
</aside>
{{ end }}
```

A Pug partial uses the same scope; Pug compiles to `html/template` and sees
script funcs and data like any other template:

```pug
aside(data-script-demo="pug")
  p= pugGreeting("world")
  p= site_edition
```

`local` definitions such as `trim` never reach a template. A handler or theme
map key with the same name as a script default wins in the root map, and a
typed struct root gets script funcs but not bare script values.

## Migrate a `data.lua`-style file

If an older theme kept one `data.lua` returning a table of values, replace the
return table with top-level globals in any `.lua`/`.tl`/`.fnl` file. There is no
special filename and returned values are ignored; `local` stays private, and two
files in one directory cannot define the same global. The theme's template
filesystem is embedded or read as a whole, so scripts at any depth load before
templates parse for both `hex gen docs` and its preview.

See [[Theming]] for tokens and overlays, [[Getting Started]] for the site
engine features, and the framework's `reference/view/lua` page for the full
template-script reference.
