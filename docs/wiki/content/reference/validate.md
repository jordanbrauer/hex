---
title: Validation
summary: "The zog-backed schema validator: builders, Parse and Validate, issue shapes, ToError with shared FieldErrors and hex/errors codes, and rendering validation failures as canonical errors / HTTP problem+json."
aliases: [validate, hex/validate, validation, schema, validator, zog, input validation]
tags: [reference, validation]
verified_until: 2027-06-08
infobox:
  package: "`hex/validate`"
  related: "[[HTTP server]], [[Container]], [[Configuration]], [[Model]]"
---

# Validation

`hex/validate` is a hex-namespaced entrypoint for
[zog](https://github.com/Oudwins/zog), a Zod-style schema parser and validator.
Zog is already idiomatic Go, so the wrapper is thin by design: it re-exports the
common builder functions and issue types for a stable import path, and adds one
hex-specific helper, `ToError`, that turns an issue list into a typed
`hex/errors` error carrying `CodeInvalidArgument`, `KindInvalidArgument`, and
one shared `FieldError` per issue.

The expressive API — `Required`, `Email`, `Min`, `OneOf`, `Transform`, custom
tests — is zog's. The wrapper does not wrap each method; it hands you zog's own
schema values. Import `github.com/Oudwins/zog` directly for anything the
re-export table below does not name.

The vocabulary: a **schema** validates one value; a **shape** maps struct fields
to schemas; an **issue** is one failure with a path and a message; an **issue
list** is everything one `Parse` call found. An issue list is not an `error`
value — `len(issues)` is the check, and `ToError` is the bridge.

## When to use it

- A handler validates a decoded request payload (JSON body, form values, query
  parameters) before calling into the domain.
- A command or job validates a config-like input it received from outside the
  process.
- A provider validates the values it read from [[Configuration]] when no CUE
  schema covers them.

Do not use it for authorization — that is a different question with a different
vocabulary. Do not use it on values the type system already guarantees; a
schema over an internal struct a caller constructed is ceremony unless the
values came from outside.

[[Model|Models]] reuse this package through struct `validate` tags. At model
registration, `hex/model` parses rules such as `required`, `min`, `max`, `len`,
`email`, `url`, `uuid`, `oneof`, and numeric comparisons (`gte`, `gt`, `lte`,
`lt`, `eq`) into `hex/validate` (zog) schemas and checks them against the field
type. The model dispatcher runs those schemas before policy checks or any write
transaction, returning structured field errors. Relation and map fields carry
no built validation schema.

## The mental model

A schema is a small tree: one node per value, one or more tests per node, and
optional gates (`Required`, `Optional`, `Default`). `Parse` walks the tree,
coerces the input into the destination, and collects every issue it finds rather
than stopping at the first.

```text
schema            input                        destination
validate.Struct   map[string]any               *Signup
  ├── email: String().Required().Email()   →   .Email
  └── age:   Int().Required().GTE(18)      →   .Age

Parse(data, dest) → Issues (empty means valid)
Validate(&dest)   → Issues (already-typed destination)
```

Two entry points, same result:

| Call | Input | Use when |
|---|---|---|
| `schema.Parse(data, &dest)` | `any` — a map, a struct, a JSON-shaped value | You have untyped data (a decoded body, a CLI flag map). |
| `schema.Validate(&dest)` | A pointer to an already-typed value | The value is already decoded and only needs checking. |

Both write into the destination you supply. A `Parse` from a map coerces
strings to numbers and so on; `Validate` checks an already-typed value, where
there is nothing left to coerce.

Shape keys are **Go field names** — the exact name (`"Email"`) or the same name
with a lower-case initial (`"email"`). With no `zog` tag, that same name is also
the input key `Parse` reads from a map (zog's `zjson.Decode` additionally honours
`json` tags), which is why the example below uses `"email"` and `"age"` on both
sides. A `zog` tag renames the *input* key; it never renames the schema key. A
shape key that matches no field is a wiring error, not a validation failure.

## API

Types are aliases of zog's, so values pass freely between the two packages.

| Symbol | Kind | Notes |
|---|---|---|
| `String(opts ...z.SchemaOption)` | builder | `*z.StringSchema[string]` |
| `Int(opts ...z.SchemaOption)` | builder | `*z.NumberSchema[int]` |
| `Int64(opts ...z.SchemaOption)` | builder | `*z.NumberSchema[int64]` |
| `Float(opts ...z.SchemaOption)` | builder | `*z.NumberSchema[float64]` |
| `Bool(opts ...z.SchemaOption)` | builder | `*z.BoolSchema[bool]` |
| `Slice(schema z.ZogSchema, opts ...z.SchemaOption)` | builder | `*z.SliceSchema` — validates each element against `schema`. |
| `Struct(shape Shape)` | builder | `*z.StructSchema` — one schema per field. |
| `Issue` | alias | `= z.ZogIssue` |
| `Issues` | alias | `= z.ZogIssueList` (a `[]*z.ZogIssue`) |
| `Shape` | alias | `= z.Shape`, a `map[string]z.ZogSchema` |
| `Schema` | alias | `= z.ZogSchema`, the interface every schema implements. |
| `ToError` | func | `func ToError(issues Issues) error` — `nil` on an empty list, otherwise a `*hex/errors.Error` with structured `FieldError`s. |

There is no `Time`, `Uint`, `Any`, or `Map` re-export. Use zog's constructors
directly for those; a `zog` schema is accepted anywhere `validate.Schema` is.

Builder methods chain: `validate.String().Required().Email()` is a
`*z.StringSchema[string]` from zog, and every zog method works on it —
`Optional`, `Default`, `Trim`, `Min`, `Max`, `Len`, `OneOf`, `Match`,
`ContainsUpper`, and so on. Numeric schemas have `GTE`, `LTE`, `GT`, `LT`.
Struct schemas add `Pick`, `Omit`, `Extend`, `Merge`.

## Issue shapes and errors

One issue carries the failure, not just a string:

| `z.ZogIssue` field | Meaning |
|---|---|
| `Path` | `[]string` of field segments, e.g. `["profile", "email"]`. |
| `Message` | Human-readable text; safe to show a user. |
| `Code` | `zconst.ZogIssueCode` — the test that failed. |
| `Value` | The value that failed. |
| `Dtype` | The destination type that was expected. |
| `Params` | The test's parameters, when it has any. |
| `Err` | The wrapped error for a coercion failure, or nil. |

`ToError` turns each issue into a shared `hex/errors.FieldError` (the same
shape `model.FieldError` aliases), using the leaf path segment as `Field`, the
full path as `Path`, the issue `Code`, and `Message` (falling back to
`"invalid"`). Its joined message format is:

```text
email: must be a valid email; age: number must be greater than or equal to 18
```

Path segments are joined with dots (`profile.email`). The rules per issue:
`path: message` normally; `message` when the path is empty; `path: invalid` when
the message is empty; `invalid` when both are empty.
Multiple issues are joined with `"; "` for the rendered message. The result is
a `*hex/errors.Error` with `CodeInvalidArgument`, `KindInvalidArgument`,
`VisibilityPublic`, no wrapped cause, and the structured fields attached, so
`errors.Is`/`errors.As`, `hex/errors.CodeOf`, and `hex/errors.FieldsOf` behave
as for any other typed error; `hex/errors.EnvelopeOf(err)` includes the fields.

For per-field detail from the raw issue list — for example when you need zog's
`Dtype`/`Params` — walk the raw `Issues` and group by `Path` instead of calling
`ToError`:

```go
package handler

import (
	"strings"

	"github.com/jordanbrauer/hex/validate"
)

// issuesByField flattens an issue list into one message per field path.
func issuesByField(issues validate.Issues) map[string]string {
	fields := make(map[string]string, len(issues))

	for _, issue := range issues {
		fields[strings.Join(issue.Path, ".")] = issue.Message
	}

	return fields
}
```

zog allocates issues from a pool. `ToError` consumes them synchronously; if you
keep an issue list for later, hand it back when you are done with
`zog.Issues.Collect(issues)`. Do not read issues after collecting them.

## Mapping to HTTP

`hex/errors.HTTPStatus` maps `CodeInvalidArgument` (kind `invalid_argument`) to 400. `hex/web` installs the shared HTTP error boundary (ADR-0036): a `validate.ToError` result returned from a handler renders RFC 9457 `application/problem+json` with `422`/`Validation Failed` and structured `fields`, no hand-written status mapping required (see [[Errors]] and [[HTTP server]]):

```go
package handler

import (
	"encoding/json"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/validate"
)

type Signup struct {
	Email string
	Age   int
}

var signup = validate.Struct(validate.Shape{
	"email": validate.String().Required().Email(),
	"age":   validate.Int().Required().GTE(18),
})

func PostSignup(c *echo.Context) error {
	var in Signup

	if err := json.NewDecoder(c.Request().Body).Decode(&in); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "malformed JSON")
	}

	issues := signup.Validate(&in)
	if len(issues) > 0 {
		return validate.ToError(issues)
	}

	return c.JSON(http.StatusCreated, in)
}
```

Validate before the first body write: once a response is committed, its status
and headers cannot change (see [[HTTP server]]). On a `hex/web` server the shared
error boundary already maps canonical errors to RFC 9457 `application/problem+json`
(validation fields become `422` with structured `fields`), so handlers can return
`validate.ToError(issues)` directly. Configure per-code status/title overrides
with `web.Options.ErrorMapping` or `web/provider.Provider.ErrorMapping` instead
of hand-wrapping errors in `echo.NewHTTPError`.

## Example

This program parses an invalid payload, prints the code and suggested status,
and returns a 400 through Echo's error handler:

```go
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/labstack/echo/v5"

	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/validate"
)

type Signup struct {
	Email string
	Age   int
}

var signup = validate.Struct(validate.Shape{
	"email": validate.String().Required().Email(),
	"age":   validate.Int().Required().GTE(18),
})

func handle(c *echo.Context) error {
	var in Signup

	issues := signup.Parse(map[string]any{"email": "not-an-email", "age": 12}, &in)
	if len(issues) > 0 {
		err := validate.ToError(issues)
		fmt.Println("code:", hexerrors.CodeOf(err), "suggested status:", hexerrors.HTTPStatus(err))

		return echo.NewHTTPError(hexerrors.HTTPStatus(err), err.Error())
	}

	return c.JSON(http.StatusOK, in)
}

func main() {
	e := echo.New()
	e.POST("/signup", handle)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/signup", nil))

	fmt.Println("response:", rec.Code, strings.TrimSpace(rec.Body.String()))
}
```

```text
code: invalid_argument suggested status: 400
response: 400 {"message":"email: must be a valid email; age: number must be greater than or equal to 18"}
```

## Failure modes

| Situation | Result |
|---|---|
| Input passes every test | `Parse`/`Validate` returns an empty issue list; the destination holds the coerced value. |
| A required field is missing | An issue for that field's path; `Required` does not stop the other fields from being checked. |
| A value cannot be coerced (`"abc"` into an `int`) | A coercion issue carrying the underlying error in `Err`. |
| `Parse` destination is not a pointer | zog panics: "Expected destination value to be a pointer but it was not…". Pass `&value`. |
| Shape key matches no Go field | `Parse` panics with a "Struct Schema Definition Error" naming the missing key. The schema key is wrong, not the input. |
| `Validate` on a nil pointer | zog panics; pass a valid destination. |
| Several fields fail | One issue list with one entry per failure. |
| `ToError(nil)` or `ToError(empty)` | `nil`. |
| `ToError` result inspected with `hex/errors.CodeOf` | `invalid_argument`. |
| `ToError` result inspected with `hex/errors.FieldsOf` | One `FieldError` per issue with field, path, code, and message. |
| Handler returns the raw issue list as an error | It is not an `error`; the handler must call `ToError` first. |
| Handler returns the error unmodified on bare `echo.New()` | Echo renders a 500, not a 400 — use `hex/web` or map the status yourself. On `hex/web`, canonical errors render problem+json (`422` with fields for validation). |

## Threading and ownership

- A schema is immutable configuration once built. `Parse` and `Validate` create
  a per-call execution context and write only into the destination you pass, so
  a package-level schema can serve concurrent requests. Give each call its own
  destination — never a shared struct.
- Issue lists belong to the call. Read them before returning the response, or
  collect them with `zog.Issues.Collect` when done.
- A schema that closes over mutable state (a database-backed uniqueness test,
  for example) makes concurrency your concern, not the validator's.
- Schemas are cheap values; building one per request is correct but wasteful.
  Build them once at package scope or in a provider.

## References

- GoDoc: [`hex/validate`](https://pkg.go.dev/github.com/jordanbrauer/hex/validate),
  [`hex/errors`](https://pkg.go.dev/github.com/jordanbrauer/hex/errors)
- Upstream: [zog documentation](https://zog.dev/),
  [zog API](https://pkg.go.dev/github.com/Oudwins/zog)
- Tests: `validate/validate_test.go`, `errors/errors_test.go`, `errors/canonical_test.go`
- Related: [[Errors]], [[HTTP server]], [[Configuration]], [[Providers]],
  [[Container]], [[Model]]
