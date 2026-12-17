Remove the file at `path`.

Deleting a file that does not exist is not an error. Returns `(true, nil)`
on success and `(nil, errTable)` when the driver fails or `path` is invalid.
This is a file operation: directory removal is not bound yet.
