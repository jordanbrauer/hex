Create an immutable error with kind `invalid_argument`.

`errors.invalid(code, message, options?)` builds a structured error table for
malformed input or validation failures. Supply `{name}` placeholders in
`message` and their values through `attrs` (or `:with{...}` later).
