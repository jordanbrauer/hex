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
`hex/lua/provider` environment (the foundational `env`, `errors`, `events`, and
`log` modules; `config` appears when a config store is present). The modules
below are installed by their respective providers and are available in a
scaffolded application's own REPL (`<appname> repl`) and scripts, once the
corresponding provider is registered.
The interactive REPL provider also installs the UI-only `require("repl")`
hook module (`keymap`, `command`, `hud`, `on`; see `docs/wiki/content/reference/lua/repl-hooks.md`)
for app-owned `app/repl` scripts; it is not a framework binding module.

Function signatures are given verbatim in Teal notation: `function(arg: type):
return`. Every module follows the `(value, err)` convention: the second tuple
element is a structured Lua error table that is `nil` on success and carries
`code`, `kind`, `message`, `attrs`, `fields`, `details`, `retryable`, and
`visibility` on failure (use `tostring(err)` or `err.message`; see the `errors`
module below).
Lua-visible identifiers — module, function, field, parameter and record names —
are `snake_case` in descriptor-backed modules (`config.string_slice`); the Go
names behind them stay idiomatic (ADR-0026).

# MODULES

## ai

Type stub for the `ai` Lua module installed by hex/ai/lua/provider.

`ai.ask`
:   `function(conversation_id: string, text: string, opts: {string:any}): (ai_response, any)`

`ai.tools`
:   `function(): ({string}, any)`

`ai.forget`
:   `function(conversation_id: string): (boolean, any)`

## bdd

Type stub for the `bdd` Lua step-authoring module installed by hex/bdd/lua; suite environments also install the global Given/When/Then/Step DSL.

`bdd.given`
:   `function(expr: string, fn: (function(...: any)), options: step_options): (boolean, any)`

`bdd.when`
:   `function(expr: string, fn: (function(...: any)), options: step_options): (boolean, any)`

`bdd["then"]`
:   `function(expr: string, fn: (function(...: any)), options: step_options): (boolean, any)`

`bdd.step`
:   `function(expr: string, fn: (function(...: any)), options: step_options): (boolean, any)`

## cache

Type stub for the `cache` Lua module installed by hex/cache/provider.

`cache.get`
:   `function(key: string): (string, any)`

`cache.set`
:   `function(key: string, value: string, ttl_seconds: number): (boolean, any)`

`cache.delete`
:   `function(key: string): (boolean, any)`

`cache.has`
:   `function(key: string): (boolean, any)`

`cache.clear`
:   `function(): (boolean, any)`

`cache.increment`
:   `function(key: string, delta: integer): (integer, any)`

## config

Type stub for the `config` Lua module installed by hex/lua/provider.

`config.string`
:   `function(key: string): (string, any)`

`config.int`
:   `function(key: string): (integer, any)`

`config.bool`
:   `function(key: string): (boolean, any)`

`config.float`
:   `function(key: string): (number, any)`

`config.duration`
:   `function(key: string): (number, any)`

`config.string_slice`
:   `function(key: string): ({string}, any)`

`config.set`
:   `function(key: string, value: any): (boolean, any)`

`config.has`
:   `function(key: string): (boolean, any)`

`config.namespaces`
:   `function(): ({string}, any)`

## db

Type stub for the `db` Lua module installed by hex/db/provider.

`db.query`
:   `function(sql: string, ...: any): ({{string:any}}, any)`

`db.query_one`
:   `function(sql: string, ...: any): ({string:any}, any)`

`db.exec`
:   `function(sql: string, ...: any): (exec_result, any)`

`db.transaction`
:   `function(callback: function(tx: db): any): (any, any)`

## disk

Type stub for the `disk` Lua module installed by hex/disk/provider.

`disk.get`
:   `function(path: string): (string, any)`

`disk.put`
:   `function(path: string, content: string): (boolean, any)`

`disk.delete`
:   `function(path: string): (boolean, any)`

`disk.exists`
:   `function(path: string): (boolean, any)`

`disk.list`
:   `function(prefix: string): ({string}, any)`

`disk.url`
:   `function(path: string): (string, any)`

`disk.size`
:   `function(path: string): (integer, any)`

`disk.mount`
:   `function(name: string): (disk_handle, any)`

## env

Type stub for the `env` Lua module installed by hex/lua/provider.

`env.name`
:   `string`

`env.current`
:   `function(): (string, any)`

`env.is_development`
:   `function(): (boolean, any)`

`env.is_test`
:   `function(): (boolean, any)`

`env.is_production`
:   `function(): (boolean, any)`

## errors

Type stub for the `errors` Lua module installed by hex/lua/provider.

`errors.invalid`
:   `function(code: string, message: string, options: options): (error, error)`

`errors.unauthorized`
:   `function(code: string, message: string, options: options): (error, error)`

`errors.forbidden`
:   `function(code: string, message: string, options: options): (error, error)`

`errors.not_found`
:   `function(code: string, message: string, options: options): (error, error)`

`errors.conflict`
:   `function(code: string, message: string, options: options): (error, error)`

`errors.rate_limited`
:   `function(code: string, message: string, options: options): (error, error)`

`errors.timeout`
:   `function(code: string, message: string, options: options): (error, error)`

`errors.unavailable`
:   `function(code: string, message: string, options: options): (error, error)`

`errors.internal`
:   `function(code: string, message: string, options: options): (error, error)`

`errors.new`
:   `function(code: string, message: string, options: options): (error, error)`

`errors.is`
:   `function(err: error, target: any): (boolean, error)`

`errors.raise`
:   `function(err: error)`

## events

Type stub for the `events` Lua module installed by hex/lua/provider.

`events.emit`
:   `function(name: string, payload: any): (boolean, any)`

## i18n

Type stub for the `i18n` Lua module installed by hex/i18n/provider.

`i18n.t`
:   `function(msgid: string, vars: {any}): (string, any)`

`i18n.tn`
:   `function(singular: string, plural: string, n: integer, vars: {any}): (string, any)`

`i18n.tc`
:   `function(msgid: string, ctx: string, vars: {any}): (string, any)`

`i18n.tnc`
:   `function(singular: string, plural: string, n: integer, ctx: string, vars: {any}): (string, any)`

`i18n.td`
:   `function(domain: string, msgid: string, vars: {any}): (string, any)`

`i18n.tdn`
:   `function(domain: string, singular: string, plural: string, n: integer, vars: {any}): (string, any)`

`i18n.use`
:   `function(lang: string): (boolean, any)`

`i18n.current`
:   `function(): (string, any)`

`i18n.fallback`
:   `function(): (string, any)`

`i18n.languages`
:   `function(): ({string}, any)`

`i18n.is_translated`
:   `function(msgid: string): (boolean, any)`

## log

Type stub for the `log` Lua module installed by hex/lua/provider.

`log.debug`
:   `function(msg: string, attrs: {string:any}): (boolean, any)`

`log.info`
:   `function(msg: string, attrs: {string:any}): (boolean, any)`

`log.warn`
:   `function(msg: string, attrs: {string:any}): (boolean, any)`

`log.error`
:   `function(msg: string, attrs: {string:any}): (boolean, any)`

## policy

Type stub for the `policy` Lua module installed by hex/policy/provider.

`policy.enforce`
:   `function(...: any): (boolean, any)`

`policy.roles_for_user`
:   `function(user: string, domain: string): ({string}, any)`

`policy.has_role`
:   `function(user: string, role: string, domain: string): (boolean, any)`

## queue

Type stub for the `queue` Lua module installed by hex/queue/provider.

`queue.publish`
:   `function(topic: string, body: string): (string, any)`

## search

Type stub for the `search` Lua module installed by hex/search/lua/provider.

`search.add`
:   `function(documents: {document}): (integer, any)`

`search.update`
:   `function(documents: {document}): (integer, any)`

`search.delete`
:   `function(ids: {string}): (boolean, any)`

`search.search`
:   `function(q: query): (results, any)`

## site

Type stub for the `site` Lua module installed by hex/site/lua/provider.

`site.block`
:   `function(name: string, fn: (function(ctx: any): string)): (boolean, any)`

`site.filter`
:   `function(name: string, fn: (function(value: any, context: any): any), priority: integer): (boolean, any)`

`site.action`
:   `function(name: string, fn: (function(context: any)), priority: integer): (boolean, any)`

## webtest

Type stub for the `webtest` Lua page-object module installed by hex/webtest/lua.

`webtest.page`
:   `function(path: string, root: string): (page, any)`

`webtest.visit`
:   `function(path: string): (boolean, any)`

`webtest.current_path`
:   `function(): (string, any)`

`webtest.status`
:   `function(): (integer, any)`

`webtest.body`
:   `function(): (string, any)`

`webtest.find`
:   `function(selector: string): (element, any)`

`webtest.see`
:   `function(text: string): (boolean, any)`

`webtest.not_see`
:   `function(text: string): (boolean, any)`

`webtest.header`
:   `function(name: string, value: string): (boolean, any)`

`webtest.capabilities`
:   `function(): ({string:boolean}, any)`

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
:   `function(path: string): (string, any)`

`put`
:   `function(path: string, content: string): (boolean, any)`

`delete`
:   `function(path: string): (boolean, any)`

`exists`
:   `function(path: string): (boolean, any)`

`list`
:   `function(prefix: string): ({string}, any)`

`url`
:   `function(path: string): (string, any)`

`size`
:   `function(path: string): (integer, any)`

## error

A table used by the `errors` module.

`code`
:   `string`

`kind`
:   `string`

`message`
:   `string`

`attrs`
:   `{string:any}`

`fields`
:   `{field_error}`

`details`
:   `{string:any}`

`retryable`
:   `boolean`

`visibility`
:   `string`

`with`
:   `function(self: error, attrs: {string:any}): error`

`wrap`
:   `function(self: error, cause: any): error`

## field_error

A table used by the `errors` module.

`field`
:   `string`

`path`
:   `{string}`

`code`
:   `string`

`message`
:   `string`

## options

A table used by the `errors` module.

`kind`
:   `string`

`fields`
:   `{field_error}`

`attrs`
:   `{string:any}`

`details`
:   `{string:any}`

`retryable`
:   `boolean`

`visibility`
:   `string`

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
:   `function(self: page): (string, any)`

`root`
:   `function(self: page): (string, any)`

`visit`
:   `function(self: page): (page, any)`

`component`
:   `function(self: page, root: string): (page, any)`

`find`
:   `function(self: page, selector: string): (element, any)`

`fill`
:   `function(self: page, field: string, value: string): (page, any)`

`submit`
:   `function(self: page): (page, any)`

`submit_form`
:   `function(self: page, selector: string): (page, any)`

`see`
:   `function(self: page, text: string): (page, any)`

`not_see`
:   `function(self: page, text: string): (page, any)`

`current_path`
:   `function(self: page): (string, any)`

`status`
:   `function(self: page): (integer, any)`

`body`
:   `function(self: page): (string, any)`

`header`
:   `function(self: page, name: string, value: string): (page, any)`

`wait_for`
:   `function(self: page, selector: string): (page, any)`

`click`
:   `function(self: page, selector: string): (page, any)`

`evaluate`
:   `function(self: page, script: string): (any, any)`

`handle_dialog`
:   `function(self: page, accept: boolean): (page, any)`

`screenshot`
:   `function(self: page): (string, any)`

`html`
:   `function(self: page): (string, any)`

`dump`
:   `function(self: page): (string, any)`

## element

A table used by the `webtest` module.

`exists`
:   `function(self: element): (element, any)`

`does_not_exist`
:   `function(self: element): (element, any)`

`count`
:   `function(self: element, n: integer): (element, any)`

`has_text`
:   `function(self: element, substring: string): (element, any)`

`has_exact_text`
:   `function(self: element, want: string): (element, any)`

`has_class`
:   `function(self: element, class: string): (element, any)`

`has_attribute`
:   `function(self: element, name: string): (element, any)`

`has_attribute_value`
:   `function(self: element, name: string, want: string): (element, any)`

`attr`
:   `function(self: element, name: string): (string, any)`

`text`
:   `function(self: element): (string, any)`

`find`
:   `function(self: element, selector: string): (element, any)`

`first`
:   `function(self: element): (element, any)`

`nth`
:   `function(self: element, n: integer): (element, any)`

`wait_for`
:   `function(self: element): (element, any)`

`click`
:   `function(self: element): (element, any)`

`fill`
:   `function(self: element, value: string): (element, any)`

`html`
:   `function(self: element): (string, any)`

# ENVIRONMENT

*hex reads no environment variables of its own.* Application configuration is supplied through config files and, in scaffolded apps, a declarative env map — see **hex**(5).

# SEE ALSO

**hex**(1), **hex**(5), **hex**(7)
