---
title: Hashing
summary: "Argon2id password hashing in standard PHC format and hex-encoded HMAC-SHA256/512 helpers with constant-time verification from hex/hash."
aliases: [hash, hex/hash, hashing, password hashing, argon2id, argon2id PHC, PHC, password hash, HMAC, HMACSHA256, HMACSHA512, HashPassword, VerifyPassword, ErrMismatch]
tags: [reference, security, cryptography]
owner: "@jordanbrauer"
verified_until: 2027-06-08
infobox:
  package: "`hex/hash`"
  related: "[[Auth]], [[Crypt]], [[Threat model and security checklist]]"
---

# Hashing

`hex/hash` provides password hashing with Argon2id and HMAC signature helpers.
Passwords are stored as self-describing standard PHC strings with the
parameters and random salt embedded, so verification is portable across
languages and libraries. HMAC helpers return hex-encoded MACs and compare them
in constant time.

The package is stateless — no provider, container binding, or configuration.
For authenticated encryption of application data (not passwords), use
[[Crypt]]. For the authentication boundary that consumes these hashes, see
[[Auth]] and the [[Threat model and security checklist]].

## When to use it

- Hashing a new user password with `HashPassword`, or verifying a submitted
  password against a stored PHC hash with `VerifyPassword`.
- Validating stored Argon2id hashes at load time without paying the hashing
  cost, using `ValidatePasswordHash`.
- Computing and checking HMAC-SHA256 or HMAC-SHA512 signatures.

Do not use `hash` to hash passwords with a fast general-purpose digest, and do
not reuse a password hash as an encryption key. Generated entries should use
Argon2id; bcrypt verification compatibility in `hex/auth/file` is separate and
foreign to this package.

## Password hashing API

`Argon2Params` controls Argon2id cost and output sizes:

| Field | Type | Unit | Default |
|---|---|---|---|
| `Memory` | `uint32` | KiB | `19 * 1024` (19 MiB) |
| `Time` | `uint32` | iterations | `2` |
| `Parallelism` | `uint8` | lanes | `1` |
| `SaltLength` | `uint32` | bytes | `16` |
| `KeyLength` | `uint32` | bytes | `32` |

`DefaultArgon2Params` returns a fresh value matching OWASP 2024 guidance, so
mutating the returned struct never changes another caller's defaults. Dial the
parameters by copying default params and passing them to `HashPasswordWith`.

| Symbol | Signature | Notes |
|---|---|---|
| `Argon2Params` | `type Argon2Params struct` | Tuning knobs above. |
| `DefaultArgon2Params` | `func DefaultArgon2Params() Argon2Params` | Fresh OWASP-recommended defaults. |
| `HashPassword` | `func HashPassword(password string) (string, error)` | Argon2id PHC hash using the defaults. Empty password is an error. Each call uses a fresh random salt, so hashing the same password twice yields different strings. |
| `HashPasswordWith` | `func HashPasswordWith(password string, p Argon2Params) (string, error)` | Same with explicit parameters. Rejects empty passwords and out-of-range parameters: `Memory` 1–262144 KiB, `Time` 1–128, `Parallelism` 1–64, `SaltLength` at least 8, `KeyLength` at least 16. |
| `ValidatePasswordHash` | `func ValidatePasswordHash(encoded string) error` | Parses and validates a PHC Argon2id string (version, parameter bounds, base64 salt/key, minimum lengths) without running Argon2. |
| `VerifyPassword` | `func VerifyPassword(password, encoded string) error` | Verifies against a PHC hash. Empty password or malformed encoded hash returns a format/input error; a wrong password returns `ErrMismatch`, checked with `errors.Is`. |
| `ErrMismatch` | `var ErrMismatch = errors.New("hash: password mismatch")` | Distinct from malformed-input errors so callers can count real mismatches. |

The encoded format is:

```text
$argon2id$v=19$m=19456,t=2,p=1$<base64-salt>$<base64-key>
```

The salt and key use unpadded standard Base64 (`base64.RawStdEncoding`), not
URL-safe Base64.

`HashPasswordWith` embeds the chosen parameters, and `VerifyPassword` reads them
back out, so verification does not need the original `Argon2Params` value.
The maximums are also applied when parsing a stored hash; an otherwise
well-formed PHC string with parameters outside those bounds is rejected.

## HMAC API

| Symbol | Signature | Notes |
|---|---|---|
| `HMACSHA256` | `func HMACSHA256(key, msg []byte) string` | Returns lowercase hex `HMAC-SHA256(key, msg)`. |
| `HMACSHA512` | `func HMACSHA512(key, msg []byte) string` | Returns lowercase hex `HMAC-SHA512(key, msg)`. |
| `VerifyHMACSHA256` | `func VerifyHMACSHA256(key, msg []byte, mac string) bool` | Constant-time compares `mac` (hex string) against the computed HMAC. |
| `VerifyHMACSHA512` | `func VerifyHMACSHA512(key, msg []byte, mac string) bool` | Same for SHA-512. |

The verify helpers decode both hex strings before a constant-time compare, so a
malformed or non-hex MAC returns `false` rather than an error. Use a
constant-time verify helper; do not compare MAC strings with `==`.

## Example

```go
package main

import (
	"errors"
	"fmt"

	"github.com/jordanbrauer/hex/hash"
)

func main() {
	encoded, err := hash.HashPassword("correct horse battery staple")
	if err != nil {
		panic(err)
	}
	if err := hash.VerifyPassword("correct horse battery staple", encoded); err != nil {
		panic(err)
	}
	if err := hash.VerifyPassword("wrong", encoded); errors.Is(err, hash.ErrMismatch) {
		fmt.Println("mismatch")
	}

	mac := hash.HMACSHA256([]byte("key"), []byte("message"))
	fmt.Println(hash.VerifyHMACSHA256([]byte("key"), []byte("message"), mac))
	fmt.Println(hash.ValidatePasswordHash(encoded) == nil)
}
```

```text
mismatch
true
true
```

## Failure modes and gotchas

| Situation | Result |
|---|---|
| Empty password to `HashPassword`, `HashPasswordWith`, or `VerifyPassword` | Error (`hash: password is empty`). |
| Password does not match a well-formed hash | `ErrMismatch`; use `errors.Is`. |
| Malformed, wrong-algorithm, wrong-version, or out-of-bounds PHC string | Error from `ValidatePasswordHash` or `VerifyPassword`; never a mismatch. |
| Out-of-bounds `Argon2Params` | `HashPasswordWith` rejects before hashing (no clamping). |
| Non-hex or malformed `mac` to a verify helper | `false`, not an error. |
| Random salt generation fails | The error propagates from `HashPasswordWith`; Base64 encoding itself cannot fail. |

## References

- GoDoc: [`hex/hash`](https://pkg.go.dev/github.com/jordanbrauer/hex/hash)
- Source: `hash/password.go`
- Tests: `hash/password_test.go`
- ADR: ADR-0037 (`docs/adr/0037-auth-sessions-and-typed-authorization.md`)
- Related: [[Auth]], [[Crypt]], [[Threat model and security checklist]], [[Authorize requests with auth]]
