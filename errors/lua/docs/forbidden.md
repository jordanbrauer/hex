Create an immutable error with kind `forbidden`.

`errors.forbidden(code, message, options?)` builds a structured error table for
an authenticated caller that lacks permission. The optional `options` table
attaches fields, attrs, details, retryability, or visibility.
