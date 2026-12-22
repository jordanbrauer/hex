# hex — task runner
#
# Run `just` with no arguments to list all recipes.

set shell := ["bash", "-euo", "pipefail", "-c"]

# golangci-lint version used by CI and the `lint-tool` recipe. Keep this in
# sync with .github/workflows/ci.yml — the pin exists so local and CI agree,
# and because older releases cannot read the export data of newer Go
# toolchains (v2.12.2 fails on Go 1.27; v2.15.0 supports it).
golangci_version := "v2.15.0"

# List available recipes.
default:
    @just --list

# Build all packages (compile check — writes no binaries).
build:
    go build ./...

# Each example under examples/ keeps its own module and its
# `replace github.com/jordanbrauer/hex => ../..` directive, so it compiles
# exactly as a consumer's app would. Modules are discovered by scanning for
# go.mod files — a new example is picked up automatically, no list to
# maintain. examples/wiki is a Node/Vite project (frontend/site work, not this
# recipe); examples/ai-lua lives in the root module, covered by `just build`
# and `just race`.
#
# Examples must stay hermetic: no network, no external services. If one ever
# genuinely needs either, gate that test on testing.Short(), pass -short here,
# and note the reason above the recipe.
#
# Build, vet and test every example app under examples/.
examples:
    #!/usr/bin/env bash
    set -euo pipefail
    found=0
    while IFS= read -r mod; do
        dir=$(dirname "$mod")
        found=1
        echo "→ ${dir}"
        ( cd "$dir" && go build ./... && go vet ./... && go test ./... ) \
            || { echo "examples: ${dir} failed" >&2; exit 1; }
    done < <(find examples \( -name node_modules -o -name vendor \) -prune \
        -o -name go.mod -print | sort)
    if [ "$found" -eq 0 ]; then
        echo "examples: no go.mod files found under examples/" >&2
        exit 1
    fi

# Build the documentation frontend (docs/wiki: Vite + Tailwind) straight into
# the site artifact's asset directory, dist/wiki/assets. Its output is not
# committed — the `docs-site` CI job and the release workflow build it, then the
# hex binary builds the site around it (preserving assets/), exactly like
# rendered manpages. pnpm is pinned by the package's `packageManager` field;
# corepack provides it.
frontend:
    cd docs/wiki && pnpm install --frozen-lockfile --silent && pnpm run build

# Build the example wiki's frontend (examples/wiki) into dist/wiki-example/assets.
# The `docs-site` CI job runs this (via example-site) so the demo project's
# Vite/Tailwind setup cannot rot; the output is never committed.
frontend-example:
    cd examples/wiki && pnpm install --frozen-lockfile --silent && pnpm run build

# Iterate on the documentation frontend with Vite's watcher (writes into
# dist/wiki/assets). Uses a mutable install (no --frozen-lockfile) so adding a
# dependency updates the lockfile.
frontend-watch:
    cd docs/wiki && pnpm install --silent && pnpm run dev

# Build the documentation site artifact (frontend + hex gen docs) and assert
# every file the site promises exists. Writes dist/wiki/ — a release artifact,
# never committed and never published: the `docs-site` CI job runs this on every
# push to main and every PR to verify the site builds, and the release workflow
# runs it to attach hex-docs-site-<tag>.tar.gz to the GitHub Release (no Pages,
# no gh-pages). Theme and assets come from docs/wiki/content/site.toml, so no
# --theme/--assets flags here; the frontend has already written
# dist/wiki/assets, which `hex gen docs` preserves. Keep the build sequence
# here, not in YAML, so CI, release and contributors cannot disagree.
docs-site: frontend bin
    #!/usr/bin/env bash
    set -euo pipefail

    # `hex gen docs` swaps --out in after a successful render, so the
    # assertions below can only pass on files this run produced (plus the
    # docs frontend's preserved assets/).
    ./hex gen docs --out dist/wiki
    just assert-site dist/wiki

    echo ""
    echo "→ dist/wiki built and verified; entry: dist/wiki/index.html"
    echo "  view: just docs   (serves at http://localhost:8080)"

# Build the example wiki's site with the freshly built CLI and verify it. The
# `docs-site` CI job runs this so the reference consumer project (frontend,
# theme, declared site.toml layout) cannot drift from the engine. Writes
# dist/wiki-example/ — a build artifact, never committed; the frontend has
# already written dist/wiki-example/assets, which `hex gen docs` preserves.
example-site: frontend-example bin
    #!/usr/bin/env bash
    set -euo pipefail

    ./hex gen docs --dir examples/wiki/content --out dist/wiki-example
    just assert-site dist/wiki-example

    # examples/wiki opts into the API docs tab: the demo site must ship both
    # the rendered page and the copied OpenAPI spec artifact.
    for f in api/index.html api/openapi.json; do
        if [ ! -s "dist/wiki-example/$f" ]; then
            echo "example-site: dist/wiki-example/$f is missing or empty" >&2
            exit 1
        fi
    done

    echo "→ dist/wiki-example built and verified"

# Assert a built site directory contains every file the frontend, search, graph
# and stats contracts promise. Helper for docs-site and example-site.
[private]
assert-site dir:
    #!/usr/bin/env bash
    set -euo pipefail

    for f in index.html search-index.json graph.json \
        assets/css/app.css assets/js/app.js \
        assets/css/api.css assets/js/api.js stats/index.html; do
        if [ ! -s "{{dir}}/$f" ]; then
            echo "assert-site: {{dir}}/$f is missing or empty" >&2
            exit 1
        fi
    done

# Serve the documentation site locally (frontend build, then hex gen docs --serve).
# This is what you want while reading/writing docs: http://localhost:8080
docs-serve: frontend bin
    @echo "→ http://localhost:8080"
    ./hex gen docs --serve --dev

# Shorthand: `just docs` serves the site.
alias docs := docs-serve


# Build the runnable hex CLI into ./hex (gitignored) and report its version.
# Requires the frontend build: run `just frontend` first (CI does).
bin:
    go build -o hex ./cmd/hex
    @./hex --version

# Install the hex CLI into your Go bin dir (go install ./cmd/hex).
install:
    go install ./cmd/hex

# Run tests.
test:
    go test ./...

# Run tests with the race detector.
race:
    go test -race ./...

# Run tests verbosely, race-enabled, with coverage.
test-all:
    go test -race -v -cover ./...

# Start the pinned Postgres fixture used by the db/postgres integration
# suite. Requires a Docker-compatible runtime with Compose v2. The image tag
# lives in compose.yaml and .github/workflows/ci.yml — bump both together.
postgres-up:
    docker compose up -d --wait postgres

# Stop the Postgres fixture and delete its volume.
postgres-down:
    docker compose down --volumes

# Run the integration-tagged suite (currently only db/postgres) with the
# race detector. HEX_TEST_POSTGRES_DSN is honoured when already set; otherwise it points at
# the fixture `just postgres-up` starts. Every test creates and drops its own
# database, so the suite needs a role allowed to CREATE DATABASE.
test-integration:
    HEX_TEST_POSTGRES_DSN="${HEX_TEST_POSTGRES_DSN:-postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable}" \
        go test -race -tags=integration ./...

# decision-4 named this entry point `postgres-test`; keep that spelling
# working while the ticket uses `test-integration`.
alias postgres-test := test-integration

# Emit an HTML coverage report to coverage.html.
cover:
    go test -race -coverprofile=coverage.out ./...
    go tool cover -html=coverage.out -o coverage.html
    @echo "→ coverage.html"

# Run go vet.
vet:
    go vet ./...

# Run golangci-lint, plus the format + generated-source checks CI also
# gates on: generated Teal stubs, then the manpages that render from them.
lint: fmt-check lua-check man-check
    golangci-lint run ./...

# Install the pinned golangci-lint (matches CI) into $(go env GOPATH)/bin.
# Run this once after upgrading Go: older releases cannot decode the export
# data of newer toolchains, so `just lint` fails for toolchain reasons.
lint-tool:
    go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@{{golangci_version}}

# govulncheck is pinned here and run through `go run ...@version`, outside the
# module graph: the tool is a dev/CI dependency, not something consumers of hex
# inherit through go.mod. Bump the pin deliberately — the `vuln` CI job runs
# this exact recipe, so there is only one place to bump.
#
# It needs the network for the vulnerability database, which is why it is not
# folded into the hermetic `check` gate — the opposite of `examples`, which is
# part of `check` precisely because it needs nothing but Go.
#
# Scan the root module for known vulnerabilities and fail on findings.
vuln:
    go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

# Format all Go source in place.
fmt:
    gofmt -s -w .

# Verify formatting is clean; fail if anything would change. Helper for lint.
[private]
fmt-check:
    @diff=$(gofmt -s -l .); \
    if [ -n "$diff" ]; then \
        echo "unformatted files:"; echo "$diff"; exit 1; \
    fi

# Verify generated manpage markdown matches the command tree. Helper for lint.
#
# Only `git diff` is needed here: the generator writes a fixed page set
# (hex.1.md and hex.3.md), so there is no untracked-new-page case to catch —
# unlike lua-check, where a newly catalogued module creates a new stub file.
[private]
man-check:
    #!/usr/bin/env bash
    set -euo pipefail
    go run ./cmd/hex gen man
    if ! git diff --quiet -- docs/man; then
        echo "Generated manpage markdown is stale."
        echo "Run 'just man' (or 'go run ./cmd/hex gen man') and commit docs/man/*.md."
        git diff -- docs/man
        exit 1
    fi

# Verify generated Teal type stubs match their Lua module descriptors. Runs
# before man-check because hex.3 renders from the same descriptors. Helper for
# lint.
#
# Compared with git status rather than git diff on purpose: a newly catalogued
# module generates a brand-new <pkg>/lua/<module>.d.tl, which git diff cannot
# see. One porcelain status catches every case — untracked, modified, staged,
# and deleted stubs — and prints a deterministic, sorted report. Gitignored
# paths are out of scope: git status skips them, and a catalogue Target under
# an ignored directory is a repository-layout bug rather than stub drift.
# The luacheck step catches the other direction: a tracked <pkg>/lua/*.d.tl
# with no catalogue Target (an orphan left behind after a catalogue entry or
# Target changed), which regeneration leaves untouched and git status reports
# clean.
[private]
lua-check:
    #!/usr/bin/env bash
    set -euo pipefail
    go run ./cmd/hex gen lua
    go run ./gen/framework/cmd/luacheck
    status=$(git status --porcelain --untracked-files=all -- '*.d.tl')
    if [ -n "$status" ]; then
        echo "Generated Teal type stubs are stale, untracked, or deleted."
        echo "Run 'just lua' (or 'go run ./cmd/hex gen lua') and commit every"
        echo "<pkg>/lua/*.d.tl it writes, including new files ('git add')."
        echo
        echo "$status"
        echo
        git diff HEAD -- '*.d.tl' || true
        exit 1
    fi

# Tidy the module graph.
tidy:
    go mod tidy

# Regenerate the Lua Teal type stubs from their module descriptors. Run this
# after changing a module descriptor — every framework binding is catalogued in
# gen/framework/catalog.go — and commit the regenerated
# <pkg>/lua/<module>.d.tl, including new files.
lua:
    go run ./cmd/hex gen lua

# Regenerate the manpage markdown sources and render them to roff with
# pandoc. Requires pandoc on PATH. Generated: docs/man/hex.{1,3}.md;
# hand-authored: docs/man/hex.5.md, docs/man/hex.7.md.
man:
    go run ./cmd/hex gen man
    @mkdir -p man
    @for f in docs/man/*.md; do \
        base=$(basename "$f" .md); \
        pandoc -s -t man "$f" -o "man/$base"; \
        echo "→ man/$base"; \
    done

# Print internal coupling metrics and enforce package boundary rules.
arch:
    go test -v -run '^TestArchitecture_' ./

# Full pre-commit gate: lint (fmt-check + lua-check + man-check + golangci-lint), vet, race tests and examples.
check: lint vet race examples

# Remove build/test artifacts.
clean:
    rm -f coverage.out coverage.html
    go clean -testcache
