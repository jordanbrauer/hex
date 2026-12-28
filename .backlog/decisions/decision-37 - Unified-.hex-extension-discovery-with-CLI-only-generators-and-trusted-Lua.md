---
id: decision-37
title: 'Unified .hex extension discovery with CLI-only generators and trusted Lua'
date: '2026-12-28T16:09:00Z'
status: accepted
---
## Context

ADR-0017 shipped `.hex/command/` Lua/Teal/Fennel command plugins with
repo-local trusted execution, and deferred `.hex/generator/` as follow-up
work. TASK-13 was filed as custom user blueprints. A first design pass proposed
a Go-first framework generator interface/provider/registry and mounting a
generator command group in consumer apps.

That model is wrong for the product boundary: generators are author-time CLI
tooling. A production application binary should not bundle or expose dev-time
generator code, and custom generators should be editable without editing app
Go wiring. `hex` is the generator host; apps are the command host. Loading the
same `.hex/command/` directory in both binaries also gives scripts different
bindings/runtimes, a DX trap.

The owner settled the model: CLI-only generators in Lua/TOML over the existing
generator engine (static blueprints plus optional script stage), command
plugins owned by the application runtime, and one shared `.hex` root convention
with user-dir trusted local Lua.

## Decision

1. **Generators are CLI-only.** Built-in generators remain compiled Go
   blueprints in `cmd/hex`. Custom generators live under
   `.hex/generator/<id>/` in the project or `<UserConfigDir>/hex/generator/`.
   No public Go generator interface/provider/registry, no app boot wiring, no
   app command group, and no embedded app generator scripts. The `hex` CLI owns
   discovery, validation, and execution.

2. **Custom generator format.** A generator directory holds
   `blueprint.toml`, optional `tmpl/`, and optional `run.{lua,tl,fnl}`.
   `blueprint.toml` is a superset of the command `config.toml` manifest
   (metadata/args/flags plus generator-only `[[files]]`/`[[wires]]`). Manifest
   files/wires are the initial generation plan; the script is an optional
   pre-render stage over that plan (add/skip files/wires, pass per-call data
   tables to templates). No script hook model and no silently ignored static
   config: manifest entries stay live plan inputs; changed/skipped entries are
   explicit and appear in `--dry-run`. Template data is the Lua table argument
   converted to `map[string]any`; no hidden global data table. The existing
   generator engine handles preflight, renders, gofmt, marker wiring, dry-run,
   force, and no-partial-scaffold guarantees.

3. **Templates.** CLI-wide rendering only: plain `text/template` by default for
   source files; existing `hex/view` preprocess/parse/execute pipeline for view
   extensions (`.gotmpl`, `.pug`/`.jade`). App-configured Go preprocessors are
   unavailable because the CLI does not boot the app.

4. **Prompting.** A descriptor-backed `console` Lua module is auto-preloaded
   for generator/command scripts, delegating to the same layer as
   `hex/tui/console`; non-interactive calls return `console.ErrNonInteractive`;
   `--yes` only bypasses overwrite/preflight confirmations. `--mirror`/stdout
   JSON output stays clean by keeping prompts/status on stderr.

5. **Unified `.hex` discovery.** Project root is the nearest ancestor with
   `.git` or `go.mod`; extensions live under `<root>/.hex/`. The single user
   extension root is `<UserConfigDir>/hex/{generator,command}/`; app config
   stays `<UserConfigDir>/<binary>/` and binary name `hex` is reserved. Missing
   roots no-op. Malformed command plugins warn/skip; malformed generators warn
   when listed and fail hard naming the file when invoked, with no partial
   scaffold. Duplicate generator IDs across built-ins/project/user fail naming
   both origins.

6. **Binary ownership and command plugins.** `hex` CLI loads generators from
   project + user roots and legacy command plugins from
   `<UserConfigDir>/hex/command/` only for now; it does not load project
   `.hex/command/`. Generated apps load project `.hex/command/` as app commands
   with the app Lua runtime; they do not load generators or user CLI command
   plugins. Removing CLI command plugins is an icebox pre-1.0 follow-up.

7. **Trusted Lua.** Project `.hex/` and the user `<UserConfigDir>/hex/` root
   are trusted local tooling with full Lua authority (decision-6 amended by
   this decision/ADR-0038). TASK-86 sandbox mode remains optional post-1.0
   work, not a gate on user-dir local extensions.

8. **Scaffolding.** `hex make generator <id>` writes only
   `.hex/generator/<id>/` (no app wiring): static blueprint by default;
   `--script` adds `run.<ext>`; `-D/--dialect lua|teal|fennel` selects dialect
   (error without `--script`); `--script` without `-D` best-effort reads
   `config/repl.toml` `mode` (absent → silent `lua` fallback; unreadable/invalid
   → warn + `lua` fallback). No app config layering replication.

## Consequences

- TASK-13 is superseded as written; implementation is tracked in m-26 as TASK-273–276 (epics with subtasks) plus TASK-277 (m-24 icebox).
- App Go generator/provider/command-group wiring disappears from the design;
  generator code stays in the `hex` CLI domain.
- App-config view preprocessors do not apply to generator templates; CLI
  templates support plain text plus built-in view pipelines only.
- `hex` CLI no longer reads project `.hex/command/`; docs and ADR-0017 are
  updated to reflect app-owned project command plugins and temporary user-root
  CLI command plugins.
- Implementation tasks must update `SECURITY.md`, `lua/plugin` docs, ADR-0017,
  wiki reference/guide pages, and CLI manpages where behavior changes.

## Alternatives considered

- **Go-first app-registered generator API/provider:** rejected—dev tooling
  does not belong in production app binaries or app boot wiring.
- **Two-mode static-vs-script with hard rejection of mixed config:**
  rejected—manifest files/wires as plan inputs let static blueprints grow into
  scripted ones without porting declarations; plan additions/skips are
  explicit and visible.
- **Shared project `.hex/command` in both CLI and app:** rejected—different
  runtime bindings for the same path is a DX trap; ownership is split by binary.
- **Untrusted Lua sandbox requirement before user-dir loading:** rejected—
  user `.hex` is local trusted tooling; TASK-86 remains optional hardening.

## Links

- [ADR-0038](../../docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md)
- [ADR-0017](../../docs/adr/0017-lua-plugin-discovery.md)
- [doc-19](../docs/designs/extensions/doc-19%20-%20Extension-discovery-and-custom-generators.md)
- decision-6, TASK-13 (superseded), TASK-86, TASK-273–277
