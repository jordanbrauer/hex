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
├── resources/      # frontend sources: js (palette, random, widgets), tailwind css
├── public/         # vite output — NOT committed
├── package.json    # tailwind + alpine + htmx + flexsearch; pins pnpm
├── pnpm-lock.yaml  # committed lockfile
└── vite.config.js
```

## Build the site

From the repository root:

```sh
just docs-site                   # pnpm install --frozen-lockfile + vite build, hex site build, artifact checks
```

The recipe builds the frontend (Vite → `public/`), builds `./hex`, runs
`hex site build docs/wiki/content --out dist/wiki`, and fails unless
`index.html`, `search-index.json`, `graph.json`, `assets/css/app.css`,
`assets/js/app.js`, and `stats/index.html` all exist and are non-empty.
CI runs exactly this recipe (plus `just example-site` for the demo
project) in the `docs-site` job, so a local pass means the docs half of
that job passes too.

Equivalent by hand (pnpm is pinned by `packageManager`, so Node 22's
corepack provisions it — `corepack enable` once if `pnpm` is not on PATH):

```sh
pnpm install --frozen-lockfile    # reproducible install; drop the flag to update the lockfile
pnpm run build                    # vite → public/
go run ./cmd/hex site build docs/wiki/content --out dist/wiki
```

The content's `site.toml` declares the project layout — `theme = "../theme"`
and `assets = "../public"`, relative to `content/` — so no
`--theme`/`--assets` flags are needed. `hex site serve` resolves the same
way, which is what `just docs` runs.

The frontend scaffold was generated once with `hex make frontend` and has
been owned by hand since — the same relationship any hex app has with its
generated scaffolding.

## Writing docs

Content lives under `content/<section>/`; `content/site.toml` declares the
sections and their order (start, guides, concepts, reference, operations).
The authoring rules — frontmatter fields, voice, code blocks, cross-links,
snippet verification, and what a docs review checks — live in the style
guide page, [`content/reference/style-guide.md`](content/reference/style-guide.md)
(served at `/reference/style-guide`).

Pages that no section prefix claims still build at their root URL but are
not listed in any section index; place new pages inside a section. The five
original pages moved into `start/`, `reference/`, and `operations/`; the
`/welcome`, `/repl`, `/release`, and `/hooks` slugs remain as one-paragraph
stubs that link to the canonical page, because the engine has no redirect
route. `/lua-bindings` deliberately has no stub: the slug matches the canonical
page's title, and a stub would shadow every `[[Lua bindings]]` link, so that
old URL 404s until redirects exist.
