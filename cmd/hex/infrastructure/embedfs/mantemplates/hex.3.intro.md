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
