# docs/wiki — hex's documentation site

The public documentation site, kept as static content next to
[`docs/man/`](../man): content, theme, and the site's frontend project.
It is a **release artifact** — CI builds the frontend, then serves/builds
the site with the freshly built `hex` binary. Nothing here is embedded in
the framework binary, and no build output is committed.

```
docs/wiki/
├── content/        # markdown + frontmatter (welcome, repl, release)
├── theme/          # Go templates, tokens (theme.toml), static CSS, favicons + web manifest
├── resources/      # frontend sources: js (palette, random, widgets), tailwind css
├── public/         # vite output — NOT committed
├── package.json    # tailwind + alpine + htmx + flexsearch
├── vite.config.js
└── wiki.toml       # site identity + sections
```

## Build the site

```sh
npm ci && npm run build          # vite → public/
go run ./cmd/hex wiki build docs/wiki/content \
  --theme docs/wiki/theme --assets docs/wiki/public --out dist
```

The frontend scaffold was generated once with `hex make frontend` and has
been owned by hand since — the same relationship any hex app has with its
generated scaffolding.
