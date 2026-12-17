---
id: TASK-212
title: 'bdd/lua: Lua/Teal Gherkin step authoring and test-owned fs.FS suite loader'
status: Done
assignee: []
created_date: '2026-12-17T16:11:00Z'
updated_date: '2026-12-17T17:29:00Z'
labels:
  - bdd
  - lua
  - feature
milestone: m-18
dependencies:
  - TASK-93
ordinal: 212000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement the accepted decision-26 Lua step authoring layer: descriptor-backed hex/bdd/lua authoring surface (given/when/then/step style), arity dispatch to gobdd shims, declared docstring/data-table parameters, test-owned fs.FS loading of features/steps and suite trees with preserved nested paths, Lua page/action require resolution, per-suite fresh environment + per-scenario state, Lua errors/tracebacks mapped to test failures, print/log capture, Teal type-checking against generated stubs, and preflight feature-step validation. Default consumer layout is tests/acceptance/features with //go:embed in _test.go (no production embedding; no required testdata/); top-level features/ via os.DirFS is supported. Go steps remain fully supported and coexist with Lua steps; no Gherkin runner rewrite.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/bdd/lua provides a descriptor-backed Lua/Teal authoring module (with generated Teal stub/catalogue/lua-check entry and docs) supporting step registration with arity dispatch, captures, data tables, and doc strings; existing Go AddStep APIs remain fully usable.
- [x] #2 Embedded suite/step loading uses a caller-provided fs.FS directly (TASK-93 semantics), preserves nested suite paths without flattening, maps features/steps/*.{lua,tl,fnl} and features/<suite> trees, and resolves features/pages/* and features/actions/* modules for require(); default docs/layout uses tests/acceptance/features embedded only in _test.go, with top-level os.DirFS supported and no production embedding or required testdata/ path.
- [x] #3 Each suite gets a fresh Lua environment; scenario state is cleared per scenario; Lua errors/panics surface as test failures with tracebacks; print/log output is captured; unknown/undefined feature steps are reported together before Run; Teal step files type-check against stubs.
- [x] #4 Black-box tests/fixtures cover Lua and Teal steps, Go+Lua coexistence, captures/coercion, doc strings/data tables, test-owned/nested feature FS trees, require pages/actions, per-scenario state, errors/preflight, cleanup, architecture boundaries, and no-Go-recompile flows.
- [x] #5 No new dependencies; gofmt/vet/build/race/arch/lint/lua-check/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Design and implement descriptor-backed bdd/lua authoring module (given/when/then/step, step options record, generated stub/catalogue/docs).
2. Implement arity-dispatch shims (captures as strings, declared docstring/data-table), per-suite fresh env, scenario state reset, Lua error/panic tracebacks, print/log capture.
3. Implement fs.FS suite loader (explicit NewSuiteFS + LoadFS tree discovery, nested suites/steps, pages/actions require preloads, Teal/Fennel loading/typecheck, preflight feature validation).
4. Add black-box fixtures/tests, architecture test, stub drift test; update docs/wiki reference and generated manpages/catalogue.
5. Run gofmt/build/vet/race/arch/lint/lua-check/docs-site and independent review; commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built hex/bdd/lua: descriptor-backed require('bdd') module (given/when/then/step, step_options docstring/table record, embedded module.md/docs, generated bdd.d.tl stub, gen/framework catalogue + manpage entry, keyword-safe Teal field rendering for then). Arity dispatch via concrete string/docstring/DataTable shim tables (0-8 captures, declared options, clear mismatch errors). Suite embeds *bdd.Suite so Go AddStep/AddRegexStep/AddParameterTypes coexist; bdd.StepRegistrar widens webtest/bdd + browser Register so Go helper steps participate in preflight on Lua suites. fs.FS loader (LoadFS suite tree + explicit NewSuiteFS) reads directly via gobdd WithFeaturesFS, preserves nested suite names/subtest prefixes, discovers shared/ancestor/local steps .lua/.tl/.fnl, maps pages/actions to dotted require names with suite-local/ancestor aliases, preloads Teal/Fennel modules, typechecks Teal steps/modules against generated/installed/adjacent .d.tl stubs, fresh env per suite closed in t.Cleanup, per-scenario state reset via BeforeScenario, line-numbered Lua tracebacks + Go stack on binding panic, print/log captured to step test log, tag-aware preflight reporting all unknown/undeclared/arity issues together before gobdd runs. Docs: bdd/lua reference page + bdd/webtest-bdd wiki links, module docs, CONTEXT Step entry, README matrix. Fixtures/black-box tests cover Lua/Teal/Fennel, Go+Lua coexistence, captures/coercion, docstrings/data tables, nested/embedded/os.DirFS trees, pages/actions require (incl nested + .d.tl), tags, errors/panics/preflight/cleanup, webtest helper integration, architecture, stub drift/typecheck. Gates: gofmt clean, go build, go vet, go test -race -count=1 ./..., architecture tests, golangci-lint run ./... 0 issues, go mod tidy (only promotes existing gherkin indirect->direct), gen lua/man idempotent, just docs-site. Reviewer rounds: round 1 found 1 blocker (webtest/bdd Register bypassed preflight) fixed; round 2 verdict 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/bdd/lua authoring module, arity shims, fs.FS suite/module loader, preflight validator, Teal/Fennel/Teal-stub support, docs/wiki reference page and module descriptor; widened bdd.StepRegistrar usage in webtest/bdd helpers; generated stub/manpage/catalogue entries. Why: implements decision-26 Lua/Teal Gherkin step authoring and test-owned fs.FS suite loading with fresh per-suite env, per-scenario state, tracebacks/log capture, and preflight validation. Verification: gofmt, build, vet, full race tests, arch tests, golangci-lint 0 issues, gen lua/man idempotent, docs-site; reviewer 5/5 ACs PASS 0 blockers. Risks: Lua steps share one env per suite and reject WithRunInParallel; Teal requires declaring global state; Teal steps requiring Lua pages need adjacent .d.tl stubs.
<!-- SECTION:FINAL_SUMMARY:END -->
