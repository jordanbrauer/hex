Create an immutable error with kind `conflict`.

`errors.conflict(code, message, options?)` builds a structured error table for
a state conflict such as insufficient stock. Templates use `{name}` placeholders
filled from `attrs` (on the options table or later with `:with{...}`).
