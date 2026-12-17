Return the value stored at `key`.

Returns `(value, err)`: the stored string on a hit, `(nil, nil)` on a
miss, and `(nil, errTable)` when the backend fails.
