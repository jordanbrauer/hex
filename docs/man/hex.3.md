---
title: hex
section: 3
header: hex manual
footer: hex
---

# NAME

hex - embedded Lua API for hex applications

# DESCRIPTION

hex embeds a Lua runtime (Lua, Teal, and Fennel) that applications built on the
framework expose through scripts and an interactive REPL. This page documents
the Lua modules the framework installs, each loadable with `require`.

The base **hex run** and **hex repl** commands run against the CLI's minimal
`hex/lua/provider` environment (the foundational `env`, `events`, and `log`
modules; `config` appears when a config store is present). The modules below are
installed by their respective providers and are available in a scaffolded
application's own REPL (`<appname> repl`) and scripts, once the corresponding
provider is registered.
The interactive REPL provider also installs the UI-only `require("repl")`
hook module (`keymap`, `command`, `hud`, `on`; see `docs/wiki/content/reference/lua/repl-hooks.md`)
for app-owned `app/repl` scripts; it is not a framework binding module.

Function signatures are given verbatim in Teal notation: `function(arg: type):
return`. Every module follows the `(value, err)` convention: the second tuple
element is an error message that is `nil` on success and non-`nil` on failure.
Lua-visible identifiers — module, function, field, parameter and record names —
are `snake_case` in descriptor-backed modules (`config.string_slice`); the Go
names behind them stay idiomatic (ADR-0026).

# MODULES

## ai

Type stub for the `ai` Lua module installed by hex/ai/lua/provider.

`ai.ask`
:   `function(conversation_id: string, text: string, opts: {string:any}): (ai_response, string)`

`ai.tools`
:   `function(): ({string}, string)`

`ai.forget`
:   `function(conversation_id: string): (boolean, string)`

## bdd

Type stub for the `bdd` Lua step-authoring module installed by hex/bdd/lua; suite environments also install the global Given/When/Then/Step DSL.

`bdd.given`
:   `function(expr: string, fn: (function(...: any)), options: step_options): (boolean, string)`

`bdd.when`
:   `function(expr: string, fn: (function(...: any)), options: step_options): (boolean, string)`

`bdd["then"]`
:   `function(expr: string, fn: (function(...: any)), options: step_options): (boolean, string)`

`bdd.step`
:   `function(expr: string, fn: (function(...: any)), options: step_options): (boolean, string)`

## cache

Type stub for the `cache` Lua module installed by hex/cache/provider.

`cache.get`
:   `function(key: string): (string, string)`

`cache.set`
:   `function(key: string, value: string, ttl_seconds: number): (boolean, string)`

`cache.delete`
:   `function(key: string): (boolean, string)`

`cache.has`
:   `function(key: string): (boolean, string)`

`cache.clear`
:   `function(): (boolean, string)`

`cache.increment`
:   `function(key: string, delta: integer): (integer, string)`

## config

Type stub for the `config` Lua module installed by hex/lua/provider.

`config.string`
:   `function(key: string): (string, string)`

`config.int`
:   `function(key: string): (integer, string)`

`config.bool`
:   `function(key: string): (boolean, string)`

`config.float`
:   `function(key: string): (number, string)`

`config.duration`
:   `function(key: string): (number, string)`

`config.string_slice`
:   `function(key: string): ({string}, string)`

`config.set`
:   `function(key: string, value: any): (boolean, string)`

`config.has`
:   `function(key: string): (boolean, string)`

`config.namespaces`
:   `function(): ({string}, string)`

## db

Type stub for the `db` Lua module installed by hex/db/provider.

`db.query`
:   `function(sql: string, ...: any): ({{string:any}}, string)`

`db.query_one`
:   `function(sql: string, ...: any): ({string:any}, string)`

`db.exec`
:   `function(sql: string, ...: any): (exec_result, string)`

`db.transaction`
:   `function(callback: function(tx: db): any): (any, string)`

## disk

Type stub for the `disk` Lua module installed by hex/disk/provider.

`disk.get`
:   `function(path: string): (string, string)`

`disk.put`
:   `function(path: string, content: string): (boolean, string)`

`disk.delete`
:   `function(path: string): (boolean, string)`

`disk.exists`
:   `function(path: string): (boolean, string)`

`disk.list`
:   `function(prefix: string): ({string}, string)`

`disk.url`
:   `function(path: string): (string, string)`

`disk.size`
:   `function(path: string): (integer, string)`

`disk.mount`
:   `function(name: string): (disk_handle, string)`

## env

Type stub for the `env` Lua module installed by hex/lua/provider.

`env.name`
:   `string`

`env.current`
:   `function(): (string, string)`

`env.is_development`
:   `function(): (boolean, string)`

`env.is_test`
:   `function(): (boolean, string)`

`env.is_production`
:   `function(): (boolean, string)`

## events

Type stub for the `events` Lua module installed by hex/lua/provider.

`events.emit`
:   `function(name: string, payload: any): (boolean, string)`

## i18n

Type stub for the `i18n` Lua module installed by hex/i18n/provider.

`i18n.t`
:   `function(msgid: string, vars: {any}): (string, string)`

`i18n.tn`
:   `function(singular: string, plural: string, n: integer, vars: {any}): (string, string)`

`i18n.tc`
:   `function(msgid: string, ctx: string, vars: {any}): (string, string)`

`i18n.tnc`
:   `function(singular: string, plural: string, n: integer, ctx: string, vars: {any}): (string, string)`

`i18n.td`
:   `function(domain: string, msgid: string, vars: {any}): (string, string)`

`i18n.tdn`
:   `function(domain: string, singular: string, plural: string, n: integer, vars: {any}): (string, string)`

`i18n.use`
:   `function(lang: string): (boolean, string)`

`i18n.current`
:   `function(): (string, string)`

`i18n.fallback`
:   `function(): (string, string)`

`i18n.languages`
:   `function(): ({string}, string)`

`i18n.is_translated`
:   `function(msgid: string): (boolean, string)`

## log

Type stub for the `log` Lua module installed by hex/lua/provider.

`log.debug`
:   `function(msg: string, attrs: {string:any}): (boolean, string)`

`log.info`
:   `function(msg: string, attrs: {string:any}): (boolean, string)`

`log.warn`
:   `function(msg: string, attrs: {string:any}): (boolean, string)`

`log.error`
:   `function(msg: string, attrs: {string:any}): (boolean, string)`

## policy

Type stub for the `policy` Lua module installed by hex/policy/provider.

`policy.enforce`
:   `function(...: any): (boolean, string)`

`policy.roles_for_user`
:   `function(user: string, domain: string): ({string}, string)`

`policy.has_role`
:   `function(user: string, role: string, domain: string): (boolean, string)`

## queue

Type stub for the `queue` Lua module installed by hex/queue/provider.

`queue.publish`
:   `function(topic: string, body: string): (string, string)`

## search

Type stub for the `search` Lua module installed by hex/search/lua/provider.

`search.add`
:   `function(documents: {document}): (integer, string)`

`search.update`
:   `function(documents: {document}): (integer, string)`

`search.delete`
:   `function(ids: {string}): (boolean, string)`

`search.search`
:   `function(q: query): (results, string)`

## site

Type stub for the `site` Lua module installed by hex/site/lua/provider.

`site.block`
:   `function(name: string, fn: (function(ctx: any): string)): (boolean, string)`

`site.filter`
:   `function(name: string, fn: (function(value: any, context: any): any), priority: integer): (boolean, string)`

`site.action`
:   `function(name: string, fn: (function(context: any)), priority: integer): (boolean, string)`

## webtest

Type stub for the `webtest` Lua page-object module installed by hex/webtest/lua.

`webtest.page`
:   `function(path: string, root: string): (page, string)`

`webtest.visit`
:   `function(path: string): (boolean, string)`

`webtest.current_path`
:   `function(): (string, string)`

`webtest.status`
:   `function(): (integer, string)`

`webtest.body`
:   `function(): (string, string)`

`webtest.find`
:   `function(selector: string): (element, string)`

`webtest.see`
:   `function(text: string): (boolean, string)`

`webtest.not_see`
:   `function(text: string): (boolean, string)`

`webtest.header`
:   `function(name: string, value: string): (boolean, string)`

`webtest.capabilities`
:   `function(): ({string:boolean}, string)`

# TYPES

## ai_usage

A table used by the `ai` module.

`input_tokens`
:   `integer`

`output_tokens`
:   `integer`

`total_tokens`
:   `integer`

## ai_response

A table used by the `ai` module.

`text`
:   `string`

`usage`
:   `ai_usage`

`steps`
:   `integer`

## step_options

A table used by the `bdd` module.

`docstring`
:   `boolean`

`table`
:   `boolean`

## exec_result

A table used by the `db` module.

`rows_affected`
:   `integer`

`last_insert_id`
:   `integer`

## disk_handle

A table used by the `disk` module.

`get`
:   `function(path: string): (string, string)`

`put`
:   `function(path: string, content: string): (boolean, string)`

`delete`
:   `function(path: string): (boolean, string)`

`exists`
:   `function(path: string): (boolean, string)`

`list`
:   `function(prefix: string): ({string}, string)`

`url`
:   `function(path: string): (string, string)`

`size`
:   `function(path: string): (integer, string)`

## document

A table used by the `search` module.

`id`
:   `string`

`fields`
:   `{string:string}`

## query

A table used by the `search` module.

`text`
:   `string`

`mode`
:   `string`

`limit`
:   `integer`

`offset`
:   `integer`

`fields`
:   `{string}`

`raw`
:   `string`

## hit

A table used by the `search` module.

`id`
:   `string`

`score`
:   `number`

`snippet`
:   `string`

## results

A table used by the `search` module.

`total`
:   `integer`

`hits`
:   `{hit}`

## block_context

A table used by the `site` module.

`name`
:   `string`

`args`
:   `string`

`body`
:   `string`

## toc_item

A table used by the `site` module.

`level`
:   `integer`

`id`
:   `string`

`text`
:   `string`

## infobox_field

A table used by the `site` module.

`key`
:   `string`

`value`
:   `any`

## frontmatter

A table used by the `site` module.

`title`
:   `string`

`summary`
:   `string`

`aliases`
:   `{string}`

`redirect_from`
:   `{string}`

`tags`
:   `{string}`

`owner`
:   `string`

`verified_until`
:   `string`

`infobox`
:   `{infobox_field}`

`extra`
:   `{string:any}`

## page_section

A table used by the `site` module.

`name`
:   `string`

`prefix`
:   `string`

`title`
:   `string`

## page_meta

A table used by the `site` module.

`tags`
:   `{string}`

`aliases`
:   `{string}`

`redirect_from`
:   `{string}`

`owner`
:   `string`

`verified_until`
:   `string`

`infobox`
:   `{infobox_field}`

`extra`
:   `{string:any}`

## page_flags

A table used by the `site` module.

`draft`
:   `boolean`

## document

A table used by the `site` module.

`id`
:   `string`

`fields`
:   `{string:string}`

## entry_summary

A table used by the `site` module.

`slug`
:   `string`

`title`
:   `string`

`summary`
:   `string`

## site_info

A table used by the `site` module.

`title`
:   `string`

`description`
:   `string`

`github_url`
:   `string`

## page

A table used by the `site` module.

`slug`
:   `string`

`title`
:   `string`

`summary`
:   `string`

`source_path`
:   `string`

`section`
:   `page_section`

`meta`
:   `page_meta`

`flags`
:   `page_flags`

`html`
:   `string | nil`

`plaintext`
:   `string | nil`

`toc`
:   `{toc_item} | nil`

## site_context

A table used by the `site` module.

`info`
:   `site_info`

`entries`
:   `{entry_summary}`

## page

A table used by the `webtest` module.

`path`
:   `function(self: page): (string, string)`

`root`
:   `function(self: page): (string, string)`

`visit`
:   `function(self: page): (page, string)`

`component`
:   `function(self: page, root: string): (page, string)`

`find`
:   `function(self: page, selector: string): (element, string)`

`fill`
:   `function(self: page, field: string, value: string): (page, string)`

`submit`
:   `function(self: page): (page, string)`

`submit_form`
:   `function(self: page, selector: string): (page, string)`

`see`
:   `function(self: page, text: string): (page, string)`

`not_see`
:   `function(self: page, text: string): (page, string)`

`current_path`
:   `function(self: page): (string, string)`

`status`
:   `function(self: page): (integer, string)`

`body`
:   `function(self: page): (string, string)`

`header`
:   `function(self: page, name: string, value: string): (page, string)`

`wait_for`
:   `function(self: page, selector: string): (page, string)`

`click`
:   `function(self: page, selector: string): (page, string)`

`evaluate`
:   `function(self: page, script: string): (any, string)`

`handle_dialog`
:   `function(self: page, accept: boolean): (page, string)`

`screenshot`
:   `function(self: page): (string, string)`

`html`
:   `function(self: page): (string, string)`

`dump`
:   `function(self: page): (string, string)`

## element

A table used by the `webtest` module.

`exists`
:   `function(self: element): (element, string)`

`does_not_exist`
:   `function(self: element): (element, string)`

`count`
:   `function(self: element, n: integer): (element, string)`

`has_text`
:   `function(self: element, substring: string): (element, string)`

`has_exact_text`
:   `function(self: element, want: string): (element, string)`

`has_class`
:   `function(self: element, class: string): (element, string)`

`has_attribute`
:   `function(self: element, name: string): (element, string)`

`has_attribute_value`
:   `function(self: element, name: string, want: string): (element, string)`

`attr`
:   `function(self: element, name: string): (string, string)`

`text`
:   `function(self: element): (string, string)`

`find`
:   `function(self: element, selector: string): (element, string)`

`first`
:   `function(self: element): (element, string)`

`nth`
:   `function(self: element, n: integer): (element, string)`

`wait_for`
:   `function(self: element): (element, string)`

`click`
:   `function(self: element): (element, string)`

`fill`
:   `function(self: element, value: string): (element, string)`

`html`
:   `function(self: element): (string, string)`

# ENVIRONMENT

*hex reads no environment variables of its own.* Application configuration is supplied through config files and, in scaffolded apps, a declarative env map — see **hex**(5).

# SEE ALSO

**hex**(1), **hex**(5), **hex**(7)
