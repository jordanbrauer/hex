---
title: Environments
summary: "The three-value runtime environment enum: development, test, production; how detection and aliases work, and where per-environment config fits."
aliases: [env, environment, runtime environment, HEX_ENV, APP_ENV, development, test, production]
tags: [reference, environment]
verified_until: 2027-06-08
infobox:
  package: "`hex/env`"
  related: "[[App]], [[Providers]]"
---

# Environments

`hex/env` names the runtime environment an application is running in. The set is
deliberately small and strict: **development**, **test**, **production**. It is
a framework concern, not a deployment label — every provider can read it while
choosing driver defaults, and tests get a safe environment automatically.

## When to use it

- A provider's `Register` or `Boot` chooses a backend default from
  `app.Environment()`; for example memory storage for test and a real service
  in production.
- `main` forces an environment with `hex.WithEnvironment(env.Production)` when
  detection would guess wrong.
- Startup code validates an explicit `HEX_ENV`/`APP_ENV` value with
  `env.Parse` and fails loudly on a typo.

Do not use the environment as a general-purpose config value. If you need to
distinguish staging from production, read a separate config key such as
`deploy.tier` instead of adding a fourth environment (ADR-0016). Environment
answers "which runtime am I?"; config answers "how should this deployment
behave?".

## The values

| Constant | Canonical string | Meaning |
|---|---|---|
| `env.Development` | `development` | Local work: `go run .`. |
| `env.Test` | `test` | `go test ...`, CI. |
| `env.Production` | `production` | Released binaries and deployed services. |

`env.All()` returns the three in that stable order. The type is a string enum, so
`env.Environment("production")` has the same value as `env.Production`; prefer
the constants.

## Parsing and aliases

`env.Parse` is case-insensitive, trims surrounding whitespace, and maps a small
set of aliases:

| Input | Result |
|---|---|
| `""`, `development`, `dev`, `local` | `Development` |
| `test`, `testing`, `ci` | `Test` |
| `production`, `prod`, `live` | `Production` |
| anything else, including `staging` | `*env.UnknownError` |

An empty string means development. Everything else unknown is an error, not a
silent fallback, so a misspelled override fails loudly when you call `Parse`.
`staging` is intentionally not an alias: deploy production code with a
`deploy.tier` config value instead.

## Detection

`env.Detect()` resolves in this order:

1. `HEX_ENV`, if set and parseable.
2. `APP_ENV`, if set and parseable.
3. `testing.Testing()` — returns `Test` under `go test`.
4. `Development`.

An invalid `HEX_ENV` does not stop detection with an error; it is ignored and
detection moves to `APP_ENV`, then to the testing heuristic or development
default. That keeps a stray shell variable from crashing an app, but it also
means `Detect` is not a validator. Call `env.Parse` directly when you need to
reject a typo.

`hex.New()` calls `Detect` when no `hex.WithEnvironment` option is supplied.
The resolved value is fixed for the life of the [[App]]; it is not re-read per
request.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Environment` | `type Environment string` | The enum. |
| `Development`, `Test`, `Production` | constants | Canonical values. |
| `All` | `func All() []Environment` | Stable order, for help text and validation. |
| `Parse` | `func Parse(s string) (Environment, error)` | Case-insensitive; aliases; error for unknown. |
| `Detect` | `func Detect() Environment` | Process detection; never returns an error. |
| `UnknownError` | `type UnknownError struct { Value string }` | Returned by `Parse`; use `errors.As`. |
| `IsDev` | `func (e Environment) IsDev() bool` | `e == Development`. |
| `IsTest` | `func (e Environment) IsTest() bool` | `e == Test`. |
| `IsProduction` | `func (e Environment) IsProduction() bool` | `e == Production`. |
| `String` | `func (e Environment) String() string` | Canonical name. |

## Example

```go
package main

import (
	"fmt"

	"github.com/jordanbrauer/hex/env"
)

func main() {
	current := env.Detect()

	switch {
	case current.IsTest():
		fmt.Println("wiring in-memory backends")
	case current.IsProduction():
		fmt.Println("wiring production backends")
	default:
		fmt.Println("wiring local development backends")
	}

	target, err := env.Parse("prod")
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(target, target.IsProduction())
}
```

Run from a normal shell (no `HEX_ENV` or `APP_ENV`):

```text
wiring local development backends
production true
```

Under `go test`, `Detect()` returns `Test`, so the first line changes. Setting
`HEX_ENV=production` or `APP_ENV=production` selects the production branch.

## Per-environment configuration

The environment is also the key for config layering in `hex/config`. When
`config.Config.EnvFile` is set and `config.Config.Environment` is non-empty,
`Load` reads `<EnvFile>.<Environment>` before the base `.env`. godotenv does not
overwrite existing values, so precedence is:

```text
OS environment  >  .env.<environment>  >  .env  >  config/*.toml
```

The layout described by ADR-0016 is `.env`, `.env.test`, and
`.env.production`, plus a `config/env.yaml` that maps config keys to environment
variable names. A scaffolded app publishes `.env.dist` instead and leaves `.env`
loading opt-in in `app/provider/config.go`; `config/env.yaml` is likewise not
scaffolded by default. That is the [[Configuration]] provider's concern
(`hex/config/provider`); the `hex/env` package only names and detects the
environment (ADR-0016,
`docs/adr/0016-runtime-environment-first-class.md`).

## Failure modes

| Situation | Result |
|---|---|
| `Parse("staging")` or any unknown string | `*env.UnknownError`; use `errors.As` to inspect `Value`. |
| `HEX_ENV=gibberish` | `Detect` ignores it and continues to `APP_ENV`, testing, development. |
| `HEX_ENV=""` | Treated as unset by `Detect`; `Parse("")` returns `Development`. |
| `WithEnvironment` is not supplied | `App.Environment()` is the detected value at `New`. |
| Environment changes after boot | The App keeps the value it resolved at `New`; restart to change it. |

Detection is pure process inspection: no files are read, no network, no
goroutines. `Environment` values are immutable strings and safe to share across
goroutines.

## References

- GoDoc: [`hex/env`](https://pkg.go.dev/github.com/jordanbrauer/hex/env)
- ADR-0016 (`docs/adr/0016-runtime-environment-first-class.md`) — the strict
  enum, aliases, detection order, and `.env.<env>` layering.
- Tests: `env/env_test.go`, `hextest/hextest_test.go`
- Related: [[App]], [[Providers]], [[Configure environments and secrets]],
  [[Install and scaffold your first project]]
