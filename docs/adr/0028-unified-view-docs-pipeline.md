# ADR 0028 — Unified view/docs pipeline: view owns pages, site is a docs profile

- **Status:** Accepted
- **Packages:** `hex/view`, `hex/view/md`, `hex/content`, `hex/site`, `hex/site/render`, `hex/site/theme`, `hex/site/provider`, `hex/site/export`, `hex/site/preview`, `hex/site/hooks`, `hex/site/lua`, `hex/gen`
- **Supersedes:** ADR-0019 (frontmatter/Markdown owned by `hex/content`; `content` and `view/md` stay separate pipelines)
- **Amends:** ADR-0022's ownership line that content loading belongs to `hex/content` (the docs engine and its search/index ownership stand; the page/Markdown/frontmatter pipeline moved to `hex/view`)
- **Tracker:** milestone m-13, TASK-176; planning docs [`doc-10`](../../.backlog/docs/designs/doc-10%20-%20Frontend-and-docs-artifact-pipeline.md) and [`doc-11`](../../.backlog/docs/designs/doc-11%20-%20Lua-template-scripts-and-directory-scopes.md)

## Decision

We settled the target contract for the unified page and docs pipeline before
any code moved. `hex/view` is the one page, Markdown, frontmatter, template,
and theme-bundle pipeline. `hex/site` is a docs profile over view pages. The
docs pipeline is a mechanism, not a repository directory convention.

### Ownership

**`hex/view` owns the page and Markdown pipeline:**

- The single `Page` model: `Path`, `Slug`, untyped `Meta`, raw `Frontmatter`
  bytes, rendered `HTML`, `PlainText`, `TOC` headings, and `Modified`, with
  `.md` as a first-class page type alongside `.gotmpl`, `.html`, `.jade`, and
  `.pug`.
- The page loader with the two-phase `Scan` (frontmatter only) and `Render`
  (bodies: `HTML`, `PlainText`, `TOC` from one AST) seam, plus a one-shot
  `Load` convenience. Include filtering, slug derivation, duplicate-slug
  rejection, body transforms, and cross-file render context stay on that
  loader.
- One frontmatter parser and one goldmark builder shared by view pages, the
  `content` facade, and the site docs profile. `hex/view/md` is reduced to a
  compatibility adapter over this builder; `hex/content` is an opinion-free
  compatibility facade over the view page loader and keeps no independent
  Markdown or frontmatter implementation.
- Template and theme construction: the single `view.New`/bundle seam that
  both `view/provider` and `site/render` use for extensions,
  preprocessors, functions, asset-func injection, overlay FS resolution, and
  later per-scope template data. `view.Engine` keeps `Render`, `Partial`,
  `Lookup`, and echo renderer compatibility.
- Generic page-pipeline stage seams (scan/frontmatter, body source
  transform, Markdown render, artifact filters, page finalize/rendered) that
  profiles plug into. The exact exported callback shapes are TASK-177 work;
  this record fixes their order and ownership.

**`hex/site` owns the docs profile:**

- It consumes `view` pages and adds docs semantics only: sections, entries,
  typed frontmatter decoding (known fields plus `Extra`), wikilinks,
  callouts, relative-link rewriting, backlinks, tags, lexicon, stats, graph,
  search index, redirects, theme rendering, and special pages.
- It owns the docs hook catalogue and contexts (`site/hooks`, decision-14)
  and the Lua block extension (`site/lua`), mapped onto the view page stages.
- It owns docs export and preview (`site/export`, `site/preview`) and the
  docs profile behind `gen docs`; the CLI command itself lives in `hex/gen`.
  `gen docs` defaults such as `docs/wiki/content` and `dist/wiki` are
  convenience defaults, not pipeline rules: the pipeline
  accepts any content directory or `fs.FS`, theme, asset directory, script
  source, and output path. No pipeline code special-cases `docs/`,
  `docs/wiki`, `dist/wiki`, or `docs/man`.
- `site/theme` remains the docs theme definition (name, templates, assets,
  design tokens, funcs) and adapts into a `view` bundle; `site/render` keeps
  its page names (`index`, `entry`, `section`, `tag`, `tags`, `lexicon`,
  `stats`, `api`, `search`, `notfound`, `500`, `partials/search-results`) and
  `HasPage` contract.

`docs/man` remains exclusively `gen man` output. The docs pipeline neither
reads nor writes it, and this needed no path-specific exception in the
pipeline because manpages are simply not a content/profile input.

### `.md` template expressions

`.md` is a content page type by default, not an `html/template` action source:

- By default, the shared Markdown builder converts the body to HTML and
  derives `TOC` and `PlainText` from the same AST. That HTML is not re-parsed
  for `{{ ... }}` actions. Literal `{{` in Markdown code fences, inline code,
  examples, and prose remains literal. The docs profile always uses this
  default, so existing Markdown examples need no escaping or path exceptions.
- An app `.md` page can use template expressions only through an explicit
  engine/loader opt-in (working name `view.WithMarkdownTemplates()`; TASK-177
  fixes the final API). When enabled, post-Markdown HTML is parsed as an
  `html/template` source and `{{ ... }}` is an action; literal `{{` on an
  opted-in page is escaped with normal `html/template` escaping or kept on a
  non-opted-in page. The rule is engine/pipeline-level, never path-level, and
  the docs profile never opts in.
- `view/md.Preprocess` and `view/md.New` remain compatibility adapters: they
  use the shared strict frontmatter parser and safe Markdown defaults, convert
  Markdown to HTML, and feed it through `html/template` as today, so existing
  action-evaluating callers keep working. They do not retain the old
  `Unsafe`/`WithAttribute` defaults; callers relying on those opt in through
  the shared Markdown config. New code uses the first-class `.md` page/loader
  and the explicit opt-in; the legacy adapter is documented as deprecated.

### Frontmatter strictness

Frontmatter is optional. When present it is a YAML mapping delimited by a
`---` opening fence at the first non-blank line and a closing `---` fence on
its own line. The unified parser is strict about syntax and shape:

- An unterminated fence, invalid YAML, or a non-mapping frontmatter root is a
  load/`Scan` error naming the source path, consistently for app view pages,
  `content`, and docs pages.
- A file with no frontmatter yields empty metadata and nil raw bytes, not an
  error.
- Unknown keys stay tolerated at the parser layer: `view` exposes untyped
  `Meta` plus raw `Frontmatter` bytes, `content.Unmarshal` decodes typed
  structs, and `site` decodes its known fields while keeping the rest in
  `Extra`.

Migration: the first-class pipeline removes `goldmark-meta`'s tolerant
frontmatter stripping from app `.md` pages, so malformed or unterminated
frontmatter that previously rendered now fails at scan/build time. A leading
`---` that opens a fence and is followed by a closing `---` is treated as
frontmatter and must contain valid YAML mapping.

### Markdown defaults

One shared builder defines the defaults for view pages, `content`, and docs:

| Option | Default | Notes |
|---|---|---|
| GFM | on | tables, strikethrough, task lists, autolinks |
| Footnotes | on | |
| DefinitionList | off | opt-in |
| Typographer | on | smart quotes, dashes, ellipses |
| Linkify | on | bare URLs |
| Highlight | on | class-based chroma only: no inline styles, no line numbers, empty class prefix, default `github` style; the theme stylesheet owns colors |
| Unsafe | off | raw HTML is escaped unless opted in |
| WithAttribute | off | heading attribute syntax is opt-in |
| AutoHeadingID | on | TOC IDs always match rendered anchors |

Migration consequences:

- `Unsafe` changes from `view/md`'s old default of on to off, matching
  `content` and the site config default. App `.md` pages embedding raw HTML
  must opt in through the Markdown config/option; docs projects can set
  `[markdown] unsafe = true`. Sites already defaulted to off and are
  unaffected.
- `WithAttribute` changes from `view/md`'s old default of on to off. App
  pages using `{#id}`/heading attributes must opt in; content/site output is
  unchanged.
- `DefinitionList` changes from `view/md`'s old default of on to off,
  matching `content` and the site config default. App `.md` pages using
  definition lists must opt in; docs output is unchanged.
- Class-based highlighting becomes one output contract with an empty class
  prefix and no line numbers, matching the checked-in docs/example
  `chroma.css` selectors. Consumers with custom syntax CSS should target that
  canonical output. Highlighting can still be disabled per pipeline config.

### Template data: map root versus struct

- `view.Render`, `Partial`, and page rendering continue to accept `any`.
  Typed structs stay supported; there is no reflection-based struct-to-map
  conversion and no method rewriting.
- Script/template-scope functions (m-12) live in `template.FuncMap` and work
  with any root shape. Script/template-scope values merge only into a
  `map[string]any` root. A struct-root page gets script functions but not
  bare script values.
- The docs profile renders every theme page with an explicitly constructed
  map root (no reflection) whose keys mirror the existing exported view-model
  field names — `Title`, `Site`, `Tokens`, `NavSections`, plus page-specific
  keys such as `Entry`, `Verification`, `Section`, `Entries`, `Tag`, `Tags`,
  `Stats`, `Freshness`, `Lexicon`, `Query`, `Hits`, `Status`, and `Sections`.
  Nested values remain the existing typed values. Existing theme field access (`.Entry.Title`,
  `.Site.Title`, and so on) stays compatible, while m-12 script values can
  merge at the root later without changing the data model.

### Theme bundle and asset ownership

- `hex/view` owns the single engine/bundle construction path: template FS
  (overlay-capable), extensions/preprocessors, functions, injected asset
  function, and the reserved hooks for per-scope template data. `view/provider`
  and `site/render` both build through it instead of duplicating option lists.
- `site/theme` stays the site-facing theme definition with tokens and
  `theme.toml` loading; its templates/assets/tokens/funcs adapt into a view
  bundle over the merged overlay FS. `html/template` remains the default
  (decision-9); Jade/Pug remain opt-in preprocessors. The framework embeds no
  theme or content (decision-11).
- `hex/asset` owns asset storage, serving, URL resolution, and the default
  prefix. Provider/export wiring resolves asset precedence once: explicit
  `Assets`/`AssetsDir`, then the shared `"assets"` binding or declared assets
  directory, then theme assets alone; the project frontend overrides a
  same-named theme asset. The resolved asset set's prefix wins over an
  explicit prefix, which wins over `asset.DefaultPrefix`. The resolved URL
  function and prefix feed the view bundle; `view` stays unaware of asset
  storage, and `site/render` no longer hard-codes a `/assets/` fallback.
  Redirect validation reserves the same prefix.

### Hooks and blocks stages

Decision-14's public hook names, kinds, contexts, priority order, tie-break,
failure policy, and frozen-at-Boot registry stay intact. The unified stage
order is:

1. `build.before` action, before scanning.
2. Page scan/load: strict frontmatter parse, slug derivation, duplicate-slug
   rejection.
3. `entry.frontmatter` filter, then `entry.include` filter (the implemented
   order; frontmatter replacement feeds include flags), then resolver seeding
   from the kept pages' titles, slugs, and aliases.
4. Per page: `markdown.source` filter, shared goldmark render with the docs
   extensions (wikilinks, callouts, relative-link rewrite) and the Lua
   `:::block` extension, then `markdown.html`, `page.toc`, and `page.plaintext`
   filters over the independent artifacts, then `entry.finalized`, then the
   `page.rendered` action.
5. `site.entries` filter, redirect validation, backlink inversion, tags,
   lexicon, stats, `search.document` during index build, then `build.after`
   action.
6. Serve lifecycle actions: `serve.started`, `site.reloaded`.

`hex/view` owns the generic page-stage seams; `hex/site/hooks` maps its
catalogue and context shapes onto those stages; `hex/site/lua` blocks attach
to the shared Markdown builder and run on every build path. There is no
second hook or block mechanism in view.

**Export/preview/`gen docs` parity.** Static export, live preview, and
`gen docs` share one docs-profile construction path, so Markdown options,
frontmatter rules, theme bundle, site config (`site.toml` markdown, search,
theme, assets, redirects, asset prefix), hooks, and blocks agree across
served and exported output:

- Hooks and blocks apply in every build path, including `gen docs` static
  export and `gen docs --serve` preview. There is no export-only or
  serve-only hook stage.
- In an app kernel, the registry comes from providers (Go and Lua) and
  freezes at Boot as today. A standalone docs build constructs the same
  profile with a fresh registry: library callers may supply an explicit
  registry/blocks, and scripts load from the profile's script `fs.FS`
  (defaulting to the supplied docs source FS, matching `site/lua`'s
  same-Source convention) with no hard-coded directory name.
- Preview watches the relevant profile sources (content pages, `site.toml`,
  theme/template/asset inputs, and script source) and reloads through the
  same profile builder.
- The current preview gap where site-config markdown/search overrides apply
  only to export is closed by the shared resolution path in TASK-180.

### Implementation sequence and m-12 boundary

Implementation proceeds through m-13 in dependency order:

1. **TASK-177** — `view`: first-class Markdown pages, one `Page` model,
   strict frontmatter parser, shared goldmark builder, settled defaults and
   `.md` template-expression rule, compatibility adapters and tests.
2. **TASK-178** — `content`/`site`: build the docs corpus from view pages;
   remove independent Markdown/frontmatter paths; map the hook catalogue and
   Lua blocks onto the unified page stages; keep `Site`/`Entry` behavior and
   existing corpora building.
3. **TASK-179** — `site`: themes and renderer become a view bundle over the
   shared engine construction path; settle asset func/prefix ownership and
   map-root theme data; page names and `HasPage` stay compatible.
4. **TASK-180** — `cli`/`docs`: `gen docs`, `site/export`, and `site/preview`
   use the unified docs profile with hook/block parity, shared config
   resolution, asset preservation, watcher coverage, and path-agnostic
   inputs. Existing CLI defaults and artifact contract are preserved.
5. **TASK-181** — docs, references, guides, CONTEXT/README, and scaffolds
   reflect the unified pipeline and migration notes.

**m-12 stays the directory-scoped Lua template-script workstream:** TASK-171
(view directory-scoped template sets: inheritance, shadowing, duplicate
errors, dispatch), TASK-172 (`view/lua` discovery/execution of arbitrary
`.lua`/`.tl`/`.fnl`, shared scope environments, globals to funcs/map data,
`local` privacy), TASK-173 (function bridge, conversion, `(value, err)`,
SafeHTML, caching/concurrency), TASK-174 (wiring scripts into providers,
theme overlays, preview/gen docs, embeds/scaffolds), and TASK-175 (docs).
m-13 implements no directory-scoped Lua scripts, no script discovery, and no
Lua template script providers; it leaves the view bundle engine seam and
map-root data contract ready for them. Existing `site/lua` build hooks/blocks
scripts are pipeline scripts, not template scripts, and are unchanged in
kind. Content `.md` pages are not Lua-script scopes; the `.md`
template-expression opt-in is a view page rule, not an m-12 feature. m-13
lands before m-12 implementation so m-12 wires into one engine path and one
profile, with no path-specific exceptions and no hard-coded `docs/` layout.

## Context

The repo had two real page pipelines and two template-construction paths:

- `hex/view/md` built its own goldmark instance (`Unsafe` on, `WithAttribute`
  on, tolerant `goldmark-meta` frontmatter stripping, template actions
  evaluated through `html/template`) while `hex/content` built a second
  goldmark instance (safe defaults, strict fence/YAML errors, no
  `WithAttribute`) plus its own frontmatter parser and `Page` model.
- `hex/site` consumed `content.Page` and re-decoded frontmatter into its own
  typed `Frontmatter`; `site/render` built a second `view.New` option list
  with its own asset fallback and typed struct view models, while
  `view/provider` built another engine and injected `asset()` separately.
- Template-expression handling was incompatible with real content: the docs
  corpus contains 213 literal `{{` occurrences (200 in fenced code, 13 inline
  or prose), which an action-parsing `.md` pipeline would break or reject,
  while `view/md` tests relied on `{{ .Title }}` inside `.md`.
- The site build hooks and Lua `:::block` extension only ran in the
  in-process provider path. `gen docs` static export and preview did not
  share one profile builder, preview omitted site-config markdown/search
  overrides, and neither loaded the site's blocks/hooks, leaving served and
  exported output able to drift.
- doc-10 planned one template contract and one docs artifact pipeline, and
  doc-11 settled map-first template data for Lua scripts, but neither
  recorded which layer owned the Page model, Markdown/frontmatter compiler,
  theme bundle, hook/block stages, or export parity; doc-11 left the site
  renderer's map-root conversion as an integration decision.

Resolving these before m-12 matters because m-12's directory-scoped template
sets and script scopes need one engine construction path and one render data
contract, and m-13's page model must not be re-litigated while scripts are
added.

## Consequences

- ADR-0019 is superseded: `hex/view` owns the Page model, frontmatter parser,
  and goldmark builder. `hex/content` survives only as an opinion-free
  compatibility facade over the view page loader; existing `content.Page`,
  `Loader`, and `Unmarshal` users get a documented migration rather than two
  pipelines.
- ADR-0022's engine, search index, theme, and docs-feature ownership stands;
  only its content-loading ownership line yields to ADR-0028.
- Literal `{{` in Markdown content and examples is preserved by default;
  existing docs corpora build without escaping. App `.md` pages that used
  template expressions move to the documented explicit opt-in (or the legacy
  `view/md.Preprocess` adapter).
- `view/md` defaults change to safe Markdown (`Unsafe` off, `WithAttribute`
  off, strict frontmatter) unless opted in; malformed frontmatter now fails
  at scan time for app view pages as it already did for content/site.
- One shared Markdown builder and one frontmatter parser remove the drift
  surface between view, content, and site; class-based highlighted HTML and
  TOC/plaintext extraction are identical across profiles.
- `view/provider` and `site/render` share one engine/bundle construction path;
  site theme page names stay compatible; map-root theme rendering enables
  later script values without reflection.
- Hooks and blocks run in served, previewed, and exported builds through one
  docs profile; `gen docs` applies hooks/blocks, and preview/export share
  config resolution. The docs pipeline remains path-agnostic and contains no
  `docs/` directory special cases.
- m-12 remains scoped to directory-scoped Lua template scripts and wires into
  the view bundle seam afterward; m-13 adds none of that machinery.
- Implementation is tracked by TASK-177 through TASK-181 in milestone m-13;
  doc-10 and doc-11 were updated to point at this contract.
