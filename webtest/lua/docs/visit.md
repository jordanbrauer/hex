Navigate the bound driver to `path`.

This is the driver-level counterpart of `page:visit()`. It replaces the last
response, document, current path, status, and body in the same way a client
request does; on the HTTP tier the same cookie jar and default headers apply.
Returns `(true, nil)` on success or `(nil, errTable)` when no driver is
configured or `path` is not a string.
