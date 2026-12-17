The immutable structured Lua error table shape.

Error tables carry `code`, `kind`, `message`, `attrs`, `fields`, `details`,
`retryable`, and `visibility`. The metatable provides `__tostring` (renders
`message`), `:with(attrs)` (returns a new table with attrs merged and the
message re-rendered), and `:wrap(cause)` (returns a new table with a local
cause). Neither method mutates the receiver. Traceback and Go internal metadata
are never encoded in the table.
