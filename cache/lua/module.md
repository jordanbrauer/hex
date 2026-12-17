Read and write the application cache from Lua.

Values are strings on the Lua side; hex/cache stores raw bytes, so
structured values should be JSON-encoded before caching.

Every function returns the `(value, err)` tuple: the result and `nil` on
success, `nil` and a structured error table on failure. `cache.get` reports a miss as
`(nil, nil)`, which is how a script distinguishes "absent" from "broken".

TTL arguments are in seconds; omit them for a persistent entry.
