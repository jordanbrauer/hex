---
id: decision-11
title: 'Frontend is generator scaffolding; hex embeds nothing'
date: '2026-12-05T00:00:00Z'
status: accepted
---
> **Renamed (decision-13, TASK-77):** `hex/wiki` → `hex/site`, `hex wiki` → `hex site`,
> `wiki.toml` → `site.toml`, `--wiki-*` → `--hex-*`; this record keeps its original names.

## Context

The wiki work initially grew a framework-owned frontend: a vendored
FlexSearch bundle, engine-embedded `wiki.js`/`wiki.css`, and a
`wiki/frontend` npm project inside the framework. That inverted the
framework/consumer relationship — it made the mechanism ship a website,
created hex-specific frontend concepts (a bespoke build manifest, an
asset-hashing pipeline inside `wiki/render`), and left the binary
carrying built artifacts.

The framework's actual role is narrower: hex provides the *mechanism* and
the *generators*; the consumers own their projects, content, themes, and
builds.

## Decision

Accepted (2026-12-05):

1. **hex embeds nothing** — no documentation content, no built frontend
   assets. Consumers may embed their own content and assets and hand them
   to the framework; the framework never requires or assumes it.
2. **hex's own documentation site is a release artifact**, like rendered
   manpages: it lives in `docs/wiki/` as static content plus a
   hand-owned project (content, theme, `package.json`, `wiki.toml`),
   and CI builds it with the freshly built hex binary on every push to
   `main` and every pull request to verify it, while the release
   workflow builds it again and attaches a versioned archive to the
   GitHub Release. It is never deployed to GitHub Pages (there is no
   pages site, no `gh-pages` branch, no repo setting).
3. **The frontend toolchain is generator scaffolding.** `hex make
   frontend` and `hex init` emit a normal app frontend project —
   `package.json`, esbuild config, Tailwind input, JS, CSS, view
   templates, test config, provider wiring — parameterized by prompts:
   styling (Tailwind now; SCSS later), interactivity (Alpine + htmx now;
   React/Vue later), templating (Go html now; Pug/Jade later), testing
   (Vitest default; Jest optional). Generated once, then owned by the
   project. No hex-specific manifest format, no hex-owned bundling
   pipeline, no committed build output in consumer repos (their CI
   builds; `dist/` stays ignored).
4. **`hex/asset` is a thin layer**: serve an app-chosen `fs.FS` (disk or
   embed — the app's choice) with dev/prod cache behavior, and resolve
   `asset("…")` for templates against standard bundler output (e.g.
   Vite's manifest). It defines no format and performs no hashing of its
   own.
5. **`hex/wiki` is mechanism only**: Site build, indexes, search wiring,
   renderer, provider, Lua blocks, and the theme *contract* (Theme
   interface, Tokens, Overlay, FromDirectory). It ships no theme files,
   no CSS, no JS, no `package.json`. Themes and frontends come from the
   app — `docs/wiki` is the reference implementation.

## Consequences

- Supersedes decision-10 (vendored FlexSearch bundle + engine-embedded
  assets). The vendored bundle and the `wiki/render` asset plumbing are
  removed; the index v2 payload (`id/url/title/summary/aliases/tags/
  infobox/body`, configurable budget) survives as engine behavior.
- `wiki/frontend/` is deleted; the command palette and widgets live in
  `docs/wiki/` (hex's site) and `examples/wiki/` (reference consumer).
- CI gains a frontend build step for `docs/wiki`, then uses the built
  binary to build the site on every push to `main` and every pull
  request and assert the artifact — the same manpage discipline:
  generated output exists only as a release artifact. The release
  workflow attaches `hex-docs-site-<tag>.tar.gz` to the GitHub Release;
  nothing is published to a Pages site.
- Milestone m-4 tracks the execution (TASK-63…70).
