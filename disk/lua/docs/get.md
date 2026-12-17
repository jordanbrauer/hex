Read the file at `path` and return its contents as a byte string.

Returns `(content, nil)` on success. A missing file returns
`(nil, errTable)` whose rendered message carries `disk: not found`; other
driver failures keep the driver message in the structured error table.
