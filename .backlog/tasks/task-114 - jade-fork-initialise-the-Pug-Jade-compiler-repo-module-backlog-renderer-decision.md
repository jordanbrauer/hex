---
id: TASK-114
title: >-
  jade fork: initialise the Pug/Jade compiler repo (module, backlog, renderer
  decision)
status: Done
assignee: []
created_date: '2026-12-07T17:12:00Z'
updated_date: '2026-12-08T23:13:00Z'
labels:
  - jade
  - tooling
  - docs
milestone: m-3
dependencies: []
ordinal: 114000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner direction (2026-12-07): jordanbrauer/jade is the fork to work in. Current state: it is upstream Joker/jade at 2a11849 (2023) with no custom fixes, module path still github.com/Joker/jade, go 1.14, one master branch. The parser builds an AST but WriteIn emits html/template source; cmd/jade emits Go source. There is no runtime Pug-to-HTML renderer.

This task is work in the FORK repo, not hex. Hex-side adoption stays TASK-61 (which now depends on this).

Do: (1) rename the module to github.com/jordanbrauer/jade (package name stays jade unless the backlog decision says otherwise), bump Go, add a minimal CI (build/test/lint) and a README that states the scope honestly; (2) initialise Backlog.md in the fork with milestones, decisions and tasks; (3) seed the backlog from the upstream testdata/v1+v2 suites and a Pug 3 feature inventory, plus the known each/ref bugs; (4) record the renderer decision direction below.

Renderer direction (owner, 2026-12-07): APPROACH A - Jade/Pug syntax compiled to Go html/template text, then executed to HTML. No Go code generation (cmd/jade mode is out), no .go files. The goal is a nice template syntax for the presentation layer and syntax highlighting, not a full JS runtime. Pug 3 is the reference where feasible; document any honest subset.

Open questions to record in the fork backlog: (a) expression engine - approach A means Go template expressions, not Pug/JS expressions; is that acceptable, or is a separate dialect with Lua expressions (using hex/lua) worth exploring? (b) Pug 3 scope/subset; (c) module/package naming (jade vs pug); (d) upstream sync strategy with Joker/jade; (e) hex/view integration API (Parse/Render, caching, FS includes); (f) how the fork stays usable by hex/view/jade without breaking existing callers.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Fork module renamed to github.com/jordanbrauer/jade, Go version bumped, builds/tests pass, and a minimal CI workflow covers build+test+lint.
- [x] #2 Backlog.md is initialised in the fork with milestones for parser parity, HTML renderer, Pug 3 gaps, hex integration and docs/release, plus decisions for renderer approach A, expression engine (including the Lua-dialect open question), Pug version scope and API shape.
- [x] #3 Backlog tasks are seeded from the upstream testdata/v1+v2 suites, the known each/ref codegen bugs, and a Pug 3 feature inventory; each task has acceptance criteria and a milestone.
- [x] #4 README states the scope: Jade/Pug syntax -> html/template text -> HTML; no Go code generation; honest Pug subset; link to the fork backlog.
- [x] #5 No hex code is changed by this task; TASK-61 remains the hex-side adoption task and depends on this one.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Fork initialization completed in ../jade: c84a879 (module, Go, CI, README, codegen retirement, Backlog.md), 172f9e7 (compiler backlog agent skills), a0076bf (decision/documentation reconciliation). Fork backlog TASK-1 is Done; compiler work is TASK-2..TASK-10. No hex code was changed by this task.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The jade compiler fork is initialized and carries its own compiler backlog. Hex-side adoption remains TASK-61 and is gated on a compiler release, not on fork setup.
<!-- SECTION:FINAL_SUMMARY:END -->
