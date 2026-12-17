Atomically add `delta` to the numeric value at `key` and return the new
value.

A missing key is created with the value `delta`. Non-numeric existing
values fail with `(nil, errTable)`.
