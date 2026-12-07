Read and write files on the application's default disk.

A hex application configures named disks (the local filesystem in v1, with
cloud drivers to follow) and picks one default. This module exposes that
default disk to Lua — `require("disk")` has no disk-name argument, so
applications that need several disks address the others from Go.

Paths are relative to the disk root, forward-slash-separated, and may not
start with `/` or contain `.`/`..` segments — except `disk.list`'s prefix,
where `""` or `"."` means the root. `disk.put` creates missing parent
directories; `disk.list` is not recursive.

Content is byte-oriented: `disk.get` returns a Lua string and `disk.put`
accepts one, so binary files round-trip unchanged. Lua strings hold bytes,
not characters, and this module does not encode or decode them.

Every function returns the `(value, err)` tuple: the result and `nil` on
success, `nil` and a message on failure. A missing file is an error
(`disk: not found`) rather than `(nil, nil)`, matching hex/disk's Go API.

Command plugins (`.hex/command/*/run.lua`) run in their own environment
whose `require("disk")` is the lower-level plugin primitive
(`disk.write`, `disk.append`, ...) documented in hex(7). This module is the
application's default Disk.
