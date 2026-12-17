Create an immutable error with kind `rate_limited`.

`errors.rate_limited(code, message, options?)` builds a structured error table
for throttled requests. The kind defaults to retryable unless `options.retryable`
overrides it.
