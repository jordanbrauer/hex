---
id: doc-4
title: Static Analysis Audit
type: other
created_date: '2026-12-04T20:53:00Z'
---

# Static analysis

What hex runs today, what's available in the Go ecosystem beyond that,
and a prioritized plan for closing the gaps. Written up after an
audit of the repo's meta/tooling surface (see git log around
`.github/dependabot.yml`, `SECURITY.md`, etc. for the sibling audit).

## What hex runs today

`.golangci.yml` deliberately runs a **lenient** set of bug-pattern,
maintainability and idiom linters:

- `govet` — official, compiler-adjacent bug detection
- `staticcheck` — SA-rules: real bugs, dead code, performance
- `ineffassign` — unused assignments
- `gosec` — security-flavoured bug patterns (file modes, path
  traversal, SQL built by formatting, weak randomness)
- `errcheck` — error returns dropped on the floor
- `gocognit` — cognitive complexity (nesting-weighted branch count)
- `funlen` — raw function size (lines and statements)
- `maintidx` — maintainability index (complexity + volume + comments)
- `gocritic` — stable diagnostics + style checks; `captLocal` is opted
  out because `L` is gopher-lua's convention across every Lua binding
- `revive` — idiom rules (builtin shadowing, Go naming, exported doc
  comments); `unused-parameter` is disabled and `exported`'s stutter
  check is off, both documented inline with measured counts

Each plan row below landed a slice of these (rows 3–5): every finding was
fixed behaviour-preservingly or suppressed at its own line with a
reason. Aside from the pre-existing `_test.go`/QF1011 text filter in
`linters.exclusions` (an intentional exception for `var _ Interface =
expr` assertions), no path- or module-level exclusions exist. The
check-level opt-outs named above (plus `dot-imports`' gomega allowlist)
are the only broad tuning this row adds, each justified by a measured
false-positive rate in this tree rather than by preference.
`dupl` was evaluated alongside `gocritic`/`revive` (row 5) and
deliberately stays off — see the Duplication section.

Complexity thresholds sit below the upstream defaults where that catches
this tree's real outliers (`gocognit` 23) and above them where the
defaults would flag every long test table (`funlen` 100 lines / 60
statements); the rationale lives inline in `.golangci.yml`.

This is intentional (see the comment at the top of `.golangci.yml`):
enough to catch real bugs without blocking existing code on style,
ratcheted up deliberately rather than all at once. `just lint` also
folds in `fmt-check` (gofmt) and `man-check` (generated manpage
markdown drift) — see `docs/release.md` and the justfile.

CI mirrors this via the `qa` job in `.github/workflows/ci.yml`.

Two security checks run alongside that lint set, both wired up by
TASK-10: `govulncheck` over the root module (`just vuln`, the `vuln`
CI job) and CodeQL over the Go source (`.github/workflows/codeql.yml`).
Neither is part of `just check` — `vuln` needs the network for
vuln.go.dev, and CodeQL runs only on GitHub.

## The Go static analysis landscape

Useful framing: Go's compiler already does most of what tools like
PHPStan/Psalm exist to bolt onto PHP — real static types, no
null-vs-undefined ambiguity, no dynamic property bags, exhaustive
type-checking at build time. The "missing layer" those tools fill in
PHP is much thinner in Go. What's left splits into distinct concerns.
`golangci-lint` (already hex's setup) is the aggregator that bundles
all of them behind one config — like running PHPStan + Psalm +
PHP-CS-Fixer + Rector all through one runner.

### Bug-pattern detection (closest thing to PHPStan's "levels")

| Tool | What it catches | In hex today? |
|---|---|---|
| `staticcheck` | Real bugs, dead code, perf | ✅ |
| `govet` | Compiler-adjacent mistakes (struct copy w/ lock, printf arg mismatch, unreachable code) | ✅ |
| `gosec` | Hardcoded creds, weak crypto, SQL injection via string concat, unsafe file perms | ✅ |
| `errcheck` | Unchecked error returns | ✅ |

### Complexity metrics

| Tool | Measures |
|---|---|
| `gocyclo` | Classic McCabe cyclomatic complexity per function |
| `gocognit` | Cognitive complexity — weights nesting more than raw branch count; usually a better signal than cyclomatic |
| `cyclop` | Package + function complexity, newer alternative to gocyclo |
| `maintidx` | Maintainability index (complexity + volume + comments, Halstead-derived) |
| `funlen` | Raw function length (lines/statements) |
| `nestif` | Flags deeply nested `if` chains specifically |

`gocognit`, `maintidx` and `funlen` are enabled today (row 4); the
remaining tools here are not. A one-off run against the repo before that
(`gocyclo`/`gocognit`/`maintidx`/`funlen`, thresholds 12/15/-/80 lines)
surfaced, notably:

- `tui/markup/markup.go:parse` — cognitive complexity **109** (extreme outlier)
- `tui/components/repl.go:(Model).Update` — **51**
- `config/config.go:Load` — **32**
- `cmd/hex/app/command/init.go:scaffold` — **30**
- Several more in the high-teens/20s across `cmd/hex/app/command/init.go`,
  `config/`, `lua/repl/`, `httpx/`

This isn't a judgment that those functions are wrong — some (a large
`Update` switch, a markup parser) are inherently branchy — but it was a
concrete list to start from when the linter set got stricter. Row 4's
pass refactored all of them below the configured thresholds; only the
Bubble Tea `Update` switch remains suppressed, line-scoped.

### Style/idiom enforcement (PHP-CS-Fixer / Psalm's stricter checks equivalent)

`revive` (modern `golint` replacement), `gocritic` (style + minor bug
diagnostics, has auto-fix), `ireturn`, `unparam`, `unconvert`,
`wastedassign`. `revive` and `gocritic` are enabled (row 5) with the
check-level opt-outs listed above; the remaining tools are not enabled
today.

### Duplication

`dupl` — literal code-clone detection. No real Go equivalent existed
before this; PHP has similar via PHPMD's copy-paste detector. Evaluated
in row 5 and **declined**: at the upstream default of 150 tokens it
reports one clone pair in this tree, both sides the same table-driven
test in `tui/markup` (identical table shapes are the point of this
repo's dominant test idiom); at 100 tokens it reports 12 raw reports
across five packages, ten of them table boilerplate in test files; at
200 it is silent repo-wide. Revisit if a hand-found production clone
suggests the tree is drifting, starting at the default threshold.

### Dependency vulnerability scanning

`govulncheck` — the official Go team tool. This is the actual
equivalent of `composer audit` / PHP Security Advisories DB, and it's
meaningfully better than most ecosystems' versions of this check: it
cross-references your dependencies against the Go vulnerability
database **and your actual call graph**, so it only flags vulns in
code paths you actually reach, not just "a vuln exists somewhere in
this dependency tree." Cheap, fast, zero config.

Wired up by TASK-10 as `just vuln`, which fails on findings, and as the
`vuln` CI job on every push to main and every PR. The tool is pinned in
the justfile and run via `go run golang.org/x/vuln/cmd/govulncheck@<pin>`
so it never enters the module graph; the CI job runs that same recipe
rather than `golang/govulncheck-action`, which would need a second pin
(it installs `@latest`).

## CodeQL

CodeQL is GitHub's semantic code-analysis engine. Distinct from
everything above: instead of pattern/AST matching, it compiles the
code (via `go build`, traced) into a relational database representing
data flow, call graphs, and control flow, then runs dataflow queries
against it — e.g. "does user input reach `os/exec.Command` without
sanitization," SQL injection via `db/sql`, SSRF via unvalidated URLs.
This catches taint/injection bugs that pattern-based linters
(`gosec` included) only approximate.

**Runs two ways, not mutually exclusive:**

- **CI** (`.github/workflows/codeql.yml`): on push/PR to
  `main` + a weekly cron. Findings land in the repo's Security → Code
  scanning tab.
- **Local CLI**, fully offline after the initial download (no GitHub
  account/token required to run queries):

  ```sh
  # one-time: download the CLI + bundled query packs
  gh extension install github/gh-codeql   # or grab the codeql-bundle release directly

  # create a database — this runs `go build` under a tracer
  codeql database create hexdb --language=go --source-root=.

  # run the standard Go query pack
  codeql database analyze hexdb codeql/go-queries --format=sarif-latest --output=results.sarif
  ```

  View results via the VS Code CodeQL extension (renders sarif
  interactively) or convert to text/csv. Not installed on any dev
  machine as of this writing.

**Why it's relevant to hex specifically, beyond generic due diligence:**
hex embeds a **Lua runtime with a REPL** (arbitrary code execution
surface — gopher-lua sandbox correctness matters) and `hex init`
**generates files onto disk from user-controlled input** (path
traversal / arbitrary file overwrite is a real category here, not
theoretical). `hex/policy` (authz), `hex/httpx`/`hex/web` (SSRF/
injection in wrapped echo handlers) are the other areas most likely to
benefit from dataflow analysis over pattern matching.

## Plan

Ordered by cost/value, not urgency — nothing here is a fire.

| # | Action | Why this order | Status |
|---|---|---|---|
| 1 | Add `govulncheck` as a `just` recipe + CI step | Cheap, zero config, orthogonal to everything else, highest signal-to-noise of anything on this list | Done — `just vuln` + the `vuln` job in `ci.yml`; govulncheck pinned in the justfile, run outside go.mod |
| 2 | Add `.github/workflows/codeql.yml` (default Go query pack, on-push + weekly cron) | Free for public repos; catches a bug class (taint/injection) nothing else here covers; most relevant given the Lua + file-generation surface | Done — push/PR to `main` + weekly cron, `github/codeql-action` v3 init → autobuild → analyze |
| 3 | Revisit `.golangci.yml`'s lenient set — candidates: `gosec`, `errcheck` | Bug-pattern detection, not style; low false-positive risk relative to the style/complexity tools | Done — both enabled with inline rationale; real findings fixed (unchecked renders/close/flush, a skipped CLI shutdown, a missing rows.Err check, a private REPL history dir), intentional ones suppressed line-scoped with a reason. No rule-level or path-level exclusions |
| 4 | Complexity linters (`gocognit`, `funlen`, `maintidx`) | Style/maintainability, not correctness; real hits exist (see list above) but no urgency; would need per-function `//nolint` triage for the outliers before enabling repo-wide | Done — all three enabled with inline thresholds; the TASK-11 leftovers plus the other outliers were refactored behaviour-preservingly (markup table rendering + style resolution, `config.Load`, site build/serve setup, `site.Build`, provider registration/mounting, generator scaffolding, Lua flag wiring, the search driver contract). Only inherently branchy surfaces are suppressed line-scoped (the Bubble Tea `Update` message switch). No rule-level or path-level exclusions |
| 5 | Duplication (`dupl`) + broader idiom set (`revive`, `gocritic`) | Highest false-positive/bikeshed risk of the group; land last if at all | Done — evaluated. `gocritic` enabled on its default stable check set with `captLocal` disabled (64 of 68 raw findings were the gopher-lua `L` convention; the other 4 were real and fixed: a single-case type switch, an append assigned to a different slice, two `unlambda` wrappers). `revive` enabled on its default rules minus `unused-parameter` (111 of 138 raw findings, mostly interface-mandated signatures) with `exported`'s stutter sub-check off (3 breaking public-API rename demands) and `dot-imports` allowing gomega (2 findings, that library's documented idiom); the remaining 22 findings were fixed — exported doc comments, `struct_`/`real_` renames, four builtin-shadow findings across three rename sites (`max` local, `max` parameter, `close` parameter). `dupl` declined: one test-table clone pair at the default 150 tokens, 12 raw reports (10 test boilerplate) at 100, silent at 200. Revisit dupl only if a hand-found production clone appears |

Each row that gets picked up should follow the same pattern as the
existing `.golangci.yml`: document *why* a check is included or
excluded inline, the way the current file explains its `SA1019`/
`QF1001`/`fieldalignment` exclusions.
