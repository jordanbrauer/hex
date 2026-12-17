Return the byte length of the file at `path`.

Returns `(size, nil)` on success. A missing file, a directory, or a driver
failure returns `(nil, errTable)`.
