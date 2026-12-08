---
id: doc-10
title: Frontend and docs artifact pipeline
type: other
created_date: '2026-12-08T22:33:00Z'
---

# Frontend and docs artifact pipeline

**Status:** Draft — planning only. Not an ADR. No implementation is authorized
by this document.

**Date:** 2026-12-08

**Scope:** the long-term shape of `hex/web`, `hex/asset`, `hex/view`,
`hex/site`, the frontend generator, docs generation, introspection, and the
Pug/Jade compiler hand-off. This document is the map; a later grooming session
turns it into tasks.

---

## 1. Problem

The framework has accumulated several frontend-adjacent concepts that look
similar but have different owners:

- `hex/web`: HTTP transport, middleware, `web.Static`, and
  `web/provider.PublicDir`.
- `hex/asset`: thin built-asset serving with a standard bundler manifest.
- `hex/view`: the template engine and preprocessor seam.
- `hex/site`: a Markdown documentation engine with themes, search, graph,
  stats, hooks, and a provider.
- `hex/gen`: reusable artifact generators for manpages and Lua stubs.
- `hex make frontend`: an opinionated app-frontend scaffold.
- `docs/wiki`: hex's own documentation project — content, theme, frontend,
  CI build, release archive.
- `docs/man`: generated manpage sources, rendered to roff at release.

The visible symptoms are:

1. Two static servers: `web.Static`, `web/provider.PublicDir`, and
   `asset.Assets` overlap.
2. Two asset URL conventions: the app scaffold uses `/css`, `/js`, `/vendor`;
   the docs site uses `/assets`.
3. `public/` means both source and output depending on the frontend mode.
4. The scaffold serves `public/` from the OS filesystem and does not use
   `hex/asset`; docs/site does.
5. Docs templates and content live in a repo-level docs project rather than
   being owned by the app that generates the docs.
6. Jade is supported by `view` and `site` but not by the generator, and the
   current per-file preprocessor cannot resolve includes/extends.
7. Generated reference documentation (decision-22) has no site source seam
   yet, and site special pages (stats, future API/code) are ad hoc.

The goal is not to make `site` aware of `web/views` or `public`. It is to give
each role an explicit contract and make docs an artifact of the app, like
manpages.

---

## 2. Goals

- One clear ownership model: **source**, **derived reference**, **artifact**.
- One built-asset contract, shared by app frontends and docs frontends.
- One template contract, shared by app views and site themes.
- Docs source owned by the app, not by the framework, with hex's own docs
  source living in the hex app.
- Generated reference pages derived from an app manifest, never hand-edited.
- A docs pipeline that works for hex and for consumer apps.
- Jade as an opt-in template dialect on the same contracts, not a separate
  frontend stack.
- Preserve decision-11: the framework embeds no content, theme, CSS, or JS.

## 3. Non-goals

- Making `site` read `web/views`, `public`, or app-specific directories.
- A framework-owned default theme or frontend bundle.
- Replacing `html/template` as the default view engine.
- Full Pug 3 compatibility or a JavaScript expression engine.
- A second docs renderer beside `hex/site`.
- A code-reference implementation in the first pass (decision-23 is later).
- Publishing a hosted docs site in this work.

---

## 4. Principles

1. **Mechanism vs. application.** `hex/view`, `hex/asset`, `hex/site`, and
   `hex/gen` are mechanisms. Content, themes, frontends, and docs are
   application-owned.
2. **Source, derived, artifact.** Hand-authored source is not the rendered
   artifact; generated reference is not hand-authored source.
3. **One serving contract for built output.** `asset.Assets` serves built
   frontend output. `web.Static` remains for arbitrary/embedded files and SPA
   fallback.
4. **One template contract.** `view` renders both app views and site themes;
   site themes are a view bundle, not a second engine.
5. **Renderers over one app surface.** Manpages, docs reference pages,
   OpenAPI specs, and later code pages are renderers of the same app surface.
6. **Consumer parity.** If hex can generate its docs, a consumer app can
   generate equivalent docs for its own surface.
7. **No hidden generation.** Generated reference entries are marked and
   reproducible; drift is detectable.
8. **No framework defaults that consumers cannot own.** Scaffold a theme,
   then the app owns it.

---

## 5. Ownership model

### 5.1 Source

Source is hand-authored and app-owned:

- hand-written guides, concepts, reference prose;
- the docs theme/templates;
- the docs frontend source (`resources/`, `package.json`, build config);
- the app frontend source;
- manpage intros/footers (embedded in `cmd/hex` today).

For hex itself, the app is `cmd/hex`. For a consumer, it is their binary.

### 5.2 Derived reference

Derived from the app's surface:

- CLI command tree (and flags/help/examples);
- Lua modules/functions/types/records;
- OpenAPI operations/schemas;
- later, Go symbols and references.

This becomes generated site entries — Markdown or structured data — with
deterministic slugs and links. It is never hand-maintained.

### 5.3 Artifact

Built from source + derived reference:

- rendered manpage roff;
- rendered docs HTML and copied assets;
- OpenAPI JSON/YAML;
- release archives.

Artifacts are not source and are not edited.

### 5.4 Manpage analogy

| Layer | Manpage | Docs |
|---|---|---|
| Source | Cobra tree + embedded intro | app surface + prose + theme + frontend source |
| Derived | `hex.1.md`, `hex.3.md` | generated reference entries |
| Artifact | roff at release | static site artifact at release |

The docs site already builds an artifact in CI and attaches it to releases.
What is missing is app-owned docs source plus the derived-reference pipeline.

---

## 6. Target contracts

| Contract | Owns | Does not own |
|---|---|---|
| `web` | HTTP transport, middleware, arbitrary static/SPA mounting | built-asset semantics, docs, templates |
| `asset` | built frontend FS, URL resolution, manifest, cache, MIME | template rendering, content |
| `view` | template sets, extensions/preprocessors, funcs, data files, dialect, Render/Partial | HTTP, asset serving, site content |
| `site` | content sources, generated entries, special pages, indexes, graph/search/lexicon, renderer | app views, framework themes, frontend build |
| `theme` | a site view bundle: templates, theme assets, tokens, funcs | content, frontend build |
| `gen` | derived artifacts from app surface | serving, rendering, theme |
| `cmd/hex` | hex's own app: commands, docs source, embedded intros | framework mechanism |

### 6.1 Container bindings

A shared binding story makes an app and a docs site composable:

```text
"http"     *web.Server
"view"     *view.Engine
"assets"   *asset.Assets
"site"     *site.Site
```

Open question: whether `site/provider` should require an explicit `Assets`
field, resolve `"assets"`, or both (explicit wins).

### 6.2 Site sources

`site` currently takes one `Source fs.FS` of Markdown. Decision-22 needs one
of:

- **merged source FS first:** generated Markdown is merged with hand-written
  content before `site.Build`; normal entries, search/graph/lexicon all work;
- **virtual entries:** `site` accepts an entry source interface; generated
  entries never touch disk.

Recommendation: start with the merged FS (smallest engine change, preserves
all current behavior), add a source seam/virtual entries only when live or
consumer-generated manifests demand it.

### 6.3 Special pages

Stats is the precedent: a provider-owned route rendered by a theme template,
with no Markdown entry. The API tab (decision-17) and later code pages need a
general special-page contract:

- stable page name (`stats`, `api`, `code`);
- payload/model;
- route and static-build output;
- optional theme template (absent page = feature hidden/404);
- exclusion from content indexes unless deliberately included.

This is a site-engine concern, not a frontend-generator concern.

---

## 7. Recommended layout and URLs

These are proposals, not accepted decisions.

### 7.1 App

```text
myapp/
├── app/
├── web/views/                 # app templates
├── resources/                 # frontend source
├── public/                    # built output
├── package.json
└── vite.config.js
```

### 7.2 Hex's own docs

```text
cmd/hex/
├── docs/                      # app-owned docs source (location TBD)
│   ├── content/
│   ├── theme/
│   └── frontend/
└── ...
```

or a top-level app-owned `docs/` source tree. The source may be embedded in
`cmd/hex` or read from disk; that is an open question. It is not framework
code and must not live inside `hex/site`.

### 7.3 Consumer docs

```text
myapp/
├── docs/
│   ├── content/
│   ├── theme/
│   └── frontend/
└── ...
```

`hex make docs` can scaffold this once; the app owns it thereafter.

### 7.4 URLs

```text
/assets/*     built frontend output (hashed in production)
/*            favicon, robots.txt, uploads, SPA fallback
```

This implies moving the app scaffold from `/css`, `/js`, `/vendor` to
`/assets/` and using `asset()` in templates. It is a breaking change, but hex
is pre-1.0. The alternative is two permanent conventions.

`public/` should always be generated output. In plain-JS mode, source should
live under `resources/` and be copied/bundled into `public/`.

---

## 8. Command model (open)

Existing commands:

```text
hex gen man
hex gen lua
hex site serve
hex site build
hex make frontend
```

Candidate additions:

```text
hex make docs              # scaffold an app-owned docs source/theme/frontend
hex gen docs               # generate reference entries/artifact from app surface
hex gen openapi            # eject OpenAPI JSON/YAML
```

Possible composition:

```text
app surface ──> introspect manifest ──┬──> gen man
                                      ├──> gen docs (reference entries)
                                      ├──> gen openapi
                                      └──> later code index

docs source + generated entries ──> site build/serve ──> artifact
```

Open questions:

- Does `gen docs` emit reference source only, or the full site artifact?
- Is there a separate `hex docs build` orchestration command, or does
  `gen docs` call `site build`?
- Is generated reference Markdown committed with a drift gate (manpage style)
  or built only in CI/release?
- Does `hex gen docs` work from an installed binary, or only in-repo/CI?
- How do consumer apps mount the visible `gen` group and their docs source?

---

## 9. Introspection pipeline

Decision-22 (proposed) defines the manifest direction; decision-23 (proposed)
adds code reference later.

### 9.1 Manifest inputs

- CLI: Cobra command tree, flags, args, examples, hidden/internal filtering.
- Lua: module descriptors, params/returns, records, LuaDoc.
- OpenAPI: after m-7 (Echo v5/Huma), operations and schemas.
- Code: later, via Go packages/types/doc analysis.

### 9.2 Generated entries

Deterministic slugs, e.g.:

```text
/reference/cli/make-lua/
/reference/lua/cache/get/
/reference/api/operations/list-users/
/code/<package>/<symbol>/        # later
```

Entries carry summaries, aliases, tags, wikilinks and participate in
search/graph/backlinks/lexicon/static export.

### 9.3 Consumer parity

The same collectors and renderers must work for a consumer app's CLI, Lua
catalogue and OpenAPI document. `hex/gen` already models this with explicit
inputs and a framework catalogue; `gen docs` should follow the same pattern.

### 9.4 Drift and versioning

- Generated reference must be reproducible.
- If committed, a regenerate-and-diff gate is required.
- If built in CI, the artifact job is the gate.
- Versioned docs across releases are an open question.

---

## 10. Jade/Pug integration

The fork's `../jade/PLAN.md` is the authoritative design for the compiler.
Hex-side implications:

- `jade.New(fsys)` provides FS-aware includes/extends; keep
  `Preprocess(name, source)` working.
- `view/jade` remains a thin adapter; expose an FS-aware constructor such as
  `viewjade.New(fsys)` and keep the package-level `Preprocess` for callers
  without includes.
- `site/render` constructs the compiler over `theme.Templates()` so theme
  overlays resolve includes consistently.
- If `view.Preprocessor` is insufficient, prefer an FS-aware constructor or a
  small `Loader` option in `hex/view`, not a fork-specific hack.
- `view` owns template discovery, caching, funcs, data files
  (`data.lua`/`.tl`/`.fnl`) and future dialect selection; the fork owns Pug
  parsing/emission.
- `html/template` stays the default (decision-9). Jade remains opt-in until
  loops, includes, and theme tests pass.
- The generator gains `--templating jade` only after the fork's compiler and
  the HTMX/Alpine/Tailwind attribute fixture pass. It uses the same
  `web/views` layout and asset contract as gohtml.
- Converting `docs/wiki/theme` to Jade is optional showcase work in TASK-61,
  not a prerequisite.
- A base/`extends` target is also loaded as a template by `view`; the plan
  needs a convention for include/base files versus page templates to avoid
  duplicate definitions.

---

## 11. Concrete examples

Illustrative only.

### 11.1 Normal app

```text
myapp/
├── web/views/{layouts,pages}
├── resources/{css,js}
├── public/
├── app/provider/{web,assets,view}.go
└── package.json
```

```go
provider.Web(),       // "http"
provider.Assets(),    // "assets", mounts /assets/*
provider.View(),      // "view", injects asset()
```

```html
<link rel="stylesheet" href="{{ asset "css/app.css" }}">
```

```text
/assets/css/app-8f3a1c.css
```

### 11.2 Same app with Jade

```bash
hex make frontend --templating jade --ts
```

```pug
//- web/views/layouts/main.jade
doctype html
html(lang="en")
  head
    link(rel="stylesheet" href=asset("css/app.css"))
  body
    block content
```

Same assets, same `/assets` URLs, same provider wiring.

### 11.3 Docs site

```text
docs/
├── content/
├── theme/
├── frontend/
└── public/
```

```bash
hex gen docs
hex site serve docs/content
hex site build docs/content --out dist/docs
```

```text
dist/docs/
├── index.html
├── guides/...
├── reference/cli/make-lua/index.html
├── reference/lua/cache/get/index.html
├── api/index.html
├── assets/
├── search-index.json
└── graph.json
```

### 11.4 App + docs in one binary

```go
provider.Web(),
provider.Assets(),    // shared "assets"
provider.View(),      // app views

siteprovider.Provider{
    Source: docs.Content,
    Theme:  docs.Theme,
    Assets: assets,     // or resolve "assets"
    Prefix: "/docs/",   // prerequisite for coexistence
},
```

If route prefixing is not ready, use separate `cmd/app` and `cmd/docs`
binaries. Same contracts, different deployment.

---

## 12. Existing work

| Area | State | Relevance |
|---|---|---|
| `hex/site` engine | m-3 29/32; content, themes, renderer, search, graph, stats, hooks, Lua, provider, static export | Renderer for generated entries and special pages |
| Docs content | m-9 22/23; reference + guides complete; VHS only remains | Source to re-home and keep |
| Docs site project | TASK-68/69/79 done; CI builds `dist/wiki`, release archive | Artifact pipeline already exists |
| `hex/gen` | TASK-119/129; reusable `gen man`/`gen lua`, app catalogue, drift gates | Direct precedent for `gen docs` |
| `hex/asset` | TASK-64; thin FS serving, Vite manifest; site uses it, scaffold does not | Shared built-asset contract |
| `hex/view` | Engine + preprocessors; site themes and app views both use it | Shared template contract |
| Frontend generator | TASK-65/66; init/make, pnpm, JS/TS, Tailwind/Alpine/htmx | App preset; no docs/Jade |
| Jade | TASK-114 done in `../jade`; TASK-61 adoption and TASK-85 generator option remain in hex; `../jade/PLAN.md` | Opt-in dialect; FS-aware adapter needed |
| Introspection | decision-22/23 proposed; no code, package or tasks | Main missing generator layer |
| API/OpenAPI | m-7 TASK-98/99/100; not started | API tab/spec artifact later |
| Site extras | TASK-89/90/154 | Related engine work, outside this pipeline |

### 12.1 Gaps

- `hex/introspect` or equivalent manifest.
- `hex/gen docs` and `hex gen openapi`.
- `hex make docs`.
- App-owned hex docs source; docs/wiki source still lives as a repo project.
- Site content-source seam and general special-page registry.
- Canonical app asset binding and `PublicDir` replacement.
- FS-aware Jade adapter and generator option.
- Consumer docs artifact command and tests.
- Code-reference layer (deliberately later).

---

## 13. Proposed milestone map

No milestone or task is created by this document.

Suggested new milestone:

```text
m-11 — Frontend & docs artifacts
```

Epic-level map for grooming:

### A. Record design and decisions

- Write this document.
- Create proposed decisions: docs source/artifact, frontend contract.
- Amend decision-22 with the artifact/source boundary and link here.
- Update decision-11 with the app-owned docs-source consequence.
- Update `doc-1` after acceptance.

### B. Frontend contract

- Canonical `resources/` → `public/` → `/assets/`.
- `asset` binding and `view` asset funcs.
- Scaffold uses `asset`; `PublicDir` deprecated/dev-only.
- Update examples, docs, tests.

### C. Docs source ownership

- Move hex's own docs source under the app (`cmd/hex/docs` or agreed).
- Decide embed vs on-disk.
- `hex make docs` scaffolds consumer docs source/theme/frontend.
- Keep the framework content/theme/asset-free.

### D. Generated docs artifacts

- `gen docs` merges manifest entries with hand content.
- `gen openapi` artifact.
- `site build` remains renderer/exporter.
- Drift/CI policy.

### E. Introspection

- `hex/introspect` manifest: CLI first, Lua, OpenAPI after m-7.
- Site source seam: merged FS first; virtual entries later if needed.
- Special pages: API tab, later code.

### F. Jade

- Keep in m-3/fork backlog.
- Hex adapter after fork Phase 1.
- Generator option after adapter + attribute tests.
- Default stays gohtml unless explicitly changed.

### G. API docs tab

- Keep in m-7 (TASK-100), aligned with special pages/spec artifact.

---

## 14. Grooming agenda

Settle these before creating tasks:

1. **Docs source location/embedding**
   - `cmd/hex/docs` embedded, or a top-level app-owned `docs/` tree on disk?
   - Must `hex gen docs` work from an installed binary, or only in-repo/CI?

2. **Generated reference policy**
   - Build-time only, or committed generated Markdown with a drift gate?
   - Is the manifest committed?

3. **Command shape**
   - `hex gen docs` vs `hex docs build`;
   - does `gen docs` emit source, a full artifact, or both;
   - how it composes with `site build/serve`.

4. **Site source model**
   - merged generated FS first vs virtual entries;
   - special-page declaration and theme rendering.

5. **Theme ownership**
   - app-owned and scaffolded via `hex make docs`;
   - confirm no framework default theme (decision-11).

6. **Frontend contract**
   - canonical `/assets/`, `public` output-only;
   - `PublicDir` fate;
   - `"assets"` binding and site fallback.

7. **Jade**
   - `viewjade.New(fsys)`/loader shape;
   - theme overlay include resolution;
   - generator option timing;
   - whether docs theme conversion is required.

8. **Task reconciliation**
   - new tasks vs notes on TASK-68/69/79;
   - TASK-61/85 scope updates;
   - TASK-100 integration;
   - milestone assignment.

---

## 15. Suggested sequence

1. Write this document and proposed decisions — no code.
2. Groom into epics/tasks; reconcile existing tickets.
3. Frontend contract — independent, can land first.
4. Docs source ownership + `make docs` — before generated reference.
5. `gen docs` + introspection — CLI first; Lua/OpenAPI after m-7/m-8.
6. Site source/special pages — alongside introspection; API tab in m-7.
7. Jade adoption — external fork Phase 1, then hex adapter, then generator.
8. Code reference — after decision-22 is implemented and proven.

---

## 16. References

### Decisions

- decision-7 — zine rolled into hex; framework becomes a docs generator.
- decision-9 — theme rendering via `hex/view`; default theme stays
  html/template; Jade supported.
- decision-11 — frontend is generator scaffolding; hex embeds nothing.
- decision-17 — Huma/OpenAPI; custom API docs tab.
- decision-22 — generated reference docs from introspection (proposed).
- decision-23 — code reference/intelligence (proposed).

### ADRs

- ADR-0022 — site engine in the framework.
- ADR-0023 — frontend is generator scaffolding; `hex/asset` is thin.

### Tasks

- TASK-68/69/79 — docs/wiki project, CI, release artifact.
- TASK-64/65/66 — asset, frontend generator, init frontend.
- TASK-85 — generator option matrix (Jade icebox).
- TASK-98/99/100 — Echo v5, Huma/OpenAPI, API tab.
- TASK-114/61 — Jade fork and hex adoption.
- TASK-119/129 — `hex/gen` library and consumer catalogue.
- TASK-89/90/154 — site feeds/sitemap, request hooks, redirects.

### Plans

- `../jade/PLAN.md` — Pug/Jade compiler plan, FS-aware compiler, data files,
  expression dialect, Lua staging.
- `backlog/docs/doc-1 - Hex-Framework-Plan.md` — framework scope/package
  roster.
- `backlog/docs/doc-2 - Follow-ups-and-Ideas.md` — deferred items.
