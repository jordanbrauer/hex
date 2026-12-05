Render the documentation site to static files.

The whole site is rendered through the same theme and render path
`hex site serve` uses — index, every entry, section pages, tags, the A-Z
lexicon, and a 404 — plus the hashed theme assets and
/search-index.json. Output goes to OUT (default "dist"), which is wiped
first. Serve the result with any static file host; pages use
root-relative links, so host it at the domain root.

Search in the static build is client-side: search/index.html ships a
small inline script that loads /search-index.json and filters page
titles, summaries, and text.
