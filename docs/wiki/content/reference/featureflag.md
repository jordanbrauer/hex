---
title: Feature flags
summary: "The GO Feature Flag wrapper: clients and evaluation contexts, file and embedded retrievers, polling and options, typed helpers, the provider, and the OpenFeature boundary."
aliases: [featureflag, feature flag, feature flags, flag, flags, goff, go feature flag, openfeature, hex/featureflag]
tags: [reference, featureflag]
verified_until: 2027-06-08
infobox:
  package: "`hex/featureflag`"
  provider: "`hex/featureflag/provider`"
  related: "[[Configuration]], [[Providers]], [[App]]"
---

# Feature flags

`hex/featureflag` wraps
[GO Feature Flag](https://github.com/thomaspoignant/go-feature-flag) (GOFF) with
hex-owned constructors and a small package-level convenience layer. GOFF reads
flag definitions from a data file, evaluates targeting rules locally, and
refreshes the definitions on a polling interval. hex adds the two shapes most
applications start with — a file on disk and a file inside an `fs.FS` — and
otherwise stays out of the way (ADR-0013,
`docs/adr/0013-featureflag-wraps-goff.md`).

A **Flag** is a named value. It has variations (the values it can take), a
default rule, and optional targeting rules that match attributes on an
**EvaluationContext**. A **Retriever** is the source of the flag definitions:
file, `embed.FS`, HTTP, S3, Kubernetes ConfigMap, Postgres, Redis, and others.
Retrievers are read-only and polling-based. This is not the same thing as a
policy adapter, and not the same as a CLI flag.

## When to use it

- Release a feature behind `featureflag.Bool("new-checkout", ctx, false)`.
- Roll a percentage of traffic onto a new path with a GOFF targeting rule.
- Ship a baseline flag set inside the binary with `NewFromFS`, then override it
  with a remote retriever later.
- Run experiments or operational switches that need to change without a deploy.

Do not use a feature flag as application configuration. Config is loaded once and
validated by [[Configuration]]; flags are evaluated per context and can change
while the process runs. A value that must be the same for every request belongs
in config.

## The mental model

```text
flag file (YAML/JSON/TOML)
        |
   Retriever  --polls-->  GOFF cache  --evaluates-->  Client
                                                        |
                                        EvaluationContext (targeting key + attributes)
                                                        |
                              Bool / Int / String / Float64 / JSON
```

The hex surface has five type aliases and three constructors — two hex-owned
shapes plus an escape hatch to upstream's own config:

| Name | Underlying type | Role |
|---|---|---|
| `Client` | `ffclient.GoFeatureFlag` | The evaluation client; constructors return `*Client`. |
| `Context` | `ffcontext.Context` | The interface every variation call accepts. |
| `EvaluationContext` | `ffcontext.EvaluationContext` | The concrete, attribute-carrying context. |
| `Retriever` | `retriever.Retriever` | A flag-definition source. |
| `Notifier` | `notifier.Notifier` | A flag-change listener. |

The aliases are intentional: every upstream method is reachable through
`*Client` (`BoolVariation`, `AllFlagsState`, `ForceRefresh`, `Track`, `Close`,
and so on). hex does not hide GOFF's native surface.

## Constructors

| Constructor | Source | Behaviour |
|---|---|---|
| `NewFromFile(path, Options)` | File on disk | Uses GOFF's file retriever. Polls for changes. Empty path is an error. |
| `NewFromFS(fsys, path, Options)` | `fs.FS` (usually `embed.FS`) | Reads the file once at construction and serves those bytes forever. Empty FS or path is an error. |
| `New(ffclient.Config)` | Any upstream configuration | Escape hatch for options hex does not surface. |

`NewFromFS` forces `PollingInterval` to 24 hours when it is zero. The embedded
content cannot change, so the process effectively reads it once at startup; the
long interval avoids a meaningless short poll. An empty embedded file is
rejected when the retriever first runs, so `NewFromFS` returns an error rather
than starting with no flags (unless `StartWithRetrieverError` is set).

`NewFromFile` polls on `Options.PollingInterval`; zero means GOFF's default of 60
seconds, and values below one second are clamped to one second upstream. The
file retriever re-reads the file on every poll.

## Options

| Field | Type | Meaning |
|---|---|---|
| `PollingInterval` | `time.Duration` | How often the retriever refreshes. Zero uses GOFF's default (60s, or 24h for `NewFromFS`). |
| `StartWithRetrieverError` | `bool` | Start even when the first retrieve fails; evaluations fall back to defaults. |
| `Retrievers` | `[]Retriever` | Additional retrievers appended after the primary one. A later retriever overwrites a flag of the same name. |
| `Notifiers` | `[]Notifier` | Flag-change listeners (webhook, log, custom). |
| `FileFormat` | `string` | `yaml`, `json`, or `toml`. Empty means YAML, which is GOFF's default parser. |

`FileFormat` deserves emphasis: GOFF's file and embedded retrievers do not infer
the format from the filename in this version. A TOML flag file needs
`FileFormat: "toml"`; JSON parses as YAML, but setting `"json"` makes the intent
explicit. Leave it empty for YAML.

Consumers who need HTTP, S3, Kubernetes, Postgres, or Redis import GOFF's
retriever subpackage directly and pass an instance through `Options.Retrievers`.
Notifiers work the same way. hex re-exports the interfaces, not the
implementations.

## Evaluating

The native client returns the evaluated value **and** an error:

```go
enabled, err := client.BoolVariation("new-checkout", ctx, false)
```

The typed variations are `BoolVariation`, `IntVariation`, `StringVariation`,
`Float64Variation`, `JSONVariation`, and `JSONArrayVariation`. A missing flag, a
type mismatch, or a rule that cannot be evaluated returns the supplied default
and a non-nil error. That is different from the package-level helpers, which
return only the value:

| Package helper | Signature | On missing default client or evaluation error |
|---|---|---|
| `Bool` | `Bool(flag string, ctx Context, def bool) bool` | Returns `def`. |
| `Int` | `Int(flag string, ctx Context, def int) int` | Returns `def`. |
| `String` | `String(flag string, ctx Context, def string) string` | Returns `def`. |
| `Float64` | `Float64(flag string, ctx Context, def float64) float64` | Returns `def`. |
| `JSON` | `JSON(flag string, ctx Context, def map[string]any) map[string]any` | Returns `def`. |
| `JSONArray` | `JSONArray(flag string, ctx Context, def []any) []any` | Returns `def`. |

Install the default once with `featureflag.SetDefault(client)`; `Default()`
returns it, and `SetDefault(nil)` clears it for tests. The default is stored
atomically.

### Building an evaluation context

`NewContext(userKey)` creates an `EvaluationContext` keyed by a stable user
identifier. `NewAnonymousContext(key)` adds GOFF's `anonymous` attribute by
calling upstream's deprecated anonymous-context constructor; for new code,
prefer `NewContext(key)` plus `Set("anonymous", true)`. `ContextWith` gives the
upstream void mutator a fluent shape:

```go
ctx := featureflag.ContextWith(featureflag.NewContext("user-42")).
	Set("beta", "true").
	Set("region", "uk").
	Context()
```

Attributes are what targeting rules match against (`beta eq "true"`,
`region eq "us"`). The key should be stable for the subject — a user ID, account
ID, or session ID — because percentage rollouts and consistency depend on it.

## Example

The flag file defines a boolean with a targeting rule, an integer, a string with
region rules, a float, and a JSON array:

```yaml
new-checkout:
  variations:
    On: true
    Off: false
  defaultRule:
    variation: Off
  targeting:
    - query: "beta eq \"true\""
      variation: On

max-retries:
  variations:
    Low: 3
    High: 10
  defaultRule:
    variation: Low

welcome-message:
  variations:
    Default: "Welcome!"
    Cheerful: "Howdy, friend!"
    Formal: "Good day."
  defaultRule:
    variation: Default
  targeting:
    - query: "region eq \"uk\""
      variation: Formal
    - query: "region eq \"us\""
      variation: Cheerful

request-timeout:
  variations:
    Fast: 1.5
    Slow: 5.0
  defaultRule:
    variation: Fast

api-endpoints:
  variations:
    Prod:
      - "https://api.example.com"
      - "https://api2.example.com"
    Staging:
      - "https://staging-api.example.com"
  defaultRule:
    variation: Prod
```

```go
package main

import (
	"embed"
	"fmt"

	"github.com/jordanbrauer/hex/featureflag"
)

//go:embed flags.yaml
var flags embed.FS

func main() {
	client, err := featureflag.NewFromFS(flags, "flags.yaml", featureflag.Options{
		FileFormat: "yaml",
	})
	if err != nil {
		panic(err)
	}

	defer client.Close()

	featureflag.SetDefault(client)

	user := featureflag.ContextWith(featureflag.NewContext("user-42")).
		Set("beta", "true").
		Set("region", "uk").
		Context()

	fmt.Println("new-checkout:", featureflag.Bool("new-checkout", user, false))
	fmt.Println("max-retries:", featureflag.Int("max-retries", user, 0))
	fmt.Println("welcome-message:", featureflag.String("welcome-message", user, ""))
	fmt.Println("request-timeout:", featureflag.Float64("request-timeout", user, 0))
	fmt.Println("api-endpoints:", featureflag.JSONArray("api-endpoints", user, nil))
}
```

```text
new-checkout: true
max-retries: 3
welcome-message: Good day.
request-timeout: 1.5
api-endpoints: [https://api.example.com https://api2.example.com]
```

## Provider

`hex/featureflag/provider` builds a client and binds it into the [[Container]],
by default under the name `flags`.

| Field | Meaning |
|---|---|
| `Binding` | Container name; defaults to `flags`. |
| `FS`, `File` | Embedded flag file and its path. Takes precedence over `Path`. |
| `Path` | On-disk flag file, used when `FS`/`File` are unset. |
| `Options` | The `featureflag.Options` passed to the constructor. |
| `SkipDefault` | Do not install this client as the package-level default. |

Unlike the config and i18n providers, this one constructs the client in `Boot`,
because retrievers may open network connections or watch remote sources. It
registers the client via `featureflag.SetDefault` unless `SkipDefault` is set,
and it implements `Shutdown`, which calls `Client.Close()` to stop GOFF's
background pollers. The provider has no `Configs()`; flag source and options are
Go values, not TOML config.

```go
// app/provider/featureflag.go
package provider

import (
	"github.com/jordanbrauer/hex/featureflag/provider"

	"example.com/app/flags"
)

func Featureflag() *provider.Provider {
	return &provider.Provider{
		FS:   flags.Files,
		File: "flags.yaml",
	}
}
```

`hex init --featureflag` generates this component, a `flags` package with an
embedded `flags.yaml`, and the `provider.Featureflag()` call in `app/boot.go`.
See [[Install and scaffold your first project]].

## OpenFeature

hex does not ship an OpenFeature provider. GOFF's OpenFeature provider lives in
the OpenFeature contrib repository, not in GOFF's own module, and ADR-0013 keeps
it out of this wrapper deliberately. Applications that want a
provider-agnostic evaluation API install it themselves:

```bash
go get github.com/open-feature/go-sdk/openfeature
go get github.com/open-feature/go-sdk-contrib/providers/go-feature-flag
```

```go
package main

import (
	"context"

	"github.com/open-feature/go-sdk-contrib/providers/go-feature-flag/pkg"
	"github.com/open-feature/go-sdk/openfeature"
)

func main() {
	provider, err := gofeatureflag.NewProviderWithContext(context.Background(), gofeatureflag.ProviderOptions{
		Endpoint: "http://localhost:1031",
	})
	if err != nil {
		panic(err)
	}

	if err := openfeature.SetProviderAndWait(provider); err != nil {
		panic(err)
	}

	client := openfeature.NewClient("my-app")
	evalCtx := openfeature.NewEvaluationContext("user-42", map[string]any{"region": "us"})

	enabled, err := client.BooleanValue(context.Background(), "new-checkout", false, evalCtx)
	if err != nil {
		panic(err)
	}

	_ = enabled
}
```

Two boundaries matter:

- **The contrib provider talks to a GO Feature Flag relay proxy.** It requires an
  `Endpoint`; it does not read the `embed.FS` file that `hex/featureflag` loads.
  Choosing OpenFeature means running a relay proxy and configuring that path,
  not reusing `NewFromFS`.
- **The two surfaces are alternatives, not layers.** If you register the
  OpenFeature provider, evaluate through the OpenFeature client. `hex/featureflag`
  remains useful for its native-only operations — `AllFlagsState`,
  `ForceRefresh`, `Track`, and cache inspection — but do not install both
  defaults and expect one to mirror the other.

## Read-only boundaries

hex exposes GOFF's native surface and adds no management layer:

- Flag definitions are **data files** or retriever responses; there is no write
  API in GOFF's client or in hex. Editing a flag means editing the file or the
  source the retriever polls.
- Notifiers are consumer-side. Register them through `Options.Notifiers` and
  import GOFF's `notifier` subpackage; hex does not wrap each notifier.
- Remote retrievers (HTTP, S3, Kubernetes, Postgres, Redis) are consumer-side
  too. Import the GOFF retriever package and pass it through `Options.Retrievers`.
- OpenFeature is an optional, separate integration (above). hex does not
  translate GOFF results into OpenFeature types.

## Failure modes and threading

| Situation | Result |
|---|---|
| `NewFromFile("")` or `NewFromFS(nil, ...)` | Constructor error. |
| `NewFromFS` path missing | Constructor error (read happens up front). |
| Embedded flag file empty | Constructor error from the retriever, unless `StartWithRetrieverError` is set. |
| Initial retrieve fails and `StartWithRetrieverError` is false | Constructor error; the client is not created. |
| Initial retrieve fails and `StartWithRetrieverError` is true | Client starts; evaluations use defaults until a retrieve succeeds. |
| Missing flag in a native variation call | Supplied default plus a non-nil error. |
| Missing flag through a package helper | Supplied default, no error. |
| Type mismatch or bad rule | Native call returns the default and an error; helper returns the default. |
| No package-level default | Helpers return their supplied default. |
| Polling is configured | GOFF starts a background refresher; call `Close()` (or shut down the provider) to stop it. |
| Flag file changes on disk | `NewFromFile` picks it up on the next poll; `NewFromFS` never does. |

`Client` evaluations are safe for concurrent use, and GOFF guards its cache and
context. A single client can serve all requests. Keep `Close` paired with
construction — a `defer` in `main` or the provider's `Shutdown` — so the poller
goroutine does not outlive the process's useful work.

## References

- GoDoc: [`hex/featureflag`](https://pkg.go.dev/github.com/jordanbrauer/hex/featureflag),
  [`hex/featureflag/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/featureflag/provider)
- Upstream: [GO Feature Flag](https://gofeatureflag.org/),
  [OpenFeature Go SDK](https://openfeature.dev/docs/reference/technologies/server/go/)
- ADR-0013 (`docs/adr/0013-featureflag-wraps-goff.md`) — the wrap decision,
  v1 retrievers, and why the OpenFeature provider stays in contrib.
- Tests: `featureflag/featureflag_test.go`
- Guide: [[Install and scaffold your first project]] — `--featureflag` and the
  generated `flags` package.
- Related: [[Configuration]], [[Providers]], [[App]], [[Container]]
