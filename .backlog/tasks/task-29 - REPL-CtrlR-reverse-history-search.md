---
id: TASK-29
title: 'REPL: Ctrl+R reverse history search'
status: Done
assignee: []
created_date: '2026-12-04T21:06:00Z'
updated_date: '2026-12-17T04:22:00Z'
labels:
  - feature
  - repl
milestone: m-16
dependencies: []
references:
  - docs/wiki/content/reference/repl.md
ordinal: 29000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add Ctrl+R reverse incremental history search to the first-class hex/repl component (compact and full views, embeddable hosts). Search operates over the component's in-memory history (which providers load from/save to persisted history); it must not mutate session history or evaluate input on entry.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Ctrl+R enters reverse incremental history search; typing filters history newest-first by substring (empty query shows all history, no matches shows clear status), and repeated Ctrl+R or Up/Down cycles older/newer matches deterministically.
- [x] #2 Enter accepts the selected history entry into the input line and exits search without submitting; Esc/Ctrl+C cancels and restores the pre-search input; Backspace edits the query; search state is visible in compact/full views and does not corrupt continuation/evaluation/panel state.
- [x] #3 Search state is cleared on :reset, submission, shutdown, and blur/window/relevant lifecycle transitions; embedded component hosts and standalone runner both work; registered custom ctrl-r keymaps still take precedence by existing keymap dispatch (or a documented equivalent).
- [x] #4 Black-box tests cover search entry/query/matches/no-match/cycling/accept/cancel/backspace/history-limit/reset/embedded/full-view/keymap override; docs/wiki REPL reference and key hints document Ctrl+R and avoid stale custom-ctrl-r examples.
- [x] #5 gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add unexported reverse incremental history search state to the component (query, newest-first substring matches, cycling, accept/cancel/backspace) over in-memory history with no evaluator/session mutation and keymap precedence preserved.
2. Render compact/full search status and wire Ctrl+R, typing, backspace, Up/Down, Enter, Esc/Ctrl+C, shutdown/reset/blur/window lifecycle cleanup plus :keys and keyhints.
3. Add black-box tests for entry/query/no-match/cycling/accept/cancel/backspace/history-limit/reset/embedded/standalone/full-view/keymap override/lifecycle/continuation/panel, and update docs/wiki REPL reference and guide examples to avoid custom ctrl-r shadowing.
4. Run fmt/build/vet/race/arch/lint/docs-site gates, independent reviewer, check ACs, one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented Ctrl+R reverse incremental history search in the first-class hex/repl component (`repl/search.go`, `repl/repl.go`). Search state is transient over `Model.history` (including SetHistory/persisted provider history) and never mutates history or invokes the evaluator on entry/accept. Empty query matches all history newest-first; typed query filters by case-sensitive substring; no matches shows explicit status. Repeated Ctrl+R/Up cycle older and Down cycles newer with deterministic wrap. Enter accepts into input without submitting; Esc/Ctrl+C restore pre-search input and cursor; Backspace/Ctrl+H edit the query. Status renders in compact and full views with height reservation. Search clears on :reset/CommandResult.Reset, submission, shutdown, Blur, WindowSizeMsg, and SetHistory; continuation, panel, and completion behavior preserved (entering search breaks an active completion cycle). Keymap dispatch still runs before built-ins so a custom ctrl-r keymap wins. Added :keys control entry, full-view keyhint, provider command help, manpage regen, and updated docs/wiki reference/guide/Lua hook docs plus repl.lua keymap docs/stub to use alt-x examples and document override semantics.

Evidence: black-box tests in `repl/history_search_test.go` and `repl/runner_test.go` cover entry/query/matches/no-match/cycling/accept/cancel/backspace/ctrl-h/history-limit/reset/shutdown/blur/resize/SetHistory/embedded host/standalone runner/full view/keymap override/continuation/completion/panel. Gates: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./... pass, TestArchitecture_ pass, golangci-lint run ./... 0 issues, just docs-site built/verified, just man-check pass, repl/lua type stub test pass. Review: round 1 and round 2 independent reviewers: 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added Ctrl+R reverse incremental history search to hex/repl with compact/full status rendering, deterministic match cycling, accept/cancel/backspace editing, lifecycle clearing, custom keymap precedence, :keys/keyhint/provider help updates, docs and regenerated manpage, and black-box coverage (including standalone runner, embedded host, continuation/panel/completion state). Verification: gofmt, go build, go vet, go test -race ./..., architecture tests, golangci-lint (0 issues), just docs-site, just man-check, and repl/lua stub test all passed. Risk: search matches are case-sensitive substrings and cycling wraps, both documented and tested; no evaluator/Lua API or dependency changes.
<!-- SECTION:FINAL_SUMMARY:END -->
