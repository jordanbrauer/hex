# wiki example

A complete documentation site — content tree, brand theme, and its own
frontend project, **no Go code** — built and previewed by `hex gen docs`.

```
examples/wiki/
├── content/
│   ├── site.toml       # site identity + explicit sections + theme/assets layout + [api] spec
│   ├── openapi.json    # committed example OpenAPI document for the API tab
│   ├── welcome.md      # root "reference" section
│   ├── guides/         # → /guides/
│   └── concepts/       # → /concepts/
├── resources/          # frontend sources: js (palette, random, widgets, api), tailwind css
├── package.json        # the frontend project (pnpm pins the toolchain)
├── pnpm-lock.yaml
├── vite.config.js
└── theme/              # the site's theme (tokens + template overrides)
    ├── theme.toml      # tokens (accent, radius, fonts, …)
    ├── templates/      # entry layouts plus .lua/.tl/.fnl template scripts,
    │                   #   a .gotmpl partial, and a .pug partial
    └── assets/         # brand.css
```

The built frontend does not live in the project: Vite writes straight into the
repository's generated artifact at `dist/wiki-example/assets`, and
`hex gen docs` renders the pages beside it at `dist/wiki-example`. There is
no `examples/wiki/public` intermediate. The frontend build empties the assets
directory before writing, so run `hex gen docs` after it (as `just example-site`
does) to restore the theme's files.

## Run it

From the repository root:

```sh
# Build the frontend once (needs Node 22 + pnpm — corepack provides the pinned version)
(cd examples/wiki && pnpm install --frozen-lockfile && pnpm run build)

# Live preview
hex gen docs --dir examples/wiki/content --serve --dev

# Static site
hex gen docs --dir examples/wiki/content --out dist/wiki-example
```

`hex` here is a fresh build of this repository (`just bin`), not the
Homebrew release. The frontend build writes `dist/wiki-example/assets`; the
static build preserves that directory while replacing the pages, so the two
commands never disagree about where the bundle lives. `content/site.toml`
declares the layout (`theme = "../theme"`,
`assets = "../../../dist/wiki-example/assets"`, relative to the content dir),
so neither command needs `--theme`/`--assets`; a `--theme` flag still
overrides the declared one. Export and preview both resolve the same unified
docs profile, so the content `site.toml` Markdown/search settings, theme and
asset prefix, and any colocated Lua hook/block scripts apply to both paths.
The `--dev` watcher fingerprints the content tree (pages, `site.toml`,
scripts), theme templates/assets, and frontend build, re-resolving the profile
on reload.

## What it demonstrates

- **Frontmatter structure**: title, summary, aliases, tags, owner,
  `verified_until` freshness, and an ordered infobox with wikilinks.
- **Wikilinks** resolving across directories, by title, alias, slug, and
  slug tail — plus red-link reporting.
- **Callouts** (`> [!NOTE]`), GFM tables, and syntax-highlighted code.
- **Search**: the ⌘K command palette (FlexSearch over
  `/search-index.json`, `tag:` filters, keyboard navigation) plus the
  server-rendered `/search` page as the no-JS fallback; **tags** and the
  **A–Z lexicon**.
- **Widgets** (built in, no build step): light/dark/system theme toggle,
  per-code-block copy buttons, TOC scroll-spy, and a header **Random**
  link that jumps to a random page from `/search-index.json`.
- **Brand theming** via the theme directory: token overrides, a replaced header
  partial, and an extra stylesheet — everything else inherited.
- **Per-section layouts** from the theme alone: `entry.html` branches on
  `.Entry.Section.Name`, so `guides` entries get a **Guide** header and a
  numbered "In this guide" outline while other sections keep the
  reference layout — no engine change.
- **Template scripts** colocated under `theme/templates/` in all three
  languages: `site_helpers.lua`, `labels.tl`, and `notes.fnl` export funcs and
  map data defaults, consumed by a `.gotmpl` partial and a `.pug` partial on
  the `Template scripts` guide page — no Go, no component registry, and no
  browser script execution.
- **API docs tab**: `content/site.toml` declares `[api] spec = "openapi.json"`,
  so the header shows an **API** tab and `/api` renders the committed
  `content/openapi.json` client-side through the site-owned Scalar bundle
  (`resources/js/api.js`, built into `assets/js/api.js` + `assets/css/api.css`;
  no CDN). `hex gen docs` also emits the spec at `api/openapi.json`; removing
  the `[api]` section hides the tab and drops the page and spec artifact. In a
  live app, the committed spec can be replaced with the programmatic OpenAPI
  3.1 document served by `hex/model/http` at `/openapi.json`.

Hex's own docs site is the *dogfood* site (`hex gen docs --serve`);
this example is the *demo* site that shows the feature set on purpose.
