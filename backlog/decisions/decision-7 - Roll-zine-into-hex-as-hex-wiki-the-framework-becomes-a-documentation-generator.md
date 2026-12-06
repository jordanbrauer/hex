---
id: decision-7
title: 'Roll zine into hex as hex/wiki — the framework becomes a documentation generator'
date: '2026-12-05T00:00:00Z'
status: accepted
---
> **Renamed (decision-13, TASK-77):** `hex/wiki` → `hex/site`, `hex wiki` → `hex site`,
> `wiki.toml` → `site.toml`, `--wiki-*` → `--hex-*`; this record keeps its original names.

## Context

The zine engine (Track 2 of the docs-engine plan, doc-5) evolved into a
three-layer architecture: hex (framework) → zine core (framework-agnostic
content engine, `../zine`) → zine/hex glue module (planned nested module).
That design optimized for reuse by non-hex Go applications — an audience
that does not exist and is not planned (confirmed with the maintainer:
zine is hex-only).

Meanwhile the split froze real duplication in place: two goldmark
pipelines (hex/content vs zine/markdown), two frontmatter parsers, and
two search abstractions (hex/search vs zine/search + Indexer), plus a
cross-repo change dance (nested module with replace directives) for a
solo maintainer.

Documentation generation is a natural framework feature — hex's identity
line already names Hugo alongside Laravel and Phoenix, and the CLI is
already a generator tool.

## Decision

Accepted (2026-12-05, maintainer call):

1. zine core is ported into the framework as a new top-level package
   **`hex/wiki`**, deduplicated onto framework components: content
   loading via `hex/content` (wikilinks/callouts as goldmark extenders
   through its `Markdown.Extensions` seam), indexing via `hex/search`.
2. The scaffolder CLI gains **`hex site serve`** (P0) and
   **`hex site build`** static-site export (P1) — hex itself becomes a
   documentation generator.
3. The end goal is dogfooding: hex's own documentation is served by
   `hex wiki` (the backlog is excluded — it already has its own tool).
4. The `../zine` repo is archived once the port lands; it is used
   nowhere else.

This supersedes zine-plan decisions **P0-8** (engine as downstream hex
module with providers) and **P0-9** (engine module = github.com/
jordanbrauer/zine). Recorded in the framework as ADR-0022.

## Consequences

- Tracked in milestone m-3 ("hex/wiki engine").
- The zine core's "produces data, not routes" principle survives as
  hex/wiki's internal layering: engine core stays handler-free; the
  provider and CLI are thin glue. Extraction remains possible if a
  standalone audience ever materializes.
- zine/docs/hex-module.md (the nested-glue plan) is obsolete; its good
  ideas (Lua-scriptable `:::block` handlers, provider shape) move into
  hex/wiki tasks.
- `wiki/plan/` shrinks to Track 3 (the consumer app) only.
