Replace documents by ID.

`documents` is an array of document tables, shaped like `search.add`'s.
Returns `(n, nil)` with the number of documents written, or `(nil, errTable)`
when the index rejects one.

Unknown IDs are inserted, so `search.update` also serves as an upsert. The
document replaces the previous one entirely: fields it omits are indexed as
empty.
