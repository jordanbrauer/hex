---
title: String helpers
summary: "Stateless identifier casing, URL slugs, rune-safe truncation, and English singular/plural helpers from hex/str."
aliases: [str, hex/str, string helpers, casing, slug, truncate, inflection, plural, singular, pascal case, camel case, snake case, kebab case, title case]
tags: [reference, utilities, strings]
owner: "@jordanbrauer"
verified_until: 2027-06-08
infobox:
  package: "`hex/str`"
  related: "[[Model]], [[Internationalisation]]"
---

# String helpers

`hex/str` provides stateless string utilities: identifier casing, URL slugs,
truncation, and English singular/plural forms. Like the other hex utility
packages, it has no provider, container binding, configuration, or mutable
package state.

The inflection helpers wrap `github.com/jinzhu/inflection` and are intended for
code-level names and English fallbacks. For user-facing translations use
[[Internationalisation|hex/i18n]], not `str`. The [[Model]] layer and the
scaffolder use these helpers for package, table, collection, file, and surface
names; see [[Model]] for the naming conventions they implement.

## When to use it

- Converting generated or authored identifiers between `PascalCase`,
  `SnakeCase`, `KebabCase`, and slugs.
- Deriving English plural/singular table, collection, and foreign-key names.
- Truncating display strings by rune count without splitting a multi-byte
  character.

Do not use `str` for locale-aware formatting, translation, or natural-language
grammar beyond English singular/plural forms.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `PascalCase` | `func PascalCase(s string) string` | Splits on `-`, `_`, spaces, and camelCase boundaries; title-cases each word and lowercases the rest. `"HTTPServer"` becomes `"HttpServer"`. Empty input returns `""`. |
| `CamelCase` | `func CamelCase(s string) string` | `PascalCase` with the first rune lowercased: `"user-account"` becomes `"userAccount"`. |
| `SnakeCase` | `func SnakeCase(s string) string` | Lowercase words joined with `_`: `"userAccount"` becomes `"user_account"`. |
| `KebabCase` | `func KebabCase(s string) string` | Lowercase words joined with `-`: `"userAccount"` becomes `"user-account"`. |
| `TitleCase` | `func TitleCase(s string) string` | Splits on `-`, `_`, `.`, and space; uppercases the first rune of each word and preserves interior casing: `"user-account"` becomes `"User Account"`, `"HTTPServer"` stays `"HTTPServer"`. |
| `Slug` | `func Slug(s string) string` | Lowercases; runs of non-letter/non-digit characters collapse to one `-` and leading/trailing hyphens are trimmed. `"Hello, World!"` becomes `"hello-world"`. |
| `Truncate` | `func Truncate(s string, limit int) string` | Rune-safe maximum of `limit` runes, with `…` counting toward the limit. A non-positive limit returns `""`; `limit == 1` returns `"…"`; strings at or under the limit are unchanged. |
| `Singular` | `func Singular(s string) string` | English singular form via `jinzhu/inflection`, with a doubled-z correction so `"buzzes"` becomes `"buzz"`. |
| `Plural` | `func Plural(s string) string` | English plural form via `jinzhu/inflection`, with a doubled-z correction so `"buzz"` becomes `"buzzes"`. |

`PascalCase`, `CamelCase`, `SnakeCase`, `KebabCase`, and `TitleCase` return
`""` for empty input. `Slug` accepts Unicode letters and digits; it is not
transliteration.

## Example

```go
package main

import (
	"fmt"

	"github.com/jordanbrauer/hex/str"
)

func main() {
	fmt.Println(str.PascalCase("user_account"))
	fmt.Println(str.SnakeCase("HTTPServer"))
	fmt.Println(str.Slug("Hello, World!"))
	fmt.Println(str.Plural("policy"))
	fmt.Println(str.Truncate("hello", 4))
}
```

```text
UserAccount
http_server
hello-world
policies
hel…
```

## Failure modes and edge cases

| Situation | Result |
|---|---|
| Empty input to a casing helper | `""`. |
| Acronym in `PascalCase`/`CamelCase`/`SnakeCase`/`KebabCase` | Split as a word and lowercased: `"HTTPServer"` → `"HttpServer"` / `"http_server"`. `TitleCase` keeps its interior casing. |
| Non-positive `Truncate` limit | Empty string, not the original string. |
| `Truncate` needs to shorten at `limit == 1` | Returns only the ellipsis (`…`). |
| Multi-byte rune at the truncation boundary | Counted as one rune; the string is never split mid-character. |
| Irregular English noun outside the inflection table | `jinzhu/inflection` applies its English rules; do not rely on `str` for a domain-specific glossary. |

## References

- GoDoc: [`hex/str`](https://pkg.go.dev/github.com/jordanbrauer/hex/str)
- Source: `str/str.go`
- Tests: `str/str_test.go`
- Related: [[Model]], [[Internationalisation]], [[Artifact generation]]
