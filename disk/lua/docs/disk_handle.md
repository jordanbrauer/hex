A handle to one configured disk, as returned by `disk.mount`.

A handle is the Lua face of a named disk: a plain table carrying the module's
`get`, `put`, `delete`, `exists`, `list`, `url`, and `size` operations bound to
that disk, each returning the same `(value, err)` tuple. It holds no state
beyond the disk it was built for, so separate handles can be used side by side.
