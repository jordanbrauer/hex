Create an immutable error with kind `timeout`.

`errors.timeout(code, message, options?)` builds a structured error table for
an operation that exceeded its deadline. The kind defaults to retryable unless
`options.retryable` overrides it.
