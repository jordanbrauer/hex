Render the documentation site to static files.

The whole site is rendered through the same theme and render path
`hex site serve` uses — index, every entry, section pages, tags, the A-Z
lexicon, and a 404 — plus the theme's static assets,
/search-index.json, and /graph.json. Output goes to OUT (default "dist"),
which is wiped first. Serve the result with any static file host; pages use
root-relative links, so host it at the domain root.

Flags:

  --out      output directory (default "dist")
  --theme    theme directory (default: <dir>/theme)
  --assets   built frontend directory copied into out/assets

graph.json is the site's link graph — every page as a node, every
resolved wikilink as a source/target edge — and is exactly what a served
site returns from /api/graph.

Search in the static build is client-side: search/index.html ships a
small inline script that loads /search-index.json and filters page
titles, summaries, and text.
