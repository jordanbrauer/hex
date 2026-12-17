---
id: TASK-29
title: 'REPL: Ctrl+R reverse history search'
status: To Do
assignee: []
created_date: '2026-12-04T21:06:00Z'
updated_date: '2026-12-17T04:12:00Z'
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
- [ ] #1 Ctrl+R enters reverse incremental history search; typing filters history newest-first by substring (empty query shows all history, no matches shows clear status), and repeated Ctrl+R or Up/Down cycles older/newer matches deterministically.
- [ ] #2 Enter accepts the selected history entry into the input line and exits search without submitting; Esc/Ctrl+C cancels and restores the pre-search input; Backspace edits the query; search state is visible in compact/full views and does not corrupt continuation/evaluation/panel state.
- [ ] #3 Search state is cleared on :reset, submission, shutdown, and blur/window/relevant lifecycle transitions; embedded component hosts and standalone runner both work; registered custom ctrl-r keymaps still take precedence by existing keymap dispatch (or a documented equivalent).
- [ ] #4 Black-box tests cover search entry/query/matches/no-match/cycling/accept/cancel/backspace/history-limit/reset/embedded/full-view/keymap override; docs/wiki REPL reference and key hints document Ctrl+R and avoid stale custom-ctrl-r examples.
- [ ] #5 gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Design search state and input/query matching on model histories with no evaluator/session mutation. 2. Wire Ctrl+R/typing/backspace/up/down/enter/esc handling and compact/full status rendering while preserving custom keymap precedence. 3. Add black-box tests and docs/keyhint updates. 4. Run gates, review, commit.
<!-- SECTION:PLAN:END -->
