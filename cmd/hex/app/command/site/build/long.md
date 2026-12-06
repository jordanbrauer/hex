Render the documentation site to static files.

The whole site is rendered through the same theme and render path
`hex site serve` uses — index, every entry, section pages, tags, the A-Z
lexicon, stats (when the theme ships a stats template), and a 404 — plus
the theme's static assets, /search-index.json, and /graph.json. Output
goes to OUT (default "dist"), which is wiped first. Serve the result with
any static file host; pages use root-relative links, so host it at the
domain root.

Flags:

  --out      output directory (default "dist")
  --theme    theme directory (default: site.toml theme, else <dir>/theme,
             else <dir>/../theme)
  --assets   built frontend directory copied into out/assets (default:
             site.toml assets, else <dir>/../public, else <dir>/public)

Theme and assets

A content tree carries its own layout when it wants one: site.toml may
set `theme` and `assets`, with paths relative to the content directory
(not the working directory):

  theme = "../theme"
  assets = "../public"

`hex site serve` resolves them by the same shared rule, so a project
that previews correctly builds correctly: the flag wins, then the
site.toml key, then the conventional sibling layout (<dir>/theme then
<dir>/../theme, <dir>/../public then <dir>/public). A project with no
theme anywhere is an error; a project with no built frontend is not —
with no assets directory, only the theme's own files are copied.

graph.json is the site's link graph — every page as a node, every
resolved wikilink as a source/target edge — and is exactly what a served
site returns from /api/graph.

Search in the static build is client-side: search/index.html ships a
small inline script that loads /search-index.json and filters page
titles, summaries, and text.
