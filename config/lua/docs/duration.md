Read `key` as a duration, in seconds.

Go durations like `"30s"` or `"1m30s"` are loaded as `time.Duration`; this
returns the value in seconds as a Lua number. Multiply by `1000` for
milliseconds.

A missing key yields `0`, not an error.
