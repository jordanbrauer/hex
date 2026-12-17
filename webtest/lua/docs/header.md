Add a default request header applied to every later HTTP request.

This is the HTTP-tier counterpart of `webtest.Client.Header` and preserves the
same append semantics: repeated calls with the same name send all values.
Headers persist for the life of the client, so in a shared `bdd/lua` suite a
header set in one scenario remains set in the next. Request headers are not
part of the portable driver seam; calling this with a non-HTTP driver returns
`(nil, errTable)`.

Returns `(true, nil)` on success or `(nil, errTable)` when no driver is
configured, the driver is not `*webtest.Client`, or an argument has the wrong
type.
