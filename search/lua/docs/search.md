Run one query against the index.

`q` is a query table. Only `text` is usually set; `mode` is `"all"` (the
default), `"any"` or `"phrase"`, `limit` caps the page, `offset` pages
through the matches, and `fields` restricts the search to named fields.
`raw` is a driver-native query string that overrides `text` and `mode`;
portable scripts never set it.

Returns `(results, nil)` with `{total = n, hits = {{id, score, snippet}}}`,
or `(nil, errTable)` when the mode is unknown or the driver fails. No match
is not an error: `total` is 0 and `hits` is empty.
