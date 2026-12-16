---
name: add-hex-package
description: Add a new package, subsystem, driver, or provider to the hex framework repo. Use when creating any new hex/<pkg>, a driver subpackage (hex/<pkg>/<driver>), a service provider, or Lua bindings — covers the ADR-first workflow, skeleton conventions, and every doc/table that must be updated.
---

# Add a package to hex

hex is convention-heavy: a new package is not done when the code compiles,
it is done when the ADR, provider, config, tests, and every registry table
agree with each other. Follow this sequence in order.

## 1. Confirm scope before writing code

- Read the framework plan — backlog doc-1
  (`.backlog/docs/doc-1 - Hex-Framework-Plan.md`) — "In scope" table and
  "Out of scope" list. If the idea is deferred, check backlog doc-2 and the
  task list (`backlog task list`) first; there may be an existing task to
  claim and update instead.
- New direct dependencies need justification (PR description or ADR).
  Wrapping a well-known library is strongly preferred over hand-rolling —
  see `references/wrapped-libraries.md` for the wrapper philosophy, the
  existing wrapper table, and the dependency policy.

## 2. Write the ADR first

Architecture decisions are recorded before the code lands. Follow
`references/adr-format.md` — numbering, past tense,
Decision/Context/Consequences, supersede-in-same-PR.

## 3. Skeleton

- One top-level package `hex/<pkg>` with a package comment answering "what
  is this and when do you use it?". Every exported symbol gets a docstring
  written as full sentences with punctuation.
- Match `CONTEXT.md` vocabulary exactly (App, Container, Binding, Provider,
  Disk, Cache, Job, Pool…). If the package introduces a new domain term,
  add it to `CONTEXT.md` with its forbidden synonyms.
- No import aliases unless the compiler forces disambiguation.
- Driver/backend implementations go in subpackages
  (`hex/<pkg>/<driver>`, e.g. `db/sqlite`, `cache/memory`), never in the
  root package.

## 4. Provider subpackage

If the package wires into `hex.App`, add `hex/<pkg>/provider/` following
`references/provider-lifecycle.md`. Sibling providers to copy from:
`cache/provider` (embedded TOML + CUE config), `queue/provider`
(pluggable backend func), and `disk/provider` (local driver + embedded
config) for a storage-style provider.

## 5. Optional: Lua bindings

If the package is scriptable, add `hex/<pkg>/lua/` bindings plus a
`hex/<pkg>/lua/provider` that installs the module into the shared runtime
during Register (see `cache/lua` for the pattern). The module's Teal stub is
generated: add a `gen.Entry` — the `New(zeroBindings)` constructor plus the
stub's target path — to `gen/framework/catalog.go` and run `just lua` — do not
hand-write `hex/<pkg>/lua/<module>.d.tl`.

## 6. Tests

- Black-box only: `package <pkg>_test`, exported API exclusively. No
  test-only methods, seams, or globals in production code — if a
  behaviour is unreachable publicly, fix the API (option, constructor),
  don't add a test hook.
- Fixtures are real files under `testdata/`, embedded with `//go:embed`
  and read via `fs.FS`. Never inline schema/`.feature`/`.cue`/`.toml`
  fixtures as Go string literals.
- Test names: `TestX_behaviourItGuarantees` — the suffix describes the
  guarantee, not the setup. Subtests: `t.Run("thing it does", ...)`.

## 7. Register the package everywhere

- Backlog doc-1 "In scope" table (and phase list if it maps to one).
- `README.md` package matrix.
- `references/wrapped-libraries.md` table (in this skill) if it wraps a
  library — plus the ADR from step 2.
- `AGENTS.md` repo-layout comment if it introduces a new layout pattern.

## 8. Gate

`just check` (lint + vet + race + examples) must pass. CI mirrors it:
`qa` + `docs` + `examples` in parallel with `build`, then race-enabled
`test`.
