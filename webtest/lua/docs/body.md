Return the last response body as a string.

This is the driver-level counterpart of `page:body()`. On the HTTP tier the
body is the raw response body, not a re-rendered document. Returns `(body,
nil)` on success or `(nil, errTable)` when no driver is configured.
