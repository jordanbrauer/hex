Read the file at `path` and return its contents as a byte string.

Returns `(content, nil)` on success. A missing file returns
`(nil, message)` with `disk: not found`; other driver failures return the
driver's message.
