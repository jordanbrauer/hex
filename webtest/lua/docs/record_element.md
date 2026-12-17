An element selection table returned by `webtest.find` and `page:find`.

Assertion methods return the same table for chaining; `attr` and `text` read
values; `find`, `first`, and `nth` narrow to a new element table. The final
four methods are browser-only element interactions gated by the driver's
capabilities: on the HTTP tier they return an unsupported-capability error.
