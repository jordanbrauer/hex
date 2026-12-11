Register site blocks, filters and actions from Lua scripts.

The module wraps `site/hooks`, the site build pipeline's filter and action
registry (decision-14), plus the `:::name` block (shortcode) registry. The Lua
table, the Teal stub and the `hex(3)` section all derive from this package's
`New` call (ADR-0026).

`site.block` keeps the shortcode semantics: the handler's returned HTML replaces
the `:::name` block verbatim inside the page's markdown, and it needs no hook
registry. `site.filter` and `site.action` register into the shared `site.hooks`
registry, so Lua and Go hooks run in one priority order — lowest first, ties
broken by registration order, default priority 10.

Registration happens while the app boots: `hex/site/lua/provider` installs the
module and loads every `*.lua` script from its `Source` FS during Register, and
`site/provider` freezes the registry at Boot. Register `site/provider` before
`hex/site/lua/provider` — that is the window in which scripts may add hooks.
The registry stays frozen for the process lifetime, so a reload rebuilds through
the hooks serving started with.

Filters are strict: the callback returns the replacement value, and an error or
a wrong type fails the build. Actions are tolerant: a Lua error is logged and
the remaining actions still run. Hooks run at build and reload time, never per
request — `hex gen docs --serve` builds once and again on watcher reloads.

Contexts are explicit documented tables (`page`, `site_context`), not reflected
Go structs. They are read-only by convention: a filter changes the corpus by
returning a replacement value, never by mutating its context. A filter that
changes structure must also adjust `page.toc` and `page.plaintext` when it owns
them — HTML, the outline and plaintext are independent artifacts.

The generated stub declares the `page` and `site_context` records (and their
parts), so `hex(3)` documents the tables and Teal validates them. Teal cannot
name a module's auxiliary records from the requiring script, and it does not
contextually type anonymous callbacks, so a Teal caller annotates its callback
the way the stub types the parameter — `function(value: any, context: any):
any` for a filter, `function(context: any)` for an action, `function(ctx:
any): string` for a block — and reads context fields by their documented shape.
The record fixtures in `site/lua/testdata` are spliced into the generated stub
for type-checking, and the Lua fixture tests assert every field of both context
tables.

A `*lua.LState` is not safe for concurrent use. Site builds are single-goroutine
and serialized with reloads, so the bridge needs no lock of its own; a script
must not start goroutines that call back into the module.
