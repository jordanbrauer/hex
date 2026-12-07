One page as a page context sees it: identity plus the artifacts the hook owns.

`slug`, `title`, `summary`, `source_path`, `section`, `meta` and `flags` are
always present. `html`, `plaintext` and `toc` appear only in the hook that owns
that artifact — `markdown.html`, `page.plaintext`, `page.toc` — and in
`page.rendered`, which sees the finished page.

The table is read-only by convention: change the corpus by returning a
replacement (`entry.finalized` returns this record, and only its title, summary,
meta and flags apply). `slug` is the page URL and the corpus' link key, so
returning a different one fails the build; `source_path` and `section` are
scan-owned and informational.
