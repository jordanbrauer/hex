---
title: Identifiers
summary: "Generating UUID v4/v7, ULID, and KSUID strings with hex/id, plus Parse and Kind for identifying an ID format."
aliases: [id, hex/id, identifiers, UUID, UUIDv4, UUIDv7, ULID, KSUID, identifier, ID generation, id.Kind]
tags: [reference, utilities, identity]
owner: "@jordanbrauer"
verified_until: 2027-06-08
infobox:
  package: "`hex/id`"
  related: "[[Model]], [[Auth]], [[Session]]"
---

# Identifiers

`hex/id` generates identifier strings with one consistent API and identifies
their format. It covers the four formats hex applications reach for most:

- **UUID v4** — random 128-bit ID with no time component.
- **UUID v7** — time-sortable 128-bit ID (RFC 9562).
- **ULID** — 128-bit time-sortable ID encoded as 26-character Crockford base32.
- **KSUID** — 27-character time-sortable ID.

Prefer UUID v7 or ULID for new tables: both sort by insertion time, which
helps index scans without giving up global uniqueness. The package wraps
`github.com/google/uuid`, `github.com/oklog/ulid/v2`, and
`github.com/segmentio/ksuid`; it has no provider, binding, or configuration.

## When to use it

- Generating primary keys or correlation identifiers as strings.
- Identifying whether an Opaque ID received in a log, request, or record is a
  UUID, ULID, or KSUID before parsing or validating it further.

Do not use `id` as an authentication or authorization decision by itself —
`Parse` recognizes the string shape, not whether the ID belongs to a record.
See [[Auth]] and [[Session]] for authentication primitives.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `UUIDv4` | `func UUIDv4() string` | Random UUID v4 string (`uuid.NewString`). |
| `UUIDv7` | `func UUIDv7() string` | Time-sortable UUID v7 string. Falls back to a v4 string if UUID v7 randomness generation fails. |
| `ULID` | `func ULID() string` | 26-character Crockford base32 ULID using `ulid.Now()` and `crypto/rand`. |
| `KSUID` | `func KSUID() string` | 27-character KSUID string (`ksuid.New().String()`). |
| `Parse` | `func Parse(s string) Kind` | Detects the format by length and parser: 36 characters as UUID, 26 as ULID, 27 as KSUID; returns `KindUnknown` when none matches. |
| `Kind` | `type Kind int` | Identifier scheme: `KindUnknown`, `KindUUID`, `KindULID`, `KindKSUID`. |
| `Kind.String` | `func (k Kind) String() string` | Returns `"unknown"`, `"uuid"`, `"ulid"`, or `"ksuid"`. |

`Parse` reports `KindUUID` for both UUID v4 and v7 because they share the same
36-character string shape. It does not verify version bits or check that the ID
exists. Generation functions return strings and do not return errors; `UUIDv7`
only has the documented v4 fallback on randomness failure.

## Example

```go
package main

import (
	"fmt"

	"github.com/jordanbrauer/hex/id"
)

func main() {
	fmt.Println(id.Parse("018f5c7a-1f8e-7d3b-9a1c-2b3d4e5f6a7b"))
	fmt.Println(id.KindUUID)
}
```

```text
uuid
uuid
```

## Failure modes and edge cases

| Situation | Result |
|---|---|
| Input does not match a known length/format | `id.KindUnknown`, whose `String()` is `"unknown"`. |
| UUID v4 passed to `Parse` | `id.KindUUID`; versions are not distinguished. |
| UUID v7 randomness failure | `UUIDv7` falls back to a random UUID v4 string. |
| ID used to authorize a record | Not a security check; `Parse` only identifies the format. |

## References

- GoDoc: [`hex/id`](https://pkg.go.dev/github.com/jordanbrauer/hex/id)
- Source: `id/id.go`
- Tests: `id/id_test.go`
- Related: [[Model]], [[Auth]], [[Session]]
