Full-text search over the application's index from Lua.

The module wraps one opened `search.Index`. Its schema — field names,
weights, stemming — is fixed by the application when it opens the index, so
scripts supply documents, IDs and queries, never a schema.

A document is a table with a string `id` and a `fields` map from field name
to text: `{id = "guide", fields = {title = "Guides", body = "…"}}`.
`search.add` and `search.update` take an array of them. Fields outside the
schema are ignored unless the application opened a strict schema, in which
case the driver rejects the document.

A query is a table: `text` is the user-facing query, `mode` selects how its
terms combine (`"all"` is the default, `"any"` matches any term, `"phrase"`
requires the exact phrase), `limit` caps the page (the driver default is 10),
`offset` pages through the matches, and `fields` restricts the search to
named fields. `raw` is the driver-native escape hatch and overrides
`text`/`mode`; portable scripts never set it.

Results are `{total = n, hits = {{id = "…", score = 1.5, snippet = "…"}}}`.
`total` is the full match count and may exceed `#hits`; scores are relative
within one result set, so never compare them across queries or drivers.

Every function returns the `(value, err)` tuple: the result and `nil` on
success, `nil` and a structured error table on failure. A query with no match is not an
error — it returns `{total = 0, hits = {}}`.
