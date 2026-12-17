Return the last response status code as an integer.

This is the driver-level counterpart of `page:status()`. Returns `(status,
nil)` on success or `(nil, errTable)` when no driver is configured. On the HTTP
tier a call before any request has been sent fails the test through the
client's `testing.TB`, matching `webtest.Client.Status`.
