# wiki example

A complete documentation site — content tree, brand theme, and its own
frontend project, **no Go code** — served or built by the `hex site`
commands.

```
examples/wiki/
├── content/
│   ├── site.toml       # site identity + explicit sections + theme/assets layout
│   ├── welcome.md      # root "reference" section
│   ├── guides/         # → /guides/
│   └── concepts/       # → /concepts/
├── resources/          # frontend sources: js (palette, random, widgets), tailwind css
└── theme/              # the site's theme (tokens + template overrides)
    ├── theme.toml      # tokens (accent, radius, fonts, …)
    ├── templates/      # overridden header + per-section entry layouts
    └── assets/         # brand.css
```

## Run it

From the repository root:

```sh
# Build the frontend once (needs Node 22 + pnpm — corepack provides the pinned version)
(cd examples/wiki && pnpm install --frozen-lockfile && pnpm run build)

# Live-ish preview
hex site serve examples/wiki/content --dev

# Static site
hex site build examples/wiki/content --out dist
```

`hex` here is a fresh build of this repository (`just bin`), not the
Homebrew release. `content/site.toml` declares the layout
(`theme = "../theme"`, `assets = "../public"`, relative to the content
dir), so neither command needs `--theme`/`--assets`; a `--theme` flag
still overrides the declared one.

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

Hex's own docs site is the *dogfood* site (`hex site serve docs/wiki/content`);
this example is the *demo* site that shows the feature set on purpose.
