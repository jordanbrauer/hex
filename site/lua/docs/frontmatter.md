A page's fully decoded frontmatter: the value passed to `entry.frontmatter`.

`title` and `summary` are the page's display title and short description;
`aliases` are alternate titles wikilinks may resolve to; `redirect_from` lists
retired route paths that permanently redirect to this page — URLs, not
wikilink names; `tags` are the page's categories; `owner` is the
CODEOWNERS-style handle; `verified_until` is an RFC 3339 timestamp, or `""`
when the page carries no freshness deadline; `infobox` is the ordered metadata
card; and `extra` holds every frontmatter key the engine does not interpret.

Mutate the table and return it. Keys you leave alone keep their incoming value,
so leaving `redirect_from` out preserves the authored redirects; returning a
replacement `redirect_from` list replaces it outright, and `{}` clears it. A
`verified_until` you set must parse as RFC 3339. Redirect sources you set are
validated like frontmatter `redirect_from` and fail the build when invalid.
