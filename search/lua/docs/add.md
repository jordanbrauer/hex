Index new documents.

`documents` is an array of document tables: `{id = "guide", fields = {title =
"Guides"}}`. Returns `(n, nil)` with the number of documents indexed, or
`(nil, errTable)` when the index rejects one.

Adding an ID that already exists is an error — use `search.update` to replace
a document. When the application opened a strict schema, a field outside it
is rejected too.
