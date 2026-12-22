# ADR 0026 — Lua bindings use Cobra-shaped module descriptors

- **Status:** Accepted
- **Packages:** `hex/lua` (`Module`, `Function`, `Call`, `lua/conv`), the `hex/<pkg>/lua` binding packages, `cmd/hex` (`gen-lua`, `make lua`), package providers that install modules
- **Supersedes:** ADR-0007's "no Go→Lua bindings" clause only; its runtime-only and plugin-convention decisions stand
- **Related:** ADR-0017 (`hex/lua/plugin` discovery), decision-18 (design record), decision-14 (site hooks)
- **Tracker:** milestone m-8; TASK-123 (this record); migrations TASK-104 (env/log/config/events/queue), TASK-124 (db), TASK-125 (ai), TASK-112 (site); follow-ups TASK-117, TASK-118, TASK-121; naming rule TASK-126

> **Naming note:** this record predates the CLI rename and spells the
> command `gen-lua`. The command is now `hex gen lua` (`gen-man` became
> `hex gen man`). The historical spelling is kept in the text below.

## Decision

We gave every framework Lua binding one Cobra-shaped module descriptor and
made that descriptor the single source of truth for its runtime surface,
its Teal type stub, and its documentation.

Each `hex/<pkg>/lua` package exposes `New(bindings) *lua.Module`. The module
carries its name, short/long documentation, and functions added through a
fluent builder; each function has private handlers, argument/return schema
metadata, markdown documentation from embedded `module.md`/`docs/*.md`
files, and optional auxiliary Teal record declarations. `New` builds the
tree without dereferencing bindings or running handlers, so the same
construction yields the runtime module and the schema used for generation.

The owning provider installs the module in `Register` with
`module.Install(env)` and no-ops silently when no shared `"lua"`
environment is bound. Packages whose Lua surface needs an application-supplied
object (for example a `search.Index`) ship a small `lua/provider`
subprovider instead of widening the main provider's contract.

`hex gen-lua` renders each descriptor into a `DO NOT EDIT` `.d.tl` stub
containing function signatures, LuaDoc prose and
`---@param`/`---@vararg`/`---@return` tags, and auxiliary records;
`just lua-check` fails on drift, and `hex(3)` continues to be generated from
the same stubs. No hand-written stubs are kept for descriptor-backed modules.

Values move through `hex/lua/conv` in both directions, and
`Call.Decode`/`OptDecode` bind a Lua table argument into a typed Go struct
(`lua` tags, strict unknown keys, path-aware errors). Every module function
uses one return convention: Go handlers return `(Value, error)`, the builder
emits Lua's `(value, err)` tuple, an error becomes `(nil, message)`, and
multiple logical values travel in one table. The migration made a clean
break from the old inconsistent shapes — no compatibility shims, since the
framework is pre-1.0 — with the old-to-new mapping recorded on the migration
tickets.

A function may also declare a trailing variadic tail with `lua.Variadic`
(default Teal type `any`). The stub renders it as `...: <type>` with a
`---@vararg <type>` tag, and handlers consume it with `Call.Args` or
`Call.ArgValues` instead of hand-rolled `GetTop`/`Get` loops. Because the tail
is declared on the descriptor rather than inferred from the handler, the
runtime module and its stub keep describing the same surface.

Where typed function metadata cannot express a shape (the `db` transaction
callback/table being the known case), a module may use `lua.Raw` together
with explicit argument/return metadata so the generated stub still
describes the surface. Raw functions are the exception and carry a written
reason.

Every Lua-visible identifier is `snake_case`: the module name, function
names, module field names, function parameter names, auxiliary record names
and record field names. Go names stay idiomatic — the descriptor spells the
Lua surface (`string_slice`, `query_one`, `is_translated`) while the handler
keeps `stringSlice`, `queryOne`, `isTranslated`. There is no escape hatch and
no camelCase shim: `lua.Module.Validate` enforces the rule, `hex gen-lua`
refuses to render a violating descriptor, and `Module.Install` refuses to
install one, so the generated stub and the runtime module cannot disagree
about the surface. The `db` module was the last hand-written binding;
TASK-124 migrated it to the same descriptor shape (`queryOne` →
`query_one`), so no module is exempt.

Bindings remain thin adapters over the package's Go interface: they call the
same `cache.Cache`, `disk.Disk`, `search.Index`, `i18n.Translator`, and so
on that Go callers use. Domain logic is not reimplemented in Lua bindings.

## Context

ADR-0007 deliberately stopped `hex/lua` at a runtime: consumers installed
their own bindings, and no framework modules shipped. Over time the
framework did ship bindings, and each hand-written binding carried three
parallel lists — the `SetFuncs` map, a `.d.tl` stub, and the provider's
`SetType` call — plus its own Lua↔Go conversion switch. Five packages
duplicated the same `luaToGo` switch, error conventions diverged
(`(nil, message)`, a three-tuple, bare errors, `RaiseError`), two modules had
no stub at all, and nothing tied a stub to the functions it described. The
stubs were already the source of `hex(3)`, so drift reached the manpage too.

Decision-18 recorded the replacement design after reviewing the options
(per-call descriptors, annotated Go codegen, Teal-first generation) and
rejected runtime reflection and external mappers. TASK-102 built
`lua/conv` and the `Module`/`Call` builder; TASK-103 generated the first
stub; TASK-105 added the `make lua` scaffold; TASK-115 added typed table
decoding; TASK-116 added LuaDoc comments and records. The pattern was
proven on `cache`, `disk`, `search`, and `i18n`; the remaining migrations
are tracked separately so each review stays bounded.

## Consequences

- Binding packages shrink to descriptors plus domain calls: conversion,
  error shaping, LuaDoc, Teal stubs, and manpage sections are shared or
  generated. A new binding package starts from `hex make lua`.
- Teal users and tooling get the complete scripting surface — signatures,
  docs and records — from the generated stubs, and `just lua-check` keeps
  the committed stubs honest.
- The Lua-visible API changes once: the uniform `(value, err)` tuple, the
  `agent` → `ai` module rename, and the snake_case naming rule (for example
  `config.stringSlice` → `config.string_slice`). The clean break was accepted
  while the framework is pre-1.0; the migration tickets carry the old-to-new
  tables and there are no shims.
- ADR-0007's "no bindings" clause is superseded; its runtime and plugin
  decisions remain in force. `hex/lua/plugin` continues to be the
  discovery/management surface, and its scripts remain trusted repo-local
  code (decision-6).
- Generated `.d.tl` files are committed artifacts and are never edited by hand: `just lua-check` and the CI docs/lint gate enforce
  that, including untracked new stubs and tracked stubs with no catalogue
  Target (orphans), and the `gen/framework` tests fail
  when a descriptor-backed binding package is missing from the catalogue or a
  raw function carries no stub metadata.
- Deferred follow-ups are tracked, not implied: per-parameter/return prose
  (TASK-117), deriving Teal records from Go structs (TASK-121), generator
  ergonomics (TASK-119), and per-module enable/disable configuration
  (TASK-122).
- Package documentation for `hex/lua` cites this ADR, and binding packages
  cite it where their surface is described.
