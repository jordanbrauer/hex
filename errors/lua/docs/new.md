Create an immutable error with an explicit code and inferred or selected kind.

`errors.new(code, message, options?)` derives the kind from the canonical code
names when possible (`invalid_argument`, `unauthorized`, `forbidden`,
`not_found`, `conflict`, `rate_limited`, `timeout`, `unavailable`) and
otherwise defaults to `internal`. Pass `options.kind` to choose a kind
explicitly. The optional `options` table also accepts `fields`, `attrs`,
`details`, `retryable`, and `visibility`.
