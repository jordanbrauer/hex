---
id: decision-8
title: 'Retire Track 3: hex''s CLI is the consumer, apps are plain hex apps'
date: '2026-12-05T00:00:00Z'
status: accepted
---
> **Renamed (decision-13, TASK-77):** `hex/wiki` → `hex/site`, `hex wiki` → `hex site`,
> `wiki.toml` → `site.toml`, `--wiki-*` → `--hex-*`; this record keeps its original names.

## Context

The docs-engine plan (doc-5) had three tracks: hex primitives (done, m-2),
the engine (ported into hex as hex/wiki, ADR-0022 / m-3), and Track 3 — a
separate consumer wiki application that would prove the boundary by being
rebuilt thin on top of the engine.

With `hex/wiki` landed — `hex site serve`, `hex site build`, the default
theme, MCP tools, and Lua blocks, all exercised by dogfooding hex's own
documentation — the question is whether Track 3 still exists as a discrete
piece of work.

## Decision

Accepted (2026-12-05, maintainer call): **Track 3 is retired as a track.**
There are two consumption modes, and neither is a third layer:

1. **Zero-code mode — the default.** `hex site serve <dir>` / `hex wiki
   build <dir>` is the consumer. hex's own docs site is the proof; any
   documentation tree works with no application at all.
2. **App mode — just a hex app.** When a site needs what a CLI cannot
   express — request-time Enrichers (live owners, coverage), a brand Theme
   overlay, custom routes/auth — you scaffold a hex app and register
   `wiki/provider` with your Theme/Enrichers. That is ordinary framework
   usage, not a separate engine track.

The original wiki application, if rebuilt, is therefore an app-mode hex
app in its own repository — not a plan track, not tracked here.

## Consequences

- doc-5's three-track framing is fully historical; no plan material
  remains in `wiki/plan/` that hex does not own (the zine archive and
  trimming that repo is the maintainer's remaining action, TASK-51).
- Zero-code mode has no way to inject a theme overlay or enrichers (those
  are app-mode concerns by definition). If CLI-level themeing is ever
  wanted, a `--theme-dir` flag on `hex wiki` is the natural addition — a
  feature request against the CLI, not a resurrected track.
- Milestone m-3 still carries TASK-51 (maintainer archive action),
  TASK-61 (blocked on the jade fork) and TASK-78 (zero-flag preview);
  TASK-56 and TASK-57 (the original closure condition) are Done.
