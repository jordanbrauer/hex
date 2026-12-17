List the immediate children of the directory at `prefix`, not recursively.

`prefix` is optional: omit it, or pass `""` or `"."`, for the disk root.
Returned names are relative to the disk root and forward-slash-separated,
including the prefix (e.g. `"notes/a.txt"`). Returns an array table of
strings, and `(nil, errTable)` when the directory is missing or the driver
fails.

Teal's function types have no optional-argument syntax, so the generated
stub declares `prefix` as required; Teal scripts pass `""` to list the
disk root.
