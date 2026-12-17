Create an immutable error with kind `internal`.

`errors.internal(code, message, options?)` builds a structured error table for
internal failures. Internal-kind errors default to `internal` visibility: their
table message is the generic `"internal error"` unless `options.visibility`
explicitly selects `"public"` (and the table never carries internal attrs,
tracebacks, or cause chains).
