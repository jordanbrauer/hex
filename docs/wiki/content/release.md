---
title: Releasing hex
summary: How hex releases are cut and published.
tags: [reference]
---

# Releasing hex

The release pipeline ships **the `hex` CLI scaffolder**, plus one
non-binary asset: a versioned archive of this documentation site. The
rest of the repo is a Go module — consumers import it via `go get` and
resolve versions from git tags directly, no build artefacts required.
Every tag serves both purposes: it's what `go get github.com/
jordanbrauer/hex@vX.Y.Z` resolves against, *and* it's what fires the
GoReleaser workflow that publishes the CLI binaries.

Publishing a GitHub Release with a semver tag triggers
`.github/workflows/release.yml`, which runs
[GoReleaser](https://goreleaser.com) against `.goreleaser.yaml`:

1. Cross-compiles the `hex` CLI (`./cmd/hex`) for darwin + linux,
   amd64 + arm64.
2. Packages each build as a `.tar.gz` archive with `checksums.txt`.
3. Uploads archives + checksums as release assets.
4. Regenerates `hex.rb` at the repo root pointing at the new
   archives and commits it back to `main`. Homebrew's tap loader
   accepts formulas at `./`, `Formula/`, or `HomebrewFormula/`;
   hex uses the root path for a flatter layout.
5. Pings the Go module proxy for the new tag so `pkg.go.dev` indexes
   the release within minutes. See "Godoc indexing" below.

A second job in the same workflow (`docs-site`) then builds this
documentation site and attaches `hex-docs-site-<tag>.tar.gz` to the
release. See "Documentation site artifact" below.

## Documentation site artifact

The docs site (`docs/wiki/`) is a release artifact, like the rendered
manpages: never committed and never embedded in the framework binary
(ADR-0023). Two workflows touch it, and neither publishes to a Pages
site — there is no `gh-pages` branch and no repository Pages setting.

- **Every push to `main` and every pull request**
  (`.github/workflows/ci.yml`, `docs-site` job) builds both wiki
  frontends and both sites (the docs site and the example demo), then
  fails if `index.html`, `search-index.json`, `graph.json`,
  `assets/css/app.css`, `assets/js/app.js`, or `stats/index.html` is
  missing. A broken site cannot merge.
- **Every release** (`.github/workflows/release.yml`, `docs-site` job)
  runs `just docs-site` and attaches `hex-docs-site-<tag>.tar.gz` to the
  GitHub Release. The archive root is the site root, so it unzips
  straight into any static host. It is attached by `gh release upload`
  after GoReleaser, so it is not listed in GoReleaser's
  `checksums.txt`; rebuild it with `just docs-site` from the tag if you
  need to verify its contents.

All of them call the same justfile recipes — `just docs-site` owns the
frontend build, the `hex site build` invocation, and the artifact
assertions, and `just example-site` does the same for the demo — so
local runs, CI and releases cannot drift. Run them locally before
touching the theme or frontend; a pass locally means the `docs-site` job
passes too.

## Cutting a release

Every release is a git tag + GitHub Release pair.

```sh
# 1. Make sure main is green.
just check

# 2. Tag on main.
git tag -a v0.1.0 -m "v0.1.0"
git push origin v0.1.0

# 3. Draft the release on GitHub using the pushed tag, then publish.
gh release create v0.1.0 --generate-notes
```

Publishing the release fires the workflow. The workflow finishes with a
new commit on `main` of the form `brew: update hex to v0.1.0` — that's
the formula bump.

## Verifying locally before you tag

Dry-run the whole pipeline without touching the tag or pushing anything:

```sh
goreleaser release --snapshot --clean --skip=publish
ls ./dist
```

Check the archive names match `hex_<version>_<os>_<arch>.tar.gz`, the
per-platform binaries run (`./dist/hex_darwin_arm64_v0.0.0-…/hex --help`),
and the generated formula under `./dist/homebrew/` looks reasonable.

## macOS Gatekeeper

hex ships **unsigned**. The release archives are `.tar.gz` and the
Homebrew formula uses `brews:` (Formula) — not `homebrew_casks:` (Cask)
— because Homebrew's formula install path extracts the tarball with
`tar`, which drops the `com.apple.quarantine` extended attribute the
browser adds to downloads. Users install with zero Gatekeeper prompts,
no self-signing, no notarisation.

If hex CLI ever ships codesigned + notarised binaries, migrate the
release pipeline to `homebrew_casks:` in `.goreleaser.yaml` and drop
this workaround.

## Versioning the library in scaffolded apps

`cmd/hex` and the `hex` library live in one module, so whatever tag
built the running CLI binary *is* the library version it should put
in a scaffolded app's `go.mod`. `hex init` sets that require line to
`build.Version()` (`cmd/hex/app/command/init/cmd.go`) — normalized with a
leading `v` when necessary for valid Go module version syntax. `hex --version`
reports the unmodified build value.

Release binaries get that from GoReleaser's `-ldflags`. Plain `go
build`/`go install` inside a git checkout get it for free from
`debug.BuildInfo`'s automatic VCS stamping (Go 1.18+), which derives a
real pseudo-version from the nearest tag with no ldflags needed. The
only builds without a usable version are ones with no VCS info at all
(e.g. built from a stripped source tarball) — `build.Version()` falls
back to `"dev"` there, which is not a valid semantic version. Normalization
therefore produces `vdev`, which remains invalid go.mod syntax, so `go mod
tidy` on the scaffolded project fails loudly and tells the user to pin a real
version by hand. That's the right outcome: this is an unusual, self-inflicted
build setup, not something `hex init` should paper over by guessing a version
that might be wrong.

## Godoc indexing

pkg.go.dev doesn't have a publish step — it indexes whatever version
the Go module proxy (`proxy.golang.org`) has cached, and the proxy
only fetches a given tag the first time something requests it. Left
alone, that first request would be whoever runs `go get` next, which
could be minutes or weeks after a release.

`.github/workflows/release.yml` closes that gap: once GoReleaser
publishes, it hits the proxy directly for the tag that was just
released, forcing the fetch immediately:

```sh
curl -fsSL "https://proxy.golang.org/github.com/jordanbrauer/hex/@v/vX.Y.Z.info"
```

No tokens or auth required — the proxy is a public, read-only mirror.
If `pkg.go.dev/github.com/jordanbrauer/hex` still doesn't show the new
version a few minutes after a release, re-run that `curl` by hand, or
visit the package page and click **Request**.

## Installation, once released

```sh
brew tap jordanbrauer/hex https://github.com/jordanbrauer/hex
brew install jordanbrauer/hex/hex

# Verify.
hex --help
```

Upgrading:

```sh
brew update
brew upgrade hex
```
