Return a bounded diagnostic for the current browser page.

This is the browser-tier counterpart of `browser.Driver.Dump`: it reports
the last navigation path, status code, and a bounded rendered HTML body.
Headers, request headers, and cookies are never included. The browser binding
in `hex/webtest/browser/lua` caps the dump size and also appends it to failed
browser interactions.

Diagnostics are browser-only. On the HTTP tier, or when the bound browser
seam does not expose `Dump`, this returns an error wrapping
`browser.ErrUnsupportedCapability`.

Returns `(dump, nil)` on success or `(nil, errTable)` when no browser
diagnostics are configured.
