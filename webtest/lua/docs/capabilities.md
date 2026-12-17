Return the browser-only capabilities supported by the bound driver.

The result is a `{string:boolean}` map keyed by the shared capability names —
`wait_for`, `interactions`, `javascript`, `dialogs`, `screenshot`, and `html`.
On the HTTP tier every key is `false`. Browser-only page and element methods
return an error wrapping `browser.ErrUnsupportedCapability` when the matching
capability is absent, so a step can skip or branch on this map.

Returns `(capabilities, nil)` on success or `(nil, errTable)` when no driver is
configured.
