Remove documents by ID.

`ids` is an array of strings. IDs that do not exist are ignored, so deleting
twice is not an error. Returns `(true, nil)` on success and `(nil, errTable)`
when the index fails.
