---
name: cut-release
description: Cut a hex release — tag, GitHub Release, GoReleaser pipeline, Homebrew formula bump, pkg.go.dev indexing. Use when preparing or publishing any version of the hex CLI, or when a release workflow fails and needs diagnosis.
---

# Cut a hex release

Canonical reference: `docs/wiki/content/operations/releasing.md` — read it if
anything here conflicts. The pipeline ships **the `hex` CLI only**; the library is
consumed via `go get` against the same git tag.

## Sequence

1. **Preflight**: `main` is green — `just check` passes locally and CI is
   green on the commit you're tagging.
2. **Dry-run the pipeline** (touches nothing remote):

   ```sh
   goreleaser release --snapshot --clean --skip=publish
   ls ./dist
   ```

   Check archive names match `hex_<version>_<os>_<arch>.tar.gz`, run a
   built binary (`./dist/hex_darwin_arm64_…/hex --help`), and eyeball the
   generated formula under `./dist/homebrew/`.
3. **Tag and push**: `git tag -a vX.Y.Z -m "vX.Y.Z" && git push origin vX.Y.Z`.
   The tag doubles as the module version — there is no separate library
   release.
4. **Publish the GitHub Release**: `gh release create vX.Y.Z --generate-notes`.
   Publishing fires `.github/workflows/release.yml` (GoReleaser), which
   cross-compiles darwin/linux × amd64/arm64, uploads archives +
   checksums, commits the regenerated `hex.rb` formula back to `main`
   (commit message: `brew: update hex to vX.Y.Z`), and pings
   proxy.golang.org so pkg.go.dev indexes within minutes.

## Verify

```sh
brew update && brew upgrade hex   # or fresh: brew tap jordanbrauer/hex … && brew install
hex --version
```

If pkg.go.dev lags: `curl -fsSL https://proxy.golang.org/github.com/jordanbrauer/hex/@v/vX.Y.Z.info`
or hit **Request** on the package page.

## Things that will bite you

- **Unsigned binaries are deliberate.** The formula uses `brews:` (not
  `homebrew_casks:`) so Homebrew's `tar` extraction drops the quarantine
  xattr — no Gatekeeper prompts, no notarisation. Don't "fix" this
  without reading the Gatekeeper section of
  `docs/wiki/content/operations/releasing.md`.
- **`build.Version()` feeds `hex init`.** The running CLI's version
  becomes the `require` line in scaffolded go.mod files. Builds without
  VCS info report `dev`, which scaffolds an invalid go.mod *on purpose*
  (fails loudly rather than guessing). Never add a fake-version fallback.
- **Manpages**: rendered roff (`man/`) is gitignored and regenerated at
  release time; the markdown sources under `docs/man/` must already be
  committed and drift-free (`just man-check`). See the regen-manpages
  skill if the docs job fails.
