Raise a structured error table through Lua's error mechanism.

`errors.raise(err)` raises `err` itself (not a string) so protected-call
boundaries extract its code, kind, message, fields, attrs, details,
retryability, and visibility, while the Lua traceback stays local reporting
metadata. Passing a non-error value raises a structured `invalid_argument`
error table instead.
