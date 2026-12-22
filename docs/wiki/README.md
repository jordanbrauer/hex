# docs/wiki — hex's documentation site

The public documentation site, kept as static content next to
[`docs/man/`](../man): content, theme, and the site's frontend project.
It is a **release artifact** — CI builds the frontend and then the site
with the freshly built `hex` binary on every push to `main` and every
pull request, failing if any promised file is missing; the release
workflow runs the same recipe and attaches
`hex-docs-site-<tag>.tar.gz` to the GitHub Release. Nothing here is
embedded in the framework binary, no build output is committed, and
nothing is published to GitHub Pages or a `gh-pages` branch.

```
docs/wiki/
├── content/        # markdown + frontmatter by section (start, guides,
│                   # concepts, reference, operations), site.toml
├── theme/          # Go templates, tokens (theme.toml), static CSS, favicons + web manifest
├── resources/      # frontend sources: js (palette, random, widgets, api), tailwind css
├── package.json    # tailwind + alpine + htmx + flexsearch + Scalar; pins pnpm
├── pnpm-lock.yaml  # committed lockfile
└── vite.config.js
```

The built frontend does not live here. Vite writes straight into the
repository's generated artifact, `dist/wiki/assets`, and `hex gen docs`
renders the pages beside it at `dist/wiki` — there is no `docs/wiki/public`
intermediate. `dist/` is gitignored, so a fresh checkout has no built output.
The frontend build empties `dist/wiki/assets` before writing, so run the site
build after it (the `docs-site` and `docs` recipes do) to put the theme's files
back beside the bundle.

## Build the site

From the repository root:

```sh
just docs-site                   # pnpm install --frozen-lockfile + vite build, hex gen docs, artifact checks
```

The recipe builds the frontend (Vite → `dist/wiki/assets`), builds `./hex`,
runs `hex gen docs --out dist/wiki`, and fails unless
`index.html`, `search-index.json`, `graph.json`, `assets/css/app.css`,
`assets/js/app.js`, and `stats/index.html` all exist and are non-empty. The
build preserves `dist/wiki/assets` while replacing every page, so the
frontend never needs a separate output directory. CI runs exactly this recipe
(plus `just example-site` for the demo project) in the `docs-site` job, so a
local pass means the docs half of that job passes too.

Equivalent by hand (pnpm is pinned by `packageManager`, so Node 22's
corepack provisions it — `corepack enable` once if `pnpm` is not on PATH):

```sh
cd docs/wiki                     # from the repository root
pnpm install --frozen-lockfile   # reproducible install; drop the flag to update the lockfile
pnpm run build                   # vite → ../../dist/wiki/assets

cd ../..                         # back to the repository root
go run ./cmd/hex gen docs --out dist/wiki
```

The content's `site.toml` declares the project layout — `theme = "../theme"`
and `assets = "../../../dist/wiki/assets"`, relative to `content/` — so no
`--theme`/`--assets` flags are needed. `hex gen docs --serve` resolves the same
way, which is what `just docs-serve` (preview) / `just docs-site` (artifact) run.

The frontend scaffold was generated once with `hex make frontend` and has
been owned by hand since — the same relationship any hex app has with its
generated scaffolding.

## Writing docs

Content lives under `content/<section>/`; `content/site.toml` declares the
sections and their order (start, guides, concepts, reference, operations).
`content/concepts/index.md` is the core-vocabulary index (App, Container,
Binding, Provider, Bootstrap); `reference/` follows one-page-per-package (one
page per Go package or subpackage surface, with CLI command groups grouped under
`reference/cli/`). The authoring rules — frontmatter fields, voice, code blocks,
cross-links, snippet verification, and what a docs review checks — live in the
style guide page, [`content/reference/style-guide.md`](content/reference/style-guide.md)
(served at `/reference/style-guide`).

Pages that no section prefix claims still build at their root URL but are
not listed in any section index; place new pages inside a section. The five
original pages moved into `start/`, `reference/`, and `operations/`; their old
URLs (`/welcome`, `/repl`, `/release`, `/hooks`, `/lua-bindings`) intentionally
404 until the site gains redirect support. No legacy stubs are kept — aliases
cover wikilinks/search only.

## API docs tab

The optional top-level **API** tab renders an OpenAPI document client-side
through the site-owned Scalar bundle (`@scalar/api-reference`, built into
`assets/js/api.js` and `assets/css/api.css`; no CDN dependency and nothing
embedded in the hex binary). A site opts in through its content `site.toml`:

```toml
[api]
spec = "openapi.json"   # local file relative to the content tree, or an http(s) URL
```

With `spec` set, `hex gen docs` exports `api/index.html` beside the spec at
`api/openapi.json` (or `api/openapi.yaml`); preview serves both at `/api` and
`/api/openapi.json`. With it unset, the tab, page, and spec artifact do not
exist, so the theme's `api.html` stays dormant.

**Why docs/wiki leaves `[api]` unset:** docs/wiki ships the tab pattern — the
`api.html` template, the conditional header nav link, and the Scalar bundle —
but its own content publishes no app HTTP/OpenAPI surface (the framework is a
library and CLI, and model HTTP surfaces are consumer-app owned), so there is no
real spec to commit here. The pattern is documented above and exercises
end-to-end in `examples/wiki/content/site.toml`, which commits an example
`openapi.json` and enables the tab; a consumer app or docs/wiki later only needs
to add a spec file (for example the `GET /openapi.json` document produced by
`hex/model/http`) and the `[api]` key.
