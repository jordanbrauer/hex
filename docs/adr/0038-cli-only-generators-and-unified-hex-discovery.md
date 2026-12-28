# ADR-0038: CLI-only custom generators and unified `.hex` extension discovery

**Status:** Accepted

**Date:** 2026-12-28

**Supersedes in part:** [ADR-0017](0017-lua-plugin-discovery.md) (project-root
discovery scope, `.hex/generator/` deferral), decision-6's non-repo-local Lua
tripwire (see `.backlog/decisions/decision-6`).

## Decision

Custom generators are author-time tooling owned exclusively by the `hex` CLI.
The CLI keeps its built-in Go `Blueprint` generators and discovers custom
generator directories from the project root's `.hex/generator/` and the user
extension root `<UserConfigDir>/hex/generator/`. There is no public Go
generator interface, provider, registry, app boot wiring, app command group,
or embedded app generator script: consumer application binaries never bundle
or expose generators.

A custom generator directory contains `blueprint.toml`, optional `tmpl/`
template assets, and optional `run.{lua,tl,fnl}`. `blueprint.toml` extends the
command `config.toml` manifest shape with generator `[[files]]` and `[[wires]]`.
Those entries are the initial generation plan; an optional run script executes
as a pre-render stage over the plan and may skip/add entries or pass per-call
Lua data tables to template rendering. Rendering, preflight, gofmt, marker
wiring, dry-run, force, and no-partial-scaffold behavior remain in the existing
generator engine; scripts never write directly.

Generator templates use the CLI-wide rendering paths: plain `text/template` by
default for source files, and the existing `hex/view` preprocess/parse/execute
pipeline for view extensions (`.gotmpl`, `.pug`/`.jade`). App-configured Go view
preprocessors are intentionally unavailable because the standalone CLI does not
boot app Go code.

A descriptor-backed `console` Lua module is auto-preloaded for generator and
command scripts, delegating to the same prompt layer as `hex/tui/console`.
Non-interactive calls return `console.ErrNonInteractive`; `--yes` only bypasses
overwrite/preflight confirmations. Prompts and status write to stderr so
machine-readable stdout stays clean.

Extension discovery shares one project-root convention: the nearest ancestor
containing `.git` or `go.mod`, then its `.hex/`. User extensions live under
`<UserConfigDir>/hex/{generator,command}/`; app config remains
`<UserConfigDir>/<binary>/` with binary name `hex` reserved. The `hex` CLI loads
project + user generators and, for now, legacy CLI command plugins from the
user root only. Generated apps load project `.hex/command/` as app commands
with the app Lua runtime; they load neither generators nor user CLI command
plugins. Removing CLI command plugins is an icebox pre-1.0 follow-up. Malformed
command plugins warn/skip; malformed generators warn when listed and fail hard
naming the file when invoked, before any render/write. Duplicate generator IDs
across built-ins/project/user fail naming both origins.

`hex make generator <id>` scaffolds only `.hex/generator/<id>/` (no app
wiring): static blueprint by default; `--script` adds `run.<ext>`;
`-D/--dialect lua|teal|fennel` selects dialect (error without `--script`); bare
`--script` best-effort reads `config/repl.toml` `mode` — absent falls back
silently to `lua`; unreadable/invalid warns and falls back to `lua`.

Project `.hex/` and the user `<UserConfigDir>/hex/` root are trusted local
tooling with full Lua authority, extending the decision-6 posture to the user
root; TASK-86 sandbox mode remains optional post-1.0 work, not a gate.

## Context

ADR-0017 established trusted, repo-local Lua command plugins under
`.hex/command/` and deferred `.hex/generator/`. TASK-13 tracked custom
generators as repo-local blueprints. A first proposal made generators Go-first
and app-registered, mirroring providers/commands. That conflicts with the
runtime boundary: production app binaries should not carry dev-time generator
tooling, and custom generator authoring should not require editing app Go
wiring. Loading the same `.hex/command/` directory in both the CLI and an app
also gives scripts different runtime bindings for the same path. The accepted
model splits ownership by binary: generators are CLI-only; app command plugins
belong to the app; the legacy CLI command surface stays temporarily in the user
config root.

## Consequences

- TASK-13 is superseded as written; implementation is tracked in m-26 as
  TASK-273–276 (epics with subtasks) plus TASK-277 (m-24 icebox) for pre-1.0
  CLI command removal.
- App provider/root generator wiring is not introduced, and no public Go
  generator API is added.
- Generator templates cannot use custom app Go view preprocessors; CLI-wide
  text/view templates only.
- `hex` CLI loses project `.hex/command/` loading; project `.hex/command/`
  becomes app-runtime command plugins and the user root carries temporary CLI
  commands.
- Docs, `SECURITY.md`, `lua/plugin`, wiki pages, and manpages that describe
  project `.hex/command/` CLI discovery or lack app command-plugin loading must
  be revised when implementation lands.
