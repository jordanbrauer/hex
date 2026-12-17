One structured validation failure in an error's `fields` array.

Fields mirror `hex/errors.FieldError`: `field` is the canonical input field,
`path` is the full validation path with the leaf last, `code` is the rule or
issue code, and `message` is a human-readable, safe-to-expose message.
