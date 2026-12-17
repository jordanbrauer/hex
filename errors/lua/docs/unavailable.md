Create an immutable error with kind `unavailable`.

`errors.unavailable(code, message, options?)` builds a structured error table
for a temporarily unavailable dependency. The kind defaults to retryable unless
`options.retryable` overrides it.
