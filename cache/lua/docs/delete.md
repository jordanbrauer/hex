Remove `key` from the cache.

Deleting a key that does not exist is not an error. Returns `(true, nil)`
on success and `(nil, errTable)` when the backend fails.
