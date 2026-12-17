Publish `body` as a message on `topic`.

The backend assigns the message ID that `publish` returns. The body is
written as raw bytes; JSON-encode structured data on the Lua side first.

Returns the message ID and `nil` on success; `(nil, errTable)` when no backend
is configured, an argument is missing or not a string, or the backend rejects
the publish.
