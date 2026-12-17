---
id: TASK-211
title: 'repl: add IDE-style completion popup overlay'
status: Done
assignee: []
created_date: '2026-12-17T14:11:00Z'
updated_date: '2026-12-17T15:51:00Z'
labels:
  - repl
  - tui
  - feature
milestone: m-17
dependencies:
  - TASK-210
ordinal: 211000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the full-view IDE-style completion popup to hex/repl using tui/markup popup overlay support: typing a completable token shows a popup over the transcript (no transcript shift/reflow), Tab/Shift+Tab (and Up/Down while open) move the highlighted suggestion, Enter accepts the highlighted candidate into the input without submitting and closes the popup, a second Enter submits, Esc dismisses. Candidate.Display/Kind and RankCandidates are already available; compact mode remains unchanged; popup is defined in default_layout.xml via the new markup popup node/slots and hidden when no candidates/history search/browser panel/blur. Add black-box tests and docs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 In full view, typing a completable token opens a popup overlaid on the transcript area without shifting/clipping the transcript flow; popup geometry/anchor/slots come from default_layout.xml and candidate rows use Candidate.Display (fallback Text) plus optional Kind with highlighted selection and bounded scrolling.
- [x] #2 Tab/Shift+Tab (and Up/Down while popup is open) cycle highlighted candidates; Enter accepts the highlighted candidate into the input line, closes the popup, and does not submit; a second Enter submits normally; Esc dismisses the popup without changing input; typing updates candidates and preserves normal input editing.
- [x] #3 Popup suppresses for empty/no-match tokens, history search, open browser panel, blurred/unfocused component, and compact mode; compact completion behavior remains unchanged; custom keymaps still take precedence; lifecycle/reset/submission/view switches clear menu state.
- [x] #4 Black-box tests cover popup open/update/scroll/render, transcript no-reflow, Tab/Shift+Tab/Up/Down/Enter/Esc/second-Enter, no matches/suppression, compact/embedded/standalone/full-view sizing, keymap precedence, and ANSI/styles.
- [x] #5 REPL/TUI docs and keyhints updated to describe the popup and IDE-style keys; gofmt/vet/build/race/arch/lint/docs/man checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add full-view completion menu state and computation in repl (ranked candidates, token span, selection, visibility guards) separate from compact completion.
2. Wire typing/Tab/Shift+Tab/Up/Down/Enter/Esc dispatch and lifecycle cleanup while preserving keymap precedence and compact behavior.
3. Add completion popup node/slot to default_layout.xml and render bounded/scrollable candidate rows with Display/Kind + highlighted selection through LayoutContent.Slots.
4. Add black-box tests (repl/full_completion_test.go + fixtures) for open/update/scroll/no-reflow/keys/accept-submit/dismiss/suppression/sizing/keymaps/cleanup/ANSI.
5. Update REPL docs, guides, key hints/:keys metadata as needed; run gofmt/build/vet/race/arch/lint/man-check/docs-site, review, commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented full-view IDE completion popup with separate menu state (ranked candidates, prefix span, selection, suppression guards), layout popup node/slot in repl/default_layout.xml, bounded scroll window with overflow indicators and viewport/transcript fit, Display->Text/Kind rows with selection marker and styles, Tab/Shift+Tab/Up/Down/Enter/Esc handling with keymap precedence, accept-without-submit + second Enter submit, and lifecycle cleanup across reset/submit/view/focus/blur/resize/mode/history/panel/search/shutdown. Compact inline completion unchanged. Handled colon completion preserves command registry order and case rules (case-sensitive :models, custom CommandCompleter); evaluator completions rank case-sensitively with RankCandidates. Popup omits when viewport has no transcript rows above input. Docs, keyhints, provider help, and manpages updated. Round-1 reviewer findings (short-viewport popup covering input/footer; handled colon re-ranking overriding :models order) fixed with regression tests.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added repl/completion_menu.go and black-box repl/completion_popup_test.go; wired popup rendering/handling/cleanup in repl/repl.go, panel/layout/search/commands/keyhints; updated default_layout.xml, REPL docs/guides, provider command help, and regenerated manpages.

Why: deliver IDE-style full-view completion overlay over transcript without reflowing flow content while keeping compact completion, fuzzy ranking, custom keymaps, and history search unchanged.

Verification: gofmt clean; go build ./...; go vet ./...; go test -race -count=1 ./...; architecture tests; golangci-lint 0 issues; just lua-check; just docs-site; go run ./cmd/hex gen man idempotent against worktree.

Risks: popup row budget assumes default layout chrome (header/input/footer + border); custom layouts with different popup chrome may clip content further. Tiny viewports with no room omit popup.
<!-- SECTION:FINAL_SUMMARY:END -->
