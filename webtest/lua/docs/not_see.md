Assert the last response body does not contain `text`.

The assertion reports through the driver's `testing.TB`; on the HTTP tier a
failure includes the last request, status, and a bounded body dump without
headers. Returns `(true, nil)` on success or `(nil, errTable)` when no driver is
configured or `text` is not a string.
