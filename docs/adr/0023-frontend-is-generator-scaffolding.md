# ADR 0023 — Frontend is generator scaffolding; the framework embeds nothing

- **Status:** Accepted
- **Renamed:** `hex/wiki` → `hex/site` (TASK-77); this record keeps its original names.
- **Packages:** `hex/asset` (new), `cmd/hex` generators, `hex/wiki` (scope narrowed)
- **Supersedes:** decision-10 (vendored FlexSearch bundle, engine-embedded wiki assets)
- **Tracker:** milestone m-4

## Decision

We drew a hard line between the framework's mechanism and any actual
website:

- The framework embeds no content and no built frontend assets. Consumers
  may embed their own and pass them in; hex neither requires nor assumes
  embedding.
- hex's own documentation site lives in `docs/wiki/` — content, theme,
  and a hand-owned frontend project — and is produced with the freshly
  built `hex` binary. It is a release artifact, like the rendered
  manpages in `docs/man/`: CI builds it on every push to `main` and every
  pull request to verify it still works, and the release workflow builds
  it again to attach a versioned `hex-docs-site-<tag>.tar.gz` archive to
  the GitHub Release. Nothing is deployed to GitHub Pages or committed
  to a `gh-pages` branch.
- The frontend toolchain is **generated scaffolding**, not framework
  runtime: `hex make frontend` and `hex init` emit `package.json`,
  esbuild configuration, a Tailwind input, JavaScript, CSS, view
  templates, and a test runner config into a project, selected through
  prompts (styling, interactivity, templating, testing). The generated
  project is then hand-owned, built by its own CI, and its `dist/` is
  never committed.
- `hex/asset` is a thin serving and resolution layer: it serves an
  application-chosen `fs.FS` (disk or embedded — the application's
  choice) with development and production cache behavior, and resolves
  `asset("…")` for templates against the bundler's standard output. It
  defines no manifest format and implements no hashing pipeline.
- `hex/wiki` is mechanism only: Site building, indexes, search wiring,
  rendering (of app-supplied templates), the provider, Lua blocks, and
  the theme contract (Theme, Tokens, Overlay, FromDirectory). It ships
  no theme files, CSS, JavaScript, or package manifest.

## Context

The wiki feature had accreted a framework-owned frontend: a vendored
FlexSearch bundle, embedded `wiki.js`/`wiki.css` served by the engine,
and a `wiki/frontend` npm project inside the framework. That inverted the
dependency direction — the mechanism shipped a website — and invented
hex-specific frontend concepts (a bespoke manifest, an asset-hashing
pipeline inside `wiki/render`) that duplicated what standard tooling
already emits.

The manpage analogy clarified the boundary: hex ships *sources and
generators*; compiled or deployed artifacts are produced per project in
CI. The wiki site is exactly that kind of artifact.

## Consequences

- The vendored bundle, `wiki/frontend/`, and the `wiki/render` asset
  embedding are removed. The command palette and widgets become part of
  `docs/wiki/` (hex's site) and `examples/wiki/` (reference consumer).
- The `/search-index.json` v2 payload — `{id, url, title, summary,
  aliases, tags, infobox, body}` with a per-document body cap and a
  configurable budget — remains engine behavior; it is how the site's
  frontend searches, not how the engine ships a frontend.
- Consumers scaffold frontends like any other code: `make frontend`
  (or `init`), then own the files. Embedding their `dist/` is their
  choice.
- CI for this repository builds the `docs/wiki` frontend, then builds
  the documentation site with the built binary on every push to `main`
  and every pull request (asserting the artifact is complete); the
  release workflow runs the same recipe and attaches the tagged archive
  to the GitHub Release. Nothing generated is committed, and no Pages
  site or `gh-pages` branch exists.
- Future frontend stacks (Vue, React, Vite, SCSS, Jest) extend the
  generator's option matrix rather than the framework's runtime.
