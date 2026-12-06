---
id: TASK-9
title: Bring examples/* into CI
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T20:31:00Z'
labels:
  - ci
milestone: m-0
dependencies: []
references:
  - examples/
ordinal: 9000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
examples/swapi and bare-hex-app each have their own go.mod (ai-lua lives in the root module); examples/wiki is a node/Vite project and are not built by root CI — silent drift risk (bare-hex-app already needed a go.mod fix in ef27a1a). Add a CI job that builds/tests them, or adopt a go.work workspace.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A `just examples` recipe discovers every nested module automatically (globs directories containing go.mod; no hand-maintained list) and runs go build, go vet and go test in each.
- [x] #2 `just examples` is folded into `just check`, so the local gate covers examples.
- [x] #3 CI runs the same recipe (single job), so local and CI cannot disagree about examples.
- [x] #4 examples/wiki (Node) is explicitly out of scope and covered by the frontend/site CI ticket; examples/ai-lua stays covered by the root module.
- [x] #5 Contributor docs (justfile comment and/or CONTRIBUTING) mention the recipe and what it covers.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add `just examples` recipe: discover each nested module by scanning examples/ for go.mod (find, node_modules pruned), run go build ./... && go vet ./... && go test ./... inside each; document that examples/wiki (Node) is out of scope and examples/ai-lua is covered by the root module, and that the loop needs no hand-maintained list.
2. Fold `examples` into `just check` (check: lint vet race examples).
3. Add one `examples` job to .github/workflows/ci.yml that installs just and runs `just examples`, so local and CI share the recipe.
4. Update contributor docs (CONTRIBUTING.md recipes + CI job list, AGENTS.md recipe/CI summary, README contributing line) to mention the recipe and its coverage.
5. Verify: run `just examples` and capture discovered modules; prove a failing module aborts the recipe and that a newly added scratch module is discovered automatically; run gofmt -l ., go build ./..., go vet ./..., go test -race ./... on the root module (golangci-lint unavailable locally, deferred to CI).

3a. CI cannot `go install github.com/casey/just@1.59.0`: just tags releases without a v prefix (1.59.0, not v1.59.0), so the Go module proxy has no v1 line. Used extractions/setup-just@v4 with just-version pinned to 1.59.0 instead (verified the release asset just-1.59.0-x86_64-unknown-linux-musl.tar.gz exists and unpacks a `just` binary at the archive root).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decision-2 resolved 2026-12-06 (option 2): `just examples` recipe over nested go.mod dirs, folded into `just check`; one CI job runs the same recipe; no go.work.

Built: `justfile` gains an `examples` recipe that scans examples/ for go.mod (find, pruning node_modules/vendor), then runs `go build ./... && go vet ./... && go test ./...` in each module, printing the module it is on, aborting the whole gate on the first failure, and failing loudly when it finds no modules at all. Folded into the pre-commit gate: `check: lint vet race examples`. CI gains one `examples` job (ubuntu-latest) that installs just (extractions/setup-just@v4, pinned to 1.59.0) and runs `just examples`, so local and CI share one code path; its setup-go step also caches every example go.sum via examples/**/go.sum. Contributor docs updated: justfile header comment (scope + hermeticity rule), AGENTS.md (recipe list, five CI jobs), CONTRIBUTING.md (recipe list, five CI jobs, examples-keep-their-own-modules paragraph), README contributing line, and .agents/skills/add-hex-package step 8 (gate now includes examples).

Decisions: no `-short` — examples/swapi's only test is hermetic (checked-in SQLite fixture + webtest, no network), so passing -short would hide coverage for no gain; the recipe comment documents the gate-then--short procedure for a future network-dependent example. No `-race` for examples because decision-2 specifies plain `go test ./...`. No go.work, no hand-maintained list, no example code or go.mod/go.sum changes. `go install github.com/casey/just@v1.59.0` is impossible (just tags releases without the v prefix), hence setup-just pinned to the local just 1.59.0.

Evidence: `just examples` exit 0, discovered exactly examples/bare-hex-app and examples/swapi (examples/wiki and examples/ai-lua correctly skipped) in ~1.7s warm; scratch copy under /tmp added examples/zzz-scratch/go.mod which was picked up with no list edit, a forced compile error and a forced test failure each made `just examples` exit 1 with `examples: <dir> failed` and stopped before later modules, an empty examples/ produced `examples: no go.mod files found under examples/` exit 1, and a node_modules-only go.mod was pruned. Clean-checkout simulation (git archive base + new justfile) also passes. `just --dry-run check` shows the examples recipe in the gate; `just man-check` passes; actionlint .github/workflows/ci.yml clean and `yq` shows jobs [qa, docs, build, examples, test]; just 1.59.0 release asset just-1.59.0-x86_64-unknown-linux-musl.tar.gz exists and unpacks a `just` binary at its root. Root gates: gofmt clean, go build ./..., go vet ./..., go test -race ./... 83 ok / 0 FAIL. golangci-lint is not installed locally, so `just lint`/`just check` were not run end-to-end — lint is deferred to CI.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added a `just examples` recipe that auto-discovers every nested example module under examples/ and builds, vets and tests each; folded it into `just check`; added a single `examples` CI job that runs the same recipe (setup-just pinned to 1.59.0); documented the recipe and its scope in AGENTS.md, CONTRIBUTING.md, README.md and the add-hex-package skill. Why: the example apps carry their own go.mod with `replace github.com/jordanbrauer/hex => ../..`, so root `go build ./...` never saw them and framework API changes could silently break the project's front door (bare-hex-app already needed an ef27a1a go.mod repair). Verification: `just examples` discovers bare-hex-app + swapi and exits 0; a scratch third module was auto-discovered without editing the recipe; forced compile/test failures abort with exit 1 before later modules; empty examples/ fails loudly; clean-checkout simulation passes; `just man-check` and actionlint clean; gofmt clean, go build, go vet, go test -race ./... 83 ok. Risks: the gate gets slower by one example build per module (acceptable per decision-2); examples run on ubuntu only, so an OS-specific example break would surface through the root module first; a future non-hermetic example test must gate on testing.Short() and turn on -short in the recipe, as documented.
<!-- SECTION:FINAL_SUMMARY:END -->
