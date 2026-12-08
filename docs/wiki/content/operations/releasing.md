---
title: Releasing hex
summary: "Cut and publish a hex release: the tag, the GoReleaser workflow, the Homebrew formula bump, the docs-site artifact, and pkg.go.dev indexing."
aliases: [release process, cut a release, publishing a release, release]
tags: [operations, release]
verified_until: 2027-06-08
infobox:
  workflow: "`.github/workflows/release.yml`"
  config: "`.goreleaser.yaml`"
  related: "[[What hex is]]"
---

# Releasing hex

A hex release ships two artifacts: the `hex` CLI scaffolder (binaries plus
manpages) and a versioned archive of this documentation site. The rest of the
repository is a Go module — consumers resolve versions from git tags, so there is
no library artifact to build. Every tag serves both roles: it is what
`go get github.com/jordanbrauer/hex@vX.Y.Z` resolves against, and it is what fires
the release workflow that publishes the CLI.

## What publishing a release does

Publishing a GitHub Release with a semver tag triggers
`.github/workflows/release.yml`, which runs
[GoReleaser](https://goreleaser.com) against `.goreleaser.yaml`:

1. Renders the manpages first: `go run ./cmd/hex gen man` rewrites the generated
   markdown from the live command tree, and pandoc renders every `docs/man/*.md`
   to roff.
2. Cross-compiles the `hex` CLI (`./cmd/hex`) for darwin and linux, amd64 and
   arm64, with the commit, branch, date, and version stamped in through
   `-ldflags`.
3. Packages each build as a `.tar.gz` archive with `checksums.txt`. The archives
   include the rendered `man/hex.{1,3,5,7}` pages.
4. Uploads the archives and `checksums.txt` as release assets.
5. Regenerates `hex.rb` at the repo root pointing at the new archives and commits
   it back to `main` as `brew: update hex to vX.Y.Z`. Homebrew's tap loader
   accepts formulas at `./`, `Formula/`, or `HomebrewFormula/`; hex uses the root
   path for a flatter layout.
6. Pings the Go module proxy for the new tag so pkg.go.dev indexes the release
   within minutes. See "pkg.go.dev indexing" below.

A second job in the same workflow (`docs-site`) builds this documentation site
and attaches `hex-docs-site-<tag>.tar.gz` to the release. It runs after
GoReleaser because `goreleaser release --clean` wipes its `dist/` workspace.

## The documentation site artifact

The docs site (`docs/wiki/`) is a release artifact, like the rendered manpages:
never committed and never embedded in the framework binary (ADR-0023,
`docs/adr/0023-frontend-is-generator-scaffolding.md`). Two workflows touch it,
and neither publishes to a Pages site — there is no `gh-pages` branch and no
repository Pages setting.

- **Every push to `main` and every pull request** (`.github/workflows/ci.yml`,
  `docs-site` job) builds the documentation frontend and the demo wiki frontend,
  builds both sites with the fresh CLI, and fails if `index.html`,
  `search-index.json`, `graph.json`, `assets/css/app.css`, `assets/js/app.js`, or
  `stats/index.html` is missing. A broken site cannot merge.
- **Every release** (`.github/workflows/release.yml`, `docs-site` job) runs
  `just docs-site` and attaches `hex-docs-site-<tag>.tar.gz` to the GitHub
  Release. The archive root is the site root, so it unzips straight into any
  static host.

Both call the same justfile recipes — `just docs-site` owns the frontend build,
the `hex site build` invocation, and the artifact assertions, and
`just example-site` does the same for the demo — so local runs, CI, and releases
cannot drift. Run them locally before touching the theme or frontend; a pass
locally means the `docs-site` job passes too.

## Cutting a release

Every release is a git tag plus a GitHub Release.

```bash
# 1. Make sure main is green.
just check

# 2. Tag on main.
git tag -a v0.1.0 -m "v0.1.0"
git push origin v0.1.0

# 3. Draft the release on GitHub using the pushed tag, then publish.
gh release create v0.1.0 --generate-notes
```

Publishing the release fires the workflow. The changelog groups commits into
Features, Bug fixes, and Other from their conventional prefixes.

## Verifying locally before you tag

Dry-run the whole pipeline without touching the tag or pushing anything:

```bash
goreleaser release --snapshot --clean --skip=publish
ls ./dist
```

Check that the archive names match `hex_<version>_<os>_<arch>.tar.gz` — GoReleaser
spells amd64 as `x86_64`, so a release names
`hex_0.0.8-alpha_darwin_arm64.tar.gz` and
`hex_0.0.8-alpha_linux_x86_64.tar.gz` — that each archive carries the binary and
`man/hex.{1,3,5,7}`, that the per-platform binaries run
(`./dist/hex_darwin_arm64_v0.0.0-…/hex --help`), and that the generated formula
under `./dist/homebrew/` looks reasonable.

## macOS Gatekeeper

hex ships **unsigned**. The release archives are `.tar.gz` and the Homebrew
formula uses `brews:` (Formula) — not `homebrew_casks:` (Cask) — because
Homebrew's formula install path extracts the tarball with `tar`, which drops the
`com.apple.quarantine` extended attribute the browser adds to downloads. Users
install with zero Gatekeeper prompts: no self-signing, no notarisation.

If the hex CLI ever ships codesigned and notarised binaries, migrate the release
pipeline to `homebrew_casks:` in `.goreleaser.yaml` and drop this workaround.

## Versioning scaffolded apps

`cmd/hex` and the `hex` library live in one module, so whatever tag built the
running CLI binary *is* the library version it should put in a scaffolded app's
`go.mod`. `hex init` sets that require line from `build.Version()` — normalized
with a leading `v` for valid Go module version syntax. `hex --version` reports the
unmodified build value.

Release binaries get the version from GoReleaser's `-ldflags`. Plain `go
build`/`go install` inside a git checkout get it from `debug.BuildInfo`'s
automatic VCS stamping (Go 1.18+), which derives a real pseudo-version from the
nearest tag with no ldflags needed. The only builds without a usable version are
ones with no VCS info at all (for example, built from a stripped source tarball):
`build.Version()` falls back to `"dev"`, which is not a valid semantic version.
The normalized `vdev` is still invalid `go.mod` syntax, so `go mod tidy` on the
scaffolded project fails loudly and tells you to pin a real version by hand. That
is the right outcome: this is an unusual build setup, not something `hex init`
should paper over by guessing a version that might be wrong.

## pkg.go.dev indexing

pkg.go.dev has no publish step: it indexes whatever version the Go module proxy
(`proxy.golang.org`) has cached, and the proxy only fetches a tag the first time
something requests it. Left alone, that first request would be whoever runs
`go get` next, which could be minutes or weeks after a release.

`.github/workflows/release.yml` closes that gap: once GoReleaser publishes, it
requests the tag from the proxy directly, forcing the fetch immediately:

```bash
curl -fsSL "https://proxy.golang.org/github.com/jordanbrauer/hex/@v/vX.Y.Z.info"
```

No tokens or auth are required — the proxy is a public, read-only mirror. If
`pkg.go.dev/github.com/jordanbrauer/hex` still does not show the new version a
few minutes after a release, run that `curl` by hand, or visit the package page
and click **Request**.

## Installing a released CLI

```bash
brew tap jordanbrauer/hex https://github.com/jordanbrauer/hex
brew install jordanbrauer/hex/hex

# Verify.
hex --help
```

Upgrading:

```bash
brew update
brew upgrade hex
```

The formula installs the `hex` binary and its `hex(1)`, `hex(3)`, `hex(5)`, and
`hex(7)` manpages, so `man hex` works offline. [[Install and scaffold your first project]]
covers the `go install` and from-checkout paths.
