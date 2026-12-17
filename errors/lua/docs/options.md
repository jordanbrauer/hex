Optional constructor metadata for error definitions.

`kind` overrides the default kind for `errors.new` (the kind helpers fix it),
`fields` attaches structured validation failures, `attrs` supplies structured
attributes and message-template values, `details` carries explicitly public
extension data, `retryable` overrides the kind-derived retryability hint, and
`visibility` selects `"public"` or `"internal"`. Unknown keys and wrong value
types are rejected.
