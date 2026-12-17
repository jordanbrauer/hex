Write `value` under `key`.

`ttl_seconds` is optional: omit it (or pass 0 or `nil`) for an entry that
does not expire, or pass the lifetime in seconds. Returns `(true, nil)` on success
and `(nil, errTable)` when the backend fails.
