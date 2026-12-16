# ADR 0022 — The wiki engine lives in the framework (hex/wiki)

- **Status:** Accepted
- **Renamed:** `hex/wiki` → `hex/site` (TASK-77); this record keeps its original names.
- **Package:** `github.com/jordanbrauer/hex/wiki`
- **Supersedes:** zine-plan decisions P0-8 and P0-9 (engine as a separate
  downstream module; see `.backlog/docs/zine/doc-6 - Zine-Engine-Decisions.md`)
- **Amended:** [ADR-0028](0028-unified-view-docs-pipeline.md) moved the Page
  model and Markdown/frontmatter pipeline to `hex/view`, with `hex/site` as a
  docs profile over view pages. The engine ownership, search/index, theme,
  and hook statements below stand.
- **Tracker:** milestone m-3, backlog decision-7

## Decision

We rolled the zine documentation engine into the framework as a new
top-level package, `hex/wiki`, and made documentation generation a
feature of the framework itself: the `hex` CLI gains `hex wiki serve`
(P0) and `hex wiki build` static-site export (P1).

`hex/wiki` is the ported zine core, deduplicated onto framework
components rather than copied:

- Content loading uses `hex/content` (ADR-0019). Wikilinks and callouts
  are goldmark extenders plugged into `Markdown.Extensions` — the seam
  ADR-0019 reserved for exactly this.
- Indexing uses `hex/search` (ADR-0020). The engine builds one index
  from the rendered pages at boot; its old `Searcher`/`Indexer` seam is
  replaced by the driver-agnostic `Opener`/`Index` contract.
- Serving mounts on `hex/web` (ADR-0018's embedded static assets and
  streaming-safe compression exist for this), MCP tools register through
  `hex/mcp` (ADR-0021), and Lua-scriptable `:::block` handlers hang off
  `hex/lua`.

What survives as new code is the docs opinion: the domain model
(entries, sections, tags, owners), the backlink graph, lexicon, and
freshness indexes, the Theme system, and the Enricher seam.

The engine keeps the zine core's "produces data, not routes" principle
as an internal layering rule: the `hex/wiki` core is handler-free and
framework-glue-free — a built `Site` is immutable data. The provider,
CLI commands, and Lua harness are thin layers on top.

The port is a convergence, not a copy: the end state has one markdown
pipeline, one frontmatter parser, and one search abstraction in the
repository.

## Context

The docs-engine plan (doc-5) originally placed the engine in a separate
module (P0-8/P0-9) so it could be reused by non-hex Go applications, and
it evolved further into a three-layer design with a framework-agnostic
zine core and a planned `zine/hex` glue module. Three facts dissolved
that rationale:

1. **The reuse audience does not exist.** zine is hex-only by the
   maintainer's decision; the standalone-library property served a
   hypothetical consumer at real cost.
2. **The boundary froze duplication.** Staying dependency-free forced
   zine to grow its own markdown pipeline, frontmatter parser, and
   search abstraction — parallel implementations of packages the
   framework had just built for it (ADR-0019, ADR-0020).
3. **Documentation generation is a framework feature.** hex's stated
   identity names Hugo alongside Laravel and Phoenix; a generator CLI
   that can also generate documentation is the coherent completion of
   that identity, with hex's own documentation as the dogfood target.

The zero-new-dependency property sealed it: zine core's requirements
(goldmark, chroma, yaml.v3) are all existing hex dependencies.

## Consequences

- The `zine` repository is archived once the port lands; `wiki/plan/`
  shrinks to Track 3 (the consumer application) only, and
  `zine/docs/hex-module.md` is obsolete (its Lua-block idea moves into
  `hex/wiki/lua`).
- Work is tracked in milestone m-3; the end-state definition of done is
  `hex wiki serve` rendering hex's own `docs/` tree. The backlog is
  explicitly out of scope for rendering — it already has its own tool.
- `hex/wiki` joins the "In scope" table and the wrapped-libraries
  reference when it lands, per the add-hex-package skill.
- Cross-repo change friction (nested modules, replace directives,
  version skew between engine and framework) disappears; in exchange,
  engine churn rides the framework's tag cadence, which is acceptable
  pre-1.0.
- If a standalone audience ever materializes, extraction remains
  possible precisely because the core stays handler-free — but that is
  a future decision, not a current constraint.
