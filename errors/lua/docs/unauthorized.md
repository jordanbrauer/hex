Create an immutable error with kind `unauthorized`.

`errors.unauthorized(code, message, options?)` builds a structured error table
for missing or invalid authentication. The optional `options` table attaches
fields, attrs, details, retryability, or visibility at construction time.
