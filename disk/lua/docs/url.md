Return a publicly reachable URL for `path`.

Drivers with no URL scheme — including the local driver unless it was
configured with a URL prefix — return `(nil, errTable)` carrying
`disk: operation not supported by this driver`. A missing URL is reported
as an error rather than an absent value, so scripts should treat this
function as optional functionality.
