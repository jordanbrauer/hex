---
id: TASK-130
title: 'cmd/hex: `make lua` boot.go preflight (no partial scaffold)'
status: Done
assignee: []
created_date: '2026-12-07T22:31:00Z'
updated_date: '2026-12-07T22:43:00Z'
labels:
  - lua
  - tooling
milestone: m-8
dependencies:
  - TASK-105
ordinal: 130000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split from TASK-119 (2026-12-07). `make lua` can write files before discovering that `app/boot.go` uses a single-line `func Boot(...) error { ... }` shape, leaving a partial scaffold. Fix by wiring that shape correctly or detecting/rejecting it before any files are written. Add harness tests for the single-line shape, the multi-line marker shape, and `--dry-run`; no partial tree on failure. Depends on TASK-105. Small and independent of the hex/gen refactor.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A single-line `app/boot.go` is wired correctly or rejected before any files are written.
- [x] #2 No partial scaffold remains on rejection; existing multi-line marker wiring is unchanged.
- [x] #3 Harness tests cover both shapes plus --dry-run.
- [x] #4 No new dependencies; gofmt/vet/race green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add generator.Service.PreflightWire: simulate WireImportAlias+WireMarker in memory and require the result to parse; refactor the source-level insert helpers so preflight and the real wiring share one implementation.
2. make lua: run the preflight before svc.Run when --provider is set and the // hex:providers marker exists; reject an unwireable app/boot.go with an actionable error that states nothing was written.
3. Domain tests: PreflightWire accepts the multi-line marker shape and an already-wired file, rejects single-line imports, a file-scope marker, and a missing marker without touching disk.
4. Harness tests: single-line boot.go shapes rejected with the tree byte-identical, --dry-run reports the same rejection and writes nothing, single-line Boot with the marker inside its multi-line Register call still wires, multi-line shape unchanged.
5. Update long.md + docs/wiki lua-bindings.md, regenerate manpages, run gofmt/build/vet/test -race, just examples, just lua-check, gen-man drift, GOTOOLCHAIN=go1.26.11 just lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built the `app/boot.go` preflight for `hex make lua --provider`, so an unwireable boot file is rejected before any file is written instead of after the module/provider files are already on disk.

Domain: added `generator.Service.PreflightWire(path, marker, alias, importPath, insertion)`. It simulates the exact WireImportAlias-then-WireMarker sequence on an in-memory copy and requires the result to parse; nothing is written. The source-level insert helpers now exist once (`addImportToSource`, `addInsertionToSource`) and both the preflight and the real wirings (`insertImportLine`, `WireMarker`) call them, so the simulation cannot drift from what gets written. `WireMarker` keeps its dry-run and already-wired skip semantics; the marker format, the templates and the wiring output for the multi-line `hex init` shape are unchanged.

Command: `make lua` resolves `app/boot.go` once and calls `preflightProvider` before `svc.Run`. A boot file that carries the marker but has no safe insertion point — a single-line `import "x"` (no import block), or the marker at file scope above a one-line `func Boot(...) error { ... }` — now fails up front with `...: no files were written. Register &<pkg>luaprovider.Provider{} above // hex:providers by hand, or reshape app/boot.go like `hex init` scaffolds ...`. A single-line Boot whose marker sits inside a multi-line `Register` call still wires correctly. A boot file without the marker keeps the existing print-snippet (skip) path.

Tests. Domain (`cmd/hex/domain/generator/service_test.go`): PreflightWire accepts the multi-line shape and an already-wired file, rejects a single-line import, a file-scope marker and a missing marker, and each case asserts the file was not modified. Harness (`cmd/hex/app/command/make/lua_test.go`): both unwireable single-line shapes are rejected with the tree byte-identical and no `payment/` directory; `--dry-run` (JSON and plain) reports the identical rejection with empty stdout and writes nothing; the wireable single-line-call shape still scaffolds and wires. Verified the new rejection tests fail on the pre-fix behaviour (files written first, then the error).

Docs: `cmd/hex/app/command/make/lua/long.md` and `docs/wiki/content/lua-bindings.md` document the preflight/rejection; `docs/man/hex.1.md` regenerated (only hex.1 changed).

Evidence: temp modules seeded with a go.mod and each boot shape. Single-line import → exit 1, "no files were written", tree md5-identical, `payment/` absent (real run and `--dry-run --format json`). File-scope marker → same, with the "inserting ... would not parse" detail (real run and `--dry-run`). Multi-line `hex init` shape → 8 create/wire actions and `app/boot.go` carrying the aliased import plus `&paymentluaprovider.Provider{},` above `// hex:providers`. Gates: `gofmt -l .` empty, `go build ./...`, `go vet ./...`, `go test -race ./...` green, `just examples` green, `just lua-check` clean, `go run ./cmd/hex gen-man` idempotent (md5 compare across two runs), `GOTOOLCHAIN=go1.26.11 golangci-lint run ./...` (v2.15.0) 0 issues. `just lint`'s man-check compares docs/man against HEAD and so can only pass after this ticket's commit.

Review: two independent subagent rounds. Round 1: 4/4 ACs PASS, 0 blocking findings. Round 2 re-ran the repros and gates: 4/4 PASS, 0 blocking findings; its non-blocking finding that a trial alias-aware guard over-rejected a valid hand-aligned pre-aliased import was accepted, so that guard was reverted and only error/message wording was tightened afterwards.

Left out of scope (suggested follow-ups): the same write-then-wire ordering still exists in `make frontend`, `make controller` and `make command --group` (PreflightWire is reusable there); PreflightWire is parse-only, so a provider path already imported unaliased or under another alias is not caught — a `go/parser`-based import check would close that.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: `generator.Service.PreflightWire` plus shared source-level import/marker insert helpers in `cmd/hex/domain/generator/service.go`; `hex make lua --provider` preflights `app/boot.go` before writing; domain + harness tests; `long.md`, the wiki bindings page and the regenerated manpage.

Why: the generator rendered the module and provider files first and only then wired `app/boot.go`. On a single-line boot file the wiring either failed (`import block not found`) or inserted the registration at file scope, leaving a partial/broken scaffold. The preflight simulates the exact wiring on an in-memory copy, requires it to parse, and rejects up front with a message that says nothing was written; the multi-line `hex init` shape wires exactly as before.

Verification: both single-line shapes rejected before any write (tree byte-identical, no `payment/`, same result under `--dry-run`), multi-line shape still wired above the marker; `gofmt -l .` empty, `go build ./...`, `go vet ./...`, `go test -race ./...`, `just examples`, `just lua-check`, `gen-man` idempotent, `golangci-lint` (v2.15.0, GOTOOLCHAIN=go1.26.11) 0 issues. Two review rounds: 4/4 ACs PASS, 0 blocking findings.

Risks: the preflight checks parseability, not types, so an unusual pre-existing provider import (unaliased/other alias) can still produce a non-compiling boot file — pre-existing behaviour, follow-up suggested; `WireMarker`/`WireImportAlias` error strings are reworded (`<path>: <reason>`), no test or doc depended on the old text; other makers still write before wiring and would benefit from the same preflight.
<!-- SECTION:FINAL_SUMMARY:END -->
