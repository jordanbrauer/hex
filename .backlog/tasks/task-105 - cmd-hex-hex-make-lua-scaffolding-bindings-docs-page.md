---
id: TASK-105
title: 'cmd/hex: `hex make lua` scaffolding + bindings docs page'
status: Done
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T18:13:00Z'
labels:
  - lua
  - scaffolder
  - docs
milestone: m-8
dependencies:
  - TASK-102
  - TASK-103
ordinal: 105000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Decision-18 follow-through. Add a `hex make lua <pkg>` generator (or equivalent) that scaffolds a new binding package in the Cobra-module shape: `<pkg>/lua/module.go` with `New(bindings) *lua.Module`, private function constructors, `module.md`/`docs/<func>.md` metadata files, `//go:embed` wiring, provider registration snippet above the relevant marker, and a generated-stub placeholder. Follow the add-generator skill/marker contract; add generator tests using the existing temp-project harness.

Also add a `docs/wiki/content` bindings page: how modules are shaped, how to add a function, how stubs/docs are generated (`hex gen-lua`, `just lua-check`), and the tuple error convention.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 `hex make lua <package>` scaffolds `<pkg>/lua/module.go` (Cobra-style New(bindings) *lua.Module, private constructors, one documented example function with typed args/returns using the (value, err) convention), `module.md`, `docs/<func>.md`, and a black-box test, following the add-generator skill (Blueprint/WireSpec, embedded templates, harness tests, --dry-run/JSON report, force semantics).
- [x] #2 Provider wiring is explicit and safe: `--provider` scaffolds `<pkg>/lua/provider` (module installed in Register, soft no-op without a shared lua environment); the generator inserts its registration above `// hex:providers` only when that marker exists, otherwise prints the install snippet instead of patching arbitrary Go.
- [x] #3 The scaffolded package compiles (go build ./...), its tests pass, `hex gen-lua` emits its Teal stub with no hand-written .d.tl, and `just lua-check` is clean.
- [x] #4 Generated code follows repo conventions (no import aliases unless forced, full-sentence docstrings, embedded docs files, markers intact); manpages regenerated for the new command and docs/man drift-free.
- [x] #5 A docs/wiki bindings page documents module shape, adding a function, stub generation and the (value, err) convention.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add `lua` blueprint + embedded templates under cmd/hex/infrastructure/embedfs/templates/lua/: module.go, module.md, docs/greet.md, <pkg>.d.tl placeholder, lua_test.go, provider.go (conditional).
2. Add Service.WireImportAlias for the aliased provider import in app/boot.go, with domain tests.
3. Add cmd/hex/app/command/make/lua (cobra command, long.md, example.sh, --provider, marker-conditional wiring/snippet) and register it in the make group + harness generator list.
4. Add docs/wiki/content/lua-bindings.md and link it from welcome.md.
5. Add temp-project harness tests: files, names, --provider wiring vs missing-marker snippet, dry-run/json/force; regenerate docs/man.
6. Verify: gofmt, build, vet, test -race, temp-project go build/tests + gen-lua round-trip, just examples, lua-check, gen-man drift, lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built the decision-18 `hex make lua <package>` generator plus the wiki bindings page.

Generator: new `lua` blueprint in cmd/hex/infrastructure/embedfs/generator_repository.go over embedded templates (templates/lua/): Cobra-shaped module.go with New(bindings) *lua.Module, an unaliased hex/lua import, a private greet handler demonstrating typed args plus a typed options struct via Call.OptDecode and the (value, err) tuple; module.md and docs/greet.md embedded; a placeholder .d.tl carrying greet's signature (replaced by gen-lua); a black-box lua_test.go; and a provider.go template. Command package cmd/hex/app/command/make/lua (long.md/example.sh, --provider, shared --dry-run/--format/--force), registered in the make group and in the harness generator matrix. Provider wiring is conditional in the command (the Blueprint model cannot express it): aliased import plus registration above a bare // hex:providers line; a missing marker or missing app/boot.go prints the install snippet to stderr and emits a skip action instead of patching Go.

Domain: added Service.WireImportAlias for the forced provider import alias, and tightened markerLineIndex to whole-line matching so a prose doc-comment that starts with the marker text is never an insertion point (the round-1 repro spliced code at file scope). insertImportLine now gofmt-formats the wired file so imports stay sorted.

Docs: docs/wiki/content/lua-bindings.md (module shape, (value, err), adding a function, catalog/gen-lua/just lua-check with the manual catalog step stated, typed table args via Call.Decode, provider wiring, REPL) linked from welcome.md; hand-authored long.md/help; docs/man/hex.1.md regenerated.

Evidence: temp project scaffolded with make lua payment --provider builds (go build ./...), the generated test passes (go test ./payment/...), and gofmt -l payment/ app/boot.go is empty; the placeholder stub type-checks a Teal require('payment').greet(...) call and rejects greet(42); genlua.Render(descriptor) emits exactly the canonical stub at payment/lua/payment.d.tl; the provider is a soft no-op without a bound lua env and installs/calls greet through the shared env when luaprovider is registered; a prose-marker boot.go stays byte-identical and prints the snippet; --dry-run --format json reports create/wire and writes nothing; a forced rerun is idempotent. Gates: gofmt clean, go build, go vet, go test -race ./..., just examples, just lua-check clean, gen-man idempotent, GOTOOLCHAIN=go1.26.11 golangci-lint run ./... 0 issues (just lint's man-check only fails pre-commit because docs/man is intentionally uncommitted). Two independent review rounds: round 1 found the marker-prefix bug and imprecise catalog claims; both fixed; round 2 verdict 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: new lua blueprint + embedded templates, cmd/hex/app/command/make/lua command, make-group and harness registration, Service.WireImportAlias, whole-line marker matching + gofmt import insertion, harness/domain tests, docs/wiki/content/lua-bindings.md linked from welcome.md, regenerated docs/man/hex.1.md.

Why: decision-18 follow-through — one command scaffolds a Cobra-shaped Lua module descriptor with embedded docs, a typed options example, a placeholder Teal stub, tests, and optional safe provider wiring; the bindings page is the user-facing reference.

Verification: temp-project scaffold builds/tests/gofmt-clean; placeholder stub type-checks and rejects wrong types; genlua.Render emits the canonical stub at the gen-lua target; provider soft no-op + shared-env install verified; prose marker leaves boot.go untouched; dry-run/json/force semantics covered; gofmt clean, go build, go vet, go test -race ./..., just examples, just lua-check, gen-man idempotent, golangci-lint (GOTOOLCHAIN=go1.26.11, v2.15.0) 0 issues. Review: 2 rounds, final 5/5 PASS, 0 blocking.

Risks: adding a module to the gen-lua catalog remains a manual framework step (documented, per ticket scope); the placeholder stub duplicates greet's signature until regenerated; insertImportLine now gofmt-formats wired files (shared by other generators).
<!-- SECTION:FINAL_SUMMARY:END -->
