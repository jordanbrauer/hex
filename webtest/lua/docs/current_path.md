Return the path of the most recent navigation or request.

This is the driver-level counterpart of `page:current_path()`. It returns the
requested path, not a redirect target, and an empty string before the first
request. Returns `(path, nil)` on success or `(nil, errTable)` when no driver is
configured.
