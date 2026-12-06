# hex — task runner
#
# Run `just` with no arguments to list all recipes.

set shell := ["bash", "-euo", "pipefail", "-c"]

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

# Build the documentation frontend (docs/wiki: Vite + Tailwind). Its output is
# not committed — CI builds it, then the hex binary serves/builds the site,
# exactly like rendered manpages.
frontend:
    cd docs/wiki && npm ci --silent && npm run build

# Iterate on the documentation frontend with Vite's watcher.
frontend-watch:
    cd docs/wiki && npm install --silent && npm run dev

# Build the documentation site artifact (frontend + hex site build).
# Writes dist/wiki/ — a release artifact, never committed.
docs-site: frontend bin
    ./hex site build docs/wiki/content --theme docs/wiki/theme \
        --assets docs/wiki/public --out dist/wiki
    @echo ""
    @echo "→ dist/wiki built; entry: dist/wiki/index.html"
    @echo "  view: just docs   (serves at http://localhost:8080)"

# Serve the documentation site locally (frontend build, then hex site serve).
# This is what you want while reading/writing docs: http://localhost:8080
docs-serve: frontend bin
    @echo "→ http://localhost:8080"
    ./hex site serve docs/wiki/content --theme docs/wiki/theme --assets docs/wiki/public --dev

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

# Run golangci-lint, plus the format + generated-docs checks CI also gates on.
lint: fmt-check man-check
    golangci-lint run ./...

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
[private]
man-check:
    #!/usr/bin/env bash
    set -euo pipefail
    go run ./cmd/hex gen-man
    if ! git diff --quiet -- docs/man; then
        echo "Generated manpage markdown is stale."
        echo "Run 'just man' (or 'go run ./cmd/hex gen-man') and commit docs/man/*.md."
        git diff -- docs/man
        exit 1
    fi

# Tidy the module graph.
tidy:
    go mod tidy

# Regenerate the manpage markdown sources and render them to roff with
# pandoc. Requires pandoc on PATH. Generated: docs/man/hex.{1,3}.md;
# hand-authored: docs/man/hex.5.md, docs/man/hex.7.md.
man:
    go run ./cmd/hex gen-man
    @mkdir -p man
    @for f in docs/man/*.md; do \
        base=$(basename "$f" .md); \
        pandoc -s -t man "$f" -o "man/$base"; \
        echo "→ man/$base"; \
    done

# Full pre-commit gate: lint (fmt-check + man-check + golangci-lint), vet, race tests and examples.
check: lint vet race examples

# Remove build/test artifacts.
clean:
    rm -f coverage.out coverage.html
    go clean -testcache
