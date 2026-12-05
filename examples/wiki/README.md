# wiki example

A complete documentation site — content tree, brand theme, and its own
frontend project, **no Go code** — served or built by the `hex wiki`
commands.

```
examples/wiki/
├── content/
│   ├── wiki.toml       # site identity + explicit sections
│   ├── welcome.md      # root "reference" section
│   ├── guides/         # → /guides/
│   └── concepts/       # → /concepts/
├── resources/          # frontend sources: js (palette, random, widgets), tailwind css
└── theme/              # brand overlay on the default theme
    ├── theme.toml      # tokens (accent, radius, fonts, …)
    ├── templates/      # overridden header partial
    └── assets/         # brand.css
```

## Run it

From the repository root:

```sh
# Build the frontend once (needs Node)
(cd examples/wiki && npm install && npm run build)

# Live-ish preview
hex wiki serve examples/wiki/content --theme examples/wiki/theme \
  --assets examples/wiki/public --dev

# Static site
hex wiki build examples/wiki/content --theme examples/wiki/theme \
  --assets examples/wiki/public --out dist
```

`hex` here is a fresh build of this repository (`just bin`), not the
Homebrew release.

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
- **Brand theming** via `--theme`: token overrides, a replaced header
  partial, and an extra stylesheet — everything else inherited.

Hex's own `docs/` tree is the *dogfood* site (`hex wiki serve docs`);
this example is the *demo* site that shows the feature set on purpose.
