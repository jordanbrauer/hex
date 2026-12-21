---
id: decision-22
title: 'Generated reference docs: introspect CLI, Lua and OpenAPI into site pages'
date: '2026-12-07T20:06:00Z'
status: proposed
---

## Context

The framework increasingly exposes its own surface as data:

- **CLI:** the Cobra command tree (paths, short/long help, flags, args,
  examples, hidden commands) is already walked by `hex gen-man` to generate
  `hex.1.md`.
- **Lua:** `lua.Module` descriptors carry module/function names, params,
  returns, docs, module fields and records; they drive registration,
  generated Teal stubs, LuaDoc and `hex.3`. Migrated today: cache, disk,
  search, i18n, env, log, config, events, queue.
- **Site:** `site.Site` carries entries, sections, tags, lexicon, graph,
  stats and the search index; wikilinks, aliases, backlinks and dead-link
  detection already work.
- **HTTP API:** OpenAPI 3.1 via the model HTTP adapter (programmatic schema
  generation) shipped in `model/http` (TASK-99, ADR-0029/0030); decision-17
  (Huma) is superseded.

Today these are separate generators and there is no unified app manifest.
The site can render content pages but cannot invent entries: `site.entries`
filters/reorders and TASK-111 explicitly guards against a hook inventing
slugs. Generated reference pages therefore need a content-source or
virtual-page mechanism, not a filter.

## Proposed direction (draft — not yet accepted)

Build a reference-docs pipeline on top of the existing data models:

1. **App manifest / introspector.** A package (e.g. `hex/introspect` or
   `hex/docs`) collects a documented, versioned manifest: CLI command tree
   (with a hidden/internal filter), Lua modules/functions/types/records,
   OpenAPI operations (once available), and optionally providers and config
   namespaces.
2. **Generated reference entries.** A generator turns the manifest into
   site entries with deterministic slugs (e.g. `/cli/make-lua`,
   `/lua/cache/get`, `/api/operations/list-users`), summaries, aliases and
   `[[wikilinks]]` between CLI commands, Lua functions and API operations.
3. **Site injection.** The generated entries join hand-written content via
   either a combined content FS (real content + generated markdown) or a
   provider-level virtual-page source, so they participate in the graph,
   backlinks, search index, tags and static build.
4. **Drift policy.** Generate at build time (like manpages/stubs) or commit
   `DO NOT EDIT` pages with a regenerate-and-diff gate; never hand-maintain
   generated reference pages.
5. **Consumer parity.** The same collectors must be usable by a consumer app
   (`hex docs` or a site provider option) pointed at that app's command tree,
   Lua descriptors and OpenAPI document, not only at hex's own surface.

This would make the docs/wiki a vim-wiki-like reference: hand-written guides
link to generated command/module/operation pages and backlinks work in both
directions.


> **Addendum (2026-12-07): manpages are another renderer.** `hex.3` is
> currently produced by parsing the generated `.d.tl` stubs with a small
> line-based parser; `hex.1` comes from the Cobra tree. Both are
> documentation reflections of data the manifest would own, so the
> introspector should eventually render manpages directly from the Lua
> descriptors and the CLI manifest, keeping the generated stubs only as the
> editor/Teal artifact. Every Lua module is now descriptor-backed (`db`, `ai`,
> `site` included; TASK-124/125 and the site descriptor), so the legacy-stub
> fallback is no longer needed. The manpage still carries the hand-authored intro and stays
> signatures-first; full prose remains the wiki's job.


> **Related (2026-12-07):** decision-23 proposes a later code-reference layer
> (godoc/phpdoc-style symbol pages, references and framework-aware analysis)
> built on the same manifest/slug/renderer idea. It is deliberately
> sequenced after this decision is implemented and proven.

## Open questions

- **Manifest shape:** a Go struct + JSON artifact, or generate pages directly
  from the collectors? Is the manifest itself public API (stable schema)?
- **Page ownership:** a dedicated `/reference` section, mixed with hand-written
  pages, or per-layer sections (`/cli`, `/lua`, `/api`)?
- **Slug and alias scheme:** how to encode command paths (`hex make lua`),
  Lua modules/functions, API operations; collision handling with existing
  content; link syntax for generated↔hand-written pages.
- **Virtual pages:** extend `hex/site` with a virtual entry source, or generate
  a merged content FS at build time? How do tags/lexicon/search/graph treat
  generated entries?
- **Scope/filtering:** hidden CLI commands, internal flags, deprecated Lua
  functions, non-public API operations; per-app opt-in vs framework-only.
- **Ordering/dependency:** OpenAPI is gated on m-7 (Echo v5/model adapter); Lua is
  complete only after TASK-104/124/125/112. Should the first version ship
  CLI+Lua and add API later?
- **Drift/versioning:** build-time generation in CI vs committed artifacts;
  how a docs site versions reference pages across releases.
- **Consumer UX:** `hex docs` command, `hex site` flag, or provider option?
  Where does the manifest live in a consumer app?
- **Cross-linking depth:** only layer-to-layer links, or also "used by"
  backlinks (e.g. which Lua modules expose a package, which API operations
  touch a package)?

## Consequences

- No code or tickets land from this record yet. It becomes actionable after
  OpenAPI (m-7) and the Lua migration (m-8) are far enough along.
- When accepted, work splits into: manifest/introspector, reference-page
  generator, site virtual-entry support, slug/link scheme, drift gate,
  and consumer-app wiring.
- The existing generators (`gen-man`, `gen-lua`, OpenAPI) remain the data
  sources; this decision does not replace them.
- A vim-wiki-like reference is only as complete as the underlying data:
  raw Echo routes without OpenAPI, unmigrated Lua bindings, and runtime-only
  state remain uncovered until those gaps close.
