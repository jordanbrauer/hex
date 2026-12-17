---
id: TASK-211
title: 'repl: add IDE-style completion popup overlay'
status: To Do
assignee: []
created_date: '2026-12-17T14:11:00Z'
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
- [ ] #1 In full view, typing a completable token opens a popup overlaid on the transcript area without shifting/clipping the transcript flow; popup geometry/anchor/slots come from default_layout.xml and candidate rows use Candidate.Display (fallback Text) plus optional Kind with highlighted selection and bounded scrolling.
- [ ] #2 Tab/Shift+Tab (and Up/Down while popup is open) cycle highlighted candidates; Enter accepts the highlighted candidate into the input line, closes the popup, and does not submit; a second Enter submits normally; Esc dismisses the popup without changing input; typing updates candidates and preserves normal input editing.
- [ ] #3 Popup suppresses for empty/no-match tokens, history search, open browser panel, blurred/unfocused component, and compact mode; compact completion behavior remains unchanged; custom keymaps still take precedence; lifecycle/reset/submission/view switches clear menu state.
- [ ] #4 Black-box tests cover popup open/update/scroll/render, transcript no-reflow, Tab/Shift+Tab/Up/Down/Enter/Esc/second-Enter, no matches/suppression, compact/embedded/standalone/full-view sizing, keymap precedence, and ANSI/styles.
- [ ] #5 REPL/TUI docs and keyhints updated to describe the popup and IDE-style keys; gofmt/vet/build/race/arch/lint/docs/man checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Model full-view completion menu state separate from inline compact completion: recompute ranked candidates as the user types, track selection/token span/visibility, suppress when empty/no matches/history search/panel/blur. 2. Wire Tab/Shift+Tab/Up/Down highlighting, Enter accept (replace token, close, no submit), second Enter submit, Esc dismiss, typing updates; preserve keymap precedence and compact behavior. 3. Define popup in default_layout.xml with anchor/placement/slot, render bounded/scrollable candidate rows with highlighted selection using Candidate.Display/Kind, pass content through layout overlay without reserving transcript lines. 4. Add black-box tests for typing popup, no reflow, keys/accept/submit/dismiss, scrolling/sizing/ANSI, embedded/standalone, suppression, compact unchanged, provider/context; update REPL/TUI docs and keyhints. 5. Run gofmt/build/vet/race/arch/lint/docs/man checks, review, commit.
<!-- SECTION:PLAN:END -->
