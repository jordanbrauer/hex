---
title: Build and style a docs site
summary: "Create a markdown content tree with sections, wikilinks, and tags; give it a theme and a built frontend; then preview, export, and ship the static site with the hex CLI."
aliases: [docs site, docs site guide, build a docs site, style a docs site, site theming, docs site frontend, site walkthrough]
tags: [guides, site, docs]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Build and style a docs site

`hex gen docs --serve` and `hex gen docs` turn a directory of markdown into a
documentation site: entries, sections, tags, an A–Z lexicon, backlinks, a
wikilink graph, and a search index. Neither command needs a hex application or
a Go module — the site is content, a theme, and optionally a built frontend.

The docs pipeline is a **mechanism, not a repository directory convention**.
`docs/wiki/content` and `dist/wiki` are convenience defaults; `--dir`, `--theme`,
`--assets`, and `--out` accept any paths (and library callers can pass an
`fs.FS`). `docs/man` stays exclusively `hex gen man` output and is never read by
the docs pipeline.

This guide builds a two-page site in a scratch directory, then serves it,
styles it, adds a frontend, and checks the exported artifact. Every command and
output below ran against the current tree with a locally built `./hex`. This
site is the dogfood example: `docs/wiki/` is built by the same command, and its
theme in `docs/wiki/theme/` is a larger version of the theme below.

## Before you start

- The `hex` CLI built from this checkout (`just bin` writes `./hex`). The guide
  writes `hex`; read it as `./hex` unless you ran `just install`.
- An empty parent directory for the scratch site. No `go.mod` is involved.
- Node.js 22 and `pnpm` only for the optional frontend step. Every `hex gen docs`
  command is Go-only.

The engine behind the commands is [[Site engine]]; the template contract is
[[Site rendering and themes]]. This page wires the two together as a workflow.

In an existing hex application, `hex make docs` writes this starter tree —
content, theme, frontend config, and the `just docs-*` recipes — so you can skip
the manual setup below. The walkthrough still builds each file by hand so you
know what the generator emitted and what to edit afterwards.

## Create the content tree

A site is a content directory plus a theme directory. `site.toml` inside the
content tree carries the identity, sections, markdown pipeline, search budget,
and the relative theme and asset paths:

````bash
mkdir -p docs-site/content/guides docs-site/content/reference
mkdir -p docs-site/theme/templates/partials docs-site/theme/assets
cd docs-site
````

Write `content/site.toml`:

````bash
cat > content/site.toml <<'EOF'
title = "Acme Docs"

# Layout, relative to this content directory. `hex gen docs --serve` and
# `hex gen docs` resolve both without flags.
theme = "../theme"
assets = "../public"

# Sections assign entries by the longest matching slug prefix. Declaration
# order is the order the theme renders them in.
[[sections]]
name = "guides"
prefix = "/guides/"
title = "Guides"

[[sections]]
name = "reference"
prefix = "/reference/"
title = "Reference"

# Retired URLs that cannot live on a target page's redirect_from frontmatter
# (for a section landing or generated page), declared explicitly:
#
# [[redirects]]
# from = "/old-guides"
# to = "/guides/"

[markdown]
gfm = true
footnotes = true
typographer = true
linkify = true
highlight = true
unsafe = false

[search]
index_budget = 0
EOF
````

The keys that matter for the workflow:

| Key | Effect |
|---|---|
| `title` | `<title>`, the index heading, and `Site.Title` in templates. |
| `theme`, `assets` | Directories resolved relative to the content directory. A `--theme`/`--assets` flag beats them. `asset_prefix` sets the URL prefix assets are served and exported under (default `/assets/`). |
| `[[sections]]` | Explicit section list; drop the block to discover one section per first-level directory. |
| `[[redirects]]` | Explicit `from` → `to` permanent redirects for moves that cannot live on the target page, e.g. section landings or generated pages. |
| `[api] spec` | Optional API docs tab: a local OpenAPI file relative to the content tree (JSON or YAML) or an `http(s)` URL. Unset hides the tab, page, and artifact. |
| `[markdown]` | Overrides the shared docs Markdown pipeline for both export and preview: GFM, footnotes, typographer, linkify, and class-based highlighting are on by default; `unsafe` and definition lists are off. |
| `[search] index_budget` | Byte budget for `search-index.json`, applied by the shared profile to export and preview. `0` uses the 256 KiB default. |

Two rules prevent most surprises. Sections claim by **prefix**, so a page under
`guides/deep/` still belongs to `/guides/`. A page whose slug no declared prefix
claims still builds at its own URL but appears in no section index — see
[section prefixes](#section-prefixes-decide-the-index).

## Write pages that link to each other

A page is a markdown file with YAML frontmatter; its slug is the path minus the
extension, lowercased, with spaces turned into hyphens. Frontmatter is strict:
an unterminated fence, invalid YAML, or a non-mapping root fails the build
naming the file. `.md` pages are content, not `html/template` sources — literal
`{{` stays literal because the docs profile never opts into template
evaluation. Write the guide:

````bash
cat > content/guides/getting-started.md <<'EOF'
---
title: Getting started
summary: "Install Acme and run your first job."
aliases: [install, quickstart]
tags: [guides, setup]
owner: "@acme/team-docs"
verified_until: 2027-06-08
---

# Getting started

Install the CLI and run a job. Every flag is listed in
[[CLI reference|the CLI reference]].

## Install

```bash
acme install
```

## Run a job

```bash
acme run nightly
```
EOF
````

And the reference page it links to:

````bash
cat > content/reference/cli.md <<'EOF'
---
title: CLI reference
summary: "Every Acme command and flag."
aliases: [commands]
tags: [reference, cli]
owner: "@acme/team-docs"
---

# CLI reference

| Command | What it does |
|---|---|
| `acme install` | Install the toolchain. |
| `acme run` | Run a job. |

The [[quickstart|quickstart guide]] walks through both.

> [!TIP]
> `acme run --dry-run` prints the plan without executing it.
EOF
````

The frontmatter is the site model. `title` and `summary` feed the index, search,
and palette. `aliases` give a page extra wikilink and search names — the second
page reaches `Getting started` through the `quickstart` alias — and are **not**
redirect routes; retired URLs are `redirect_from`'s job (see [An alias is a
name, not a URL](#an-alias-is-a-name-not-a-url)). `tags` build tag pages and
the tag cloud, and `verified_until` drives the freshness stats. `owner` feeds
the stats page; `infobox` adds an ordered metadata card on reference pages
(this guide's sibling pages use it).

`[[Target]]` resolves against titles, aliases, slugs, and slug tails,
case-insensitively, across the whole corpus. Backlinks are inverted from those
links, so the two pages above link to each other. An unresolved target renders
muted and is reported as a missing page and a red link in the stats — a build
signal, not a style choice.

Those rules and the rest of the corpus conventions — frontmatter keys, voice,
code blocks, callouts, citations — live in the [[Docs style guide]].

## Add a theme

The renderer asks the theme for one template per page. This is the smallest
theme that serves and exports the whole site:

````text
theme/
├── theme.toml
├── templates/
│   ├── index.html          landing page
│   ├── entry.html          one content page
│   ├── section.html        one section index
│   ├── tag.html            one tag page
│   ├── tags.html           tag cloud
│   ├── lexicon.html        A–Z index
│   ├── search.html         server-rendered /search (serve only)
│   ├── stats.html          optional /stats report
│   ├── notfound.html       404 page
│   └── partials/
│       ├── header.html
│       └── footer.html
└── assets/
    └── site.css
````

Tokens come first. `theme/theme.toml` declares the palette and layout numbers;
the renderer turns them into CSS custom properties on `:root`, so one theme file
drives the stylesheet:

````bash
cat > theme/theme.toml <<'EOF'
[theme]
name = "acme"

[tokens]
color-bg = "#ffffff"
color-text = "#16181d"
color-accent = "#0f766e"
color-border = "#e5e7eb"
font-sans = "system-ui, sans-serif"
max-width = "46rem"
EOF
````

The header partial inlines `{{.Tokens}}` and loads the theme's stylesheet
through `asset`, which resolves names under `/assets/` (or the configured
`asset_prefix`). The footer closes the document:

````bash
cat > theme/templates/partials/header.html <<'EOF'
{{define "partials/header"}}<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{if .Title}}{{.Title}} · {{end}}{{.Site.Title}}</title>
<link rel="stylesheet" href="{{asset "site.css"}}">
<style>{{.Tokens}}</style>
</head>
<body>
<header>
  <a href="/">{{.Site.Title}}</a>
  <nav>{{range .NavSections}}<a href="{{.Prefix}}">{{.Title}}</a>{{end}}</nav>
</header>
<main>
{{end}}
EOF

cat > theme/templates/partials/footer.html <<'EOF'
{{define "partials/footer"}}</main>
<footer>Acme Docs · built with hex</footer>
</body>
</html>{{end}}
EOF
````

Every page view embeds the same `BaseView`, so `{{.Site.Title}}` and
`{{range .NavSections}}` are available everywhere. The landing page lists the
corpus counts and each section's entries:

````bash
cat > theme/templates/index.html <<'EOF'
{{define "index"}}{{template "partials/header" .}}
<h1>{{.Site.Title}}</h1>
<p>{{.Stats.Entries}} pages · {{.Stats.CrossLinks}} links · {{.Stats.DeadLinks}} red</p>
{{range .Sections}}
<h2><a href="{{.Section.Prefix}}">{{.Section.Title}}</a></h2>
<ul>{{range .Entries}}<li><a href="{{.Slug}}">{{.Title}}</a> — {{.Summary}}</li>{{end}}</ul>
{{end}}
{{template "partials/footer" .}}{{end}}
EOF
````

`entry.html` is where the theme styles a section differently. The engine exposes
`.Entry.Section.Name`; the theme branches on it without any engine change, and
`data-entry-layout` records which branch ran:

````bash
cat > theme/templates/entry.html <<'EOF'
{{define "entry"}}{{template "partials/header" .}}
{{$layout := "reference"}}{{if eq .Entry.Section.Name "guides"}}{{$layout = "guide"}}{{end}}
<article data-entry-layout="{{$layout}}">
  <h1>{{.Entry.Title}}</h1>
  <p>{{.Entry.Summary}}</p>
  <p>{{with .Entry.Section.Name}}{{.}} · {{end}}{{.Entry.WordCount}} words · {{.Entry.ReadMinutes}} min</p>
  <p>{{range .Entry.Meta.Tags}}<a href="/tag/{{. | slugify}}">{{.}}</a> {{end}}</p>
  <nav>{{range .Entry.TOC}}<a href="#{{.ID}}">{{.Text}}</a> {{end}}</nav>
  <div>{{.Entry.HTML}}</div>
  {{if .Entry.Missing}}<p>Missing pages: {{range .Entry.Missing}}{{.}} {{end}}</p>{{end}}
  {{if .Entry.Backlinks}}<aside>Linked from: {{range .Entry.Backlinks}}<a href="{{.Slug}}">{{.Title}}</a> {{end}}</aside>{{end}}
</article>
{{template "partials/footer" .}}{{end}}
EOF
````

The rest are deliberately plain so the walkthrough stays readable. The section,
tag, tags, A–Z, search, stats, and 404 templates each render the view they are
given:

````bash
cat > theme/templates/section.html <<'EOF'
{{define "section"}}{{template "partials/header" .}}
<h1>{{.Section.Title}}</h1>
<ul>{{range .Entries}}<li><a href="{{.Slug}}">{{.Title}}</a> — {{.Summary}}</li>{{end}}</ul>
<p><a href="/">Home</a></p>
{{template "partials/footer" .}}{{end}}
EOF

cat > theme/templates/tag.html <<'EOF'
{{define "tag"}}{{template "partials/header" .}}
<h1>Tag: {{.Tag.Display}}</h1>
<ul>{{range .Entries}}<li><a href="{{.Slug}}">{{.Title}}</a></li>{{end}}</ul>
<p><a href="/tags">All tags</a></p>
{{template "partials/footer" .}}{{end}}
EOF

cat > theme/templates/tags.html <<'EOF'
{{define "tags"}}{{template "partials/header" .}}
<h1>Tags</h1>
<ul>{{range .Tags}}<li><a href="/tag/{{.Slug}}">{{.Display}}</a> ({{.Count}})</li>{{end}}</ul>
<p><a href="/">Home</a></p>
{{template "partials/footer" .}}{{end}}
EOF

cat > theme/templates/lexicon.html <<'EOF'
{{define "lexicon"}}{{template "partials/header" .}}
<h1>All pages</h1>
<p>{{range .Lexicon.Nav}}{{if .Present}}<a href="#letter-{{.Letter}}">{{.Letter}}</a> {{else}}{{.Letter}} {{end}}{{end}}</p>
{{range .Lexicon.Groups}}<h2 id="letter-{{.Letter}}">{{.Letter}}</h2>
<ul>{{range .Entries}}<li><a href="{{.Slug}}">{{.Title}}</a></li>{{end}}</ul>{{end}}
<p><a href="/">Home</a></p>
{{template "partials/footer" .}}{{end}}
EOF

cat > theme/templates/search.html <<'EOF'
{{define "partials/search-results"}}{{if .Query}}{{if .Hits}}<ul>{{range .Hits}}<li><a href="{{.Slug}}">{{.Title}}</a>{{with .Snippet}}<p>{{.}}</p>{{end}}</li>{{end}}</ul>{{else}}<p>No results for “{{.Query}}”.</p>{{end}}{{end}}{{end}}

{{define "search"}}{{template "partials/header" .}}
<h1>Search</h1>
<form action="/search" method="get"><input name="q" type="search" value="{{.Query}}"><button type="submit">Search</button></form>
<div id="search-results">{{template "partials/search-results" .}}</div>
<p><a href="/">Home</a></p>
{{template "partials/footer" .}}{{end}}
EOF

cat > theme/templates/stats.html <<'EOF'
{{define "stats"}}{{template "partials/header" .}}
<h1>Stats</h1>
<p>{{.Stats.Entries}} pages · {{.Stats.CrossLinks}} links · {{.Stats.DeadLinks}} red</p>
<p>{{.Stats.Verified}} verified · {{.Stats.Expired}} expired · {{.Stats.Unverified}} unverified</p>
<p><a href="/">Home</a></p>
{{template "partials/footer" .}}{{end}}
EOF

cat > theme/templates/notfound.html <<'EOF'
{{define "notfound"}}{{template "partials/header" .}}
<h1>Not found</h1>
<p>That page does not exist. Try <a href="/search">search</a>.</p>
<p><a href="/">Home</a></p>
{{template "partials/footer" .}}{{end}}
EOF
````

Finally, the stylesheet reads the generated custom properties. `theme/assets/`
is copied into the exported `assets/` directory (or the `asset_prefix`
directory) and served under `/assets/` (or that prefix) by
`hex gen docs --serve`:

````bash
cat > theme/assets/site.css <<'EOF'
body {
  max-width: var(--hex-max-width);
  margin: 2rem auto;
  padding: 0 1rem;
  font-family: var(--hex-font-sans);
  color: var(--hex-color-text);
  background: var(--hex-color-bg);
}
a { color: var(--hex-color-accent); }
header { display: flex; gap: 1rem; border-bottom: 1px solid var(--hex-color-border); }
EOF
````

`stats.html` is optional: without it, `/stats` answers with the themed 404 page
and no stats node appears in the graph. `search.html` is required for serving —
a theme without it makes `GET /search` a 500 — but the static export writes its
own self-contained search page either way. The search results fragment is the
one partial the renderer names itself (`partials/search-results`), which is why
that template file defines two names.

## Build the static site

Export the site. `--out` is replaced only after a successful build — pages are
rendered into a temporary tree and swapped in, and an existing `assets/`
directory (or `asset_prefix` directory) is kept — so stale pages never survive
while a frontend build that writes straight into `dist/assets` does. This
guide exports to `dist` (the `gen docs` default is `dist/wiki`):

```bash
hex gen docs --dir content --out dist
```

The command prints the artifact directory on success. The artifact is the full
site — pages, section and tag indexes, search and graph payloads, the theme's
assets:

```bash
find dist -type f | sort
```

```text
dist/404.html
dist/assets/site.css
dist/graph.json
dist/guides/getting-started/index.html
dist/guides/index.html
dist/index.html
dist/lexicon/index.html
dist/reference/cli/index.html
dist/reference/index.html
dist/search-index.json
dist/search/index.html
dist/stats/index.html
dist/tag/cli/index.html
dist/tag/guides/index.html
dist/tag/reference/index.html
dist/tag/setup/index.html
dist/tags/index.html
```

Check the three payloads the frontend and maintenance views rely on. The graph
holds one node per page plus the optional stats route, and one link per resolved
wikilink; `section` is absent on a node no prefix claims:

```bash
cat dist/graph.json
```

```text
{"nodes":[{"slug":"/reference/cli","title":"CLI reference","section":"reference"},{"slug":"/guides/getting-started","title":"Getting started","section":"guides"},{"slug":"/stats","title":"Stats"}],"links":[{"source":"/guides/getting-started","target":"/reference/cli"},{"source":"/reference/cli","target":"/guides/getting-started"}]}
```

The search index is built in title order, holds content pages only, and gives
each document a directory-style URL for the static host:

```bash
grep -o '"url":"[^"]*"' dist/search-index.json
```

```text
"url":"/reference/cli/"
"url":"/guides/getting-started/"
```

And the landing page's counts come from the same build, so a red link or a
missing page shows up here before a reader finds it:

```bash
grep -o '2 pages · 2 links · 0 red' dist/index.html
```

```text
2 pages · 2 links · 0 red
```

Pages are written as `<slug>/index.html` with root-relative links, which is what
makes the output hostable at a domain root without a rewrite rule. `search/index.html`
is a small client-side page over `/search-index.json`: it matches the same
fields the command palette uses (`title`, `aliases`, `summary`, `tags`,
`infobox`, `body`) and links each hit's directory-style `url`. `404.html` is the
themed not-found page.

## Serve it and watch changes

`hex gen docs --serve` renders the same site live and blocks in the
foreground. `--dev` turns on watching (assets are always revalidated, so theme
edits show up on reload):

```bash
hex gen docs --dir content --serve --dev
```

It is silent by default — pass `--verbose` (or `--log-level info`) to see the
resolved site and request logs — and listens on `:8080` by default. From a
second terminal, check the routes and the alias behaviour:

```bash
for path in / /guides/ /guides/getting-started /reference/cli /tags /tag/setup \
  /lexicon /stats /search "/search?q=install" /search-index.json /api/graph \
  /assets/site.css /graph.json /install /quickstart /guides/getting-started/; do
  printf '%s %s\n' "$(curl -s -o /dev/null -w '%{http_code}' "http://localhost:8080$path")" "$path"
done
```

```text
200 /
200 /guides/
200 /guides/getting-started
200 /reference/cli
200 /tags
200 /tag/setup
200 /lexicon
200 /stats
200 /search
200 /search?q=install
200 /search-index.json
200 /api/graph
200 /assets/site.css
404 /graph.json
404 /install
404 /quickstart
404 /guides/getting-started/
```

Three deliberate differences between the served and exported site are visible
there. The graph is served at `/api/graph`; the file `/graph.json` only exists in
the export. `search/index.html` is an export-only fallback, while `/search` is
the theme's search template. And a slug is the URL when served
(`/guides/getting-started`), but a directory when exported
(`/guides/getting-started/`).

With `--dev`, editing a markdown file rebuilds the site after a short debounce;
reload the browser to see it. Change `acme run nightly` to `acme run weekly` in
`content/guides/getting-started.md`, save, and the next request serves the new
text. The watcher fingerprints the content tree (pages, `site.toml`, and
colocated `.lua` pipeline scripts), the theme's templates and assets (including
theme `.lua`/`.tl`/`.fnl` template scripts), and the project frontend; a reload
re-resolves the profile, so section, layout, Markdown, search, hook/block,
template-script, and asset changes land without a restart. Requests already
in flight finish against the snapshot they started with, and a broken edit is
logged while the previous site keeps serving.

## Style the site

The theme is plain `html/template` (Pug/Jade sources are also accepted through
[[Views]]; `.pug` is canonical and `.jade` an alias). Styling happens at three
levels:

- **Tokens** in `theme.toml` become CSS custom properties, inlined as
  `:root{--hex-color-accent:#0f766e;…}` in every page. Set a token once, use
  `var(--hex-…)` in the stylesheet. An unrecognised token key becomes
  `--hex-custom-<key>`.
- **Templates and partials** decide structure. Overriding a page means shipping
  the same base name (`entry.html`, or `entry.pug`/`entry.jade`); a `partials/` directory is
  a convention the theme and its pages share.
- **Per-section layouts** are a template branch, not an engine feature. The
  `entry.html` above sets `data-entry-layout="guide"` for guides and
  `"reference"` for everything else:

  ```bash
  grep -o 'data-entry-layout="[^"]*"' dist/guides/getting-started/index.html dist/reference/cli/index.html
  ```

  ```text
  dist/guides/getting-started/index.html:data-entry-layout="guide"
  dist/reference/cli/index.html:data-entry-layout="reference"
  ```

  This site uses the same hook: `docs/wiki/theme/templates/entry.html` gives
  guides a framed header and a numbered outline; the other sections keep the
  plain title-and-summary header and the same outline box, unnumbered.

A theme is also overlayable. `theme.FromDirectory` loads a layer and
`theme.Overlay(base, layer)` merges files, tokens, and template functions with
the later layer winning, so a brand layer can override `header.html` and
`color-accent` while inheriting every page template. That is app code rather
than CLI configuration; [[Site rendering and themes]] has the full contract,
template function list, and the view model for every page.

### Template scripts

A theme can carry server-side Lua, Teal, or Fennel helpers beside its
templates. Any `.lua`, `.tl`, or `.fnl` file under `theme/templates/` is loaded
before the templates are parsed and scoped to its directory and descendants:

```text
theme/templates/
├── helpers.lua          root scope: funcs + map data defaults
└── partials/
    ├── badge.tl         partials scope
    └── header.html
```

For example, a `theme/templates/helpers.lua` exporting `greeting` and `brand`
makes both available to every theme page; `local` definitions stay private, and
a theme view value (or handler map key) still overrides a script default.
`.gotmpl`, `.html`, opted-in Markdown templates, and Pug overrides share the
same scope. Scripts apply to the live preview and static export alike, and
`--dev` reloads when they change. The full rules, `SafeHTML`, embedding, and
limitations are in [[Lua template scripts]]; [[Template scripts]] builds a
colocated helper and component directory step by step.

## Add a frontend, or don't

The theme is one filesystem; a built frontend is another. hex embeds neither.
The framework ships no theme, CSS, JavaScript, or package manifest — the project
supplies them (`decision-11`, ADR-0023,
`docs/adr/0023-frontend-is-generator-scaffolding.md`). A theme can render a
complete site on its own; a frontend is for search, htmx, widgets, and Tailwind.

### In a hex application

`hex make docs` scaffolds the docs source this guide describes — a starter
page, a minimal theme with one template per page kind, the Vite frontend, and
the `just docs-*` recipes — under `docs/wiki/`. Run it from the project root,
build the frontend once, then render the artifact; no `--dir`/`--theme` flags
are needed because the generated `site.toml` declares the layout:

```bash
hex make docs
cd docs/wiki && pnpm install && pnpm run build
cd ../.. && hex gen docs --out dist/wiki
```

`hex make frontend` is the separate app-frontend generator. `--ts` selects the
Vite build variant; the default writes plain JavaScript with no build:

```bash
mkdir frontend-demo && cd frontend-demo
hex make frontend --ts
find . -type f | sort
```

```text
./.gitignore
./app/controller/home.go
./app/provider/disk.go
./app/provider/frontend.go
./app/provider/view.go
./config/disk.toml
./web/biome.json
./web/package.json
./web/public/.gitkeep
./web/resources/css/app.css
./web/resources/js/app.ts
./web/tsconfig.json
./web/views/layouts/main.gotmpl
./web/views/pages/home.gotmpl
./web/views/views.go
./web/vite.config.js
./web/vitest.config.js
```

Run in a bare directory, the command skips the `app/boot.go` wiring and falls
back to `example.com/app` for generated imports; the tree above is what it wrote.
The frontend source is collocated under `web/`, and `web/vite.config.js` reads
inputs from `web/resources/` and writes `../dist/web/css/app.css` and
`../dist/web/js/app.js`. In a scaffolded app the command also wires
`provider.Disk()` above `provider.Web()`, `AssetsFrom`/`Configure` above the
`// hex:web-provider` marker, and `provider.View()` above `// hex:providers`. An
app that serves its own docs can mount `hex/site/provider` on the same kernel
and hand it the configured asset set.

### In a docs-only project

A standalone docs site has no Go app, so there is nothing for the view half of
that generator to wire. Own a small Vite + Tailwind project instead — this is
what `docs/wiki/` and `examples/wiki/` do. `docs/wiki/vite.config.js` sets
`build.outDir = "../../dist/wiki/assets"`, empties that directory on each build,
and takes two Rollup inputs: `resources/js/app.js` and `resources/css/app.css`.
Because the output is already the artifact's asset directory, `site.toml`
points `assets` there and a static export to the same `--out` preserves that
directory while replacing the pages. From the `docs/wiki` project root:

```bash
pnpm install --frozen-lockfile
pnpm run build                    # vite → ../../dist/wiki/assets
cd ../..                          # repository root
hex gen docs --dir docs/wiki/content --out dist/wiki
```

The first two commands are the project's own toolchain, not hex. `hex gen docs`
only consumes the output directory — here, the same one it writes pages beside.
The example project mirrors this with `dist/wiki-example/assets`.

### Where the boundary falls

- **Theme assets** (`theme/assets/`) ship with the theme: code-highlighting CSS,
  icons, a favicon.
- **The built frontend** is a directory of static output declared by `assets`
  in `site.toml` or `--assets` on the command. A project that publishes a
  `dist/` artifact builds the frontend straight into `<out>/assets` — what
  hex's own `docs/wiki` does — so the export preserves it rather than copying;
  otherwise the conventional sibling `public/` is the fallback.
- Both are copied into `dist/assets/` by a build and served under `/assets/` by
  a serve. A project build overrides a same-named theme file in both the export
  and a live site. Set `asset_prefix` in `site.toml` to serve and export both
  under a custom prefix (for example `/static/`); the same prefix is reserved
  against redirect sources in serve and static builds alike.
- An unbuilt frontend is **not** an error. hex copies what the theme ships and
  leaves the missing frontend files missing; only URLs that name them 404.
- Embedding is the application's choice: `//go:embed all:public` and pass the
  `fs.FS` in, or serve `os.DirFS("public")`. The framework does neither for you.

The `asset` template function maps a logical name to its URL. Without a Vite
manifest it is a prefixer: `{{asset "site.css"}}` is `/assets/site.css`. Pass a
manifest-backed resolver as `render.Options.Asset` when your bundler emits one;
[[Assets]] documents the manifest shape and cache headers.

## Extend the build with hooks and blocks

Hooks are the build pipeline's filters and actions: rewrite markdown, drop a
page, reorder the site, re-extract a TOC, run a side effect after a render.
Blocks are `:::name` shortcodes rendered by `hex/site/lua` through the shared
Markdown builder. Both run at build or reload time only, never per request, and
the unified docs profile applies them in **every** profile-built path —
`hex gen docs` static export, `hex gen docs --serve` preview, and a
profile-backed app kernel. An app kernel wired with `site/provider` and
`site/lua/provider` runs that registry's Go and Lua hooks plus blocks, while a
direct `site.Build` caller supplies `Options.Hooks` and `Options.Extensions`
explicitly.

In an app kernel the hook registry comes from providers and freezes at Boot. A
standalone CLI or preview build constructs a fresh profile with a fresh registry
and loads Lua scripts from the profile's script source, which defaults to the
content source FS. Drop a script under the content tree — for example
`content/site.lua` — and its filters, actions, and blocks apply to export and
preview alike:

```lua
local site = require("site")

local ok, err = site.block("note", function(ctx)
  return '<aside class="note">' .. ctx.body .. "</aside>"
end)
if not ok then
  error(err)
end

ok, err = site.filter("markdown.html", function(html, page)
  return (html:gsub("TODO", '<span class="todo">TODO</span>'))
end)
if not ok then
  error(err)
end
```

A `:::note` block in a page now renders in both served and exported output, and
`TODO` in rendered HTML is wrapped on either path. Preview reloads rebuild
through the same profile builder, so script edits take effect on the next
reload. Library callers can pass explicit `Hooks`, `Blocks`, or `Scripts`
through `gen.DocsOptions`, `site/export.Options`, `site/preview.Options`, or
`sitecfg.ProfileOptions`. The hook catalogue, Go and Lua registration examples,
contexts, priority rules, and failure semantics are in [[Site hooks]]; the Lua
side is in [[Lua bindings]].

## Add an API docs tab

A docs site can publish an API reference from an OpenAPI document. This is
separate from the generated [[Site engine|site pages]]: the site emits an `/api`
page and serves or copies the spec, and a site-owned Scalar frontend bundle
renders it client-side — no CDN and nothing embedded in the hex binary.

Generate the OpenAPI 3.1 document from your model actions with
[[Model HTTP and OpenAPI|hex/model/http]] (default `GET /openapi.json`), then
commit it beside the content (for example `content/openapi.json`) or point at a
live `http(s)` URL:

```toml
[api]
spec = "openapi.json"
```

That is the whole opt-in. `hex gen docs` (and `hex gen docs --serve`) resolves
the local file relative to the content tree, copies it to
`api/openapi.json` (or `.yaml`) in the artifact, exports `api/index.html`, and
adds the API node to the graph. A remote `http(s)` URL is loaded by the browser
instead and no local spec artifact is written; the site does not fetch it at
build time. With `[api]` unset, the API tab, page, and spec artifact are absent.
A missing, empty, or unsupported spec source fails the build naming the spec.

The page only exists when the theme supplies an `api` template and the frontend
builds the Scalar `api` entry (the graph and `api.html` read `API.Enabled` and
`API.SpecURL`). `docs/wiki` and `examples/wiki/README.md` commit that pattern: the theme's `api.html` mounts `[data-api-reference]` with
`data-spec-url="{{.API.SpecURL}}"`, the header conditionally links `/api` when
`API.Enabled`, and the frontend entry `resources/js/api.js` imports
`@scalar/api-reference` so Vite emits `assets/js/api.js` and `assets/css/api.css`.
`just example-site` verifies `api/index.html` and `api/openapi.json` are present.

## Ship the artifact

For a docs site of your own, the CI step is your frontend build (when you have
one) followed by the export:

```bash
pnpm run build
hex gen docs --dir content --out dist
```

Then publish `dist/` at a domain root. Because the export uses root-relative
links and directory-style URLs, it needs no client-side router and no redirect
rules; a plain static host or object-store bucket is enough.

This repository's own site is the worked CI example. `just docs-site` performs
the frontend build (Vite → `dist/wiki/assets`), builds `./hex`, exports
`docs/wiki/content` to `dist/wiki` (preserving that asset directory), and
asserts that `index.html`, `search-index.json`, `graph.json`,
`assets/css/app.css`, `assets/js/app.js`, and `stats/index.html` exist and are
non-empty. CI runs that recipe on every push and pull request. The release
workflow runs it again and attaches a versioned `hex-docs-site-<tag>.tar.gz` to
the GitHub Release: the site is a release artifact, like the manpages. Nothing
is deployed to GitHub Pages and no `gh-pages` branch exists — see
[[Releasing hex]].

## Know the pitfalls

### Theme and assets resolve in a fixed order

Highest precedence first: the flag, then the content `site.toml` key (resolved
relative to the content directory, never the shell's working directory), then
the conventional siblings (`<content>/theme` then `<content>/../theme`;
`<content>/../public` then `<content>/public`). A project with no theme anywhere
is an error:

```bash
hex gen docs --dir content --theme missing-theme --out /tmp/no-site
```

```text
error: gen docs: site export: site: theme "missing-theme" (pass --theme, set theme in site.toml, or add a theme/ dir next to your content): theme: templates dir: open .: no such file or directory
```

A set flag is returned verbatim, so a typo is a clear error rather than a silent
fallback. A `site.toml` assets key or conventional `public/` directory that does
not exist is treated as "no built frontend", not as a failure; a `--assets` flag
is not probed for existence first, so a typo there fails the run.

### An unbuilt frontend is silent

The same rule makes a missing frontend build easy to miss: the site builds, the
theme's assets ship, and only the frontend's own URLs 404. On the scratch site,
`public/` does not exist yet, so the export contains just the theme's stylesheet:

```bash
hex gen docs --dir content --out dist
find dist/assets -type f | sort
```

```text
dist/assets/site.css
```

Create a frontend output file and rebuild; it is copied alongside the theme's
files:

```bash
mkdir -p public/css
printf 'body { background: #fafafa; }\n' > public/css/app.css
hex gen docs --dir content --out dist
find dist/assets -type f | sort
```

```text
dist/assets/css/app.css
dist/assets/site.css
```

Make the frontend build a prerequisite of the site build in CI, and assert the
files you expect after the export — a missing `public/` is not a build error.

### A theme must supply the page templates

The renderer looks templates up by name at render time. A missing required page
fails the build with the template name in the error — for example
`render: execute index: view: no template "index"`, followed by the templates it
did load. Supply `index`,
`entry`, `section`, `tag`, `tags`, `lexicon`, and `notfound`; add `stats` to get
`/stats`, and `search` if you intend to serve the site.

### An alias is a name, not a URL

`/install` and `/quickstart` are 404 above even though both aliases resolve in
wikilinks and search, and the page is reachable at its slug. Aliases make a page
findable and linkable; they do not create routes.

A moved page keeps its old URLs with `redirect_from`, which lists retired
routes on the page that replaced them. Add it to the Getting started
frontmatter:

````yaml
---
title: Getting started
summary: "Install Acme and run your first job."
aliases: [install, quickstart]
redirect_from: [/install, /quickstart]
tags: [guides, setup]
owner: "@acme/team-docs"
verified_until: 2027-06-08
---
````

Rebuild and both old paths become standalone redirect stubs:

```bash
hex gen docs --dir content --out dist
ls dist/install/index.html dist/quickstart/index.html
```

Each stub carries a meta refresh and a canonical link to
`/guides/getting-started/`, plus `noindex`, and no theme chrome. Serving the
same tree (`hex gen docs --serve`) answers `301 Moved Permanently` for both
paths and keeps the query string.

For a move that cannot live on the target entry — a section landing page or a
generated page — declare it explicitly in `content/site.toml`:

```toml
[[redirects]]
from = "/old-guides"
to = "/guides/"
```

Both frontmatter `redirect_from` and `[[redirects]]` are validated at build
time. A source cannot be empty, the site root, a reserved route (`/search`,
`/tags`, `/stats`, the configured asset tree — `/assets/…` by default — or a
tag page), an entry or section route, declared twice, or its own target; a
target must be a published page or a configured section. Redirects are routing metadata, never content: they stay
out of search, the graph, the lexicon, and stats, and they cannot shadow a
wikilink. Serve (`hex gen docs --serve`) and the static export use the same
validated mappings: serve answers `301` for both config and frontmatter sources,
and the export writes the same standalone stubs at each retired route. See
[[Site engine]] for the full rule list.

### Search has a byte budget

`[search] index_budget` caps the encoded payload. Documents are added in title
order until the next one would exceed the budget; that document is dropped, so
the artifact stays inside the budget rather than growing without bound. Set
`index_budget = 400` in the existing `[search]` table and rebuild:

```bash
perl -pi -e 's/index_budget = 0/index_budget = 400/' content/site.toml
hex gen docs --dir content --out dist
wc -c dist/search-index.json
grep -o '"id":"[^"]*"' dist/search-index.json
```

```text
     367 dist/search-index.json
"id":"/reference/cli"
```

Only the first document fits; `Getting started` is absent from the payload and
therefore from the browser palette. Restore `index_budget = 0` when you are
done. The server-side search (`/search` while serving) is not budgeted — the
budget is the browser artifact only.

### Section prefixes decide the index

A declared prefix claims everything beneath it: `content/guides/deep/advanced.md`
still has the `guides` section and appears on `/guides/`. A page outside every
prefix still builds, but no section index lists it. Add a page under an
undeclared directory and one at the content root:

```bash
mkdir -p content/notes
printf '%s\n' '---' 'title: Loose note' 'summary: "No section."' '---' '' '# Loose note' > content/notes/loose.md
printf '%s\n' '---' 'title: Orphan' 'summary: "Root page."' '---' '' '# Orphan' > content/orphan.md
hex gen docs --dir content --out dist
ls dist/notes/loose/index.html dist/orphan/index.html
grep -o '{"slug":"/notes/loose"[^}]*}' dist/graph.json
```

```text
dist/notes/loose/index.html
dist/orphan/index.html
{"slug":"/notes/loose","title":"Loose note"}
```

Both pages exist at their own URLs, neither has a section, and `/` does not list
them. If root or uncategorised pages belong in the reading order, declare a
root fallback section with `prefix = "/"`; a more specific prefix still wins.
Remove the scratch pages and rebuild when done.

### Markdown defaults and strict frontmatter

Docs pages use the shared view Markdown defaults: GFM, footnotes, typographer,
linkify, and class-based chroma highlighting are on; definition lists, raw HTML
(`unsafe`), and heading attributes are off. `[markdown]` overrides in
`site.toml` apply identically to export and preview; heading attributes have no
`site.toml` key and stay at the shared off default. Frontmatter is strict, so
a leading `---` fence must close and contain a YAML mapping; malformed or
unterminated frontmatter that a tolerant parser might have rendered now fails
the build naming the file. Literal `{{` in `.md` prose, code fences, and inline
code stays literal because the docs profile never enables
`WithMarkdownTemplates`. See [[Views]] for the full defaults table and migration
notes.

### Serve and export expose different names

`graph.json` is an export artifact; a served site answers `/api/graph` with the
same payload. `/search` is a theme page when served, but the export always
writes its own `search/index.html`. Test whichever mode you ship.

## Where to go next

- [[Site engine]] — entries, sections, tags, the lexicon, stats, wikilinks, and
  the config surfaces.
- [[Site rendering and themes]] — the full template contract, view models, token
  fields, overlay, and the search/graph payload shapes.
- [[Site hooks]] — every filter and action, from Go and Lua.
- [[Views]] — the page, Markdown, strict frontmatter, and template-bundle
  pipeline the site builds on.
- [[Content]] — the compatibility facade over that page loader for existing
  `hex/content` code.
- [[Search]] — the server-side index, drivers, and query modes behind `/search`.
- [[Assets]] — the serving layer, Vite manifest resolution, and cache policy.
- [[hex gen]] — every `gen docs` flag and the resolution rules these commands
  share.
- [[Releasing hex]] — the release artifact and its CI job.
- [Guides](/guides/) — the rest of the task-oriented walkthroughs.
