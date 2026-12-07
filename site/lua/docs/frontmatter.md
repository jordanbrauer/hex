A page's fully decoded frontmatter: the value passed to `entry.frontmatter`.

`title` and `summary` are the page's display title and short description;
`aliases` are alternate titles wikilinks may resolve to; `tags` are the page's
categories; `owner` is the CODEOWNERS-style handle; `verified_until` is an
RFC 3339 timestamp, or `""` when the page carries no freshness deadline;
`infobox` is the ordered metadata card; and `extra` holds every frontmatter key
the engine does not interpret.

Mutate the table and return it. Keys you leave alone keep their incoming value,
and a `verified_until` you set must parse as RFC 3339.
