---
id: doc-19
title: Extension discovery and custom generators
type: specification
created_date: '2026-12-28T16:09:00Z'
updated_date: '2026-12-28T17:30:00Z'
---
# Extension discovery and custom generators

**Status:** accepted design (pre-implementation)

**Date:** 2026-12-28

**Related:** [decision-37](../../../decisions/decision-37%20-%20Unified-.hex-extension-discovery-with-CLI-only-generators-and-trusted-Lua.md), [ADR-0038](../../../../docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md), [ADR-0017](../../../../docs/adr/0017-lua-plugin-discovery.md), decision-6, TASK-13 (superseded), TASK-86, m-26 (TASK-273–276), TASK-277

## Purpose

Define custom generators and extension discovery for hex:

- Generators are author-time tooling owned by the `hex` CLI only. They are
  never registered, embedded, or run by generated applications.
- Custom command plugins belong to the application runtime; the legacy
  `hex`-CLI command plugin surface remains temporarily in the user config dir
  and is scheduled for removal before 1.0.
- Project and user extension roots share one convention for locating `.hex/`.

This settles the shape before implementation. TASK-13 is the historical
placeholder, closed as superseded; implementation is tracked in m-26 as
TASK-273–276 (epics with subtasks) plus TASK-277 in m-24.

## Generators stay CLI-owned

The existing generator domain (`cmd/hex/domain/generator`) remains the shared
engine: blueprint files/wires, template rendering, marker wiring, preflight,
gofmt, `--dry-run`, `--force`, overwrite checks, and no-partial-scaffold
guarantees.

- Built-in generators stay compiled Go values (`Blueprint`) inside `cmd/hex`.
- Custom generators are discovered from the filesystem by the `hex` CLI. No
  public Go `Generator` interface, generator registry/provider, app boot
  wiring, app command group, embedded app scripts, or app-boot registration.
- Every generator source—built-in, project `.hex`, user `.hex`—runs through
  the same engine and action plan. Custom generators do not reimplement writes,
  gofmt, marker insertion, dry-run reporting, or overwrite checks.
- Generator templates use the existing plain-text rendering path
  (`text/template`) for source files, and the CLI-wide view pipeline for view
  extensions (`.gotmpl`, `.pug`/`.jade`) including its built-in preprocessors.
  App-configured Go view preprocessors are unavailable to generator templates:
  the standalone CLI does not boot app Go code.

## Custom generator layout

A custom generator is a directory under `.hex/generator/<id>/` (project or
user root):

```
.hex/generator/<id>/
  blueprint.toml        # manifest: metadata, args/flags, optional static plan
  tmpl/                 # template assets
  run.{lua,tl,fnl}      # optional script stage
```

- `<id>` is the directory name. An optional manifest `id` must match it.
- `blueprint.toml` is a superset of the `.hex/command/` `config.toml` manifest:
  shared metadata/flags/args syntax, plus generator-only static plan sections
  (`[[files]]`, `[[wires]]`).
- `tmpl/` holds template assets referenced by manifest entries in static mode
  or by the script in scripted mode.
- A directory has at most one `run.{lua,tl,fnl}` entrypoint; multiple
  entrypoints are a load error. Dialect follows the entrypoint extension, like
  command plugins.
- There is no separate declarative-only generator format and no script hook
  model.

### One plan, optional script stage

`blueprint.toml` `[[files]]`/`[[wires]]` always define the initial generation
plan. When `run.{lua,tl,fnl}` is present, it runs as an optional pre-render
stage over that plan:

1. Parse and validate `blueprint.toml`; build base template data from
   positional args and flags.
2. If a run script exists, execute it with the generation/console modules.
   The script may:
   - mutate/read base template data through the `generator` API;
   - skip a manifest file or wire by id or template path;
   - add files with
     `generator.file(template, target, { key = value, ... })`;
   - add wires with `generator.wire{ file = ..., marker = ..., insertion = ... }`.
3. Validate the final plan, then run the existing preflight, render, gofmt,
   dry-run, marker-wire, and overwrite checks. The script never writes directly.
4. If the script is absent or does nothing, the manifest plan renders exactly
   as a static blueprint. A scripted generator with no manifest `[[files]]`/
   `[[wires]]` adds its entire plan itself.

Template data is a plain Lua table passed to the render/file call, converted to
a Go `map[string]any` and merged over the base args/flags data. There is no
hidden global data table; a script that needs prompt values in a manifest file
updates the base data or skips/re-adds that entry explicitly. Skipped/added
actions appear in `--dry-run` output.

Script errors fail before any write and name the script. Prompt calls use the
`console` module; non-interactive invocations return
`console.ErrNonInteractive` rather than hanging. `--yes` only bypasses
overwrite/preflight confirmations, not prompts.

## Console and template APIs

- **`console` Lua module:** descriptor-backed, auto-preloaded for generator
  scripts (and command plugins), delegating to the same prompt/render layer as
  `hex/tui/console`: `ask`, `confirm`, `secret`, `choose`, `select`, plus
  output/status helpers. Prompts/status go to stderr so machine-readable stdout
  stays clean; interactive behavior respects `--non-interactive`.
- **Template dispatch:** extension-based. Unknown/plain `.tmpl` files use
  `text/template`; view extensions use the existing `hex/view` preprocess/parse/
  execute pipeline so `.gotmpl`/`.pug`/`.jade` work without a second
  preprocessor implementation. Generator templates are CLI-wide only; custom
  app view preprocessors are not available.
- **Wiring/marker helpers:** reuse existing generator service semantics and
  canonical marker/error behavior.

## Extension discovery roots

One shared project-root resolver finds the nearest ancestor containing `.git`
or `go.mod` (no walking up to a subdirectory `.hex/` that hides the parent).
Extensions live in:

- project: `<project-root>/.hex/` (`generator/`, `command/`)
- user: `<UserConfigDir>/hex/` (`generator/`, `command/`) — one global Hex
  extension root shared by CLI and apps; app config remains
  `<UserConfigDir>/<binary>/` and binary name `hex` is reserved.

Missing roots are a no-op. Generator IDs must be unique across built-ins,
project, and user roots; duplicates fail naming both origins (no silent
shadowing).

### Binary ownership

Each binary loads only extensions that match its runtime context:

- **`hex` CLI:** built-in commands + custom generators from project
  `.hex/generator/` and user `<UserConfigDir>/hex/generator/`. For now it also
  loads legacy custom command plugins from user
  `<UserConfigDir>/hex/command/` only; it does not read project `.hex/command/`.
  Removing CLI command plugins entirely is an icebox follow-up before 1.0.
- **Generated apps:** custom command plugins from project `.hex/command/`,
  loaded into the app command tree with the app's Lua environment and
  console/runtime bindings. Apps do not load generators or user CLI command
  plugins.

The same `.hex/command/` path must not be executed by both binaries with
different bindings.

### Errors

- Malformed command plugins: warn/skip during discovery (CLI remains usable).
- Malformed generators: listing warns/skips the broken entry; invoking that id
  fails hard naming the offending file before any render/write. Other
  generators keep working.
- Generator errors, duplicate ids, and script/plan validation failures never
  leave a partial scaffold.

## Bootstrap generator

`hex make generator <id>` scaffolds a custom generator under the resolved
project `.hex/generator/<id>/`; it does not edit app providers, boot files, or
app command roots.

- Default: static blueprint (`blueprint.toml` with metadata + example
  files/wires, plus `tmpl/`).
- `--script`: scaffolds a metadata-only manifest plus a script entrypoint.
- `-D/--dialect lua|teal|fennel`: script dialect; valid only with `--script`.
  Writes `run.lua`, `run.tl`, or `run.fnl`.
- `--script` without `-D` best-effort reads `<project>/config/repl.toml`'s
  `mode`: absent file falls back silently to `lua`; unreadable or invalid file
  warns and falls back to `lua`. The standalone CLI does not replicate app
  config layering or env overrides.
- Existing make flags (`--dry-run`, `--force`, JSON report) and overwrite
  semantics apply.

## Trust model

Lua extensions in project `.hex/` and the user
`<UserConfigDir>/hex/` root are trusted local tooling with full Lua authority,
the same posture as repository code (decision-6 as amended by decision-37/
ADR-0038). Sandbox mode remains optional post-1.0 work (TASK-86), not a gate on
user-dir local extensions. Docs, `SECURITY.md`, `lua/plugin`, and `lua` helpers
must state this boundary when the loader lands.

## Rollout slices

1. TASK-273 (epic: TASK-273.1–273.4): shared `.hex` root resolver and
   command-loader split (CLI user-root command plugins; generated-app project
   `.hex/command` loader; no project CLI command loading) plus docs/trust/
   migration reconciliation.
2. TASK-274 (epic: TASK-274.1–274.4): CLI generator core — `blueprint.toml`
   manifest over the existing engine, project/user discovery, strict
   duplicate/error handling, preflighted static plans, plain text + view
   template dispatch, and generator docs/skill/manpages.
3. TASK-275 (epic: TASK-275.1–275.3): Lua generator stage — descriptor-backed
   `generator` + `console` modules, plan add/skip API, table data conversion,
   non-interactive/--yes/stream plumbing, module docs/stubs.
4. TASK-276: `hex make generator` static/scripted scaffolding with
   `--script`/`-D`/`config/repl.toml` dialect lookup.
5. TASK-277 (m-24 icebox): remove legacy `hex`-CLI command plugin support
   pre-1.0.

Out of scope: public Go generator API, app provider/root wiring, embedded
generator scripts, sandboxed execution (TASK-86), remote/third-party registries,
and declarative manifest-only `.hex` generators separate from `blueprint.toml`.
