---
id: TASK-36
title: Convert white-box test files to black-box _test packages
status: Done
assignee: []
created_date: '2026-12-04T22:32:00Z'
updated_date: '2026-12-06T21:31:00Z'
labels:
  - tests
  - tech-debt
milestone: m-0
dependencies: []
ordinal: 36000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
12 test files predate the black-box test convention (AGENTS.md: Test packages and boundaries) and use the internal package: cmd/hex/app/command/{init/cmd_test,root_test,plugin_test,docs_test}.go, cmd/hex/domain/generator/{service,case,cli}_test.go, tui/components/repl/repl_test.go, lua/repl/{complete,eval,tabulate,repl}_test.go. Convert each to package <pkg>_test exercising only exported API; where a test reaches for internals, treat it as an API design gap (export a real option/constructor) rather than keeping the white-box test. examples/swapi/main_test.go is exempt (package main cannot be imported).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 All 12 listed files use package <pkg>_test; the repo has zero white-box test packages apart from package main (examples/swapi/main_test.go exempt).
- [x] #2 Converted tests exercise only exported API: no test-only exported methods, unexported seams, or mutable globals added anywhere. Where a test used internals, the behaviour is reached through the public surface (Console/Eval/Completer, cobra commands, generator.Service) or a genuinely public option/constructor.
- [x] #3 Behavioural coverage is preserved: every old test maps to a new test or to a documented public-path equivalent; no assertion is dropped silently and before/after test counts per package are recorded in the notes.
- [x] #4 Any production API added is a real, documented option/constructor (docstrings + its own test), justified in the notes; no debug helpers exported just for tests.
- [x] #5 gofmt clean, go vet, go test -race ./... green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Convert the 12 listed test files to package <pkg>_test, reaching internals through exported paths (lua/repl.Completer/Eval/Console/Run, tui Model View/History/Submissions, cobra commands, generator.Service).
2. Close the one genuine API gap: export lua/repl.LoadHistory/SaveHistory (documented, tested by the converted history tests) and note it in docs/wiki/content/repl.md.
3. Preserve every assertion; record before/after top-level test counts plus any merged mappings.
4. Verify: gofmt -l ., go build ./..., go vet ./..., go test -race ./... (golangci-lint unavailable locally; lint deferred to CI).
5. Independent reviewer subagent, fix findings, then one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
## Implementation notes

### Test counts (top-level, `go test -list '.*' <pkg>` before → after)

- `cmd/hex/app/command`: 4 → 4
- `cmd/hex/app/command/init`: 4 → 4
- `cmd/hex/domain/generator`: 22 → 21 (one documented merge, below)
- `lua/repl`: 37 → 37
- `tui/components/repl`: 24 → 24

### Public-path mappings for tests that used internals

- `lua/repl` completion: `parseCompletionContext` / `globalCandidates` / `memberCandidates` → end-to-end `repl.Completer(env)`. `TestCompleter_walksCompletionContext` covers 6 cursor contexts in a table (bare identifier, member, chained member, trailing dot, call-arg identifier, call-arg member); empty input and after-a-non-identifier each have their own test (`TestCompleter_emptyInputOffersEveryGlobal`, `TestCompleter_afterNonIdentifierOffersAllGlobals`). `TestCompleter_filtersByGlobalPrefix` covers prefix filtering and underscore hiding; `TestCompleter_unreachableReceiverYieldsNoCandidates` covers missing and non-table receivers; `TestCompleter_endToEnd` kept.
- `lua/repl` table rendering: `tabulate` → `repl.Eval` expression results, which Eval's docstring guarantees render through the same grid the REPL uses. All 8 assertions kept.
- `lua/repl` continuation/error shaping: `isIncompleteError` → Eval's exported `incomplete` return (`TestEval_reportsIncompleteInput`, same 7 sources); `trimTraceback` → Eval's returned error text (`TestEval_trimsTraceback`).
- `lua/repl` history: `loadHistory` / `saveHistory` → exported `repl.LoadHistory` / `repl.SaveHistory` (see API justification).
- `tui/components/repl`: `m.input.Value()` → `View()` text (the exported rendering of the prompt line; helper strips SGR sequences and the trailing cursor cell); `m.history` → `Model.History()`; `m.quit` → the returned `tea.Cmd` resolving to `tea.QuitMsg` (the public program-exit signal — bubbletea's sequence message type is unexported, so the bundle is walked via reflection; a broken walk fails closed); `m.completionActive` → completer call counts (a fresh completion re-invokes the completer, cycling does not).
- `cmd/hex/domain/generator`: `insertBeforeMarker` → `Service.WireMarker` (real run); `writeFile` → `Service.WriteRaw`; `parseModulePath` → `ProjectRoot` over a temp `go.mod`. Merge: the old `TestParseModulePath`, `TestParseModulePath_missing`, and `TestProjectRoot_findsGoMod` assert three guarantees now carried by `TestProjectRoot_readsModulePath` and `TestProjectRoot_missingModuleDirective`.
- `cmd/hex/app/command/init`: `goModuleVersion` / `resolveInitConfig` / the `initConfig` template fields → end-to-end `hex init` runs through the real cobra command and generator provider (`TestInit_goModRequiresBinaryHexVersion`, `TestInit_goModHexVersionHasSingleVPrefix`, `TestInit_providerLuaFileHasPackageDocumentation`, `TestInit_agentsMdReflectsChosenComponents`). Caveat: a `go test` build always reports `build.Version() == "dev"`, so the "input already v-prefixed" branch of `goModuleVersion` is unreachable through any exported API; it is covered by the `TrimPrefix`-derived expectation instead. No seam was exported for it.
- `cmd/hex/app/command` plugin/root tests use only `command.Root`; the missing-`.hex/command` case now asserts the user-visible contract (no `Plugins:` group in `--help`) instead of the unexported group ID.

### Production API added (AC #4)

`repl.LoadHistory(appName string) []string` and `repl.SaveHistory(appName string, history []string) error` in `lua/repl/repl.go` — renamed from the unexported `loadHistory` / `saveHistory`, which `Run` still calls unchanged. Justification: history persistence was reachable only through `Run(Options{Interactive: true})`, which requires a TTY; hosts driving a `Console` behind their own UI, and the tui `Model.History`/`SetHistory` accessors documented "for persisting between sessions", had no public way to reuse the same file. Both carry full docstrings, are exercised by 5 converted tests, and are documented in `docs/wiki/content/repl.md` § History persistence. No test-only accessors, seams, or mutable globals were added.

### Verification

- `gofmt -l .` → clean; `go build ./...` → ok; `go vet ./...` → ok; `go test -race -count=1 ./...` → exit 0, all packages ok.
- `golangci-lint` (v2.12.2) is installed but cannot typecheck under the local Go 1.27.4 toolchain (export data version 5 > max supported 4), so `just lint` / `just check` could not run and are deferred to CI. No cobra flag or command-tree changes, so manpages are unchanged.

### Out of scope (pre-existing, left for follow-ups)

- `cmd/hex/app/command/plugin_test.go` still inlines its plugin `config.toml` / `run.lua` fixtures as Go strings (predates this ticket; moving them under `testdata/` is a separate change).
- `tui/components/repl.Model.quit` is now write-only in production (no exported observer); deleting the field is a small follow-up, not this ticket's scope.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Converted all 12 white-box test files to black-box `_test` packages and reached every former internal through an exported path: `repl.Completer` for completion contexts, `repl.Eval`/`Console`/`Run` for tabulation, incomplete detection, traceback trimming and REPL behaviour, the real cobra commands for the CLI/init tests, and `generator.Service`/`ProjectRoot` for the generator. The one genuine API gap — REPL history persistence, previously reachable only through the TTY-gated interactive loop — is now `repl.LoadHistory` / `repl.SaveHistory`, documented in code and in the wiki, and covered by the converted history tests. No test-only exports, seams or mutable globals were added.

Verification: gofmt clean, `go build ./...` ok, `go vet ./...` ok, `go test -race -count=1 ./...` green. golangci-lint cannot typecheck under the local Go 1.27.4 toolchain (export-data version), so `just lint`/`just check` are CI's job; no cobra tree changes, so manpages are unchanged. Per-package top-level test counts: command 4→4, init 4→4, generator 22→21 (documented three-into-two merge), lua/repl 37→37, tui/components/repl 24→24.

Risks: two review notes were corrected to match the tree (completer test split, lint unavailability reason). Pre-existing out-of-scope items are recorded in the notes (inline plugin fixtures in plugin_test.go; now write-only `Model.quit`).
<!-- SECTION:FINAL_SUMMARY:END -->
