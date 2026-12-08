---
title: Build metadata
summary: "How hex/build resolves version, commit, branch, build time, and platform from ldflags and Go's debug.BuildInfo, with safe fallbacks and a version command payload."
aliases: [build, build info, version metadata, ldflags, build.Version, hex/build]
tags: [reference, build]
verified_until: 2027-06-08
infobox:
  package: "`hex/build`"
  related: "[[Releasing hex]]"
---

# Build metadata

`hex/build` exposes the metadata a binary knows about itself: version, commit,
branch, build time, Go toolchain, OS, architecture, and compiler. It reads
values in two places and never shells out to Git:

1. **Link-time variables** set with `-ldflags "-X …"` (highest precedence).
2. **`debug.ReadBuildInfo()`**, which the Go toolchain fills for module-aware
   builds — this supplies a commit, build time, and modified flag from VCS
   stamping without any caller work.

Anything still unknown gets a safe placeholder: `dev` for the version, `HEAD`
for commit and branch. Accessors never panic and never return an empty required
value. `Time` returns the zero time when no build date is known.

## When to use it

- A `version` command or `--version` flag: `build.Info()` is the multi-line
  payload; `build.Version()` and `build.ShortCommit()` are the one-line pieces.
- Telemetry resource attributes such as `service.version`.
- Logging or diagnostics that need to identify the running binary.

Do not read build metadata on a hot path; resolve once at startup. Do not treat
`build.Version()` as a configuration value — it describes the artifact, not the
runtime environment. Use [[Environments]] for that.

## Resolution order

```text
ldflags (-X .../build.version, commit, branch, date)
    │
    ├─ fills whatever is still empty from debug.ReadBuildInfo
    │      version  ← Main.Version (unless "(devel)")
    │      commit   ← vcs.revision
    │      time     ← vcs.time
    │      modified ← vcs.modified
    │
    └─ fills the rest with dev / HEAD / HEAD
```

Resolution runs once at package init. The accessors return cached values, so
they are cheap and safe to call repeatedly.

## API

| Symbol | Signature | What it returns |
|---|---|---|
| `Version` | `func Version() string` | ldflags version, then module version, then `"dev"`. |
| `Commit` | `func Commit() string` | Full commit SHA from ldflags or `vcs.revision`, then `"HEAD"`. |
| `ShortCommit` | `func ShortCommit() string` | First seven characters of `Commit`, or the whole value if shorter. |
| `Branch` | `func Branch() string` | Branch from ldflags only, then `"HEAD"`. |
| `Time` | `func Time() time.Time` | RFC3339 build date from ldflags or `vcs.time`; zero if unknown. |
| `Modified` | `func Modified() bool` | `vcs.modified` from build info; false when no VCS setting is present (for example, a pure ldflags build outside a checkout). |
| `GoVersion` | `func GoVersion() string` | Toolchain version with the leading `go` removed. |
| `OS` | `func OS() string` | `runtime.GOOS`. |
| `Arch` | `func Arch() string` | `runtime.GOARCH`. |
| `Compiler` | `func Compiler() string` | `runtime.Compiler` (`gc` or `gccgo`). |
| `Debug` | `func Debug() bool` | True for an unversioned / development build; see below. |
| `Info` | `func Info() string` | Multi-line human-readable summary for a version command; appends ` (modified)` to the commit line when `vcs.modified` is true. |
| `UnknownVersion` | `const UnknownVersion = "dev"` | Placeholder version. |
| `UnknownCommit`, `UnknownBranch` | `const UnknownCommit = "HEAD"`, `const UnknownBranch = "HEAD"` | Placeholder commit and branch. |

`Debug` is true when no ldflags value was supplied and either the version is
still `dev` or the commit is still `HEAD`. A `go test` run inside a clean Git
checkout can pick up `vcs.revision` from `debug.BuildInfo`, so it is not
guaranteed to report debug there; a release binary built with ldflags always
reports false.

## Example

```go
package main

import (
	"fmt"

	"github.com/jordanbrauer/hex/build"
)

func main() {
	fmt.Printf("%s (%s) on %s/%s\n", build.Version(), build.ShortCommit(), build.OS(), build.Arch())
	fmt.Print(build.Info())
}
```

Run without ldflags from a module that depends on hex, outside a Git checkout:

```text
dev (HEAD) on darwin/arm64
version:  dev
commit:   HEAD
branch:   HEAD
go:       1.27.4
platform: darwin/arm64
compiler: gc
mode:     debug
```

The Go version follows the toolchain that built the binary. `built:` appears
between `branch:` and `go:` only when a build time is known. Inside a Git
checkout, `debug.BuildInfo` supplies a commit and build time, so the same program
shows a real SHA and a `built:` line instead of `HEAD`/`dev`.

## Stamping a build

The variables are unexported, so they can only be set at link time. Target the
package path `github.com/jordanbrauer/hex/build` and the lowercase variable
names:

```bash
go build -ldflags "\
  -X github.com/jordanbrauer/hex/build.version=v1.2.3 \
  -X github.com/jordanbrauer/hex/build.commit=0123456789abcdef \
  -X github.com/jordanbrauer/hex/build.branch=release \
  -X github.com/jordanbrauer/hex/build.date=2026-12-08T00:00:00Z" \
  -o myapp .
```

```text
v1.2.3 (0123456) on darwin/arm64
version:  v1.2.3
commit:   0123456789abcdef
branch:   release
built:    2026-12-08T00:00:00Z
go:       1.27.4
platform: darwin/arm64
compiler: gc
```

Substitute your own version, commit, branch, and RFC3339 date in a release
pipeline; the shape of the output does not change.

`date` must be RFC3339; an unparseable value is ignored and falls back to the
VCS time. Branch has no `debug.BuildInfo` equivalent, so it is `HEAD` unless
ldflags supply it.

> [!NOTE]
> If your app has a wrapper package around `hex/build`, the `-X` targets still
> name `github.com/jordanbrauer/hex/build.version` and friends. Declaring
> same-named variables in your own package does not forward values into
> `hex/build`; call the accessors instead.

A release pipeline stamps these values for you; see [[Releasing hex]] and
`.goreleaser.yaml` in the repository.

## Failure modes and threading

- **Missing stamp** does not fail the build. You get `dev`/`HEAD` and
  `Debug() == true`.
- **Missing build time** makes `Time` zero and omits the `built:` line from
  `Info`.
- **VCS metadata absent** (for example a module built outside a checkout) leaves
  commit and time at their fallbacks; `Modified` stays false.
- **No branch source** exists in `debug.BuildInfo`; do not infer a branch from
  the commit.
- Resolution is read-only after init. Every accessor is safe for concurrent use
  and performs no I/O; the only read is `debug.ReadBuildInfo` during init.

## References

- GoDoc: [`hex/build`](https://pkg.go.dev/github.com/jordanbrauer/hex/build)
- Tests: `build/build_test.go`
- Guide: [[Releasing hex]]
- Consumer: `cli/version.go` builds the `version` / `version --long` subcommand
  that scaffolded apps mount; the hex CLI's own `--version` comes from
  `cmd/hex/app/command/root.go`.
- No ADR governs build metadata specifically; the precedence and fallbacks are
  pinned by the package documentation and tests above.
- Related: [[App]], [[Environments]]
