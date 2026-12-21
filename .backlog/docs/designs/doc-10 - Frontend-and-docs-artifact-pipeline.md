---
id: doc-10
title: Frontend and docs artifact pipeline
type: other
created_date: '2026-12-08T22:33:00Z'
---

# Frontend and docs artifact pipeline

**Status:** implemented — ADR-0023 and ADR-0028 are binding, and the pipeline landed via TASK-158–181 (`hex gen docs` is the single app-facing docs command; `just docs-site`/`example-site` build both sites). This document is the design record.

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
5. Docs source is split from the generated artifact: content/theme/frontend
   live in a repo-level project rather than next to the app's generated
   manpages and reference pipeline.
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

## 4.1 Owner-aligned direction (2026-12-08)

The following planning choices are settled for the first frontend slice. They
do not authorize implementation or settle the remaining site-binding/Jade work.

- Built frontend URLs are under `/assets/`; `/` remains the hand-authored
  public root (favicon, robots, uploads, SPA fallback).
- All build output lives under the application's `dist/`:
  `dist/web/` for the app frontend, `dist/wiki/` for the complete docs artifact.
- App frontend source is collocated under `web/`:
  `web/views/`, `web/resources/`, `web/public/`, with `package.json` and the
  build config beside them.
- Docs source is collocated under `docs/wiki/` next to `docs/man/`:
  `content/`, `theme/`, `resources/`, `package.json` and the build config.
  `docs/wiki/public` disappears as an intermediate output.
- `public/` is hand-authored source served at `/`; it is not build output.
- `asset` accepts a disk-backed `Source`; generated apps must not hardcode
  `os.DirFS`. `hex/disk` provides the configured storage; an `fs.FS` adapter
  remains for embedded assets and theme files.
- `asset.URL` is deterministic: an optional `URLBase` prepended to the
  `/assets` prefix, with no implicit `disk.URL` fallback. A CDN/S3 base is an
  explicit deployment setting; disk remains the read/serve source.
- `web/provider` mounts the configured asset set at `/assets`, binds
  `"assets"`, and no longer owns `PublicDir`.
- `web.Static` remains for hand-authored `web/public` files and SPA fallback.
- Stable asset paths come first. Logical-key Vite manifest resolution and
  immutable hashing are a later `asset` feature.
- `site/provider` resolves an optional `"assets"` binding, unions theme assets,
  and lets the project frontend override theme files consistently in serve and
  build. An explicit `Assets` field wins.
- Embedding the docs theme/frontend in the app binary is deferred. Docs
  source/theme remain app-owned under `docs/wiki/`; the `gen docs` interface
  does not depend on how they are embedded.
- The app-facing docs command is `hex gen docs`, producing the full static
  artifact. It supports `--serve` and `--watch` for parity with the retired
  `hex site` commands. The `hex/site` library and provider remain.
- `hex site serve`/`hex site build` are retired as a generic CLI surface.

## 4.2 Unified view/docs pipeline (ADR-0028, 2026-12-15)

The page, Markdown, frontmatter, theme-bundle, and docs-export contract was
settled in [`ADR-0028`](../../../docs/adr/0028-unified-view-docs-pipeline.md)
(TASK-176), which supersedes ADR-0019:

- `hex/view` owns the one `Page` model, the two-phase page loader, the one
  strict frontmatter parser and goldmark builder, `.md` as a first-class page,
  and the single template/theme-bundle construction seam. `hex/view/md` and
  `hex/content` become compatibility facades over it.
- `hex/site` is the docs profile over view pages: sections, entries, wikilinks,
  callouts, backlinks, tags, lexicon, stats, graph, search, redirects, theme
  rendering, the decision-14 hook catalogue, and Lua `:::block` extensions,
  all mapped onto the view page stages. `gen docs` defaults are CLI
  convenience, never pipeline layout rules; the pipeline contains no `docs/`
  special cases and `docs/man` remains `gen man` output only.
- `.md` pages do not evaluate `html/template` actions by default, so literal
  `{{` in Markdown code and examples stays literal. App `.md` pages opt into
  template expressions explicitly at engine/loader level; the docs profile
  never opts in, and legacy `view/md.Preprocess` remains an action-evaluating
  compatibility adapter.
- Frontmatter is strictly parsed when present (unterminated fence, malformed
  YAML, or non-mapping root is a scan error naming the file) while unknown
  keys remain untyped `Meta`/`Extra`. Shared Markdown defaults are GFM,
  footnotes, typographer, linkify, class-based chroma highlighting, and auto
  heading IDs on; `Unsafe` and `WithAttribute` off unless opted in.
- Template data stays `any` at `view.Render`/`Partial` with no reflection.
  Script values merge only into `map[string]any` roots; the site renderer
  builds that map root explicitly with keys mirroring its existing view-model
  fields so theme templates stay field-compatible.
- Themes are view bundles over the merged overlay FS; `site/theme` supplies
  the site tokens and standard page names. `hex/asset` owns asset URLs and the
  default prefix; providers/export resolve asset precedence once and inject
  the `asset` func into the bundle.
- Hooks and blocks run in the same ordered stages for served, previewed, and
  exported builds. `gen docs` static export and `--serve` preview share one
  docs-profile builder (including `site.toml` markdown/search overrides and
  script-loaded hooks/blocks), so served and exported output cannot drift.
- m-13 implements this sequence (TASK-177 → 178/179 → 180 → 181) before m-12.
  m-12 remains directory-scoped Lua template scripts only and wires into the
  view bundle seam later; see [`doc-11`](doc-11%20-%20Lua-template-scripts-and-directory-scopes.md).

---

## 5. Ownership model

### 5.1 Source

Source is hand-authored and app-owned:

- hand-written guides, concepts, reference prose;
- the docs theme/templates;
- the docs frontend source (`docs/wiki/resources/`, `package.json`, build
  config);
- the app frontend source (`web/resources/`, `public/`, `package.json`, build
  config);
- manpage intros/footers (embedded in `cmd/hex` today) and generated manpage
  sources under `docs/man/`.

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

Updated by [`ADR-0028`](../../../docs/adr/0028-unified-view-docs-pipeline.md): the
page and docs pipeline is unified, and `content` is only a compatibility
facade rather than a second pipeline owner.

| Contract | Owns | Does not own |
|---|---|---|
| `web` | HTTP transport, middleware, mounting the configured asset set, arbitrary static/SPA files | asset source/storage, docs, templates |
| `asset` | built frontend `Source` (disk or FS), URL resolution, default prefix, manifest, cache, MIME | template rendering, content, disk configuration |
| `view` | Page model and page loader, Markdown/frontmatter pipeline and goldmark builder, template sets/bundle construction, extensions/preprocessors, funcs, template scripts/scopes (m-12), Render/Partial | HTTP, asset storage/serving, docs semantics and indexes |
| `content` | opinion-free compatibility facade over the view page loader; `Unmarshal` | an independent Markdown or frontmatter pipeline |
| `site` | docs profile over view pages: sections/entries, wikilinks/callouts, decision-14 hook catalogue and Lua blocks on view page stages, indexes/graph/search/lexicon/stats/redirects, theme renderer, static export/preview | the view page/Markdown/frontmatter pipeline, framework themes, frontend build |
| `theme` | a site theme definition (templates, theme assets, tokens, funcs) adapted into a view bundle | content, frontend build, engine construction |
| `gen` | derived artifacts from app surface; `gen docs` CLI defaults are convenience only | serving, rendering, theme, pipeline layout rules |
| `cmd/hex` | hex's own app: commands, embedded intros | framework mechanism, docs source |

### 6.1 Container bindings

A shared binding story makes an app and a docs site composable:

```text
"http"     *web.Server
"view"     *view.Engine
"assets"   *asset.Assets
"site"     *site.Site
```

`web/provider` owns mounting the `"assets"` binding. Per ADR-0027 and
ADR-0028, `site/provider` and docs export resolve the asset set once: explicit
`Assets`/`AssetsDir` first, then the shared `"assets"` binding or configured
assets directory, then theme assets alone, with project files overriding
same-named theme files. The resolved set's prefix (else an explicit prefix,
else `asset.DefaultPrefix`) feeds the shared view bundle; `site/render` no
longer hard-codes an `/assets/` fallback. Both `view/provider` and
`site/render` construct the view engine through the one bundle seam.

### 6.2 Site sources

`site` consumes view pages loaded from one `Source fs.FS` (view owns the
Markdown/frontmatter pipeline, ADR-0028). Decision-22 needs one of:

- **merged source FS first:** generated Markdown is merged with hand-written
  content before `site.Build`; normal entries, search/graph/lexicon all work;
- **virtual entries:** `site` accepts an entry source interface; generated
  entries never touch disk.

Recommendation: start with the merged FS (smallest engine change, preserves
all current behavior), add a source seam/virtual entries only when live or
consumer-generated manifests demand it.

### 6.3 Special pages

Stats is the precedent: a provider-owned route rendered by a theme template,
with no Markdown entry. The API tab (decision-29, ADR-0029/0030) and later code pages need a
general special-page contract:

- stable page name (`stats`, `api`, `code`);
- payload/model;
- route and static-build output;
- optional theme template (absent page = feature hidden/404);
- exclusion from content indexes unless deliberately included.

This is a site-engine concern, not a frontend-generator concern.

### 6.4 Asset source

`asset` should not read an OS path directly. It accepts a narrow read source:

```go
type Source interface {
    Get(ctx context.Context, path string) ([]byte, error)
    Reader(ctx context.Context, path string) (io.ReadCloser, error)
    Size(ctx context.Context, path string) (int64, error)
    LastModified(ctx context.Context, path string) (time.Time, error)
}
```

`disk.Disk` satisfies this read subset. An `fs.FS` adapter covers embedded
assets and theme files. `hex/disk/provider` owns disk configuration; `asset`
owns serving, manifest lookup and URL mapping. Generated apps resolve a
configured disk (for example `dist/web`) through the container instead of
calling `os.DirFS`.

---

## 7. Agreed layout and URLs

These are owner-aligned planning choices, not implementation authorization.
They are project source/output conventions, not pipeline requirements
(ADR-0028): the docs pipeline accepts any directory or FS.

### 7.1 App

```text
myapp/
├── web/
│   ├── views/
│   ├── resources/             # CSS/JS/TS source
│   ├── public/                # hand-authored static served at /
│   ├── package.json
│   └── vite.config.js
├── dist/
│   └── web/                   # generated frontend served at /assets
├── app/
└── docs/                      # optional docs project
```

### 7.2 Hex's own docs

```text
docs/
├── man/                       # generated manpage sources
└── wiki/
    ├── content/               # hand-written content
    ├── theme/                 # templates + theme assets
    ├── resources/             # docs frontend source
    ├── package.json
    └── vite.config.js

dist/
└── wiki/                      # complete docs artifact
```

The docs source stays next to `docs/man/`; it is not moved into `cmd/hex`.
A consumer app uses the same `docs/wiki/` layout.

### 7.3 URLs

```text
/assets/*     built frontend output (stable paths first)
/*            hand-authored public files, favicon, robots, uploads, SPA fallback
```

The app scaffold moves from `/css`, `/js`, `/vendor` to `/assets/` and uses
`asset()` in templates. It is a breaking change, but hex is pre-1.0.

### 7.4 Build flow

- App: `web/resources` → `dist/web`; `dist/web` is the disk source for
  `asset`; `web/public` is served at `/` by `web.Static`.
- Docs: `docs/wiki/resources` builds directly to `dist/wiki/assets`;
  `hex gen docs` writes HTML/JSON into `dist/wiki` while preserving `assets/`.
  Theme assets are copied by the docs generator.
- There is no `docs/wiki/public` or `dist/wiki-assets` intermediate.
- `dist/` is entirely generated and gitignored. A plain app has `dist/web`;
  a docs project adds `dist/wiki`.

---

## 8. Command model

Target commands:

```text
hex gen man
hex gen lua
hex gen docs --out dist/wiki
hex gen docs --serve
hex gen docs --serve --watch
hex make docs
hex make frontend
hex gen openapi                 # later
```

`gen docs` is the app-facing docs artifact command:

- hidden in the hex CLI, visible in consumer apps, like the rest of `gen`;
- reads the app's `docs/wiki/` source (or embedded equivalent);
- generates reference entries, runs the site renderer, writes `dist/wiki`;
- supports `--serve`/`--watch` for the live preview previously provided by
  `hex site serve`.

`hex site serve`/`hex site build` are retired. `hex/site` remains the library
and optional provider used by `gen docs` and by apps that serve docs live.
There is no separate `hex docs build` command.

Composition:

```text
app surface ──> introspect manifest ──┬──> gen man
                                      ├──> gen docs (full static artifact)
                                      ├──> gen openapi
                                      └──> later code index

docs source + generated entries ──> gen docs ──> dist/wiki
```

Settled:

- generated reference is build-time only; nothing generated is committed;
- `gen docs` emits the full static artifact, not just reference source;
- docs output is `dist/wiki`; there is no docs frontend intermediate;
- `gen docs` preserves `dist/wiki/assets`, ideally via temp-and-swap.

Still open for implementation:

- exact manifest shape and consumer-app configuration for `gen docs`;
- whether `gen docs` works from an installed binary or only in-repo/CI;
- how examples/wiki and docs-only projects use the app-facing command;
- migration/removal timing for `hex site serve|build` and their manpages.

---

## 9. Introspection pipeline

Decision-22 (proposed) defines the manifest direction; decision-23 (proposed)
adds code reference later.

### 9.1 Manifest inputs

- CLI: Cobra command tree, flags, args, examples, hidden/internal filtering.
- Lua: module descriptors, params/returns, records, LuaDoc.
- OpenAPI: after the model HTTP adapter (Echo v5 + programmatic OpenAPI 3.1), operations and schemas.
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
- `site/render` consumes the theme as a view bundle over the merged overlay
  FS so theme overlays resolve includes and scripts consistently through the
  one engine construction path shared with `view/provider` (ADR-0028).
- If `view.Preprocessor` is insufficient, prefer an FS-aware constructor or a
  small `Loader` option in `hex/view`, not a fork-specific hack.
- `view` owns template discovery, caching, funcs, bundle construction, and
  template scripts (any `.lua`/`.tl`/`.fnl`; top-level globals exposed,
  `local` private); the fork owns Pug parsing/emission.
- `.md` pages are content pages by default: literal `{{` remains literal and
  template expressions require the explicit view opt-in settled in ADR-0028.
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
- Lua/Teal/Fennel template scripts, directory scopes, map-first data, and the
  no-component-registry decision are recorded in
  [`doc-11`](doc-11 - Lua-template-scripts-and-directory-scopes.md).

---

## 11. Concrete examples

Illustrative only.

### 11.1 Normal app

```text
myapp/
├── web/
│   ├── views/{layouts,pages}
│   ├── resources/{css,js}
│   ├── public/
│   ├── package.json
│   └── vite.config.js
├── dist/web/
└── app/provider/{web,view}.go
```

```go
provider.Web(),       // "http", mounts /assets from the configured disk
provider.View(),      // "view", injects asset()
```

```html
<link rel="stylesheet" href="{{ asset "css/app.css" }}">
```

```text
/assets/css/app.css
```

The web provider resolves the configured asset source; it does not call
`os.DirFS` in application code.

### 11.2 Same app with Jade

```bash
hex make frontend --templating jade --ts
```

```pug
//- web/views/layouts/main.pug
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
├── man/
└── wiki/
    ├── content/
    ├── theme/
    ├── resources/
    └── package.json
```

```bash
# docs frontend build (Vite/Tailwind; build-time only)
pnpm --dir docs/wiki run build       # emits dist/wiki/assets

# full artifact, like gen man but for the docs site
hex gen docs --out dist/wiki

# live preview parity with the retired `hex site serve`
hex gen docs --serve
hex gen docs --serve --watch
```

```text
dist/wiki/
├── index.html
├── guides/...
├── reference/cli/make-lua/index.html
├── reference/lua/cache/get/index.html
├── api/index.html
├── assets/
├── search-index.json
└── graph.json
```

`gen docs` preserves `dist/wiki/assets`; there is no intermediate docs
frontend directory. It builds to a temporary tree and swaps the result in.

### 11.4 App + docs in one binary

```go
provider.Web(),       // one HTTP server, one /assets mount
provider.View(),      // app views

siteprovider.Provider{
    Source: docs.Content,
    Theme:  docs.Theme,
    Assets: assets,     // explicit; "assets" fallback is a later design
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
| Frontend generator | TASK-65/66/85; init/make, pnpm, JS/TS, Tailwind/Alpine/htmx, Jade/Pug templating | App preset |
| Jade | TASK-114/61/85 complete; `github.com/jordanbrauer/jade` v0.2.0 adopted, generator `--templating jade` supported | Opt-in dialect; FS-aware adapter |
| Introspection | decision-22/23 proposed; no code, package or tasks | Main missing generator layer |
| API/OpenAPI | m-7 TASK-98/99/100; not started | API tab/spec artifact later |
| Site extras | TASK-89/90/154 | Related engine work, outside this pipeline |

### 12.1 Gaps

- `hex/introspect` or equivalent manifest.
- `hex/gen docs` and `hex gen openapi`.
- `hex make docs`.
- App-owned docs artifact generation; docs source is collocated at
  `docs/wiki/`.
- Site content-source seam and general special-page registry.
- Disk-backed `asset.Source`, `web/provider` asset mounting, and `PublicDir`
  removal.
- `site build` merge/preserve behavior for `dist/wiki/assets`.
- FS-aware Jade adapter and generator option.
- Consumer docs artifact command and tests.
- Code-reference layer (deliberately later).

---

## 13. Milestone and task map

Created as **m-11 — Frontend assets & docs pipeline**:

| Task | Scope | Depends on |
|---|---|---|
| TASK-158 | `asset`: disk-backed `Source`, `fs.FS` adapter, deterministic `URLBase`/prefix resolution | — |
| TASK-159 | `web`: mount asset sets, bind `"assets"`, remove `PublicDir`; optional view asset funcs | TASK-158 |
| TASK-160 | Scaffolder: collocate `web/{views,resources,public}`, build `dist/web`, use `/assets` | TASK-159 |
| TASK-161 | Docs: collocate `docs/wiki` source, build `dist/wiki/assets`, remove `docs/wiki/public` | TASK-158 |
| TASK-162 | `site build`: preserve `dist/wiki/assets` with temp-and-swap | TASK-161 |
| TASK-163 | `gen docs`: full static artifact command | TASK-162 |
| TASK-164 | `gen docs --serve/--watch`; retire `hex site serve/build` | TASK-163, TASK-165 |
| TASK-165 | `site/provider`: resolve `"assets"` and union theme assets with consistent precedence | TASK-158, TASK-159 |
| TASK-166 | `hex make docs`: scaffold the consumer docs source layout | TASK-161 |

The unified view/docs pipeline is **m-13**, governed by
[`ADR-0028`](../../../docs/adr/0028-unified-view-docs-pipeline.md):

| Task | Scope | Depends on |
|---|---|---|
| TASK-176 | Record the unified view/docs pipeline contract (ADR-0028, doc-10/doc-11) | — |
| TASK-177 | `view`: first-class Markdown pages, Page model, shared frontmatter/Markdown pipeline | TASK-176 |
| TASK-178 | `content`/`site`: docs corpus from view pages, hooks/blocks on unified stages | TASK-177 |
| TASK-179 | `site`: themes and renderer as a view bundle, asset ownership, map-root data | TASK-177 |
| TASK-180 | `cli`/`docs`: `gen docs`, export, preview on the unified docs profile | TASK-178, TASK-179 |
| TASK-181 | docs: references, guides, CONTEXT/README, scaffolds | TASK-180 |

m-12 (Lua template scripts, doc-11) remains a separate workstream for
directory-scoped Lua scripts and lands after m-13.

Still later:

- `gen docs` reference entries from introspection (decision-22; CLI/Lua/OpenAPI
  after m-7/m-8).
- `gen openapi`.
- Jade adoption (TASK-61) and generator option (TASK-85) are complete.
- API docs tab (TASK-100).
- Code reference (decision-23).

---

## 14. Grooming agenda

The frontend/asset layout is owner-aligned. Remaining implementation details
for grooming:

1. **Asset source API**
   - Confirm the `asset.Source` method set and `fs.FS` adapter.
   - Confirm `URLBase`/prefix behavior and the generated `dist/web` disk config.
   - Decide the dev/prod embedded-FS path.

2. **Site asset union**
   - Implement the decided `"assets"` binding plus theme-union behavior.
   - Confirm frontend-over-theme precedence in both serve and build.

3. **Docs build merge**
   - Implement temp-and-swap for `dist/wiki`.
   - Define stale-page cleanup and failure behavior.

4. **`gen docs` shape**
   - Manifest shape and app configuration.
   - Whether installed binaries can run it.
   - `--serve`/`--watch` implementation and examples/wiki migration.
   - Removal timing for `hex site serve|build` and manpage updates.

5. **Site source model**
   - merged generated FS first vs virtual entries;
   - special-page declaration and theme rendering.

6. **Jade**
   - `viewjade.New(fsys)`/loader shape;
   - theme overlay include resolution;
   - generator option timing;
   - whether docs theme conversion is required.

7. **Task reconciliation**
   - new tasks vs notes on TASK-68/69/79;
   - TASK-61/85 scope updates;
   - TASK-100 integration;
   - milestone assignment.

---

## 15. Suggested sequence

1. Record the agreed frontend contract — no code.
2. Groom into epics/tasks; reconcile existing tickets.
3. Frontend asset slice: `asset.Source`, `URLBase`, disk config,
   `web/provider` mounting, collocated `web/` source, `dist/web`, stable paths.
4. Docs source/build slice: collocate `docs/wiki`, build to
   `dist/wiki/assets`, add `gen docs` temp-and-swap.
5. `gen docs` command: full artifact, `--serve`/`--watch`; retire the
   `hex site` CLI and update examples/manpages.
6. Site asset union/provider binding.
7. `gen docs` + introspection — CLI first; Lua/OpenAPI after m-7/m-8.
8. Jade adoption — external fork Phase 1, then hex adapter, then generator.
9. Code reference — after decision-22 is implemented and proven.

---

## 16. References

### Decisions

- decision-7 — zine rolled into hex; framework becomes a docs generator.
- decision-9 — theme rendering via `hex/view`; default theme stays
  html/template; Jade supported.
- decision-11 — frontend is generator scaffolding; hex embeds nothing.
- decision-17 — superseded: programmatic OpenAPI 3.1 over model actions; custom API docs tab.
- decision-22 — generated reference docs from introspection (proposed).
- decision-23 — code reference/intelligence (proposed).

### ADRs

- ADR-0019 — `hex/content` markdown loading (superseded by ADR-0028).
- ADR-0022 — site engine in the framework (amended by ADR-0028).
- ADR-0023 — frontend is generator scaffolding; `hex/asset` is thin.
- ADR-0028 — unified view/docs pipeline: view owns pages, site is a docs profile.

### Tasks

- TASK-68/69/79 — docs/wiki project, CI, release artifact.
- TASK-64/65/66 — asset, frontend generator, init frontend.
- TASK-85 — generator option matrix (Jade icebox).
- TASK-98/99/100 — Echo v5, model HTTP/OpenAPI adapter, API tab.
- TASK-114/61 — Jade fork and hex adoption.
- TASK-119/129 — `hex/gen` library and consumer catalogue.
- TASK-89/90/154 — site feeds/sitemap, request hooks, redirects.
- TASK-158…166 — frontend assets and docs artifact pipeline.
- TASK-176…181 — unified view/docs pipeline (m-13).

### Plans

- `../jade/PLAN.md` — Pug/Jade compiler plan, FS-aware compiler, template
  scripts, expression language, Lua staging.
- [`doc-11`](doc-11 - Lua-template-scripts-and-directory-scopes.md) — Lua
  template scripts, directory scopes, map-first data, component conventions;
  updated with the ADR-0028 contract and the m-12 boundary.
- `.backlog/docs/doc-1 - Hex-Framework-Plan.md` — framework scope/package
  roster.
- `.backlog/docs/doc-2 - Follow-ups-and-Ideas.md` — deferred items.
