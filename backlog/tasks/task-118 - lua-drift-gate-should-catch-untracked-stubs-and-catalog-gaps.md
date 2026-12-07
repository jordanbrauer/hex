---
id: TASK-118
title: 'lua: drift gate should catch untracked stubs and catalog gaps'
status: Done
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-07T23:58:00Z'
labels:
  - lua
  - tooling
milestone: m-8
dependencies:
  - TASK-103
  - TASK-116
ordinal: 118000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Deferred notes from TASK-103/105. `just lua-check` regenerates and diffs, but like man-check it ignores untracked new stub files, and the genlua catalog is a manual list: a descriptor-backed module that is not in the catalog silently has no generated stub. Make the gate catch both: fail when a `*/lua/*.d.tl` stub is untracked, and add a catalog-completeness test/check (every descriptor-backed binding package is reachable from the catalog; raw-only functions are called out explicitly). Keep the check deterministic and CI-friendly.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 `just lua-check` (or an adjacent CI step) fails when a generated stub exists but is not tracked by git.
- [x] #2 A catalog-completeness check fails when a descriptor-backed module is missing from genlua, or when a module has raw functions that cannot be stubbed without explicit metadata; the failure names the package.
- [x] #3 Tests cover both failure modes and the clean case; docs mention the new checks.
- [x] #4 No new dependencies; gofmt/vet/race green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extend `just lua-check` (and the mirrored CI docs job) to fail on any `*.d.tl` git status entry — untracked, modified, staged, or deleted — with an actionable, deterministic message; note why man-check stays as-is.
2. Add `Function.IsRaw()` to hex/lua so a catalogue check can see raw functions, with a black-box test.
3. Add `gen/framework/completeness_test.go`: scan top-level `<pkg>/lua` dirs via go/parser for `func New(...) *x.Module`, fail when a descriptor-backed package is missing from `framework.Catalog()`; fail when a catalogued module declares a raw function with no Params/Returns. Tests for both failure modes and the clean case, fixtures under `gen/framework/testdata/`.
4. Docs: AGENTS.md + docs/wiki/content/lua-bindings.md mention untracked-stub detection and catalog completeness (test names).
5. Verify: gofmt, build, vet, test -race, just examples, just lua-check (including an untracked-stub repro), just man-check, GOTOOLCHAIN=go1.26.11 just lint; independent review; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Changed: (1) justfile lua-check now regenerates then fails on any `*.d.tl` `git status --porcelain --untracked-files=all` entry (untracked, modified, staged, deleted), printing the status lines plus `git diff HEAD`; CI's docs job runs the identical command. man-check keeps git diff with a comment explaining the generator's fixed page set, so this ticket is Lua-only. (2) lua.Function.IsRaw() exposes raw-vs-typed for catalogue checks. (3) gen/framework/completeness_test.go scans top-level <pkg>/lua dirs with stdlib go/parser for package-level `func New(...) *<alias>.Module`, fails naming a package missing from framework.Catalog() (documented assumption: module name == package dir), and fails naming `module.function` for a catalogued lua.Raw with neither Params nor Returns. (4) Docs: AGENTS.md, docs/wiki/content/lua-bindings.md, and ADR-0026's stale TASK-118 forward reference.

Evidence: untracked repro `mkdir -p orphan/lua && printf -- '-- stub\n' > orphan/lua/orphan.d.tl; just lua-check` -> exit 1, reports `?? orphan/lua/orphan.d.tl`; clean tree -> exit 0. Mutation proofs: dropping the site entry from Catalog() fails TestCatalog_coversEveryDescriptorBackedBindingPackage naming `site/lua`; dropping Params/Returns from db.transaction fails TestCatalog_rawFunctionsDeclareStubMetadata naming `db.transaction`. Fixture failure/clean cases: TestCatalogueGaps_namesAPackageMissingFromTheCatalogue, TestCatalogueGaps_isEmptyForACompleteCatalogue, TestUnannotatedRawFunctions_namesARawFunctionWithoutMetadata, TestUnannotatedRawFunctions_acceptsTypedAndAnnotatedFunctions, TestDescriptorPackages_findsOnlyDescriptorConstructors. Gates: gofmt clean, go build, go vet, go test -race ./..., just examples, just lua-check, just man-check, GOTOOLCHAIN=go1.26.11 just lint (0 issues); gen stub and docs/man bytes unchanged; no go.mod/go.sum change.

Deferred (out of scope, owner decision): a tracked <pkg>/lua/*.d.tl that is no match for any catalogue Target is not flagged (e.g. after removing a catalogue entry or renaming its Target); the gate also cannot see a stub written under a gitignored path (git status skips it; `--ignored=matching` reports ignored directories and would false-positive on a clean tree). A missing committed stub fails earlier, at `go run ./cmd/hex gen lua`/`//go:embed`, with the embed error naming the file.

Review: two rounds, fresh reviewer each; final verdict 4/4 ACs PASS, 0 blocking findings, SHIP.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: lua-check gate (justfile + CI docs job) now fails on untracked/modified/staged/deleted *.d.tl via git status --porcelain; new lua.Function.IsRaw(); new gen/framework catalogue-completeness tests (go/parser scan of <pkg>/lua vs framework.Catalog(), and raw functions without Params/Returns) with testdata fixtures for both failure modes and the clean case; docs in AGENTS.md, the lua-bindings wiki page, and ADR-0026. Why: TASK-103/105 deferred the untracked-stub and catalogue-gap holes, so a newly catalogued module could ship without a stub and an unannotated raw function could render a silently wrong stub. Verification: gofmt clean, go build, go vet, go test -race ./..., just examples, just lua-check (clean tree, plus an untracked-stub repro that fails as intended), just man-check, GOTOOLCHAIN=go1.26.11 just lint (0 issues); mutation proofs that both new tests fail naming the package/function; no generated stub or manpage bytes changed; no new dependencies. Risks: the scan assumes a binding module's require name equals its <pkg>/lua directory (true today, documented); an orphan tracked stub with no catalogue Target is not flagged (out of scope, noted on the ticket).
<!-- SECTION:FINAL_SUMMARY:END -->
