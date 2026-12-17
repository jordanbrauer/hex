Write `content` to `path`, replacing any existing file.

Missing parent directories are created. `content` is a byte string — Lua
strings may hold any byte, including zeros, so binary files work without
encoding. Returns `(true, nil)` on success and `(nil, errTable)` when the
write fails or `path` is invalid.
